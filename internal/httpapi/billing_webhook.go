package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/payment"
	"github.com/memaddev/wabot/internal/products"
)

// webhookSubscription is the subscription entity of a Razorpay event.
type webhookSubscription struct {
	ID         string            `json:"id"`
	Notes      map[string]string `json:"notes"`
	CurrentEnd int64             `json:"current_end"`
	PaidCount  int               `json:"paid_count"`
}

// webhookPayment is the payment entity of a Razorpay event.
type webhookPayment struct {
	ID        string `json:"id"`
	Amount    int64  `json:"amount"`
	CreatedAt int64  `json:"created_at"` // unix seconds
}

// paidAt is when the payment was made: its created_at, else (absent, or
// ahead of the clock) now. A retried webhook buys the same term as the first.
func (p webhookPayment) paidAt(now time.Time) time.Time {
	if p.CreatedAt <= 0 {
		return now
	}
	if at := time.Unix(p.CreatedAt, 0); at.Before(now) {
		return at
	}
	return now
}

// POST /public/billing/webhook — Razorpay server-to-server confirmation for PLATFORM
// subscription payments. Authoritative + browser-independent: if a customer pays but
// closes the tab before the verify callback, this still activates their product.
// Signature-verified against RAZORPAY_WEBHOOK_SECRET; a paid plan is applied once
// (applyPlan), whichever of this and /billing/verify comes first.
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
				Entity webhookPayment `json:"entity"`
			} `json:"payment"`
			Subscription struct {
				Entity webhookSubscription `json:"entity"`
			} `json:"subscription"`
		} `json:"payload"`
	}
	_ = json.Unmarshal(body, &evt)

	switch evt.Event {
	case "order.paid":
		// A one-time plan (or message pack), browser-independent.
		o := evt.Payload.Order.Entity
		if o.Notes["sku"] == skuMessagePack {
			s.creditMessagePackFromWebhook(w, o.ID)
			return
		}
		s.webhookOrderPaid(r.Context(), w, es, o.ID, o.Notes, evt.Payload.Payment.Entity, o.Amount)
		return

	case "subscription.charged", "subscription.activated", "subscription.authenticated":
		s.webhookSubscriptionCharged(r.Context(), w, es, evt.Event, evt.Payload.Subscription.Entity, evt.Payload.Payment.Entity)
		return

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
				writeErr(w, http.StatusInternalServerError, errorString("webhook failed")) // Razorpay retries
				return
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
				writeErr(w, http.StatusInternalServerError, errorString("webhook failed")) // Razorpay retries
				return
			}
		}
	}
	w.WriteHeader(http.StatusOK) // ack everything else so Razorpay stops retrying
}

// webhookOrderPaid applies a paid one-time plan order from its checkout record.
// An order with no plan checkout of that workspace is logged and acked.
func (s *Server) webhookOrderPaid(ctx context.Context, w http.ResponseWriter, es products.Store, orderID string, notes map[string]string, pay webhookPayment, amount int64) {
	wsID, sku := notes["workspace_id"], products.SKU(notes["sku"])
	if wsID == "" || !products.Valid(sku) {
		w.WriteHeader(http.StatusOK) // not one of ours / can't map — ack to stop retries
		return
	}
	in, ok := s.planIntent(wsID, orderID, &bot.BillingIntent{RazorpayID: orderID, WorkspaceID: wsID, Kind: bot.IntentKindPlan,
		SKU: string(sku), Period: notes["period"], AmountPaise: amount})
	if !ok || in.Period == products.PeriodMonthly {
		s.log.Error("billing webhook: a paid order matches no plan checkout", "ws", wsID, "sku", sku, "order", orderID)
		w.WriteHeader(http.StatusOK)
		return
	}
	if _, err := s.applyPlan(ctx, es, paidPlan{in: in, paymentRef: pay.ID, end: planEnd(in.Period, pay.paidAt(time.Now()))}); err != nil {
		writeErr(w, http.StatusInternalServerError, errorString("activation failed")) // Razorpay retries
		return
	}
	w.WriteHeader(http.StatusOK)
}

// webhookSubscriptionCharged handles a monthly autopay charge or activation.
// A first charge is the purchase (applyPlan; unless the row is a live grant
// with no end, an admin comp a monthly plan would only shorten). Anything else
// only refreshes the row still linked to this subscription (strict match).
func (s *Server) webhookSubscriptionCharged(ctx context.Context, w http.ResponseWriter, es products.Store, event string, sub webhookSubscription, pay webhookPayment) {
	wsID, sku := sub.Notes["workspace_id"], products.SKU(sub.Notes["sku"])
	if wsID == "" || !products.Valid(sku) {
		w.WriteHeader(http.StatusOK)
		return
	}
	end := planEnd(products.PeriodMonthly, pay.paidAt(time.Now()))
	if sub.CurrentEnd > 0 {
		end = time.Unix(sub.CurrentEnd, 0)
	}
	next := products.Entitlement{SKU: sku, State: products.StateActive, Period: products.PeriodMonthly,
		CurrentPeriodEnd: end.Format(time.RFC3339), RazorpaySubscriptionID: sub.ID}
	if event == "subscription.charged" && sub.PaidCount <= 1 {
		s.webhookFirstCharge(ctx, w, es, sub, pay, next, end)
		return
	}
	owns, err := s.subscriptionOwnsEntitlement(es, wsID, sku, sub.ID, event)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, errorString("activation failed")) // Razorpay retries
		return
	}
	if !owns {
		w.WriteHeader(http.StatusOK)
		return
	}
	if !ackLinked(w, s.writeLinked(es, wsID, next, event)) {
		return
	}
	if renewal := event == "subscription.charged" && pay.ID != ""; renewal {
		if err := es.LogBilling(wsID, products.BillingEvent{SKU: sku, Kind: products.KindRenewal, AmountPaise: pay.Amount,
			Period: products.PeriodMonthly, RazorpayRef: pay.ID}); err != nil {
			s.log.Error("billing webhook: renewal ledger row failed", "ws", wsID, "sku", sku, "payment", pay.ID, "error", err)
		}
	}
	s.log.Info("billing webhook: subscription charged", "ws", wsID, "sku", sku, "sub", sub.ID, "paid_count", sub.PaidCount)
}

// webhookFirstCharge applies a subscription's first charge from its checkout
// record; end is the period end it pays for. Already applied (by
// /billing/verify), it only refreshes the period end of the row still linked
// to this subscription.
func (s *Server) webhookFirstCharge(ctx context.Context, w http.ResponseWriter, es products.Store, sub webhookSubscription,
	pay webhookPayment, next products.Entitlement, end time.Time) {
	wsID := sub.Notes["workspace_id"]
	keep, err := s.liveOpenEndedGrant(es, wsID, next.SKU)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, errorString("activation failed"))
		return
	}
	if keep {
		w.WriteHeader(http.StatusOK)
		return
	}
	in, ok := s.planIntent(wsID, sub.ID, &bot.BillingIntent{RazorpayID: sub.ID, WorkspaceID: wsID, Kind: bot.IntentKindPlan,
		SKU: string(next.SKU), Period: products.PeriodMonthly, AmountPaise: pay.Amount})
	if !ok || in.Period != products.PeriodMonthly || in.SKU != string(next.SKU) {
		s.log.Error("billing webhook: a charged subscription matches no plan checkout", "ws", wsID, "sku", next.SKU, "sub", sub.ID)
		w.WriteHeader(http.StatusOK)
		return
	}
	out, err := s.applyPlan(ctx, es, paidPlan{in: in, paymentRef: pay.ID, end: end})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, errorString("activation failed")) // Razorpay retries
		return
	}
	if out == planReplay {
		ackLinked(w, s.writeLinked(es, wsID, next, "subscription.charged"))
		return
	}
	w.WriteHeader(http.StatusOK)
}

// writeLinked writes next over the row only while it is still linked to
// next's subscription (strict). A row that moved is logged and the error is
// products.ErrAutopayRunning (the caller acks); any other error is logged
// (the caller answers 500 so Razorpay retries).
func (s *Server) writeLinked(es products.Store, wsID string, next products.Entitlement, event string) error {
	err := es.SetEntitlementLinked(wsID, next, next.RazorpaySubscriptionID)
	switch {
	case errors.Is(err, products.ErrAutopayRunning):
		s.log.Warn("billing webhook: row no longer linked to the subscription; nothing written",
			"ws", wsID, "sku", next.SKU, "sub", next.RazorpaySubscriptionID, "event", event)
	case err != nil:
		s.log.Error("billing webhook: subscription write failed", "ws", wsID, "sku", next.SKU,
			"sub", next.RazorpaySubscriptionID, "error", err)
	}
	return err
}

// ackLinked answers a writeLinked result: 200 when written or the row moved,
// 500 otherwise. It reports whether the row was written.
func ackLinked(w http.ResponseWriter, err error) bool {
	if err != nil && !errors.Is(err, products.ErrAutopayRunning) {
		writeErr(w, http.StatusInternalServerError, errorString("activation failed")) // Razorpay retries
		return false
	}
	w.WriteHeader(http.StatusOK)
	return err == nil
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

// subscriptionOwnsEntitlement reports whether the workspace's sku row is a
// monthly autopay row linked to this Razorpay subscription. Events of any other subscription (an old one
// still firing after the row moved to a trial, an admin grant or a new plan)
// must not change the row; the caller acks them.
func (s *Server) subscriptionOwnsEntitlement(es products.Store, wsID string, sku products.SKU, subID, event string) (bool, error) {
	e, err := products.EntitlementFor(es, wsID, sku)
	if err != nil {
		s.log.Error("billing webhook: entitlement lookup failed", "ws", wsID, "sku", sku, "sub", subID, "error", err)
		return false, err
	}
	if e.SKU == sku && e.Period == products.PeriodMonthly && subID != "" && e.RazorpaySubscriptionID == subID {
		return true, nil
	}
	s.log.Warn("billing webhook: ignored event of a subscription the entitlement is not linked to",
		"event", event, "ws", wsID, "sku", sku, "sub", subID)
	return false, nil
}

// liveOpenEndedGrant reports whether the workspace's sku row is live with no
// end date (an admin grant); a first autopay charge then leaves it alone.
func (s *Server) liveOpenEndedGrant(es products.Store, wsID string, sku products.SKU) (bool, error) {
	e, err := products.EntitlementFor(es, wsID, sku)
	if err != nil {
		s.log.Error("billing webhook: entitlement lookup failed", "ws", wsID, "sku", sku, "error", err)
		return false, err
	}
	if e.SKU == sku && openEndedGrant(e) {
		s.log.Warn("billing webhook: first charge kept the live grant with no end date", "ws", wsID, "sku", sku)
		return true, nil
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
