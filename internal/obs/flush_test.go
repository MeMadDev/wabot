package obs

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"
)

var errRejected = errors.New("invalid byte sequence")

// rejectStore behaves like the pgx batch: a call holding any rejected row fails
// as a whole (one implicit transaction); it keeps every row it stored.
type rejectStore struct {
	reject func(path string) bool
	stored chan []RequestLog
}

func (s *rejectStore) InsertRequestLogs(_ context.Context, rows []RequestLog) error {
	for _, r := range rows {
		if s.reject(r.Path) {
			return errRejected
		}
	}
	s.stored <- append([]RequestLog(nil), rows...)
	return nil
}
func (s *rejectStore) InsertOutboundLogs(context.Context, []OutboundLog) error { return nil }
func (s *rejectStore) InsertAICallLogs(context.Context, []AICallLog) error     { return nil }

func TestInsertOrSalvageKeepsGoodRows(t *testing.T) {
	rows := []string{"/a", "/bad", "/b", "/c"}
	var stored []string
	insert := func(_ context.Context, b []string) error {
		for _, r := range b {
			if r == "/bad" {
				return errRejected
			}
		}
		stored = append(stored, b...)
		return nil
	}
	res := insertOrSalvage(context.Background(), rows, insert)
	if res.lost != 1 || res.batchErr == nil || !errors.Is(res.lastErr, errRejected) {
		t.Fatalf("result = %+v, want 1 lost after a failed batch", res)
	}
	if strings.Join(stored, ",") != "/a,/b,/c" {
		t.Fatalf("stored = %v, want every good row", stored)
	}
}

func TestInsertOrSalvageBatchOK(t *testing.T) {
	calls := 0
	res := insertOrSalvage(context.Background(), []int{1, 2, 3}, func(context.Context, []int) error { calls++; return nil })
	if res.lost != 0 || res.batchErr != nil || calls != 1 {
		t.Fatalf("result = %+v after %d calls, want one batch call", res, calls)
	}
}

// A database that is down fails every row: the retry stops after the streak
// limit and counts the rest lost instead of trying each row.
func TestInsertOrSalvageStopsWhenDatabaseDown(t *testing.T) {
	calls := 0
	rows := make([]int, 200)
	res := insertOrSalvage(context.Background(), rows, func(context.Context, []int) error { calls++; return errRejected })
	if res.lost != len(rows) {
		t.Fatalf("lost = %d, want all %d", res.lost, len(rows))
	}
	if calls != 1+maxSalvageFailStreak {
		t.Fatalf("calls = %d, want the batch plus %d rows", calls, maxSalvageFailStreak)
	}
}

func TestInsertOrSalvageStopsAtDeadline(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	res := insertOrSalvage(ctx, make([]int, 10), func(context.Context, []int) error {
		calls++
		cancel()
		return context.Canceled
	})
	if res.lost != 10 || calls != 1 {
		t.Fatalf("lost = %d after %d calls, want 10 lost and no row retries", res.lost, calls)
	}
}

// Operator journey: one unstorable request log row no longer drops the batch.
// The Writer stores its neighbours and counts the lost row.
func TestWriterSalvagesBatchAndCountsLost(t *testing.T) {
	store := &rejectStore{
		reject: func(p string) bool { return p == "/bad" },
		stored: make(chan []RequestLog, 16),
	}
	w := NewWriter(store, slog.New(slog.NewTextHandler(io.Discard, nil)), 8)
	w.WriteRequest(RequestLog{Path: "/a"})
	w.WriteRequest(RequestLog{Path: "/bad"})
	w.WriteRequest(RequestLog{Path: "/b"})

	var got []string
	deadline := time.After(3 * time.Second)
	for len(got) < 2 {
		select {
		case rows := <-store.stored:
			for _, r := range rows {
				got = append(got, r.Path)
			}
		case <-deadline:
			t.Fatalf("stored %v, want /a and /b", got)
		}
	}
	if strings.Join(got, ",") != "/a,/b" {
		t.Fatalf("stored = %v", got)
	}
	for w.Lost() != 1 {
		select {
		case <-deadline:
			t.Fatalf("Lost() = %d, want 1", w.Lost())
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// Bad rows scattered among good ones (every other row) never add up to a
// failure streak: every good row is stored.
func TestInsertOrSalvageScatteredBadRows(t *testing.T) {
	rows := make([]int, 14)
	for i := range rows {
		rows[i] = i
	}
	var stored []int
	res := insertOrSalvage(context.Background(), rows, func(_ context.Context, b []int) error {
		for _, r := range b {
			if r%2 == 1 {
				return errRejected
			}
		}
		stored = append(stored, b...)
		return nil
	})
	if res.lost != 7 || len(stored) != 7 {
		t.Fatalf("lost %d, stored %v; want the 7 odd rows lost and all 7 even rows stored", res.lost, stored)
	}
	for i, r := range stored {
		if r != 2*i {
			t.Fatalf("stored = %v, want every even row", stored)
		}
	}
}

// hangStore's request insert hangs until its deadline; outbound rows go in
// while their own deadline is alive.
type hangStore struct{ outs chan []OutboundLog }

func (hangStore) InsertRequestLogs(ctx context.Context, _ []RequestLog) error {
	<-ctx.Done()
	return ctx.Err()
}
func (s hangStore) InsertOutboundLogs(ctx context.Context, r []OutboundLog) error {
	if err := ctx.Err(); err != nil {
		return err // like pgx: an expired deadline fails the insert
	}
	s.outs <- r
	return nil
}
func (hangStore) InsertAICallLogs(context.Context, []AICallLog) error { return nil }

// A request-log insert that spends its whole deadline does not leave the
// outbound rows of the same flush counted lost untried.
func TestFlushStreamsHaveOwnDeadline(t *testing.T) {
	store := hangStore{outs: make(chan []OutboundLog, 4)}
	w := NewWriter(store, slog.New(slog.NewTextHandler(io.Discard, nil)), 8)
	w.WriteRequest(RequestLog{Path: "/slow"})
	w.WriteOutbound(OutboundLog{Path: "/graph"})
	select {
	case rows := <-store.outs:
		if len(rows) != 1 || rows[0].Path != "/graph" {
			t.Fatalf("outbound rows = %+v", rows)
		}
	case <-time.After(flushStreamTimeout + 4*time.Second):
		t.Fatal("outbound rows were never inserted")
	}
	if got := w.Lost(); got != 1 {
		t.Fatalf("Lost() = %d, want only the hung request row", got)
	}
}

// The dropped and lost totals are logged when they change, and only then.
func TestReportUnstoredOnlyOnChange(t *testing.T) {
	var buf bytes.Buffer
	w := &Writer{log: slog.New(slog.NewTextHandler(&buf, nil))}
	lines := func() int { return strings.Count(buf.String(), "log rows not stored") }
	w.reportUnstored()
	if lines() != 0 {
		t.Fatal("logged with nothing dropped or lost")
	}
	w.dropped.Add(3)
	w.reportUnstored()
	w.reportUnstored()
	if lines() != 1 || !strings.Contains(buf.String(), "dropped_total=3 lost_total=0") {
		t.Fatalf("after a drop: %q", buf.String())
	}
	w.lost.Add(2)
	w.reportUnstored()
	if lines() != 2 || !strings.Contains(buf.String(), "dropped_total=3 lost_total=2") {
		t.Fatalf("after a loss: %q", buf.String())
	}
}
