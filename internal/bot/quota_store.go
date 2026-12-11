package bot

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/memaddev/wabot/internal/products"
)

// WhatsAppAllowance returns the workspace's live state and this month's usage in
// one round trip. Live mirrors EntitledTo(whatsapp): active or in-grace past_due,
// on any product in products.Satisfies(whatsapp).
func (s *PostgresStore) WhatsAppAllowance(wsID string) (Allowance, error) {
	return s.whatsAppAllowanceAt(wsID, time.Now())
}

func (s *PostgresStore) whatsAppAllowanceAt(wsID string, now time.Time) (Allowance, error) {
	month := usageMonth(now)
	a := Allowance{Included: IncludedMonthlyMessages, Month: month.Format("2006-01")}
	err := s.pool.QueryRow(context.Background(),
		`select
		   exists (select 1 from workspace_products
		            where workspace_id=$1 and state in ('active','past_due') and sku = any($3)),
		   coalesce((select sent from whatsapp_usage where workspace_id=$1 and month=$2), 0),
		   coalesce((select sum(messages)::int from message_packs where workspace_id=$1 and month=$2), 0)`,
		wsID, month, skuStrings(products.Satisfies(products.WhatsApp))).Scan(&a.Live, &a.Used, &a.Extra)
	return a, err
}

// RecordWhatsAppSends adds n successful real sends to this month's counter.
func (s *PostgresStore) RecordWhatsAppSends(wsID string, n int) error {
	return s.recordWhatsAppSendsAt(wsID, n, time.Now())
}

func (s *PostgresStore) recordWhatsAppSendsAt(wsID string, n int, now time.Time) error {
	if n <= 0 || wsID == "" {
		return nil
	}
	// One round trip: the monthly counter (the allowance) and the per-day counter
	// (the Subscriptions page bars, 0048) move together.
	_, err := s.pool.Exec(context.Background(),
		`with d as (
		   insert into whatsapp_usage_daily (workspace_id, day, sent) values ($1, $4, $3)
		   on conflict (workspace_id, day) do update set sent = whatsapp_usage_daily.sent + excluded.sent)
		 insert into whatsapp_usage (workspace_id, month, sent) values ($1, $2, $3)
		 on conflict (workspace_id, month) do update
		   set sent = whatsapp_usage.sent + excluded.sent, updated_at = now()`,
		wsID, usageMonth(now), n, usageMonthDay(now))
	return err
}

// DailyWhatsAppUsage is one IST day's real WhatsApp sends.
type DailyWhatsAppUsage struct {
	Day  string `json:"day"` // YYYY-MM-DD (IST)
	Sent int    `json:"sent"`
}

// MessagePackRecord is one credited pack (bought or comped) as the CRM lists it.
type MessagePackRecord struct {
	CreatedAt   string `json:"created_at"`
	Month       string `json:"month"` // YYYY-MM the messages are valid in
	Messages    int    `json:"messages"`
	AmountPaise int64  `json:"amount_paise"`
	Source      string `json:"source"` // purchase | admin
}

// SubscriptionDetail adds the dates and amounts the Subscriptions page shows to
// an entitlement. Derived read-only from workspace_products + billing_events.
type SubscriptionDetail struct {
	SKU               string `json:"sku"`
	State             string `json:"state"`
	Period            string `json:"period,omitempty"`
	CurrentPeriodEnd  string `json:"current_period_end,omitempty"`
	CancelAtPeriodEnd bool   `json:"cancel_at_period_end,omitempty"`
	StartedAt         string `json:"started_at,omitempty"`
	AdminGranted      bool   `json:"admin_granted"` // no payment behind it, no end date
	LastPaidPaise     int64  `json:"last_paid_paise,omitempty"`
	LastPaidAt        string `json:"last_paid_at,omitempty"`
}

// BillingOverview is everything the CRM "My subscription" view reads for one
// workspace. Every query is bound to wsID.
type BillingOverview struct {
	Subscriptions []SubscriptionDetail `json:"subscriptions"`
	Packs         []MessagePackRecord  `json:"packs"`
	Daily         []DailyWhatsAppUsage `json:"daily"`
}

func fmtTime(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(time.RFC3339)
}

// BillingOverview loads the workspace's subscriptions (with start date + last
// payment), message packs (newest first) and this IST month's daily sends.
func (s *PostgresStore) BillingOverview(wsID string) (BillingOverview, error) {
	return s.billingOverviewAt(wsID, time.Now())
}

func (s *PostgresStore) billingOverviewAt(wsID string, now time.Time) (BillingOverview, error) {
	ctx := context.Background()
	out := BillingOverview{Subscriptions: []SubscriptionDetail{}, Packs: []MessagePackRecord{}, Daily: []DailyWhatsAppUsage{}}

	// Start = the latest purchase (a paid plan) or else the latest admin change
	// (a grant), falling back to when the row was created.
	rows, err := s.pool.Query(ctx,
		`select wp.sku, wp.state, wp.period, wp.current_period_end, wp.cancel_at_period_end,
		        wp.razorpay_subscription_id, wp.razorpay_order_id, wp.created_at,
		        (select max(created_at) from billing_events be
		          where be.workspace_id=wp.workspace_id and be.sku=wp.sku and be.kind='purchase'),
		        (select max(created_at) from billing_events be
		          where be.workspace_id=wp.workspace_id and be.sku=wp.sku and be.kind='adjustment'),
		        lp.amount_paise, lp.created_at
		   from workspace_products wp
		   left join lateral (
		     select amount_paise, created_at from billing_events be
		      where be.workspace_id=wp.workspace_id and be.sku=wp.sku
		        and be.kind in ('purchase','renewal') and be.amount_paise > 0
		      order by created_at desc limit 1) lp on true
		  where wp.workspace_id=$1
		  order by wp.sku`, wsID)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var d SubscriptionDetail
		var end, purchased, adjusted, lastPaidAt *time.Time
		var created time.Time
		var subID, orderID string
		var lastPaid *int64
		if err := rows.Scan(&d.SKU, &d.State, &d.Period, &end, &d.CancelAtPeriodEnd, &subID, &orderID, &created,
			&purchased, &adjusted, &lastPaid, &lastPaidAt); err != nil {
			rows.Close()
			return out, err
		}
		d.CurrentPeriodEnd = fmtTime(end)
		paid := subID != "" || orderID != ""
		d.AdminGranted = !paid && end == nil && (d.State == "active" || d.State == "past_due")
		switch {
		case paid && purchased != nil:
			d.StartedAt = fmtTime(purchased)
		case adjusted != nil:
			d.StartedAt = fmtTime(adjusted)
		default:
			d.StartedAt = created.Format(time.RFC3339)
		}
		if lastPaid != nil {
			d.LastPaidPaise, d.LastPaidAt = *lastPaid, fmtTime(lastPaidAt)
		}
		out.Subscriptions = append(out.Subscriptions, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, err
	}

	rows, err = s.pool.Query(ctx,
		`select created_at, month, messages, amount_paise, source from message_packs
		  where workspace_id=$1 order by created_at desc limit 50`, wsID)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var p MessagePackRecord
		var at, month time.Time
		if err := rows.Scan(&at, &month, &p.Messages, &p.AmountPaise, &p.Source); err != nil {
			rows.Close()
			return out, err
		}
		p.CreatedAt, p.Month = at.Format(time.RFC3339), month.Format("2006-01")
		out.Packs = append(out.Packs, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, err
	}

	month := usageMonth(now)
	rows, err = s.pool.Query(ctx,
		`select day, sent from whatsapp_usage_daily
		  where workspace_id=$1 and day >= $2 and day < ($2::date + interval '1 month')
		  order by day`, wsID, month)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var d DailyWhatsAppUsage
		var day time.Time
		if err := rows.Scan(&day, &d.Sent); err != nil {
			return out, err
		}
		d.Day = day.Format("2006-01-02")
		out.Daily = append(out.Daily, d)
	}
	return out, rows.Err()
}

// AddMessagePack credits extra messages for the current month. ref is the
// idempotency key (Razorpay order id, or a unique admin ref); a repeat ref is a
// no-op and returns added=false.
func (s *PostgresStore) AddMessagePack(wsID string, messages int, amountPaise int64, source, ref string) (bool, error) {
	if messages <= 0 {
		return false, errors.New("messages must be positive")
	}
	tag, err := s.pool.Exec(context.Background(),
		`insert into message_packs (workspace_id, month, messages, amount_paise, source, ref)
		 values ($1, $2, $3, $4, $5, $6) on conflict (ref) do nothing`,
		wsID, usageMonth(time.Now()), messages, amountPaise, source, ref)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// BillingIntent is what the server decided to charge at checkout.
type BillingIntent struct {
	RazorpayID  string
	WorkspaceID string
	Kind        string // plan | message_pack
	SKU         string
	Period      string
	Packs       int
	AmountPaise int64
}

// ErrNoBillingIntent: no server-side record of this Razorpay order/subscription.
var ErrNoBillingIntent = errors.New("no billing intent for this payment")

// SaveBillingIntent records a checkout. Idempotent on the Razorpay id.
func (s *PostgresStore) SaveBillingIntent(in BillingIntent) error {
	_, err := s.pool.Exec(context.Background(),
		`insert into billing_intents (razorpay_id, workspace_id, kind, sku, period, packs, amount_paise)
		 values ($1,$2,$3,$4,$5,$6,$7) on conflict (razorpay_id) do nothing`,
		in.RazorpayID, in.WorkspaceID, in.Kind, in.SKU, in.Period, in.Packs, in.AmountPaise)
	return err
}

// BillingIntent loads a checkout by its Razorpay order/subscription id.
func (s *PostgresStore) BillingIntent(razorpayID string) (BillingIntent, error) {
	var in BillingIntent
	err := s.pool.QueryRow(context.Background(),
		`select razorpay_id, workspace_id, kind, sku, period, packs, amount_paise
		   from billing_intents where razorpay_id=$1`, razorpayID).
		Scan(&in.RazorpayID, &in.WorkspaceID, &in.Kind, &in.SKU, &in.Period, &in.Packs, &in.AmountPaise)
	if errors.Is(err, pgx.ErrNoRows) {
		return BillingIntent{}, ErrNoBillingIntent
	}
	return in, err
}

// UnlivenedConnectedBots lists connected, enabled bots whose workspace has no
// live WhatsApp plan — they will not reply while the plan gate is on. Logged at
// boot so an operator sees it before a customer does.
func (s *PostgresStore) UnlivenedConnectedBots() ([]string, error) {
	rows, err := s.pool.Query(context.Background(),
		`select b.id from bots b
		  where b.phone_number_id is not null and not b.disabled and not b.admin_paused
		    and not exists (select 1 from workspace_products wp
		                     where wp.workspace_id=b.workspace_id and wp.state in ('active','past_due')
		                       and wp.sku = any($1))
		  order by b.id`, skuStrings(products.Satisfies(products.WhatsApp)))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
