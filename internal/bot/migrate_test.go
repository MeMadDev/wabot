package bot

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/memaddev/wabot/migrations"
)

// Migrate skips every file whose recorded hash matches and re-runs only an
// edited one (a stale hash), restoring its recorded hash.
func TestMigrateSkipsAppliedRerunsEditedLive(t *testing.T) {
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
	last := steps[len(steps)-1].Name
	before, err := s.appliedMigrations(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(before) < len(steps) {
		t.Fatalf("recorded %d migrations, want at least %d", len(before), len(steps))
	}
	stamp := func(name string) time.Time {
		var at time.Time
		if err := s.pool.QueryRow(ctx, `select applied_at from schema_migrations where name=$1`, name).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	firstAt := stamp(steps[0].Name)
	if _, err := s.pool.Exec(ctx, `update schema_migrations set sha256='stale', applied_at=now() - interval '1 day' where name=$1`, last); err != nil {
		t.Fatal(err)
	}
	staleAt := stamp(last)

	if err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	after, err := s.appliedMigrations(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if after[last] != before[last] {
		t.Errorf("%s hash = %q after re-run, want %q", last, after[last], before[last])
	}
	if !stamp(last).After(staleAt) {
		t.Errorf("%s was not re-applied", last)
	}
	if !stamp(steps[0].Name).Equal(firstAt) {
		t.Errorf("%s re-ran although its hash matched", steps[0].Name)
	}
}
