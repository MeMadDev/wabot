package main

import (
	"context"
	"fmt"
	"io"
	"sort"

	"github.com/jackc/pgx/v5"
)

// plan is an ordered list of insert statements, each tagged with its table and
// mode for the report. A dry run only counts it; --apply sends it as one batch
// inside the seeding transaction (one round trip per phase, not one per row).
type plan struct {
	batch *pgx.Batch
	tags  []string // "table|mode" per queued statement
}

func newPlan() *plan { return &plan{batch: &pgx.Batch{}} }

func (p *plan) add(table, mode, sql string, args ...any) {
	p.batch.Queue(sql, args...)
	p.tags = append(p.tags, table+"|"+modeLabel(mode))
}

// tally counts rows per "table|mode".
type tally map[string]int

func (t tally) addAll(o tally) {
	for k, v := range o {
		t[k] += v
	}
}

// planned counts the statements of p (one row each).
func (p *plan) planned() tally {
	out := tally{}
	for _, k := range p.tags {
		out[k]++
	}
	return out
}

// send runs p in tx and returns how many rows each "table|mode" really inserted
// (0 for a row that already existed: ON CONFLICT DO NOTHING).
func (p *plan) send(ctx context.Context, tx pgx.Tx) (tally, error) {
	out := tally{}
	if len(p.tags) == 0 {
		return out, nil
	}
	br := tx.SendBatch(ctx, p.batch)
	for _, k := range p.tags {
		tag, err := br.Exec()
		if err != nil {
			_ = br.Close()
			return nil, fmt.Errorf("insert %s: %w", k, err)
		}
		out[k] += int(tag.RowsAffected())
	}
	return out, br.Close()
}

// print writes t sorted by key as "table (mode): n".
func (t tally) print(w io.Writer, title string) {
	keys := make([]string, 0, len(t))
	for k := range t {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	fmt.Fprintln(w, title)
	for _, k := range keys {
		fmt.Fprintf(w, "  %-34s %6d\n", k, t[k])
	}
}
