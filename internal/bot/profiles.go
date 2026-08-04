package bot

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/memaddev/wabot/internal/marketing"
)

// The unified customer spine (EXECUTION_PLAN §1). A Profile is the ONE persisted
// record of a human within a workspace, keyed by normalized phone. Every channel
// (orders, WhatsApp, marketing, reputation) resolves the same Profile at write time
// via ResolveProfile and stamps its id, so the customer is single-source — replacing
// the read-only, four-table runtime join in customers.go.
//
// Named Profile (not CustomerProfile) to avoid colliding with the assembled 360 view
// type CustomerProfile in customers.go.

// ErrNoPhone is returned by ResolveProfile when the phone can't be normalized to a
// real number. Callers MUST treat this as "no profile" and leave the FK null — never
// invent a profile for an unusable contact.
var ErrNoPhone = errors.New("profile: phone did not normalize to a usable number")

// isPhoneContact reports whether a conversation wa_id is a real phone contact
// (WhatsApp) rather than an anonymous web-widget session keyed "web:<uuid>". Web
// sessions have no phone and must NEVER become a customer profile — and because a
// uuid's digits can coincidentally form a 15-digit string, NormalizePhone alone is
// not enough to exclude them; this prefix check is the reliable guard.
func isPhoneContact(waID string) bool {
	return waID != "" && !strings.HasPrefix(waID, "web:")
}

// Profile is one row of customer_profiles.
type Profile struct {
	ID                   string     `json:"id"`
	WorkspaceID          string     `json:"workspace_id"`
	Phone                string     `json:"phone"` // normalized E.164 digits
	Email                string     `json:"email,omitempty"`
	Name                 string     `json:"name"`
	StorefrontCustomerID string     `json:"storefront_customer_id,omitempty"`
	OptInStatus          string     `json:"opt_in_status"`
	TotalSpentPaise      int64      `json:"total_spent_paise"`
	OrdersCount          int        `json:"orders_count"`
	ConversationsCount   int        `json:"conversations_count"`
	Channels             []string   `json:"channels"`
	FirstSeenAt          time.Time  `json:"first_seen_at"`
	LastActivityAt       *time.Time `json:"last_activity_at,omitempty"`
}

// knownChannels is the canonical, ordered set a profile can belong to. This is the
// spine's extensibility seam for new pillars: a new acquisition/engagement surface
// (Instagram next; ad platforms later) just adds a channel here + stamps the profile
// at its write site. Attribution depth ("which ad/campaign converted this customer")
// will layer on as a separate touchpoints table keyed to customer_profiles — see
// EXECUTION_PLAN §8. Keep this list and that future table the single home of channel
// identity so analytics never have to re-derive "where a customer came from."
var knownChannels = []string{"whatsapp", "instagram", "website", "marketing", "reviews"}

// mergeChannels returns the union of existing + add, deduped, in canonical order,
// dropping anything empty or unrecognized.
func mergeChannels(existing []string, add ...string) []string {
	set := map[string]bool{}
	for _, c := range existing {
		set[c] = true
	}
	for _, c := range add {
		if c != "" {
			set[c] = true
		}
	}
	out := make([]string, 0, len(set))
	for _, c := range knownChannels {
		if set[c] {
			out = append(out, c)
		}
	}
	// Preserve any non-canonical channels deterministically (defensive; shouldn't happen).
	extra := make([]string, 0)
	for c := range set {
		known := false
		for _, k := range knownChannels {
			if c == k {
				known = true
				break
			}
		}
		if !known {
			extra = append(extra, c)
		}
	}
	sort.Strings(extra)
	return append(out, extra...)
}

// applyProfileMerge folds a new observation (email/name/channel) into a profile,
// in place. It is the SINGLE source of merge semantics — ResolveProfile calls it for
// both new and existing rows, and it is pure (no DB) so it is unit-tested directly:
//   - email: filled if currently empty (never overwrites a known email here; an
//     explicit edit goes through the writable-360 path)
//   - name: filled if currently empty (first non-empty wins; explicit edits separate)
//   - channel: added to the deduped set
//
// It does NOT touch phone (the identity key) or the rollup counters (those are
// maintained by their own paths / the backfill).
func applyProfileMerge(p *Profile, email, name, channel string) {
	email = strings.TrimSpace(email)
	if email != "" && p.Email == "" {
		p.Email = email
	}
	name = strings.TrimSpace(name)
	if name != "" && p.Name == "" {
		p.Name = name
	}
	p.Channels = mergeChannels(p.Channels, channel)
}

// ResolveProfile upserts the profile for (workspace, phone), folding in any newly
// observed email/name and the channel, bumping last_activity_at, and returning the
// resolved row. Phone is normalized via the single marketing.NormalizePhone. Returns
// ErrNoPhone (and no row) when the phone is unusable — the caller leaves its FK null.
//
// Concurrency: the read-merge-write runs in a transaction; the unique index on
// (workspace_id, phone_normalized) guarantees one row per person. On a concurrent
// insert race the INSERT conflicts and we re-select, so the last writer's merge wins.
func (s *PostgresStore) ResolveProfile(wsID, rawPhone, email, name, channel string) (Profile, error) {
	phone := marketing.NormalizePhone(rawPhone)
	if phone == "" {
		return Profile{}, ErrNoPhone
	}
	ctx := context.Background()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Profile{}, err
	}
	defer tx.Rollback(ctx)

	p, err := scanProfileRow(tx.QueryRow(ctx, profileSelectByPhone, wsID, phone))
	switch {
	case err == nil:
		applyProfileMerge(&p, email, name, channel)
		if err := s.updateProfileTx(ctx, tx, &p); err != nil {
			return Profile{}, err
		}
	case errors.Is(err, pgx.ErrNoRows):
		p = Profile{WorkspaceID: wsID, Phone: phone, OptInStatus: "unknown"}
		applyProfileMerge(&p, email, name, channel)
		if err := s.insertProfileTx(ctx, tx, &p); err != nil {
			// Lost an insert race: another tx created it first. Re-select and merge.
			if isUniqueViolation(err) {
				p2, err2 := scanProfileRow(tx.QueryRow(ctx, profileSelectByPhone, wsID, phone))
				if err2 != nil {
					return Profile{}, err2
				}
				applyProfileMerge(&p2, email, name, channel)
				if err2 := s.updateProfileTx(ctx, tx, &p2); err2 != nil {
					return Profile{}, err2
				}
				p = p2
			} else {
				return Profile{}, err
			}
		}
	default:
		return Profile{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Profile{}, err
	}
	return p, nil
}

// GetProfileByID returns one profile in a workspace, or pgx.ErrNoRows.
func (s *PostgresStore) GetProfileByID(wsID, id string) (Profile, error) {
	return scanProfileRow(s.pool.QueryRow(context.Background(),
		profileSelectBase+` where workspace_id=$1 and id=$2`, wsID, id))
}

// GetProfileByPhone returns the profile for a normalized phone, or pgx.ErrNoRows.
func (s *PostgresStore) GetProfileByPhone(wsID, rawPhone string) (Profile, error) {
	phone := marketing.NormalizePhone(rawPhone)
	if phone == "" {
		return Profile{}, ErrNoPhone
	}
	return scanProfileRow(s.pool.QueryRow(context.Background(), profileSelectByPhone, wsID, phone))
}

// NOTE: phone_normalized is coalesced to '' because Instagram profiles are
// phone-LESS (NULL phone) since migration 0015 — Profile.Phone is a plain string,
// so a raw NULL would fail the scan. Phone-based profiles are never NULL, so this
// is transparent for them.
const profileSelectBase = `select id, workspace_id, coalesce(phone_normalized,''), coalesce(email,''), name,
	coalesce(storefront_customer_id::text,''), opt_in_status, total_spent_paise,
	orders_count, conversations_count, channels, first_seen_at, last_activity_at
	from customer_profiles`

const profileSelectByPhone = profileSelectBase + ` where workspace_id=$1 and phone_normalized=$2`

// rowScanner is satisfied by both pgx.Row and pgx.Rows.
type rowScanner interface {
	Scan(dest ...any) error
}

func scanProfileRow(row rowScanner) (Profile, error) {
	var p Profile
	if err := row.Scan(&p.ID, &p.WorkspaceID, &p.Phone, &p.Email, &p.Name,
		&p.StorefrontCustomerID, &p.OptInStatus, &p.TotalSpentPaise,
		&p.OrdersCount, &p.ConversationsCount, &p.Channels,
		&p.FirstSeenAt, &p.LastActivityAt); err != nil {
		return Profile{}, err
	}
	return p, nil
}

func (s *PostgresStore) insertProfileTx(ctx context.Context, tx pgx.Tx, p *Profile) error {
	return tx.QueryRow(ctx,
		`insert into customer_profiles (workspace_id, phone_normalized, email, name, channels, last_activity_at)
		 values ($1, $2, nullif($3,''), $4, $5, now())
		 returning id, first_seen_at, last_activity_at`,
		p.WorkspaceID, p.Phone, p.Email, p.Name, p.Channels,
	).Scan(&p.ID, &p.FirstSeenAt, &p.LastActivityAt)
}

func (s *PostgresStore) updateProfileTx(ctx context.Context, tx pgx.Tx, p *Profile) error {
	return tx.QueryRow(ctx,
		`update customer_profiles set
		   email = nullif($3,''), name = $4, channels = $5, last_activity_at = now()
		 where workspace_id=$1 and phone_normalized=$2
		 returning id, first_seen_at, last_activity_at`,
		p.WorkspaceID, p.Phone, p.Email, p.Name, p.Channels,
	).Scan(&p.ID, &p.FirstSeenAt, &p.LastActivityAt)
}

// isUniqueViolation reports whether err is a Postgres unique-constraint violation
// (SQLSTATE 23505) — used to recover from a concurrent insert race.
func isUniqueViolation(err error) bool {
	var pgErr interface{ SQLState() string }
	return errors.As(err, &pgErr) && pgErr.SQLState() == "23505"
}

// --- Write-time linkage. These run AFTER a row is persisted and are best-effort:
// a normalization failure or transient error leaves the FK null (the backfill or the
// next touch repairs it) and NEVER fails the underlying write. The customer record
// still works; only the convenience link is skipped. ---

// linkOrderProfile folds the buyer into the one customer profile and back-links the
// order's customer_profile_id. email is the buyer's email observed with the order —
// "" for a native web/WhatsApp order (which carries no email), the buyer's address
// for an externally-synced order (WooCommerce). A phone that won't normalize →
// ErrNoPhone → the FK is left null (repaired later); the order write is never failed.
func (s *PostgresStore) linkOrderProfile(o Order, email string) {
	ch := "website"
	if o.Source == "whatsapp" {
		ch = "whatsapp"
	}
	p, err := s.ResolveProfile(o.WorkspaceID, o.CustomerPhone, email, o.CustomerName, ch)
	if err != nil {
		return // ErrNoPhone or transient — leave FK null
	}
	_, _ = s.pool.Exec(context.Background(),
		`update orders set customer_profile_id=$1 where id=$2 and customer_profile_id is null`, p.ID, o.ID)
}

func (s *PostgresStore) linkContactProfile(wsID, contactID, phone, name string) {
	p, err := s.ResolveProfile(wsID, phone, "", name, "marketing")
	if err != nil {
		return
	}
	_, _ = s.pool.Exec(context.Background(),
		`update marketing_contacts set customer_profile_id=$1 where id=$2 and customer_profile_id is null`, p.ID, contactID)
}

func (s *PostgresStore) linkReputationProfile(wsID, responseID, contact string) {
	p, err := s.ResolveProfile(wsID, contact, "", "", "reviews")
	if err != nil {
		return
	}
	_, _ = s.pool.Exec(context.Background(),
		`update reputation_responses set customer_profile_id=$1 where id=$2 and customer_profile_id is null`, p.ID, responseID)
}
