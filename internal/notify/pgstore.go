package notify

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/memaddev/wabot/internal/ids"
	"github.com/memaddev/wabot/internal/notify/webpush"
)

// PGStore implements Store and the owner/admin API methods on the migration
// 0065 tables. It shares the server's pool (no second pool on the free tier).
type PGStore struct {
	pool *pgxpool.Pool
}

var _ Store = (*PGStore)(nil)

// NewPGStore wraps an open pool.
func NewPGStore(pool *pgxpool.Pool) *PGStore { return &PGStore{pool: pool} }

// WorkspaceOwner returns workspaces.owner_id (one owner per workspace).
func (s *PGStore) WorkspaceOwner(ctx context.Context, workspaceID string) (string, error) {
	if !ids.ValidUUID(workspaceID) {
		return "", ErrNotFound
	}
	var owner string
	err := s.pool.QueryRow(ctx, `select owner_id::text from workspaces where id = $1::uuid`, workspaceID).Scan(&owner)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return owner, err
}

const settingsCols = `waiting, hot_lead, new_order, complaint, bot_stopped, every_message,
	preview, quiet_enabled, quiet_start, quiet_end, updated_at, workspace_id::text`

// GetSettings returns the owner's settings; no row = DefaultSettings.
func (s *PGStore) GetSettings(ctx context.Context, userID string) (Settings, error) {
	out := DefaultSettings()
	out.UserID = userID
	if !ids.ValidUUID(userID) {
		return out, ErrNotFound
	}
	var qs, qe int16
	err := s.pool.QueryRow(ctx, `select `+settingsCols+` from notification_settings where user_id = $1::uuid`, userID).
		Scan(&out.Waiting, &out.HotLead, &out.Order, &out.Complaint, &out.BotStopped, &out.EveryMessage,
			&out.Preview, &out.QuietEnabled, &qs, &qe, &out.UpdatedAt, &out.WorkspaceID)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return out, fmt.Errorf("notify: get settings: %w", err)
	}
	out.QuietStart, out.QuietEnd = int(qs), int(qe)
	return out, nil
}

// PutSettings upserts the owner's settings. The user must own the workspace,
// and a row that already belongs to a different workspace is never
// overwritten; either case is ErrWorkspaceMismatch.
func (s *PGStore) PutSettings(ctx context.Context, st Settings) error {
	if err := st.Validate(); err != nil {
		return err
	}
	if !ids.ValidUUID(st.UserID) || !ids.ValidUUID(st.WorkspaceID) {
		return ErrNotFound
	}
	tag, err := s.pool.Exec(ctx, `
		insert into notification_settings (user_id, workspace_id, waiting, hot_lead, new_order, complaint,
			bot_stopped, every_message, preview, quiet_enabled, quiet_start, quiet_end, updated_at)
		select $1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, now()
		where exists (select 1 from workspaces w where w.id = $2::uuid and w.owner_id = $1::uuid)
		on conflict (user_id) do update set
			waiting = excluded.waiting, hot_lead = excluded.hot_lead, new_order = excluded.new_order,
			complaint = excluded.complaint, bot_stopped = excluded.bot_stopped,
			every_message = excluded.every_message, preview = excluded.preview,
			quiet_enabled = excluded.quiet_enabled, quiet_start = excluded.quiet_start,
			quiet_end = excluded.quiet_end, updated_at = now()
		where notification_settings.workspace_id = excluded.workspace_id`,
		st.UserID, st.WorkspaceID, st.Waiting, st.HotLead, st.Order, st.Complaint, st.BotStopped,
		st.EveryMessage, st.Preview, st.QuietEnabled, int16(st.QuietStart), int16(st.QuietEnd))
	if err != nil {
		return fmt.Errorf("notify: put settings: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrWorkspaceMismatch
	}
	return nil
}

// ResetSettings deletes the owner's row so the defaults apply again.
func (s *PGStore) ResetSettings(ctx context.Context, workspaceID, userID string) error {
	if !ids.ValidUUID(workspaceID) || !ids.ValidUUID(userID) {
		return ErrNotFound
	}
	_, err := s.pool.Exec(ctx, `delete from notification_settings where user_id = $1::uuid and workspace_id = $2::uuid`, userID, workspaceID)
	return err
}

// SaveSubscription registers a device for the workspace's owner
// (ErrWorkspaceMismatch otherwise). The endpoint must pass the push-service
// allowlist and the keys webpush.CheckKeys. Re-subscribing the same endpoint
// updates it in place (moving it to this owner, re-enabling it) when it is this
// owner's row or the caller holds the same subscription keys; otherwise
// ErrEndpointTaken. An owner keeps at most MaxDevices rows: past it, disabled
// devices go first, then the oldest; the device just saved is never evicted.
func (s *PGStore) SaveSubscription(ctx context.Context, sub Subscription) (Subscription, error) {
	if err := webpush.CheckEndpoint(sub.Endpoint); err != nil {
		return sub, err
	}
	if !ids.ValidUUID(sub.WorkspaceID) || !ids.ValidUUID(sub.UserID) {
		return sub, ErrNotFound
	}
	if err := webpush.CheckKeys(sub.P256dh, sub.Auth); err != nil {
		return sub, err
	}
	owns, err := s.ownsWorkspace(ctx, sub.WorkspaceID, sub.UserID)
	if err != nil {
		return sub, err
	}
	if !owns {
		return sub, ErrWorkspaceMismatch
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
		insert into push_subscriptions (workspace_id, user_id, channel, endpoint, p256dh, auth, device_label)
		select $1::uuid, $2::uuid, 'webpush', $3, $4, $5, $6
		where exists (select 1 from workspaces w where w.id = $1::uuid and w.owner_id = $2::uuid)
		on conflict (endpoint) do update set
			workspace_id = excluded.workspace_id, user_id = excluded.user_id,
			p256dh = excluded.p256dh, auth = excluded.auth, device_label = excluded.device_label,
			fail_count = 0, disabled_at = null
		where push_subscriptions.user_id = excluded.user_id
		   or (push_subscriptions.p256dh = excluded.p256dh and push_subscriptions.auth = excluded.auth)
		returning id::text, channel, created_at`,
			sub.WorkspaceID, sub.UserID, sub.Endpoint, sub.P256dh, sub.Auth, sub.DeviceLabel).
			Scan(&sub.ID, &sub.Channel, &sub.CreatedAt); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
		delete from push_subscriptions where id in (
			select id from push_subscriptions
			where user_id = $1::uuid and id <> $2::uuid
			order by (disabled_at is null) desc, created_at desc, id desc
			offset $3)`, sub.UserID, sub.ID, MaxDevices-1)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return sub, ErrEndpointTaken
	}
	if err != nil {
		return sub, fmt.Errorf("notify: save subscription: %w", err)
	}
	return sub, nil
}

// ownsWorkspace reports whether userID is the workspace's owner.
func (s *PGStore) ownsWorkspace(ctx context.Context, workspaceID, userID string) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `select exists (select 1 from workspaces where id = $1::uuid and owner_id = $2::uuid)`,
		workspaceID, userID).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("notify: workspace owner check: %w", err)
	}
	return ok, nil
}

const subCols = `id::text, workspace_id::text, user_id::text, channel, endpoint, coalesce(p256dh,''),
	coalesce(auth,''), device_label, created_at, last_success_at, fail_count, disabled_at`

func scanSubs(rows pgx.Rows) ([]Subscription, error) {
	defer rows.Close()
	var out []Subscription
	for rows.Next() {
		var x Subscription
		if err := rows.Scan(&x.ID, &x.WorkspaceID, &x.UserID, &x.Channel, &x.Endpoint, &x.P256dh, &x.Auth,
			&x.DeviceLabel, &x.CreatedAt, &x.LastSuccessAt, &x.FailCount, &x.DisabledAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// ListSubscriptions returns every device of the workspace, disabled ones too
// (the settings card and the admin card show both), newest first.
func (s *PGStore) ListSubscriptions(ctx context.Context, workspaceID string) ([]Subscription, error) {
	if !ids.ValidUUID(workspaceID) {
		return nil, ErrNotFound
	}
	rows, err := s.pool.Query(ctx, `select `+subCols+` from push_subscriptions where workspace_id = $1::uuid order by created_at desc`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("notify: list subscriptions: %w", err)
	}
	return scanSubs(rows)
}

// LiveSubscriptions returns the owner's enabled web-push devices.
func (s *PGStore) LiveSubscriptions(ctx context.Context, userID string) ([]Subscription, error) {
	if !ids.ValidUUID(userID) {
		return nil, ErrNotFound
	}
	rows, err := s.pool.Query(ctx, `select `+subCols+` from push_subscriptions
		where user_id = $1::uuid and disabled_at is null and channel = 'webpush'`, userID)
	if err != nil {
		return nil, fmt.Errorf("notify: live subscriptions: %w", err)
	}
	return scanSubs(rows)
}

// DeleteSubscription removes one device of this workspace (ErrNotFound otherwise).
func (s *PGStore) DeleteSubscription(ctx context.Context, workspaceID, id string) error {
	if !ids.ValidUUID(workspaceID) || !ids.ValidUUID(id) {
		return ErrNotFound
	}
	tag, err := s.pool.Exec(ctx, `delete from push_subscriptions where id = $1::uuid and workspace_id = $2::uuid`, id, workspaceID)
	if err != nil {
		return fmt.Errorf("notify: delete subscription: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteAllSubscriptions removes every device of the workspace (admin "lost phone").
func (s *PGStore) DeleteAllSubscriptions(ctx context.Context, workspaceID string) (int64, error) {
	if !ids.ValidUUID(workspaceID) {
		return 0, ErrNotFound
	}
	tag, err := s.pool.Exec(ctx, `delete from push_subscriptions where workspace_id = $1::uuid`, workspaceID)
	if err != nil {
		return 0, fmt.Errorf("notify: delete subscriptions: %w", err)
	}
	return tag.RowsAffected(), nil
}

// DeleteOwnerSubscriptions removes every device this user registered in this
// workspace (owner "sign out my other phones"); other users and workspaces are
// untouched.
func (s *PGStore) DeleteOwnerSubscriptions(ctx context.Context, workspaceID, userID string) (int64, error) {
	if !ids.ValidUUID(workspaceID) || !ids.ValidUUID(userID) {
		return 0, ErrNotFound
	}
	tag, err := s.pool.Exec(ctx, `delete from push_subscriptions where workspace_id = $1::uuid and user_id = $2::uuid`, workspaceID, userID)
	if err != nil {
		return 0, fmt.Errorf("notify: delete owner subscriptions: %w", err)
	}
	return tag.RowsAffected(), nil
}

// MarkSendSuccess records a delivered push and clears the failure streak.
func (s *PGStore) MarkSendSuccess(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, `update push_subscriptions set last_success_at = now(), fail_count = 0 where id = $1::uuid`, id)
	return err
}

// MarkSendFailure counts a failure; gone (404/410) or MaxFailures in a row
// disables the device. It reports whether the device is now disabled.
func (s *PGStore) MarkSendFailure(ctx context.Context, id string, gone bool) (bool, error) {
	var disabled bool
	err := s.pool.QueryRow(ctx, `
		update push_subscriptions set
			fail_count = fail_count + 1,
			disabled_at = case when $2 or fail_count + 1 >= $3 then coalesce(disabled_at, now()) else disabled_at end
		where id = $1::uuid
		returning disabled_at is not null`, id, gone, MaxFailures).Scan(&disabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, ErrNotFound
	}
	return disabled, err
}
