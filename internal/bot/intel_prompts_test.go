package bot

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/memaddev/wabot/migrations"
)

// retentionV1Prompt is the EXACT v1 skill_prompt seeded by 0012 — the literal the
// 0020 reseed matches on. Kept here only to drive the reseed test.
const retentionV1Prompt = `You are a customer-retention specialist for an Indian small business. From the business data, find specific lapsing or at-risk customers and repeat-purchase opportunities. Prefer concrete, named targets (a segment or specific customers) and recommend a real action the platform can take (e.g. a win-back message). Be precise and revenue-focused.`

// TestIntelPromptReseed0020 verifies the 0020 seed-update migration: it rewrites a row
// still holding the v1 literal, leaves an admin-edited row alone, and is idempotent
// (running twice is a no-op after the first). The whole test runs inside a transaction
// that ROLLS BACK, so it never persists any change to the shared global roster.
//
//	DATABASE_URL=… go test -run TestIntelPromptReseed0020 ./internal/bot/ -v
func TestIntelPromptReseed0020(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL to run the prompt-reseed migration test")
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

	// Pull the exact 0020 body so we exercise the real migration SQL.
	var reseed string
	steps, err := migrations.All()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range steps {
		if m.Name == "0020_intel_prompts_v2.sql" {
			reseed = m.SQL
		}
	}
	if reseed == "" {
		t.Fatal("0020_intel_prompts_v2.sql not found in embedded migrations")
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) // never persist — this mutates the shared global roster

	const adminEdited = "ADMIN EDITED — do not overwrite me"
	if _, err := tx.Exec(ctx, `update intel_agents set skill_prompt=$1 where slug='retention'`, retentionV1Prompt); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `update intel_agents set skill_prompt=$1 where slug='sales'`, adminEdited); err != nil {
		t.Fatal(err)
	}

	// First reseed: retention (v1 literal) becomes v2; sales (admin-edited) is untouched.
	if _, err := tx.Exec(ctx, reseed); err != nil {
		t.Fatalf("first reseed: %v", err)
	}
	retentionV2 := promptOf(ctx, t, tx, "retention")
	if retentionV2 == retentionV1Prompt {
		t.Fatal("reseed did not rewrite the v1 retention prompt")
	}
	if retentionV2 == "" {
		t.Fatal("reseed left retention empty")
	}
	if got := promptOf(ctx, t, tx, "sales"); got != adminEdited {
		t.Errorf("admin-edited sales prompt was overwritten: %q", got)
	}

	// Second reseed: idempotent — retention (now v2) no longer matches the v1 WHERE.
	if _, err := tx.Exec(ctx, reseed); err != nil {
		t.Fatalf("second reseed: %v", err)
	}
	if got := promptOf(ctx, t, tx, "retention"); got != retentionV2 {
		t.Errorf("reseed is not idempotent: retention changed on the second run\n was: %q\nnow: %q", retentionV2, got)
	}
	if got := promptOf(ctx, t, tx, "sales"); got != adminEdited {
		t.Errorf("second reseed touched the admin-edited row: %q", got)
	}
}

// promptOf reads one agent's skill_prompt within the given tx.
func promptOf(ctx context.Context, t *testing.T, tx pgx.Tx, slug string) string {
	t.Helper()
	var p string
	if err := tx.QueryRow(ctx, `select skill_prompt from intel_agents where slug=$1`, slug).Scan(&p); err != nil {
		t.Fatal(err)
	}
	return p
}
