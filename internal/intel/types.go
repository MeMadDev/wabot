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
// Phone is PII and is `omitempty` on purpose (BRAIN_V2_PLAN §7.2 names-only guarantee):
// it is populated ONLY on the server-side audience path (ResolveAudience, never
// serialized to a client), and is deliberately left blank on the snapshot briefs
// (top/at-risk customers) that DO reach the browser — so no raw phone escapes.
type CustomerBrief struct {
	Phone        string `json:"phone,omitempty"`
	Name         string `json:"name,omitempty"`
	SpentPaise   int64  `json:"spent_paise"`
	Orders       int    `json:"orders"`
	LastActivity string `json:"last_activity,omitempty"`
}

// ProductBrief is a compact product-performance line (sold qty + revenue over the
// window the containing snapshot field names, e.g. top_products_7d).
type ProductBrief struct {
	Name         string `json:"name"`
	Qty          int    `json:"qty"`
	RevenuePaise int64  `json:"revenue_paise"`
}

// StockBrief is a restock-alert line: a recent seller whose stock is out or low.
// Stock keeps the raw products.stock semantics ("0" = sold out, "N" = count).
// UnansweredBrief is one open customer question the bot couldn't answer.
type UnansweredBrief struct {
	Question string `json:"question"`
	Asked    int    `json:"times_asked"`
}

type StockBrief struct {
	Name    string `json:"name"`
	Stock   string `json:"stock"`
	Sold30d int    `json:"sold_30d"`
}

// Festival is an upcoming India festival / season window (see festivals.go).
// Date is "YYYY-MM-DD"; DaysAway is IST calendar days from "now".
type Festival struct {
	Name     string `json:"name"`
	Date     string `json:"date"`
	DaysAway int    `json:"days_away"`
}

// CampaignBrief is the outcome of the most recent marketing campaign. Replied/Leads/
// Orders are attributed engagement (campaign-stamped inbound messages / enquiry / order
// events, migration 0029) so the summary can say "your last campaign got 34 leads and 6
// orders". NOTE: any money field added here MUST end _paise so present.go's converter
// catches it — none is carried today (send/engagement counts only, never rupees/paise).
type CampaignBrief struct {
	Name      string    `json:"name"`
	Sent      int       `json:"sent"`
	Delivered int       `json:"delivered"`
	Read      int       `json:"read"`
	Replied   int       `json:"replied"`
	Leads     int       `json:"leads"`
	Orders    int       `json:"orders"`
	SentAt    time.Time `json:"sent_at"`
}

// Snapshot is the computed Business Context — a token-frugal structured summary of the
// business, assembled from the spine via SQL aggregates (0 LLM tokens). Agents reason
// over this, never over raw rows. (v2 fields per BRAIN_V2_PLAN §3.1.)
type Snapshot struct {
	// Identity is one compact line saying what this business is and sells —
	// assembled at snapshot time from workspace/bot/website data, never stored.
	Identity    string `json:"identity,omitempty"`
	GrowthGoals string `json:"growth_goals,omitempty"`

	Revenue7dPaise     int64 `json:"revenue_7d_paise"`
	RevenuePrev7dPaise int64 `json:"revenue_prev7d_paise"` // the 7 days before the last 7 (WoW trend)
	Revenue30dPaise    int64 `json:"revenue_30d_paise"`
	Orders7d           int   `json:"orders_7d"`     // paid orders, last 7 days
	OrdersPrev7d       int   `json:"orders_prev7d"` // paid orders, the 7 days before that
	OrdersTotal        int   `json:"orders_total"`
	OrdersPaid         int   `json:"orders_paid"`
	CustomersTotal     int   `json:"customers_total"`

	WinBackCount    int `json:"winback_count"`   // ≥1 order, no activity 30d
	DormantCount    int `json:"dormant_count"`   // no activity 60d
	AbandonedCount  int `json:"abandoned_count"` // orders left unpaid
	NeedsReplyCount int `json:"needs_reply_count"`
	HotLeadsCount   int `json:"hot_leads_count"`  // open enquiries the bot tagged high buying-intent (ready to buy now)
	ComplaintsCount int `json:"complaints_count"` // unhappy customers (low rating / complaint) to respond to
	OptedInAudience int `json:"opted_in_audience"`

	// Teach your bot (bot health): open questions customers asked that the bot
	// couldn't answer, and the most-asked few (question text only — no customers).
	UnansweredOpenCount int               `json:"unanswered_open_count"`
	TopUnanswered       []UnansweredBrief `json:"top_unanswered,omitempty"`

	// Product intelligence (caps per BRAIN_V2_PLAN §7.1: 5/5 top, 3 declining,
	// 5 restock, 5 never-sold, 5 abandoned product names).
	TopProducts7d     []ProductBrief `json:"top_products_7d,omitempty"`
	TopProducts30d    []ProductBrief `json:"top_products_30d,omitempty"`
	DecliningProducts []ProductBrief `json:"declining_products,omitempty"` // qty/revenue = the RECENT 7d (the declined level)
	RestockAlerts     []StockBrief   `json:"restock_alerts,omitempty"`
	NeverSold         []string       `json:"never_sold,omitempty"`

	AbandonedValuePaise int64    `json:"abandoned_value_paise"`
	AbandonedProducts   []string `json:"abandoned_products,omitempty"`

	AOV30dPaise       int64 `json:"aov_30d_paise"`
	RepeatRatePct     int   `json:"repeat_rate_pct"`
	RepeatBuyersCount int   `json:"repeat_buyers_count"` // buyers with ≥2 paid orders (the numerator of repeat_rate_pct)
	NewCustomers7d    int   `json:"new_customers_7d"`
	Enquiries7d       int   `json:"enquiries_7d"`

	ReviewsAvg30d   float64 `json:"reviews_avg_30d"`
	ReviewsCount30d int     `json:"reviews_count_30d"`

	LastCampaign      *CampaignBrief `json:"last_campaign,omitempty"`
	UpcomingFestivals []Festival     `json:"upcoming_festivals,omitempty"`

	TopCustomers    []CustomerBrief `json:"top_customers,omitempty"`
	AtRiskCustomers []CustomerBrief `json:"at_risk_customers,omitempty"`

	// Entitlement context (S5, BRAIN_V2_S5_SPEC §D6): which pillars this workspace is
	// LIVE on, so the Brain advises only executable actions and can gently cross-sell the
	// rest. LiveSKUs is the set of live pillar skus (EntitledTo over products.Pillars — the
	// exact predicate the send gates use); Entitlements is the raw sku→state map, for
	// state-aware cross-sell copy. NEITHER is serialized to the LLM (present.go strips
	// both) — scopeSnapshot derives the terse, LLM-safe LiveOn line from LiveSKUs instead.
	LiveSKUs     []string          `json:"live_skus,omitempty"`
	Entitlements map[string]string `json:"entitlements,omitempty"`

	// LiveOn is the derived "WhatsApp, Website" channel headline (set per-agent by
	// scopeSnapshot from LiveSKUs). It is the ONLY entitlement signal that reaches an
	// LLM; unset on the raw/persisted snapshot (the agents' view sets it).
	LiveOn string `json:"live_on,omitempty"`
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

// Urgency tiers for a recommendation ("when should the owner act?"). Deterministic
// defaults are assigned per capability in rankFindings; checkpoint (b)'s
// chief-of-staff synthesis refines them.
const (
	UrgencyDoNow    = "do_now"
	UrgencyToday    = "today"
	UrgencyThisWeek = "this_week"
)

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
	Urgency      string    `json:"urgency"` // do_now|today|this_week
	Status       string    `json:"status"`  // suggested|approved|dismissed|executed
	CreatedAt    time.Time `json:"created_at"`
}

// RecHistory is a compact one-line memory of a past recommendation, fed back into each
// agent's context so the roster doesn't nag about a dismissed idea or miss a win
// (BRAIN_V2_PLAN §6). Outcome is a short summary pre-formatted by code — money is a
// rupees STRING, never raw paise into a prompt: a sent action reads "sent, 3 came back
// · ₹2,400"; anything not yet sent is "" (the renderer falls back to the status word).
type RecHistory struct {
	Title        string `json:"title"`
	CapabilityID string `json:"capability_id"`
	Status       string `json:"status"` // suggested|approved|dismissed|executed
	Outcome      string `json:"outcome"`
}

// Brief is the Daily Business Brief: yesterday's-style numbers + a synthesized summary
// + the ranked recommended actions.
type Brief struct {
	WorkspaceID     string           `json:"workspace_id"`
	Snapshot        Snapshot         `json:"snapshot"`
	Summary         string           `json:"summary"`
	Recommendations []Recommendation `json:"recommendations"`
	GeneratedAt     time.Time        `json:"generated_at"`
	// Proof is the 7-day outcome strip, computed live at read time (never persisted).
	Proof *Proof `json:"proof,omitempty"`
}

// RecAudience is the resolved recipients + send linkage persisted on a recommendation
// (the `audience` jsonb, migration 0022). Phones are customer PII and are NEVER
// serialized to a client — list/detail endpoints exclude the column, and the send
// response returns counts + a ≤5-name sample only (BRAIN_V2_PLAN §7.2).
type RecAudience struct {
	Phones       []string   `json:"phones,omitempty"`
	Count        int        `json:"count"`
	OptedInCount int        `json:"opted_in_count"`
	CampaignID   string     `json:"campaign_id,omitempty"`
	TemplateID   string     `json:"template_id,omitempty"` // the marketing_templates row the campaign-loop draft used (additive key, migration 0022)
	SentAt       *time.Time `json:"sent_at,omitempty"`     // frozen at draft→sent by ComputeOutcomes
}

// RecExecution is the non-PII execution state of a recommendation, read back by the
// send endpoint for idempotency + the drafted message. It carries no phone numbers.
type RecExecution struct {
	DraftMessage string
	CampaignID   string
	TemplateID   string
	Count        int
	OptedInCount int
}

// Proof is the 7-day outcome proof strip on GET /api/brief (BRAIN_V2_PLAN §5.3):
// how many actions the owner took this week and what they brought back. Computed
// live from outcomes, never persisted.
type Proof struct {
	Actions7d         int   `json:"actions_7d"`
	CustomersReturned int   `json:"customers_returned"`
	RevenuePaise      int64 `json:"revenue_paise"`
}
