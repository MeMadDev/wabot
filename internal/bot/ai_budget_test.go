package bot

import (
	"context"
	"os"
	"sync"
	"sync/atomic"
	"testing"
)

// The daily AI budget never lets more than `limit` calls through, even when they
// arrive at the same instant (the reserve is one atomic statement).
func TestReserveAICallLive(t *testing.T) {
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
	var wsID string
	if err := s.pool.QueryRow(ctx, `insert into workspaces (owner_id, name) values (gen_random_uuid(), 'itest-ai') returning id`).Scan(&wsID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = s.pool.Exec(ctx, `delete from workspaces where id=$1`, wsID) })

	const limit = 5
	var allowed atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ok, err := s.ReserveAICall(wsID, AITestChat, limit); err == nil && ok {
				allowed.Add(1)
			}
		}()
	}
	wg.Wait()
	if got := allowed.Load(); got != limit {
		t.Fatalf("allowed %d concurrent calls, want exactly %d", got, limit)
	}
	// Budgets are per feature.
	if ok, _ := s.ReserveAICall(wsID, AIGenerateBot, limit); !ok {
		t.Fatal("a different feature has its own budget")
	}
}

func TestAIDailyLimit(t *testing.T) {
	if AIDailyLimit(AITestChat, false) >= AIDailyLimit(AITestChat, true) {
		t.Fatal("live workspaces should get more Test chat room than unpaid ones")
	}
	if AIDailyLimit("unknown", false) <= 0 {
		t.Fatal("unknown features still get a positive default")
	}
}
