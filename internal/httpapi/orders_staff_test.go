package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/reputation"
)

// staffServer builds a quiet test server around any store implementation
// (quietServer is fixed to *fakeStore).
func staffServer(st bot.Store) *Server {
	return &Server{store: st, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
}

// staffOrderFake backs POST /api/orders offline: fakeStore for bot.Store, plus
// the catalogue, order persistence, stock, and the enquiry-converter seam. Every
// mutation is recorded so tests can prove exactly what was (not) reached.
type staffOrderFake struct {
	*fakeStore
	products []bot.Product
	created  []bot.Order
	statuses []string // "id|status" per UpdateOrderStatus call
	paidIDs  []string
	stockDec int
	// events maps event id → owning workspace; kinds maps id → kind; linked maps
	// id → the order it was already converted to (mirrors events.order_id).
	events    map[int64]string
	kinds     map[int64]string
	linked    map[int64]string
	converted []int64
	// sourceLead maps an order id to the [botID, waID] of the lead it converted
	// from — bot.OrderSourceLookup (E4-lighter). Absent = no source lead.
	sourceLead map[string][2]string
}

func (f *staffOrderFake) ListProductsByWorkspace(wsID, _ string) ([]bot.Product, error) {
	if wsID != "wsA" {
		return nil, nil
	}
	return f.products, nil
}

// bot.OrderStore
func (f *staffOrderFake) CreateOrder(o bot.Order) (bot.Order, error) {
	o.ID = fmt.Sprintf("ord-%d", len(f.created)+1)
	o.Status = "pending"
	o.PaymentStatus = "unpaid"
	f.created = append(f.created, o)
	return o, nil
}
func (f *staffOrderFake) GetOrder(id string) (bot.Order, error) {
	for _, o := range f.created {
		if o.ID == id {
			return o, nil
		}
	}
	return bot.Order{}, bot.ErrNotFound
}
func (f *staffOrderFake) MarkOrderPaid(id, provider, ref string) (bool, error) {
	f.paidIDs = append(f.paidIDs, id+"|"+provider)
	return true, nil
}
func (f *staffOrderFake) MarkOrderPaymentFailed(string) error                       { return nil }
func (f *staffOrderFake) ListOrdersByWorkspace(string, string) ([]bot.Order, error) { return nil, nil }
func (f *staffOrderFake) ListOrdersByCustomer(_, _ string) ([]bot.Order, error)     { return nil, nil }
func (f *staffOrderFake) GetOrderInWorkspace(wsID, id string) (bot.Order, error) {
	for _, o := range f.created {
		if o.ID == id && o.WorkspaceID == wsID {
			return o, nil
		}
	}
	return bot.Order{}, bot.ErrNotFound
}
func (f *staffOrderFake) UpdateOrderStatus(wsID, id, status string) (bot.Order, error) {
	f.statuses = append(f.statuses, id+"|"+status)
	for i := range f.created {
		if f.created[i].ID == id && f.created[i].WorkspaceID == wsID {
			f.created[i].Status = status
			return f.created[i], nil
		}
	}
	return bot.Order{}, bot.ErrNotFound
}

// bot.StockStore
func (f *staffOrderFake) DecrementStockForOrder(string, []bot.OrderItem) error {
	f.stockDec++
	return nil
}

// bot.EnquiryConverter
func (f *staffOrderFake) GetEventInWorkspace(wsID, _ string, id int64) (bot.Event, error) {
	if f.events[id] != wsID {
		return bot.Event{}, bot.ErrNotFound
	}
	ev := bot.Event{ID: id, Kind: f.kinds[id]}
	if oid, ok := f.linked[id]; ok {
		ev.OrderID = &oid
	}
	return ev, nil
}
func (f *staffOrderFake) ConvertEnquiryEvent(wsID string, id int64, order bot.Order) error {
	if f.events[id] != wsID {
		return bot.ErrNotFound
	}
	if _, already := f.linked[id]; already {
		return bot.ErrEventAlreadyConverted
	}
	f.linked[id] = order.ID
	f.converted = append(f.converted, id)
	return nil
}

// bot.OrderSourceLookup
func (f *staffOrderFake) GetOrderSourceLead(wsID, orderID string) (string, string, error) {
	o, err := f.GetOrderInWorkspace(wsID, orderID)
	if err != nil {
		return "", "", err
	}
	lead, ok := f.sourceLead[o.ID]
	if !ok {
		return "", "", bot.ErrNotFound
	}
	return lead[0], lead[1], nil
}

func newStaffOrderFake() *staffOrderFake {
	return &staffOrderFake{
		fakeStore: &fakeStore{},
		products: []bot.Product{
			{ID: 1, Name: "Kurta", Price: "₹500", Kind: "product", Active: true},
			{ID: 2, Name: "Dupatta", Price: "₹250", Kind: "product", Active: true},
			{ID: 3, Name: "Haircut", Price: "₹300", Kind: "service", Active: true},
		},
		events: map[int64]string{7: "wsA", 8: "wsB", 9: "wsA", 10: "wsA"},
		kinds:  map[int64]string{7: "enquiry", 8: "enquiry", 9: "order", 10: "enquiry"},
		linked: map[int64]string{10: "ord-prior"}, // 10 was already converted
	}
}

func postStaffOrder(t *testing.T, f *staffOrderFake, wsID, body string) (*httptest.ResponseRecorder, staffOrderResp) {
	t.Helper()
	w := httptest.NewRecorder()
	staffServer(f).createStaffOrder(w, reqWithParams("POST", nil, wsID, body))
	var resp staffOrderResp
	if w.Code == http.StatusOK {
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("bad response JSON: %v", err)
		}
	}
	return w, resp
}

const validStaffOrder = `{"customer_name":"Asha Verma","customer_phone":"98765 43210",
 "customer_addr":"12 MG Road","items":[{"product_id":1,"qty":2},{"product_id":2,"qty":1}],
 "note":"picked the blue one"}`

func TestCreateStaffOrderCatalogueAmount(t *testing.T) {
	f := newStaffOrderFake()
	w, resp := postStaffOrder(t, f, "wsA", validStaffOrder)
	if w.Code != http.StatusOK {
		t.Fatalf("got %d: %s", w.Code, w.Body.String())
	}
	if resp.Amount != 125000 || resp.Subtotal != 125000 { // ₹500×2 + ₹250, in paise
		t.Errorf("amount=%d subtotal=%d, want 125000/125000", resp.Amount, resp.Subtotal)
	}
	if resp.Status != "confirmed" {
		t.Errorf("status=%q, want confirmed", resp.Status)
	}
	if resp.Source != "whatsapp" || resp.Currency != "INR" || resp.PaymentProvider != "manual" {
		t.Errorf("fixed fields wrong: source=%q currency=%q provider=%q", resp.Source, resp.Currency, resp.PaymentProvider)
	}
	if resp.CustomerPhone != "919876543210" {
		t.Errorf("phone not normalized: %q", resp.CustomerPhone)
	}
	if strings.Contains(resp.Note, "final price set by staff") {
		t.Errorf("honesty line must not appear without an override: %q", resp.Note)
	}
	if len(f.statuses) != 1 || f.statuses[0] != "ord-1|confirmed" {
		t.Errorf("status updates = %v, want [ord-1|confirmed]", f.statuses)
	}
	if resp.PaymentStatus != "unpaid" || len(f.paidIDs) != 0 || f.stockDec != 0 {
		t.Errorf("unpaid order must not touch payment/stock: %q %v %d", resp.PaymentStatus, f.paidIDs, f.stockDec)
	}
}

func TestCreateStaffOrderAmountOverride(t *testing.T) {
	f := newStaffOrderFake()
	body := `{"customer_phone":"9876543210","items":[{"product_id":1,"qty":2},{"product_id":2,"qty":1}],
	 "amount_override":100000,"note":"negotiated"}`
	w, resp := postStaffOrder(t, f, "wsA", body)
	if w.Code != http.StatusOK {
		t.Fatalf("got %d: %s", w.Code, w.Body.String())
	}
	if resp.Amount != 100000 {
		t.Errorf("amount=%d, want the 100000 override", resp.Amount)
	}
	if resp.Subtotal != 125000 {
		t.Errorf("subtotal=%d, must stay the catalogue sum 125000", resp.Subtotal)
	}
	want := "Catalogue total ₹1,250 — final price set by staff."
	if !strings.Contains(resp.Note, want) {
		t.Errorf("note %q missing honesty line %q", resp.Note, want)
	}
	if !strings.HasPrefix(resp.Note, "negotiated\n") {
		t.Errorf("staff note must be preserved above the honesty line: %q", resp.Note)
	}
	if resp.Discount != 0 {
		t.Errorf("Discount must stay untouched, got %d", resp.Discount)
	}
}

// TestCreateStaffOrderFreeOverride is the money-honesty regression: an explicit
// amount_override of 0 (a goodwill/replacement order the owner marked FREE) must
// be honoured — not silently re-priced at the catalogue total — and still carry
// the honesty note.
func TestCreateStaffOrderFreeOverride(t *testing.T) {
	f := newStaffOrderFake()
	body := `{"customer_phone":"9876543210","items":[{"product_id":1,"qty":2},{"product_id":2,"qty":1}],
	 "amount_override":0}`
	w, resp := postStaffOrder(t, f, "wsA", body)
	if w.Code != http.StatusOK {
		t.Fatalf("got %d: %s", w.Code, w.Body.String())
	}
	if resp.Amount != 0 {
		t.Errorf("amount=%d, want 0 — a FREE order must never bill the catalogue price", resp.Amount)
	}
	if resp.Subtotal != 125000 {
		t.Errorf("subtotal=%d, must stay the catalogue sum 125000", resp.Subtotal)
	}
	if want := "Catalogue total ₹1,250 — final price set by staff."; !strings.Contains(resp.Note, want) {
		t.Errorf("note %q missing honesty line %q", resp.Note, want)
	}
}

func TestCreateStaffOrderPaid(t *testing.T) {
	f := newStaffOrderFake()
	body := `{"customer_phone":"9876543210","items":[{"product_id":1,"qty":1}],"payment_status":"paid"}`
	w, resp := postStaffOrder(t, f, "wsA", body)
	if w.Code != http.StatusOK {
		t.Fatalf("got %d: %s", w.Code, w.Body.String())
	}
	if len(f.paidIDs) != 1 || f.paidIDs[0] != "ord-1|manual" {
		t.Errorf("paid marks = %v, want [ord-1|manual]", f.paidIDs)
	}
	if f.stockDec != 1 {
		t.Errorf("stock decrements = %d, want 1 (paid-only semantics)", f.stockDec)
	}
	if resp.PaymentStatus != "paid" {
		t.Errorf("response payment_status = %q, want paid", resp.PaymentStatus)
	}
}

func TestCreateStaffOrderServiceBecomesBooking(t *testing.T) {
	f := newStaffOrderFake()
	_, resp := postStaffOrder(t, f, "wsA", `{"customer_phone":"9876543210","items":[{"product_id":3,"qty":1}]}`)
	if resp.Kind != "booking" {
		t.Errorf("kind=%q, want booking for a service item", resp.Kind)
	}
}

func TestCreateStaffOrderEnquiryLink(t *testing.T) {
	f := newStaffOrderFake()
	body := `{"customer_phone":"9876543210","items":[{"product_id":1,"qty":1}],"enquiry_event_id":7}`
	w, resp := postStaffOrder(t, f, "wsA", body)
	if w.Code != http.StatusOK {
		t.Fatalf("got %d: %s", w.Code, w.Body.String())
	}
	if len(f.converted) != 1 || f.converted[0] != 7 {
		t.Errorf("converted = %v, want [7]", f.converted)
	}
	if resp.EnquiryEventID != 7 {
		t.Errorf("enquiry_event_id echo = %d, want 7", resp.EnquiryEventID)
	}
}

// TestCreateStaffOrderAlreadyConverted: one enquiry = one order. A repeat submit
// against an already-linked event must 409 BEFORE anything is created (no second
// order, no duplicate attribution, no second customer message).
func TestCreateStaffOrderAlreadyConverted(t *testing.T) {
	f := newStaffOrderFake()
	body := `{"customer_phone":"9876543210","items":[{"product_id":1,"qty":1}],"enquiry_event_id":10}`
	w, _ := postStaffOrder(t, f, "wsA", body)
	if w.Code != http.StatusConflict {
		t.Errorf("got %d, want 409", w.Code)
	}
	if len(f.created) != 0 || len(f.converted) != 0 {
		t.Errorf("nothing may be created on a re-conversion: orders=%d converted=%v", len(f.created), f.converted)
	}
	if f.linked[10] != "ord-prior" {
		t.Errorf("original order_id stamp must be preserved, got %q", f.linked[10])
	}
}

func TestCreateStaffOrderBadEnquiryCreatesNothing(t *testing.T) {
	cases := map[string]string{
		"unknown event":         `{"customer_phone":"9876543210","items":[{"product_id":1,"qty":1}],"enquiry_event_id":404}`,
		"cross-workspace event": `{"customer_phone":"9876543210","items":[{"product_id":1,"qty":1}],"enquiry_event_id":8}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			f := newStaffOrderFake()
			w, _ := postStaffOrder(t, f, "wsA", body)
			if w.Code != http.StatusBadRequest {
				t.Errorf("got %d, want 400", w.Code)
			}
			if len(f.created) != 0 || len(f.converted) != 0 {
				t.Errorf("nothing may be created on a bad enquiry id: orders=%d converted=%v", len(f.created), f.converted)
			}
		})
	}
}

func TestCreateStaffOrderValidation(t *testing.T) {
	longName := strings.Repeat("न", 121) // rune-counted, not bytes
	longNote := strings.Repeat("x", 501)
	manyItems := `[` + strings.TrimSuffix(strings.Repeat(`{"product_id":1,"qty":1},`, 51), ",") + `]`
	cases := map[string]string{
		"no items":             `{"customer_phone":"9876543210","items":[]}`,
		"51 items":             `{"customer_phone":"9876543210","items":` + manyItems + `}`,
		"qty zero":             `{"customer_phone":"9876543210","items":[{"product_id":1,"qty":0}]}`,
		"qty 100":              `{"customer_phone":"9876543210","items":[{"product_id":1,"qty":100}]}`,
		"missing phone":        `{"items":[{"product_id":1,"qty":1}]}`,
		"junk phone":           `{"customer_phone":"123","items":[{"product_id":1,"qty":1}]}`,
		"name too long":        `{"customer_name":"` + longName + `","customer_phone":"9876543210","items":[{"product_id":1,"qty":1}]}`,
		"note too long":        `{"customer_phone":"9876543210","note":"` + longNote + `","items":[{"product_id":1,"qty":1}]}`,
		"bad payment status":   `{"customer_phone":"9876543210","payment_status":"cod","items":[{"product_id":1,"qty":1}]}`,
		"negative override":    `{"customer_phone":"9876543210","amount_override":-1,"items":[{"product_id":1,"qty":1}]}`,
		"override above ₹10L":  `{"customer_phone":"9876543210","amount_override":100000001,"items":[{"product_id":1,"qty":1}]}`,
		"unknown product only": `{"customer_phone":"9876543210","items":[{"product_id":404,"qty":1}]}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			f := newStaffOrderFake()
			w, _ := postStaffOrder(t, f, "wsA", body)
			if w.Code != http.StatusBadRequest {
				t.Errorf("got %d, want 400", w.Code)
			}
			if len(f.created) != 0 {
				t.Errorf("order must not be created on invalid input")
			}
		})
	}
}

// ── delivered → review-ask link ─────────────────────────────────────────────

// repFake adds reputation.Store to fakeStore with a canned config. BusinessName
// is always set so resolveLanding never consults Places (nil in tests).
type repFake struct {
	*fakeStore
	enabled bool
}

func (f *repFake) GetReputationConfig(string) (reputation.Config, error) {
	return reputation.Config{Connector: "manual", BusinessName: "Noida Salon", Enabled: f.enabled}, nil
}
func (f *repFake) SaveReputationConfig(string, reputation.ConfigInput) error { return nil }
func (f *repFake) IncrementReputationScans(string) error                     { return nil }
func (f *repFake) CreateReputationResponse(_ string, r reputation.Response) (reputation.Response, error) {
	return r, nil
}
func (f *repFake) ListReputationResponses(_, _ string, _ int) ([]reputation.Response, error) {
	return nil, nil
}
func (f *repFake) AggregateReputation(string) (reputation.Aggregate, error) {
	return reputation.Aggregate{}, nil
}
func (f *repFake) SetReputationApproved(_, _ string, _ bool) error                { return nil }
func (f *repFake) SetReputationHandled(_, _ string, _ bool) error                 { return nil }
func (f *repFake) ApprovedReviews(_ string, _ int) ([]reputation.Response, error) { return nil, nil }

func TestReviewLinkFor(t *testing.T) {
	t.Run("enabled landing returns the review URL", func(t *testing.T) {
		s := staffServer(&repFake{fakeStore: &fakeStore{}, enabled: true})
		if got := s.reviewLinkFor(context.Background(), "wsA"); got != "https://app.smartseller.in/review/wsA" {
			t.Errorf("got %q, want the review URL", got)
		}
	})

	t.Run("disabled landing returns empty (no dead-end link)", func(t *testing.T) {
		s := staffServer(&repFake{fakeStore: &fakeStore{}, enabled: false})
		if got := s.reviewLinkFor(context.Background(), "wsA"); got != "" {
			t.Errorf("disabled landing must not link: %q", got)
		}
	})

	t.Run("no reputation store returns empty", func(t *testing.T) {
		s := quietServer(&fakeStore{})
		if got := s.reviewLinkFor(context.Background(), "wsA"); got != "" {
			t.Errorf("a store without Reviews must not link: %q", got)
		}
	})

	t.Run("APP_BASE_URL override is used, trailing slash trimmed", func(t *testing.T) {
		s := staffServer(&repFake{fakeStore: &fakeStore{}, enabled: true})
		s.SetAppBaseURL("https://staging.example.com/")
		if got := s.reviewLinkFor(context.Background(), "wsA"); got != "https://staging.example.com/review/wsA" {
			t.Errorf("override base not applied: %q", got)
		}
	})
}

// TestGetOrderSourceLink covers the E4-lighter reverse link on GET /api/orders/{id}:
// present when the order converted from a lead, silently absent (not an error)
// when it didn't, and never leaked across workspaces.
func TestGetOrderSourceLink(t *testing.T) {
	f := newStaffOrderFake()
	f.created = []bot.Order{
		{ID: "ord-linked", WorkspaceID: "wsA"},
		{ID: "ord-direct", WorkspaceID: "wsA"},
	}
	f.sourceLead = map[string][2]string{"ord-linked": {"bot1", "919800011122"}}
	s := staffServer(f)

	t.Run("order with a source lead includes it", func(t *testing.T) {
		w := httptest.NewRecorder()
		s.getOrder(w, reqWithParams("GET", map[string]string{"id": "ord-linked"}, "wsA", ""))
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200: %s", w.Code, w.Body.String())
		}
		var got struct {
			SourceBotID string `json:"source_bot_id"`
			SourceWaID  string `json:"source_wa_id"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if got.SourceBotID != "bot1" || got.SourceWaID != "919800011122" {
			t.Errorf("source = (%q,%q), want (bot1,919800011122)", got.SourceBotID, got.SourceWaID)
		}
	})

	t.Run("order with no source lead omits the fields, not an error", func(t *testing.T) {
		w := httptest.NewRecorder()
		s.getOrder(w, reqWithParams("GET", map[string]string{"id": "ord-direct"}, "wsA", ""))
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200: %s", w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "source_bot_id") {
			t.Errorf("direct order must omit source_bot_id: %s", w.Body.String())
		}
	})

	t.Run("cross-workspace read of a linked order is 404, no leak", func(t *testing.T) {
		w := httptest.NewRecorder()
		s.getOrder(w, reqWithParams("GET", map[string]string{"id": "ord-linked"}, "wsB", ""))
		if w.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404: %s", w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "bot1") {
			t.Errorf("cross-workspace response leaked the source lead: %s", w.Body.String())
		}
	})
}
