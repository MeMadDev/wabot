package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/products"
)

type overviewResp struct {
	CanBuy        bool                     `json:"can_buy"`
	Subscriptions []bot.SubscriptionDetail `json:"subscriptions"`
	Packs         []bot.MessagePackRecord  `json:"packs"`
	Daily         []bot.DailyWhatsAppUsage `json:"daily"`
	Payments      []products.BillingRecord `json:"payments"`
}

func getOverview(t *testing.T, e *billingEnv, wsID string) overviewResp {
	t.Helper()
	w := call(t, e.s.getBillingOverview, wsID, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("overview: %d %s", w.Code, w.Body)
	}
	var out overviewResp
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// The overview shows a paid plan's start + last payment, packs, daily sends and
// payments — and only ever the caller's own workspace.
func TestBillingOverviewPaidPlanAndIsolation(t *testing.T) {
	e := newBillingEnv(t)

	// A pays for 3 months of WhatsApp.
	co := call(t, e.s.billingCheckout, e.wsA, map[string]string{"sku": "whatsapp", "period": "quarterly"})
	orderID, _ := decode(t, co)["razorpay_order_id"].(string)
	if w := call(t, e.s.billingVerify, e.wsA, map[string]string{
		"sku": "whatsapp", "period": "quarterly", "razorpay_order_id": orderID, "razorpay_payment_id": "pay_ov", "razorpay_signature": "sig",
	}); w.Code != http.StatusOK {
		t.Fatalf("verify: %d %s", w.Code, w.Body)
	}
	// A buys a pack and sends some messages.
	pco := call(t, e.s.messagePackCheckout, e.wsA, map[string]int{"packs": 3})
	pOrder, _ := decode(t, pco)["razorpay_order_id"].(string)
	if w := call(t, e.s.messagePackVerify, e.wsA, map[string]string{
		"razorpay_order_id": pOrder, "razorpay_payment_id": "pay_pk", "razorpay_signature": "sig",
	}); w.Code != http.StatusOK {
		t.Fatalf("pack verify: %d %s", w.Code, w.Body)
	}
	_ = e.pg.RecordWhatsAppSends(e.wsA, 7)
	_ = e.pg.RecordWhatsAppSends(e.wsA, 5)

	a := getOverview(t, e, e.wsA)
	if !a.CanBuy {
		t.Error("can_buy must be true with billing configured")
	}
	if len(a.Subscriptions) != 1 {
		t.Fatalf("subscriptions: %+v", a.Subscriptions)
	}
	sub := a.Subscriptions[0]
	if sub.SKU != "whatsapp" || sub.State != "active" || sub.Period != "quarterly" || sub.AdminGranted ||
		sub.StartedAt == "" || sub.CurrentPeriodEnd == "" || sub.LastPaidPaise <= 0 || sub.LastPaidAt == "" {
		t.Fatalf("paid subscription detail: %+v", sub)
	}
	if len(a.Packs) != 1 || a.Packs[0].Messages != 3*bot.MessagePackSize || a.Packs[0].AmountPaise != 3*bot.MessagePackPricePaise || a.Packs[0].Source != "purchase" {
		t.Fatalf("packs: %+v", a.Packs)
	}
	if len(a.Daily) != 1 || a.Daily[0].Sent != 12 {
		t.Fatalf("daily: %+v", a.Daily)
	}
	if len(a.Payments) != 2 {
		t.Fatalf("payments (plan + pack): %+v", a.Payments)
	}

	// B sees none of A's data.
	b := getOverview(t, e, e.wsB)
	if len(b.Subscriptions) != 0 || len(b.Packs) != 0 || len(b.Daily) != 0 || len(b.Payments) != 0 {
		t.Fatalf("workspace B leaked A's billing: %+v", b)
	}
}

// An admin grant (no payment, no end date) is flagged admin_granted; admin
// adjustments stay out of the customer's payment list.
func TestBillingOverviewAdminGrant(t *testing.T) {
	e := newBillingEnv(t)
	if err := e.pg.SetEntitlement(e.wsB, products.Entitlement{SKU: products.WhatsApp, State: products.StateActive}); err != nil {
		t.Fatal(err)
	}
	_ = e.pg.LogBilling(e.wsB, products.BillingEvent{SKU: products.WhatsApp, Kind: "adjustment"})
	if _, err := e.pg.AddMessagePack(e.wsB, 1000, 0, "admin", "admin_ov_"+e.wsB); err != nil {
		t.Fatal(err)
	}

	b := getOverview(t, e, e.wsB)
	if len(b.Subscriptions) != 1 || !b.Subscriptions[0].AdminGranted || b.Subscriptions[0].StartedAt == "" || b.Subscriptions[0].CurrentPeriodEnd != "" {
		t.Fatalf("admin grant detail: %+v", b.Subscriptions)
	}
	if len(b.Payments) != 0 {
		t.Fatalf("adjustments must not show as payments: %+v", b.Payments)
	}
	if len(b.Packs) != 1 || b.Packs[0].Source != "admin" {
		t.Fatalf("comped pack: %+v", b.Packs)
	}
	// No workspace in context → 400.
	if w := call(t, e.s.getBillingOverview, "", nil); w.Code != http.StatusBadRequest {
		t.Fatalf("no workspace: %d", w.Code)
	}
}

// Without Razorpay keys every checkout explains payments aren't enabled yet.
func TestCheckoutWithoutPaymentsConfigured(t *testing.T) {
	e := newBillingEnv(t)
	e.s.billing = nil
	for name, h := range map[string]http.HandlerFunc{"plan": e.s.billingCheckout, "pack": e.s.messagePackCheckout} {
		w := call(t, h, e.wsA, map[string]any{"sku": "whatsapp", "period": "monthly", "packs": 1})
		if w.Code != http.StatusServiceUnavailable || decode(t, w)["error"] != string(errPaymentsOff) {
			t.Errorf("%s checkout without keys: %d %s", name, w.Code, w.Body)
		}
	}
	if getOverview(t, e, e.wsA).CanBuy {
		t.Error("can_buy must be false without billing")
	}
}
