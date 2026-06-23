package bot

import "context"

// OrphanCleanupResult reports what DeleteOrphanWorkspaces removed.
type OrphanCleanupResult struct {
	Workspaces int      `json:"workspaces"` // orphan workspaces deleted
	Bots       []string `json:"bots"`       // bot ids removed by cascade (for logging/UI)
}

// DeleteOrphanWorkspaces removes every workspace whose owner no longer exists in
// auth.users — the rows left behind when a Supabase auth user is deleted (deleting
// an auth user does NOT cascade to our workspaces table). Every workspace-scoped
// table (bots, products, website, orders, …) references workspaces with
// `on delete cascade`, and bot children cascade in turn, so deleting the orphan
// workspaces transitively wipes all of their leftover content in one statement.
//
// It returns the count of workspaces deleted plus the ids of the bots that were
// cascade-removed (captured before the delete so callers can log / reload them).
func (s *PostgresStore) DeleteOrphanWorkspaces(ctx context.Context) (OrphanCleanupResult, error) {
	var res OrphanCleanupResult

	const orphan = `(
		select w.id from workspaces w
		left join auth.users u on u.id = w.owner_id
		where u.id is null
	)`

	// Capture the bots that the cascade will remove, for logging + registry reload.
	rows, err := s.pool.Query(ctx,
		`select id from bots where workspace_id in `+orphan)
	if err != nil {
		return res, err
	}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return res, err
		}
		res.Bots = append(res.Bots, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return res, err
	}

	ct, err := s.pool.Exec(ctx, `delete from workspaces where id in `+orphan)
	if err != nil {
		return res, err
	}
	res.Workspaces = int(ct.RowsAffected())
	return res, nil
}
