package bot

import (
	"context"
	"strings"
	"testing"

	"github.com/memaddev/wabot/migrations"
)

// Migration 0070 backfills failed_count and skipped_count with the rule the send
// path recomputes them by, so an old campaign's numbers do not move on its next
// send, and re-running the file writes the same values.
func TestMigration0070BackfillMatchesRecomputeDB(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	wsID, _ := knowledgeWorkspace(t, s, "campaign-counts")

	var file string
	steps, err := migrations.All()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range steps {
		if strings.HasPrefix(f.Name, "0070_") {
			file = f.SQL
		}
	}
	if file == "" {
		t.Fatal("migrations/0070_*.sql not embedded")
	}

	// An old campaign, counted the old way (failed = rows): X refused twice by
	// Meta, Y refused then reached, Z skipped, W sent.
	var campID string
	if err := s.pool.QueryRow(ctx,
		`insert into marketing_campaigns (workspace_id, name, status, failed_count, skipped_count)
		 values ($1, 'old', 'done', 3, 0) returning id::text`, wsID).Scan(&campID); err != nil {
		t.Fatal(err)
	}
	for _, r := range [][2]string{{"91X", "failed"}, {"91X", "failed"}, {"91Y", "failed"}, {"91Y", "sent"}, {"91Z", "skipped"}, {"91W", "sent"}} {
		if _, err := s.pool.Exec(ctx,
			`insert into marketing_campaign_sends (campaign_id, workspace_id, phone, status) values ($1,$2,$3,$4)`,
			campID, wsID, r[0], r[1]); err != nil {
			t.Fatal(err)
		}
	}
	counts := func() [2]int {
		t.Helper()
		var c [2]int
		if err := s.pool.QueryRow(ctx, `select failed_count, skipped_count from marketing_campaigns where id=$1`, campID).
			Scan(&c[0], &c[1]); err != nil {
			t.Fatal(err)
		}
		return c
	}
	apply := func() [2]int {
		t.Helper()
		tx, err := s.pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, file); err != nil {
			_ = tx.Rollback(ctx)
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		return counts()
	}

	first, second := apply(), apply()
	if first != [2]int{1, 1} || second != first {
		t.Fatalf("failed/skipped after 0070 = %v then %v, want [1 1] twice", first, second)
	}
	if err := s.recomputeCampaignCounters(campID); err != nil {
		t.Fatal(err)
	}
	if got := counts(); got != first {
		t.Fatalf("recompute = %v, backfill = %v", got, first)
	}
}
