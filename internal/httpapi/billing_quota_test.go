package httpapi

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/payment"
	"github.com/memaddev/wabot/internal/products"
)

// fakeRazorpay hands out unique ids and treats every signature as valid — the
// tests are about WHAT gets activated/credited, not the HMAC (covered in payment).
type fakeRazorpay struct{ n atomic.Int64 }

func (f *fakeRazorpay) Name() string { return "fake" }
func (f *fakeRazorpay) CreateIntent(_ context.Context, o payment.Order) (payment.Intent, error) {
	return payment.Intent{Params: map[string]any{"key_id": "rzp_test", "razorpay_order_id": fmt.Sprintf("order_fake_%d_%d", time.Now().UnixNano(), f.n.Add(1))}}, nil
}
func (f *fakeRazorpay) Verify(context.Context, string, map[string]any) (payment.Result, error) {
	return payment.Result{Paid: true}, nil
}
func (f *fakeRazorpay) CreateSubscription(context.Context, payment.Subscription) (payment.Intent, error) {
	return payment.Intent{Params: map[string]any{"key_id": "rzp_test", "razorpay_subscription_id": fmt.Sprintf("sub_fake_%d_%d", time.Now().UnixNano(), f.n.Add(1))}}, nil
}
func (f *fakeRazorpay) VerifySubscription(context.Context, map[string]any) (payment.Result, error) {
	return payment.Result{Paid: true}, nil
}
func (f *fakeRazorpay) CancelSubscription(context.Context, string) error    { return nil }
func (f *fakeRazorpay) CancelSubscriptionNow(context.Context, string) error { return nil }

var _ payment.Provider = (*fakeRazorpay)(nil)

const testWebhookSecret = "whsec_test"

type billingEnv struct {
	s   *Server
	pg  *bot.PostgresStore
	wsA string
	wsB string
}

func newBillingEnv(t *testing.T) *billingEnv {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL (local test Postgres) to run")
	}
	ctx := context.Background()
	pg, err := bot.NewPostgresStore(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	if err := pg.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	s := &Server{store: pg, billing: &fakeRazorpay{}, billingWebhookSecret: testWebhookSecret, log: log}
	s.processor = bot.NewProcessor(nil, nil, nil, nil, nil, nil, nil, nil, log)
	s.processor.SetSendQuota(pg)
	wsA, err := pg.GetOrCreateWorkspace(randomTestUUID(t))
	if err != nil {
		t.Fatal(err)
	}
	wsB, err := pg.GetOrCreateWorkspace(randomTestUUID(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pg.Close)
	return &billingEnv{s: s, pg: pg, wsA: wsA.ID, wsB: wsB.ID}
}

func randomTestUUID(t *testing.T) string {
	t.Helper()
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func call(t *testing.T, h http.HandlerFunc, wsID string, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, _ := json.Marshal(body)
	r := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(raw))
	if wsID != "" {
		r = r.WithContext(context.WithValue(r.Context(), ctxKeyWorkspace, wsID))
	}
	w := httptest.NewRecorder()
	h(w, r)
	return w
}

func decode(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &m)
	return m
}

func (e *billingEnv) live(t *testing.T, wsID string) bool {
	t.Helper()
	ok, err := e.pg.EntitledTo(wsID, products.WhatsApp)
	if err != nil {
		t.Fatal(err)
	}
	return ok
}

// A real payment activates exactly what the server charged for, and only for the
// workspace that started the checkout.
func TestBillingVerifyUsesServerCheckoutRecord(t *testing.T) {
	e := newBillingEnv(t)

	co := call(t, e.s.billingCheckout, e.wsA, map[string]string{"sku": "whatsapp", "period": "quarterly"})
	if co.Code != http.StatusOK {
		t.Fatalf("checkout: %d %s", co.Code, co.Body)
	}
	orderID, _ := decode(t, co)["razorpay_order_id"].(string)

	// Workspace B can't use A's payment.
	stolen := call(t, e.s.billingVerify, e.wsB, map[string]string{
		"sku": "whatsapp", "period": "quarterly", "razorpay_order_id": orderID, "razorpay_payment_id": "pay_1", "razorpay_signature": "sig",
	})
	if stolen.Code != http.StatusBadRequest || e.live(t, e.wsB) {
		t.Fatalf("cross-workspace verify: %d, B live=%v", stolen.Code, e.live(t, e.wsB))
	}

	// A claims all_access in the body — the record says whatsapp, so whatsapp it is.
	ok := call(t, e.s.billingVerify, e.wsA, map[string]string{
		"sku": "all_access", "period": "quarterly", "razorpay_order_id": orderID, "razorpay_payment_id": "pay_1", "razorpay_signature": "sig",
	})
	if ok.Code != http.StatusOK {
		t.Fatalf("verify: %d %s", ok.Code, ok.Body)
	}
	if !e.live(t, e.wsA) {
		t.Fatal("paid workspace must be live")
	}
	if aa, _ := e.pg.EntitledTo(e.wsA, products.Website); aa {
		t.Fatal("body-claimed all_access must not be granted (only whatsapp was paid for)")
	}

	// An order id the server never issued is refused.
	forged := call(t, e.s.billingVerify, e.wsA, map[string]string{
		"sku": "whatsapp", "period": "quarterly", "razorpay_order_id": "order_forged", "razorpay_payment_id": "pay_2", "razorpay_signature": "sig",
	})
	if forged.Code != http.StatusBadRequest {
		t.Fatalf("forged order verify: %d", forged.Code)
	}
}

// End-to-end allowance: limit → 402 message_limit → buy a pack (verify + webhook,
// credited once) → sending allowed again. Admin top-ups work without payment.
func TestMessagePackFlow(t *testing.T) {
	e := newBillingEnv(t)
	if err := e.pg.SetEntitlement(e.wsA, products.Entitlement{SKU: products.WhatsApp, State: products.StateActive}); err != nil {
		t.Fatal(err)
	}
	if err := e.pg.RecordWhatsAppSends(e.wsA, bot.IncludedMonthlyMessages); err != nil {
		t.Fatal(err)
	}
	if err := e.s.checkWhatsAppSend(e.wsA, 1); err == nil {
		t.Fatal("at the limit, sends must be refused")
	} else {
		w := httptest.NewRecorder()
		if !writeSendGateErr(w, err) || w.Code != http.StatusPaymentRequired || decode(t, w)["code"] != "message_limit" {
			t.Fatalf("gate error must map to 402 message_limit, got %d %s", w.Code, w.Body)
		}
	}

	// Bad pack counts are refused.
	for _, n := range []int{0, bot.MaxPacksPerPurchase + 1} {
		if w := call(t, e.s.messagePackCheckout, e.wsA, map[string]int{"packs": n}); w.Code != http.StatusBadRequest {
			t.Errorf("packs=%d: %d", n, w.Code)
		}
	}
	co := call(t, e.s.messagePackCheckout, e.wsA, map[string]int{"packs": 2})
	if co.Code != http.StatusOK || decode(t, co)["amount"] != float64(2*bot.MessagePackPricePaise) {
		t.Fatalf("checkout: %d %s", co.Code, co.Body)
	}
	orderID, _ := decode(t, co)["razorpay_order_id"].(string)
	pay := map[string]string{"razorpay_order_id": orderID, "razorpay_payment_id": "pay_x", "razorpay_signature": "sig"}

	if w := call(t, e.s.messagePackVerify, e.wsB, pay); w.Code != http.StatusBadRequest {
		t.Fatalf("other workspace must not redeem the pack: %d", w.Code)
	}
	v := call(t, e.s.messagePackVerify, e.wsA, pay)
	if v.Code != http.StatusOK || decode(t, v)["added"] != float64(2*bot.MessagePackSize) {
		t.Fatalf("verify: %d %s", v.Code, v.Body)
	}
	// The webhook for the same order must not double-credit.
	evt, _ := json.Marshal(map[string]any{"event": "order.paid", "payload": map[string]any{
		"order":   map[string]any{"entity": map[string]any{"id": orderID, "notes": map[string]string{"sku": skuMessagePack, "workspace_id": e.wsA}}},
		"payment": map[string]any{"entity": map[string]any{"id": "pay_x"}},
	}})
	mac := hmac.New(sha256.New, []byte(testWebhookSecret))
	mac.Write(evt)
	r := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(evt))
	r.Header.Set("X-Razorpay-Signature", hex.EncodeToString(mac.Sum(nil)))
	wh := httptest.NewRecorder()
	e.s.billingWebhook(wh, r)
	if wh.Code != http.StatusOK {
		t.Fatalf("webhook: %d %s", wh.Code, wh.Body)
	}
	a, _ := e.pg.WhatsAppAllowance(e.wsA)
	if a.Extra != 2*bot.MessagePackSize {
		t.Fatalf("extra = %d, want %d (credited exactly once)", a.Extra, 2*bot.MessagePackSize)
	}
	if err := e.s.checkWhatsAppSend(e.wsA, 1); err != nil {
		t.Fatalf("after buying a pack, sends must resume: %v", err)
	}

	// Admin top-up for a friend: free, immediate.
	_ = e.pg.SetEntitlement(e.wsB, products.Entitlement{SKU: products.WhatsApp, State: products.StateActive})
	_ = e.pg.RecordWhatsAppSends(e.wsB, bot.IncludedMonthlyMessages)
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader([]byte(`{"messages":500}`)))
	req = withURLParam(req, "wsID", e.wsB)
	aw := httptest.NewRecorder()
	e.s.adminAddMessages(aw, req)
	if aw.Code != http.StatusOK || decode(t, aw)["remaining"] != float64(500) {
		t.Fatalf("admin top-up: %d %s", aw.Code, aw.Body)
	}
}

// A not-live workspace's broadcast is refused up front with the paywall body; a
// live one without enough messages gets message_limit with the numbers.
func TestBroadcastAllowancePrecheck(t *testing.T) {
	e := newBillingEnv(t)
	w := httptest.NewRecorder()
	if !e.s.writeBroadcastAllowanceErr(w, e.wsA, 10) || w.Code != http.StatusPaymentRequired || decode(t, w)["code"] != "whatsapp_not_live" {
		t.Fatalf("not live: %d %s", w.Code, w.Body)
	}
	_ = e.pg.SetEntitlement(e.wsA, products.Entitlement{SKU: products.WhatsApp, State: products.StateActive})
	_ = e.pg.RecordWhatsAppSends(e.wsA, bot.IncludedMonthlyMessages-5)
	w = httptest.NewRecorder()
	if !e.s.writeBroadcastAllowanceErr(w, e.wsA, 10) || decode(t, w)["code"] != "message_limit" || decode(t, w)["remaining"] != float64(5) {
		t.Fatalf("short of messages: %d %s", w.Code, w.Body)
	}
	if e.s.writeBroadcastAllowanceErr(httptest.NewRecorder(), e.wsA, 5) {
		t.Fatal("exactly enough messages must be allowed")
	}
}

func withURLParam(r *http.Request, key, val string) *http.Request {
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add(key, val)
	return r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
}
