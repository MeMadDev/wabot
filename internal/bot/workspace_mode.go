package bot

import (
	"context"
	"errors"
)

// ErrHasProductsData: the workspace already holds Products-mode data, so only
// the platform admin may switch its mode (founder ruling 2026-12-10).
var ErrHasProductsData = errors.New("workspace has Products-mode data")

// productsDataSQL is true when workspace $1 has any Products-mode (”) bot,
// product or order: the data a self-serve switch to another mode would hide.
const productsDataSQL = `(exists (select 1 from bots where workspace_id=$1 and vertical='')
	or exists (select 1 from products where workspace_id=$1 and vertical='')
	or exists (select 1 from orders where workspace_id=$1 and vertical=''))`

// WorkspaceHasProductsData reports whether the workspace has Products-mode data
// (one query); a workspace with it may not switch mode self-serve.
func (s *PostgresStore) WorkspaceHasProductsData(ctx context.Context, wsID string) (bool, error) {
	var has bool
	err := s.pool.QueryRow(ctx, `select `+productsDataSQL, wsID).Scan(&has)
	return has, notFoundIfBadRef(err, ErrNotFound)
}
