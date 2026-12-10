package bot

import (
	"context"
	"time"

	"github.com/memaddev/wabot/internal/petshop"
)

// SettleCounterBill records that a due counter bill was paid later: when (at;
// zero = now by the database clock, the clock created_at uses) and how (cash |
// upi; the caller validated it). payment_provider stays 'due' so the
// bill keeps that it was a credit sale. Nothing is sent to the customer: counter
// bills have every lifecycle stage pre-claimed and this writes no message.
//
// Errors: petshop.ErrBillNotFound · ErrBillCancelled (voided) · ErrBillNotDue (a
// cash/UPI bill) · ErrPaidBeforeBill (at before the bill). A bill already settled
// is returned unchanged with replayed=true (a retried tap never overwrites it).
func (s *PostgresStore) SettleCounterBill(ctx context.Context, wsID, id string, method petshop.Payment, at time.Time) (CounterBill, bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return CounterBill{}, false, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after Commit
	var status, provider, payStatus string
	var created time.Time
	err = tx.QueryRow(ctx, `
		select status, payment_provider, payment_status, created_at from orders
		 where workspace_id=$1 and id=$2 and source=$3 for update`,
		wsID, id, petshop.OrderSource).Scan(&status, &provider, &payStatus, &created)
	switch {
	case isMissing(err):
		return CounterBill{}, false, petshop.ErrBillNotFound
	case err != nil:
		return CounterBill{}, false, err
	case status == petshop.OrderVoidStatus:
		return CounterBill{}, false, petshop.ErrBillCancelled
	case provider != string(petshop.PaymentDue):
		return CounterBill{}, false, petshop.ErrBillNotDue
	case payStatus == "paid":
		b, err := s.GetCounterBill(ctx, wsID, id)
		return b, err == nil, err
	case !at.IsZero() && at.Before(created.Truncate(time.Second)):
		return CounterBill{}, false, petshop.ErrPaidBeforeBill
	}
	var paidAt *time.Time
	if !at.IsZero() {
		paidAt = &at
	}
	if _, err := tx.Exec(ctx, `update orders set payment_status='paid', paid_at=coalesce($3, now()), paid_via=$4
		 where workspace_id=$1 and id=$2`, wsID, id, paidAt, string(method)); err != nil {
		return CounterBill{}, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return CounterBill{}, false, err
	}
	b, err := s.GetCounterBill(ctx, wsID, id)
	return b, false, err
}
