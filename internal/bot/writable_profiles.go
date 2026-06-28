package bot

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/memaddev/wabot/internal/marketing"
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
