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

// RevokeOnWhatsAppOptOut is the Pets side of a WhatsApp STOP typed to a Pets
// number (vertical = the receiving bot's mode; any other mode is a no-op): it
// turns off the customer's 'reminders' consent ONLY when it is granted (source
// stop_keyword, so only the customer can grant it again) and cancels their OPEN
// scheduled messages of that mode. A never-asked customer gets no consent row and
// a customer's own "Stop reminders" keeps its source, so the customer's START
// (restoreRemindersOnStartTx) can tell "STOP turned it off" from either. Each
// revoke appends a customer_stop event in the same transaction: that event is the
// START's proof. The STOP itself is the contact_opt_outs row (RecordModeOptOut),
// so no workspace-wide 'whatsapp' revoke is written. Returns how many scheduled
// messages were cancelled.
func (s *PostgresStore) RevokeOnWhatsAppOptOut(ctx context.Context, wsID, vertical, phone string) (int, error) {
	if vertical != VerticalPetShop {
		return 0, nil
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after Commit
	var profileID string
	err = tx.QueryRow(ctx,
		`select id::text from customer_profiles where workspace_id=$1 and phone_normalized=$2`,
		wsID, phone).Scan(&profileID)
	if isMissing(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	tag, err := tx.Exec(ctx, `
		update contact_consents set status=$4, source=$5, captured_by='', captured_at=now()
		 where workspace_id=$1 and customer_profile_id=$2 and category=$3 and status=$6`,
		wsID, profileID, consent.CategoryReminders, string(consent.StatusRevoked),
		string(consent.SourceStopKeyword), string(consent.StatusGranted))
	if err != nil {
		return 0, fmt.Errorf("revoke reminders consent: %w", err)
	}
	if tag.RowsAffected() > 0 {
		if err := recordOptOutEvent(ctx, tx, optOutEvent{ws: wsID, vertical: vertical, phone: phone,
			action: optOutEventStop, source: optOutSourceCustomerStop, reason: remindersRevokedByStop}); err != nil {
			return 0, err
		}
	}
	n, err := cancelOpen(ctx, tx, `workspace_id=$2 and customer_profile_id=$3 and vertical=$4`,
		scheduler.ReasonOptedOut, wsID, profileID, vertical)
	if err != nil {
		return 0, err
	}
	return n, tx.Commit(ctx)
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

// OptedOut: the row's mode is also the sending number's mode (the sender picks
// MarketingCreds(ws, row.Vertical)), so one mode covers both.
func (e SchedulerEnv) OptedOut(ctx context.Context, wsID, vertical, phone string) (bool, error) {
	return e.s.OptedOutOfMode(ctx, wsID, vertical, phone)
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
