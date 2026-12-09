package bot

import (
	"cmp"
	"context"
	"time"

	"github.com/memaddev/wabot/internal/petshop"
	"github.com/memaddev/wabot/internal/scheduler"
)

// Counter-bill receipts (scheduled_messages kind petshop.ReceiptKind): loading
// a bill's receipt row, the Today summary and the daily-cap counts.

// attachReceipts loads each bill's latest receipt row in one query.
func (s *PostgresStore) attachReceipts(ctx context.Context, wsID string, bills []*CounterBill) error {
	if len(bills) == 0 {
		return nil
	}
	byKey := make(map[string]*CounterBill, len(bills))
	keys := make([]string, 0, len(bills))
	for _, b := range bills {
		k := petshop.ReceiptDedupeKey(b.Order.ID)
		byKey[k] = b
		keys = append(keys, k)
	}
	rows, err := s.pool.Query(ctx, `
		select distinct on (dedupe_key) `+schedColumns+` from scheduled_messages
		 where workspace_id=$1 and dedupe_key = any($2)
		 order by dedupe_key, created_at desc`, wsID, keys)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		m, err := scanSched(rows)
		if err != nil {
			return err
		}
		if b := byKey[m.DedupeKey]; b != nil {
			b.Receipt = &m
		}
	}
	return rows.Err()
}

// CounterDay is the counter's summary since a moment (the Today screen). Every
// live bill lands in exactly one of ReceiptsSent, ReceiptsOnWay, ReceiptsFailed
// or ReceiptsNotNeeded, so they add up to Bills.
type CounterDay struct {
	Bills             int
	TotalPaise        int64
	ReceiptsSent      int
	ReceiptsOnWay     int            // queued or sending — will go out without anyone acting
	ReceiptsFailed    int            // live bills whose receipt is not on its way (petshop.ReceiptOnItsWay)
	NotOut            map[string]int // ReceiptsFailed by reason: the skip / worker code, else the receipt state
	ReceiptsNotNeeded int            // free bills (petshop.ReceiptSkipZeroTotal): no receipt by design
}

// CounterDaySummary summarises the live (not voided) counter bills created at or
// after since: count, total, and where each one's latest receipt stands. The
// NotOut reason is the bill's receipt.reason as httpapi toBillJSON reports it
// (the row's last_error, else the bill's receipt_skip), falling back to the
// receipt state when there is none — change both together.
func (s *PostgresStore) CounterDaySummary(ctx context.Context, wsID string, since time.Time) (CounterDay, error) {
	rows, err := s.pool.Query(ctx, `
		select r.status, coalesce(nullif(r.last_error, ''), o.receipt_skip, ''), count(*), coalesce(sum(o.amount), 0)
		  from orders o
		  left join lateral (
		        select status, last_error from scheduled_messages
		         where workspace_id = o.workspace_id and dedupe_key = $3 || o.id::text
		         order by created_at desc limit 1) r on true
		 where o.workspace_id=$1 and o.source=$4 and o.created_at >= $2 and o.status <> $5
		 group by 1, 2`,
		wsID, since, petshop.ReceiptDedupePrefix, petshop.OrderSource, petshop.OrderVoidStatus)
	if err != nil {
		return CounterDay{}, err
	}
	defer rows.Close()
	d := CounterDay{NotOut: map[string]int{}}
	for rows.Next() {
		var status *string
		var reason string
		var n int
		var paise int64
		if err := rows.Scan(&status, &reason, &n, &paise); err != nil {
			return CounterDay{}, err
		}
		d.Bills += n
		d.TotalPaise += paise
		state := petshop.ReceiptNotQueued
		if status != nil {
			state = petshop.ReceiptState(scheduler.Status(*status))
		}
		switch {
		case status == nil && reason == petshop.ReceiptSkipZeroTotal:
			d.ReceiptsNotNeeded += n
		case state == petshop.ReceiptSent:
			d.ReceiptsSent += n
		case petshop.ReceiptOnItsWay(state):
			d.ReceiptsOnWay += n
		default:
			d.ReceiptsFailed += n
			d.NotOut[cmp.Or(reason, state)] += n
		}
	}
	return d, rows.Err()
}

// countReceiptsSince counts the counter receipts queued since a moment for the
// whole workspace and for one customer phone (the receipt abuse caps).
func countReceiptsSince(ctx context.Context, db queryRower, wsID, phone string, since time.Time) (workspace, perPhone int, err error) {
	err = db.QueryRow(ctx, `
		select count(*), count(*) filter (where cp.phone_normalized = $3)
		  from scheduled_messages m
		  left join customer_profiles cp on cp.id = m.customer_profile_id
		 where m.workspace_id=$1 and m.kind=$4 and m.created_at >= $2`,
		wsID, since, phone, petshop.ReceiptKind).Scan(&workspace, &perPhone)
	return workspace, perPhone, err
}
