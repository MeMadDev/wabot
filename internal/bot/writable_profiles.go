package bot

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/scheduler"
)

// The writable side of Customer 360 (EXECUTION_PLAN Slice 3b): an owner can correct a
// customer's name/email and merge two profiles that are really the same person. These
// are explicit edits, distinct from the fill-if-empty merge applied during automatic
// resolution.

// profileReturning is the column list scanProfileRow expects, for INSERT/UPDATE
// ... RETURNING (mirrors profileSelectBase's projection).
const profileReturning = `id, workspace_id, phone_normalized, coalesce(email,''), name,
	coalesce(storefront_customer_id::text,''), opt_in_status, total_spent_paise,
	orders_count, conversations_count, channels, first_seen_at, last_activity_at`

// UpdateProfileFields sets a profile's display name and email (writable-360 edit),
// identified by phone (the API key). An empty email clears it; name is trimmed.
func (s *PostgresStore) UpdateProfileFields(wsID, rawPhone, name, email string) (Profile, error) {
	phone := marketing.NormalizePhone(rawPhone)
	if phone == "" {
		return Profile{}, ErrNoPhone
	}
	name = strings.TrimSpace(name)
	email = strings.TrimSpace(strings.ToLower(email))
	row := s.pool.QueryRow(context.Background(),
		`update customer_profiles set name=$3, email=nullif($4,''), updated_at=now()
		 where workspace_id=$1 and phone_normalized=$2
		 returning `+profileReturning, wsID, phone, name, email)
	p, err := scanProfileRow(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Profile{}, errors.New("customer not found")
	}
	return p, err
}

// MergeProfiles folds the mergePhone profile into keepPhone: every linked row
// (orders/messages/marketing_contacts/reputation_responses) is re-pointed to the kept
// profile, identity is unioned (fill-if-empty email/name, union of channels), the
// merged profile is deleted, and the kept profile's rollups are recomputed. Atomic.
func (s *PostgresStore) MergeProfiles(wsID, keepPhone, mergePhone string) (Profile, error) {
	kp := marketing.NormalizePhone(keepPhone)
	mp := marketing.NormalizePhone(mergePhone)
	if kp == "" || mp == "" {
		return Profile{}, ErrNoPhone
	}
	if kp == mp {
		return Profile{}, errors.New("cannot merge a profile into itself")
	}
	ctx := context.Background()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Profile{}, err
	}
	defer tx.Rollback(ctx)

	keep, err := scanProfileRow(tx.QueryRow(ctx, profileSelectByPhone, wsID, kp))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Profile{}, errors.New("keep customer not found")
		}
		return Profile{}, err
	}
	merge, err := scanProfileRow(tx.QueryRow(ctx, profileSelectByPhone, wsID, mp))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Profile{}, errors.New("merge customer not found")
		}
		return Profile{}, err
	}

	// Re-point every linked row from the merged profile to the kept one. Table names
	// are compile-time constants (no injection surface).
	for _, table := range []string{"orders", "messages", "marketing_contacts", "reputation_responses"} {
		if _, err := tx.Exec(ctx,
			`update `+table+` set customer_profile_id=$1 where customer_profile_id=$2`, keep.ID, merge.ID); err != nil {
			return Profile{}, err
		}
	}

	// Pet shop spine rows (0051/0053/0054) reference the profile with ON DELETE NO
	// ACTION, so the delete below fails unless every one is carried over first.
	if err := mergeVerticalRows(ctx, tx, wsID, keep.ID, merge.ID); err != nil {
		return Profile{}, err
	}

	// Union identity (fill-if-empty email/name, merge channels + storefront link).
	applyProfileMerge(&keep, merge.Email, merge.Name, "")
	keep.Channels = mergeChannels(keep.Channels, merge.Channels...)
	storefront := keep.StorefrontCustomerID
	if storefront == "" {
		storefront = merge.StorefrontCustomerID
	}
	if _, err := tx.Exec(ctx,
		`update customer_profiles set email=nullif($2,''), name=$3, channels=$4,
		   storefront_customer_id=nullif($5,'')::uuid, updated_at=now()
		 where id=$1`, keep.ID, keep.Email, keep.Name, keep.Channels, storefront); err != nil {
		return Profile{}, err
	}
	// Mode memberships carry over (the delete below cascades the merged one's). A
	// profile with no membership row is Products (profileInModeSQL), so that
	// implicit membership is made explicit before the union can hide it.
	if _, err := tx.Exec(ctx, `
		insert into customer_profile_verticals (workspace_id, customer_profile_id, vertical, last_activity_at)
		select $3, $1, v.vertical, now() from (
		  select vertical from customer_profile_verticals where customer_profile_id = $2
		  union select $4 where not exists (select 1 from customer_profile_verticals where customer_profile_id = $2)
		  union select $4 where not exists (select 1 from customer_profile_verticals where customer_profile_id = $1)
		) v
		on conflict (customer_profile_id, vertical) do nothing`, keep.ID, merge.ID, wsID, VerticalNone); err != nil {
		return Profile{}, err
	}
	if err := mergeOptOutsTx(ctx, tx, wsID, kp, mp); err != nil {
		return Profile{}, err
	}
	if _, err := tx.Exec(ctx, `delete from customer_profiles where id=$1`, merge.ID); err != nil {
		return Profile{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Profile{}, err
	}

	// Recompute rollups for the kept profile from its now-complete linked rows.
	_ = s.rollupProfiles(ctx, wsID)
	return s.GetProfileByPhone(wsID, kp)
}

// mergeOptOutsTx carries the merged phone's opt-outs to the kept phone (opt-outs
// are keyed by phone, not profile): every per-mode STOP, and a legacy all-mode
// flag on the merged phone's contact row as a STOP in every mode. The merged
// person stays unreachable wherever they had opted out.
func mergeOptOutsTx(ctx context.Context, tx pgx.Tx, wsID, keepPhone, mergePhone string) error {
	_, err := tx.Exec(ctx, `
		insert into contact_opt_outs (workspace_id, vertical, phone, source, bot_id, created_at)
		select workspace_id, vertical, $2, source, bot_id, created_at
		  from contact_opt_outs where workspace_id = $1 and phone = $3
		union all
		select $1, v.key, $2, $4, null, now() from verticals v
		 where exists (select 1 from marketing_contacts mc
		                where mc.workspace_id = $1 and mc.phone = $3 and mc.opt_in_status = $5)
		on conflict (workspace_id, vertical, phone) do nothing`,
		wsID, keepPhone, mergePhone, marketing.OptOutSourceLegacySplit, string(marketing.OptedOut))
	return err
}

// mergeVerticalRows moves the merged profile's subjects, scheduled messages and
// consents onto the kept profile, inside MergeProfiles' transaction.
//   - subjects: re-pointed; the scheduled_messages subject FK is ON UPDATE CASCADE,
//     so each pet's queued rows follow it.
//   - scheduled_messages without a subject: re-pointed (a key both profiles hold
//     open keeps the kept profile's row; the merged one is cancelled as superseded).
//   - contact_consents: per category the MOST RESTRICTIVE state wins — revoked
//     beats granted; same status → the newer capture wins. A revoke is never lost.
func mergeVerticalRows(ctx context.Context, tx pgx.Tx, wsID, keepID, mergeID string) error {
	// Dedupe is per customer: an open row of the merged profile whose key the kept
	// profile already holds open would collide once re-pointed — the kept one wins.
	if _, err := cancelOpen(ctx, tx, `workspace_id=$2 and customer_profile_id=$3 and dedupe_key in (
		select k.dedupe_key from scheduled_messages k
		 where k.workspace_id=$2 and k.customer_profile_id=$4 and k.dedupe_key is not null
		   and k.status in ('pending', 'deferred'))`,
		scheduler.ReasonSuperseded, wsID, mergeID, keepID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`update subjects set customer_profile_id=$2 where workspace_id=$1 and customer_profile_id=$3`,
		wsID, keepID, mergeID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`update scheduled_messages set customer_profile_id=$2 where workspace_id=$1 and customer_profile_id=$3`,
		wsID, keepID, mergeID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		insert into contact_consents (workspace_id, customer_profile_id, category, status, source,
		                              captured_by, captured_at, created_at)
		select workspace_id, $2, category, status, source, captured_by, captured_at, created_at
		  from contact_consents where workspace_id=$1 and customer_profile_id=$3
		on conflict (workspace_id, customer_profile_id, category)
		do update set status=excluded.status, source=excluded.source,
		              captured_by=excluded.captured_by, captured_at=excluded.captured_at
		 where (excluded.status = 'revoked' and contact_consents.status = 'granted')
		    or (excluded.status = contact_consents.status
		        and excluded.captured_at > contact_consents.captured_at)`,
		wsID, keepID, mergeID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx,
		`delete from contact_consents where workspace_id=$1 and customer_profile_id=$2`, wsID, mergeID)
	return err
}
