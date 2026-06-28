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
	// SaveBrief persists the brief + its recommendations, assigning their ids.
	SaveBrief(b *Brief) error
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

	recs := rankFindings(wsID, findings)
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

// rankFindings dedups by (capability,target), scores by impact×confidence, and returns
// the top recommendations (approve-first, status=suggested). Deterministic — no tokens.
func rankFindings(wsID string, findings []Finding) []Recommendation {
	seen := map[string]bool{}
	var recs []Recommendation
	for _, f := range findings {
		key := f.CapabilityID + "|" + strings.ToLower(strings.TrimSpace(f.Target))
		if seen[key] {
			continue
		}
		seen[key] = true
		recs = append(recs, Recommendation{
			WorkspaceID:  wsID,
			AgentSlug:    f.AgentSlug,
			CapabilityID: f.CapabilityID,
			Title:        f.Title,
			Rationale:    f.Rationale,
			Target:       f.Target,
			ImpactScore:  f.Impact * f.Confidence / 100,
			Status:       "suggested",
		})
	}
	sort.SliceStable(recs, func(i, j int) bool { return recs[i].ImpactScore > recs[j].ImpactScore })
	if len(recs) > 8 {
		recs = recs[:8] // cap the brief; log-worthy truncation acceptable at v1
	}
	return recs
}

// synthesize asks the fast model for a short, plain-spoken morning-brief paragraph over
// the numbers + the top actions. One LLM call; falls back to a deterministic line.
func (e *Engine) synthesize(ctx context.Context, snap Snapshot, recs []Recommendation) string {
	data, _ := json.Marshal(map[string]any{"numbers": snap, "actions": recs})
	system := "You write a one-paragraph morning business brief for an Indian small-business owner. " +
		"Plain, warm, specific, no jargon, no markdown. Mention the key numbers and what to do today. 3-4 sentences max."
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
