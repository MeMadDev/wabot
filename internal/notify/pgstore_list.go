package notify

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/memaddev/wabot/internal/ids"
)

// maxList caps one page of the in-app list.
const maxList = 100

// ErrInvalidIDs: a mark-read id list that is empty, too long or not all UUIDs.
var ErrInvalidIDs = errors.New("notify: invalid notification ids")

// InsertNotification writes one row. bot_stopped is deduped by the
// once-per-IST-day unique index: inserted=false means it was already sent today.
// suppressed_reason may be set up front (quiet, throttled, disabled).
func (s *PGStore) InsertNotification(ctx context.Context, n Notification) (string, bool, error) {
	var id string
	rows, err := s.pool.Query(ctx, `
		insert into notifications (workspace_id, user_id, event, bot_id, wa_id, title, body, url, suppressed_reason)
		values ($1::uuid, $2::uuid, $3, nullif($4,''), nullif($5,''), $6, $7, $8, nullif($9,''))
		on conflict do nothing
		returning id::text`,
		n.WorkspaceID, n.UserID, n.Event, n.BotID, n.WaID, n.Title, n.Body, n.URL, n.SuppressedReason)
	if err != nil {
		return "", false, fmt.Errorf("notify: insert notification: %w", err)
	}
	defer rows.Close()
	if rows.Next() {
		if err := rows.Scan(&id); err != nil {
			return "", false, err
		}
	}
	if err := rows.Err(); err != nil {
		return "", false, fmt.Errorf("notify: insert notification: %w", err)
	}
	return id, id != "", nil
}

// SetDelivery records the outcome of a push attempt: "" = pushed now,
// otherwise the suppressed reason (no_device, failed).
func (s *PGStore) SetDelivery(ctx context.Context, id, reason string) error {
	if reason == "" {
		_, err := s.pool.Exec(ctx, `update notifications set pushed_at = now(), suppressed_reason = null where id = $1::uuid`, id)
		return err
	}
	_, err := s.pool.Exec(ctx, `update notifications set suppressed_reason = $2 where id = $1::uuid`, id, reason)
	return err
}

// ListNotifications returns the owner's newest rows (limit capped at 100).
func (s *PGStore) ListNotifications(ctx context.Context, workspaceID, userID string, limit int) ([]Notification, error) {
	if !ids.ValidUUID(workspaceID) || !ids.ValidUUID(userID) {
		return nil, ErrNotFound
	}
	if limit <= 0 || limit > maxList {
		limit = maxList
	}
	rows, err := s.pool.Query(ctx, `
		select id::text, workspace_id::text, user_id::text, event, coalesce(bot_id,''), coalesce(wa_id,''),
		       title, body, url, created_at, pushed_at, coalesce(suppressed_reason,''), read_at
		from notifications
		where user_id = $1::uuid and workspace_id = $2::uuid
		order by created_at desc
		limit $3`, userID, workspaceID, limit)
	if err != nil {
		return nil, fmt.Errorf("notify: list notifications: %w", err)
	}
	defer rows.Close()
	var out []Notification
	for rows.Next() {
		var n Notification
		if err := rows.Scan(&n.ID, &n.WorkspaceID, &n.UserID, &n.Event, &n.BotID, &n.WaID, &n.Title, &n.Body,
			&n.URL, &n.CreatedAt, &n.PushedAt, &n.SuppressedReason, &n.ReadAt); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// UnreadCount is the bell badge. Test pings are hidden in the bell, so they
// never count.
func (s *PGStore) UnreadCount(ctx context.Context, workspaceID, userID string) (int, error) {
	if !ids.ValidUUID(workspaceID) || !ids.ValidUUID(userID) {
		return 0, ErrNotFound
	}
	var n int
	err := s.pool.QueryRow(ctx, `select count(*) from notifications
		where user_id = $1::uuid and workspace_id = $2::uuid and read_at is null and event <> $3`,
		userID, workspaceID, EventTest).Scan(&n)
	return n, err
}

// MarkAllRead marks the owner's unread rows read.
func (s *PGStore) MarkAllRead(ctx context.Context, workspaceID, userID string) (int64, error) {
	if !ids.ValidUUID(workspaceID) || !ids.ValidUUID(userID) {
		return 0, ErrNotFound
	}
	tag, err := s.pool.Exec(ctx, `update notifications set read_at = now()
		where user_id = $1::uuid and workspace_id = $2::uuid and read_at is null`, userID, workspaceID)
	if err != nil {
		return 0, fmt.Errorf("notify: mark read: %w", err)
	}
	return tag.RowsAffected(), nil
}

// MaxMarkRead caps the ids one mark-read call may name.
const MaxMarkRead = 100

// MarkRead marks only the named unread rows read; ids from another workspace
// or user match nothing. Callers validate ids; a malformed one is ErrInvalidIDs.
func (s *PGStore) MarkRead(ctx context.Context, workspaceID, userID string, notificationIDs []string) (int64, error) {
	if !ids.ValidUUID(workspaceID) || !ids.ValidUUID(userID) {
		return 0, ErrNotFound
	}
	if len(notificationIDs) == 0 || len(notificationIDs) > MaxMarkRead {
		return 0, ErrInvalidIDs
	}
	for _, id := range notificationIDs {
		if !ids.ValidUUID(id) {
			return 0, ErrInvalidIDs
		}
	}
	tag, err := s.pool.Exec(ctx, `update notifications set read_at = now()
		where user_id = $1::uuid and workspace_id = $2::uuid and read_at is null and id = any($3::uuid[])`,
		userID, workspaceID, notificationIDs)
	if err != nil {
		return 0, fmt.Errorf("notify: mark read: %w", err)
	}
	return tag.RowsAffected(), nil
}

// QuietPending lists rows held by quiet hours and not yet folded into a
// summary, created after since (the boot sweep bound).
func (s *PGStore) QuietPending(ctx context.Context, since time.Time) ([]Pending, error) {
	rows, err := s.pool.Query(ctx, `
		select id::text, workspace_id::text, user_id::text from notifications
		where pushed_at is null and suppressed_reason = 'quiet' and created_at > $1
		order by user_id, created_at`, since)
	if err != nil {
		return nil, fmt.Errorf("notify: quiet pending: %w", err)
	}
	defer rows.Close()
	var out []Pending
	for rows.Next() {
		var p Pending
		if err := rows.Scan(&p.ID, &p.WorkspaceID, &p.UserID); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// InsertSummary writes a summary row and stamps the rows it folds as pushed,
// in one transaction: either both happen or neither, so a failed fold can
// never lead to a second summary for the same rows.
func (s *PGStore) InsertSummary(ctx context.Context, n Notification, foldIDs []string) (string, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("notify: summary: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var id string
	if err := tx.QueryRow(ctx, `
		insert into notifications (workspace_id, user_id, event, title, body, url)
		values ($1::uuid, $2::uuid, $3, $4, $5, $6)
		returning id::text`,
		n.WorkspaceID, n.UserID, n.Event, n.Title, n.Body, n.URL).Scan(&id); err != nil {
		return "", fmt.Errorf("notify: summary insert: %w", err)
	}
	if _, err := tx.Exec(ctx, `update notifications set pushed_at = now()
		where id = any($1::uuid[]) and pushed_at is null`, foldIDs); err != nil {
		return "", fmt.Errorf("notify: summary fold: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("notify: summary commit: %w", err)
	}
	return id, nil
}

// DeleteOlderThan enforces Retention.
func (s *PGStore) DeleteOlderThan(ctx context.Context, cutoff time.Time) (int64, error) {
	tag, err := s.pool.Exec(ctx, `delete from notifications where created_at < $1`, cutoff)
	if err != nil {
		return 0, fmt.Errorf("notify: retention: %w", err)
	}
	return tag.RowsAffected(), nil
}
