// Package activation records the onboarding "activation ladder" — the funnel of
// milestones a new merchant crosses on the way to their first order (WEBSITE_V4
// S7, docs/plans/WEBSITE_V4_S7_ONBOARDING_SPEC.md). Events fire SERVER-SIDE at
// the real state transition (never from a client flag), so the funnel can't be
// spoofed. Each milestone is once-only per workspace, enforced by the store's
// unique (workspace_id, event) index; emitting again is a harmless no-op.
//
// Like internal/importer and internal/reputation, this is a LEAF package: it
// depends on nothing in internal/bot. Persistence plugs in via the Store
// interface, implemented by bot.PostgresStore (internal/bot/activation_store.go).
package activation

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/memaddev/wabot/internal/safego"
)

// The five S7 milestones (the ladder order). These names are the LOCKED contract
// the frontend + the onboarding spec key off — do not rename without updating both.
const (
	Signup         = "signup"          // a workspace is created
	DraftGenerated = "draft_generated" // a website draft first exists (AI generate OR first scratch save)
	Published      = "published"       // the storefront is published
	FirstEdit      = "first_edit"      // the first edit of an already-existing draft
	FirstOrder     = "first_order"     // the first real customer order
)

// Order is the ladder order — the read endpoint returns all five keys in it so
// the frontend renders the checklist deterministically.
var Order = []string{Signup, DraftGenerated, Published, FirstEdit, FirstOrder}

// Celebrated milestones trigger the frontend's confetti (spec: publish + first
// order). Celebrations() returns those that fired but haven't been acked yet.
var Celebrated = map[string]bool{Published: true, FirstOrder: true}

// known guards against typos / stray event names reaching the table.
var known = func() map[string]bool {
	m := make(map[string]bool, len(Order))
	for _, e := range Order {
		m[e] = true
	}
	return m
}()

// Valid reports whether name is one of the five known milestones.
func Valid(name string) bool { return known[name] }

// Event is one recorded milestone (the API shape the frontend reads).
type Event struct {
	Event string    `json:"event"`
	At    time.Time `json:"at"`
	Acked bool      `json:"acked"`
}

// Store is the persistence surface. RecordActivation MUST be idempotent on
// (workspace_id, event) — the first write wins, later ones are no-ops (so a
// once-only milestone can't double-fire and celebration meta is preserved).
type Store interface {
	RecordActivation(ctx context.Context, workspaceID, event string) error
	ListActivation(ctx context.Context, workspaceID string) ([]Event, error)
	AckActivation(ctx context.Context, workspaceID, event string) error
}

// Emitter is the fire-and-forget façade the API uses. Emit never blocks the
// request and never fails it: the DB write runs in a goroutine, and an in-process
// "already emitted" set means the frequent callers (autosave) don't hammer the DB
// after the first hit. A crash/restart simply re-does at most one no-op write per
// milestone.
type Emitter struct {
	store Store
	log   *slog.Logger
	mu    sync.Mutex
	seen  map[string]bool
}

// NewEmitter builds an Emitter. A nil store yields a no-op emitter (file/dev mode)
// — every method is safe on a nil *Emitter too.
func NewEmitter(store Store, log *slog.Logger) *Emitter {
	if store == nil {
		return nil
	}
	return &Emitter{store: store, log: log, seen: map[string]bool{}}
}

// Emit records milestone `event` for the workspace, once, in the background.
func (e *Emitter) Emit(workspaceID, event string) {
	if e == nil || workspaceID == "" || !Valid(event) {
		return
	}
	key := workspaceID + "|" + event
	e.mu.Lock()
	if e.seen[key] {
		e.mu.Unlock()
		return
	}
	e.seen[key] = true
	e.mu.Unlock()

	go func() {
		defer safego.Recover(e.log, "activation event")
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := e.store.RecordActivation(ctx, workspaceID, event); err != nil {
			// Let a later call retry (the DB is the source of truth, not the cache).
			e.mu.Lock()
			delete(e.seen, key)
			e.mu.Unlock()
			if e.log != nil {
				e.log.Warn("activation: record failed", "workspace", workspaceID, "event", event, "error", err)
			}
		}
	}()
}

// Has reports whether `event` has been emitted for the workspace IN THIS PROCESS
// — the cheap signal the website handler uses to tell an initial draft creation
// (draft_generated) from a later edit (first_edit) without an extra DB read. Best
// effort by design: after a restart it self-heals on the next save.
func (e *Emitter) Has(workspaceID, event string) bool {
	if e == nil {
		return false
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.seen[workspaceID+"|"+event]
}

// List returns the milestones recorded for the workspace (for the checklist).
func (e *Emitter) List(ctx context.Context, workspaceID string) ([]Event, error) {
	if e == nil {
		return nil, nil
	}
	return e.store.ListActivation(ctx, workspaceID)
}

// Celebrations returns the celebration milestones fired but not yet acked (for
// the frontend's one-time confetti).
func (e *Emitter) Celebrations(ctx context.Context, workspaceID string) ([]string, error) {
	if e == nil {
		return nil, nil
	}
	evs, err := e.store.ListActivation(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, ev := range evs {
		if !ev.Acked && Celebrated[ev.Event] {
			out = append(out, ev.Event)
		}
	}
	return out, nil
}

// Ack clears a celebration so it won't fire again.
func (e *Emitter) Ack(ctx context.Context, workspaceID, event string) error {
	if e == nil || !Valid(event) {
		return nil
	}
	return e.store.AckActivation(ctx, workspaceID, event)
}
