package bot

import (
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// pgCode returns the SQLSTATE of a Postgres error, or "" for any other error.
func pgCode(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

// isMissing reports "no such row": no rows, or an id that isn't even a uuid
// (22P02) — both mean the caller's reference doesn't exist.
func isMissing(err error) bool {
	return errors.Is(err, pgx.ErrNoRows) || pgCode(err) == "22P02"
}

// isUniqueViolation reports a unique_violation (23505).
func isUniqueViolation(err error) bool { return pgCode(err) == "23505" }

// notFoundIfBadRef maps "that id doesn't exist / isn't yours / isn't a uuid"
// (no rows, FK violation 23503, invalid uuid text 22P02) to want, so callers
// fail closed with a typed not-found; any other error passes through.
func notFoundIfBadRef(err, want error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return want
	}
	switch pgCode(err) {
	case "23503", "22P02":
		return want
	}
	return err
}

// IsNotFound reports a "no such row" lookup result (see isMissing) for callers
// outside the package that must tell a miss from a real failure.
func IsNotFound(err error) bool { return isMissing(err) }
