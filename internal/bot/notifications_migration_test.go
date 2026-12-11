package bot

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/memaddev/wabot/migrations"
)

// Migration 0065 (owner notifications: push_subscriptions, notification_settings,
// notifications; docs/plans/MOBILE_APP_PLAN.md §3.6). It only creates tables, so
// the shared test database is enough: Migrate, re-apply the file twice raw (an
// edited migration re-runs), then check defaults, constraints, the bot_stopped
// daily dedupe and the cascades.
func TestNotificationsMigrationLive(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL (local test Postgres) to run")
	}
	ctx := context.Background()
	s, err := NewPostgresStore(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	steps, err := migrations.All()
	if err != nil {
		t.Fatal(err)
	}
	var file string
	for _, m := range steps {
		if strings.HasPrefix(m.Name, "0065_") {
			file = m.SQL
		}
	}
	if file == "" {
		t.Fatal("migrations/0065_*.sql not embedded")
	}

	const botID = "itest-notify-bot"
	var ws, owner string
	if err := s.pool.QueryRow(ctx,
		`insert into workspaces (owner_id, name) values (gen_random_uuid(), 'itest-notifications')
		 returning id::text, owner_id::text`).Scan(&ws, &owner); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = s.pool.Exec(context.Background(), `delete from bots where id=$1`, botID)
		_, _ = s.pool.Exec(context.Background(), `delete from workspaces where id=$1`, ws)
	})
	_, _ = s.pool.Exec(ctx, `delete from bots where id=$1`, botID)
	if _, err := s.pool.Exec(ctx, `insert into bots (id, name, workspace_id) values ($1,'n',$2)`, botID, ws); err != nil {
		t.Fatal(err)
	}

	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := s.pool.Exec(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	refused := func(code, why, q string, args ...any) {
		t.Helper()
		_, err := s.pool.Exec(ctx, q, args...)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != code {
			t.Errorf("%s: want SQLSTATE %s, got %v", why, code, err)
		}
	}

	// Settings: a bare row carries the founder defaults (D2–D4).
	exec(`insert into notification_settings (user_id, workspace_id) values ($1, $2)`, owner, ws)
	var waiting, hot, order, complaint, stopped, every, quiet bool
	var preview string
	var qs, qe int
	if err := s.pool.QueryRow(ctx, `select waiting, hot_lead, new_order, complaint, bot_stopped, every_message,
	        preview, quiet_enabled, quiet_start, quiet_end from notification_settings where user_id=$1`, owner).
		Scan(&waiting, &hot, &order, &complaint, &stopped, &every, &preview, &quiet, &qs, &qe); err != nil {
		t.Fatal(err)
	}
	if !waiting || !hot || !order || !complaint || !stopped || every || preview != "full" || !quiet || qs != 22*60 || qe != 8*60 {
		t.Errorf("defaults wrong: waiting=%v hot=%v order=%v complaint=%v stopped=%v every=%v preview=%q quiet=%v %d-%d",
			waiting, hot, order, complaint, stopped, every, preview, quiet, qs, qe)
	}
	refused("23505", "second settings row for one owner",
		`insert into notification_settings (user_id, workspace_id) values ($1, $2)`, owner, ws)
	refused("23514", "unknown preview", `update notification_settings set preview='everything' where user_id=$1`, owner)
	refused("23514", "quiet_start out of range", `update notification_settings set quiet_start=1440 where user_id=$1`, owner)

	// Devices: endpoint unique, https only, webpush needs its keys.
	dev := `insert into push_subscriptions (workspace_id, user_id, channel, endpoint, p256dh, auth, device_label)
	        values ($1, $2, $3, $4, $5, $6, 'Android · Chrome')`
	exec(dev, ws, owner, "webpush", "https://fcm.googleapis.com/fcm/send/abc", "pk", "au")
	exec(dev, ws, owner, "fcm", "https://fcm.googleapis.com/v1/token-xyz", nil, nil)
	refused("23505", "duplicate endpoint", dev, ws, owner, "webpush", "https://fcm.googleapis.com/fcm/send/abc", "pk", "au")
	refused("23514", "http endpoint", dev, ws, owner, "webpush", "http://fcm.googleapis.com/x", "pk", "au")
	refused("23514", "webpush without keys", dev, ws, owner, "webpush", "https://fcm.googleapis.com/fcm/send/nokeys", "", nil)
	refused("23514", "unknown channel", dev, ws, owner, "sms", "https://example.test/x", "pk", "au")
	refused("23514", "negative fail_count", `update push_subscriptions set fail_count=-1 where workspace_id=$1`, ws)
	// Re-subscribe = upsert on the endpoint.
	exec(`insert into push_subscriptions (workspace_id, user_id, endpoint, p256dh, auth) values ($1,$2,$3,'pk2','au2')
	      on conflict (endpoint) do update set p256dh=excluded.p256dh, auth=excluded.auth, disabled_at=null, fail_count=0`,
		ws, owner, "https://fcm.googleapis.com/fcm/send/abc")

	// Notifications.
	note := `insert into notifications (workspace_id, user_id, event, bot_id, wa_id, title, body, url, suppressed_reason)
	         values ($1, $2, $3, $4, $5, $6, $7, $8, $9)`
	exec(note, ws, owner, "order", botID, "919800000001", "New order from Riya", "2 kg dog food", "/bots/"+botID+"/chats?wa=919800000001", nil)
	exec(note, ws, owner, "waiting", botID, "919800000001", "Riya is waiting for a reply", "", "/bots/"+botID+"/chats?wa=919800000001", "quiet")
	exec(note, ws, owner, "bot_stopped", nil, nil, "Your WhatsApp bot stopped replying", "", "/billing", nil)
	refused("23505", "second bot_stopped the same IST day", note, ws, owner, "bot_stopped", nil, nil, "Your WhatsApp bot stopped replying", "", "/billing", nil)
	// ON CONFLICT DO NOTHING is the dedupe path the worker uses.
	tag, err := s.pool.Exec(ctx, note+` on conflict do nothing`, ws, owner, "bot_stopped", nil, nil, "x", "", "/billing", nil)
	if err != nil || tag.RowsAffected() != 0 {
		t.Errorf("bot_stopped on conflict do nothing: rows=%d err=%v", tag.RowsAffected(), err)
	}
	// A bot_stopped row from yesterday (IST) does not block today's.
	exec(`insert into notifications (workspace_id, user_id, event, title, url, created_at)
	      values ($1, $2, 'bot_stopped', 'x', '/billing', now() - interval '1 day')`, ws, owner)
	refused("23514", "unknown event", note, ws, owner, "payment", nil, nil, "x", "", "", nil)
	refused("23514", "empty title", note, ws, owner, "waiting", nil, nil, "", "", "", nil)
	refused("23514", "absolute url (open redirect)", note, ws, owner, "waiting", nil, nil, "x", "", "https://evil.test/", nil)
	refused("23514", "protocol-relative url", note, ws, owner, "waiting", nil, nil, "x", "", "//evil.test/", nil)
	refused("23514", "unknown suppressed_reason", note, ws, owner, "waiting", nil, nil, "x", "", "", "sleeping")
	refused("23514", "empty wa_id", note, ws, owner, "waiting", nil, "", "x", "", "", nil)
	refused("23514", "body over 1000 chars", note, ws, owner, "waiting", nil, nil, "x", strings.Repeat("a", 1001), "", nil)
	refused("23503", "unknown bot", note, ws, owner, "waiting", "no-such-bot", nil, "x", "", "", nil)

	// Apply twice more: no error, rows untouched.
	for i := 0; i < 2; i++ {
		if _, err := s.pool.Exec(ctx, file); err != nil {
			t.Fatalf("re-apply %d: %v", i+1, err)
		}
	}
	count := func(q string) int {
		t.Helper()
		var n int
		if err := s.pool.QueryRow(ctx, q, ws).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := count(`select count(*) from notifications where workspace_id=$1`); n != 4 {
		t.Fatalf("notifications after re-apply = %d, want 4", n)
	}
	if n := count(`select count(*) from push_subscriptions where workspace_id=$1`); n != 2 {
		t.Fatalf("devices after re-apply = %d, want 2", n)
	}

	// Cascades: a bot delete removes its notifications; a workspace delete removes everything.
	exec(`delete from bots where id=$1`, botID)
	if n := count(`select count(*) from notifications where workspace_id=$1`); n != 2 {
		t.Errorf("after bot delete = %d notifications, want 2 (the bot_stopped rows)", n)
	}
	exec(`delete from workspaces where id=$1`, ws)
	for _, tbl := range []string{"notifications", "push_subscriptions", "notification_settings"} {
		if n := count(`select count(*) from ` + tbl + ` where workspace_id=$1`); n != 0 {
			t.Errorf("%s rows after workspace delete = %d, want 0", tbl, n)
		}
	}
}
