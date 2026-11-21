package intel

// The critic layer (INTELLIGENCE_PLAN — "grounding"). The #1 failure mode of a
// multi-agent LLM system is confident, plausible, ungrounded advice. Before any
// finding becomes a recommendation, it must pass a grounding check: the data the
// action depends on must actually exist in the snapshot. This is deterministic and
// 0-token — the cheap, reliable first line of defense (an LLM critic can layer on
// later for subtler cases).

// capabilityPrecondition reports whether the snapshot actually supports a capability.
// If a capability isn't listed, it has no hard data precondition (allowed through).
func capabilityGrounded(capabilityID string, s Snapshot) bool {
	switch capabilityID {
	case "follow_up_hot_lead":
		return s.HotLeadsCount > 0 // no high-intent enquiries ⇒ no hot leads to chase
	case "reply_enquiry":
		return s.NeedsReplyCount > 0 // no one waiting ⇒ nothing to reply to
	case "address_complaint":
		return s.ComplaintsCount > 0 // no complaints ⇒ nothing to fix
	case "winback_whatsapp":
		return s.WinBackCount > 0 // no lapsed customers ⇒ nothing to win back
	case "abandoned_cart_nudge":
		return s.AbandonedCount > 0 // no abandoned orders ⇒ nothing to nudge
	case "launch_campaign":
		return s.OptedInAudience > 0 // can't campaign to an empty opted-in audience
	case "request_review":
		return s.OrdersPaid > 0 // need a happy buyer to ask
	case "recommend_upsell":
		return s.OrdersPaid > 0 // need buyers to upsell
	case "teach_bot_answer":
		return s.UnansweredOpenCount > 0 // nothing the bot failed to answer ⇒ nothing to teach
	case "restock_alert":
		return len(s.RestockAlerts) > 0 // no low/out-of-stock sellers ⇒ nothing to restock
	default:
		return true // no hard data precondition
	}
}

// groundFindings drops findings whose recommended action isn't supported by the data.
// Returns the kept findings + the number dropped (for logging/telemetry).
func groundFindings(findings []Finding, s Snapshot) ([]Finding, int) {
	kept := findings[:0:0]
	dropped := 0
	for _, f := range findings {
		if capabilityGrounded(f.CapabilityID, s) {
			kept = append(kept, f)
		} else {
			dropped++
		}
	}
	return kept, dropped
}
