package bot

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/memaddev/wabot/internal/consent"
	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/petshop"
	"github.com/memaddev/wabot/internal/scheduler"
	"github.com/memaddev/wabot/internal/subjects"
)

// The scheduler worker's persistence (pet shop slice 1b): the recent-send check,
// the send window (migration 0056), the async-failure hook for the status
// webhook, the STOP hook, and SchedulerEnv — the adapter that answers the
// worker's send-time checks.

// SentScheduledRecently reports whether a row of this customer with dedupeKey was
// sent at or after since.
func (s *PostgresStore) SentScheduledRecently(ctx context.Context, wsID, profileID, dedupeKey string, since time.Time) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `
		select exists (select 1 from scheduled_messages
		                where workspace_id=$1 and customer_profile_id=$2 and dedupe_key=$3
		                  and status='sent' and sent_at >= $4)`,
		wsID, profileID, dedupeKey, since).Scan(&ok)
	if isMissing(err) {
		return false, nil
	}
	return ok, err
}

// RecordScheduledFailure applies a 'failed' delivery-status webhook to the sent
// scheduled row with that wamid (no-op, false, for any other wamid). Meta's
// per-user marketing limit (131049) usually arrives here, after the send API said
// OK: the first one re-opens the row as deferred for 24 h (retry once), unless it
// was superseded (newerOpenExists) or its category would be stale by then
// (scheduler.NoRetryCategories — a receipt): those fail now as meta_131049.
// Anything else marks it failed.
func (s *PostgresStore) RecordScheduledFailure(ctx context.Context, wamid, reason string) (bool, error) {
	perUser := scheduler.IsPerUserLimitReason(reason)
	final := scheduler.ReasonDeliveryFailed
	if perUser {
		final = scheduler.ReasonPerUserLimitTwice
	}
	tag, err := s.pool.Exec(ctx, `
		with r as (
		    select m.id, ($2::bool and m.attempts <= 1) as first,
		           ($2::bool and m.attempts <= 1 and not m.category = any($6)
		            and not `+newerOpenExists+`) as retry
		      from scheduled_messages m
		     where m.wa_message_id = $1 and m.status = 'sent')
		update scheduled_messages m
		   set status        = case when r.retry then 'deferred' else 'failed' end,
		       due_at        = case when r.retry then now() + make_interval(secs => $3) else m.due_at end,
		       wa_message_id = case when r.retry then null else m.wa_message_id end,
		       sent_at       = case when r.retry then null else m.sent_at end,
		       last_error    = case when r.first then $4 else $5 end
		  from r
		 where m.id = r.id`,
		wamid, perUser, scheduler.PerUserLimitRetry.Seconds(), scheduler.ReasonPerUserLimit, final,
		scheduler.NoRetryCategories(scheduler.PerUserLimitRetry))
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// RevokeOnWhatsAppOptOut is the pet-shop side of the existing WhatsApp STOP — a
// FULL opt-out (marketing_contacts opted_out), which also blocks receipts: it
// records the opt-out as a 'whatsapp' consent revoke (staff can't edit it — see
// WhatsAppOptedOut), revokes 'reminders' (source stop_keyword) and cancels
// every OPEN scheduled message for them. Only pet-shop workspaces with a profile
// for that phone are touched; for everyone else it is a single read and a no-op.
// (A reminders-only stop is a plain SetConsent revoke of that category.)
// Returns how many rows were cancelled.
func (s *PostgresStore) RevokeOnWhatsAppOptOut(ctx context.Context, wsID, phone string) (int, error) {
	var profileID string
	err := s.pool.QueryRow(ctx, `
		select p.id::text from customer_profiles p join workspaces w on w.id = p.workspace_id
		 where p.workspace_id=$1 and p.phone_normalized=$2 and w.vertical=$3`,
		wsID, phone, VerticalPetShop).Scan(&profileID)
	if isMissing(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	n := 0
	for _, cat := range []string{consent.CategoryWhatsApp, consent.CategoryReminders} {
		_, c, err := s.SetConsent(ctx, consent.Consent{WorkspaceID: wsID, CustomerProfileID: profileID,
			Category: cat, Status: consent.StatusRevoked, Source: consent.SourceStopKeyword})
		if err != nil {
			return 0, fmt.Errorf("revoke %s consent: %w", cat, err)
		}
		n += c
	}
	m, err := s.CancelScheduledByCustomer(ctx, wsID, profileID, "", scheduler.ReasonOptedOut)
	return n + m, err
}

// GetSendWindow returns the workspace's send window (the default when unset).
func (s *PostgresStore) GetSendWindow(ctx context.Context, wsID string) (scheduler.SendWindow, error) {
	w := scheduler.DefaultSendWindow()
	var closed *int16
	err := s.pool.QueryRow(ctx, `
		select open_minute, close_minute, closed_weekday from workspace_send_windows where workspace_id=$1`,
		wsID).Scan(&w.OpenMinute, &w.CloseMinute, &closed)
	if isMissing(err) {
		return scheduler.DefaultSendWindow(), nil
	}
	if err != nil {
		return scheduler.SendWindow{}, err
	}
	if closed != nil {
		d := time.Weekday(*closed)
		w.ClosedDay = &d
	}
	return w, nil
}

// SetSendWindow upserts the workspace's send window (scheduler.ErrInvalidWindow
// when malformed, ErrNotFound for an unknown workspace).
func (s *PostgresStore) SetSendWindow(ctx context.Context, wsID string, w scheduler.SendWindow) error {
	if err := w.Validate(); err != nil {
		return err
	}
	var closed *int16
	if w.ClosedDay != nil {
		d := int16(*w.ClosedDay)
		closed = &d
	}
	_, err := s.pool.Exec(ctx, `
		insert into workspace_send_windows (workspace_id, open_minute, close_minute, closed_weekday)
		values ($1, $2, $3, $4)
		on conflict (workspace_id) do update set open_minute=excluded.open_minute,
		       close_minute=excluded.close_minute, closed_weekday=excluded.closed_weekday`,
		wsID, w.OpenMinute, w.CloseMinute, closed)
	return notFoundIfBadRef(err, ErrNotFound)
}

// SchedulerEnv answers the worker's send-time checks. It is the single place
// that maps bot/consent/subjects types onto scheduler.Env, and every read honours
// the caller's context (the worker bounds each row's checks).
type SchedulerEnv struct{ s *PostgresStore }

var _ scheduler.Env = SchedulerEnv{}

func NewSchedulerEnv(s *PostgresStore) SchedulerEnv { return SchedulerEnv{s: s} }

func (e SchedulerEnv) Consent(ctx context.Context, wsID, profileID, category string) (consent.Status, bool, error) {
	c, found, err := e.s.GetConsent(ctx, wsID, profileID, category)
	return c.Status, found, err
}

func (e SchedulerEnv) CustomerPhone(ctx context.Context, wsID, profileID string) (string, error) {
	var phone string
	err := e.s.pool.QueryRow(ctx, `
		select coalesce(phone_normalized, '') from customer_profiles where workspace_id=$1 and id=$2`,
		wsID, profileID).Scan(&phone)
	if isMissing(err) {
		return "", nil
	}
	return marketing.NormalizePhone(phone), err
}

// OptedOut is WhatsAppOptedOut with the worker's context.
func (e SchedulerEnv) OptedOut(ctx context.Context, wsID, phone string) (bool, error) {
	return e.s.WhatsAppOptedOut(ctx, wsID, phone)
}

// WhatsAppOptedOut is THE full-opt-out check for platform sends (receipts, the
// consent question, the scheduler): the contact list says opted_out, OR the
// customer's own STOP is on record as a 'whatsapp' consent revoke — which no
// staff edit of the contact list can undo. Phone must be normalized.
func (s *PostgresStore) WhatsAppOptedOut(ctx context.Context, wsID, phone string) (bool, error) {
	var out bool
	err := s.pool.QueryRow(ctx, `select `+whatsAppOptedOutSQL("$1", "$2", 3),
		append([]any{wsID, phone}, whatsAppOptedOutArgs()...)...).Scan(&out)
	if isMissing(err) {
		return false, nil
	}
	return out, err
}

// whatsAppOptedOutSQL is the full-opt-out predicate for the workspace and
// normalized phone SQL expressions ws / phone (WhatsAppOptedOut). Its constants
// are bound as $first..$first+2 — pass whatsAppOptedOutArgs() at that position.
func whatsAppOptedOutSQL(ws, phone string, first int) string {
	status, category, revoked := fmt.Sprintf("$%d", first), fmt.Sprintf("$%d", first+1), fmt.Sprintf("$%d", first+2)
	return `(exists (select 1 from marketing_contacts oo_mc
	                   where oo_mc.workspace_id = ` + ws + ` and oo_mc.phone = ` + phone + ` and oo_mc.opt_in_status = ` + status + `)
	     or exists (select 1 from contact_consents oo_cc
	                  join customer_profiles oo_cp on oo_cp.workspace_id = oo_cc.workspace_id and oo_cp.id = oo_cc.customer_profile_id
	                 where oo_cc.workspace_id = ` + ws + ` and oo_cp.phone_normalized = ` + phone + `
	                   and oo_cc.category = ` + category + ` and oo_cc.status = ` + revoked + `))`
}

// whatsAppOptedOutArgs are whatsAppOptedOutSQL's bound constants, in order.
func whatsAppOptedOutArgs() []any {
	return []any{string(marketing.OptedOut), consent.CategoryWhatsApp, string(consent.StatusRevoked)}
}

func (e SchedulerEnv) SubjectActive(ctx context.Context, wsID, subjectID string) (bool, error) {
	sub, err := e.s.GetSubject(ctx, wsID, subjectID)
	if errors.Is(err, subjects.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return sub.Status == subjects.StatusActive, nil
}

func (e SchedulerEnv) Vertical(ctx context.Context, wsID string) (string, error) {
	var v string
	err := e.s.pool.QueryRow(ctx, `select vertical from workspaces where id=$1`, wsID).Scan(&v)
	return v, notFoundIfBadRef(err, ErrNotFound)
}

// Entitled: a vertical with no product SKU is never live.
func (e SchedulerEnv) Entitled(ctx context.Context, wsID, vertical string) (bool, error) {
	sku, ok := VerticalSKU(vertical)
	if !ok {
		return false, nil
	}
	return e.s.entitledTo(ctx, wsID, sku)
}

// Voided: a counter receipt whose bill was cancelled — by Undo or by any other
// path, e.g. a status edit in Orders — must not go out.
func (e SchedulerEnv) Voided(ctx context.Context, m scheduler.Message) (bool, error) {
	orderID, ok := strings.CutPrefix(m.DedupeKey, petshop.ReceiptDedupePrefix)
	if m.Kind != petshop.ReceiptKind || !ok {
		return false, nil
	}
	return e.s.counterBillVoided(ctx, m.WorkspaceID, orderID)
}

func (e SchedulerEnv) SendWindow(ctx context.Context, wsID string) (scheduler.SendWindow, error) {
	return e.s.GetSendWindow(ctx, wsID)
}

func (e SchedulerEnv) SentRecently(ctx context.Context, wsID, profileID, dedupeKey string, since time.Time) (bool, error) {
	return e.s.SentScheduledRecently(ctx, wsID, profileID, dedupeKey, since)
}
