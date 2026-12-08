package bot

import (
	"context"
	"time"

	"github.com/memaddev/wabot/internal/petshop"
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

// CounterDay is the counter's summary since a moment (the Today screen).
type CounterDay struct {
	Bills          int
	TotalPaise     int64
	ReceiptsFailed int // live bills whose receipt is not on its way (petshop.ReceiptOnItsWay)
}

// CounterDaySummary counts the live (not voided) counter bills created at or
// after since, their total, and how many of their receipts are not on the way.
func (s *PostgresStore) CounterDaySummary(ctx context.Context, wsID string, since time.Time) (CounterDay, error) {
	var d CounterDay
	err := s.pool.QueryRow(ctx, `
		select count(*), coalesce(sum(o.amount), 0),
		       count(*) filter (where r.status is null or r.status = any($6))
		  from orders o
		  left join lateral (
		        select status from scheduled_messages
		         where workspace_id = o.workspace_id and dedupe_key = $3 || o.id::text
		         order by created_at desc limit 1) r on true
		 where o.workspace_id=$1 and o.source=$4 and o.created_at >= $2 and o.status <> $5`,
		wsID, since, petshop.ReceiptDedupePrefix, petshop.OrderSource, petshop.OrderVoidStatus,
		petshop.ReceiptMissedStatuses()).
		Scan(&d.Bills, &d.TotalPaise, &d.ReceiptsFailed)
	return d, err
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
