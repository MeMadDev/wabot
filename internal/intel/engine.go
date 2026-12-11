package intel

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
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
	// capability + the proven conversion of past sends (the learning signal). May
	// return nil with no error (no history).
	CapabilityFeedback(wsID string) (map[string]Feedback, error)
	// ComputeOutcomes measures the result of this workspace's executed actions (0
	// tokens, pure SQL) and reconciles rec status against linked campaigns. Called at
	// the START of GenerateBrief so this brief's ranking + proof reflect reality.
	ComputeOutcomes(wsID string) error
	// RecentRecommendationHistory returns this workspace's last `limit` recommendations
	// (any status), newest first — the agent-memory block (BRAIN_V2_PLAN §6). Each
	// carries a compact, pre-formatted outcome summary (rupees string, never paise).
	RecentRecommendationHistory(wsID string, limit int) ([]RecHistory, error)
	// RecentDismissals counts this workspace's dismissed recommendations per capability
	// since `since` — the deterministic anti-nag backstop: a capability dismissed
	// ≥dismissalSuppressThreshold times in the window is dropped before ranking (§6).
	RecentDismissals(wsID string, since time.Time) (map[string]int, error)
	// SaveBrief persists the brief + its recommendations, assigning their ids.
	SaveBrief(b *Brief) error
}

// Agent-memory tuning (BRAIN_V2_PLAN §6/§7.1): how many past recommendations each agent
// sees, and the dismissal backstop — a capability the owner dismissed at least
// dismissalSuppressThreshold times inside dismissalWindow is dropped before ranking.
const (
	agentMemoryLimit           = 10
	dismissalWindow            = 14 * 24 * time.Hour
	dismissalSuppressThreshold = 2
)

// Cross-sell injection tuning (S5, BRAIN_V2_S5_SPEC §D5): the persisted rec cap the
// gentle whisper must fit under (a full brief gets none), plus its stricter anti-nag —
// a SINGLE dismissal mutes a cross-sell for a whole month.
const (
	maxRecs                   = 8
	crossSellDismissalWindow  = 30 * 24 * time.Hour
	crossSellDismissThreshold = 1
)

// Feedback is a capability's historical reception for a business (the learning loop):
// how often the owner approved vs dismissed recommendations of this kind, plus the
// proven conversion of past sends (how many recipients came back).
type Feedback struct {
	Approved  int
	Dismissed int
	// Outcome signal (BRAIN_V2_PLAN §5.3): across this capability's executed recs,
	// how many recipients were sent to vs came back. Both 0 with no send history —
	// and for legacy outcome blobs that predate these keys (the SQL is NULL-tolerant).
	Sent     int
	Returned int
}

// weight turns reception history into a ranking multiplier: two independent signals
// MULTIPLY. The owner's approve/dismiss reception lives in [0.5, 1.5] (keeps-approving
// rises, keeps-dismissing falls); the proven conversion — recipients who came back
// after a send — lives in [0.8, 1.3]. Either is neutral (1.0) with no history, so a
// capability with no send history ranks exactly as it did before (backward compatible).
func (f Feedback) weight() float64 {
	approve := 1.0
	if total := f.Approved + f.Dismissed; total > 0 {
		approve = 0.5 + float64(f.Approved)/float64(total) // 0%→0.5x, 100%→1.5x
	}
	conversion := 1.0
	if f.Sent > 0 {
		rate := float64(f.Returned) / float64(f.Sent)
		if rate > 1 {
			rate = 1 // returned can't exceed sent; guard the ratio
		}
		conversion = 0.8 + 0.5*rate // 0%→0.8x, 100%→1.3x
	}
	return approve * conversion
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
	now    func() time.Time // injectable for tests (guard.go, festivals)

	// Regeneration guard state (guard.go): per-workspace singleflight + throttle,
	// shared by GET /api/brief stale-regen and POST /api/brief/refresh. lastDraft is
	// the sibling per-workspace throttle for the on-demand template drafts
	// (DraftTemplateGuarded), so an authed owner can't spam token-burning draft calls.
	mu        sync.Mutex
	inflight  map[string]*flight
	lastGen   map[string]time.Time
	lastDraft map[string]time.Time
}

// New builds an Engine.
func New(store Store, models Models) *Engine {
	return &Engine{
		store:     store,
		models:    models,
		now:       time.Now,
		inflight:  map[string]*flight{},
		lastGen:   map[string]time.Time{},
		lastDraft: map[string]time.Time{},
	}
}

// GenerateBrief runs the full Brain for one workspace: assemble context → run the
// enabled effective agents → collect findings → rank into recommendations → synthesize
// a summary → persist. Returns the Brief. On-demand (callers cache the persisted row).
func (e *Engine) GenerateBrief(ctx context.Context, wsID string) (*Brief, error) {
	// Learning loop (BRAIN_V2_PLAN §5.3): before reading the snapshot, attribute the
	// outcomes of past actions + reconcile executed status, so this brief's ranking
	// and proof reflect what actually worked. Best-effort — a failure here degrades
	// learning, it must never block the brief (0 tokens, pure SQL).
	_ = e.store.ComputeOutcomes(wsID)

	snap, err := e.store.BusinessSnapshot(wsID)
	if err != nil {
		return nil, fmt.Errorf("snapshot: %w", err)
	}
	// Phase 1: advise on launched pillars only (WhatsApp) — see launched.go.
	scopeToLaunched(&snap)
	// Festivals are computed here (not in the store): deterministic, 0-token, and
	// testable via the injected clock. 21-day lookahead per BRAIN_V2_PLAN §7.1.
	snap.UpcomingFestivals = Upcoming(e.now(), festivalLookahead)
	agents, err := e.EffectiveAgents(wsID)
	if err != nil {
		return nil, fmt.Errorf("agents: %w", err)
	}
	// Agent memory (BRAIN_V2_PLAN §6): every agent sees the same recent-recommendation
	// history so it won't re-nag a dismissed idea or miss a win. Best-effort — a read
	// failure just means no memory this run, never a blocked brief.
	history, _ := e.store.RecentRecommendationHistory(wsID, agentMemoryLimit)

	// Run each enabled agent (sequential v1; parallelize later). A failing agent is
	// skipped, never fatal — the brief still ships with the other agents' findings.
	var findings []Finding
	for _, a := range agents {
		if !a.Enabled {
			continue
		}
		fs, err := e.runAgent(ctx, a, snap, history)
		if err != nil {
			continue
		}
		findings = append(findings, fs...)
	}

	// Critic: drop any recommendation whose data precondition isn't actually present,
	// so the owner never sees confident-but-baseless advice (deterministic, 0-token).
	grounded, _ := groundFindings(findings, snap)
	// Entitlement gate (S5, §D3): drop any action whose pillar isn't LIVE — never advise
	// an un-executable action (no paywall dead-ends). Applied on `grounded` so a gated
	// action also never reaches suppression, ranking, or the chief-of-staff synthesis.
	grounded = gateExecutable(grounded, liveSet(snap))
	// Anti-nag backstop (BRAIN_V2_PLAN §6): the LLM can't be trusted to self-police, so
	// drop pre-ranking any capability the owner has dismissed ≥dismissalSuppressThreshold
	// times in the last dismissalWindow (deterministic, 0-token). Applied to `grounded`
	// so the suppressed capability also never reaches the chief-of-staff synthesis.
	dismissals, _ := e.store.RecentDismissals(wsID, e.now().Add(-dismissalWindow))
	grounded = suppressDismissed(grounded, dismissals)
	// Learning loop: bias ranking by this business's past approve/dismiss reception.
	feedback, _ := e.store.CapabilityFeedback(wsID)
	recs := rankFindings(wsID, grounded, feedback)
	// Chief-of-staff synthesis (synthesis.go): ONE smart-tier call over ALL grounded
	// findings + the full snapshot dedups, resolves conflicts, sets urgency tiers, and
	// writes the summary — inside a deterministic cage. Its urgencies OVERRIDE the
	// rankFindings defaults for the recs it names, and it may drop a few (never the
	// customer-service tier floor). Any failure keeps the default tiers + a one-liner.
	summary, recs := e.synthesize(ctx, snap, grounded, recs)

	// Cross-sell (S5): after all real work, whisper ≤1 gentle growth nudge toward a
	// pillar the business hasn't unlocked — never above urgent work, only when there's
	// room, suppressed the moment it's dismissed. Deterministic, 0 added LLM tokens (one
	// extra RecentDismissals read over a 30-day window).
	dismissed30d, _ := e.store.RecentDismissals(wsID, e.now().Add(-crossSellDismissalWindow))
	recs = injectCrossSell(recs, snap, dismissed30d, wsID)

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

func (e *Engine) runAgent(ctx context.Context, a Agent, snap Snapshot, history []RecHistory) ([]Finding, error) {
	system := buildAgentSystemPrompt(a)
	user := buildAgentUserMessage(a, snap, history)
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
		f.CapabilityID = normalizeCapabilityID(f.CapabilityID)
		if !ValidCapability(f.CapabilityID) || isCrossSell(f.CapabilityID) {
			continue // drop hallucinated/unknown actions AND any agent-emitted cross-sell (engine-only, D1)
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

// normalizeCapabilityID canonicalises a model-emitted id at each ingestion point (the
// specialist findings in runAgent, the chief-of-staff actions in applySynthesis), so
// every map lookup downstream (gate SKUs, critic grounding, urgency, tier floor,
// synthesis tier/drop, feedback) sees the same key as the Registry
// ("  Launch_Campaign " -> "launch_campaign").
func normalizeCapabilityID(id string) string {
	return strings.ToLower(strings.TrimSpace(id))
}

// suppressDismissed drops findings whose capability the owner has dismissed at least
// dismissalSuppressThreshold times inside the memory window — the deterministic half of
// the anti-nag rule (BRAIN_V2_PLAN §6). The softer single-dismissal case is left to the
// prompt + the existing approve/dismiss feedback weight, because "the data changed
// materially" is a judgment call. No dismissals ⇒ findings pass through untouched.
func suppressDismissed(findings []Finding, dismissals map[string]int) []Finding {
	if len(dismissals) == 0 {
		return findings
	}
	kept := findings[:0:0]
	for _, f := range findings {
		if dismissals[f.CapabilityID] >= dismissalSuppressThreshold {
			continue
		}
		kept = append(kept, f)
	}
	return kept
}

// rankFindings keeps the single highest-impact recommendation PER CAPABILITY (so the
// owner sees "win back lapsed customers" once, not three near-duplicate phrasings from
// different agents), scores by impact×confidence biased by the business's learned
// reception, and returns them ranked. Deterministic — no tokens.
func rankFindings(wsID string, findings []Finding, feedback map[string]Feedback) []Recommendation {
	best := map[string]Recommendation{} // capability_id → its best recommendation
	for _, f := range findings {
		base := f.Impact * f.Confidence / 100
		// Clamp the final score to ≤100: a max-impact finding boosted by the 1.5×
		// feedback weight otherwise lands at 135 (observed live), breaking the
		// 0–100 scale the UI and ranking assume.
		score := clamp(int(float64(base) * feedback[f.CapabilityID].weight()))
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
			Urgency:      defaultUrgency(f.CapabilityID),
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
	if len(recs) > maxRecs {
		recs = recs[:maxRecs]
	}
	return recs
}

// defaultUrgency is the deterministic urgency tier per capability (BRAIN_V2_PLAN
// §3.3): waiting/unhappy customers are always immediate; money sitting in carts and
// sold-out best-sellers are same-day; growth ideas can wait for the week. Checkpoint
// (b)'s chief-of-staff synthesis refines these (with a do_now floor for the first two).
func defaultUrgency(capabilityID string) string {
	switch capabilityID {
	case "follow_up_hot_lead", "reply_enquiry", "address_complaint":
		return UrgencyDoNow
	case "abandoned_cart_nudge", "restock_alert", "teach_bot_answer":
		return UrgencyToday
	default:
		return UrgencyThisWeek
	}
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
