package bot

import (
	"context"
	"encoding/json"
	"time"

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

// SaveBrief persists the brief + its recommendations (assigning ids), in one tx.
func (s *PostgresStore) SaveBrief(b *intel.Brief) error {
	ctx := context.Background()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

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
