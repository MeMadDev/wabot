package intel

import "github.com/memaddev/wabot/internal/products"

// Cross-sell (S5, BRAIN_V2_S5_SPEC §3): a gentle, deterministic growth whisper toward a
// pillar the business hasn't unlocked. NOT an LLM decision — the founder bar ("light, not
// a pitch") can only be guaranteed in code: ≤1 per brief, always the lowest tier, never
// above real customer work, one plain pillar-related line, suppressed the moment it's
// dismissed. Each trigger is grounded on the OWNING (live) pillar's real data.

// crossSellImpact is the fixed, low impact score every cross-sell carries — always below
// real customer work so it never outranks a genuine action.
const crossSellImpact = 30

// crossSellAgentSlug is the synthetic attribution for engine-injected cross-sell recs (no
// roster agent emits them; recommendations.agent_slug is free-text — verified §7, no FK).
const crossSellAgentSlug = "growth"

// crossSell is one trigger row: the target pillar, when it's earned (on the live pillar's
// data), and the state-aware copy (absent vs a paused test/canceled row).
type crossSell struct {
	capabilityID string
	target       products.SKU
	earned       func(Snapshot) bool
	absentCopy   string // no row yet — the "why add it" pitch
	pausedCopy   string // a test/canceled row exists — the "you're set up, go live" nudge
}

// Earned-boundary order thresholds (§3 spec table): the conservative order counts each
// nudge must clear before it whispers. The reviews/complaints ==0 checks in the table below
// are state gates (not already collecting reviews / no open unhappiness), left inline where
// ==0 reads clearest.
const (
	crossSellWhatsAppMinOrders  = 3
	crossSellWebsiteMinOrders7d = 3
	crossSellReviewsMinOrders   = 5
)

// crossSells is the priority-ordered trigger table (§3): whatsapp > website > reviews.
// selectCrossSell returns the first whose target is not live, is earned, and hasn't been
// recently dismissed. Thresholds are intentionally conservative (founder "light").
var crossSells = []crossSell{
	{
		capabilityID: "crosssell_whatsapp",
		target:       products.WhatsApp,
		// Demand is arriving through another live channel but there's no instant WhatsApp reply.
		earned: func(s Snapshot) bool {
			otherLive := isLive(s, products.Website) || isLive(s, products.Reviews)
			demand := s.OrdersPaid >= crossSellWhatsAppMinOrders || s.NeedsReplyCount > 0 || s.Enquiries7d > 0
			return otherLive && demand
		},
		absentCopy: "People are finding you — replying instantly on WhatsApp turns more of them into orders.",
		pausedCopy: "Your WhatsApp assistant is ready — go live to reply and take orders instantly.",
	},
	{
		capabilityID: "crosssell_website",
		target:       products.Website,
		// Selling steadily on WhatsApp but customers can't browse/order on their own.
		earned: func(s Snapshot) bool {
			return isLive(s, products.WhatsApp) && s.Orders7d >= crossSellWebsiteMinOrders7d
		},
		absentCopy: "You're taking orders on WhatsApp — a simple website lets customers browse and order any time, even when you're closed.",
		pausedCopy: "Your website is ready in preview — publish it so customers can order any time.",
	},
	{
		capabilityID: "crosssell_reviews",
		target:       products.Reviews,
		// Enough happy buyers to be worth asking, and no reviews being collected or open unhappiness.
		earned: func(s Snapshot) bool {
			anyLive := len(s.LiveSKUs) > 0
			return anyLive && s.OrdersPaid >= crossSellReviewsMinOrders && s.ReviewsCount30d == 0 && s.ComplaintsCount == 0
		},
		absentCopy: "Your customers are happy — collecting Google reviews could bring in more walk-ins.",
		pausedCopy: "You're set up to collect reviews — go live to turn happy customers into Google reviews.",
	},
}

// isLive reports whether sku is in the snapshot's live set.
func isLive(s Snapshot, sku products.SKU) bool {
	for _, live := range s.LiveSKUs {
		if live == string(sku) {
			return true
		}
	}
	return false
}

// selectCrossSell returns the single highest-priority gentle nudge the business has
// earned: the first cross-sell whose target pillar is NOT live, is earned on the live
// pillar's data, and hasn't been dismissed inside the window (dismissed30d, keyed by
// capability id). Returns nil when none qualifies. ≤1 by construction; the engine applies
// the "no urgent work" + "there's room" gates before it ever appends this.
func selectCrossSell(snap Snapshot, dismissed30d map[string]int) *Recommendation {
	for _, cs := range crossSells {
		if isLive(snap, cs.target) {
			continue // never pitch a pillar the business already has (no double-gating)
		}
		if !LaunchedPillars[string(cs.target)] {
			continue // never pitch a pillar that isn't launched yet ("coming soon")
		}
		if dismissed30d[cs.capabilityID] >= crossSellDismissThreshold {
			continue // one "no thanks" mutes it for the window (§D5 anti-nag)
		}
		if !cs.earned(snap) {
			continue
		}
		return &Recommendation{
			AgentSlug:    crossSellAgentSlug,
			CapabilityID: cs.capabilityID,
			Title:        capabilityTitle(cs.capabilityID),
			Rationale:    cs.copy(snap.Entitlements),
			ImpactScore:  crossSellImpact,
			Urgency:      UrgencyThisWeek,
			Status:       "suggested",
		}
	}
	return nil
}

// injectCrossSell appends at most one gentle cross-sell to recs, honoring the S5 gates
// (§D5): never above urgent work (any do_now ⇒ none), only when there's room (< maxRecs),
// and only a target that's not live, earned, and not recently dismissed. Appended LAST
// (below every real rec); pure + deterministic. wsID stamps the injected rec for persist.
func injectCrossSell(recs []Recommendation, snap Snapshot, dismissed30d map[string]int, wsID string) []Recommendation {
	if hasDoNow(recs) || len(recs) >= maxRecs {
		return recs
	}
	cs := selectCrossSell(snap, dismissed30d)
	if cs == nil {
		return recs
	}
	cs.WorkspaceID = wsID
	return append(recs, *cs)
}

// hasDoNow reports whether any recommendation is the urgent tier — cross-sell is dropped
// when there's real, immediate customer work to do.
func hasDoNow(recs []Recommendation) bool {
	for _, r := range recs {
		if r.Urgency == UrgencyDoNow {
			return true
		}
	}
	return false
}

// copy chooses the state-aware line: the "not added yet" pitch (absent) vs the "you're
// set up, go live" nudge (a test/canceled row exists). Reads the raw entitlement state
// from the snapshot map (never sent to the LLM). A live state can't reach here — the
// caller has already skipped live targets.
func (cs crossSell) copy(entitlements map[string]string) string {
	switch products.State(entitlements[string(cs.target)]) {
	case products.StateTest, products.StateCanceled:
		return cs.pausedCopy
	default:
		return cs.absentCopy
	}
}
