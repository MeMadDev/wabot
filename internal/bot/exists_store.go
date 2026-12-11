package bot

import (
	"context"
	"errors"
)

// WorkspaceExists reports whether id names a workspace. A malformed id is not
// a workspace (false), not an error.
func (s *PostgresStore) WorkspaceExists(ctx context.Context, id string) (bool, error) {
	return s.rowExists(ctx, `select exists (select 1 from workspaces where id=$1)`, id)
}

// AdminTaskExists reports whether id names a task on the admin board. A
// malformed id is false, not an error.
func (s *PostgresStore) AdminTaskExists(ctx context.Context, id string) (bool, error) {
	return s.rowExists(ctx, `select exists (select 1 from admin_tasks where id=$1)`, id)
}

func (s *PostgresStore) rowExists(ctx context.Context, query, id string) (bool, error) {
	var found bool
	if err := s.pool.QueryRow(ctx, query, id).Scan(&found); err != nil {
		if errors.Is(notFoundIfBadRef(err, ErrNotFound), ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	return found, nil
}
