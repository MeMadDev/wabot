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
)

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

// cancel cancels subID at the gateway and, once it is cancelled, records it in
// the ledger (whatever the write after it does).
func (g AutopayGuard) cancel(ctx context.Context, wsID string, sku SKU, subID, period string) error {
	if g.Billing == nil {
		return ErrNoBillingClient
	}
	if err := g.Billing.CancelSubscriptionNow(ctx, subID); err != nil {
		return fmt.Errorf("%w: %s: %v", ErrAutopayCancel, subID, err)
	}
	_ = g.Store.LogBilling(wsID, BillingEvent{SKU: sku, Kind: KindAdjustment, Period: period, RazorpayRef: subID})
	return nil
}
