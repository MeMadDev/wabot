package httpapi

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/products"
)

// paidConflictEnv is an adminQAEnv whose server logs to a buffer and answers
// signed billing webhooks.
func paidConflictEnv(t *testing.T) (*adminQAEnv, *bytes.Buffer) {
	t.Helper()
	e := newAdminQAEnv(t)
	var logs bytes.Buffer
	e.s.log = slog.New(slog.NewTextHandler(&logs, nil))
	e.s.billingWebhookSecret = testWebhookSecret
	return e, &logs
}

// postOrderPaid sends a signed order.paid for a one-time whatsapp plan.
func postOrderPaid(s *Server, ws, orderID, period string) *httptest.ResponseRecorder {
	body := fmt.Sprintf(`{"event":"order.paid","payload":{"order":{"entity":{"id":%q,"amount":899900,
		"notes":{"workspace_id":%q,"sku":"whatsapp","period":%q}}},"payment":{"entity":{"id":"pay_%s","amount":899900}}}}`,
		orderID, ws, period, orderID)
	mac := hmac.New(sha256.New, []byte(testWebhookSecret))
	mac.Write([]byte(body))
	req := httptest.NewRequest(http.MethodPost, "/public/billing/webhook", strings.NewReader(body))
	req.Header.Set("X-Razorpay-Signature", hex.EncodeToString(mac.Sum(nil)))
	rec := httptest.NewRecorder()
	s.billingWebhook(rec, req)
	return rec
}

// checkout records a plan checkout for id, as billingCheckout does.
func (e *adminQAEnv) checkout(t *testing.T, id string, sku products.SKU, period string) {
	t.Helper()
	if err := e.pg.SaveBillingIntent(bot.BillingIntent{RazorpayID: id, WorkspaceID: e.ws, Kind: "plan",
		SKU: string(sku), Period: period, AmountPaise: 99900}); err != nil {
		t.Fatal(err)
	}
}

func (e *adminQAEnv) linkRunning(t *testing.T, sku products.SKU, sub string) {
	t.Helper()
	if err := e.pg.SetEntitlement(e.ws, products.Entitlement{SKU: sku, State: products.StateActive,
		Period: products.PeriodMonthly, CurrentPeriodEnd: "2030-01-01T00:00:00Z", RazorpaySubscriptionID: sub}); err != nil {
		t.Fatal(err)
	}
}

// a second checkout's first charge over a running sub A keeps the one just
// paid for and cancels A at Razorpay (ledger row), so A stops charging; A's
// later events are ignored.
func TestFirstChargeCancelsOtherRunningSubscription(t *testing.T) {
	e, _ := paidConflictEnv(t)
	subB, orderY := "sub_B_"+e.ws[:8], "order_Y_"+e.ws[:8]
	_, _ = subB, orderY
	e.linkRunning(t, products.WhatsApp, "sub_A")
	e.checkout(t, subB, products.WhatsApp, products.PeriodMonthly)
	if rec := postSubscriptionEventVia(e.s, e.ws, "subscription.charged", subB, 1); rec.Code != http.StatusOK {
		t.Fatalf("first charge of sub_B = %d %s", rec.Code, rec.Body)
	}
	if calls := e.rzp.cancelled(); len(calls) != 1 || calls[0] != "sub_A" {
		t.Fatalf("cancel calls = %v, want [sub_A]", calls)
	}
	if !ledgerHasRef(t, e, products.WhatsApp, "sub_A") {
		t.Fatal("the cancelled sub_A is not in the billing ledger")
	}
	got := e.entitlement(t, products.WhatsApp)
	if got == nil || got.RazorpaySubscriptionID != subB || got.State != products.StateActive || got.Period != products.PeriodMonthly {
		t.Fatalf("row = %+v, want active monthly on %s", got, subB)
	}
	// A redelivery of the same charge cancels nothing more.
	if rec := postSubscriptionEventVia(e.s, e.ws, "subscription.charged", subB, 1); rec.Code != http.StatusOK {
		t.Fatalf("redelivery = %d %s", rec.Code, rec.Body)
	}
	if calls := e.rzp.cancelled(); len(calls) != 1 {
		t.Fatalf("a redelivery cancelled again: %v", calls)
	}
	// sub_A's late events no longer touch the row.
	for _, ev := range []string{"subscription.charged", "subscription.cancelled", "subscription.halted"} {
		if rec := postSubscriptionEventVia(e.s, e.ws, ev, "sub_A", 3); rec.Code != http.StatusOK {
			t.Fatalf("%s of sub_A = %d", ev, rec.Code)
		}
		if got := e.entitlement(t, products.WhatsApp); got.RazorpaySubscriptionID != subB || got.State != products.StateActive {
			t.Fatalf("%s of the cancelled sub_A changed the row: %+v", ev, got)
		}
	}
}

// a yearly order.paid over a running sub A keeps the yearly plan and cancels A.
func TestYearlyOrderPaidCancelsRunningSubscription(t *testing.T) {
	e, _ := paidConflictEnv(t)
	subB, orderY := "sub_B_"+e.ws[:8], "order_Y_"+e.ws[:8]
	_, _ = subB, orderY
	e.linkRunning(t, products.WhatsApp, "sub_A")
	e.checkout(t, orderY, products.WhatsApp, "yearly")
	if rec := postOrderPaid(e.s, e.ws, orderY, "yearly"); rec.Code != http.StatusOK {
		t.Fatalf("order.paid = %d %s", rec.Code, rec.Body)
	}
	if calls := e.rzp.cancelled(); len(calls) != 1 || calls[0] != "sub_A" {
		t.Fatalf("cancel calls = %v, want [sub_A]", calls)
	}
	if !ledgerHasRef(t, e, products.WhatsApp, "sub_A") {
		t.Fatal("the cancelled sub_A is not in the billing ledger")
	}
	got := e.entitlement(t, products.WhatsApp)
	if got == nil || got.Period != "yearly" || got.RazorpayOrderID != orderY || got.RazorpaySubscriptionID != "" {
		t.Fatalf("row = %+v, want yearly on order_Y, unlinked", got)
	}
}

// a failed cancel writes nothing, answers 500 (Razorpay retries) and logs
// an ERROR naming the workspace and both ids; the retry applies it.
func TestPaidOverRunningSubscriptionCancelFails(t *testing.T) {
	e, logs := paidConflictEnv(t)
	subB, orderY := "sub_B_"+e.ws[:8], "order_Y_"+e.ws[:8]
	_, _ = subB, orderY
	e.linkRunning(t, products.WhatsApp, "sub_A")
	e.checkout(t, subB, products.WhatsApp, products.PeriodMonthly)
	e.rzp.err = errors.New("razorpay down")
	rec := postSubscriptionEventVia(e.s, e.ws, "subscription.charged", subB, 1)
	e.rzp.err = nil
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("first charge with a failed cancel = %d, want 500 so Razorpay retries", rec.Code)
	}
	if got := e.entitlement(t, products.WhatsApp); got.RazorpaySubscriptionID != "sub_A" {
		t.Fatalf("a failed cancel changed the row: %+v", got)
	}
	line := ""
	for _, l := range strings.Split(logs.String(), "\n") {
		if strings.Contains(l, "level=ERROR") && strings.Contains(l, "plan payment not applied yet") {
			line = l
		}
	}
	for _, want := range []string{e.ws, "sub_A", "paid_ref=" + subB} {
		if !strings.Contains(line, want) {
			t.Fatalf("ERROR line %q lacks %q (logs: %s)", line, want, logs)
		}
	}
	if strings.Contains(logs.String(), testWebhookSecret) {
		t.Fatal("a log line carries the webhook secret")
	}
	if rec := postSubscriptionEventVia(e.s, e.ws, "subscription.charged", subB, 1); rec.Code != http.StatusOK {
		t.Fatalf("retry = %d %s", rec.Code, rec.Body)
	}
	if got := e.entitlement(t, products.WhatsApp); got.RazorpaySubscriptionID != subB {
		t.Fatalf("retry did not link sub_B: %+v", got)
	}
}

// the other delivery of the same purchase (verify vs webhook) cancels A
// and links B while this one's cancel fails: this one re-reads and succeeds.
func TestPaidSetToleratesConcurrentDelivery(t *testing.T) {
	e, _ := paidConflictEnv(t)
	subB, orderY := "sub_B_"+e.ws[:8], "order_Y_"+e.ws[:8]
	_, _ = subB, orderY
	e.linkRunning(t, products.WhatsApp, "sub_A")
	e.checkout(t, subB, products.WhatsApp, products.PeriodMonthly)
	e.rzp.err = errors.New("subscription is not cancellable in cancelled status")
	e.rzp.during = func() { e.linkRunning(t, products.WhatsApp, subB) }
	defer func() { e.rzp.err, e.rzp.during = nil, nil }()
	if rec := postSubscriptionEventVia(e.s, e.ws, "subscription.charged", subB, 1); rec.Code != http.StatusOK {
		t.Fatalf("first charge = %d %s", rec.Code, rec.Body)
	}
	if got := e.entitlement(t, products.WhatsApp); got.RazorpaySubscriptionID != subB || got.CurrentPeriodEnd == "2030-01-01T00:00:00Z" {
		t.Fatalf("row = %+v, want sub_B with the charge's period end", got)
	}
}

// On the browser path: a checkout B opened before sub A linked, then
// verified, keeps B (monthly) or the yearly order and cancels A.
func TestVerifyOverRunningSubscriptionKeepsThePaidOne(t *testing.T) {
	for _, period := range []string{"monthly", "yearly"} {
		t.Run(period, func(t *testing.T) {
			e, _ := paidConflictEnv(t)
			co := call(t, e.s.billingCheckout, e.ws, map[string]string{"sku": "whatsapp", "period": period})
			if co.Code != http.StatusOK {
				t.Fatalf("checkout = %d %s", co.Code, co.Body)
			}
			e.linkRunning(t, products.WhatsApp, "sub_A") // sub A links in another tab
			out := decode(t, co)
			subID, _ := out["razorpay_subscription_id"].(string)
			orderID, _ := out["razorpay_order_id"].(string)
			v := call(t, e.s.billingVerify, e.ws, map[string]string{"period": period, "razorpay_subscription_id": subID,
				"razorpay_order_id": orderID, "razorpay_payment_id": "pay_v", "razorpay_signature": "sig"})
			if v.Code != http.StatusOK {
				t.Fatalf("verify = %d %s", v.Code, v.Body)
			}
			if calls := e.rzp.cancelled(); len(calls) != 1 || calls[0] != "sub_A" {
				t.Fatalf("cancel calls = %v, want [sub_A]", calls)
			}
			got := e.entitlement(t, products.WhatsApp)
			if got.RazorpaySubscriptionID != subID || got.Period != period || (orderID != "" && got.RazorpayOrderID != orderID) {
				t.Fatalf("row = %+v, want the %s purchase (sub %q order %q)", got, period, subID, orderID)
			}
		})
	}
}

// a failed cancel on verify answers a fixed owner message, never the
// gateway's error text.
func TestVerifyCancelFailureMessage(t *testing.T) {
	e, _ := paidConflictEnv(t)
	co := call(t, e.s.billingCheckout, e.ws, map[string]string{"sku": "whatsapp", "period": "monthly"})
	subID, _ := decode(t, co)["razorpay_subscription_id"].(string)
	e.linkRunning(t, products.WhatsApp, "sub_A")
	e.rzp.err = errors.New("BAD_REQUEST_ERROR rzp internal detail")
	defer func() { e.rzp.err = nil }()
	v := call(t, e.s.billingVerify, e.ws, map[string]string{"period": "monthly", "razorpay_subscription_id": subID,
		"razorpay_payment_id": "pay_v", "razorpay_signature": "sig"})
	if v.Code != http.StatusInternalServerError || decode(t, v)["error"] != msgPaidNotApplied {
		t.Fatalf("verify = %d %s, want 500 %q", v.Code, v.Body, msgPaidNotApplied)
	}
	if got := e.entitlement(t, products.WhatsApp); got.RazorpaySubscriptionID != "sub_A" {
		t.Fatalf("row changed: %+v", got)
	}
}

// no checkout of a bundle over a pillar it includes that still bills
// monthly or is granted with no end, nor of a pillar the bundle (or Pets, for
// WhatsApp AI) already covers that way.
func TestCheckoutRefusedAcrossBundle(t *testing.T) {
	e, _ := paidConflictEnv(t)
	running := func(sku products.SKU) products.Entitlement {
		return products.Entitlement{SKU: sku, State: products.StateActive, Period: products.PeriodMonthly,
			CurrentPeriodEnd: "2030-01-01T00:00:00Z", RazorpaySubscriptionID: "sub_" + string(sku)}
	}
	ending := func(sku products.SKU) products.Entitlement {
		r := running(sku)
		r.CancelAtPeriodEnd = true
		return r
	}
	granted := func(sku products.SKU) products.Entitlement {
		return products.Entitlement{SKU: sku, State: products.StateActive}
	}
	dated := func(sku products.SKU) products.Entitlement {
		return products.Entitlement{SKU: sku, State: products.StateActive, Period: "yearly", CurrentPeriodEnd: "2030-01-01T00:00:00Z"}
	}
	name := e.s.productName
	for _, c := range []struct {
		name string
		row  products.Entitlement
		buy  products.SKU
		msg  string // "" = allowed
	}{
		{"bundle over a running pillar", running(products.WhatsApp), products.AllAccess,
			fmt.Sprintf(msgIncludesOnAutopay, name(products.WhatsApp), name(products.AllAccess))},
		{"bundle over another running pillar", running(products.Reviews), products.AllAccess,
			fmt.Sprintf(msgIncludesOnAutopay, name(products.Reviews), name(products.AllAccess))},
		{"bundle over a granted pillar", granted(products.WhatsApp), products.AllAccess,
			fmt.Sprintf(msgIncludesGranted, name(products.WhatsApp), name(products.AllAccess))},
		{"pillar under a running bundle", running(products.AllAccess), products.WhatsApp,
			fmt.Sprintf(msgIncludedOnAutopay, name(products.AllAccess), name(products.WhatsApp))},
		{"pillar under a granted bundle", granted(products.AllAccess), products.Marketing,
			fmt.Sprintf(msgIncludedGranted, name(products.AllAccess), name(products.Marketing))},
		{"whatsapp under a granted pets plan", granted(products.PetShop), products.WhatsApp,
			fmt.Sprintf(msgIncludedGranted, name(products.PetShop), name(products.WhatsApp))},
		{"bundle over a pillar ending at the cycle end", ending(products.WhatsApp), products.AllAccess, ""},
		{"pillar under a bundle ending at the cycle end", ending(products.AllAccess), products.WhatsApp, ""},
		{"bundle over a dated pillar", dated(products.WhatsApp), products.AllAccess, ""},
		{"bundle over a lapsed pillar", products.Entitlement{SKU: products.WhatsApp, State: products.StateCanceled}, products.AllAccess, ""},
		{"pets does not block a bundle", granted(products.PetShop), products.AllAccess, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			ws, err := e.pg.GetOrCreateWorkspace(randomTestUUID(t))
			if err != nil {
				t.Fatal(err)
			}
			if err := e.pg.SetEntitlement(ws.ID, c.row); err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			ok := e.s.checkoutAllowed(rec, ws.ID, c.buy, "yearly")
			if c.msg == "" {
				if !ok {
					t.Fatalf("refused: %d %s", rec.Code, rec.Body)
				}
				return
			}
			if ok || rec.Code != http.StatusConflict || decode(t, rec)["error"] != c.msg {
				t.Fatalf("got ok=%v %d %s, want 409 %q", ok, rec.Code, rec.Body, c.msg)
			}
		})
	}
	// Through the real endpoint: WhatsApp AI under a running All-Access.
	ws, _ := e.pg.GetOrCreateWorkspace(randomTestUUID(t))
	if err := e.pg.SetEntitlement(ws.ID, running(products.AllAccess)); err != nil {
		t.Fatal(err)
	}
	if w := call(t, e.s.billingCheckout, ws.ID, map[string]string{"sku": "whatsapp", "period": "monthly"}); w.Code != http.StatusConflict {
		t.Fatalf("checkout = %d %s, want 409", w.Code, w.Body)
	}
}

// verifyBody is a verify request naming exactly one Razorpay id.
func verifyBody(id string, monthly bool) map[string]string {
	b := map[string]string{"razorpay_payment_id": "pay_" + id, "razorpay_signature": "sig"}
	if monthly {
		b["razorpay_subscription_id"] = id
	} else {
		b["razorpay_order_id"] = id
	}
	return b
}

func checkoutID(t *testing.T, e *adminQAEnv, sku, period string) string {
	t.Helper()
	co := call(t, e.s.billingCheckout, e.ws, map[string]string{"sku": sku, "period": period})
	if co.Code != http.StatusOK {
		t.Fatalf("checkout %s %s = %d %s", sku, period, co.Code, co.Body)
	}
	out := decode(t, co)
	if id, _ := out["razorpay_subscription_id"].(string); id != "" {
		return id
	}
	id, _ := out["razorpay_order_id"].(string)
	return id
}

// one id only, and of the kind its checkout says.
func TestVerifyTakesOneIDOfTheCheckoutKind(t *testing.T) {
	e, _ := paidConflictEnv(t)
	sub := checkoutID(t, e, "whatsapp", "monthly")
	order := checkoutID(t, e, "whatsapp", "quarterly")
	for name, body := range map[string]map[string]string{
		"both ids":                   {"razorpay_subscription_id": sub, "razorpay_order_id": order, "razorpay_payment_id": "p", "razorpay_signature": "s"},
		"subscription sent as order": {"razorpay_order_id": sub, "razorpay_payment_id": "p", "razorpay_signature": "s"},
		"order sent as subscription": {"razorpay_subscription_id": order, "razorpay_payment_id": "p", "razorpay_signature": "s"},
		"no id":                      {"razorpay_payment_id": "p", "razorpay_signature": "s"},
	} {
		if v := call(t, e.s.billingVerify, e.ws, body); v.Code != http.StatusBadRequest || decode(t, v)["error"] != msgNoCheckout {
			t.Errorf("%s: %d %s, want 400", name, v.Code, v.Body)
		}
	}
	if got := e.entitlement(t, products.WhatsApp); got != nil {
		t.Fatalf("a refused verify wrote %+v", got)
	}
}

// an applied checkout is applied once: a replay after the plan lapsed
// answers 200 and writes nothing, and the ledger has one purchase.
func TestVerifyReplayWritesNothing(t *testing.T) {
	e, _ := paidConflictEnv(t)
	id := checkoutID(t, e, "whatsapp", "yearly")
	if v := call(t, e.s.billingVerify, e.ws, verifyBody(id, false)); v.Code != http.StatusOK || decode(t, v)["applied"] != true {
		t.Fatalf("verify = %d %s", v.Code, v.Body)
	}
	lapsed := *e.entitlement(t, products.WhatsApp)
	lapsed.State = products.StateCanceled
	if err := e.pg.SetEntitlement(e.ws, lapsed); err != nil {
		t.Fatal(err)
	}
	for _, replay := range []func() int{
		func() int { return call(t, e.s.billingVerify, e.ws, verifyBody(id, false)).Code },
		func() int { return postOrderPaid(e.s, e.ws, id, "yearly").Code },
	} {
		if code := replay(); code != http.StatusOK {
			t.Fatalf("replay = %d, want 200", code)
		}
		if got := e.entitlement(t, products.WhatsApp); *got != lapsed {
			t.Fatalf("a replay changed the row: %+v", got)
		}
	}
	purchases := 0
	recs, _ := e.pg.BillingHistory(e.ws)
	for _, r := range recs {
		if r.Kind == "purchase" {
			purchases++
		}
	}
	if purchases != 1 {
		t.Fatalf("purchase ledger rows = %d, want 1", purchases)
	}
}

// the newest checkout wins whatever order the payments arrive in. An
// older subscription paid after a newer one was applied is cancelled, never
// the newer one, and verify says so (409); the refund owed is logged.
func TestOlderCheckoutPaidLateIsDiscarded(t *testing.T) {
	e, logs := paidConflictEnv(t)
	older := checkoutID(t, e, "whatsapp", "monthly")
	olderOrder := checkoutID(t, e, "whatsapp", "yearly")
	newer := checkoutID(t, e, "whatsapp", "monthly")
	if v := call(t, e.s.billingVerify, e.ws, verifyBody(newer, true)); v.Code != http.StatusOK {
		t.Fatalf("newer verify = %d %s", v.Code, v.Body)
	}
	v := call(t, e.s.billingVerify, e.ws, verifyBody(older, true))
	if v.Code != http.StatusConflict || decode(t, v)["error"] != msgPlanSuperseded {
		t.Fatalf("older verify = %d %s, want 409 superseded", v.Code, v.Body)
	}
	if calls := e.rzp.cancelled(); len(calls) != 1 || calls[0] != older {
		t.Fatalf("cancel calls = %v, want only the older %s", calls, older)
	}
	// The older one's own first charge and a delayed older order change nothing.
	if rec := postSubscriptionEventVia(e.s, e.ws, "subscription.charged", older, 1); rec.Code != http.StatusOK {
		t.Fatalf("older first charge = %d", rec.Code)
	}
	if rec := postOrderPaid(e.s, e.ws, olderOrder, "yearly"); rec.Code != http.StatusOK {
		t.Fatalf("older order.paid = %d", rec.Code)
	}
	if got := e.entitlement(t, products.WhatsApp); got.RazorpaySubscriptionID != newer || got.Period != products.PeriodMonthly {
		t.Fatalf("row = %+v, want still the newer %s", got, newer)
	}
	if calls := e.rzp.cancelled(); len(calls) != 1 {
		t.Fatalf("the newer subscription was cancelled: %v", calls)
	}
	if n := strings.Count(logs.String(), "refund owed: a paid plan was not applied"); n != 2 {
		t.Fatalf("refund-owed ERROR lines = %d, want 2 (older sub, older order): %s", n, logs)
	}
}

// a pillar paid while All-Access still bills is not applied; its autopay
// is cancelled and verify says why.
func TestPillarPaidUnderBillingBundleIsDiscarded(t *testing.T) {
	e, _ := paidConflictEnv(t)
	pillar := checkoutID(t, e, "whatsapp", "monthly")
	e.linkRunning(t, products.AllAccess, "sub_bundle_"+e.ws[:8])
	v := call(t, e.s.billingVerify, e.ws, verifyBody(pillar, true))
	if v.Code != http.StatusConflict || decode(t, v)["error"] != msgPlanCoveredByOn {
		t.Fatalf("verify = %d %s, want 409 covered", v.Code, v.Body)
	}
	if calls := e.rzp.cancelled(); len(calls) != 1 || calls[0] != pillar {
		t.Fatalf("cancel calls = %v, want only the pillar %s", calls, pillar)
	}
	if got := e.entitlement(t, products.WhatsApp); got != nil {
		t.Fatalf("the covered pillar was written: %+v", got)
	}
}

// no monthly checkout over a live one-time plan still paid for.
func TestMonthlyCheckoutRefusedOverPaidTerm(t *testing.T) {
	e, _ := paidConflictEnv(t)
	end := time.Now().AddDate(0, 5, 0).UTC().Truncate(time.Second)
	if err := e.pg.SetEntitlement(e.ws, products.Entitlement{SKU: products.WhatsApp, State: products.StateActive,
		Period: "yearly", CurrentPeriodEnd: end.Format(time.RFC3339)}); err != nil {
		t.Fatal(err)
	}
	w := call(t, e.s.billingCheckout, e.ws, map[string]string{"sku": "whatsapp", "period": "monthly"})
	stored, _ := time.Parse(time.RFC3339, e.entitlement(t, products.WhatsApp).CurrentPeriodEnd)
	if want := fmt.Sprintf(msgPaidUntil, stored.Format(paidUntilLayout)); w.Code != http.StatusConflict || decode(t, w)["error"] != want {
		t.Fatalf("monthly over yearly = %d %s, want 409 %q", w.Code, w.Body, want)
	}
	if w := call(t, e.s.billingCheckout, e.ws, map[string]string{"sku": "whatsapp", "period": "yearly"}); w.Code != http.StatusOK {
		t.Fatalf("yearly over yearly = %d %s, want 200 (renew early)", w.Code, w.Body)
	}
}

// a renewal never writes a row with no subscription (an admin unlinked it).
func TestRenewalNeedsExactLink(t *testing.T) {
	e, _ := paidConflictEnv(t)
	sub := "sub_renew_" + e.ws[:8]
	e.linkRunning(t, products.WhatsApp, sub)
	if err := e.pg.SetSubscriptionState(e.ws, products.WhatsApp, sub, "", true); err != nil { // unlink
		t.Fatal(err)
	}
	before := *e.entitlement(t, products.WhatsApp)
	next := before
	next.CurrentPeriodEnd, next.RazorpaySubscriptionID = "2031-01-01T00:00:00Z", sub
	if err := e.pg.SetEntitlementLinked(e.ws, next, sub); !errors.Is(err, products.ErrAutopayRunning) {
		t.Fatalf("linked write over an unlinked row: err=%v, want ErrAutopayRunning", err)
	}
	if got := e.entitlement(t, products.WhatsApp); *got != before {
		t.Fatalf("row changed: %+v", got)
	}
}

// For checkouts paid before applied_at existed (migration 0069): no intent
// is marked applied, so the ledger's cancellation of the older subscription is
// what keeps a replayed older verify from cancelling the newer running one.
func TestPreMigrationCancelledCheckoutStaysCancelled(t *testing.T) {
	e, _ := paidConflictEnv(t)
	older := checkoutID(t, e, "whatsapp", "monthly")
	newer := checkoutID(t, e, "whatsapp", "monthly")
	e.linkRunning(t, products.WhatsApp, newer)
	if err := e.pg.LogBilling(e.ws, products.BillingEvent{SKU: products.WhatsApp, Kind: products.KindAdjustment,
		Period: products.PeriodMonthly, RazorpayRef: older}); err != nil {
		t.Fatal(err)
	}
	if v := call(t, e.s.billingVerify, e.ws, verifyBody(older, true)); v.Code != http.StatusConflict {
		t.Fatalf("older verify = %d %s, want 409", v.Code, v.Body)
	}
	if calls := e.rzp.cancelled(); len(calls) != 0 {
		t.Fatalf("cancel calls = %v, want none (older already cancelled, newer must keep running)", calls)
	}
	if got := e.entitlement(t, products.WhatsApp); got.RazorpaySubscriptionID != newer {
		t.Fatalf("row = %+v, want still linked to %s", got, newer)
	}
}
