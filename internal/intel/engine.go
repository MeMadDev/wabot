package intel

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/memaddev/wabot/internal/llm"
)

// Store is everything the engine needs from persistence — implemented by
// bot.PostgresStore (intel stays a leaf package).
type Store interface {
	// BusinessSnapshot assembles the token-frugal Business Context (0 LLM tokens).
	BusinessSnapshot(wsID string) (Snapshot, error)
	// ListAgents returns the global agent templates (admin-managed), ordered.
	ListAgents() ([]Agent, error)
	// AgentOverrides returns a workspace's per-business agent customizations.
	AgentOverrides(wsID string) ([]Override, error)
	// CapabilityFeedback returns the workspace's historical approve/dismiss counts per
	// capability (the learning signal). May return nil with no error (no history).
	CapabilityFeedback(wsID string) (map[string]Feedback, error)
	// SaveBrief persists the brief + its recommendations, assigning their ids.
	SaveBrief(b *Brief) error
}

// Feedback is a capability's historical reception for a business (the learning loop):
// how often the owner approved vs dismissed recommendations of this kind.
type Feedback struct {
	Approved  int
	Dismissed int
}

// weight turns reception history into a ranking multiplier in [0.5, 1.5]: capabilities
// the owner keeps approving rise; ones they keep dismissing fall. No history ⇒ neutral.
func (f Feedback) weight() float64 {
	total := f.Approved + f.Dismissed
	if total == 0 {
		return 1.0
	}
	rate := float64(f.Approved) / float64(total)
	return 0.5 + rate // 0%→0.5x, 100%→1.5x
}

// Models holds the tiered providers. Today both are Gemini (smart=pro, fast=flash);
// either can be swapped to Claude/other per task later — the engine never hardcodes a
// vendor. If Smart is nil, Fast is used for everything.
type Models struct {
	Fast  llm.Provider
	Smart llm.Provider
}

func (m Models) pick(tier string) llm.Provider {
	if tier == "smart" && m.Smart != nil {
		return m.Smart
	}
	return m.Fast
}

// Engine orchestrates the agent roster over a business's data.
type Engine struct {
	store  Store
	models Models
	now    func() time.Time
}

// New builds an Engine. now may be nil (defaults to time.Now).
func New(store Store, models Models) *Engine {
	return &Engine{store: store, models: models, now: time.Now}
}

// GenerateBrief runs the full Brain for one workspace: assemble context → run the
// enabled effective agents → collect findings → rank into recommendations → synthesize
// a summary → persist. Returns the Brief. On-demand (callers cache the persisted row).
func (e *Engine) GenerateBrief(ctx context.Context, wsID string) (*Brief, error) {
	snap, err := e.store.BusinessSnapshot(wsID)
	if err != nil {
		return nil, fmt.Errorf("snapshot: %w", err)
	}
	agents, err := e.EffectiveAgents(wsID)
	if err != nil {
		return nil, fmt.Errorf("agents: %w", err)
	}

	// Run each enabled agent (sequential v1; parallelize later). A failing agent is
	// skipped, never fatal — the brief still ships with the other agents' findings.
	var findings []Finding
	for _, a := range agents {
		if !a.Enabled {
			continue
		}
		fs, err := e.runAgent(ctx, a, snap)
		if err != nil {
			continue
		}
		findings = append(findings, fs...)
	}

	// Critic: drop any recommendation whose data precondition isn't actually present,
	// so the owner never sees confident-but-baseless advice (deterministic, 0-token).
	grounded, _ := groundFindings(findings, snap)
	// Learning loop: bias ranking by this business's past approve/dismiss reception.
	feedback, _ := e.store.CapabilityFeedback(wsID)
	recs := rankFindings(wsID, grounded, feedback)
	summary := e.synthesize(ctx, snap, recs)

	brief := &Brief{
		WorkspaceID:     wsID,
		Snapshot:        snap,
		Summary:         summary,
		Recommendations: recs,
		GeneratedAt:     e.now().UTC(),
	}
	if err := e.store.SaveBrief(brief); err != nil {
		return nil, fmt.Errorf("save brief: %w", err)
	}
	return brief, nil
}

// EffectiveAgents merges global templates with per-business overrides, ordered. Used
// by the engine and by the per-business roster view in the API.
func (e *Engine) EffectiveAgents(wsID string) ([]Agent, error) {
	templates, err := e.store.ListAgents()
	if err != nil {
		return nil, err
	}
	overrides, err := e.store.AgentOverrides(wsID)
	if err != nil {
		return nil, err
	}
	bySlug := map[string]Override{}
	for _, o := range overrides {
		bySlug[o.AgentSlug] = o
	}
	out := make([]Agent, 0, len(templates))
	for _, t := range templates {
		if o, ok := bySlug[t.Slug]; ok {
			out = append(out, t.effective(o))
		} else {
			out = append(out, t)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Position < out[j].Position })
	return out, nil
}

// agentFindings is the JSON shape an agent must return.
type agentFindings struct {
	Findings []Finding `json:"findings"`
}

func (e *Engine) runAgent(ctx context.Context, a Agent, snap Snapshot) ([]Finding, error) {
	system := buildAgentSystemPrompt(a)
	user := buildAgentUserMessage(a, snap)
	raw, _, err := e.models.pick(a.ModelTier).GenerateJSON(ctx, system, nil, user)
	if err != nil {
		return nil, err
	}
	var parsed agentFindings
	if err := json.Unmarshal([]byte(stripJSONFence(raw)), &parsed); err != nil {
		return nil, err
	}
	out := make([]Finding, 0, len(parsed.Findings))
	for _, f := range parsed.Findings {
		if !ValidCapability(f.CapabilityID) {
			continue // drop hallucinated/unknown actions
		}
		f.AgentSlug = a.Slug
		f.Impact = clamp(f.Impact)
		f.Confidence = clamp(f.Confidence)
		if strings.TrimSpace(f.Title) == "" {
			continue
		}
		out = append(out, f)
	}
	return out, nil
}

// rankFindings keeps the single highest-impact recommendation PER CAPABILITY (so the
// owner sees "win back lapsed customers" once, not three near-duplicate phrasings from
// different agents), scores by impact×confidence biased by the business's learned
// reception, and returns them ranked. Deterministic — no tokens.
func rankFindings(wsID string, findings []Finding, feedback map[string]Feedback) []Recommendation {
	best := map[string]Recommendation{} // capability_id → its best recommendation
	for _, f := range findings {
		base := f.Impact * f.Confidence / 100
		score := int(float64(base) * feedback[f.CapabilityID].weight())
		if cur, ok := best[f.CapabilityID]; ok && score <= cur.ImpactScore {
			continue
		}
		best[f.CapabilityID] = Recommendation{
			WorkspaceID:  wsID,
			AgentSlug:    f.AgentSlug,
			CapabilityID: f.CapabilityID,
			Title:        f.Title,
			Rationale:    f.Rationale,
			Target:       f.Target,
			ImpactScore:  score,
			Status:       "suggested",
		}
	}
	recs := make([]Recommendation, 0, len(best))
	for _, r := range best {
		recs = append(recs, r)
	}
	sort.SliceStable(recs, func(i, j int) bool {
		if recs[i].ImpactScore != recs[j].ImpactScore {
			return recs[i].ImpactScore > recs[j].ImpactScore
		}
		return recs[i].CapabilityID < recs[j].CapabilityID // stable order for equal scores
	})
	if len(recs) > 8 {
		recs = recs[:8]
	}
	return recs
}

// synthesize asks the fast model for a short, plain-spoken morning-brief paragraph over
// the numbers + the top actions. One LLM call; falls back to a deterministic line.
func (e *Engine) synthesize(ctx context.Context, snap Snapshot, recs []Recommendation) string {
	data, _ := json.Marshal(map[string]any{"numbers": snap, "actions": recs})
	system := "You write a short morning update for an Indian small-shop owner who is NOT technical. " +
		"Talk like a helpful friend, in very simple everyday English. NO business jargon at all (never say words like " +
		"'lifetime value', 'conversion', 'at-risk', 'churn', 'upsell', 'retention', 'segment'). Use rupees for money. " +
		"Warm and encouraging. 2-3 short sentences: what happened, then the 1-2 most useful things to do today. No markdown."
	out, _, err := e.models.pick("fast").Generate(ctx, system, nil, string(data))
	if out = strings.TrimSpace(out); err == nil && out != "" {
		return out
	}
	return fmt.Sprintf("You have %d things to act on today across %d customers.", len(recs), snap.CustomersTotal)
}

func clamp(n int) int {
	if n < 0 {
		return 0
	}
	if n > 100 {
		return 100
	}
	return n
}

// stripJSONFence removes a ```json … ``` fence some models wrap output in.
func stripJSONFence(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	return strings.TrimSpace(s)
}
