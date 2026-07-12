package intel

import (
	"math"
	"testing"
)

// TestLaneMapping pins the capability→lane routing the send endpoint depends on
// (BRAIN_V2_PLAN §5.2): the two per-person capabilities are INBOX, the five promo
// capabilities are CAMPAIGN, and everything else (restock_alert, unknown, blank) is
// NONE (informational — acknowledged, never sent). A change here silently reroutes
// the send button, so it is a regression gate.
func TestLaneMapping(t *testing.T) {
	cases := map[string]string{
		// inbox — per-person, not a broadcast
		"reply_enquiry":     LaneInbox,
		"address_complaint": LaneInbox,
		// campaign — the five promo caps
		"winback_whatsapp":     LaneCampaign,
		"abandoned_cart_nudge": LaneCampaign,
		"launch_campaign":      LaneCampaign,
		"recommend_upsell":     LaneCampaign,
		"request_review":       LaneCampaign,
		// none — informational / unknown
		"restock_alert": LaneNone,
		"":              LaneNone,
		"not_a_thing":   LaneNone,
		"reply_ENQUIRY": LaneNone, // case-sensitive: only the exact id routes
	}
	for cap, want := range cases {
		if got := Lane(cap); got != want {
			t.Errorf("Lane(%q) = %q, want %q", cap, got, want)
		}
	}

	// Lane trims surrounding whitespace (agent output may be padded), so a padded
	// valid id still routes to its real lane.
	if got := Lane("  launch_campaign  "); got != LaneCampaign {
		t.Errorf("Lane trims whitespace: got %q, want %q", got, LaneCampaign)
	}

	// Every registered capability must map to a real lane the send endpoint handles
	// (inbox/campaign/billing/none) — no capability can fall through unrouted.
	for _, c := range Registry {
		switch Lane(c.ID) {
		case LaneInbox, LaneCampaign, LaneBilling, LaneNone:
		default:
			t.Errorf("capability %q maps to an unknown lane %q", c.ID, Lane(c.ID))
		}
	}
}

func approxEq(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// TestFeedbackWeightCombination covers the two-signal multiply in Feedback.weight()
// (BRAIN_V2_PLAN §5.3): the approve/dismiss reception in [0.5,1.5] TIMES the proven
// conversion in [0.8,1.3]. TestFeedbackWeightAndLearning (engine_test.go) already
// pins the approve axis extremes; this pins the conversion axis, the ratio guard,
// and the combination product.
func TestFeedbackWeightCombination(t *testing.T) {
	cases := []struct {
		name string
		f    Feedback
		want float64
	}{
		// conversion axis alone (no approve/dismiss history → approve neutral 1.0)
		{"no send history is neutral", Feedback{}, 1.0},
		{"0% conversion floors at 0.8", Feedback{Sent: 10, Returned: 0}, 0.8},
		{"100% conversion peaks at 1.3", Feedback{Sent: 10, Returned: 10}, 1.3},
		{"50% conversion is midpoint 1.05", Feedback{Sent: 10, Returned: 5}, 1.05},
		// returned can't exceed sent — the ratio is clamped to 1 (guards a bad blob)
		{"returned>sent clamps to 1.3", Feedback{Sent: 10, Returned: 20}, 1.3},
		// combination: the two independent signals multiply
		{"loved + fully converting", Feedback{Approved: 4, Sent: 10, Returned: 10}, 1.5 * 1.3},
		{"dismissed + never returning", Feedback{Dismissed: 4, Sent: 10, Returned: 0}, 0.5 * 0.8},
		{"mixed reception + half converting", Feedback{Approved: 1, Dismissed: 1, Sent: 4, Returned: 2}, 1.0 * 1.05},
	}
	for _, c := range cases {
		if got := c.f.weight(); !approxEq(got, c.want) {
			t.Errorf("%s: weight() = %v, want %v", c.name, got, c.want)
		}
	}

	// A capability with a rich conversion history must not exceed the theoretical max
	// (1.5 × 1.3) nor drop below the min (0.5 × 0.8) — the ranking multiplier is bounded.
	max := (Feedback{Approved: 100, Sent: 100, Returned: 100}).weight()
	if !approxEq(max, 1.5*1.3) {
		t.Errorf("max weight = %v, want %v", max, 1.5*1.3)
	}
	min := (Feedback{Dismissed: 100, Sent: 100, Returned: 0}).weight()
	if !approxEq(min, 0.5*0.8) {
		t.Errorf("min weight = %v, want %v", min, 0.5*0.8)
	}
}
