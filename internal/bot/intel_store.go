package bot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/memaddev/wabot/internal/importer"
	"github.com/memaddev/wabot/internal/intel"
)

// bot.PostgresStore implements intel.Store (the Brain reads the spine; intel stays a
// leaf package). The Business Snapshot SQL lives in intel_snapshot.go (R2); this file
// holds the roster, brief and recommendation stores.

var _ intel.Store = (*PostgresStore)(nil)

// ListAgents returns the global agent templates (admin-managed), ordered.
func (s *PostgresStore) ListAgents() ([]intel.Agent, error) {
	rows, err := s.pool.Query(context.Background(),
		`select slug, name, description, skill_prompt, model_tier, data_scope, enabled, position
		   from intel_agents order by position, slug`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []intel.Agent
	for rows.Next() {
		var a intel.Agent
		if err := rows.Scan(&a.Slug, &a.Name, &a.Description, &a.SkillPrompt, &a.ModelTier, &a.DataScope, &a.Enabled, &a.Position); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// AgentOverrides returns a workspace's per-business agent customizations.
func (s *PostgresStore) AgentOverrides(wsID string) ([]intel.Override, error) {
	rows, err := s.pool.Query(context.Background(),
		`select agent_slug, skill_prompt, enabled, goal from workspace_intel_agents where workspace_id=$1`, wsID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []intel.Override
	for rows.Next() {
		var o intel.Override
		if err := rows.Scan(&o.AgentSlug, &o.SkillPrompt, &o.Enabled, &o.Goal); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// UpdateAgent edits a global agent template (admin). Only the editable fields.
func (s *PostgresStore) UpdateAgent(a intel.Agent) error {
	_, err := s.pool.Exec(context.Background(),
		`update intel_agents set name=$2, description=$3, skill_prompt=$4, model_tier=$5,
		   data_scope=$6, enabled=$7, position=$8 where slug=$1`,
		a.Slug, a.Name, a.Description, a.SkillPrompt, a.ModelTier, a.DataScope, a.Enabled, a.Position)
	return err
}

// UpsertAgentOverride sets a workspace's per-business customization of an agent. A nil
// skill/enabled clears that override (back to inheriting the global template).
func (s *PostgresStore) UpsertAgentOverride(wsID string, o intel.Override) error {
	var skill any
	if o.SkillPrompt != nil {
		skill = *o.SkillPrompt
	}
	var enabled any
	if o.Enabled != nil {
		enabled = *o.Enabled
	}
	_, err := s.pool.Exec(context.Background(),
		`insert into workspace_intel_agents (workspace_id, agent_slug, skill_prompt, enabled, goal)
		 values ($1,$2,$3,$4,$5)
		 on conflict (workspace_id, agent_slug) do update set
		   skill_prompt=excluded.skill_prompt, enabled=excluded.enabled, goal=excluded.goal, updated_at=now()`,
		wsID, o.AgentSlug, skill, enabled, o.Goal)
	return err
}

// SetWorkspaceGoals stores the business's overall growth goal (owner-set).
func (s *PostgresStore) SetWorkspaceGoals(wsID, goals string) error {
	_, err := s.pool.Exec(context.Background(),
		`update workspaces set growth_goals=$2, updated_at=now() where id=$1`, wsID, goals)
	return err
}

// LatestBrief returns the most recent persisted brief + its recommendations, or nil.
func (s *PostgresStore) LatestBrief(wsID string) (*intel.Brief, error) {
	ctx := context.Background()
	var b intel.Brief
	var metrics []byte
	err := s.pool.QueryRow(ctx,
		`select workspace_id::text, coalesce(metrics::text,'{}'), summary, generated_at
		   from business_briefs where workspace_id=$1 order by generated_at desc limit 1`, wsID).
		Scan(&b.WorkspaceID, &metrics, &b.Summary, &b.GeneratedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	_ = json.Unmarshal(metrics, &b.Snapshot)
	b.Recommendations, _ = s.ListRecommendations(wsID, "suggested")
	return &b, nil
}

// ListRecommendations returns a workspace's recommendations (status "" = all), newest first.
func (s *PostgresStore) ListRecommendations(wsID, status string) ([]intel.Recommendation, error) {
	rows, err := s.pool.Query(context.Background(),
		`select id::text, workspace_id::text, agent_slug, capability_id, title, rationale,
		        coalesce(target->>'target',''), impact_score, urgency, status, created_at
		   from recommendations
		  where workspace_id=$1 and ($2='' or status=$2)
		  order by impact_score desc, created_at desc limit 50`, wsID, status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []intel.Recommendation
	for rows.Next() {
		var r intel.Recommendation
		if err := rows.Scan(&r.ID, &r.WorkspaceID, &r.AgentSlug, &r.CapabilityID, &r.Title,
			&r.Rationale, &r.Target, &r.ImpactScore, &r.Urgency, &r.Status, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// CapabilityFeedback returns the workspace's approve/dismiss history per capability
// PLUS the proven conversion of past sends (the learning signal). approved+executed
// count as approved; dismissed as dismissed. `sent`/`returned` sum the outcome blobs
// (BRAIN_V2_PLAN §5.3) — the ::int casts are NULL-tolerant: legacy outcome blobs and
// recs with no outcome lack these keys, so ->>'…' is NULL, ::int is NULL, and sum()
// skips it (→ 0). We never write a non-numeric value to these keys, so no cast error.
func (s *PostgresStore) CapabilityFeedback(wsID string) (map[string]intel.Feedback, error) {
	rows, err := s.pool.Query(context.Background(),
		`select capability_id,
		        count(*) filter (where status in ('approved','executed')) as approved,
		        count(*) filter (where status = 'dismissed') as dismissed,
		        coalesce(sum((outcome->>'sent')::int),0) as sent,
		        coalesce(sum((outcome->>'returned')::int),0) as returned
		   from recommendations where workspace_id=$1 group by capability_id`, wsID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]intel.Feedback{}
	for rows.Next() {
		var cap string
		var f intel.Feedback
		if err := rows.Scan(&cap, &f.Approved, &f.Dismissed, &f.Sent, &f.Returned); err != nil {
			return nil, err
		}
		out[cap] = f
	}
	return out, rows.Err()
}

// RecentRecommendationHistory returns the workspace's last `limit` recommendations (any
// status), newest first — the agent-memory block (BRAIN_V2_PLAN §6). Outcome is
// pre-formatted to a compact rupees STRING here (never raw paise into a prompt): a sent
// action reads "sent to 42, 9 replied, 6 leads, 3 came back · ₹2,400"; anything not sent
// yet reads "" (the agent renderer then falls back to the status word). NULL-tolerant
// like CapabilityFeedback — recs with no outcome blob yield zeroes → "".
func (s *PostgresStore) RecentRecommendationHistory(wsID string, limit int) ([]intel.RecHistory, error) {
	rows, err := s.pool.Query(context.Background(),
		`select title, capability_id, status,
		        coalesce((outcome->>'sent')::int,0),
		        coalesce((outcome->>'replied')::int,0),
		        coalesce((outcome->>'leads')::int,0),
		        coalesce((outcome->>'returned')::int,0),
		        coalesce((outcome->>'revenue_paise')::bigint,0)
		   from recommendations where workspace_id=$1
		  order by created_at desc limit $2`, wsID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []intel.RecHistory
	for rows.Next() {
		var h intel.RecHistory
		var sent, replied, leads, returned int
		var revenuePaise int64
		if err := rows.Scan(&h.Title, &h.CapabilityID, &h.Status, &sent, &replied, &leads, &returned, &revenuePaise); err != nil {
			return nil, err
		}
		h.Outcome = outcomeSummary(sent, replied, leads, returned, revenuePaise)
		out = append(out, h)
	}
	return out, rows.Err()
}

// outcomeSummary renders a sent action's measured result as a compact line fragment —
// "sent to 42, 9 replied, 6 leads, 3 came back · ₹2,400" — the one string through which
// the agents + synthesis "remember" a past campaign. Money is a rupees string via
// importer.FormatINR (R3 — the one paise→display formatter, so no ÷100 lives here, and
// NO paise ever reaches a prompt). Each engagement clause is dropped when zero; empty
// when nothing was sent (no measurable outcome yet).
func outcomeSummary(sent, replied, leads, returned int, revenuePaise int64) string {
	if sent <= 0 {
		return ""
	}
	out := fmt.Sprintf("sent to %d", sent)
	if replied > 0 {
		out += fmt.Sprintf(", %d replied", replied)
	}
	if leads > 0 {
		out += fmt.Sprintf(", %d leads", leads)
	}
	if returned > 0 {
		out += fmt.Sprintf(", %d came back", returned)
	}
	if revenuePaise > 0 {
		out += " · " + importer.FormatINR(revenuePaise)
	}
	return out
}

// RecentDismissals counts this workspace's dismissed recommendations per capability with
// acted_at at or after `since` — the deterministic anti-nag backstop feed (BRAIN_V2_PLAN
// §6). acted_at is set when the owner dismisses (SetRecommendationStatus), so it is the
// dismissal time; the window is applied by the caller (now − dismissalWindow).
func (s *PostgresStore) RecentDismissals(wsID string, since time.Time) (map[string]int, error) {
	rows, err := s.pool.Query(context.Background(),
		`select capability_id, count(*) from recommendations
		  where workspace_id=$1 and status='dismissed' and acted_at >= $2
		  group by capability_id`, wsID, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var capability string
		var n int
		if err := rows.Scan(&capability, &n); err != nil {
			return nil, err
		}
		out[capability] = n
	}
	return out, rows.Err()
}

// unhandledComplaintPredicate is the shared SQL test (alias rr) for a complaint
// response — the single source (R1) that the address-complaint lane selects on,
// every promo lane excludes on, and the snapshot counts. A complaint is PRIVATE
// FEEDBACK rated 0–3★ (0 = no stars given; the owner can mark it handled). A public
// Google review (any rating) is the customer's own choice and the CRM can't mark it
// handled, so it never counts; a 4–5★ private note is a compliment. Only this test
// is shared; the correlation to customer_profiles differs per lane
// (rr.customer_profile_id=cp.id vs the phone-matched launch lane), so each site
// supplies its own join/exists and concatenates this. Mirrors orderItemKeySQL
// (intel_snapshot.go).
const unhandledComplaintPredicate = "(rr.route='feedback' and rr.rating<=3)"

// audienceSQL returns the spine query that resolves the exact recipients for a
// capability (name + normalized phone) in one mode: $1 = workspace, $2 = mode
// (the Brain binds brainMode; a broadcast segment binds the campaign's mode).
// Empty ⇒ no audience concept for it.
func audienceSQL(capabilityID string) string {
	switch capabilityID {
	case "follow_up_hot_lead":
		// The ready-to-buy subset of the reply lane: open events the bot tagged
		// high buying-intent, matched to the spine by phone.
		return `select distinct coalesce(cp.name,''), cp.phone_normalized
		          from events e join bots b on b.id=e.bot_id
		          join customer_profiles cp on cp.workspace_id=$1 and cp.phone_normalized=e.wa_id
		         where b.workspace_id=$1 and b.vertical=$2 and e.status='new' and e.intent='high' and e.kind <> 'complaint'`
	case "reply_enquiry":
		return `select distinct coalesce(cp.name,''), cp.phone_normalized
		          from events e join bots b on b.id=e.bot_id
		          join customer_profiles cp on cp.workspace_id=$1 and cp.phone_normalized=e.wa_id
		         where b.workspace_id=$1 and b.vertical=$2 and e.status='new'`
	case "address_complaint":
		return `select distinct coalesce(cp.name,''), cp.phone_normalized
		          from reputation_responses rr join customer_profiles cp on cp.id=rr.customer_profile_id
		         where rr.workspace_id=$1 and $2 = '` + VerticalNone + `' and not rr.handled and ` + unhandledComplaintPredicate + `
		        union
		        select coalesce(cp.name,''), cp.phone_normalized
		          from events e join bots b on b.id=e.bot_id
		          join customer_profiles cp on cp.workspace_id=$1 and cp.phone_normalized=e.wa_id
		         where b.workspace_id=$1 and b.vertical=$2 and e.kind='complaint' and e.status='new'`
	// Every PROMO lane below carries the same complaint-suppression exclusion that
	// request_review already has (BRAIN_V2_PLAN §5.2, hard version of the S1 synthesis
	// rule): never pitch a customer who has an open low-rating/feedback row. The
	// clause mirrors request_review's exactly for consistency.
	case "winback_whatsapp":
		return `select cp.name, cp.phone_normalized from customer_profiles cp
		         where cp.workspace_id=$1
		           and exists(select 1 from orders o where o.customer_profile_id=cp.id and o.vertical=$2 and o.payment_status='paid')
		           and not exists(select 1 from orders o where o.customer_profile_id=cp.id and o.vertical=$2 and o.payment_status='paid' and o.created_at >= now()-interval '30 days')
		           and not exists(select 1 from reputation_responses rr where rr.customer_profile_id=cp.id and ` + unhandledComplaintPredicate + `)`
	case "abandoned_cart_nudge":
		return `select distinct cp.name, cp.phone_normalized from customer_profiles cp
		          join orders o on o.customer_profile_id=cp.id
		         where o.workspace_id=$1 and o.vertical=$2 and o.payment_status not in ('paid','refunded')
		           and not exists(select 1 from reputation_responses rr where rr.customer_profile_id=cp.id and ` + unhandledComplaintPredicate + `)`
	case "launch_campaign":
		return `select coalesce(mc.name,''), mc.phone from marketing_contacts mc
		         where mc.workspace_id=$1 and mc.opt_in_status='opted_in' and ` + audienceInModeSQL("mc", "$2") + `
		           and not exists(select 1 from reputation_responses rr join customer_profiles cp on cp.id=rr.customer_profile_id
		                           where cp.workspace_id=$1 and cp.phone_normalized=mc.phone and ` + unhandledComplaintPredicate + `)`
	case "recommend_upsell":
		return `select distinct cp.name, cp.phone_normalized from customer_profiles cp join orders o on o.customer_profile_id=cp.id
		         where o.workspace_id=$1 and o.vertical=$2 and o.payment_status='paid' and o.created_at >= now()-interval '14 days'
		           and not exists(select 1 from reputation_responses rr where rr.customer_profile_id=cp.id and ` + unhandledComplaintPredicate + `)`
	case "request_review":
		return `select distinct cp.name, cp.phone_normalized from customer_profiles cp join orders o on o.customer_profile_id=cp.id
		         where o.workspace_id=$1 and o.vertical=$2 and o.payment_status='paid' and o.created_at >= now()-interval '30 days'
		           and not exists(select 1 from reputation_responses rr where rr.customer_profile_id=cp.id and ` + unhandledComplaintPredicate + `)`
	default:
		return ""
	}
}

// ResolveAudience returns the recipients (name + phone) for a recommendation's
// capability in the Brain's mode, capped at 500. Empty for capabilities with no
// audience.
func (s *PostgresStore) ResolveAudience(wsID, capabilityID string) ([]intel.CustomerBrief, error) {
	sql := audienceSQL(capabilityID)
	if sql == "" {
		return nil, nil
	}
	rows, err := s.pool.Query(context.Background(), sql+` limit 500`, wsID, brainMode)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []intel.CustomerBrief
	for rows.Next() {
		var c intel.CustomerBrief
		if err := rows.Scan(&c.Name, &c.Phone); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// WorkspaceMeta returns the workspace's display name + growth goal (for drafting).
func (s *PostgresStore) WorkspaceMeta(wsID string) (string, string) {
	var name, goals string
	_ = s.pool.QueryRow(context.Background(),
		`select coalesce(name,''), coalesce(growth_goals,'') from workspaces where id=$1`, wsID).Scan(&name, &goals)
	return name, goals
}

// GetRecommendation returns one recommendation (workspace-scoped) or pgx.ErrNoRows.
func (s *PostgresStore) GetRecommendation(wsID, id string) (intel.Recommendation, error) {
	var r intel.Recommendation
	err := s.pool.QueryRow(context.Background(),
		`select id::text, workspace_id::text, agent_slug, capability_id, title, rationale,
		        coalesce(target->>'target',''), impact_score, urgency, status, created_at
		   from recommendations where workspace_id=$1 and id=$2`, wsID, id).
		Scan(&r.ID, &r.WorkspaceID, &r.AgentSlug, &r.CapabilityID, &r.Title, &r.Rationale,
			&r.Target, &r.ImpactScore, &r.Urgency, &r.Status, &r.CreatedAt)
	return r, err
}

// SaveRecommendationDraft stores the drafted message on the recommendation and marks
// it approved (ready for the owner to review & send). Migration 0022 split the old
// overloaded `outcome` column: the draft now lives in the dedicated `draft` jsonb
// ({message, created_at}); `outcome` holds measured results ONLY (ComputeOutcomes).
func (s *PostgresStore) SaveRecommendationDraft(wsID, id, message string) error {
	draft, _ := json.Marshal(map[string]any{"message": message, "created_at": time.Now().UTC()})
	_, err := s.pool.Exec(context.Background(),
		`update recommendations set status='approved', draft=$3, acted_at=now() where workspace_id=$1 and id=$2`,
		wsID, id, draft)
	return err
}

// SetRecommendationStatus updates one recommendation's status (workspace-scoped).
func (s *PostgresStore) SetRecommendationStatus(wsID, id, status string) error {
	_, err := s.pool.Exec(context.Background(),
		`update recommendations set status=$3, acted_at=now() where id=$2 and workspace_id=$1`, wsID, id, status)
	return err
}

// SaveBrief persists the brief + its recommendations (assigning ids), in one tx.
func (s *PostgresStore) SaveBrief(b *intel.Brief) error {
	ctx := context.Background()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// A new brief supersedes the previous one's still-pending suggestions, so the
	// dashboard shows only the current set (no stale/duplicate recommendations piling
	// up across refreshes). Approved/dismissed/executed are KEPT — they're the
	// learning-loop history that biases future ranking.
	if _, err := tx.Exec(ctx,
		`delete from recommendations where workspace_id=$1 and status='suggested'`, b.WorkspaceID); err != nil {
		return err
	}

	metrics, _ := json.Marshal(b.Snapshot)
	if err := tx.QueryRow(ctx,
		`insert into business_briefs (workspace_id, metrics, summary, generated_at)
		 values ($1,$2,$3,$4) returning id`,
		b.WorkspaceID, metrics, b.Summary, b.GeneratedAt).Scan(new(string)); err != nil {
		return err
	}
	for i := range b.Recommendations {
		r := &b.Recommendations[i]
		if r.Urgency == "" {
			r.Urgency = intel.UrgencyThisWeek // matches the column default
		}
		target, _ := json.Marshal(map[string]string{"target": r.Target})
		if err := tx.QueryRow(ctx,
			`insert into recommendations (workspace_id, agent_slug, capability_id, title, rationale, target, impact_score, urgency, status)
			 values ($1,$2,$3,$4,$5,$6,$7,$8,$9) returning id, created_at`,
			r.WorkspaceID, r.AgentSlug, r.CapabilityID, r.Title, r.Rationale, target, r.ImpactScore, r.Urgency, r.Status).
			Scan(&r.ID, &r.CreatedAt); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
