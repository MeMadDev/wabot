package obs

import (
	"context"
	"time"
)

const (
	// flushStreamTimeout bounds one log type's insert, retry included. Each type
	// gets its own, so a slow request-log flush never leaves outbound or AI rows
	// counted lost without being tried. A full flush takes at most 3× this.
	flushStreamTimeout = 5 * time.Second

	// maxSalvageFailStreak stops a row-by-row retry after this many rows fail in
	// a row: that is the database being down, not one bad row, and retrying the
	// rest one at a time would only spend the deadline.
	maxSalvageFailStreak = 5
)

// flushResult is what one stream's flush stored and lost.
type flushResult struct {
	rows     int
	lost     int
	batchErr error // why the batch insert failed (nil: it succeeded)
	lastErr  error // the last row error during the retry
}

// flushStream stores one log type's rows under its own deadline and records
// the outcome.
func flushStream[T any](w *Writer, stream string, rows []T, insert func(context.Context, []T) error) {
	ctx, cancel := context.WithTimeout(context.Background(), flushStreamTimeout)
	defer cancel()
	w.flushed(stream, insertOrSalvage(ctx, rows, insert))
}

// insertOrSalvage inserts rows as one batch. A batch insert is one transaction,
// so a single row Postgres rejects rolls back all of them; when the batch fails
// the rows are retried one at a time, so only the rows that fail are lost.
func insertOrSalvage[T any](ctx context.Context, rows []T, insert func(context.Context, []T) error) flushResult {
	res := flushResult{rows: len(rows)}
	if res.batchErr = insert(ctx, rows); res.batchErr == nil {
		return res
	}
	streak := 0
	for i := range rows {
		if ctx.Err() != nil || streak >= maxSalvageFailStreak {
			res.lost += len(rows) - i
			break
		}
		if err := insert(ctx, rows[i:i+1]); err != nil {
			res.lost++
			res.lastErr = err
			streak++
			continue
		}
		streak = 0
	}
	return res
}

// flushed records one flush outcome: lost rows are counted and logged, never
// dropped silently.
func (w *Writer) flushed(stream string, res flushResult) {
	if res.batchErr == nil {
		return
	}
	if res.lost == 0 {
		w.log.Warn("flush "+stream+": batch failed, every row stored one by one",
			"error", res.batchErr, "rows", res.rows)
		return
	}
	w.lost.Add(int64(res.lost))
	w.log.Error("flush "+stream+": rows lost",
		"error", res.batchErr, "row_error", res.lastErr, "rows", res.rows, "lost", res.lost)
}

// reportUnstored logs the running totals of rows dropped (buffer full) and
// lost (flush failed) when either changed since the last report, so at most
// one line a flush and none while nothing is lost. Run goroutine only.
func (w *Writer) reportUnstored() {
	dropped, lost := w.dropped.Load(), w.lost.Load()
	if dropped == w.reportedDropped && lost == w.reportedLost {
		return
	}
	w.reportedDropped, w.reportedLost = dropped, lost
	w.log.Warn("log rows not stored", "dropped_total", dropped, "lost_total", lost)
}

// Lost is how many log rows flushes have failed to store since start.
func (w *Writer) Lost() int64 { return w.lost.Load() }
