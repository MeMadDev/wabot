package intel

import "testing"

func ptr[T any](v T) *T { return &v }

func TestEffectiveAgent(t *testing.T) {
	base := Agent{Slug: "retention", SkillPrompt: "global skill", Enabled: true, ModelTier: "smart"}

	t.Run("override skill + goal", func(t *testing.T) {
		got := base.effective(Override{AgentSlug: "retention", SkillPrompt: ptr("custom skill"), Goal: "grow repeats"})
		if got.SkillPrompt != "custom skill" {
			t.Errorf("skill not overridden: %q", got.SkillPrompt)
		}
		if got.Goal != "grow repeats" {
			t.Errorf("goal not applied: %q", got.Goal)
		}
		if !got.Enabled {
			t.Error("enabled should inherit (nil override) as true")
		}
	})

	t.Run("nil skill inherits global", func(t *testing.T) {
		got := base.effective(Override{AgentSlug: "retention", SkillPrompt: nil})
		if got.SkillPrompt != "global skill" {
			t.Errorf("skill should inherit: %q", got.SkillPrompt)
		}
	})

	t.Run("disable per business", func(t *testing.T) {
		got := base.effective(Override{AgentSlug: "retention", Enabled: ptr(false)})
		if got.Enabled {
			t.Error("agent should be disabled by the override")
		}
	})
}

func TestFeedbackWeightAndLearning(t *testing.T) {
	// weight: no history neutral; all-approved boosts; all-dismissed dampens.
	if w := (Feedback{}).weight(); w != 1.0 {
		t.Errorf("no history weight = %v, want 1.0", w)
	}
	if w := (Feedback{Approved: 4}).weight(); w != 1.5 {
		t.Errorf("all-approved weight = %v, want 1.5", w)
	}
	if w := (Feedback{Dismissed: 4}).weight(); w != 0.5 {
		t.Errorf("all-dismissed weight = %v, want 0.5", w)
	}

	// Two equal findings; the one whose capability the owner keeps dismissing ranks lower.
	findings := []Finding{
		{CapabilityID: "winback_whatsapp", Title: "liked", Target: "a", Impact: 80, Confidence: 100},
		{CapabilityID: "launch_campaign", Title: "disliked", Target: "b", Impact: 80, Confidence: 100},
	}
	fb := map[string]Feedback{
		"winback_whatsapp": {Approved: 5},
		"launch_campaign":  {Dismissed: 5},
	}
	recs := rankFindings("ws", findings, fb)
	if recs[0].Title != "liked" {
		t.Errorf("learning failed: expected the approved-history action first, got %q", recs[0].Title)
	}
	if recs[0].ImpactScore <= recs[1].ImpactScore {
		t.Errorf("expected the liked capability to outrank the disliked one: %d vs %d", recs[0].ImpactScore, recs[1].ImpactScore)
	}
}

func TestValidCapability(t *testing.T) {
	if !ValidCapability("winback_whatsapp") {
		t.Error("winback_whatsapp should be a real capability")
	}
	if ValidCapability("nuke_competitor") {
		t.Error("unknown capability must be rejected (no hallucinated actions)")
	}
	if ValidCapability(" launch_campaign ") != true {
		t.Error("capability id should be trimmed before validation")
	}
}

func TestRankFindings(t *testing.T) {
	findings := []Finding{
		{AgentSlug: "a", CapabilityID: "winback_whatsapp", Title: "low", Target: "x", Impact: 40, Confidence: 50}, // score 20
		{AgentSlug: "b", CapabilityID: "launch_campaign", Title: "high", Target: "y", Impact: 90, Confidence: 90}, // score 81
		{AgentSlug: "c", CapabilityID: "winback_whatsapp", Title: "dup", Target: "x", Impact: 99, Confidence: 99}, // dup of first key
		{AgentSlug: "d", CapabilityID: "request_review", Title: "", Target: "z", Impact: 80, Confidence: 80},      // dropped — no title? title empty kept here (ranking doesn't filter title)
	}
	recs := rankFindings("ws1", findings, nil)
	// One recommendation PER CAPABILITY (winback, launch_campaign, request_review).
	if len(recs) != 3 {
		t.Fatalf("expected 3 recs (one per capability), got %d", len(recs))
	}
	// winback keeps its highest-impact variant ("dup", 99×99) and appears exactly once.
	count := 0
	var winbackTitle string
	for _, r := range recs {
		if r.CapabilityID == "winback_whatsapp" {
			count++
			winbackTitle = r.Title
		}
	}
	if count != 1 {
		t.Errorf("expected winback collapsed to 1, got %d", count)
	}
	if winbackTitle != "dup" {
		t.Errorf("expected the highest-impact winback variant 'dup', got %q", winbackTitle)
	}
	// Ranked by score: winback 'dup' (98) outranks launch 'high' (81).
	if recs[0].Title != "dup" {
		t.Errorf("expected 'dup' ranked first, got %q (score %d)", recs[0].Title, recs[0].ImpactScore)
	}
}
