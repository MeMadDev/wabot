package bot

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/memaddev/wabot/internal/consent"
	"github.com/memaddev/wabot/internal/marketing"
)

// WhatsApp opt-out per mode (MODE_SEPARATION_SCHEMA §11, founder 2026-12-10): a
// STOP to one mode's number is a contact_opt_outs row for (workspace, mode,
// phone) and stops only that mode. The legacy all-mode flag — marketing_contacts
// opted_out, or a 'whatsapp' consent revoke, both written before migration 0062 —
// still blocks every mode. The customer's START removes their own mode's row;
// staff re-subscribe the active mode from the CRM (ResubscribeInMode).

var (
	_ marketing.OptOutStore  = (*PostgresStore)(nil)
	_ scheduledOptOutRevoker = (*PostgresStore)(nil)
)

// whatsAppOptedOutSQL is the opt-out predicate for the workspace and normalized
// phone SQL expressions ws / phone, blocking a send when the legacy all-mode flag
// is set or a STOP is on record for any mode in modes (a text[] SQL expression:
// the data's mode and the sending number's mode). Its constants are bound as
// $first..$first+2 — pass whatsAppOptedOutArgs() at that position.
func whatsAppOptedOutSQL(ws, phone, modes string, first int) string {
	status, category, revoked := fmt.Sprintf("$%d", first), fmt.Sprintf("$%d", first+1), fmt.Sprintf("$%d", first+2)
	return `(exists (select 1 from marketing_contacts oo_mc
	                   where oo_mc.workspace_id = ` + ws + ` and oo_mc.phone = ` + phone + ` and oo_mc.opt_in_status = ` + status + `)
	     or exists (select 1 from contact_consents oo_cc
	                  join customer_profiles oo_cp on oo_cp.workspace_id = oo_cc.workspace_id and oo_cp.id = oo_cc.customer_profile_id
	                 where oo_cc.workspace_id = ` + ws + ` and oo_cp.phone_normalized = ` + phone + `
	                   and oo_cc.category = ` + category + ` and oo_cc.status = ` + revoked + `)
	     or exists (select 1 from contact_opt_outs oo_co
	                 where oo_co.workspace_id = ` + ws + ` and oo_co.phone = ` + phone + `
	                   and oo_co.vertical = any(` + modes + `)))`
}

// whatsAppOptedOutArgs are whatsAppOptedOutSQL's bound constants, in order.
func whatsAppOptedOutArgs() []any {
	return []any{string(marketing.OptedOut), consent.CategoryWhatsApp, string(consent.StatusRevoked)}
}

// OptedOutOfMode is THE opt-out check for every WhatsApp send (broadcasts,
// receipts, the consent question, reminders, order updates) from the mode
// vertical's number about that mode's data: a STOP to that mode, or the legacy
// all-mode flag, blocks it. Phone must be normalized.
func (s *PostgresStore) OptedOutOfMode(ctx context.Context, wsID, vertical, phone string) (bool, error) {
	return s.optedOutOfModes(ctx, wsID, phone, vertical)
}

// optedOutOfModes blocks when the legacy flag or a STOP to any of modes is on
// record: for a send whose data mode and sending number's mode differ (none
// today: every send uses its own mode's number), pass both.
func (s *PostgresStore) optedOutOfModes(ctx context.Context, wsID, phone string, modes ...string) (bool, error) {
	var out bool
	err := s.pool.QueryRow(ctx, `select `+whatsAppOptedOutSQL("$1", "$2", "$3::text[]", 4),
		append([]any{wsID, phone, modes}, whatsAppOptedOutArgs()...)...).Scan(&out)
	if isMissing(err) {
		return false, nil
	}
	return out, err
}

// Audit actions (contact_optout_events.action, migration 0064).
const (
	optOutEventStop             = "stop"
	optOutEventStart            = "start"
	optOutEventStaffResubscribe = "staff_resubscribe"
	optOutEventLegacySplit      = "legacy_split"
)

// The Pets reminders-consent side of the customer's STOP / START (founder
// 2026-12-11), recorded as extra stop / start events next to the opt-out ones.
const (
	optOutSourceCustomerStop  = "customer_stop"                     // STOP turned off a granted reminders consent
	optOutSourceCustomerStart = string(consent.SourceCustomerStart) // START turned it back on
	remindersRevokedByStop    = "reminders consent turned off (it was on)"
	remindersRestoredByStart  = "reminders consent turned back on (STOP had turned it off)"
)

// optOutEvent is one append-only contact_optout_events row.
type optOutEvent struct {
	ws, vertical, phone, action, source string
	actor, reason, botID                string // "" = NULL
}

// recordOptOutEvent appends the audit row inside the caller's transaction, so
// an opt-out change and its evidence commit together.
func recordOptOutEvent(ctx context.Context, db execer, e optOutEvent) error {
	_, err := db.Exec(ctx, `
		insert into contact_optout_events (workspace_id, vertical, phone, action, source, actor_user_id, reason, bot_id)
		values ($1, $2, $3, $4, $5, nullif($6, ''), nullif($7, ''), nullif($8, ''))`,
		e.ws, e.vertical, e.phone, e.action, e.source, e.actor, strings.TrimSpace(e.reason), e.botID)
	return err
}

// RecordModeOptOut stores the customer's STOP for one mode (botID = the number
// that got it, "" = none) with its audit row, and makes the sender a contact of
// the mode (a plain marketing_contacts row, opt-in unknown, source whatsapp,
// plus the mode membership) so the mode's Contacts screen lists them as opted
// out even when the STOP is their first message. inserted=false when that mode
// already had one (nothing is written then). One transaction.
func (s *PostgresStore) RecordModeOptOut(ctx context.Context, wsID, vertical, phone, botID string) (bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after Commit
	tag, err := tx.Exec(ctx, `
		insert into contact_opt_outs (workspace_id, vertical, phone, source, bot_id)
		values ($1, $2, $3, $4, nullif($5, ''))
		on conflict (workspace_id, vertical, phone) do nothing`,
		wsID, vertical, phone, marketing.OptOutSourceStopKeyword, botID)
	if err != nil || tag.RowsAffected() == 0 {
		return false, err
	}
	if err := recordOptOutEvent(ctx, tx, optOutEvent{ws: wsID, vertical: vertical, phone: phone,
		action: optOutEventStop, source: marketing.OptOutSourceStopKeyword, botID: botID}); err != nil {
		return false, err
	}
	if err := stopContactTx(ctx, tx, wsID, vertical, phone); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

// stopContactTx gives a STOP sender a profile tagged with the mode and a linked
// marketing contact (created opt-in unknown if missing; an existing contact is
// only linked to the profile when it has no link yet — never otherwise written,
// so a STOP to one mode does not bump another mode's contact row). The per-mode
// STOP itself is the opt-out.
func stopContactTx(ctx context.Context, tx pgx.Tx, wsID, vertical, phone string) error {
	// No channel added: the profile is shared by every mode, and the inbound
	// path records the WhatsApp channel when the sender writes to a bot.
	p, err := resolveProfileTx(ctx, tx, wsID, phone, "", "", "")
	if err != nil {
		return err
	}
	if err := touchProfileVertical(ctx, tx, wsID, p.ID, vertical); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		insert into marketing_contacts (workspace_id, phone, opt_in_status, opt_in_source, customer_profile_id)
		values ($1, $2, $3, $4, $5)
		on conflict (workspace_id, phone) do update
		   set customer_profile_id = excluded.customer_profile_id
		 where marketing_contacts.customer_profile_id is null`,
		wsID, phone, string(marketing.OptInUnknown), marketing.SourceWhatsApp, p.ID)
	return err
}

// ClearModeOptOut removes one mode's STOP for the phone (the customer's START
// to botID's number) with its audit row and, for Pets, turns back on the
// reminders consent that STOP turned off (restoreRemindersOnStartTx), in one
// transaction. removed=false when there was none (nothing changes then). The
// legacy all-mode flag is never touched here.
func (s *PostgresStore) ClearModeOptOut(ctx context.Context, wsID, vertical, phone, botID string) (bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after Commit
	tag, err := tx.Exec(ctx,
		`delete from contact_opt_outs where workspace_id=$1 and vertical=$2 and phone=$3`, wsID, vertical, phone)
	if err != nil || tag.RowsAffected() == 0 {
		return false, err
	}
	if err := recordOptOutEvent(ctx, tx, optOutEvent{ws: wsID, vertical: vertical, phone: phone,
		action: optOutEventStart, source: marketing.OptOutSourceStartKeyword, botID: botID}); err != nil {
		return false, err
	}
	if err := restoreRemindersOnStartTx(ctx, tx, wsID, vertical, phone, botID); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

// restoreRemindersOnStartTx is the Pets side of the customer's START (founder
// 2026-12-11), run inside ClearModeOptOut's transaction after the mode's STOP was
// removed: the 'reminders' consent goes back to granted (source customer_start)
// only when STOP is what turned it off. The proof is both the row (revoked,
// source stop_keyword: its latest change was a STOP) and a customer_stop event
// written by that same revoke (created_at >= captured_at; a revoke and its event
// share one transaction's now()). A never-asked customer has no row, a customer's
// own "Stop reminders" keeps source customer_tap, and a stop_keyword row written
// before this rule (when STOP also wrote a revoke for never-asked customers) has
// no such event: none of them is turned on. A restore appends a customer_start
// event. Other modes are a no-op.
func restoreRemindersOnStartTx(ctx context.Context, tx pgx.Tx, wsID, vertical, phone, botID string) error {
	if vertical != VerticalPetShop {
		return nil
	}
	tag, err := tx.Exec(ctx, `
		update contact_consents cc set status=$4, source=$5, captured_by='', captured_at=now()
		  from customer_profiles cp
		 where cp.workspace_id=$1 and cp.phone_normalized=$2
		   and cc.workspace_id=$1 and cc.customer_profile_id=cp.id and cc.category=$3
		   and cc.status=$6 and cc.source=$7
		   and exists (select 1 from contact_optout_events e
		                where e.workspace_id=$1 and e.vertical=$8 and e.phone=$2
		                  and e.action=$9 and e.source=$10 and e.created_at >= cc.captured_at)`,
		wsID, phone, consent.CategoryReminders, string(consent.StatusGranted), string(consent.SourceCustomerStart),
		string(consent.StatusRevoked), string(consent.SourceStopKeyword), vertical, optOutEventStop, optOutSourceCustomerStop)
	if err != nil {
		return fmt.Errorf("restore reminders consent: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	return recordOptOutEvent(ctx, tx, optOutEvent{ws: wsID, vertical: vertical, phone: phone,
		action: optOutEventStart, source: optOutSourceCustomerStart, reason: remindersRestoredByStart, botID: botID})
}

// ResubscribeResult reports what a staff re-subscribe changed.
type ResubscribeResult struct {
	// ModeCleared: the customer's STOP for this mode was removed.
	ModeCleared bool `json:"mode_cleared"`
	// LegacySplit: an all-mode opt-out from before modes existed was narrowed to
	// "every other mode" (each other mode keeps its own opt-out row).
	LegacySplit bool `json:"legacy_split"`
	// OptedOut: still opted out of this mode afterwards (false on success).
	OptedOut bool `json:"opted_out"`
}

// ResubscribeInMode turns WhatsApp messages back on for one customer in one mode
// (staff action, founder 2026-12-10). It removes the mode's STOP. A legacy
// all-mode opt-out is split rather than erased: every OTHER known mode gets its
// own opt-out row (source legacy_split), then the legacy flag is lifted (contact
// back to opt-in unknown, the 'whatsapp' consent revoke removed), so only this
// mode comes back. One transaction. The reminders consent is not touched: a
// customer's own "stop reminders" can only be undone by the customer.
//
// actor is the signed-in staff user (required: the audit row names who did it),
// reason what they typed. Every change is appended to contact_optout_events in
// the same transaction: one staff_resubscribe row, plus one legacy_split row per
// mode that received a legacy_split opt-out (reason = what was lifted). A
// customer who was not opted out of the mode changes nothing and gets no row.
func (s *PostgresStore) ResubscribeInMode(ctx context.Context, wsID, vertical, phone, actor, reason string) (ResubscribeResult, error) {
	var res ResubscribeResult
	if strings.TrimSpace(actor) == "" {
		return res, errors.New("resubscribe: the staff user is required")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return res, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after Commit
	tag, err := tx.Exec(ctx,
		`delete from contact_opt_outs where workspace_id=$1 and vertical=$2 and phone=$3`, wsID, vertical, phone)
	if err != nil {
		return res, err
	}
	res.ModeCleared = tag.RowsAffected() > 0
	if res.LegacySplit, err = splitLegacyOptOut(ctx, tx, wsID, vertical, phone, actor); err != nil {
		return res, err
	}
	if !res.ModeCleared && !res.LegacySplit {
		return res, nil // nothing to turn back on: no audit row, no change
	}
	if err := recordOptOutEvent(ctx, tx, optOutEvent{ws: wsID, vertical: vertical, phone: phone,
		action: optOutEventStaffResubscribe, source: marketing.SourceManual, actor: actor, reason: reason}); err != nil {
		return res, err
	}
	if err := tx.Commit(ctx); err != nil {
		return res, err
	}
	res.OptedOut, err = s.OptedOutOfMode(ctx, wsID, vertical, phone)
	return res, err
}

// splitLegacyOptOut narrows a legacy all-mode opt-out of phone to every mode but
// keep, and audits it: one legacy_split event per mode that got an opt-out row,
// its reason naming what was lifted (the contact flag and/or the 'whatsapp'
// consent revoke, with its source and time). Returns false (and changes
// nothing) when there is none.
func splitLegacyOptOut(ctx context.Context, tx pgx.Tx, wsID, keep, phone, actor string) (bool, error) {
	var legacy bool
	if err := tx.QueryRow(ctx, `select `+whatsAppOptedOutSQL("$1", "$2", "'{}'::text[]", 3),
		append([]any{wsID, phone}, whatsAppOptedOutArgs()...)...).Scan(&legacy); err != nil || !legacy {
		return false, err
	}
	modes, err := collectStrings(tx.Query(ctx, `
		insert into contact_opt_outs (workspace_id, vertical, phone, source)
		select $1, v.key, $3, $4 from verticals v where v.key <> $2
		on conflict (workspace_id, vertical, phone) do nothing
		returning vertical`,
		wsID, keep, phone, marketing.OptOutSourceLegacySplit))
	if err != nil {
		return false, err
	}
	var lifted []string
	tag, err := tx.Exec(ctx, `
		update marketing_contacts set opt_in_status=$3, opt_in_source=$4
		 where workspace_id=$1 and phone=$2 and opt_in_status=$5`,
		wsID, phone, string(marketing.OptInUnknown), marketing.SourceManual, string(marketing.OptedOut))
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() > 0 {
		lifted = append(lifted, "marketing contact opted_out")
	}
	revokes, err := collectStrings(tx.Query(ctx, `
		delete from contact_consents cc using customer_profiles cp
		 where cc.workspace_id=$1 and cp.workspace_id=$1 and cp.id=cc.customer_profile_id
		   and cp.phone_normalized=$2 and cc.category=$3 and cc.status=$4
		returning 'whatsapp consent revoked (source ' || cc.source || ', at ' || to_char(cc.captured_at at time zone 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"') || ')'`,
		wsID, phone, consent.CategoryWhatsApp, string(consent.StatusRevoked)))
	if err != nil {
		return false, err
	}
	reason := "legacy all-mode opt-out lifted: " + strings.Join(append(lifted, revokes...), "; ")
	for _, m := range modes {
		if err := recordOptOutEvent(ctx, tx, optOutEvent{ws: wsID, vertical: m, phone: phone, action: optOutEventLegacySplit,
			source: marketing.OptOutSourceLegacySplit, actor: actor, reason: reason}); err != nil {
			return false, err
		}
	}
	return true, nil
}

// collectStrings reads a one-text-column result.
func collectStrings(rows pgx.Rows, err error) ([]string, error) {
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// modeOptOutSet returns the phones with a STOP on record for the mode (the
// contacts list shows them as opted out there).
func (s *PostgresStore) modeOptOutSet(ctx context.Context, wsID, vertical string) (map[string]bool, error) {
	rows, err := s.pool.Query(ctx,
		`select phone from contact_opt_outs where workspace_id=$1 and vertical=$2`, wsID, vertical)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out[p] = true
	}
	return out, rows.Err()
}
