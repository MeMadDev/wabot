package bot

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
)

// The logs_reader role (migration 0066) is the backstop behind the Ask-AI
// validator: a query run through RunReadOnlyLogQuery reads the log tables and
// nothing else, even when it names another table or runs SQL held in a string.
func TestRunReadOnlyLogQueryAsLogsReaderLive(t *testing.T) {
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
	s.AllowLogsRoleFallback(true)
	if err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	// Supabase has auth.users; a fresh test database does not, so make one.
	var hadAuth bool
	if err := s.pool.QueryRow(ctx, `select exists (select 1 from pg_namespace where nspname = 'auth')`).Scan(&hadAuth); err != nil {
		t.Fatal(err)
	}
	if !hadAuth {
		if _, err := s.pool.Exec(ctx, `create schema auth; create table auth.users (id uuid, email text)`); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = s.pool.Exec(ctx, `drop schema auth cascade`) })
	}

	for _, q := range []string{
		`select count(*) from request_logs`,
		`select count(*) from outbound_logs`,
		`select count(*) from ai_call_logs`,
	} {
		if _, err := s.RunReadOnlyLogQuery(ctx, q); err != nil {
			t.Errorf("%s: %v", q, err)
		}
	}

	var who string
	res, err := s.RunReadOnlyLogQuery(ctx, `select current_user`)
	if err != nil {
		t.Fatal(err)
	}
	who, _ = res.Rows[0][0].(string)
	if who != LogsReaderRole {
		t.Errorf("query ran as %q, want %q", who, LogsReaderRole)
	}

	for _, q := range []string{
		`select * from auth.users`,
		`select * from bots`,
		`select * from workspaces`,
		`select query_to_xml('select * from bots', true, false, '')`,
	} {
		_, err := s.RunReadOnlyLogQuery(ctx, q)
		if err == nil || !strings.Contains(err.Error(), "permission denied") {
			t.Errorf("%s: err = %v, want permission denied", q, err)
		}
	}
	if _, err := s.RunReadOnlyLogQuery(ctx, `insert into request_logs (method, path, status) values ('GET','/x',200)`); err == nil {
		t.Error("insert succeeded inside the read-only log query")
	}
}

// The SET ROLE fallback is off unless turned on (local dev only): without the
// dedicated pool a log question gets ErrLogsReaderUnavailable (Ask-AI answers
// 503), never a query.
func TestRunReadOnlyLogQueryRefusedWithoutPoolByDefault(t *testing.T) {
	s := &PostgresStore{} // no pool: reaching the database would panic
	_, err := s.RunReadOnlyLogQuery(context.Background(), `select count(*) from request_logs`)
	if !errors.Is(err, ErrLogsReaderUnavailable) {
		t.Fatalf("err = %v, want ErrLogsReaderUnavailable", err)
	}
}

// OpenLogsPool refuses a login that can read bots (here the app login): a
// generated query on it could read every table. The restricted login is
// accepted in TestLogsPoolLoginRoleIsTheBackstop.
func TestOpenLogsPoolRefusesBroadLoginLive(t *testing.T) {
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
	p, err := OpenLogsPool(ctx, url)
	if p != nil {
		p.Close()
	}
	if !errors.Is(err, ErrLogsLoginTooBroad) {
		t.Fatalf("app login: err = %v, want ErrLogsLoginTooBroad", err)
	}
}
