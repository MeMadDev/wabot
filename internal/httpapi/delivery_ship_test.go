package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/delivery"
)

// fakeDeliveryProvider records CreateShipment/AssignAWB calls and can fail
// AssignAWB a configurable number of times (to exercise the retry path). It never
// touches a live Shiprocket API.
type fakeDeliveryProvider struct {
	createCalls int
	assignCalls int
	assignFailN int // fail AssignAWB while assignCalls <= assignFailN
}

func (p *fakeDeliveryProvider) Name() string { return "shiprocket" }
func (p *fakeDeliveryProvider) Login(context.Context, delivery.Credentials) (string, error) {
	return "t", nil
}
func (p *fakeDeliveryProvider) CreateShipment(context.Context, delivery.Credentials, delivery.ShipmentRequest) (delivery.ShipmentResult, error) {
	p.createCalls++
	return delivery.ShipmentResult{ShipmentID: "SHIP-1"}, nil
}
func (p *fakeDeliveryProvider) AssignAWB(context.Context, delivery.Credentials, string) (delivery.AWBResult, error) {
	p.assignCalls++
	if p.assignCalls <= p.assignFailN {
		return delivery.AWBResult{}, errors.New("no courier serviceable")
	}
	return delivery.AWBResult{AWB: "AWB777", CourierName: "Delhivery"}, nil
}
func (p *fakeDeliveryProvider) Track(context.Context, delivery.Credentials, string) (delivery.TrackResult, error) {
	return delivery.TrackResult{}, nil
}
func (p *fakeDeliveryProvider) MapStatus(string, int) (string, bool) { return "", false }

// shipReq builds a POST /orders/{id}/ship request carrying the chi {id} param and
// a resolved workspace in context (as requireWorkspace would).
func shipReq(id string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/api/orders/"+id+"/ship", nil)
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", id)
	ctx := context.WithValue(req.Context(), chi.RouteCtxKey, rctx)
	ctx = context.WithValue(ctx, ctxKeyWorkspace, "wsA")
	return req.WithContext(ctx)
}

func shipServer(f *deliveryFake, prov delivery.Provider) *Server {
	return &Server{store: f, delivery: prov, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
}

func shippableOrder() bot.Order {
	return bot.Order{
		ID: "ord-1", WorkspaceID: "wsA", Kind: "order", Status: "confirmed",
		CustomerName: "Asha Verma", CustomerPhone: "919876543210",
		CustomerAddr: "12 MG Road, Bengaluru 560001", PaymentStatus: "paid",
		Subtotal: 179900, Amount: 179900,
		Items: []bot.OrderItem{{ProductID: 42, Name: "Kurta", Qty: 1, AmountEach: 179900}},
	}
}

// connectedFake is a deliveryFake with an enabled Shiprocket account connected.
func connectedFake(order bot.Order) *deliveryFake {
	f := newDeliveryFake(order)
	f.credsOK = true
	f.creds = bot.DeliveryCredentials{
		Provider: "shiprocket", Enabled: true,
		Credentials: map[string]string{"email": "api@shop.in", "password": "secret"},
	}
	return f
}

func TestShipOrderNoAccount(t *testing.T) {
	f := newDeliveryFake(shippableOrder()) // credsOK=false
	rec := httptest.NewRecorder()
	shipServer(f, &fakeDeliveryProvider{}).shipOrder(rec, shipReq("ord-1"))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("code = %d, want 400", rec.Code)
	}
	if !strings.Contains(strings.ToLower(rec.Body.String()), "delivery account") {
		t.Errorf("error not human-readable: %q", rec.Body.String())
	}
}

func TestShipOrderDisabledAccount(t *testing.T) {
	f := connectedFake(shippableOrder())
	f.creds.Enabled = false // connected but not enabled
	rec := httptest.NewRecorder()
	shipServer(f, &fakeDeliveryProvider{}).shipOrder(rec, shipReq("ord-1"))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("code = %d, want 400", rec.Code)
	}
}

// TestShipOrderRetryNoDoubleCreate is the core regression: CreateShipment succeeds
// but AssignAWB fails, then a retry re-assigns against the STORED shipment_id and
// must NOT create a second real shipment.
func TestShipOrderRetryNoDoubleCreate(t *testing.T) {
	f := connectedFake(shippableOrder())
	prov := &fakeDeliveryProvider{assignFailN: 1} // fail the first AssignAWB
	s := shipServer(f, prov)

	// Attempt 1: create OK, assign fails → 502, shipment_id persisted, no AWB.
	rec1 := httptest.NewRecorder()
	s.shipOrder(rec1, shipReq("ord-1"))
	if rec1.Code != http.StatusBadGateway {
		t.Fatalf("attempt 1 code = %d, want 502", rec1.Code)
	}
	if prov.createCalls != 1 || prov.assignCalls != 1 {
		t.Fatalf("attempt 1 calls: create=%d assign=%d, want 1/1", prov.createCalls, prov.assignCalls)
	}
	if f.order.ShipmentID != "SHIP-1" || f.order.AWB != "" {
		t.Fatalf("after attempt 1: shipment_id=%q awb=%q, want SHIP-1 / empty", f.order.ShipmentID, f.order.AWB)
	}

	// Attempt 2 (retry): reuse the stored shipment_id → NO second CreateShipment.
	rec2 := httptest.NewRecorder()
	s.shipOrder(rec2, shipReq("ord-1"))
	if rec2.Code != http.StatusOK {
		t.Fatalf("attempt 2 code = %d, want 200", rec2.Code)
	}
	if prov.createCalls != 1 {
		t.Errorf("CreateShipment called %d times, want 1 (no duplicate shipment)", prov.createCalls)
	}
	if prov.assignCalls != 2 {
		t.Errorf("AssignAWB called %d times, want 2", prov.assignCalls)
	}
	if f.order.AWB != "AWB777" {
		t.Errorf("after retry AWB = %q, want AWB777", f.order.AWB)
	}
}

func TestShipOrderSuccessPersists(t *testing.T) {
	f := connectedFake(shippableOrder())
	prov := &fakeDeliveryProvider{}
	rec := httptest.NewRecorder()
	shipServer(f, prov).shipOrder(rec, shipReq("ord-1"))
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d, want 200", rec.Code)
	}
	if prov.createCalls != 1 {
		t.Errorf("create calls = %d, want 1", prov.createCalls)
	}
	if f.order.AWB != "AWB777" || !strings.Contains(f.order.TrackingURL, "AWB777") {
		t.Errorf("shipment not persisted: awb=%q tracking=%q", f.order.AWB, f.order.TrackingURL)
	}
	if f.updatedTo != "shipped" {
		t.Errorf("status = %q, want shipped", f.updatedTo)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("response decode: %v", err)
	}
	if body["awb"] != "AWB777" || body["tracking_url"] == "" {
		t.Errorf("response missing awb/tracking: %v", body)
	}
}

// TestShipOrderRateLimit asserts the per-workspace limiter engages — self-serve,
// each call books a real, paid courier shipment. Mirrors
// TestReplyConversationMedia_RateLimit; a dedicated workspace key avoids tripping on
// other tests' shipOrder calls, and the limiter check runs before the order lookup,
// so an unresolvable order still exercises it each call.
func TestShipOrderRateLimit(t *testing.T) {
	f := connectedFake(shippableOrder())
	s := shipServer(f, &fakeDeliveryProvider{})
	for i := 0; i < 31; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/orders/ship-rl/ship", nil)
		rctx := chi.NewRouteContext()
		rctx.URLParams.Add("id", "ship-rl")
		ctx := context.WithValue(req.Context(), chi.RouteCtxKey, rctx)
		ctx = context.WithValue(ctx, ctxKeyWorkspace, "ws-ship-rl")
		s.shipOrder(rec, req.WithContext(ctx))
		if rec.Code == http.StatusTooManyRequests {
			return // limiter engaged
		}
	}
	t.Fatal("rate limiter never engaged after 31 ship requests in one window")
}

// TestShipOrderAlreadyShipped is idempotent at the top: an order with an AWB
// returns the existing shipment without calling the courier.
func TestShipOrderAlreadyShipped(t *testing.T) {
	order := shippableOrder()
	order.AWB = "AWBOLD"
	order.ShipmentID = "SHIP-OLD"
	f := connectedFake(order)
	prov := &fakeDeliveryProvider{}
	rec := httptest.NewRecorder()
	shipServer(f, prov).shipOrder(rec, shipReq("ord-1"))
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d, want 200", rec.Code)
	}
	if prov.createCalls != 0 || prov.assignCalls != 0 {
		t.Errorf("already-shipped order must not call the courier: create=%d assign=%d", prov.createCalls, prov.assignCalls)
	}
}
