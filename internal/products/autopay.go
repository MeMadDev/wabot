package products

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// The autopay guard: an entitlement row linked to a running Razorpay
// subscription is only ever rewritten in a way that keeps that subscription
// (KeepsAutopay), or after the subscription is cancelled at Razorpay. Otherwise
// the customer would keep being charged for access an admin changed or took away.
var (
	// ErrAutopayRunning: the write would unlink a running autopay subscription
	// that was not cancelled (or the row's subscription changed since it was
	// read). The store returns it and writes nothing.
	ErrAutopayRunning = errors.New("the product has a running autopay subscription")
	// ErrNoBillingClient: a running subscription must be cancelled first but no
	// billing client is configured. Nothing was written.
	ErrNoBillingClient = errors.New("billing is not configured, so the autopay subscription can't be cancelled")
	// ErrAutopayCancel: the gateway refused the cancel. Nothing was written.
	ErrAutopayCancel = errors.New("the autopay subscription could not be cancelled")
	// ErrCoveredByRunning: a product that includes the one bought (All-Access
	// for a pillar) still bills monthly, so the purchase is a duplicate.
	// Nothing was written.
	ErrCoveredByRunning = errors.New("a plan that includes this product is still billing")
	// ErrPaidTermHeld: the product's row is a one-time plan paid beyond what
	// the purchase buys (a monthly plan, or a shorter term, paid after a yearly
	// one): the purchase is the duplicate. Nothing was written.
	ErrPaidTermHeld = errors.New("the product is already paid for a longer term")
)

// Ledger kinds written by the billing paths (KindAdjustment: products.go).
const (
	KindPurchase = "purchase"
	KindRenewal  = "renewal" // a monthly autopay charge after the first
	// KindRefundOwed records a payment SmartSeller took but did not apply (a
	// duplicate or superseded plan): AmountPaise is owed back, RazorpayRef is
	// the payment id.
	KindRefundOwed = "refund_owed"
)

// PaidTermEnd is the end of e when it is a live one-time paid plan (quarterly
// or yearly) that has not ended at now.
func PaidTermEnd(e Entitlement, now time.Time) (time.Time, bool) {
	if !Live(e.State) || e.Period == PeriodMonthly || TermMonths[e.Period] == 0 {
		return time.Time{}, false
	}
	end, err := time.Parse(time.RFC3339, e.CurrentPeriodEnd)
	return end, err == nil && end.After(now)
}

// PaidTermOutlasts reports whether cur, a live one-time paid term, must not
// be replaced by next: next is monthly (its autopay would bill months already
// paid) or ends before cur does. The one rule for checkout (next = the plan
// being bought, ending a term from now) and for applying a payment (PaidSet).
func PaidTermOutlasts(cur, next Entitlement, now time.Time) bool {
	end, paid := PaidTermEnd(cur, now)
	if !paid {
		return false
	}
	if next.Period == PeriodMonthly {
		return true
	}
	nextEnd, err := time.Parse(time.RFC3339, next.CurrentPeriodEnd)
	return err != nil || nextEnd.Before(end)
}

// SubscriptionCanceller cancels a recurring subscription at the gateway now.
// payment.Provider satisfies it.
type SubscriptionCanceller interface {
	CancelSubscriptionNow(ctx context.Context, subscriptionID string) error
}

// RunningSubscription is e's Razorpay subscription id when it can still charge:
// linked and not already set to cancel at the cycle end ("" otherwise).
func RunningSubscription(e Entitlement) string {
	if e.CancelAtPeriodEnd {
		return ""
	}
	return e.RazorpaySubscriptionID
}

// KeepsAutopay reports whether writing next over cur keeps cur's subscription
// valid: still active on the monthly plan it bills, with a real period end. A
// write with no (or an unreadable) end is a lifetime grant, which the monthly
// charge must not keep billing. The store's SQL guard mirrors this rule.
func KeepsAutopay(cur, next Entitlement) bool {
	if next.State != StateActive || next.Period != PeriodMonthly || cur.Period != PeriodMonthly {
		return false
	}
	_, err := time.Parse(time.RFC3339, next.CurrentPeriodEnd)
	return err == nil
}

// EntitlementFor returns the workspace's row for sku (zero value when absent).
func EntitlementFor(s Store, wsID string, sku SKU) (Entitlement, error) {
	ents, err := s.Entitlements(wsID)
	if err != nil {
		return Entitlement{}, err
	}
	for _, e := range ents {
		if e.SKU == sku {
			return e, nil
		}
	}
	return Entitlement{}, nil
}

// AutopayGuard is the guarded write path for admin entitlement changes. Billing
// may be nil (no gateway configured): a write that needs a cancel then fails
// with ErrNoBillingClient.
type AutopayGuard struct {
	Store   Store
	Billing SubscriptionCanceller
}

// AdminSet grants, adjusts or (next == nil) revokes sku for the workspace,
// cancelling a running autopay subscription at the gateway first when the write
// does not keep it. Every write is compare-and-set on the subscription read
// before the cancel. It logs one KindAdjustment ledger row (carrying the
// cancelled id, when there was one) and returns that id ("" when none). On
// ErrNoBillingClient or ErrAutopayCancel the row is untouched.
func (g AutopayGuard) AdminSet(ctx context.Context, wsID string, sku SKU, next *Entitlement) (string, error) {
	cur, err := EntitlementFor(g.Store, wsID, sku)
	if err != nil {
		return "", err
	}
	period := ""
	if next != nil {
		period = next.Period
	}
	subID := RunningSubscription(cur)
	if subID != "" {
		if next != nil && KeepsAutopay(cur, *next) {
			subID = ""
		} else if err := g.cancel(ctx, wsID, sku, subID, period); err != nil {
			return "", err
		}
	}

	switch {
	case next == nil:
		err = g.Store.RemoveEntitlementIf(wsID, sku, cur.RazorpaySubscriptionID)
	case subID != "":
		// The subscription is cancelled: unlink it, so its cancelled event can't
		// touch the row just set. The order id is kept.
		err = g.Store.SetEntitlementIf(wsID, Entitlement{
			SKU: sku, State: next.State, Period: next.Period, CurrentPeriodEnd: next.CurrentPeriodEnd,
			RazorpayOrderID: cur.RazorpayOrderID,
		}, subID)
	default:
		err = g.Store.AdjustEntitlement(wsID, Entitlement{
			SKU: sku, State: next.State, Period: next.Period, CurrentPeriodEnd: next.CurrentPeriodEnd,
		})
	}
	if err != nil || subID != "" {
		return subID, err // a cancel already wrote its ledger row
	}
	_ = g.Store.LogBilling(wsID, BillingEvent{SKU: sku, Kind: KindAdjustment, Period: period})
	return "", nil
}

// CancelRunning cancels sku's running autopay subscription at the gateway and
// unlinks it: only the link columns, and only while the row is still linked to
// that subscription, so a webhook write that landed meanwhile (a renewal) is
// kept. A following AdjustEntitlement is then no longer refused with
// ErrAutopayRunning. It returns the cancelled id ("" when none was running).
func (g AutopayGuard) CancelRunning(ctx context.Context, wsID string, sku SKU) (string, error) {
	cur, err := EntitlementFor(g.Store, wsID, sku)
	if err != nil {
		return "", err
	}
	subID := RunningSubscription(cur)
	if subID == "" {
		return "", nil
	}
	if err := g.cancel(ctx, wsID, sku, subID, cur.Period); err != nil {
		return "", err
	}
	return subID, g.Store.SetSubscriptionState(wsID, sku, subID, "", true)
}

// cancel cancels subID at the gateway, then writes its adjustment ledger row.
// On a pool store the row stays whatever the write after it does; on a
// transaction store (a plan apply) it commits with the apply or not at all,
// and the retry cancels again (idempotent at the gateway) and rewrites it. A
// failed ledger write is returned: the caller writes nothing more and retries.
func (g AutopayGuard) cancel(ctx context.Context, wsID string, sku SKU, subID, period string) error {
	if g.Billing == nil {
		return ErrNoBillingClient
	}
	if err := g.Billing.CancelSubscriptionNow(ctx, subID); err != nil {
		return fmt.Errorf("%w: %s: %v", ErrAutopayCancel, subID, err)
	}
	if err := g.Store.LogBilling(wsID, BillingEvent{SKU: sku, Kind: KindAdjustment, Period: period, RazorpayRef: subID}); err != nil {
		return fmt.Errorf("record the cancel of %s: %w", subID, err)
	}
	return nil
}

// paidSetAttempts bounds PaidSet's re-reads when the row changes under it.
const paidSetAttempts = 3

// errRowMoved: the row changed under PaidSet; it re-reads and tries again.
var errRowMoved = errors.New("the entitlement row changed")

// PaidSet writes a purchase the gateway confirmed (a first subscription charge
// or a paid one-time order) over the workspace's row. The caller decides the
// purchase may win (it is the newest applied checkout); PaidSet then:
//   - refuses with ErrCoveredByRunning, writing nothing, while a product that
//     includes next.SKU (Satisfies: All-Access for a pillar) still bills
//     monthly: this purchase is the duplicate;
//   - refuses with ErrPaidTermHeld, writing nothing, while the row is a
//     one-time plan paid beyond what next buys (PaidTermOutlasts: next is
//     monthly or ends sooner; the same rule refuses the checkout, so this
//     only catches a checkout opened before that plan was paid);
//   - keeps the row's cancel_at_period_end when next is the subscription the
//     row is already linked to;
//   - cancels at the gateway, with a ledger row each, every subscription the
//     purchase replaces: another one on its own row, and those of the products
//     it includes (Covers: the pillars for All-Access), whose rows are unlinked;
//   - writes compare-and-set on the subscription it read, re-reading when the
//     row moved.
//
// When a cancel fails nothing is written and the error wraps ErrAutopayCancel
// (or is ErrNoBillingClient): the old subscription keeps the row live, so the
// owner keeps access, and the caller retries. It returns the cancelled ids,
// also alongside an error.
func (g AutopayGuard) PaidSet(ctx context.Context, wsID string, next Entitlement) ([]string, error) {
	var cancelled []string
	for range paidSetAttempts {
		rows, err := EntitlementsBySKU(g.Store, wsID)
		if err != nil {
			return cancelled, err
		}
		if coveredByRunning(rows, next.SKU) {
			return cancelled, ErrCoveredByRunning
		}
		cur := rows[next.SKU]
		if PaidTermOutlasts(cur, next, time.Now()) {
			return cancelled, ErrPaidTermHeld
		}
		if cur.RazorpaySubscriptionID != "" && cur.RazorpaySubscriptionID == next.RazorpaySubscriptionID {
			next.CancelAtPeriodEnd = next.CancelAtPeriodEnd || cur.CancelAtPeriodEnd
		}
		done, err := g.cancelReplaced(ctx, wsID, rows, next)
		cancelled = append(cancelled, done...)
		if errors.Is(err, errRowMoved) {
			continue
		}
		if err != nil {
			return cancelled, err
		}
		err = g.Store.SetEntitlementIf(wsID, next, rows[next.SKU].RazorpaySubscriptionID)
		if !errors.Is(err, ErrAutopayRunning) {
			return cancelled, err
		}
	}
	return cancelled, ErrAutopayRunning
}

// coveredByRunning reports whether a product that includes sku is live and
// still billing monthly.
func coveredByRunning(rows map[SKU]Entitlement, sku SKU) bool {
	for _, o := range Satisfies(sku) {
		if o != sku && Live(rows[o].State) && RunningSubscription(rows[o]) != "" {
			return true
		}
	}
	return false
}

// cancelReplaced cancels the subscriptions next replaces (see PaidSet) and
// returns their ids. errRowMoved when its own row's subscription was replaced
// by a concurrent write while the cancel failed.
func (g AutopayGuard) cancelReplaced(ctx context.Context, wsID string, rows map[SKU]Entitlement, next Entitlement) ([]string, error) {
	var done []string
	for _, o := range Covers(next.SKU) {
		sub := RunningSubscription(rows[o])
		if sub == "" {
			continue
		}
		if err := g.cancel(ctx, wsID, o, sub, rows[o].Period); err != nil {
			return done, err
		}
		done = append(done, sub)
		if err := g.Store.SetSubscriptionState(wsID, o, sub, "", true); err != nil && !errors.Is(err, ErrAutopayRunning) {
			return done, err
		}
	}
	own := RunningSubscription(rows[next.SKU])
	if own == "" || own == next.RazorpaySubscriptionID {
		return done, nil
	}
	if err := g.cancel(ctx, wsID, next.SKU, own, rows[next.SKU].Period); err != nil {
		// A concurrent delivery of the same purchase may have cancelled and
		// replaced it already: re-read before giving up.
		if now, rerr := EntitlementFor(g.Store, wsID, next.SKU); rerr == nil && RunningSubscription(now) != own {
			return done, errRowMoved
		}
		return done, err
	}
	return append(done, own), nil
}

// CancelPurchase cancels subID, a subscription just paid for that must not
// apply (a superseded or covered duplicate), at the gateway now, with a ledger
// row carrying its id.
func (g AutopayGuard) CancelPurchase(ctx context.Context, wsID string, sku SKU, subID string) error {
	return g.cancel(ctx, wsID, sku, subID, PeriodMonthly)
}

// EntitlementsBySKU is the workspace's rows keyed by SKU.
func EntitlementsBySKU(s Store, wsID string) (map[SKU]Entitlement, error) {
	ents, err := s.Entitlements(wsID)
	if err != nil {
		return nil, err
	}
	out := make(map[SKU]Entitlement, len(ents))
	for _, e := range ents {
		out[e.SKU] = e
	}
	return out, nil
}
