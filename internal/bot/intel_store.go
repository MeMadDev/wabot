package bot

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/memaddev/wabot/internal/intel"
)

// bot.PostgresStore implements intel.Store (the Brain reads the spine; intel stays a
// leaf package). Snapshot metrics are computed live from orders (always current) +
// the spine (customer_profiles) — token-free aggregates.

var _ intel.Store = (*PostgresStore)(nil)

// BusinessSnapshot assembles the token-frugal Business Context for one workspace.
func (s *PostgresStore) BusinessSnapshot(wsID string) (intel.Snapshot, error) {
	ctx := context.Background()
	var snap intel.Snapshot

	_ = s.pool.QueryRow(ctx, `select coalesce(growth_goals,'') from workspaces where id=$1`, wsID).Scan(&snap.GrowthGoals)

	// Orders-derived numbers (always current).
	_ = s.pool.QueryRow(ctx, `
		select
		  coalesce(sum(amount) filter (where payment_status='paid' and created_at >= now()-interval '7 days'),0),
		  coalesce(sum(amount) filter (where payment_status='paid' and created_at >= now()-interval '30 days'),0),
		  count(*),
		  count(*) filter (where payment_status='paid'),
		  count(*) filter (where payment_status not in ('paid','refunded'))
		from orders where workspace_id=$1`, wsID).
		Scan(&snap.Revenue7dPaise, &snap.Revenue30dPaise, &snap.OrdersTotal, &snap.OrdersPaid, &snap.AbandonedCount)

	_ = s.pool.QueryRow(ctx, `select count(*) from customer_profiles where workspace_id=$1`, wsID).Scan(&snap.CustomersTotal)

	// Win-back / dormant from actual paid-order recency (no rollup-staleness).
	_ = s.pool.QueryRow(ctx, `
		select count(*) from (
		  select customer_profile_id
		  from orders
		  where workspace_id=$1 and customer_profile_id is not null and payment_status='paid'
		  group by customer_profile_id
		  having max(created_at) < now()-interval '30 days'
		) t`, wsID).Scan(&snap.WinBackCount)
	_ = s.pool.QueryRow(ctx, `
		select count(*) from (
		  select customer_profile_id
		  from orders
		  where workspace_id=$1 and customer_profile_id is not null and payment_status='paid'
		  group by customer_profile_id
		  having max(created_at) < now()-interval '60 days'
		) t`, wsID).Scan(&snap.DormantCount)

	// Needs-reply (open events across the workspace's bots) + opted-in audience.
	_ = s.pool.QueryRow(ctx, `
		select count(*) from events e join bots b on b.id=e.bot_id
		 where b.workspace_id=$1 and e.status='new'`, wsID).Scan(&snap.NeedsReplyCount)
	_ = s.pool.QueryRow(ctx, `
		select count(*) from marketing_contacts where workspace_id=$1 and opt_in_status='opted_in'`, wsID).
		Scan(&snap.OptedInAudience)

	// Unhappy customers awaiting a response: low-star ratings or private feedback that
	// hasn't been handled yet (the Reviews pillar routes ≤3★ to private feedback).
	_ = s.pool.QueryRow(ctx, `
		select count(*) from reputation_responses
		 where workspace_id=$1 and not handled and (rating <= 3 or route='feedback')`, wsID).
		Scan(&snap.ComplaintsCount)

	snap.TopCustomers = s.topCustomers(ctx, wsID, false)
	snap.AtRiskCustomers = s.topCustomers(ctx, wsID, true)
	return snap, nil
}

// topCustomers returns up to 5 customers by paid spend; atRisk=true filters to those
// whose last paid order is >30 days ago (win-back candidates).
func (s *PostgresStore) topCustomers(ctx context.Context, wsID string, atRisk bool) []intel.CustomerBrief {
	having := ""
	if atRisk {
		having = `having max(o.created_at) < now()-interval '30 days' and count(o.*) > 0`
	}
	rows, err := s.pool.Query(ctx, `
		select cp.phone_normalized, cp.name,
		       coalesce(sum(o.amount) filter (where o.payment_status='paid'),0) as spent,
		       count(o.*) as orders, max(o.created_at) as last
		  from customer_profiles cp
		  join orders o on o.customer_profile_id = cp.id
		 where cp.workspace_id=$1
		 group by cp.id, cp.phone_normalized, cp.name
		 `+having+`
		 order by spent desc nulls last limit 5`, wsID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []intel.CustomerBrief
	for rows.Next() {
		var c intel.CustomerBrief
		var last *time.Time
		if err := rows.Scan(&c.Phone, &c.Name, &c.SpentPaise, &c.Orders, &last); err != nil {
			return out
		}
		if last != nil {
			c.LastActivity = last.Format(time.RFC3339)
		}
		out = append(out, c)
	}
	return out
}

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
		        coalesce(target->>'target',''), impact_score, status, created_at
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
			&r.Rationale, &r.Target, &r.ImpactScore, &r.Status, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// CapabilityFeedback returns the workspace's approve/dismiss history per capability
// (the learning signal). approved+executed count as approved; dismissed as dismissed.
func (s *PostgresStore) CapabilityFeedback(wsID string) (map[string]intel.Feedback, error) {
	rows, err := s.pool.Query(context.Background(),
		`select capability_id,
		        count(*) filter (where status in ('approved','executed')) as approved,
		        count(*) filter (where status = 'dismissed') as dismissed
		   from recommendations where workspace_id=$1 group by capability_id`, wsID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]intel.Feedback{}
	for rows.Next() {
		var cap string
		var f intel.Feedback
		if err := rows.Scan(&cap, &f.Approved, &f.Dismissed); err != nil {
			return nil, err
		}
		out[cap] = f
	}
	return out, rows.Err()
}

// audienceSQL returns the spine query that resolves the exact recipients for a
// capability (name + normalized phone). Empty ⇒ no audience concept for it.
func audienceSQL(capabilityID string) string {
	switch capabilityID {
	case "reply_enquiry":
		return `select distinct coalesce(cp.name,''), cp.phone_normalized
		          from events e join bots b on b.id=e.bot_id
		          join customer_profiles cp on cp.workspace_id=$1 and cp.phone_normalized=e.wa_id
		         where b.workspace_id=$1 and e.status='new'`
	case "address_complaint":
		return `select distinct coalesce(cp.name,''), cp.phone_normalized
		          from reputation_responses rr join customer_profiles cp on cp.id=rr.customer_profile_id
		         where rr.workspace_id=$1 and not rr.handled and (rr.rating<=3 or rr.route='feedback')`
	case "winback_whatsapp":
		return `select cp.name, cp.phone_normalized from customer_profiles cp
		         where cp.workspace_id=$1
		           and exists(select 1 from orders o where o.customer_profile_id=cp.id and o.payment_status='paid')
		           and not exists(select 1 from orders o where o.customer_profile_id=cp.id and o.payment_status='paid' and o.created_at >= now()-interval '30 days')`
	case "abandoned_cart_nudge":
		return `select distinct cp.name, cp.phone_normalized from customer_profiles cp
		          join orders o on o.customer_profile_id=cp.id
		         where o.workspace_id=$1 and o.payment_status not in ('paid','refunded')`
	case "launch_campaign":
		return `select coalesce(name,''), phone from marketing_contacts where workspace_id=$1 and opt_in_status='opted_in'`
	case "recommend_upsell":
		return `select distinct cp.name, cp.phone_normalized from customer_profiles cp join orders o on o.customer_profile_id=cp.id
		         where o.workspace_id=$1 and o.payment_status='paid' and o.created_at >= now()-interval '14 days'`
	case "request_review":
		return `select distinct cp.name, cp.phone_normalized from customer_profiles cp join orders o on o.customer_profile_id=cp.id
		         where o.workspace_id=$1 and o.payment_status='paid' and o.created_at >= now()-interval '30 days'
		           and not exists(select 1 from reputation_responses rr where rr.customer_profile_id=cp.id and (rr.rating<=3 or rr.route='feedback'))`
	default:
		return ""
	}
}

// ResolveAudience returns the recipients (name + phone) for a recommendation's
// capability, capped at 500. Empty for capabilities with no audience.
func (s *PostgresStore) ResolveAudience(wsID, capabilityID string) ([]intel.CustomerBrief, error) {
	sql := audienceSQL(capabilityID)
	if sql == "" {
		return nil, nil
	}
	rows, err := s.pool.Query(context.Background(), sql+` limit 500`, wsID)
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
		        coalesce(target->>'target',''), impact_score, status, created_at
		   from recommendations where workspace_id=$1 and id=$2`, wsID, id).
		Scan(&r.ID, &r.WorkspaceID, &r.AgentSlug, &r.CapabilityID, &r.Title, &r.Rationale,
			&r.Target, &r.ImpactScore, &r.Status, &r.CreatedAt)
	return r, err
}

// SaveRecommendationDraft stores the drafted message + audience count on the
// recommendation and marks it approved (ready for the owner to review & send).
func (s *PostgresStore) SaveRecommendationDraft(wsID, id, message string, audienceCount int) error {
	draft, _ := json.Marshal(map[string]any{"draft_message": message, "audience_count": audienceCount})
	_, err := s.pool.Exec(context.Background(),
		`update recommendations set status='approved', outcome=$3, acted_at=now() where workspace_id=$1 and id=$2`,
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
		target, _ := json.Marshal(map[string]string{"target": r.Target})
		if err := tx.QueryRow(ctx,
			`insert into recommendations (workspace_id, agent_slug, capability_id, title, rationale, target, impact_score, status)
			 values ($1,$2,$3,$4,$5,$6,$7,$8) returning id, created_at`,
			r.WorkspaceID, r.AgentSlug, r.CapabilityID, r.Title, r.Rationale, target, r.ImpactScore, r.Status).
			Scan(&r.ID, &r.CreatedAt); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
