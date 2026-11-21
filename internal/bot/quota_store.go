package bot

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// WhatsAppAllowance returns the workspace's live state and this month's usage in
// one round trip. Live mirrors EntitledTo(whatsapp): active or in-grace past_due,
// on the whatsapp product or the all_access bundle.
func (s *PostgresStore) WhatsAppAllowance(wsID string) (Allowance, error) {
	return s.whatsAppAllowanceAt(wsID, time.Now())
}

func (s *PostgresStore) whatsAppAllowanceAt(wsID string, now time.Time) (Allowance, error) {
	month := usageMonth(now)
	a := Allowance{Included: IncludedMonthlyMessages, Month: month.Format("2006-01")}
	err := s.pool.QueryRow(context.Background(),
		`select
		   exists (select 1 from workspace_products
		            where workspace_id=$1 and state in ('active','past_due') and sku in ('whatsapp','all_access')),
		   coalesce((select sent from whatsapp_usage where workspace_id=$1 and month=$2), 0),
		   coalesce((select sum(messages)::int from message_packs where workspace_id=$1 and month=$2), 0)`,
		wsID, month).Scan(&a.Live, &a.Used, &a.Extra)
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
	_, err := s.pool.Exec(context.Background(),
		`insert into whatsapp_usage (workspace_id, month, sent) values ($1, $2, $3)
		 on conflict (workspace_id, month) do update
		   set sent = whatsapp_usage.sent + excluded.sent, updated_at = now()`,
		wsID, usageMonth(now), n)
	return err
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
		  where b.phone_number_id is not null and not b.disabled
		    and not exists (select 1 from workspace_products wp
		                     where wp.workspace_id=b.workspace_id and wp.state in ('active','past_due')
		                       and wp.sku in ('whatsapp','all_access'))
		  order by b.id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
