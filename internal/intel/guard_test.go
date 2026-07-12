package intel

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/llm"
)

// stubStore is an empty-business Store (zero agents ⇒ no agent LLM calls) that
// counts generations via SaveBrief — enough to drive the guard deterministically.
type stubStore struct{ saves atomic.Int32 }

func (s *stubStore) BusinessSnapshot(wsID string) (Snapshot, error)              { return Snapshot{}, nil }
func (s *stubStore) ListAgents() ([]Agent, error)                                { return nil, nil }
func (s *stubStore) AgentOverrides(wsID string) ([]Override, error)              { return nil, nil }
func (s *stubStore) CapabilityFeedback(wsID string) (map[string]Feedback, error) { return nil, nil }
func (s *stubStore) ComputeOutcomes(wsID string) error                           { return nil }
func (s *stubStore) RecentRecommendationHistory(wsID string, limit int) ([]RecHistory, error) {
	return nil, nil
}
func (s *stubStore) RecentDismissals(wsID string, since time.Time) (map[string]int, error) {
	return nil, nil
}
func (s *stubStore) SaveBrief(b *Brief) error { s.saves.Add(1); return nil }

// stubLLM returns a canned summary; a non-nil block channel holds Generate open so
// tests can overlap two guarded calls on one in-flight generation.
type stubLLM struct{ block chan struct{} }

func (l stubLLM) Generate(ctx context.Context, system string, h []llm.Message, user string) (string, int, error) {
	if l.block != nil {
		<-l.block
	}
	return "all good", 0, nil
}

func (l stubLLM) GenerateJSON(ctx context.Context, system string, h []llm.Message, user string) (string, int, error) {
	return `{"findings":[]}`, 0, nil
}

func TestGenerateBriefGuardedThrottle(t *testing.T) {
	store := &stubStore{}
	e := New(store, Models{Fast: stubLLM{}})
	clock := time.Date(2026, 7, 8, 10, 0, 0, 0, time.UTC)
	e.now = func() time.Time { return clock }
	ctx := context.Background()

	if _, err := e.GenerateBriefGuarded(ctx, "ws1"); err != nil {
		t.Fatalf("first generation: %v", err)
	}
	if _, err := e.GenerateBriefGuarded(ctx, "ws1"); !errors.Is(err, ErrThrottled) {
		t.Fatalf("immediate second generation: err=%v, want ErrThrottled", err)
	}
	// The throttle is PER WORKSPACE — another workspace generates freely.
	if _, err := e.GenerateBriefGuarded(ctx, "ws2"); err != nil {
		t.Fatalf("other workspace should not be throttled: %v", err)
	}
	clock = clock.Add(59 * time.Second)
	if _, err := e.GenerateBriefGuarded(ctx, "ws1"); !errors.Is(err, ErrThrottled) {
		t.Fatalf("59s later: err=%v, want ErrThrottled", err)
	}
	clock = clock.Add(2 * time.Second) // 61s since the last success
	if _, err := e.GenerateBriefGuarded(ctx, "ws1"); err != nil {
		t.Fatalf("after the throttle window: %v", err)
	}
	if n := store.saves.Load(); n != 3 {
		t.Fatalf("generations = %d, want 3 (ws1 ×2 + ws2 ×1)", n)
	}
}

// TestDraftMessageGuardedThrottle proves the sibling per-workspace throttle on the
// on-demand message drafts: back-to-back drafts for one workspace collapse to a single
// LLM call (the second is ErrThrottled), a different workspace drafts freely, and the
// throttle releases after draftThrottle. Offline (stub model, injected clock).
func TestDraftMessageGuardedThrottle(t *testing.T) {
	e := New(&stubStore{}, Models{Fast: stubLLM{}})
	clock := time.Date(2026, 7, 8, 10, 0, 0, 0, time.UTC)
	e.now = func() time.Time { return clock }
	ctx := context.Background()

	if _, err := e.DraftMessageGuarded(ctx, "ws1", "winback_whatsapp", "Biz", "grow"); err != nil {
		t.Fatalf("first draft: %v", err)
	}
	if _, err := e.DraftMessageGuarded(ctx, "ws1", "winback_whatsapp", "Biz", "grow"); !errors.Is(err, ErrThrottled) {
		t.Fatalf("immediate second draft: err=%v, want ErrThrottled", err)
	}
	// Per WORKSPACE — a different workspace is not throttled by ws1's draft.
	if _, err := e.DraftMessageGuarded(ctx, "ws2", "winback_whatsapp", "Biz", "grow"); err != nil {
		t.Fatalf("other workspace should not be throttled: %v", err)
	}
	// And it is INDEPENDENT of the brief throttle (a draft never arms brief regen).
	clock = clock.Add(draftThrottle + time.Second)
	if _, err := e.DraftMessageGuarded(ctx, "ws1", "winback_whatsapp", "Biz", "grow"); err != nil {
		t.Fatalf("after the throttle window: %v", err)
	}
}

func TestGenerateBriefGuardedSingleflight(t *testing.T) {
	store := &stubStore{}
	gate := make(chan struct{})
	e := New(store, Models{Fast: stubLLM{block: gate}})
	ctx := context.Background()

	var wg sync.WaitGroup
	briefs := make([]*Brief, 2)
	errs := make([]error, 2)
	run := func(i int) { defer wg.Done(); briefs[i], errs[i] = e.GenerateBriefGuarded(ctx, "ws1") }

	wg.Add(1)
	go run(0)
	// Wait until the leader has registered its flight (held open by the gate).
	deadline := time.Now().Add(2 * time.Second)
	for {
		e.mu.Lock()
		n := len(e.inflight)
		e.mu.Unlock()
		if n == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("leader never registered its flight")
		}
		time.Sleep(time.Millisecond)
	}
	wg.Add(1)
	go run(1)
	time.Sleep(20 * time.Millisecond) // let the follower join the flight
	close(gate)                       // release the leader
	wg.Wait()

	if n := store.saves.Load(); n != 1 {
		t.Fatalf("singleflight failed: %d generations for two concurrent callers", n)
	}
	for i := range errs {
		if errs[i] != nil || briefs[i] == nil {
			t.Fatalf("caller %d: brief=%v err=%v", i, briefs[i], errs[i])
		}
	}
	if briefs[0] != briefs[1] {
		t.Error("both callers should share the leader's brief")
	}
}

func TestBriefStaleISTBoundary(t *testing.T) {
	e := New(&stubStore{}, Models{Fast: stubLLM{}})
	// "now" = 2026-07-08 10:00 IST.
	e.now = func() time.Time { return time.Date(2026, 7, 8, 10, 0, 0, 0, istZone) }

	// Generated 01:00 IST today = 2026-07-07 19:30 UTC: a DIFFERENT UTC day but
	// the SAME IST day ⇒ fresh (the boundary is Asia/Kolkata, not UTC).
	if e.BriefStale(time.Date(2026, 7, 7, 19, 30, 0, 0, time.UTC)) {
		t.Error("same IST calendar day must be fresh even across the UTC boundary")
	}
	// Generated 23:59 IST yesterday ⇒ stale this morning.
	if !e.BriefStale(time.Date(2026, 7, 7, 23, 59, 0, 0, istZone)) {
		t.Error("a brief from the previous IST day must be stale")
	}
	// Generated moments ago ⇒ fresh.
	if e.BriefStale(time.Date(2026, 7, 8, 9, 0, 0, 0, istZone)) {
		t.Error("a brief from earlier today must be fresh")
	}
}
