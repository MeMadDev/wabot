package bot

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/memaddev/wabot/internal/consent"
	"github.com/memaddev/wabot/internal/scheduler"
)

// PostgresStore implements consent.Store (migration 0054). Every statement is
// workspace-scoped; the composite profile FK rejects another workspace's customer.

var _ consent.Store = (*PostgresStore)(nil)

const consentColumns = `workspace_id::text, customer_profile_id::text, category, status, source,
	captured_by, captured_at`

func scanConsent(row pgx.Row) (consent.Consent, error) {
	var c consent.Consent
	var status, source string
	err := row.Scan(&c.WorkspaceID, &c.CustomerProfileID, &c.Category, &status, &source,
		&c.CapturedBy, &c.CapturedAt)
	c.Status, c.Source = consent.Status(status), consent.Source(source)
	return c, err
}

func (s *PostgresStore) GetConsent(ctx context.Context, wsID, profileID, category string) (consent.Consent, bool, error) {
	c, err := scanConsent(s.pool.QueryRow(ctx, `
		select `+consentColumns+` from contact_consents
		 where workspace_id=$1 and customer_profile_id=$2 and category=$3`, wsID, profileID, category))
	if isMissing(err) {
		return consent.Consent{}, false, nil
	}
	if err != nil {
		return consent.Consent{}, false, err
	}
	return c, true, nil
}

func (s *PostgresStore) HasConsent(ctx context.Context, wsID, profileID, category string) (bool, error) {
	c, ok, err := s.GetConsent(ctx, wsID, profileID, category)
	return ok && c.Status == consent.StatusGranted, err
}

func (s *PostgresStore) ListConsents(ctx context.Context, wsID, profileID string) ([]consent.Consent, error) {
	rows, err := s.pool.Query(ctx, `
		select `+consentColumns+` from contact_consents
		 where workspace_id=$1 and customer_profile_id=$2 order by category`, wsID, profileID)
	if err != nil {
		return nil, notFoundIfBadRef(err, consent.ErrNotFound)
	}
	defer rows.Close()
	out := []consent.Consent{}
	for rows.Next() {
		c, err := scanConsent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// SetConsent upserts the current consent state (captured_at = now).
//
// Precedence (enforced atomically in the upsert's WHERE): a revoke the CUSTOMER
// made (source customer_tap / stop_keyword) can only be flipped to granted by the
// customer's own tap — a counter_verbal or owner grant over it is ErrLocked and
// leaves the row untouched. A staff revoke over it is a no-op that returns the
// customer's row unchanged (their source must survive, or a later staff grant
// could override them). Revoking cancels that customer's OPEN scheduled messages
// of the same category in the same transaction (returned count).
func (s *PostgresStore) SetConsent(ctx context.Context, c consent.Consent) (consent.Consent, int, error) {
	c.Category, c.CapturedBy = strings.TrimSpace(c.Category), strings.TrimSpace(c.CapturedBy)
	if c.WorkspaceID == "" || c.CustomerProfileID == "" || c.Category == "" {
		return consent.Consent{}, 0, fmt.Errorf("%w: workspace, customer and category are required", consent.ErrInvalid)
	}
	if c.Status != consent.StatusGranted && c.Status != consent.StatusRevoked {
		return consent.Consent{}, 0, fmt.Errorf("%w: status %q", consent.ErrInvalid, c.Status)
	}
	if !c.Source.Known() {
		return consent.Consent{}, 0, fmt.Errorf("%w: source %q", consent.ErrInvalid, c.Source)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return consent.Consent{}, 0, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after Commit
	out, err := scanConsent(tx.QueryRow(ctx, `
		insert into contact_consents (workspace_id, customer_profile_id, category, status, source, captured_by)
		values ($1, $2, $3, $4, $5, $6)
		on conflict (workspace_id, customer_profile_id, category)
		do update set status=excluded.status, source=excluded.source,
		              captured_by=excluded.captured_by, captured_at=now()
		 where not (contact_consents.status = 'revoked'
		            and contact_consents.source in ('customer_tap', 'stop_keyword')
		            and (excluded.source not in ('customer_tap', 'stop_keyword')
		                 or (excluded.status = 'granted' and excluded.source <> 'customer_tap')))
		returning `+consentColumns,
		c.WorkspaceID, c.CustomerProfileID, c.Category, string(c.Status), string(c.Source), c.CapturedBy))
	if errors.Is(err, pgx.ErrNoRows) {
		// The row exists (the insert conflicted) but the precedence guard refused.
		if c.Status == consent.StatusGranted {
			return consent.Consent{}, 0, consent.ErrLocked
		}
		out, err = scanConsent(tx.QueryRow(ctx, `select `+consentColumns+` from contact_consents
			 where workspace_id=$1 and customer_profile_id=$2 and category=$3`,
			c.WorkspaceID, c.CustomerProfileID, c.Category))
	}
	if err != nil {
		return consent.Consent{}, 0, notFoundIfBadRef(err, consent.ErrNotFound)
	}
	n := 0
	if c.Status == consent.StatusRevoked {
		if n, err = cancelOpen(ctx, tx, `workspace_id=$2 and customer_profile_id=$3 and category=$4`,
			scheduler.ReasonNoConsent, c.WorkspaceID, c.CustomerProfileID, c.Category); err != nil {
			return consent.Consent{}, 0, err
		}
	}
	return out, n, tx.Commit(ctx)
}
