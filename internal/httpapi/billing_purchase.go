package httpapi

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/products"
)

// Applying a confirmed plan payment (checkout verify, Razorpay webhook). The
// rules, in order:
//  1. A checkout is applied once (billing_intents.applied_at), in one
//     transaction with every write it makes, under a per-workspace lock: a
//     replayed verify or a retried webhook writes nothing, and two plans of one
//     workspace are decided one after the other.
//  2. The newest checkout wins. A payment for a checkout older than one already
//     applied for an overlapping product (the same SKU, a bundle that includes
//     it, or one it includes), or for a subscription SmartSeller already
//     cancelled, is a duplicate: not applied, its autopay cancelled, and a
//     refund owed (a refund_owed ledger row + an ERROR log).
//  3. Otherwise products.AutopayGuard.PaidSet writes it, cancelling what it
//     replaces; a bundle still billing that includes it, or a monthly plan
//     bought over a one-time plan still paid, makes it a duplicate too. A
//     one-time plan bought over time the product already has paid starts
//     where that time ends (products.ExtendPaidTerm), so none is lost; one
//     that would then end beyond the paid-ahead cap is a duplicate too.

// planIntentStore is the exactly-once surface over billing_intents
// (bot.PostgresStore).
type planIntentStore interface {
	ApplyPlanIntentOnce(ctx context.Context, razorpayID string, apply func(bot.PlanApplyStore) (string, error)) (bool, error)
}

// planSupersedeStore answers whether a checkout must not apply (rule 2).
type planSupersedeStore interface {
	PlanSuperseded(ctx context.Context, razorpayID string, skus []products.SKU) (superseded, cancelled bool, err error)
	PlanPaymentRecorded(ctx context.Context, razorpayID, paymentRef string) (bool, error)
}

// planOutcome is what applying one confirmed plan payment did.
type planOutcome int

const (
	planApplied    planOutcome = iota // the row now carries the purchase
	planReplay                        // applied before: nothing written
	planSuperseded                    // a newer checkout replaced it: not applied
	planCovered                       // a plan that includes it still bills: not applied
	planPaidTerm                      // paid ahead (a one-time plan still paid, or the cap): not applied
)

// intentOutcome is the billing_intents.outcome stamped for o.
func (o planOutcome) intentOutcome() string {
	if o == planApplied || o == planReplay {
		return bot.IntentApplied
	}
	return bot.IntentDiscarded
}

// Owner answers on /billing/verify for a payment that was not applied.
const (
	msgPaidNotApplied  = "Your payment went through, but we couldn't finish switching your plan on. We're retrying it automatically; contact SmartSeller if it isn't active within an hour."
	msgPlanSuperseded  = "A newer plan on your account replaced this one, so it was not applied and any autopay on it was stopped. Contact SmartSeller about this payment."
	msgPlanCoveredByOn = "Another plan on your account already includes this and is still billing, so it was not applied and any autopay on it was stopped. Contact SmartSeller about this payment."
	msgPlanPaidTerm    = "This product is already paid ahead, so this payment was not applied and any autopay on it was stopped. Contact SmartSeller about this payment."
)

// planApplyTimeout bounds applying one payment (verify or webhook): the
// workspace lock, the gateway cancels and the transaction.
const planApplyTimeout = 30 * time.Second

// paidPlan is one confirmed payment of a plan checkout.
type paidPlan struct {
	in         bot.BillingIntent
	paymentRef string    // Razorpay payment id, for the purchase ledger row
	end        time.Time // the period end the payment buys, counted from the payment (PaidSet extends it)
}

func (p paidPlan) sku() products.SKU { return products.SKU(p.in.SKU) }

func (p paidPlan) monthly() bool { return p.in.Period == products.PeriodMonthly }

// entitlement is the row the payment buys.
func (p paidPlan) entitlement() products.Entitlement {
	e := products.Entitlement{SKU: p.sku(), State: products.StateActive, Period: p.in.Period,
		CurrentPeriodEnd: p.end.Format(time.RFC3339)}
	if p.monthly() {
		e.RazorpaySubscriptionID = p.in.RazorpayID
	} else {
		e.RazorpayOrderID = p.in.RazorpayID
	}
	return e
}

// planEnd is the end of a term paid at paidAt (30 days for an unknown term).
func planEnd(period string, paidAt time.Time) time.Time {
	if m := products.TermMonths[period]; m > 0 {
		return paidAt.AddDate(0, m, 0)
	}
	return paidAt.AddDate(0, 0, 30)
}

// overlapping is sku plus every product that includes it or that it includes.
func overlapping(sku products.SKU) []products.SKU {
	out := []products.SKU{sku}
	for _, o := range append(products.Satisfies(sku), products.Covers(sku)...) {
		if o != sku {
			out = append(out, o)
		}
	}
	return out
}

// applyPlan applies p once (see the rules above). Every failure is logged
// here, once; the caller answers 5xx (Razorpay retries the webhook).
func (s *Server) applyPlan(ctx context.Context, es products.Store, p paidPlan) (planOutcome, error) {
	ctx, cancel := context.WithTimeout(ctx, planApplyTimeout)
	defer cancel()
	q, ok := s.store.(planIntentStore)
	if !ok { // file mode / in-memory stores keep no checkout records
		return s.applyPlanFirstTime(ctx, es, nil, p)
	}
	// One apply per workspace at a time in this process, before taking a
	// connection: payments queued behind a slow gateway cancel wait here, not
	// on a pooled connection other workspaces need.
	unlock, err := planApplyGate.lock(ctx, p.in.WorkspaceID)
	if err != nil {
		s.log.Error("billing: plan payment not applied yet (retried)", "ws", p.in.WorkspaceID, "sku", p.in.SKU,
			"paid_ref", p.in.RazorpayID, "error", err)
		return planReplay, err
	}
	defer unlock()
	out := planReplay
	_, err = q.ApplyPlanIntentOnce(ctx, p.in.RazorpayID, func(tx bot.PlanApplyStore) (string, error) {
		var err error
		out, err = s.applyPlanFirstTime(ctx, tx, tx, p)
		return out.intentOutcome(), err
	})
	if err != nil {
		out = planReplay
		s.log.Error("billing: plan payment not applied yet (retried)", "ws", p.in.WorkspaceID, "sku", p.in.SKU,
			"paid_ref", p.in.RazorpayID, "error", err)
	}
	return out, err
}

// applyPlanFirstTime decides and writes p on es (the intent's transaction
// when q is set; q nil = no checkout records, file mode).
func (s *Server) applyPlanFirstTime(ctx context.Context, es products.Store, q planSupersedeStore, p paidPlan) (planOutcome, error) {
	if q != nil {
		if recorded, err := q.PlanPaymentRecorded(ctx, p.in.RazorpayID, p.paymentRef); err != nil || recorded {
			return planReplay, err
		}
		superseded, cancelledByUs, err := q.PlanSuperseded(ctx, p.in.RazorpayID, overlapping(p.sku()))
		if err != nil {
			return planReplay, err
		}
		if superseded {
			return planSuperseded, s.discardPlan(ctx, es, p, !cancelledByUs, "a newer checkout was applied first")
		}
	}
	cancelled, err := s.autopayGuard(es).PaidSet(ctx, p.in.WorkspaceID, p.entitlement())
	for _, sub := range cancelled {
		s.log.Error("billing: refund owed: cancelled a charged subscription the new purchase replaced",
			"ws", p.in.WorkspaceID, "sku", p.in.SKU, "cancelled_sub", sub, "paid_ref", p.in.RazorpayID)
	}
	switch {
	case errors.Is(err, products.ErrCoveredByRunning):
		return planCovered, s.discardPlan(ctx, es, p, true, "a plan that includes it is still billing")
	case errors.Is(err, products.ErrPaidTermHeld):
		return planPaidTerm, s.discardPlan(ctx, es, p, true, "a one-time plan is still paid")
	case errors.Is(err, products.ErrPaidAheadCap):
		return planPaidTerm, s.discardPlan(ctx, es, p, true, "it would end beyond the paid-ahead cap")
	case err != nil:
		return planReplay, err
	}
	if err := es.LogBilling(p.in.WorkspaceID, products.BillingEvent{SKU: p.sku(), Kind: products.KindPurchase,
		AmountPaise: p.in.AmountPaise, Period: p.in.Period, RazorpayRef: p.paymentRef}); err != nil {
		return planReplay, err
	}
	return planApplied, nil
}

// discardPlan drops a duplicate payment: its subscription (when cancel) is
// cancelled at Razorpay so it stops charging, and the refund owed is written
// to the ledger (refund_owed: the amount and the payment id) and logged.
func (s *Server) discardPlan(ctx context.Context, es products.Store, p paidPlan, cancel bool, why string) error {
	if cancel && p.monthly() {
		if err := s.autopayGuard(es).CancelPurchase(ctx, p.in.WorkspaceID, p.sku(), p.in.RazorpayID); err != nil {
			return err
		}
	}
	ref := p.paymentRef
	if ref == "" {
		ref = p.in.RazorpayID
	}
	if err := es.LogBilling(p.in.WorkspaceID, products.BillingEvent{SKU: p.sku(), Kind: products.KindRefundOwed,
		AmountPaise: p.in.AmountPaise, Period: p.in.Period, RazorpayRef: ref}); err != nil {
		return err
	}
	s.log.Error("billing: refund owed: a paid plan was not applied", "ws", p.in.WorkspaceID, "sku", p.in.SKU,
		"paid_ref", p.in.RazorpayID, "payment", p.paymentRef, "amount_paise", p.in.AmountPaise, "reason", why)
	return nil
}

// planIntent is the plan checkout razorpayID of workspace wsID, from the
// store's checkout records: the product and term come from here, never from a
// request body or webhook notes. found is false when it is absent, not a plan
// or another workspace's. A store that keeps no records (file mode, in-memory
// test stores) answers fallback when given (built from signed webhook notes).
func (s *Server) planIntent(wsID, razorpayID string, fallback *bot.BillingIntent) (in bot.BillingIntent, found bool) {
	q, ok := s.quotaStore()
	if !ok {
		if fallback == nil {
			return bot.BillingIntent{}, false
		}
		return *fallback, fallback.WorkspaceID == wsID
	}
	if razorpayID == "" {
		return bot.BillingIntent{}, false
	}
	in, err := q.BillingIntent(razorpayID)
	if err != nil || in.Kind != bot.IntentKindPlan || in.WorkspaceID != wsID || !products.Valid(products.SKU(in.SKU)) {
		return bot.BillingIntent{}, false
	}
	return in, true
}

// planApplyGate serializes plan applies per workspace within this process.
var planApplyGate = keyedGate{held: map[string]chan struct{}{}}

// keyedGate is a per-key mutex whose wait ends with the context.
type keyedGate struct {
	mu   sync.Mutex
	held map[string]chan struct{} // closed when the key is released
}

// lock takes key, waiting while another holder has it; the returned func
// releases it. The context's error when it ends first.
func (g *keyedGate) lock(ctx context.Context, key string) (func(), error) {
	for {
		g.mu.Lock()
		done, busy := g.held[key]
		if !busy {
			mine := make(chan struct{})
			g.held[key] = mine
			g.mu.Unlock()
			return func() {
				g.mu.Lock()
				delete(g.held, key)
				g.mu.Unlock()
				close(mine)
			}, nil
		}
		g.mu.Unlock()
		select {
		case <-done:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}
