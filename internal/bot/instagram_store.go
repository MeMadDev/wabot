package bot

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Instagram persistence (DEV-002, ticket H-3). The connection creds live in their
// own table (instagram_connections, migration 0015); the access token is stored
// AES-256-GCM-encrypted via the existing crypto and is NEVER returned to the
// frontend — only status booleans + the handle. The IGSID resolver mirrors
// ResolveProfile but keys on customer_identities (the channel→profile map) since
// an IG contact has no phone.
//
// Placement: these methods hang off PostgresStore alongside the other customer-
// spine writes (ResolveProfile, the order/marketing/reputation linkers). They are
// part of the same aggregate (the customer + its channel connections), not a new
// concern, so they stay here rather than spawning a package (R2).

const igChannel = "instagram"

// InstagramConnection is one row of instagram_connections. The token is never
// included — callers that need it use instagramTokenByWorkspace internally.
type InstagramConnection struct {
	WorkspaceID    string
	IGAccountID    string
	DisplayName    string
	Status         string
	TokenExpiresAt *time.Time
	LastRefreshed  *time.Time
	LastError      string
	HasToken       bool
}

// UpsertInstagramConnection stores (or updates) a workspace's IG connection. The
// token is encrypted at rest here; the caller passes the PLAINTEXT long-lived
// token and never logs it. One connection per workspace (the unique index makes
// the upsert idempotent on workspace_id).
func (s *PostgresStore) UpsertInstagramConnection(ctx context.Context, wsID, igAccountID, displayName, plaintextToken string, expiresAt time.Time) error {
	enc, err := encryptSecret(plaintextToken)
	if err != nil {
		return err
	}
	var exp any
	if !expiresAt.IsZero() {
		exp = expiresAt
	}
	_, err = s.pool.Exec(ctx,
		`insert into instagram_connections
		   (workspace_id, ig_account_id, display_name, access_token_enc, token_expires_at, last_refreshed_at, status, last_error)
		 values ($1,$2,$3,$4,$5, now(), 'active', '')
		 on conflict (workspace_id) do update set
		   ig_account_id     = excluded.ig_account_id,
		   display_name      = excluded.display_name,
		   access_token_enc  = excluded.access_token_enc,
		   token_expires_at  = excluded.token_expires_at,
		   last_refreshed_at = now(),
		   status            = 'active',
		   last_error        = ''`,
		wsID, igAccountID, displayName, enc, exp)
	return err
}

// GetInstagramConnectionByWorkspace returns the workspace's IG connection status
// (no token), or pgx.ErrNoRows when not connected.
func (s *PostgresStore) GetInstagramConnectionByWorkspace(wsID string) (InstagramConnection, error) {
	return scanIGConnection(s.pool.QueryRow(context.Background(),
		igConnSelect+` where workspace_id=$1`, wsID))
}

// GetInstagramConnectionByAccountID routes an inbound webhook to its workspace:
// it returns the connection whose ig_account_id matches the entry the event was
// delivered for. Returns pgx.ErrNoRows when no workspace owns that account.
func (s *PostgresStore) GetInstagramConnectionByAccountID(igAccountID string) (InstagramConnection, error) {
	return scanIGConnection(s.pool.QueryRow(context.Background(),
		igConnSelect+` where ig_account_id=$1 and ig_account_id<>''`, igAccountID))
}

// InstagramAccessToken returns the workspace's DECRYPTED long-lived token. It is
// the ONLY path that exposes the token, used by the webhook send closure — never
// by an API handler. Returns "" and an error when not connected or undecryptable.
func (s *PostgresStore) InstagramAccessToken(wsID string) (string, time.Time, error) {
	var enc string
	var exp *time.Time
	err := s.pool.QueryRow(context.Background(),
		`select access_token_enc, token_expires_at from instagram_connections where workspace_id=$1`, wsID,
	).Scan(&enc, &exp)
	if err != nil {
		return "", time.Time{}, err
	}
	if enc == "" {
		return "", time.Time{}, errors.New("instagram: no token stored")
	}
	tok, err := decryptSecret(enc)
	if err != nil {
		return "", time.Time{}, err
	}
	var t time.Time
	if exp != nil {
		t = *exp
	}
	return tok, t, nil
}

// SetInstagramRefreshedToken stores a re-issued long-lived token (the on-read
// refresh-near-expiry path). Encrypts at rest and bumps last_refreshed_at.
func (s *PostgresStore) SetInstagramRefreshedToken(ctx context.Context, wsID, plaintextToken string, expiresAt time.Time) error {
	enc, err := encryptSecret(plaintextToken)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx,
		`update instagram_connections
		   set access_token_enc=$2, token_expires_at=$3, last_refreshed_at=now(), status='active', last_error=''
		 where workspace_id=$1`, wsID, enc, expiresAt)
	return err
}

// DeleteInstagramConnection disconnects a workspace's IG (removes the creds). The
// customer_identities rows are intentionally retained (history); a re-connect
// re-binds the same account.
func (s *PostgresStore) DeleteInstagramConnection(ctx context.Context, wsID string) error {
	_, err := s.pool.Exec(ctx, `delete from instagram_connections where workspace_id=$1`, wsID)
	return err
}

const igConnSelect = `select workspace_id, coalesce(ig_account_id,''), coalesce(display_name,''),
	coalesce(status,''), token_expires_at, last_refreshed_at, coalesce(last_error,''),
	(access_token_enc <> '')
	from instagram_connections`

func scanIGConnection(row rowScanner) (InstagramConnection, error) {
	var c InstagramConnection
	if err := row.Scan(&c.WorkspaceID, &c.IGAccountID, &c.DisplayName, &c.Status,
		&c.TokenExpiresAt, &c.LastRefreshed, &c.LastError, &c.HasToken); err != nil {
		return InstagramConnection{}, err
	}
	return c, nil
}

// ResolveProfileByIGSID upserts the customer profile for an Instagram sender,
// mirroring ResolveProfile but keyed on the IGSID (an IG contact has no phone).
// It is idempotent on customer_identities(workspace_id,'instagram',igsid):
//   - identity found → return the linked customer_profiles row (folding in name +
//     ensuring the 'instagram' channel is recorded).
//   - identity absent → INSERT a phone-LESS customer_profiles row (null phone) +
//     the customer_identities row, with 'instagram' in channels.
//
// Concurrency: the read-insert-read runs in a transaction; the unique identity
// index serialises a concurrent first-touch, so on a race we re-select the row the
// other tx inserted (last writer's merge wins) — the same pattern as ResolveProfile.
//
// MERGE-ON-PHONE: when a later ResolveProfile(phone) matches a human who already
// has a phone-less IGSID profile, the two profiles are NOT auto-merged here. Doing
// it safely needs a deterministic signal that the IG handle and the phone are the
// same person (e.g. the customer typing their number in a DM), plus moving FK
// references (orders, identities, messages) atomically. That is its own ticket —
// see the hand-back. Leaving them separate is correct-but-duplicated, never wrong.
func (s *PostgresStore) ResolveProfileByIGSID(ctx context.Context, wsID, igsid, name string) (Profile, error) {
	if igsid == "" {
		return Profile{}, errors.New("instagram: empty igsid")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Profile{}, err
	}
	defer tx.Rollback(ctx)

	// 1. Existing identity?
	p, err := s.profileByIdentityTx(ctx, tx, wsID, igsid)
	switch {
	case err == nil:
		// Fold in a newly-observed name + ensure the channel is recorded.
		applyProfileMerge(&p, "", name, igChannel)
		if err := s.updateProfileByIDTx(ctx, tx, &p); err != nil {
			return Profile{}, err
		}
	case errors.Is(err, pgx.ErrNoRows):
		// 2. New IG contact: phone-less profile + identity row.
		p = Profile{WorkspaceID: wsID, OptInStatus: "unknown"}
		applyProfileMerge(&p, "", name, igChannel)
		if err := s.insertPhonelessProfileTx(ctx, tx, &p); err != nil {
			return Profile{}, err
		}
		if err := s.insertIdentityTx(ctx, tx, wsID, igsid, p.ID); err != nil {
			if isUniqueViolation(err) {
				// Lost the identity race — re-read the row the other tx created.
				p2, err2 := s.profileByIdentityTx(ctx, tx, wsID, igsid)
				if err2 != nil {
					return Profile{}, err2
				}
				applyProfileMerge(&p2, "", name, igChannel)
				if err2 := s.updateProfileByIDTx(ctx, tx, &p2); err2 != nil {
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

// profileByIdentityTx returns the profile linked to (wsID, 'instagram', igsid), or
// pgx.ErrNoRows.
func (s *PostgresStore) profileByIdentityTx(ctx context.Context, tx pgx.Tx, wsID, igsid string) (Profile, error) {
	return scanProfileRow(tx.QueryRow(ctx,
		profileSelectBase+`
		 where id = (select customer_profile_id from customer_identities
		             where workspace_id=$1 and channel=$2 and external_id=$3)`,
		wsID, igChannel, igsid))
}

// insertPhonelessProfileTx inserts a customer_profiles row with a NULL phone (the
// IG path — no phone exists). Distinct from resolveProfileTx, which always writes a
// normalized phone. The partial unique index on (workspace_id, phone_normalized)
// only covers non-null phones, so phone-less rows never collide.
func (s *PostgresStore) insertPhonelessProfileTx(ctx context.Context, tx pgx.Tx, p *Profile) error {
	return tx.QueryRow(ctx,
		`insert into customer_profiles (workspace_id, phone_normalized, email, name, channels, last_activity_at)
		 values ($1, null, nullif($2,''), $3, $4, now())
		 returning id, first_seen_at, last_activity_at`,
		p.WorkspaceID, p.Email, p.Name, p.Channels,
	).Scan(&p.ID, &p.FirstSeenAt, &p.LastActivityAt)
}

// updateProfileByIDTx updates a profile by its id (the IG path keys on id, not
// phone, since the phone may be null).
func (s *PostgresStore) updateProfileByIDTx(ctx context.Context, tx pgx.Tx, p *Profile) error {
	return tx.QueryRow(ctx,
		`update customer_profiles set
		   email = nullif($2,''), name = $3, channels = $4, last_activity_at = now()
		 where id=$1
		 returning id, first_seen_at, last_activity_at`,
		p.ID, p.Email, p.Name, p.Channels,
	).Scan(&p.ID, &p.FirstSeenAt, &p.LastActivityAt)
}

// insertIdentityTx binds (wsID, 'instagram', igsid) → profileID. Idempotent on the
// unique identity index (the caller handles the unique-violation race).
func (s *PostgresStore) insertIdentityTx(ctx context.Context, tx pgx.Tx, wsID, igsid, profileID string) error {
	_, err := tx.Exec(ctx,
		`insert into customer_identities (workspace_id, channel, external_id, customer_profile_id)
		 values ($1, $2, $3, $4)`,
		wsID, igChannel, igsid, profileID)
	return err
}

// --- Comment-to-DM funnels (DEV-002, ticket H-7) ---
//
// A funnel is one (keyword → response) rule a workspace configures for its
// Instagram comments: when a comment on the connected account's media contains
// the keyword (case-insensitive substring), the connected account sends the
// commenter a private reply (a DM) with the response. Pure config — no LLM, 0
// tokens. Rows live in instagram_comment_funnels (migration 0015), keyed by
// workspace, and hang off the same aggregate as the IG connection above (R2).

// ErrEmptyFunnel is returned by UpsertInstagramFunnel when keyword or response is
// blank after trimming — a funnel with neither a trigger nor a reply is useless
// and (an empty keyword) would match every comment. Exported so the API layer can
// map it to a 400.
var ErrEmptyFunnel = errors.New("instagram funnel: keyword and response are required")

// Length caps for a funnel rule (security: bound stored/echoed user input).
// A keyword is a short trigger; a response is a single DM body.
const (
	maxFunnelKeywordLen  = 100
	maxFunnelResponseLen = 1000
)

// ErrFunnelTooLong is returned by UpsertInstagramFunnel when keyword or response
// exceeds its length cap. Exported so the API layer can map it to a 400.
var ErrFunnelTooLong = errors.New("instagram funnel: keyword (max 100) or response (max 1000) is too long")

// InstagramFunnel is one comment-to-DM rule. The match is a case-insensitive
// substring of Keyword in the comment text (see MatchFunnel); Response is the DM
// sent to the commenter. ID is empty for a not-yet-persisted funnel.
type InstagramFunnel struct {
	ID       string `json:"id"`
	Keyword  string `json:"keyword"`
	Response string `json:"response"`
	Enabled  bool   `json:"enabled"`
}

// MatchFunnel returns the first ENABLED funnel whose keyword appears (case-
// insensitive substring) in text, or (zero, false) when none match. "First wins"
// is defined by the slice order the caller passes — ListInstagramFunnels orders by
// created_at, so the OLDEST matching enabled funnel wins (a stable, predictable
// rule the config UI can rely on). A blank keyword never matches (defensive: such
// a row can't be created via UpsertInstagramFunnel, but data could predate it).
func MatchFunnel(funnels []InstagramFunnel, text string) (InstagramFunnel, bool) {
	lower := strings.ToLower(text)
	for _, f := range funnels {
		if !f.Enabled {
			continue
		}
		kw := strings.ToLower(strings.TrimSpace(f.Keyword))
		if kw == "" {
			continue
		}
		if strings.Contains(lower, kw) {
			return f, true
		}
	}
	return InstagramFunnel{}, false
}

// ListInstagramFunnels returns a workspace's comment-to-DM funnels ordered by
// created_at (oldest first), so MatchFunnel's "first match wins" is the oldest
// rule. Workspace-scoped + parameterized.
func (s *PostgresStore) ListInstagramFunnels(ctx context.Context, wsID string) ([]InstagramFunnel, error) {
	rows, err := s.pool.Query(ctx,
		`select id, coalesce(keyword,''), coalesce(response,''), enabled
		   from instagram_comment_funnels
		  where workspace_id=$1
		  order by created_at asc`, wsID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []InstagramFunnel
	for rows.Next() {
		var f InstagramFunnel
		if err := rows.Scan(&f.ID, &f.Keyword, &f.Response, &f.Enabled); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// UpsertInstagramFunnel inserts (f.ID == "") or updates (f.ID set) one funnel for a
// workspace and returns the stored row (with its id). Keyword + response must be
// non-empty after trimming. The update is workspace-scoped on BOTH id and
// workspace_id so a caller can never edit another workspace's funnel by guessing
// an id. An update that matches no row (wrong/foreign id) returns pgx.ErrNoRows.
func (s *PostgresStore) UpsertInstagramFunnel(ctx context.Context, wsID string, f InstagramFunnel) (InstagramFunnel, error) {
	f.Keyword = strings.TrimSpace(f.Keyword)
	f.Response = strings.TrimSpace(f.Response)
	if f.Keyword == "" || f.Response == "" {
		return InstagramFunnel{}, ErrEmptyFunnel
	}
	if len(f.Keyword) > maxFunnelKeywordLen || len(f.Response) > maxFunnelResponseLen {
		return InstagramFunnel{}, ErrFunnelTooLong
	}
	if f.ID == "" {
		err := s.pool.QueryRow(ctx,
			`insert into instagram_comment_funnels (workspace_id, keyword, response, enabled)
			 values ($1,$2,$3,$4)
			 returning id, keyword, response, enabled`,
			wsID, f.Keyword, f.Response, f.Enabled,
		).Scan(&f.ID, &f.Keyword, &f.Response, &f.Enabled)
		return f, err
	}
	err := s.pool.QueryRow(ctx,
		`update instagram_comment_funnels
		    set keyword=$3, response=$4, enabled=$5, updated_at=now()
		  where id=$1 and workspace_id=$2
		  returning id, keyword, response, enabled`,
		f.ID, wsID, f.Keyword, f.Response, f.Enabled,
	).Scan(&f.ID, &f.Keyword, &f.Response, &f.Enabled)
	return f, err
}

// DeleteInstagramFunnel removes a workspace's funnel. Scoped on workspace_id so a
// foreign id is a no-op (no error — idempotent delete).
func (s *PostgresStore) DeleteInstagramFunnel(ctx context.Context, wsID, id string) error {
	_, err := s.pool.Exec(ctx,
		`delete from instagram_comment_funnels where id=$1 and workspace_id=$2`, id, wsID)
	return err
}
