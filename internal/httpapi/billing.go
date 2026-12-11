package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/payment"
	"github.com/memaddev/wabot/internal/products"
)

// activateBilling marks a product live for a workspace after a verified payment.
// Idempotent: if the workspace is already active on this exact Razorpay order it
// does nothing — so the browser callback (/billing/verify) AND the server webhook
// can both fire safely without double-charging the ledger or resetting the period.
func (s *Server) activateBilling(es products.Store, wsID string, sku products.SKU, period, orderID, paymentID string, amountPaise int64) (bool, error) {
	if orderID != "" {
		ents, _ := es.Entitlements(wsID)
		for _, e := range ents {
			if e.SKU == sku && e.State == products.StateActive && e.RazorpayOrderID == orderID {
				return false, nil // already processed this order
			}
		}
	}
	end := time.Now().AddDate(0, 0, 30)
	switch period {
	case "yearly":
		end = time.Now().AddDate(1, 0, 0)
	case "quarterly":
		end = time.Now().AddDate(0, 3, 0)
	}
	if err := es.SetEntitlement(wsID, products.Entitlement{
		SKU: sku, State: products.StateActive, Period: period,
		CurrentPeriodEnd: end.Format(time.RFC3339), RazorpayOrderID: orderID,
	}); err != nil {
		return false, err
	}
	_ = es.LogBilling(wsID, products.BillingEvent{
		SKU: sku, Kind: "purchase", AmountPaise: amountPaise, Period: period, RazorpayRef: paymentID,
	})
	return true, nil
}

// activateSubscription marks a monthly-autopay product active after the first
// subscription payment. Idempotent on the subscription id (re-verifying just
// re-asserts active). Period end = +1 month (the next charge); the webhook
// extends it on each subscription.charged.
func (s *Server) activateSubscription(es products.Store, wsID string, sku products.SKU, subID string, amountPaise int64) error {
	if subID != "" {
		ents, _ := es.Entitlements(wsID)
		for _, e := range ents {
			if e.SKU == sku && e.State == products.StateActive && e.RazorpaySubscriptionID == subID {
				return nil // already active on this subscription
			}
		}
	}
	end := time.Now().AddDate(0, 1, 0)
	if err := es.SetEntitlement(wsID, products.Entitlement{
		SKU: sku, State: products.StateActive, Period: "monthly",
		CurrentPeriodEnd: end.Format(time.RFC3339), RazorpaySubscriptionID: subID,
	}); err != nil {
		return err
	}
	_ = es.LogBilling(wsID, products.BillingEvent{
		SKU: sku, Kind: "purchase", AmountPaise: amountPaise, Period: "monthly", RazorpayRef: subID,
	})
	return nil
}

// setEntitlementState flips the state of the row still linked to subID (strict
// compare, so it can never touch a grant written since), keeping period and end.
// unlink also clears the subscription id: a subscription Razorpay ended
// (cancelled, completed) no longer blocks a new checkout. A row no longer linked
// to subID is left alone (logged; the webhook still acks).
func (s *Server) setEntitlementState(es products.Store, wsID string, sku products.SKU, subID string, state products.State, unlink bool) error {
	err := es.SetSubscriptionState(wsID, sku, subID, state, unlink)
	if errors.Is(err, products.ErrAutopayRunning) {
		s.log.Warn("billing webhook: row moved off the subscription before the write", "ws", wsID, "sku", sku, "sub", subID, "state", state)
		return nil
	}
	return err
}

// Subscription go-live billing (PRODUCTS_PLAN S4). The user pays SmartSeller via
// the PLATFORM Razorpay account (env keys) to flip a product test -> active.
// Server-authoritative throughout: the amount is read from the price book (never
// the client) and the payment is confirmed by Razorpay signature, never a client
// flag. One-time period purchase MVP (manual renew); auto-renew is an S5 add-on.

// productAmount returns the charge (paise) for sku/period from the live price book.
// Both stored prices are PER-MONTH rates. The monthly plan charges MonthlyPaise
// each month (autopay); the yearly plan is a ONE-TIME charge of the discounted
// per-month rate × 12 (no autopay).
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
	if !s.checkoutAllowed(w, wsID, sku) {
		return
	}
	notes := map[string]string{"workspace_id": wsID, "sku": string(sku), "period": body.Period}
	email := emailFromCtx(r.Context())

	// Monthly = autopay (a recurring Razorpay subscription). Yearly = a one-time
	// order for the discounted per-month rate × 12 (no autopay).
	if body.Period == "monthly" {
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
		if !s.saveCheckoutIntent(w, bot.BillingIntent{RazorpayID: subID, WorkspaceID: wsID, Kind: "plan", SKU: string(sku), Period: "monthly", AmountPaise: amount}) {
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
	period := body.Period
	if period != "quarterly" {
		period = "yearly"
	}
	amount := s.productAmount(sku, period)
	if amount < 100 {
		writeErr(w, http.StatusBadRequest, errorString("this plan isn't available for this product"))
		return
	}
	ref := fmt.Sprintf("sub_%s_%s_%d", sku, period, time.Now().UnixNano())
	notes["period"] = period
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
	if !s.saveCheckoutIntent(w, bot.BillingIntent{RazorpayID: orderID, WorkspaceID: wsID, Kind: "plan", SKU: string(sku), Period: period, AmountPaise: amount}) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"mode": "order", "ref": ref, "amount": amount, "currency": "INR",
		"key_id":            intent.Params["key_id"],
		"razorpay_order_id": orderID,
	})
}

// Checkout refusals (409): a second charge for something already covered.
const (
	msgAlreadyOnAutopay = "You already pay monthly for this. Cancel it on Billing first, or wait until it ends."
	msgOpenEndedGrant   = "SmartSeller has already turned this on for you with no end date, so there is nothing to pay. Contact SmartSeller if that's not right."
)

// checkoutAllowed refuses (409) a checkout for sku while the workspace's row
// still has a running monthly autopay: live (active, or past_due after a halt,
// where the owner can cancel) and not set to end at the cycle end. A second
// subscription, or a one-time plan over it, would charge twice. A row Razorpay
// ended (canceled) never blocks. It also refuses a row live with no end date
// (an admin lifetime grant a paid plan would only shorten). Writes the
// response and returns false when refused.
func (s *Server) checkoutAllowed(w http.ResponseWriter, wsID string, sku products.SKU) bool {
	es, ok := s.entitlementStore()
	if !ok {
		return true
	}
	cur, err := products.EntitlementFor(es, wsID, sku)
	switch {
	case err != nil:
		s.serverErr(w, "couldn't start checkout — please try again", err)
		return false
	case products.Live(cur.State) && products.RunningSubscription(cur) != "":
		writeErr(w, http.StatusConflict, errorString(msgAlreadyOnAutopay))
		return false
	case openEndedGrant(cur):
		writeErr(w, http.StatusConflict, errorString(msgOpenEndedGrant))
		return false
	}
	return true
}

// openEndedGrant: e is live with no end date (an admin lifetime grant).
func openEndedGrant(e products.Entitlement) bool {
	return products.Live(e.State) && e.CurrentPeriodEnd == ""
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

// planIntentFor loads the checkout record for a Razorpay id and confirms it is a
// plan bought by THIS workspace. The product and period come from here, never
// from the request body.
func (s *Server) planIntentFor(wsID, razorpayID string) (bot.BillingIntent, bool) {
	q, ok := s.quotaStore()
	if !ok || razorpayID == "" {
		return bot.BillingIntent{}, false
	}
	in, err := q.BillingIntent(razorpayID)
	if err != nil || in.Kind != "plan" || in.WorkspaceID != wsID || !products.Valid(products.SKU(in.SKU)) {
		return bot.BillingIntent{}, false
	}
	return in, true
}

// POST /api/billing/verify {sku, period, razorpay_order_id, razorpay_payment_id,
// razorpay_signature} -> verify the signature and flip the product to active.
// Idempotent: re-verifying just re-asserts active.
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
	var body struct {
		Sku                    string `json:"sku"`
		Period                 string `json:"period"`
		RazorpayOrderID        string `json:"razorpay_order_id"`
		RazorpayPaymentID      string `json:"razorpay_payment_id"`
		RazorpaySubscriptionID string `json:"razorpay_subscription_id"`
		RazorpaySignature      string `json:"razorpay_signature"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	// What was bought comes from the server's checkout record, never the body: a
	// cheap plan's payment can't activate a dearer one, and one workspace's payment
	// can't activate another's.
	razorpayID := body.RazorpayOrderID
	if body.Period == "monthly" {
		razorpayID = body.RazorpaySubscriptionID
	}
	in, found := s.planIntentFor(wsID, razorpayID)
	if !found {
		writeErr(w, http.StatusBadRequest, errorString("this payment doesn't match a checkout on your account — please start again from Subscriptions"))
		return
	}
	sku := products.SKU(in.SKU)

	// Monthly = autopay subscription; its first payment is signed
	// payment_id|subscription_id. Yearly = a one-time order.
	if in.Period == "monthly" {
		res, err := s.billing.VerifySubscription(r.Context(), map[string]any{
			"razorpay_payment_id":      body.RazorpayPaymentID,
			"razorpay_subscription_id": body.RazorpaySubscriptionID,
			"razorpay_signature":       body.RazorpaySignature,
		})
		if err != nil {
			writeErr(w, http.StatusBadGateway, err)
			return
		}
		if !res.Paid {
			writeErr(w, http.StatusBadRequest, errorString("payment could not be verified"))
			return
		}
		if err := s.activateSubscription(es, wsID, sku, body.RazorpaySubscriptionID, in.AmountPaise); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sku": string(sku), "state": "active"})
		return
	}

	res, err := s.billing.Verify(r.Context(), body.RazorpayOrderID, map[string]any{
		"razorpay_order_id":   body.RazorpayOrderID,
		"razorpay_payment_id": body.RazorpayPaymentID,
		"razorpay_signature":  body.RazorpaySignature,
	})
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	if !res.Paid {
		// Signature mismatch / missing fields — never mark as paid.
		writeErr(w, http.StatusBadRequest, errorString("payment could not be verified"))
		return
	}
	if _, err := s.activateBilling(es, wsID, sku, in.Period, body.RazorpayOrderID, body.RazorpayPaymentID, in.AmountPaise); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sku": string(sku), "state": "active"})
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
	ents, err := es.Entitlements(wsID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	var ent *products.Entitlement
	for i := range ents {
		if ents[i].SKU == sku {
			ent = &ents[i]
			break
		}
	}
	if ent == nil || ent.RazorpaySubscriptionID == "" {
		writeErr(w, http.StatusBadRequest, errorString("this plan doesn't auto-renew — there's nothing to cancel"))
		return
	}
	if ent.State != products.StateActive && ent.State != products.StatePastDue {
		writeErr(w, http.StatusBadRequest, errorString("this plan isn't active"))
		return
	}
	if err := s.billing.CancelSubscription(r.Context(), ent.RazorpaySubscriptionID); err != nil {
		s.log.Error("billing cancel: razorpay cancel failed", "sku", sku, "sub", ent.RazorpaySubscriptionID, "error", err)
		writeErr(w, http.StatusBadGateway, errorString("Couldn't cancel right now. Please try again in a moment."))
		return
	}
	ent.CancelAtPeriodEnd = true
	if err := es.SetEntitlement(wsID, *ent); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.log.Info("billing cancel: subscription set to cancel at cycle end", "ws", wsID, "sku", sku, "sub", ent.RazorpaySubscriptionID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sku": string(sku), "cancel_at_period_end": true})
}

// POST /public/billing/webhook — Razorpay server-to-server confirmation for PLATFORM
// subscription payments. Authoritative + browser-independent: if a customer pays but
// closes the tab before the verify callback, this still activates their product.
// Signature-verified against RAZORPAY_WEBHOOK_SECRET; idempotent via activateBilling.
func (s *Server) billingWebhook(w http.ResponseWriter, r *http.Request) {
	es, ok := s.entitlementStore()
	if !ok {
		w.WriteHeader(http.StatusOK) // file/dev mode — nothing to do
		return
	}
	if s.billingWebhookSecret == "" {
		writeErr(w, http.StatusBadRequest, errorString("billing webhook not configured"))
		return
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if !payment.VerifyWebhookSignature(body, r.Header.Get("X-Razorpay-Signature"), s.billingWebhookSecret) {
		writeErr(w, http.StatusUnauthorized, errorString("bad signature"))
		return
	}
	var evt struct {
		Event   string `json:"event"`
		Payload struct {
			Order struct {
				Entity struct {
					ID     string            `json:"id"`
					Amount int64             `json:"amount"`
					Notes  map[string]string `json:"notes"`
				} `json:"entity"`
			} `json:"order"`
			Payment struct {
				Entity struct {
					ID     string `json:"id"`
					Amount int64  `json:"amount"`
				} `json:"entity"`
			} `json:"payment"`
			Subscription struct {
				Entity struct {
					ID         string            `json:"id"`
					Notes      map[string]string `json:"notes"`
					CurrentEnd int64             `json:"current_end"`
					PaidCount  int               `json:"paid_count"`
				} `json:"entity"`
			} `json:"subscription"`
		} `json:"payload"`
	}
	_ = json.Unmarshal(body, &evt)

	switch evt.Event {
	case "order.paid":
		// Yearly one-time confirmation — browser-independent (fires even if the tab closed).
		n := evt.Payload.Order.Entity.Notes
		if n["sku"] == skuMessagePack {
			s.creditMessagePackFromWebhook(w, evt.Payload.Order.Entity.ID)
			return
		}
		wsID, sku, period := n["workspace_id"], products.SKU(n["sku"]), n["period"]
		if wsID == "" || !products.Valid(sku) {
			w.WriteHeader(http.StatusOK) // not one of ours / can't map — ack to stop retries
			return
		}
		activated, err := s.activateBilling(es, wsID, sku, period, evt.Payload.Order.Entity.ID, evt.Payload.Payment.Entity.ID, evt.Payload.Order.Entity.Amount)
		if err != nil {
			// Return 500 so Razorpay retries the webhook later.
			s.log.Error("billing webhook: activation failed", "ws", wsID, "sku", sku, "error", err)
			writeErr(w, http.StatusInternalServerError, errorString("activation failed"))
			return
		}
		if activated {
			s.log.Info("billing webhook: product activated", "ws", wsID, "sku", sku, "order", evt.Payload.Order.Entity.ID)
		}

	case "subscription.charged", "subscription.activated", "subscription.authenticated":
		// Each successful monthly autopay charge — activate + extend to the cycle end.
		sub := evt.Payload.Subscription.Entity
		wsID, sku := sub.Notes["workspace_id"], products.SKU(sub.Notes["sku"])
		if wsID == "" || !products.Valid(sku) {
			w.WriteHeader(http.StatusOK)
			return
		}
		// A renewal (or a bare activation) only counts for the subscription the
		// entitlement is linked to; a first charge is a fresh purchase and links
		// it, unless the row is a live grant with no end (an admin comp), which a
		// monthly plan would only shorten.
		var keep bool
		var err error
		if firstCharge := evt.Event == "subscription.charged" && sub.PaidCount <= 1; firstCharge {
			keep, err = s.liveOpenEndedGrant(es, wsID, sku)
		} else {
			var owns bool
			owns, err = s.subscriptionOwnsEntitlement(es, wsID, sku, sub.ID, evt.Event)
			keep = !owns
		}
		if err != nil {
			writeErr(w, http.StatusInternalServerError, errorString("activation failed")) // Razorpay retries
			return
		}
		if keep {
			w.WriteHeader(http.StatusOK)
			return
		}
		end := time.Now().AddDate(0, 1, 0)
		if sub.CurrentEnd > 0 {
			end = time.Unix(sub.CurrentEnd, 0)
		}
		// SET (not increment) the end, so a retried webhook is idempotent.
		if err := es.SetEntitlement(wsID, products.Entitlement{
			SKU: sku, State: products.StateActive, Period: "monthly",
			CurrentPeriodEnd: end.Format(time.RFC3339), RazorpaySubscriptionID: sub.ID,
		}); err != nil {
			s.log.Error("billing webhook: subscription activation failed", "ws", wsID, "sku", sku, "error", err)
			writeErr(w, http.StatusInternalServerError, errorString("activation failed"))
			return
		}
		// Log renewals only — the FIRST charge is logged as a purchase by /billing/verify.
		if evt.Event == "subscription.charged" && sub.PaidCount > 1 && evt.Payload.Payment.Entity.ID != "" {
			_ = es.LogBilling(wsID, products.BillingEvent{
				SKU: sku, Kind: "renewal", AmountPaise: evt.Payload.Payment.Entity.Amount, Period: "monthly", RazorpayRef: evt.Payload.Payment.Entity.ID,
			})
		}
		s.log.Info("billing webhook: subscription charged", "ws", wsID, "sku", sku, "sub", sub.ID, "paid_count", sub.PaidCount)

	case "subscription.halted", "subscription.pending":
		// Autopay failed / mandate issue → past_due (grace; nothing is deleted).
		sub := evt.Payload.Subscription.Entity
		if wsID, sku := sub.Notes["workspace_id"], products.SKU(sub.Notes["sku"]); wsID != "" && products.Valid(sku) {
			owns, err := s.subscriptionOwnsEntitlement(es, wsID, sku, sub.ID, evt.Event)
			if err != nil {
				writeErr(w, http.StatusInternalServerError, errorString("webhook failed")) // Razorpay retries
				return
			}
			if !owns {
				break
			}
			if err := s.setEntitlementState(es, wsID, sku, sub.ID, products.StatePastDue, false); err != nil {
				s.log.Error("billing webhook: past_due failed", "sub", sub.ID, "error", err)
			}
		}

	case "subscription.cancelled", "subscription.completed":
		sub := evt.Payload.Subscription.Entity
		if wsID, sku := sub.Notes["workspace_id"], products.SKU(sub.Notes["sku"]); wsID != "" && products.Valid(sku) {
			owns, err := s.subscriptionOwnsEntitlement(es, wsID, sku, sub.ID, evt.Event)
			if err != nil {
				writeErr(w, http.StatusInternalServerError, errorString("webhook failed")) // Razorpay retries
				return
			}
			if !owns {
				break
			}
			if err := s.setEntitlementState(es, wsID, sku, sub.ID, products.StateCanceled, true); err != nil {
				s.log.Error("billing webhook: cancel failed", "sub", sub.ID, "error", err)
			}
		}
	}
	w.WriteHeader(http.StatusOK) // ack everything else so Razorpay stops retrying
}

// subscriptionOwnsEntitlement reports whether the workspace's sku row is a
// monthly autopay row linked to this Razorpay subscription. Events of any other subscription (an old one
// still firing after the row moved to a trial, an admin grant or a new plan)
// must not change the row; the caller acks them.
func (s *Server) subscriptionOwnsEntitlement(es products.Store, wsID string, sku products.SKU, subID, event string) (bool, error) {
	ents, err := es.Entitlements(wsID)
	if err != nil {
		s.log.Error("billing webhook: entitlement lookup failed", "ws", wsID, "sku", sku, "sub", subID, "error", err)
		return false, err
	}
	for _, e := range ents {
		if e.SKU == sku && e.Period == products.PeriodMonthly && subID != "" && e.RazorpaySubscriptionID == subID {
			return true, nil
		}
	}
	s.log.Warn("billing webhook: ignored event of a subscription the entitlement is not linked to",
		"event", event, "ws", wsID, "sku", sku, "sub", subID)
	return false, nil
}

// liveOpenEndedGrant reports whether the workspace's sku row is live with no
// end date (an admin grant); a first autopay charge then leaves it alone.
func (s *Server) liveOpenEndedGrant(es products.Store, wsID string, sku products.SKU) (bool, error) {
	ents, err := es.Entitlements(wsID)
	if err != nil {
		s.log.Error("billing webhook: entitlement lookup failed", "ws", wsID, "sku", sku, "error", err)
		return false, err
	}
	for _, e := range ents {
		if e.SKU == sku && openEndedGrant(e) {
			s.log.Warn("billing webhook: first charge kept the live grant with no end date", "ws", wsID, "sku", sku)
			return true, nil
		}
	}
	return false, nil
}

// creditMessagePackFromWebhook credits a paid message pack from order.paid — the
// browser-independent path (fires even if the tab closed before verify). The packs
// come from the server's checkout record; idempotent with /billing/messages/verify.
func (s *Server) creditMessagePackFromWebhook(w http.ResponseWriter, orderID string) {
	q, ok := s.quotaStore()
	if !ok {
		w.WriteHeader(http.StatusOK)
		return
	}
	in, err := q.BillingIntent(orderID)
	if err != nil || in.Kind != skuMessagePack {
		s.log.Warn("billing webhook: message pack order has no checkout record", "order", orderID)
		w.WriteHeader(http.StatusOK) // can't map — ack to stop retries
		return
	}
	if err := s.creditMessagePack(q, in); err != nil {
		writeErr(w, http.StatusInternalServerError, errorString("credit failed")) // Razorpay retries
		return
	}
	w.WriteHeader(http.StatusOK)
}
