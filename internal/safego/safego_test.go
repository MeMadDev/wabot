package safego

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func bufLogger() (*slog.Logger, *bytes.Buffer, *sync.Mutex) {
	var buf bytes.Buffer
	var mu sync.Mutex
	h := slog.NewTextHandler(&lockedWriter{w: &buf, mu: &mu}, nil)
	return slog.New(h), &buf, &mu
}

type lockedWriter struct {
	w  *bytes.Buffer
	mu *sync.Mutex
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

// A panicking task must be logged and must NOT take the test binary (i.e. the
// server process) down; the group must still drain.
func TestGoRecoversPanicAndLogs(t *testing.T) {
	log, buf, mu := bufLogger()
	g := NewGroup(log, 0)
	g.Go("boom", func() { panic("nil map write") })

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := g.Wait(ctx); err != nil {
		t.Fatalf("Wait after a panicking task: %v", err)
	}
	mu.Lock()
	out := buf.String()
	mu.Unlock()
	for _, want := range []string{"background task panicked", "task=boom", "nil map write", "stack="} {
		if !strings.Contains(out, want) {
			t.Fatalf("log missing %q:\n%s", want, out)
		}
	}
}

func TestRecoverWithoutPanicIsSilent(t *testing.T) {
	log, buf, mu := bufLogger()
	func() {
		defer Recover(log, "ok")
	}()
	mu.Lock()
	defer mu.Unlock()
	if buf.Len() != 0 {
		t.Fatalf("expected no log output, got %q", buf.String())
	}
}

func TestRecoverNilLoggerDoesNotPanic(t *testing.T) {
	func() {
		defer Recover(nil, "nil-logger")
		panic("x")
	}()
}

// The cap must hold: with limit 3, never more than 3 tasks run at once, and all
// queued tasks still complete.
func TestGoRespectsConcurrencyLimit(t *testing.T) {
	const limit, tasks = 3, 20
	g := NewGroup(nil, limit)
	var running, peak, done atomic.Int32
	for i := 0; i < tasks; i++ {
		g.Go("work", func() {
			n := running.Add(1)
			for {
				p := peak.Load()
				if n <= p || peak.CompareAndSwap(p, n) {
					break
				}
			}
			time.Sleep(5 * time.Millisecond)
			running.Add(-1)
			done.Add(1)
		})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := g.Wait(ctx); err != nil {
		t.Fatal(err)
	}
	if got := peak.Load(); got > limit {
		t.Fatalf("peak concurrency %d exceeds limit %d", got, limit)
	}
	if got := done.Load(); got != tasks {
		t.Fatalf("completed %d of %d tasks", got, tasks)
	}
}

// A panicking task must release its slot, or a few bad messages would wedge the
// whole inbound queue.
func TestPanicReleasesSlot(t *testing.T) {
	g := NewGroup(nil, 1)
	g.Go("boom", func() { panic("first") })
	var ran atomic.Bool
	g.Go("next", func() { ran.Store(true) })
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := g.Wait(ctx); err != nil {
		t.Fatalf("queue wedged after a panic: %v", err)
	}
	if !ran.Load() {
		t.Fatal("task queued behind a panicking task never ran")
	}
}

// A panicking run must not end the loop: later runs still happen, and the loop
// stops when ctx is cancelled.
func TestEveryKeepsRunningAfterPanicAndStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var runs atomic.Int32
	finished := make(chan struct{})
	go func() {
		Every(ctx, nil, "tick", 5*time.Millisecond, func() {
			if runs.Add(1) == 1 {
				panic("first run fails")
			}
		})
		close(finished)
	}()
	deadline := time.After(2 * time.Second)
	for runs.Load() < 3 {
		select {
		case <-deadline:
			t.Fatalf("only %d runs; loop died after the panic", runs.Load())
		case <-time.After(time.Millisecond):
		}
	}
	cancel()
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("Every did not return after ctx was cancelled")
	}
}

func TestWaitHonoursDeadline(t *testing.T) {
	g := NewGroup(nil, 0)
	release := make(chan struct{})
	defer close(release)
	g.Go("slow", func() { <-release })
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := g.Wait(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Wait = %v, want DeadlineExceeded", err)
	}
}
