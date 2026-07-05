package bot

import (
	"context"

	"github.com/memaddev/wabot/internal/activation"
)

// PostgresStore implements activation.Store — the onboarding activation funnel
// (website-v4 S7, migration 0018). Kept in its own file so postgres.go stays
// focused (TEAM R2); mirrors import_store.go / reputation_store.go: the
// activation package stays a leaf, persistence plugs in here.
var _ activation.Store = (*PostgresStore)(nil)

// RecordActivation writes a milestone once per (workspace, event). The unique
// index makes ON CONFLICT DO NOTHING idempotent, so re-emitting a fired milestone
// is a harmless no-op (the first row — and its timestamp — wins).
func (s *PostgresStore) RecordActivation(ctx context.Context, workspaceID, event string) error {
	_, err := s.pool.Exec(ctx,
		`insert into activation_events (workspace_id, event) values ($1, $2)
		 on conflict (workspace_id, event) do nothing`,
		workspaceID, event)
	return err
}

// ListActivation returns the workspace's recorded milestones in fire order, with
// each row's celebration-ack state (meta.acked).
func (s *PostgresStore) ListActivation(ctx context.Context, workspaceID string) ([]activation.Event, error) {
	rows, err := s.pool.Query(ctx,
		`select event, created_at, coalesce(meta->>'acked','') = 'true'
		   from activation_events where workspace_id=$1 order by created_at`,
		workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []activation.Event
	for rows.Next() {
		var e activation.Event
		if err := rows.Scan(&e.Event, &e.At, &e.Acked); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// AckActivation marks a fired milestone acknowledged (meta.acked=true) so the
// frontend's one-time celebration won't replay. No-op if the row doesn't exist.
func (s *PostgresStore) AckActivation(ctx context.Context, workspaceID, event string) error {
	_, err := s.pool.Exec(ctx,
		`update activation_events set meta = meta || '{"acked":true}'::jsonb
		  where workspace_id=$1 and event=$2`,
		workspaceID, event)
	return err
}
