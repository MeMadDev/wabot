package bot

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/memaddev/wabot/internal/products"
)

// adminQuerier is the read surface the admin listings use; the pool in
// production, a query-counting wrapper in tests (the list must stay a fixed
// number of round trips however many workspaces there are).
type adminQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// workspaceActivity is one workspace's usage and activity facts.
type workspaceActivity struct {
	used, extra int
	lastSignIn  *time.Time
	lastInbound *time.Time
}

// addAdminAccess fills the B1 fields of every detail (entitlements, live state,
// usage, activity, bound numbers) in two queries. details[i].Bots must already
// be loaded.
func addAdminAccess(ctx context.Context, q adminQuerier, details []AdminWorkspaceDetail, wsIndex map[string]int, now time.Time) error {
	ents, err := loadAdminEntitlements(ctx, q, wsIndex, len(details))
	if err != nil {
		return err
	}
	month := usageMonth(now)
	acts, err := loadWorkspaceActivity(ctx, q, wsIndex, len(details), month)
	if err != nil {
		return err
	}
	for i := range details {
		d := &details[i]
		d.Entitlements = ents[i]
		if d.Entitlements == nil {
			d.Entitlements = []AdminEntitlement{}
		}
		d.WhatsAppLive = whatsAppLive(d.Entitlements)
		a := Allowance{Live: d.WhatsAppLive, Used: acts[i].used, Included: IncludedMonthlyMessages,
			Extra: acts[i].extra, Month: month.Format("2006-01")}
		d.Usage = AdminUsage{Month: a.Month, Used: a.Used, Included: a.Included, Extra: a.Extra,
			Limit: a.Limit(), Blocked: errors.Is(a.Check(1), ErrMessageLimitReached)}
		d.OwnerLastSignInAt = acts[i].lastSignIn
		d.LastInboundAt = acts[i].lastInbound
		d.LastActiveAt = latest(acts[i].lastSignIn, acts[i].lastInbound)
		d.BoundNumbers, d.LiveNumbers = boundNumbers(d.Bots, canSend(a))
	}
	return nil
}

// whatsAppLive applies the go-live rule to loaded rows: a live state on any SKU
// in products.Satisfies(whatsapp) — the same rule as EntitledTo and
// WhatsAppAllowance, without a query per workspace.
func whatsAppLive(ents []AdminEntitlement) bool {
	satisfying := products.Satisfies(products.WhatsApp)
	for _, e := range ents {
		if slices.Contains(satisfying, products.SKU(e.SKU)) && products.Live(products.State(e.State)) {
			return true
		}
	}
	return false
}

// entitlementSource says where a row came from (see AdminEntitlement.Source).
func entitlementSource(sku products.SKU, state products.State, period string, paid bool) string {
	switch {
	case paid:
		return EntitlementSourcePaid
	case period == products.PeriodTrial:
		return EntitlementSourceTrial
	case state == products.StateTest && sku != products.PetShop:
		return "" // a pillar seeded at signup; pet_shop is never self-seeded
	default:
		return EntitlementSourceAdmin
	}
}

func loadAdminEntitlements(ctx context.Context, q adminQuerier, wsIndex map[string]int, n int) ([][]AdminEntitlement, error) {
	rows, err := q.Query(ctx,
		`select workspace_id::text, sku, state, period, current_period_end,
		        razorpay_subscription_id <> '' or razorpay_order_id <> '', cancel_at_period_end
		   from workspace_products order by workspace_id, sku`)
	if err != nil {
		return nil, fmt.Errorf("admin entitlements: %w", err)
	}
	defer rows.Close()
	out := make([][]AdminEntitlement, n)
	for rows.Next() {
		var wsID string
		var paid bool
		var e AdminEntitlement
		if err := rows.Scan(&wsID, &e.SKU, &e.State, &e.Period, &e.EndsAt, &paid, &e.CancelAtPeriodEnd); err != nil {
			return nil, err
		}
		idx, ok := wsIndex[wsID]
		if !ok {
			continue
		}
		e.Source = entitlementSource(products.SKU(e.SKU), products.State(e.State), e.Period, paid)
		out[idx] = append(out[idx], e)
	}
	return out, rows.Err()
}

func loadWorkspaceActivity(ctx context.Context, q adminQuerier, wsIndex map[string]int, n int, month time.Time) ([]workspaceActivity, error) {
	rows, err := q.Query(ctx,
		`with inbound as (
		   -- per bot, so each max is one backward step on messages_bot_inbound_time (0068)
		   select b.workspace_id, max(l.at) as at
		     from bots b cross join lateral (
		          select max(m.created_at) as at from messages m
		           where m.bot_id = b.id and m.direction = 'in') l
		    where b.workspace_id is not null
		    group by b.workspace_id),
		 packs as (
		   select workspace_id, sum(messages)::int as extra
		     from message_packs where month = $1 group by workspace_id)
		 select w.id::text, coalesce(u.sent, 0), coalesce(p.extra, 0), au.last_sign_in_at, i.at
		   from workspaces w
		   left join whatsapp_usage u on u.workspace_id = w.id and u.month = $1
		   left join packs p on p.workspace_id = w.id
		   left join auth.users au on au.id = w.owner_id
		   left join inbound i on i.workspace_id = w.id`, month)
	if err != nil {
		return nil, fmt.Errorf("admin workspace activity: %w", err)
	}
	defer rows.Close()
	out := make([]workspaceActivity, n)
	for rows.Next() {
		var wsID string
		var a workspaceActivity
		if err := rows.Scan(&wsID, &a.used, &a.extra, &a.lastSignIn, &a.lastInbound); err != nil {
			return nil, err
		}
		if idx, ok := wsIndex[wsID]; ok {
			out[idx] = a
		}
	}
	return out, rows.Err()
}

// boundNumbers lists the bots bound to a WhatsApp number, and the dialable
// numbers among them that answer customers now (replying = the workspace can send).
func boundNumbers(bots []BotConfig, replying bool) ([]AdminBoundNumber, []string) {
	bound, live := []AdminBoundNumber{}, []string{}
	for _, b := range bots {
		if b.PhoneNumberID == "" {
			continue
		}
		bound = append(bound, AdminBoundNumber{BotID: b.ID, BotName: b.Name, Vertical: b.Vertical,
			PhoneNumberID: b.PhoneNumberID, WhatsAppNumber: b.WhatsAppNumber, Disabled: b.Disabled,
			AdminPaused: b.AdminPaused})
		if replying && !b.Silenced() && b.WhatsAppNumber != "" {
			live = append(live, b.WhatsAppNumber)
		}
	}
	return bound, live
}

// canSend reports whether the go-live gate lets a real message out now (always,
// when the WHATSAPP_ENFORCE_PLAN kill switch is off).
func canSend(a Allowance) bool { return a.Check(1) == nil }

func latest(a, b *time.Time) *time.Time {
	switch {
	case a == nil:
		return b
	case b == nil || a.After(*b):
		return a
	default:
		return b
	}
}
