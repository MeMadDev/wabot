package httpapi

import (
	"fmt"
	"net/http"
	"time"

	"github.com/memaddev/wabot/internal/products"
	"github.com/memaddev/wabot/internal/scheduler"
)

// Checkout refusals (409): a second charge for something already covered.
const (
	msgAlreadyOnAutopay = "You already pay monthly for this. Cancel it on Billing first, or wait until it ends."
	msgOpenEndedGrant   = "SmartSeller has already turned this on for you with no end date, so there is nothing to pay. Contact SmartSeller if that's not right."
	// %s is the date the paid plan ends.
	msgPaidUntil = "Your plan is already paid until %s. You can switch to monthly autopay after it ends."
	// %s is the date the time already paid ends (products.PaidAheadMonths).
	msgPaidAhead = "You've already paid until %s. You can add more time closer to then."
	// The overlap refusals: %[1]s is the product already held, %[2]s the one
	// being bought.
	msgIncludedOnAutopay = "You already pay monthly for %[1]s, which includes %[2]s. Cancel it on Billing first, or wait until it ends."
	msgIncludesOnAutopay = "You already pay monthly for %[1]s, which %[2]s includes. Cancel it on Billing first, or wait until it ends."
	msgIncludedGranted   = "SmartSeller has already turned on %[1]s for you with no end date, and it includes %[2]s, so there is nothing to pay. Contact SmartSeller if that's not right."
	msgIncludesGranted   = "SmartSeller has already turned on %[1]s for you with no end date, which %[2]s includes. Contact SmartSeller to change your plan."
	// paidUntilLayout formats msgPaidUntil's and msgPaidAhead's date, in IST.
	paidUntilLayout = "2 Jan 2006"
)

// conflict is why a held row refuses a checkout.
type conflict int

const (
	noConflict        conflict = iota
	conflictAutopay            // live, and its monthly autopay still runs
	conflictOpenEnded          // live with no end date (an admin lifetime grant)
)

// checkoutAllowed refuses (409) a checkout for sku in period while:
//   - the workspace's row still has a running monthly autopay: live (active,
//     or past_due after a halt, where the owner can cancel) and not set to end
//     at the cycle end. A second subscription, or a one-time plan over it,
//     would charge twice. A row Razorpay ended (canceled) never blocks;
//   - the row is live with no end date (an admin lifetime grant a paid plan
//     would only shorten);
//   - the row is a live one-time plan paid beyond what this checkout buys
//     (products.PaidTermOutlasts: a monthly plan; the same rule refuses the
//     payment at apply). A one-time term is allowed: it is added after the
//     paid one (products.ExtendPaidTerm), unless it would then end beyond the
//     paid-ahead cap (products.BeyondPaidAhead);
//   - across a bundle, the first two rules hold for a product that already
//     includes sku (products.Satisfies: All-Access for a pillar) or that sku
//     would include (products.Covers: the pillars for All-Access).
//
// Writes the response and returns false when refused.
func (s *Server) checkoutAllowed(w http.ResponseWriter, wsID string, sku products.SKU, period string) bool {
	es, ok := s.entitlementStore()
	if !ok {
		return true
	}
	held, err := products.EntitlementsBySKU(es, wsID)
	if err != nil {
		s.serverErr(w, "couldn't start checkout — please try again", err)
		return false
	}
	refuse := func(msg string) bool {
		writeErr(w, http.StatusConflict, errorString(msg))
		return false
	}
	switch checkoutConflict(held[sku]) {
	case conflictAutopay:
		return refuse(msgAlreadyOnAutopay)
	case conflictOpenEnded:
		return refuse(msgOpenEndedGrant)
	}
	now := time.Now()
	buying := products.ExtendPaidTerm(held[sku], products.Entitlement{SKU: sku, State: products.StateActive,
		Period: period, CurrentPeriodEnd: planEnd(period, now).Format(time.RFC3339)}, now)
	if products.PaidTermOutlasts(held[sku], buying, now) {
		end, _ := products.PaidTermEnd(held[sku], now)
		return refuse(fmt.Sprintf(msgPaidUntil, istDate(end)))
	}
	if products.BeyondPaidAhead(buying, now) {
		end, _ := products.PaidThrough(held[sku], now)
		return refuse(fmt.Sprintf(msgPaidAhead, istDate(end)))
	}
	for _, other := range products.Satisfies(sku) {
		if other == sku {
			continue
		}
		if msg := s.overlapMessage(held[other], other, sku, msgIncludedOnAutopay, msgIncludedGranted); msg != "" {
			return refuse(msg)
		}
	}
	for _, other := range products.Covers(sku) {
		if msg := s.overlapMessage(held[other], other, sku, msgIncludesOnAutopay, msgIncludesGranted); msg != "" {
			return refuse(msg)
		}
	}
	return true
}

// istDate is t as the owner reads it: the date in India.
func istDate(t time.Time) string {
	return t.In(scheduler.IST).Format(paidUntilLayout)
}

// checkoutConflict is why buying over e is refused (noConflict when allowed).
func checkoutConflict(e products.Entitlement) conflict {
	switch {
	case products.Live(e.State) && products.RunningSubscription(e) != "":
		return conflictAutopay
	case openEndedGrant(e):
		return conflictOpenEnded
	}
	return noConflict
}

// overlapMessage is the refusal for buying sku while e (the row of the
// overlapping product other) is held ("" when allowed).
func (s *Server) overlapMessage(e products.Entitlement, other, sku products.SKU, onAutopay, granted string) string {
	switch checkoutConflict(e) {
	case conflictAutopay:
		return fmt.Sprintf(onAutopay, s.productName(other), s.productName(sku))
	case conflictOpenEnded:
		return fmt.Sprintf(granted, s.productName(other), s.productName(sku))
	}
	return ""
}

// openEndedGrant: e is live with no end date (an admin lifetime grant).
func openEndedGrant(e products.Entitlement) bool {
	return products.Live(e.State) && e.CurrentPeriodEnd == ""
}

// ownerPlanNames are the names an owner knows a plan by where the price-book
// name (an admin label) differs: the CRM's planDisplayName (web/lib/products.ts).
var ownerPlanNames = map[products.SKU]string{products.PetShop: "SmartSeller Pets"}

// productName is sku's name as the owner knows it: ownerPlanNames, else its
// name in the live price book (the sku when absent).
func (s *Server) productName(sku products.SKU) string {
	if name, ok := ownerPlanNames[sku]; ok {
		return name
	}
	for _, p := range s.priceBook() {
		if p.SKU == sku && p.Name != "" {
			return p.Name
		}
	}
	return string(sku)
}
