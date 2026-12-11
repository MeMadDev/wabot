package products

import (
	"errors"
	"time"
)

// Paid one-time terms (quarterly, yearly): how they count against the time a
// product already has paid, and how far ahead it may be paid.

// ErrPaidAheadCap: the purchase, added after the time already paid, would end
// beyond the paid-ahead cap (BeyondPaidAhead). Nothing was written.
var ErrPaidAheadCap = errors.New("the product is already paid as far ahead as allowed")

// PaidAheadMonths caps how far ahead a product can be paid: a one-time term
// may not end more than this many months after the purchase (checkout refuses
// it; a payment that would is not applied and a refund is owed).
const PaidAheadMonths = 24

// BeyondPaidAhead reports whether next, a one-time term (after
// ExtendPaidTerm), ends more than PaidAheadMonths after now.
func BeyondPaidAhead(next Entitlement, now time.Time) bool {
	if !oneTimeTerm(next.Period) {
		return false
	}
	end, err := time.Parse(time.RFC3339, next.CurrentPeriodEnd)
	return err == nil && end.After(now.AddDate(0, PaidAheadMonths, 0))
}

// PaidTermEnd is the end of e when it is a live one-time paid plan (quarterly
// or yearly) that has not ended at now.
func PaidTermEnd(e Entitlement, now time.Time) (time.Time, bool) {
	if !Live(e.State) || !oneTimeTerm(e.Period) {
		return time.Time{}, false
	}
	end, err := time.Parse(time.RFC3339, e.CurrentPeriodEnd)
	return end, err == nil && end.After(now)
}

// PaidThrough is the end of time already paid for on e that a one-time
// purchase must not swallow: a running one-time term (PaidTermEnd), or an
// active monthly cycle the owner set to cancel at its end. Any other monthly
// row is not: one still billing is cancelled by the purchase with a refund
// owed, and one unlinked by a cancel-now (cancelReplaced, CancelRunning) had
// its cycle refunded or stopped, so counting it would credit it twice.
func PaidThrough(e Entitlement, now time.Time) (time.Time, bool) {
	if end, ok := PaidTermEnd(e, now); ok {
		return end, true
	}
	if e.State != StateActive || e.Period != PeriodMonthly || !e.CancelAtPeriodEnd {
		return time.Time{}, false
	}
	end, err := time.Parse(time.RFC3339, e.CurrentPeriodEnd)
	return end, err == nil && end.After(now)
}

// ExtendPaidTerm is next, a one-time term (quarterly or yearly) bought over
// cur, the same product's row, counted from the end of the time cur has paid
// (PaidThrough) instead of from the payment: the owner never loses paid time.
// next is returned unchanged when it is monthly (a subscription's period is
// Razorpay's billing cycle), not a known term, or cur has nothing paid ahead.
// When cur already carries next's order (the same payment applied again), next
// keeps cur's end: a payment never extends twice.
func ExtendPaidTerm(cur, next Entitlement, now time.Time) Entitlement {
	if !oneTimeTerm(next.Period) || cur.SKU != next.SKU {
		return next
	}
	if next.RazorpayOrderID != "" && cur.RazorpayOrderID == next.RazorpayOrderID {
		next.CurrentPeriodEnd = cur.CurrentPeriodEnd
		return next
	}
	paidEnd, ok := PaidThrough(cur, now)
	if !ok {
		return next
	}
	next.CurrentPeriodEnd = paidEnd.AddDate(0, TermMonths[next.Period], 0).UTC().Format(time.RFC3339)
	return next
}

// PaidTermOutlasts reports whether cur, a live one-time paid term, must not
// be replaced by next: next is monthly (its autopay would bill months already
// paid) or ends before cur does. The one rule for checkout (next = the plan
// being bought) and for applying a payment (PaidSet), both after
// ExtendPaidTerm: a one-time term then starts where cur's ends, so only a
// monthly plan (or an unknown term) is ever refused.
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
