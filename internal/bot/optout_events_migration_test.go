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

// Migration 0064 (contact_optout_events, the opt-out / re-subscribe audit). It only
// creates a table, so the shared test database is enough: Migrate, then re-apply
// the file twice raw (an edited migration re-runs), then check the constraints, the
// append-only guard, and that workspace / bot deletes still work through it.
func TestContactOptoutEventsMigrationLive(t *testing.T) {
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
		if strings.HasPrefix(m.Name, "0064_") {
			file = m.SQL
		}
	}
	if file == "" {
		t.Fatal("migrations/0064_*.sql not embedded")
	}

	var ws string
	if err := s.pool.QueryRow(ctx, `insert into workspaces (owner_id, name) values (gen_random_uuid(), 'itest-optout-events') returning id::text`).Scan(&ws); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = s.pool.Exec(context.Background(), `delete from bots where id='itest-oe-bot'`)
		_, _ = s.pool.Exec(context.Background(), `delete from workspaces where id=$1`, ws)
	})
	_, _ = s.pool.Exec(ctx, `delete from bots where id='itest-oe-bot'`)
	if _, err := s.pool.Exec(ctx, `insert into bots (id, name, workspace_id) values ('itest-oe-bot','oe',$1)`, ws); err != nil {
		t.Fatal(err)
	}

	insert := `insert into contact_optout_events (workspace_id, vertical, phone, action, source, actor_user_id, reason, bot_id)
	           values ($1, $2, $3, $4, $5, $6, $7, $8)`
	ok := func(args ...any) {
		t.Helper()
		if _, err := s.pool.Exec(ctx, insert, args...); err != nil {
			t.Fatalf("insert %v: %v", args, err)
		}
	}
	ok(ws, "pet_shop", "910000000001", "stop", "stop_keyword", nil, nil, "itest-oe-bot")
	ok(ws, "", "910000000001", "legacy_split", "legacy_split", "user-1", nil, nil)
	ok(ws, "pet_shop", "910000000001", "staff_resubscribe", "manual", "user-1", "customer asked at the counter", nil)

	// Apply twice more: no error, and the rows are untouched.
	for i := 0; i < 2; i++ {
		if _, err := s.pool.Exec(ctx, file); err != nil {
			t.Fatalf("re-apply %d: %v", i+1, err)
		}
	}
	count := func() int {
		t.Helper()
		var n int
		if err := s.pool.QueryRow(ctx, `select count(*) from contact_optout_events where workspace_id=$1`, ws).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := count(); n != 3 {
		t.Fatalf("rows after re-apply = %d, want 3", n)
	}

	refused := func(code, why string, args ...any) {
		t.Helper()
		_, err := s.pool.Exec(ctx, insert, args...)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != code {
			t.Errorf("%s: want SQLSTATE %s, got %v", why, code, err)
		}
	}
	refused("23503", "typo vertical (FK)", ws, "petshop", "91", "stop", "stop_keyword", nil, nil, nil)
	refused("23514", "unknown action", ws, "pet_shop", "91", "unsubscribe", "x", nil, nil, nil)
	refused("23514", "empty phone", ws, "pet_shop", "", "stop", "stop_keyword", nil, nil, nil)
	refused("23514", "staff re-subscribe without an actor", ws, "pet_shop", "91", "staff_resubscribe", "manual", nil, nil, nil)

	// Append-only: direct UPDATE / DELETE refused.
	for _, q := range []string{
		`update contact_optout_events set reason='edited' where workspace_id=$1`,
		`delete from contact_optout_events where workspace_id=$1`,
	} {
		_, err := s.pool.Exec(ctx, q, ws)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
			t.Errorf("%s: want append-only refusal (42501), got %v", q, err)
		}
	}

	// FK actions still work: a bot delete nulls bot_id, a workspace delete cascades.
	if _, err := s.pool.Exec(ctx, `delete from bots where id='itest-oe-bot'`); err != nil {
		t.Fatalf("bot delete blocked by the audit table: %v", err)
	}
	var withBot int
	_ = s.pool.QueryRow(ctx, `select count(*) from contact_optout_events where workspace_id=$1 and bot_id is not null`, ws).Scan(&withBot)
	if withBot != 0 {
		t.Errorf("bot_id not set null on bot delete: %d rows keep it", withBot)
	}
	if _, err := s.pool.Exec(ctx, `delete from workspaces where id=$1`, ws); err != nil {
		t.Fatalf("workspace delete blocked by the audit table: %v", err)
	}
	if n := count(); n != 0 {
		t.Errorf("rows after workspace delete = %d, want 0 (cascade)", n)
	}
}
