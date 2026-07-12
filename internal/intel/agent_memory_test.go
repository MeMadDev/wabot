package intel

import (
	"strings"
	"testing"
)

// estTokens is a cheap, deterministic token estimate (~4 chars/token) — enough to
// assert the agent-memory block stays inside its BRAIN_V2_PLAN §6 budget without a
// tokenizer dependency.
func estTokens(s string) int { return len(s) / 4 }

func TestRenderHistoryFormat(t *testing.T) {
	hist := []RecHistory{
		{Title: "Win back quiet regulars", CapabilityID: "winback_whatsapp", Status: "executed", Outcome: "sent, 3 came back · ₹2,400"},
		{Title: "Ask for reviews", CapabilityID: "request_review", Status: "dismissed"},
		{Title: "Nudge unfinished orders", CapabilityID: "abandoned_cart_nudge", Status: "approved"},
		{Title: "Reply to waiting customers", CapabilityID: "reply_enquiry", Status: "suggested"},
		{Title: "Restock the bestseller", CapabilityID: "restock_alert", Status: "executed", Outcome: "sent"},
	}
	block := renderHistory(hist)

	// A win renders its outcome verbatim (money is a pre-formatted rupees string).
	if !strings.Contains(block, `- "Win back quiet regulars" (winback_whatsapp) — sent, 3 came back · ₹2,400`) {
		t.Errorf("win line missing/wrong:\n%s", block)
	}
	// A dismissed rec (no outcome) falls back to the status word.
	if !strings.Contains(block, `- "Ask for reviews" (request_review) — dismissed`) {
		t.Errorf("dismissed line missing/wrong:\n%s", block)
	}
	// Approved / suggested / executed-without-outcome fall back to their status words.
	for _, want := range []string{
		`(abandoned_cart_nudge) — approved`,
		`(reply_enquiry) — suggested`,
		`(restock_alert) — sent`,
	} {
		if !strings.Contains(block, want) {
			t.Errorf("expected line fragment %q in:\n%s", want, block)
		}
	}
	// It is a plain one-line-each block, NOT JSON.
	if strings.Contains(block, "{") || strings.Contains(block, `":`) {
		t.Errorf("history block must be plain lines, not JSON:\n%s", block)
	}
	if lines := strings.Count(block, "\n- "); lines != len(hist) {
		t.Errorf("expected %d memory lines, got %d:\n%s", len(hist), lines, block)
	}
}

func TestRenderHistoryEmpty(t *testing.T) {
	if got := renderHistory(nil); got != "" {
		t.Errorf("no history must render no block, got %q", got)
	}
}

// TestRenderHistoryTokenCap proves the ~25 tokens/line budget: a full 10-line block of
// realistic recommendations stays within ~250 tokens (BRAIN_V2_PLAN §6, "~+250 tokens
// per agent"), and a pathologically long title is truncated so one line can't blow it.
func TestRenderHistoryTokenCap(t *testing.T) {
	hist := make([]RecHistory, agentMemoryLimit) // 10
	for i := range hist {
		hist[i] = RecHistory{
			Title:        "Win back the customers who went quiet",
			CapabilityID: "winback_whatsapp",
			Status:       "executed",
			Outcome:      "sent, 4 came back · ₹12,500",
		}
	}
	block := renderHistory(hist)
	if got := estTokens(block); got > 260 {
		t.Errorf("10-line memory block ≈ %d tokens, want ≤ ~260 (§6 budget ~250)", got)
	}
	// Per-line cap: no line exceeds ~30 tokens (~120 chars) even at full length.
	for _, ln := range strings.Split(strings.TrimSpace(block), "\n") {
		if estTokens(ln) > 30 {
			t.Errorf("memory line ≈ %d tokens (>30): %q", estTokens(ln), ln)
		}
	}

	// A 300-char title is truncated to the cap + ellipsis (bounds the line).
	long := renderHistory([]RecHistory{{
		Title: strings.Repeat("very long title ", 20), CapabilityID: "launch_campaign", Status: "suggested",
	}})
	if !strings.Contains(long, "…") {
		t.Errorf("an over-long title must be truncated with an ellipsis:\n%s", long)
	}
	for _, ln := range strings.Split(strings.TrimSpace(long), "\n") {
		if strings.HasPrefix(ln, "- ") && len([]rune(ln)) > 100 {
			t.Errorf("truncated line still too long (%d runes): %q", len([]rune(ln)), ln)
		}
	}
}

// TestAgentMemoryGuardrailOnce proves the anti-nag guardrail is composed into the system
// prompt exactly once (BRAIN_V2_PLAN §6, R1 — composed in code, never per-prompt).
func TestAgentMemoryGuardrailOnce(t *testing.T) {
	sys := buildAgentSystemPrompt(Agent{Slug: "retention", SkillPrompt: "you are a retention specialist"})
	const marker = "YOU HAVE A MEMORY"
	if n := strings.Count(sys, marker); n != 1 {
		t.Fatalf("anti-nag guardrail should appear exactly once, found %d", n)
	}
	// The two behaviours the guardrail must instruct: don't repeat a dismissed idea;
	// build on a win.
	if !strings.Contains(sys, "DISMISSED") || !strings.Contains(sys, "WORKED") {
		t.Errorf("guardrail must cover both the dismissed-idea and the past-win cases:\n%s", sys)
	}
}

// TestBuildAgentUserMessageIncludesHistory proves the recent-history block rides the
// user message (scoped context + goal + memory).
func TestBuildAgentUserMessageIncludesHistory(t *testing.T) {
	a := Agent{Slug: "sales", DataScope: "orders"}
	snap := Snapshot{GrowthGoals: "grow repeat orders"}
	hist := []RecHistory{{Title: "Ask for reviews", CapabilityID: "request_review", Status: "dismissed"}}
	msg := buildAgentUserMessage(a, snap, hist)
	if !strings.Contains(msg, "What you've recently suggested") {
		t.Errorf("user message missing the memory block:\n%s", msg)
	}
	if !strings.Contains(msg, "grow repeat orders") {
		t.Errorf("user message missing the business goal:\n%s", msg)
	}
	// No history ⇒ no memory block appended.
	if strings.Contains(buildAgentUserMessage(a, snap, nil), "What you've recently suggested") {
		t.Error("empty history must not add a memory block")
	}
}
