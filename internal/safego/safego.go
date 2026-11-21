// Package safego runs detached background work safely.
//
// Go terminates the WHOLE process when a goroutine panics and nothing recovers
// it. net/http and chi's Recoverer only protect request goroutines, so every
// detached task (inbound WhatsApp processing, order notifications, broadcasts,
// imports) must recover itself or one bad message takes the bot down for every
// tenant. Group adds two production needs on top: an optional concurrency cap
// (a burst queues instead of fanning out unbounded LLM/DB work) and Wait, which
// lets a graceful shutdown finish in-flight tasks before the process exits.
package safego

import (
	"context"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"
)

// Recover logs a panic instead of letting it crash the process. It must be
// deferred directly: `defer safego.Recover(log, "task")`.
func Recover(log *slog.Logger, name string) {
	if v := recover(); v != nil {
		if log == nil {
			log = slog.Default()
		}
		log.Error("background task panicked", "task", name, "panic", fmt.Sprint(v), "stack", string(debug.Stack()))
	}
}

// Every runs fn immediately and then every interval until ctx is done. Each run
// recovers its own panic, so one bad run (e.g. a malformed row) can't silently
// stop a periodic job such as subscription lapses for the rest of the process.
// Blocks; call it on its own goroutine.
func Every(ctx context.Context, log *slog.Logger, name string, interval time.Duration, fn func()) {
	run := func() {
		defer Recover(log, name)
		fn()
	}
	run()
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			run()
		}
	}
}

// Group tracks detached tasks. The zero value is not usable; use NewGroup.
type Group struct {
	log *slog.Logger
	wg  sync.WaitGroup
	sem chan struct{} // nil => unbounded
}

// NewGroup returns a Group. limit > 0 caps how many tasks run at once; queued
// tasks wait for a free slot. limit <= 0 means unbounded.
func NewGroup(log *slog.Logger, limit int) *Group {
	if log == nil {
		log = slog.Default()
	}
	g := &Group{log: log}
	if limit > 0 {
		g.sem = make(chan struct{}, limit)
	}
	return g
}

// Go runs fn on its own goroutine, recovering any panic. With a limit, fn starts
// only once a slot is free, so callers that create a timeout context should do it
// inside fn (the deadline then covers the work, not the time spent queued).
func (g *Group) Go(name string, fn func()) {
	g.wg.Add(1)
	go func() {
		defer g.wg.Done()
		if g.sem != nil {
			g.sem <- struct{}{}
			defer func() { <-g.sem }()
		}
		defer Recover(g.log, name)
		fn()
	}()
}

// Wait blocks until every started task has finished, or ctx is done (returning
// ctx.Err()). Tasks still running when ctx expires are abandoned, not killed.
func (g *Group) Wait(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		g.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
