package bot

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

// A pool that LOGS IN as a log-only role cannot regain the app owner's rights:
// set_config('role','none',true) resets to the session user, which is that same
// role. The SET LOCAL ROLE fallback cannot promise this (security B-B1).
func TestLogsPoolLoginRoleIsTheBackstop(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("set DATABASE_URL (local test Postgres) to run")
	}
	ctx := context.Background()
	s, err := NewPostgresStore(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close) // registered first, so it runs after the role is dropped
	if err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}

	// Roles are cluster-wide: a unique name, dropped after.
	role := fmt.Sprintf("ask_logs_t%d", os.Getpid())
	const pw = "test-only-pw"
	setup := []string{
		fmt.Sprintf(`drop role if exists %s`, role),
		fmt.Sprintf(`create role %s login noinherit nocreatedb nocreaterole password '%s'`, role, pw),
		fmt.Sprintf(`grant usage on schema public to %s`, role),
		fmt.Sprintf(`grant select on request_logs, outbound_logs, ai_call_logs to %s`, role),
	}
	for _, q := range setup {
		if _, err := s.pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	t.Cleanup(func() {
		_, _ = s.pool.Exec(ctx, fmt.Sprintf(`drop owned by %s`, role))
		if _, err := s.pool.Exec(ctx, fmt.Sprintf(`drop role if exists %s`, role)); err != nil {
			t.Errorf("drop role: %v", err)
		}
	})

	u, err := url.Parse(dbURL)
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword(role, pw)
	lp, err := OpenLogsPool(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(lp.Close)
	if got := lp.Config().MaxConns; got != logsPoolMaxConns {
		t.Fatalf("logs pool MaxConns = %d, want %d", got, logsPoolMaxConns)
	}
	s.UseLogsPool(lp)
	t.Cleanup(func() { s.UseLogsPool(nil) })

	if _, err := s.pool.Exec(ctx, `delete from request_logs where path = '/itest-logs-pool'`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, `insert into request_logs (method, path, status) values ('GET', '/itest-logs-pool', 200)`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = s.pool.Exec(ctx, `delete from request_logs where path = '/itest-logs-pool'`) })

	// A normal log query succeeds through the store path.
	res, err := s.RunReadOnlyLogQuery(ctx, `select count(*) from request_logs where path = '/itest-logs-pool'`)
	if err != nil {
		t.Fatalf("log query: %v", err)
	}
	if len(res.Rows) != 1 || fmt.Sprint(res.Rows[0][0]) != "1" {
		t.Fatalf("log query rows = %v, want [[1]]", res.Rows)
	}

	// Through the store path, the one-statement B-B1 escape is denied. Under the
	// SET LOCAL ROLE fallback this same statement returns the bots count.
	escape := `select set_config('role', 'none', true) as r, query_to_xml('select count(*) as n from bots', false, false, '') as x`
	if _, err := s.RunReadOnlyLogQuery(ctx, escape); !isPermissionDenied(err) {
		t.Fatalf("store path escape read bots: err = %v, want permission denied", err)
	}

	// The B-B1 escape, step by step in one transaction on the logs pool.
	tx, err := lp.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	var who string
	if err := tx.QueryRow(ctx, `select set_config('role', 'none', true)`).Scan(&who); err != nil {
		t.Fatalf("set_config: %v", err)
	}
	var n int
	err = tx.QueryRow(ctx, `select count(*) from bots`).Scan(&n)
	if !isPermissionDenied(err) {
		t.Fatalf("after set_config('role','none'): count(bots) err = %v (n=%d), want permission denied", err, n)
	}
	t.Logf("after set_config('role','none',true): %v", err)
}

func isPermissionDenied(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "42501"
}
