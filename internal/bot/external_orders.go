package bot

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/memaddev/wabot/internal/marketing"
)

// ExternalOrderStore is the sync-side order surface: it UPSERTs orders pulled from a
// connected external platform (v1: WooCommerce). Implemented by PostgresStore; the
// HTTP sync handler type-asserts for it (no-op in file mode).
type ExternalOrderStore interface {
	CreateExternalOrder(o Order, buyerEmail string) (Order, error)
}

var _ ExternalOrderStore = (*PostgresStore)(nil)

// CreateExternalOrder upserts an order SYNCED from an external platform, keyed on
// (workspace_id, external_source, external_id) — the 0039 partial unique index — so a
// re-poll UPDATEs the existing row rather than duplicating. Unlike CreateOrder it is
// built for a bulk historical import and deliberately does the safe thing at every step:
//   - it preserves the platform-mapped fulfilment + payment status (never forces
//     pending/unpaid),
//   - it NEVER sends an order-lifecycle WhatsApp message and PRE-SEEDS the
//     order_notifications ledger for every lifecycle stage, so no later code path can
//     retroactively WhatsApp-blast the merchant's historical customers,
//   - it does NOT decrement catalogue stock (WooCommerce owns its own inventory),
//   - it does NOT emit activation.FirstOrder (a bulk sync must not trip the activation ladder),
//   - it stores the platform line-item snapshot even when items match no SmartSeller product.
//
// Spine enrichment folds the buyer — including the EMAIL, the key difference from a
// native web order — into the one customer profile via the no-overwrite merge.
func (s *PostgresStore) CreateExternalOrder(o Order, buyerEmail string) (Order, error) {
	items, err := json.Marshal(o.Items)
	if err != nil {
		return Order{}, err
	}
	if o.Currency == "" {
		o.Currency = "INR"
	}
	o.Status = nz(o.Status, "pending")
	o.PaymentStatus = nz(o.PaymentStatus, "unpaid")
	o.Source = nz(o.Source, "website")
	o.Kind = nz(o.Kind, "order")
	o.PaymentProvider = nz(o.PaymentProvider, o.ExternalSource)

	var created, updated time.Time
	err = s.pool.QueryRow(context.Background(),
		`insert into orders
		   (workspace_id, source, kind, customer_name, customer_phone, customer_addr, note,
		    items, amount, currency, status, payment_status, payment_provider,
		    external_source, external_id, external_status)
		 values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)
		 on conflict (workspace_id, external_source, external_id) where external_source <> ''
		 do update set status=excluded.status, external_status=excluded.external_status,
		   payment_status=excluded.payment_status, amount=excluded.amount, items=excluded.items,
		   customer_name=excluded.customer_name, customer_phone=excluded.customer_phone,
		   customer_addr=excluded.customer_addr, updated_at=now()
		 returning id, created_at, updated_at`,
		o.WorkspaceID, o.Source, o.Kind, o.CustomerName, o.CustomerPhone, o.CustomerAddr, o.Note,
		items, o.Amount, o.Currency, o.Status, o.PaymentStatus, o.PaymentProvider,
		o.ExternalSource, o.ExternalID, o.ExternalStatus).Scan(&o.ID, &created, &updated)
	if err != nil {
		return Order{}, err
	}
	o.CreatedAt = created.Format(time.RFC3339)
	o.UpdatedAt = updated.Format(time.RFC3339)

	// Pre-seed the exactly-once ledger for EVERY lifecycle stage so a synced order can
	// never fire a customer message (idempotent — safe on both insert and re-poll).
	if err := preSeedOrderNotifications(context.Background(), s.pool, o.ID); err != nil {
		slog.Warn("pre-seed order notifications failed", "order", o.ID, "error", err)
	}

	// Spine enrichment: fold the buyer (incl. email) into the one customer profile.
	s.linkOrderProfile(o, buyerEmail)
	return o, nil
}

// preSeedOrderNotifications claims every lifecycle event for an order in the
// exactly-once ledger up front, so no send path (a later status change, a re-poll)
// can ever message the customer about it. The single no-lifecycle rule for orders
// that must never fire one (synced external orders, counter bills); db is the
// pool or the caller's transaction.
func preSeedOrderNotifications(ctx context.Context, db execer, orderID string) error {
	_, err := db.Exec(ctx, `insert into order_notifications (order_id, event)
		 select $1, unnest($2::text[]) on conflict do nothing`,
		orderID, marketing.AutomationEvents)
	return err
}
