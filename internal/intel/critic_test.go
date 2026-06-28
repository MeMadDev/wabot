package intel

import "testing"

func TestCapabilityGrounded(t *testing.T) {
	empty := Snapshot{}
	rich := Snapshot{WinBackCount: 3, AbandonedCount: 2, OptedInAudience: 50, OrdersPaid: 10}

	// With no data, data-dependent actions are NOT grounded.
	for _, cap := range []string{"winback_whatsapp", "abandoned_cart_nudge", "launch_campaign", "request_review", "recommend_upsell"} {
		if capabilityGrounded(cap, empty) {
			t.Errorf("%s should NOT be grounded on an empty snapshot", cap)
		}
		if !capabilityGrounded(cap, rich) {
			t.Errorf("%s SHOULD be grounded when the data supports it", cap)
		}
	}
	// Capabilities without a hard precondition pass through.
	if !capabilityGrounded("restock_alert", empty) {
		t.Error("restock_alert has no snapshot signal yet — should pass through")
	}
}

func TestGroundFindings(t *testing.T) {
	snap := Snapshot{AbandonedCount: 1} // only abandoned-cart is grounded
	findings := []Finding{
		{CapabilityID: "winback_whatsapp", Title: "ungrounded — no lapsed customers"},
		{CapabilityID: "abandoned_cart_nudge", Title: "grounded — 1 abandoned"},
		{CapabilityID: "launch_campaign", Title: "ungrounded — no audience"},
	}
	kept, dropped := groundFindings(findings, snap)
	if len(kept) != 1 || kept[0].CapabilityID != "abandoned_cart_nudge" {
		t.Errorf("expected only the abandoned-cart finding, got %+v", kept)
	}
	if dropped != 2 {
		t.Errorf("expected 2 dropped, got %d", dropped)
	}
}
