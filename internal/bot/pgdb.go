package bot

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Statement seams satisfied by both the pool and a pgx.Tx, so a helper runs the
// same SQL inside a caller's transaction or on its own.

// queryRower runs a single-row query (enqueueScheduled, resolveProfileTx, …).
type queryRower interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// execer runs a statement with no rows (cancelOpen from SetSubjectStatus,
// SetConsent, MergeProfiles, …).
type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}
