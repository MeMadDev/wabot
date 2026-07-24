package bot

import (
	"context"

	"github.com/memaddev/wabot/internal/marketing"
)

// PostgresStore is the exactly-once ledger for order-lifecycle messages (B2).
var _ marketing.OrderNotificationLedger = (*PostgresStore)(nil)

// ClaimOrderNotification records that (orderID, event) is being sent, returning true
// ONLY when this call inserted the guard row. A repeat — a re-fired courier webhook
// or a re-saved order status — hits the (order_id, event) primary key, does nothing,
// and returns false so the caller skips the duplicate send. One round trip, atomic.
func (s *PostgresStore) ClaimOrderNotification(orderID, event string) (bool, error) {
	tag, err := s.pool.Exec(context.Background(),
		`insert into order_notifications (order_id, event) values ($1,$2)
		 on conflict (order_id, event) do nothing`, orderID, event)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}
