// Package intel is the Brain: a data-driven, multi-agent reasoning engine that reads
// the unified business data (the spine) and the platform's capabilities, then produces
// the Daily Business Brief + ranked, actionable recommendations. It is a leaf package
// (imports llm, never bot) — bot.PostgresStore implements its DataSource + Store ifaces.
// See INTELLIGENCE_PLAN.md.
package intel

import "time"

// Agent is one specialist in the roster (a row of intel_agents, optionally overridden
// per business). The skill prompt is editable from the admin panel / per business.
type Agent struct {
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`
	SkillPrompt string `json:"skill_prompt"`
	ModelTier   string `json:"model_tier"` // fast | smart
	DataScope   string `json:"data_scope"` // all|customers|orders|marketing|website|ads
	Enabled     bool   `json:"enabled"`
	Position    int    `json:"position"`
	Goal        string `json:"goal,omitempty"` // per-business goal for this agent (override only)
}

// Override is a workspace's customization of a global agent (NULL fields inherit).
type Override struct {
	AgentSlug   string
	SkillPrompt *string
	Enabled     *bool
	Goal        string
}

// effective applies a per-business override on top of a global template.
func (a Agent) effective(o Override) Agent {
	if o.SkillPrompt != nil && *o.SkillPrompt != "" {
		a.SkillPrompt = *o.SkillPrompt
	}
	if o.Enabled != nil {
		a.Enabled = *o.Enabled
	}
	a.Goal = o.Goal
	return a
}

// CustomerBrief is a compact customer reference for agent context / action targets.
type CustomerBrief struct {
	Phone        string `json:"phone"`
	Name         string `json:"name,omitempty"`
	SpentPaise   int64  `json:"spent_paise"`
	Orders       int    `json:"orders"`
	LastActivity string `json:"last_activity,omitempty"`
}

// Snapshot is the computed Business Context — a token-frugal structured summary of the
// business, assembled from the spine via SQL aggregates (0 LLM tokens). Agents reason
// over this, never over raw rows.
type Snapshot struct {
	GrowthGoals string `json:"growth_goals,omitempty"`

	Revenue7dPaise  int64 `json:"revenue_7d_paise"`
	Revenue30dPaise int64 `json:"revenue_30d_paise"`
	OrdersTotal     int   `json:"orders_total"`
	OrdersPaid      int   `json:"orders_paid"`
	CustomersTotal  int   `json:"customers_total"`

	WinBackCount    int `json:"winback_count"`   // ≥1 order, no activity 30d
	DormantCount    int `json:"dormant_count"`   // no activity 60d
	AbandonedCount  int `json:"abandoned_count"` // orders left unpaid
	NeedsReplyCount int `json:"needs_reply_count"`
	ComplaintsCount int `json:"complaints_count"` // unhappy customers (low rating / complaint) to respond to
	OptedInAudience int `json:"opted_in_audience"`

	TopCustomers    []CustomerBrief `json:"top_customers,omitempty"`
	AtRiskCustomers []CustomerBrief `json:"at_risk_customers,omitempty"`
}

// Finding is one agent observation + the action it recommends (from the capability set).
type Finding struct {
	AgentSlug    string `json:"agent_slug"`
	Observation  string `json:"observation"`
	CapabilityID string `json:"capability_id"`
	Title        string `json:"title"`
	Rationale    string `json:"rationale"`
	Target       string `json:"target,omitempty"` // audience/segment/customer the action applies to
	Impact       int    `json:"impact"`           // 0–100 estimated impact
	Confidence   int    `json:"confidence"`       // 0–100
}

// Recommendation is a persisted, approve-first next-best-action.
type Recommendation struct {
	ID           string    `json:"id"`
	WorkspaceID  string    `json:"workspace_id"`
	AgentSlug    string    `json:"agent_slug"`
	CapabilityID string    `json:"capability_id"`
	Title        string    `json:"title"`
	Rationale    string    `json:"rationale"`
	Target       string    `json:"target,omitempty"`
	ImpactScore  int       `json:"impact_score"`
	Status       string    `json:"status"` // suggested|approved|dismissed|executed
	CreatedAt    time.Time `json:"created_at"`
}

// Brief is the Daily Business Brief: yesterday's-style numbers + a synthesized summary
// + the ranked recommended actions.
type Brief struct {
	WorkspaceID     string           `json:"workspace_id"`
	Snapshot        Snapshot         `json:"snapshot"`
	Summary         string           `json:"summary"`
	Recommendations []Recommendation `json:"recommendations"`
	GeneratedAt     time.Time        `json:"generated_at"`
}
