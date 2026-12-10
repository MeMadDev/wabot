package bot

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/memaddev/wabot/internal/intel"
	"github.com/memaddev/wabot/internal/products"
)

// The Brain's Business Snapshot (BRAIN_V2_PLAN §3.1) — every number here is a live
// SQL aggregate over existing tables (orders, products, customer_profiles, events,
// reputation_responses, marketing_campaigns): 0 LLM tokens, always current, never
// persisted. BusinessSnapshot + topCustomers moved here from intel_store.go (R2 —
// that file was at its size budget); the v2 aggregates are new.

// Snapshot caps (§7.1) + restock threshold. The list caps keep the snapshot
// token-frugal; the threshold defines "low stock" for tracked counts.
const (
	snapTopProducts   = 5
	snapDeclining     = 3
	snapRestock       = 5
	snapNeverSold     = 5
	snapAbandonedList = 5
	restockThreshold  = 5 // tracked stock at or below this ⇒ restock alert
	snapTopUnanswered = 5
)

// orderItemKeySQL identifies one catalogue product inside orders.items: by
// product_id when present (OrderItem marshals it as a JSON number; 0 = absent),
// falling back to the item name. Prefixes prevent a product literally named "42"
// from colliding with id 42.
const orderItemKeySQL = `case when coalesce(i->>'product_id','0') not in ('0','')
	then 'p'||(i->>'product_id') else 'n'||coalesce(i->>'name','') end`

// brainMode is the one mode the Brain reads (Phase 1: it advises on Products mode
// only; MODE_SEPARATION_PLAN §2). Every snapshot query binds it, so a workspace's
// Pets bills, bot, customers and campaigns never reach the brief.
const brainMode = VerticalNone

// BusinessSnapshot assembles the token-frugal Business Context for one workspace's
// Products mode. Errors on individual aggregates are deliberately ignored
// (matching v1): a missing number degrades the brief, it must never block it.
func (s *PostgresStore) BusinessSnapshot(wsID string) (intel.Snapshot, error) {
	ctx := context.Background()
	var snap intel.Snapshot

	var wsName string
	_ = s.pool.QueryRow(ctx,
		`select coalesce(name,''), coalesce(growth_goals,'') from workspaces where id=$1`, wsID).
		Scan(&wsName, &snap.GrowthGoals)
	snap.Identity = s.snapshotIdentity(ctx, wsID, wsName)

	// Orders-derived numbers, one query: revenue + paid-order counts across the
	// last-7d / prior-7d (WoW trend) / 30d windows, plus the abandoned money.
	var paid30 int
	var revenue30 int64
	_ = s.pool.QueryRow(ctx, `
		select
		  coalesce(sum(amount) filter (where payment_status='paid' and created_at >= now()-interval '7 days'),0),
		  coalesce(sum(amount) filter (where payment_status='paid' and created_at >= now()-interval '14 days' and created_at < now()-interval '7 days'),0),
		  coalesce(sum(amount) filter (where payment_status='paid' and created_at >= now()-interval '30 days'),0),
		  count(*),
		  count(*) filter (where payment_status='paid'),
		  count(*) filter (where payment_status='paid' and created_at >= now()-interval '7 days'),
		  count(*) filter (where payment_status='paid' and created_at >= now()-interval '14 days' and created_at < now()-interval '7 days'),
		  count(*) filter (where payment_status='paid' and created_at >= now()-interval '30 days'),
		  count(*) filter (where payment_status not in ('paid','refunded')),
		  coalesce(sum(amount) filter (where payment_status not in ('paid','refunded')),0)
		from orders where workspace_id=$1 and vertical=$2`, wsID, brainMode).
		Scan(&snap.Revenue7dPaise, &snap.RevenuePrev7dPaise, &revenue30,
			&snap.OrdersTotal, &snap.OrdersPaid, &snap.Orders7d, &snap.OrdersPrev7d,
			&paid30, &snap.AbandonedCount, &snap.AbandonedValuePaise)
	snap.Revenue30dPaise = revenue30
	if paid30 > 0 {
		snap.AOV30dPaise = revenue30 / int64(paid30)
	}

	_ = s.pool.QueryRow(ctx, `select count(*) from customer_profiles cp
		 where cp.workspace_id=$1 and `+profileInModeSQL("cp.id", "$2"), wsID, brainMode).Scan(&snap.CustomersTotal)
	_ = s.pool.QueryRow(ctx,
		`select count(*) from customer_profiles cp
		  where cp.workspace_id=$1 and cp.first_seen_at >= now()-interval '7 days' and `+profileInModeSQL("cp.id", "$2"),
		wsID, brainMode).Scan(&snap.NewCustomers7d)

	// Win-back / dormant from actual paid-order recency (no rollup-staleness).
	_ = s.pool.QueryRow(ctx, `
		select count(*) from (
		  select customer_profile_id
		  from orders
		  where workspace_id=$1 and vertical=$2 and customer_profile_id is not null and payment_status='paid'
		  group by customer_profile_id
		  having max(created_at) < now()-interval '30 days'
		) t`, wsID, brainMode).Scan(&snap.WinBackCount)
	_ = s.pool.QueryRow(ctx, `
		select count(*) from (
		  select customer_profile_id
		  from orders
		  where workspace_id=$1 and vertical=$2 and customer_profile_id is not null and payment_status='paid'
		  group by customer_profile_id
		  having max(created_at) < now()-interval '60 days'
		) t`, wsID, brainMode).Scan(&snap.DormantCount)

	// Repeat rate: buyers with ≥2 paid orders ÷ buyers with ≥1 paid order.
	var repeat, buyers int
	_ = s.pool.QueryRow(ctx, `
		select count(*) filter (where cnt >= 2), count(*) from (
		  select customer_profile_id, count(*) as cnt
		    from orders
		   where workspace_id=$1 and vertical=$2 and payment_status='paid' and customer_profile_id is not null
		   group by customer_profile_id
		) t`, wsID, brainMode).Scan(&repeat, &buyers)
	snap.RepeatBuyersCount = repeat
	if buyers > 0 {
		snap.RepeatRatePct = repeat * 100 / buyers
	}

	// Needs-reply + this week's enquiries + hot leads (open events the bot tagged
	// high buying-intent — customers ready to buy right now). All three read the
	// same per-bot events table in one pass.
	// Needs-reply + hot leads use the shared definitions in metrics.go.
	_ = s.pool.QueryRow(ctx, `
		select count(*) filter (where e.kind='enquiry' and e.created_at >= now()-interval '7 days'),
		       count(*) filter (where `+hotLeadsFilter+`)
		  from events e join bots b on b.id=e.bot_id
		 where b.workspace_id=$1 and b.vertical=$2`, wsID, brainMode).Scan(&snap.Enquiries7d, &snap.HotLeadsCount)
	_ = s.pool.QueryRow(ctx, needsReplySQL+` and b.workspace_id=$1 and b.vertical=$2`, wsID, brainMode).Scan(&snap.NeedsReplyCount)
	_ = s.pool.QueryRow(ctx,
		`select count(*) from marketing_contacts where workspace_id=$1 and opt_in_status='opted_in'
		    and `+audienceInModeSQL("marketing_contacts", "$2"), wsID, brainMode).
		Scan(&snap.OptedInAudience)
	snap.UnansweredOpenCount, snap.TopUnanswered = s.unansweredPulse(ctx, wsID)

	// Unhappy customers: unhandled private feedback (Reviews pillar) plus open
	// complaint events the WhatsApp bot flagged in chat.
	_ = s.pool.QueryRow(ctx, `
		select (select count(*) from reputation_responses rr
		         where rr.workspace_id=$1 and not rr.handled and `+unhandledComplaintPredicate+`)
		     + (select count(*) from events e join bots b on b.id=e.bot_id
		         where b.workspace_id=$1 and b.vertical=$2 and e.kind='complaint' and e.status='new')`, wsID, brainMode).
		Scan(&snap.ComplaintsCount)
	// Reviews pulse: the 30-day rating average/count
	// (reputation_responses is the Reviews pillar's single table). Rating 0 =
	// private feedback with no stars, so it's excluded from the average.
	_ = s.pool.QueryRow(ctx, `
		select coalesce(round((avg(rating) filter (where rating > 0))::numeric, 1), 0), count(*)
		  from reputation_responses
		 where workspace_id=$1 and created_at >= now()-interval '30 days'`, wsID).
		Scan(&snap.ReviewsAvg30d, &snap.ReviewsCount30d)

	// Product intelligence + the most recent campaign outcome.
	snap.TopProducts7d = s.topProducts(ctx, wsID, 7)
	snap.TopProducts30d = s.topProducts(ctx, wsID, 30)
	snap.DecliningProducts = s.decliningProducts(ctx, wsID)
	snap.RestockAlerts = s.restockAlerts(ctx, wsID)
	snap.NeverSold = s.neverSoldProducts(ctx, wsID)
	snap.AbandonedProducts = s.abandonedProducts(ctx, wsID)
	snap.LastCampaign = s.lastCampaign(ctx, wsID)

	snap.TopCustomers = s.topCustomers(ctx, wsID, false)
	snap.AtRiskCustomers = s.topCustomers(ctx, wsID, true)

	// Entitlement context (S5): which pillars are LIVE (for the executable-action gate +
	// cross-sell targeting) + the raw sku→state map (for state-aware cross-sell copy).
	snap.Entitlements, snap.LiveSKUs = s.entitlementContext(wsID)
	return snap, nil
}

// entitlementContext returns the workspace's raw sku→state map + the set of pillars it is
// LIVE on. LiveSKUs is built by looping EntitledTo over products.Pillars — the EXACT
// predicate the marketing/whatsapp/website/reviews send gates use (R1/R3), never a
// re-derived current_period_end check (§D2). 0 LLM tokens; a read error degrades to empty
// (the Brain then advises nothing channel-specific) rather than blocking the brief.
func (s *PostgresStore) entitlementContext(wsID string) (map[string]string, []string) {
	entMap := map[string]string{}
	if ents, err := s.Entitlements(wsID); err == nil {
		for _, e := range ents {
			entMap[string(e.SKU)] = string(e.State)
		}
	}
	live := make([]string, 0, len(products.Pillars))
	for _, sku := range products.Pillars {
		if ok, _ := s.EntitledTo(wsID, sku); ok {
			live = append(live, string(sku))
		}
	}
	return entMap, live
}

// BusinessIdentity exposes the one-line "what this business is and sells" (the private
// snapshotIdentity) for the Brain's campaign-template drafting prompt — a deterministic,
// price-free, PII-free description. 0 LLM tokens; never stored.
func (s *PostgresStore) BusinessIdentity(wsID string) string {
	ctx := context.Background()
	var wsName string
	_ = s.pool.QueryRow(ctx, `select coalesce(name,'') from workspaces where id=$1`, wsID).Scan(&wsName)
	return s.snapshotIdentity(ctx, wsID, wsName)
}

// snapshotIdentity assembles the one-line "what this business is and sells" from
// the workspace name, its first bot's name + prompt head, and the website's
// tagline/about. Derived at snapshot time, ≤300 chars, never stored (R1).
func (s *PostgresStore) snapshotIdentity(ctx context.Context, wsID, wsName string) string {
	var botName, prompt string
	_ = s.pool.QueryRow(ctx,
		`select name, system_prompt from bots where workspace_id=$1 and vertical=$2 order by created_at limit 1`, wsID, brainMode).
		Scan(&botName, &prompt)
	var tagline, about string
	_ = s.pool.QueryRow(ctx, `
		select coalesce(config->'business'->>'tagline',''), coalesce(config->'business'->>'about','')
		  from website_config where workspace_id=$1`, wsID).
		Scan(&tagline, &about)

	parts := make([]string, 0, 4)
	name := strings.TrimSpace(wsName)
	if b := strings.TrimSpace(botName); b != "" && !strings.EqualFold(b, name) {
		if name != "" {
			name += " (" + b + ")"
		} else {
			name = b
		}
	}
	if name != "" {
		parts = append(parts, name)
	}
	if t := strings.TrimSpace(tagline); t != "" {
		parts = append(parts, t)
	}
	if p := headWords(prompt, 200); p != "" {
		parts = append(parts, p)
	}
	if a := headWords(about, 120); a != "" {
		parts = append(parts, a)
	}
	return headWords(strings.Join(parts, " · "), 300)
}

// headWords collapses all whitespace (prompts are multi-line) and truncates to at
// most max runes, cutting at a word boundary with an ellipsis.
func headWords(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len([]rune(s)) <= max {
		return s
	}
	runes := []rune(s)[:max]
	if i := strings.LastIndex(string(runes), " "); i > 0 {
		runes = []rune(string(runes)[:i])
	}
	return strings.TrimSpace(string(runes)) + "…"
}

// queryProductBriefs runs a (name, qty, revenue) query into ProductBriefs.
func (s *PostgresStore) queryProductBriefs(ctx context.Context, sql string, args ...any) []intel.ProductBrief {
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []intel.ProductBrief
	for rows.Next() {
		var p intel.ProductBrief
		if err := rows.Scan(&p.Name, &p.Qty, &p.RevenuePaise); err != nil {
			return out
		}
		out = append(out, p)
	}
	return out
}

// queryStrings runs a single-text-column query into a slice.
func (s *PostgresStore) queryStrings(ctx context.Context, sql string, args ...any) []string {
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return out
		}
		out = append(out, v)
	}
	return out
}

// topProducts returns the best sellers by paid revenue over the last N days,
// aggregated from orders.items (capped at snapTopProducts). qty/amount_each are
// server-written integers (OrderItem), so the casts are safe.
func (s *PostgresStore) topProducts(ctx context.Context, wsID string, days int) []intel.ProductBrief {
	return s.queryProductBriefs(ctx, `
		select coalesce(max(i->>'name'),''),
		       coalesce(sum((i->>'qty')::int),0),
		       coalesce(sum(((i->>'amount_each')::bigint) * (i->>'qty')::int),0) as revenue
		  from orders o cross join lateral jsonb_array_elements(o.items) i
		 where o.workspace_id=$1 and o.vertical=$3 and o.payment_status='paid'
		   and o.created_at >= now() - make_interval(days => $2)
		 group by `+orderItemKeySQL+`
		 order by revenue desc, 1
		 limit `+strconv.Itoa(snapTopProducts), wsID, days, brainMode)
}

// decliningProducts finds products that sold in the PRIOR 7-day window but at most
// half that quantity in the recent 7 days (cap snapDeclining). The reported
// qty/revenue are the RECENT window — the declined level (0 = stopped selling).
func (s *PostgresStore) decliningProducts(ctx context.Context, wsID string) []intel.ProductBrief {
	return s.queryProductBriefs(ctx, `
		with recent as (
		  select `+orderItemKeySQL+` as key, max(i->>'name') as name,
		         sum((i->>'qty')::int) as qty,
		         sum(((i->>'amount_each')::bigint) * (i->>'qty')::int) as revenue
		    from orders o cross join lateral jsonb_array_elements(o.items) i
		   where o.workspace_id=$1 and o.vertical=$2 and o.payment_status='paid'
		     and o.created_at >= now()-interval '7 days'
		   group by 1
		), prior as (
		  select `+orderItemKeySQL+` as key, max(i->>'name') as name,
		         sum((i->>'qty')::int) as qty
		    from orders o cross join lateral jsonb_array_elements(o.items) i
		   where o.workspace_id=$1 and o.vertical=$2 and o.payment_status='paid'
		     and o.created_at >= now()-interval '14 days' and o.created_at < now()-interval '7 days'
		   group by 1
		)
		select coalesce(r.name, p.name, ''), coalesce(r.qty, 0), coalesce(r.revenue, 0)
		  from prior p left join recent r on r.key = p.key
		 where p.qty > 0 and coalesce(r.qty, 0) * 2 <= p.qty
		 order by p.qty desc
		 limit `+strconv.Itoa(snapDeclining), wsID, brainMode)
}

// restockAlerts joins the last 30 days' sellers to the catalogue and flags the ones
// sold out ('0') or tracked at ≤ restockThreshold units (cap snapRestock). Stock
// semantics (importer.go): ” = untracked, '0' = sold out, digits = count; anything
// non-numeric is treated as untracked (the CASE guards the ::int cast against junk).
func (s *PostgresStore) restockAlerts(ctx context.Context, wsID string) []intel.StockBrief {
	rows, err := s.pool.Query(ctx, `
		with sold as (
		  select `+orderItemKeySQL+` as key, sum((i->>'qty')::int) as qty
		    from orders o cross join lateral jsonb_array_elements(o.items) i
		   where o.workspace_id=$1 and o.vertical=$3 and o.payment_status='paid'
		     and o.created_at >= now()-interval '30 days'
		   group by 1
		)
		select p.name, p.stock, coalesce(sum(s.qty),0)::int as sold
		  from products p
		  join sold s on s.key in ('p'||p.id::text, 'n'||p.name)
		 where p.workspace_id=$1 and p.vertical=$3 and p.active
		   and (p.stock = '0'
		        or case when p.stock ~ '^[0-9]{1,9}$' then p.stock::int <= $2 else false end)
		 group by p.id, p.name, p.stock
		 order by sold desc
		 limit `+strconv.Itoa(snapRestock), wsID, restockThreshold, brainMode)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []intel.StockBrief
	for rows.Next() {
		var b intel.StockBrief
		if err := rows.Scan(&b.Name, &b.Stock, &b.Sold30d); err != nil {
			return out
		}
		out = append(out, b)
	}
	return out
}

// neverSoldProducts returns active catalogue products that appear in no paid order
// (names only, cap snapNeverSold) — the "nobody is buying these" signal.
func (s *PostgresStore) neverSoldProducts(ctx context.Context, wsID string) []string {
	return s.queryStrings(ctx, `
		select p.name
		  from products p
		 where p.workspace_id=$1 and p.vertical=$2 and p.active
		   and not exists (
		     select 1 from orders o cross join lateral jsonb_array_elements(o.items) i
		      where o.workspace_id=$1 and o.vertical=$2 and o.payment_status='paid'
		        and (i->>'product_id' = p.id::text or i->>'name' = p.name))
		 order by p.position, p.id
		 limit `+strconv.Itoa(snapNeverSold), wsID, brainMode)
}

// abandonedProducts lists the distinct product names sitting in unpaid (abandoned)
// orders, cap snapAbandonedList — pairs with Snapshot.AbandonedValuePaise.
func (s *PostgresStore) abandonedProducts(ctx context.Context, wsID string) []string {
	return s.queryStrings(ctx, `
		select distinct i->>'name'
		  from orders o cross join lateral jsonb_array_elements(o.items) i
		 where o.workspace_id=$1 and o.vertical=$2 and o.payment_status not in ('paid','refunded')
		   and coalesce(i->>'name','') <> ''
		 limit `+strconv.Itoa(snapAbandonedList), wsID, brainMode)
}

// lastCampaign returns the most recent non-draft marketing campaign's outcome, or nil.
// status<>'draft' keeps a Brain-created draft (a linked-but-unsent recommendation) from
// ever surfacing as "the last campaign". Replied/Leads are the CampaignAttributionCounts
// SQL copied inline (verbatim) to avoid colliding with the parallel T1 edit of
// marketing_campaign_store.go; Orders is the same shape for bot-order events. The three
// subselects ride events_campaign_idx / messages_campaign_idx (migration 0029).
// NOTE: Orders counts bot-order events only — storefront orders aren't campaign-stamped
// yet, so this is an honest v1 undercount.
func (s *PostgresStore) lastCampaign(ctx context.Context, wsID string) *intel.CampaignBrief {
	var c intel.CampaignBrief
	err := s.pool.QueryRow(ctx, `
		select mc.name, mc.sent_count, mc.delivered_count, mc.read_count, mc.updated_at,
		       (select count(distinct wa_id) from messages where campaign_id=mc.id and direction='in'),
		       (select count(distinct wa_id) from events   where campaign_id=mc.id and kind='enquiry' and intent in ('low','medium','high')),
		       (select count(distinct wa_id) from events   where campaign_id=mc.id and kind='order')
		  from marketing_campaigns mc
		 where mc.workspace_id=$1 and mc.vertical=$2 and mc.status <> 'draft'
		 order by mc.updated_at desc limit 1`, wsID, brainMode).
		Scan(&c.Name, &c.Sent, &c.Delivered, &c.Read, &c.SentAt, &c.Replied, &c.Leads, &c.Orders)
	if err != nil {
		return nil
	}
	return &c
}

// topCustomers returns up to 5 customers by paid spend; atRisk=true filters to those
// whose last paid order is >30 days ago (win-back candidates). Counts PAID orders only
// (the join is filtered) so spend, the order count, and last-activity stay consistent
// with the rest of the snapshot (winback/repeat are paid-only) — an abandoned cart must
// not read as a purchase or inflate a customer's order count (D3).
//
// The customer's phone is deliberately NOT surfaced on the brief (BRAIN_V2_PLAN §7.2):
// these briefs are serialized to the browser + persisted in business_briefs.metrics,
// and the agents reason over names + spend, never the number. The send/audience path
// resolves phones separately server-side (ResolveAudience), so nothing functional
// depends on it here.
func (s *PostgresStore) topCustomers(ctx context.Context, wsID string, atRisk bool) []intel.CustomerBrief {
	having := ""
	if atRisk {
		having = `having max(o.created_at) < now()-interval '30 days'`
	}
	rows, err := s.pool.Query(ctx, `
		select cp.phone_normalized, cp.name,
		       coalesce(sum(o.amount),0) as spent,
		       count(o.*) as orders, max(o.created_at) as last
		  from customer_profiles cp
		  join orders o on o.customer_profile_id = cp.id and o.payment_status='paid' and o.vertical=$2
		 where cp.workspace_id=$1
		 group by cp.id, cp.phone_normalized, cp.name
		 `+having+`
		 order by spent desc nulls last limit 5`, wsID, brainMode)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []intel.CustomerBrief
	for rows.Next() {
		var c intel.CustomerBrief
		var phone string // scanned for the grouping column but intentionally dropped (§7.2 — no raw phone on the brief)
		var last *time.Time
		if err := rows.Scan(&phone, &c.Name, &c.SpentPaise, &c.Orders, &last); err != nil {
			return out
		}
		if last != nil {
			c.LastActivity = last.Format(time.RFC3339)
		}
		out = append(out, c)
	}
	return out
}

// unansweredPulse is the Teach-your-bot signal: how many open questions the bot
// couldn't answer, and the most-asked few (question text only, never who asked).
func (s *PostgresStore) unansweredPulse(ctx context.Context, wsID string) (int, []intel.UnansweredBrief) {
	var n int
	_ = s.pool.QueryRow(ctx,
		`select count(*) from unanswered_questions uq join bots b on b.id = uq.bot_id
		  where uq.workspace_id=$1 and uq.status='open' and b.vertical=$2`, wsID, brainMode).Scan(&n)
	if n == 0 {
		return 0, nil
	}
	rows, err := s.pool.Query(ctx,
		`select uq.question, uq.ask_count from unanswered_questions uq join bots b on b.id = uq.bot_id
		  where uq.workspace_id=$1 and uq.status='open' and b.vertical=$3
		  order by uq.ask_count desc, uq.last_asked_at desc limit $2`, wsID, snapTopUnanswered, brainMode)
	if err != nil {
		return n, nil
	}
	defer rows.Close()
	var top []intel.UnansweredBrief
	for rows.Next() {
		var u intel.UnansweredBrief
		if rows.Scan(&u.Question, &u.Asked) == nil {
			top = append(top, u)
		}
	}
	return n, top
}
