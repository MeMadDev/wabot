package bot

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"
)

// TestPostgresDedupLive exercises inbound dedup against a real Postgres
// (Supabase). Skipped unless DATABASE_URL is set.
//
//	DATABASE_URL=... go test -run TestPostgresDedup ./internal/bot/ -v
func TestPostgresDedupLive(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL to run the live Postgres dedup test")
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

	botID := "itest-bot"
	wamid := fmt.Sprintf("itest-wamid-%d", time.Now().UnixNano())
	// clean up whatever this test writes
	defer s.pool.Exec(ctx, `delete from messages where bot_id=$1`, botID)

	if !s.RecordInbound(botID, "itest-wa", "hello", wamid) {
		t.Error("first delivery should be recorded as new")
	}
	if s.RecordInbound(botID, "itest-wa", "hello", wamid) {
		t.Error("duplicate wamid must be skipped (the bug fix)")
	}

	s.RecordOutbound(botID, "itest-wa", "hi there")
	if got := len(s.History(botID, "itest-wa")); got != 2 {
		t.Errorf("history = %d, want 2 (1 in + 1 out, dup not stored)", got)
	}

	convos, err := s.Conversations(botID)
	if err != nil {
		t.Fatal(err)
	}
	if len(convos) != 1 || convos[0].Count != 2 {
		t.Errorf("conversations = %+v, want 1 thread with count 2", convos)
	}
}
