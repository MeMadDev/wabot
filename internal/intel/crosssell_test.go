package intel

import (
	"testing"

	"github.com/memaddev/wabot/internal/products"
)

// waLive is a snapshot where WhatsApp is the only live pillar (the common cross-sell
// setup: taking orders on WhatsApp, everything else a candidate).
func waLive() Snapshot {
	return Snapshot{
		LiveSKUs:     []string{string(products.WhatsApp)},
		Entitlements: map[string]string{"whatsapp": "active"},
	}
}

func TestSelectCrossSellWebsiteEarnedBoundary(t *testing.T) {
	withAllPillarsLaunched(t) // exercises the post-Phase-1 cross-sell logic
	// Website is earned only at Orders7d >= 3 (whatsapp live). At 2 → nothing.
	at2 := waLive()
	at2.Orders7d = 2
	if cs := selectCrossSell(at2, nil); cs != nil {
		t.Errorf("Orders7d=2 must not earn a cross-sell, got %s", cs.CapabilityID)
	}
	at3 := waLive()
	at3.Orders7d = 3
	cs := selectCrossSell(at3, nil)
	if cs == nil || cs.CapabilityID != "crosssell_website" {
		t.Fatalf("Orders7d=3 must earn crosssell_website, got %v", cs)
	}
	if cs.ImpactScore != crossSellImpact || cs.Urgency != UrgencyThisWeek || cs.Status != "suggested" {
		t.Errorf("cross-sell shape = impact %d/urgency %s/status %s, want %d/this_week/suggested",
			cs.ImpactScore, cs.Urgency, cs.Status, crossSellImpact)
	}
	if cs.AgentSlug != crossSellAgentSlug {
		t.Errorf("agent_slug = %q, want %q", cs.AgentSlug, crossSellAgentSlug)
	}
}

func TestSelectCrossSellWhatsAppDemand(t *testing.T) {
	// whatsapp not live, website live, demand via an enquiry ⇒ crosssell_whatsapp.
	s := Snapshot{
		LiveSKUs:     []string{string(products.Website)},
		Entitlements: map[string]string{"website": "active"},
		Enquiries7d:  1,
	}
	cs := selectCrossSell(s, nil)
	if cs == nil || cs.CapabilityID != "crosssell_whatsapp" {
		t.Fatalf("website-live + demand must earn crosssell_whatsapp, got %v", cs)
	}
	// Same but no demand signal ⇒ nothing.
	s.Enquiries7d = 0
	s.OrdersPaid = 2
	if cs := selectCrossSell(s, nil); cs != nil {
		t.Errorf("no demand must not earn whatsapp, got %s", cs.CapabilityID)
	}
}

func TestSelectCrossSellReviewsSuppression(t *testing.T) {
	withAllPillarsLaunched(t) // exercises the post-Phase-1 cross-sell logic
	base := func() Snapshot {
		s := waLive()
		s.Orders7d = 0 // keep website un-earned so reviews is the only candidate
		s.OrdersPaid = 5
		return s
	}
	// Clean: happy buyers, no reviews yet, no complaints ⇒ crosssell_reviews.
	if cs := selectCrossSell(base(), nil); cs == nil || cs.CapabilityID != "crosssell_reviews" {
		t.Fatalf("happy buyers must earn crosssell_reviews, got %v", cs)
	}
	// Already collecting reviews ⇒ suppressed.
	withReviews := base()
	withReviews.ReviewsCount30d = 1
	if cs := selectCrossSell(withReviews, nil); cs != nil {
		t.Errorf("ReviewsCount30d>0 must suppress reviews cross-sell, got %s", cs.CapabilityID)
	}
	// Open unhappiness ⇒ suppressed (don't chase reviews with a complaint pending).
	withComplaint := base()
	withComplaint.ComplaintsCount = 1
	if cs := selectCrossSell(withComplaint, nil); cs != nil {
		t.Errorf("ComplaintsCount>0 must suppress reviews cross-sell, got %s", cs.CapabilityID)
	}
	// Not enough happy buyers (4 < 5) ⇒ nothing.
	few := base()
	few.OrdersPaid = 4
	if cs := selectCrossSell(few, nil); cs != nil {
		t.Errorf("OrdersPaid=4 must not earn reviews, got %s", cs.CapabilityID)
	}
}

func TestSelectCrossSellPriorityAndSingle(t *testing.T) {
	// whatsapp not live, website+reviews live, and all three triggers earnable — the
	// highest-priority (whatsapp) wins, and only one is returned.
	s := Snapshot{
		LiveSKUs:     []string{string(products.Website), string(products.Reviews)},
		Entitlements: map[string]string{"website": "active", "reviews": "active"},
		OrdersPaid:   9,
		Orders7d:     5,
		Enquiries7d:  2,
	}
	cs := selectCrossSell(s, nil)
	if cs == nil || cs.CapabilityID != "crosssell_whatsapp" {
		t.Fatalf("priority must pick crosssell_whatsapp, got %v", cs)
	}
}

func TestSelectCrossSellNeverPitchesLivePillar(t *testing.T) {
	// Website live AND earnable-looking, but it's already live ⇒ never pitched.
	s := waLive()
	s.LiveSKUs = []string{string(products.WhatsApp), string(products.Website)}
	s.Orders7d = 9
	if cs := selectCrossSell(s, nil); cs != nil && cs.CapabilityID == "crosssell_website" {
		t.Errorf("must never cross-sell a live pillar, got %s", cs.CapabilityID)
	}
}

func TestSelectCrossSellStateAwareCopy(t *testing.T) {
	withAllPillarsLaunched(t) // exercises the post-Phase-1 cross-sell logic
	// Absent (no row) ⇒ the "why add it" pitch.
	absent := waLive()
	absent.Orders7d = 3
	cs := selectCrossSell(absent, nil)
	if cs == nil || cs.Rationale != crossSells[1].absentCopy {
		t.Fatalf("absent website copy = %q, want the absent pitch", rationaleOf(cs))
	}
	// A test/canceled row ⇒ the "you're set up, go live" nudge.
	for _, state := range []string{"test", "canceled"} {
		paused := waLive()
		paused.Orders7d = 3
		paused.Entitlements["website"] = state
		cs := selectCrossSell(paused, nil)
		if cs == nil || cs.Rationale != crossSells[1].pausedCopy {
			t.Errorf("state %q copy = %q, want the paused nudge", state, rationaleOf(cs))
		}
	}
}

func rationaleOf(r *Recommendation) string {
	if r == nil {
		return "<nil>"
	}
	return r.Rationale
}

func TestSelectCrossSellDismissalSuppression(t *testing.T) {
	withAllPillarsLaunched(t) // exercises the post-Phase-1 cross-sell logic
	s := waLive()
	s.Orders7d = 3 // earns crosssell_website
	// Dismissed once inside the window ⇒ suppressed (one "no thanks" mutes it).
	if cs := selectCrossSell(s, map[string]int{"crosssell_website": 1}); cs != nil {
		t.Errorf("a single dismissal must suppress the cross-sell, got %s", cs.CapabilityID)
	}
	// Unrelated dismissal doesn't suppress it.
	if cs := selectCrossSell(s, map[string]int{"crosssell_reviews": 3}); cs == nil {
		t.Error("an unrelated dismissal must not suppress crosssell_website")
	}
}

func TestInjectCrossSellGates(t *testing.T) {
	withAllPillarsLaunched(t) // exercises the post-Phase-1 cross-sell logic
	earned := waLive()
	earned.Orders7d = 3 // earns crosssell_website

	thisWeek := func(n int) []Recommendation {
		out := make([]Recommendation, n)
		for i := range out {
			out[i] = Recommendation{CapabilityID: "winback_whatsapp", Urgency: UrgencyThisWeek}
		}
		return out
	}

	t.Run("appended last as this_week when there is room and no urgent work", func(t *testing.T) {
		recs := injectCrossSell(thisWeek(3), earned, nil, "ws1")
		if len(recs) != 4 {
			t.Fatalf("len = %d, want 4 (3 real + 1 cross-sell)", len(recs))
		}
		last := recs[3]
		if last.CapabilityID != "crosssell_website" || last.Urgency != UrgencyThisWeek {
			t.Errorf("last rec = %s/%s, want crosssell_website/this_week", last.CapabilityID, last.Urgency)
		}
		if last.WorkspaceID != "ws1" {
			t.Errorf("cross-sell workspace_id = %q, want ws1", last.WorkspaceID)
		}
	})

	t.Run("suppressed when any do_now is present", func(t *testing.T) {
		recs := append(thisWeek(2), Recommendation{CapabilityID: "reply_enquiry", Urgency: UrgencyDoNow})
		got := injectCrossSell(recs, earned, nil, "ws1")
		if len(got) != 3 {
			t.Errorf("do_now present: len = %d, want 3 (no cross-sell)", len(got))
		}
	})

	t.Run("suppressed when the brief is already full", func(t *testing.T) {
		got := injectCrossSell(thisWeek(maxRecs), earned, nil, "ws1")
		if len(got) != maxRecs {
			t.Errorf("full brief: len = %d, want %d (no cross-sell)", len(got), maxRecs)
		}
	})

	t.Run("no earned target ⇒ unchanged", func(t *testing.T) {
		got := injectCrossSell(thisWeek(1), waLive(), nil, "ws1") // Orders7d=0, nothing earned
		if len(got) != 1 {
			t.Errorf("nothing earned: len = %d, want 1", len(got))
		}
	})
}
