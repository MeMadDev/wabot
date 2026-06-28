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
	recs := rankFindings("ws1", findings)
	if len(recs) < 2 {
		t.Fatalf("expected at least 2 recs, got %d", len(recs))
	}
	// Highest impact first.
	if recs[0].Title != "high" {
		t.Errorf("expected 'high' ranked first, got %q (score %d)", recs[0].Title, recs[0].ImpactScore)
	}
	// Dedup by (capability,target): only one winback_whatsapp|x.
	count := 0
	for _, r := range recs {
		if r.CapabilityID == "winback_whatsapp" && r.Target == "x" {
			count++
		}
	}
	if count != 1 {
		t.Errorf("expected winback|x deduped to 1, got %d", count)
	}
}
