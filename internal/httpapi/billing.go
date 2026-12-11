package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/payment"
	"github.com/memaddev/wabot/internal/products"
)

// Subscription billing (PRODUCTS_PLAN S4/S5). The owner pays SmartSeller via
// the PLATFORM Razorpay account (env keys) to make a product live.
// Server-authoritative throughout: the amount is read from the price book
// (never the client), recorded as a checkout (billing_intents), and the payment
// is confirmed by Razorpay signature (verify) or the signed webhook, never a
// client flag. Monthly = a Razorpay autopay subscription; quarterly and yearly
// = one-time orders. Applying a paid plan: billing_purchase.go.

// productAmount returns the total charge (paise) of sku's term (quarterly,
// yearly) from the live price book; every term is stored as its total.
func (s *Server) productAmount(sku products.SKU, period string) int64 {
	for _, p := range s.priceBook() {
		if p.SKU == sku {
			return p.TermPaise(period) // every term is stored as the total charged
		}
	}
	return 0
}

// monthlyRate returns the per-month subscription charge (paise) for a sku — used
// by the monthly autopay plan (never ×12).
func (s *Server) monthlyRate(sku products.SKU) int64 {
	for _, p := range s.priceBook() {
		if p.SKU == sku {
			return p.MonthlyPaise
		}
	}
	return 0
}

// buyable reports whether sku can be purchased right now, honouring the LIVE,
// admin-editable price book (not the compile-time defaults). This makes a
// "coming soon" / "hidden" status a real purchase block, not just a UI label —
// so the marketing site and CRM can hide the buttons AND the checkout endpoint
// agrees. Falls back to products.Buyable when the sku is absent from the book.
func (s *Server) buyable(sku products.SKU) bool {
	for _, p := range s.priceBook() {
		if p.SKU == sku {
			return p.Status == products.StatusLive
		}
	}
	return products.Buyable(sku)
}

// POST /api/billing/checkout {sku, period} -> a platform Razorpay order.
func (s *Server) billingCheckout(w http.ResponseWriter, r *http.Request) {
	if s.billing == nil {
		writeErr(w, http.StatusServiceUnavailable, errPaymentsOff)
		return
	}
	wsID := workspaceFromCtx(r.Context())
	if wsID == "" {
		writeErr(w, http.StatusBadRequest, errorString("no workspace"))
		return
	}
	var body struct {
		Sku    string `json:"sku"`
		Period string `json:"period"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	sku := products.SKU(body.Sku)
	// The pet shop service is admin-granted only, whatever its price-book status:
	// its entitlement is the tools' real on/off switch (PET_API.md "Gating").
	if sku == products.PetShop {
		writeErr(w, http.StatusBadRequest, errorString("the pet shop service is not sold self-serve yet — contact SmartSeller"))
		return
	}
	if !products.Valid(sku) || !s.buyable(sku) {
		writeErr(w, http.StatusBadRequest, errorString("this product is not purchasable yet"))
		return
	}
	period := checkoutPeriod(body.Period)
	if !s.checkoutAllowed(w, wsID, sku, period) {
		return
	}
	notes := map[string]string{"workspace_id": wsID, "sku": string(sku), "period": period}
	email := emailFromCtx(r.Context())

	// Monthly = autopay (a recurring Razorpay subscription). Quarterly and
	// yearly = a one-time order for the term's total (no autopay).
	if period == products.PeriodMonthly {
		amount := s.monthlyRate(sku) // per-cycle charge, server-set
		if amount < 100 {
			writeErr(w, http.StatusBadRequest, errorString("invalid amount"))
			return
		}
		ref := fmt.Sprintf("sub_%s_monthly_%d", sku, time.Now().UnixNano())
		intent, err := s.billing.CreateSubscription(r.Context(), payment.Subscription{
			Ref: ref, AmountPaise: amount, Currency: "INR", Customer: email,
			PlanName: "SmartSeller " + string(sku), TotalCount: 120, Notes: notes,
		})
		if err != nil {
			s.log.Error("billing checkout: create subscription failed", "sku", sku, "error", err)
			writeErr(w, http.StatusBadGateway, errorString("Payment is temporarily unavailable. Please try again in a moment."))
			return
		}
		subID, _ := intent.Params["razorpay_subscription_id"].(string)
		if !s.saveCheckoutIntent(w, bot.BillingIntent{RazorpayID: subID, WorkspaceID: wsID, Kind: bot.IntentKindPlan, SKU: string(sku), Period: period, AmountPaise: amount}) {
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"mode": "subscription", "ref": ref, "amount": amount, "currency": "INR",
			"key_id":                   intent.Params["key_id"],
			"razorpay_subscription_id": subID,
		})
		return
	}

	// One-time plans: the 3-month package or the yearly plan (both stored as totals).
	amount := s.productAmount(sku, period)
	if amount < 100 {
		writeErr(w, http.StatusBadRequest, errorString("this plan isn't available for this product"))
		return
	}
	ref := fmt.Sprintf("sub_%s_%s_%d", sku, period, time.Now().UnixNano())
	intent, err := s.billing.CreateIntent(r.Context(), payment.Order{
		Ref: ref, Amount: amount, Currency: "INR", Customer: email,
		// Echoed back in the order.paid webhook so it can map the payment to us.
		Notes: notes,
	})
	if err != nil {
		// Most often a misconfigured platform key (Razorpay 401). Log the real cause
		// for the operator; show the user a clean, non-alarming message.
		s.log.Error("billing checkout: create order failed", "sku", sku, "error", err)
		writeErr(w, http.StatusBadGateway, errorString("Payment is temporarily unavailable. Please try again in a moment."))
		return
	}
	orderID, _ := intent.Params["razorpay_order_id"].(string)
	if !s.saveCheckoutIntent(w, bot.BillingIntent{RazorpayID: orderID, WorkspaceID: wsID, Kind: bot.IntentKindPlan, SKU: string(sku), Period: period, AmountPaise: amount}) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"mode": "order", "ref": ref, "amount": amount, "currency": "INR",
		"key_id":            intent.Params["key_id"],
		"razorpay_order_id": orderID,
	})
}

// saveCheckoutIntent records what the server is charging for this Razorpay id, so
// verification never trusts the browser's claim of what was bought. Writes the
// error response and returns false on failure.
func (s *Server) saveCheckoutIntent(w http.ResponseWriter, in bot.BillingIntent) bool {
	q, ok := s.quotaStore()
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, errorString("requires Postgres"))
		return false
	}
	if in.RazorpayID == "" {
		s.log.Error("billing checkout: provider returned no order/subscription id")
		writeErr(w, http.StatusBadGateway, errorString("Payment is temporarily unavailable. Please try again in a moment."))
		return false
	}
	if err := q.SaveBillingIntent(in); err != nil {
		s.log.Error("billing checkout: save intent failed", "error", err)
		writeErr(w, http.StatusInternalServerError, errorString("couldn't start checkout — please try again"))
		return false
	}
	return true
}

// msgPlanChangedDuringCancel: a cancel whose row moved to another plan
// (a payment applied) while Razorpay was cancelling.
const msgPlanChangedDuringCancel = "Your plan changed while we were cancelling it. Refresh Subscriptions to see your current plan."

// cancelFlagStore marks the owner's cancel at the cycle end on the row still
// linked to the subscription (bot.PostgresStore).
type cancelFlagStore interface {
	MarkCancelAtPeriodEnd(workspaceID string, sku products.SKU, subID string) error
}

// checkoutPeriod is the term a checkout buys: monthly, quarterly, else yearly.
func checkoutPeriod(period string) string {
	if period == products.PeriodMonthly || period == "quarterly" {
		return period
	}
	return "yearly"
}

// msgNoCheckout: a verify whose ids match no checkout of this workspace.
const msgNoCheckout = "this payment doesn't match a checkout on your account — please start again from Subscriptions"

const (
	// billingVerifyTimeout bounds one verify: the gateway signature check
	// (payment client timeout) plus applying the plan (planApplyTimeout).
	billingVerifyTimeout = 45 * time.Second
	msgVerifyTooMany     = "Too many payment checks at once — please wait a minute and refresh Subscriptions."
)

// billingVerifyRL: verifies per workspace per minute. An owner sends one per
// payment; a burst only queues on the workspace's plan-apply lock.
var billingVerifyRL = newRateLimiter(10, time.Minute)

// POST /api/billing/verify {razorpay_order_id | razorpay_subscription_id,
// razorpay_payment_id, razorpay_signature} -> verify the signature and apply
// the plan. Exactly ONE Razorpay id is accepted; the checkout record it names
// decides everything else (product, term, order or subscription path), and
// only that id is verified and applied. A replay of an applied checkout
// answers 200 and writes nothing.
func (s *Server) billingVerify(w http.ResponseWriter, r *http.Request) {
	if s.billing == nil {
		writeErr(w, http.StatusServiceUnavailable, errorString("billing is not configured"))
		return
	}
	es, ok := s.entitlementStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeErr(w, http.StatusServiceUnavailable, errorString("requires Postgres"))
		return
	}
	if !billingVerifyRL.allow(wsID) {
		writeErr(w, http.StatusTooManyRequests, errorString(msgVerifyTooMany))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), billingVerifyTimeout)
	defer cancel()
	r = r.WithContext(ctx)
	var body struct {
		RazorpayOrderID        string `json:"razorpay_order_id"`
		RazorpayPaymentID      string `json:"razorpay_payment_id"`
		RazorpaySubscriptionID string `json:"razorpay_subscription_id"`
		RazorpaySignature      string `json:"razorpay_signature"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	// One id only, and it must be the kind its checkout record says: a paid
	// order can't be applied under another checkout, nor a subscription linked
	// through an order's record.
	viaSubscription := body.RazorpaySubscriptionID != ""
	razorpayID := body.RazorpayOrderID
	if viaSubscription {
		razorpayID = body.RazorpaySubscriptionID
	}
	in, found := s.planIntent(wsID, razorpayID, nil)
	if !found || (body.RazorpayOrderID != "" && viaSubscription) || viaSubscription != (in.Period == products.PeriodMonthly) {
		writeErr(w, http.StatusBadRequest, errorString(msgNoCheckout))
		return
	}
	verify := func() (payment.Result, error) {
		if viaSubscription { // its first payment is signed payment_id|subscription_id
			return s.billing.VerifySubscription(r.Context(), map[string]any{
				"razorpay_payment_id": body.RazorpayPaymentID, "razorpay_subscription_id": in.RazorpayID,
				"razorpay_signature": body.RazorpaySignature,
			})
		}
		return s.billing.Verify(r.Context(), in.RazorpayID, map[string]any{
			"razorpay_order_id": in.RazorpayID, "razorpay_payment_id": body.RazorpayPaymentID,
			"razorpay_signature": body.RazorpaySignature,
		})
	}
	res, err := verify()
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	if !res.Paid { // signature mismatch or missing fields: never mark as paid
		writeErr(w, http.StatusBadRequest, errorString("payment could not be verified"))
		return
	}
	out, err := s.applyPlan(r.Context(), es, paidPlan{in: in, paymentRef: body.RazorpayPaymentID, end: planEnd(in.Period, time.Now())})
	switch {
	case err != nil:
		writeErr(w, http.StatusInternalServerError, errorString(msgPaidNotApplied))
	case out == planSuperseded:
		writeErr(w, http.StatusConflict, errorString(msgPlanSuperseded))
	case out == planCovered:
		writeErr(w, http.StatusConflict, errorString(msgPlanCoveredByOn))
	case out == planPaidTerm:
		writeErr(w, http.StatusConflict, errorString(msgPlanPaidTerm))
	default:
		cur, err := products.EntitlementFor(es, wsID, products.SKU(in.SKU))
		if err != nil { // applied; only the state echoed back is missing
			s.log.Warn("billing verify: entitlement read after apply failed", "ws", wsID, "sku", in.SKU, "error", err)
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sku": in.SKU, "state": string(cur.State),
			"applied": out == planApplied})
	}
}

// POST /api/billing/cancel {sku} — cancel a monthly autopay subscription at the
// end of the current paid cycle. The product stays live until current_period_end
// (the customer keeps the month they paid for); the subscription.cancelled/
// completed webhook then flips it to canceled. Yearly one-time plans have no
// subscription to cancel — they simply expire at their period end.
func (s *Server) billingCancel(w http.ResponseWriter, r *http.Request) {
	if s.billing == nil {
		writeErr(w, http.StatusServiceUnavailable, errorString("billing is not configured"))
		return
	}
	es, ok := s.entitlementStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeErr(w, http.StatusServiceUnavailable, errorString("requires Postgres"))
		return
	}
	var body struct {
		Sku string `json:"sku"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	sku := products.SKU(body.Sku)
	flags, ok := es.(cancelFlagStore)
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, errorString("requires Postgres"))
		return
	}
	ent, err := products.EntitlementFor(es, wsID, sku)
	if err != nil {
		s.serverErr(w, "couldn't cancel right now — please try again", err)
		return
	}
	if ent.RazorpaySubscriptionID == "" {
		writeErr(w, http.StatusBadRequest, errorString("this plan doesn't auto-renew — there's nothing to cancel"))
		return
	}
	if !products.Live(ent.State) {
		writeErr(w, http.StatusBadRequest, errorString("this plan isn't active"))
		return
	}
	if err := s.billing.CancelSubscription(r.Context(), ent.RazorpaySubscriptionID); err != nil {
		s.log.Error("billing cancel: razorpay cancel failed", "sku", sku, "sub", ent.RazorpaySubscriptionID, "error", err)
		writeErr(w, http.StatusBadGateway, errorString("Couldn't cancel right now. Please try again in a moment."))
		return
	}
	// Only the flag, and only while the row still carries the subscription
	// just cancelled: a purchase applied meanwhile (which cancelled it now and
	// linked its own) must not be overwritten.
	switch err := flags.MarkCancelAtPeriodEnd(wsID, sku, ent.RazorpaySubscriptionID); {
	case errors.Is(err, products.ErrAutopayRunning):
		s.log.Warn("billing cancel: the plan changed during the cancel; row left as is", "ws", wsID, "sku", sku,
			"sub", ent.RazorpaySubscriptionID)
		writeErr(w, http.StatusConflict, errorString(msgPlanChangedDuringCancel))
		return
	case err != nil:
		s.serverErr(w, "couldn't cancel right now — please try again", err)
		return
	}
	s.log.Info("billing cancel: subscription set to cancel at cycle end", "ws", wsID, "sku", sku, "sub", ent.RazorpaySubscriptionID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sku": string(sku), "cancel_at_period_end": true})
}
