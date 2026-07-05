package activation

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"
)

// memStore is an in-memory activation.Store for offline tests, enforcing the same
// once-only (workspace, event) guarantee the SQL unique index gives.
type memStore struct {
	mu      sync.Mutex
	records map[string]*Event // "ws|event" → row
	writes  int               // total RecordActivation calls that reached the store
}

func newMemStore() *memStore { return &memStore{records: map[string]*Event{}} }

func (m *memStore) RecordActivation(_ context.Context, ws, event string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.writes++
	key := ws + "|" + event
	if _, ok := m.records[key]; !ok { // first write wins (ON CONFLICT DO NOTHING)
		m.records[key] = &Event{Event: event, At: time.Now()}
	}
	return nil
}

func (m *memStore) ListActivation(_ context.Context, ws string) ([]Event, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Event
	for key, e := range m.records {
		if key[:len(ws)+1] == ws+"|" {
			out = append(out, *e)
		}
	}
	return out, nil
}

func (m *memStore) AckActivation(_ context.Context, ws, event string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e, ok := m.records[ws+"|"+event]; ok {
		e.Acked = true
	}
	return nil
}

func (m *memStore) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.records)
}

func discardLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// drain waits for the emitter's async writes to reach the store.
func drain(m *memStore, want int) {
	for i := 0; i < 200; i++ {
		if m.count() >= want {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// Emit is once-only and non-blocking: repeated emits (as autosave would do) touch
// the store's dedup once, and Has reflects the in-process state.
func TestEmitDedup(t *testing.T) {
	m := newMemStore()
	e := NewEmitter(m, discardLogger())

	for i := 0; i < 5; i++ {
		e.Emit("ws1", DraftGenerated)
	}
	drain(m, 1)
	if m.count() != 1 {
		t.Fatalf("recorded %d rows, want 1 (deduped)", m.count())
	}
	if !e.Has("ws1", DraftGenerated) {
		t.Error("Has should report an emitted event")
	}
	if e.Has("ws1", Published) || e.Has("ws2", DraftGenerated) {
		t.Error("Has must be per (workspace,event)")
	}
}

// Unknown event names and empty workspaces are dropped (funnel hygiene).
func TestEmitValidation(t *testing.T) {
	m := newMemStore()
	e := NewEmitter(m, discardLogger())
	e.Emit("ws1", "bogus_event")
	e.Emit("", Signup)
	time.Sleep(10 * time.Millisecond)
	if m.count() != 0 {
		t.Fatalf("invalid emits recorded %d rows, want 0", m.count())
	}
	if Valid("bogus_event") || !Valid(Signup) {
		t.Error("Valid() disagrees with the known set")
	}
}

// Celebrations returns only the celebrated milestones that haven't been acked.
func TestCelebrations(t *testing.T) {
	m := newMemStore()
	e := NewEmitter(m, discardLogger())
	ctx := context.Background()

	e.Emit("ws1", Signup)     // not celebrated
	e.Emit("ws1", Published)  // celebrated
	e.Emit("ws1", FirstOrder) // celebrated
	drain(m, 3)

	cel, err := e.Celebrations(ctx, "ws1")
	if err != nil {
		t.Fatal(err)
	}
	if len(cel) != 2 {
		t.Fatalf("celebrations = %v, want published + first_order", cel)
	}
	if err := e.Ack(ctx, "ws1", Published); err != nil {
		t.Fatal(err)
	}
	cel, _ = e.Celebrations(ctx, "ws1")
	if len(cel) != 1 || cel[0] != FirstOrder {
		t.Fatalf("after ack, celebrations = %v, want [first_order]", cel)
	}
}

// A nil emitter (file/dev mode) is safe on every method.
func TestNilEmitterSafe(t *testing.T) {
	var e *Emitter
	e.Emit("ws1", Signup)
	if e.Has("ws1", Signup) {
		t.Error("nil emitter Has should be false")
	}
	if _, err := e.List(context.Background(), "ws1"); err != nil {
		t.Errorf("nil List err: %v", err)
	}
	if _, err := e.Celebrations(context.Background(), "ws1"); err != nil {
		t.Errorf("nil Celebrations err: %v", err)
	}
	if err := e.Ack(context.Background(), "ws1", Signup); err != nil {
		t.Errorf("nil Ack err: %v", err)
	}
	if NewEmitter(nil, discardLogger()) != nil {
		t.Error("NewEmitter(nil,…) should be a nil emitter")
	}
}
