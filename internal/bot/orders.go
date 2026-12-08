package bot

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// OrderItem is one line of an order (a snapshot — price/amount are frozen at
// order time so later catalogue edits don't change a placed order).
type OrderItem struct {
	ProductID  int64  `json:"product_id"`
	Name       string `json:"name"`
	Variant    string `json:"variant,omitempty"` // selected option label (e.g. "Large"), when the product has variants
	Price      string `json:"price"`             // display snapshot, e.g. "₹1,799"
	AmountEach int64  `json:"amount_each"`       // minor units (paise)
	Qty        int    `json:"qty"`
	Kind       string `json:"kind"` // product | service
	// SubjectID is the pet (subjects row) a counter-bill line was bought for;
	// empty for every other order (pet shop slice 2).
	SubjectID string `json:"subject_id,omitempty"`
}

// Order is a structured web (or, later, whatsapp) order. Money is in paise.
type Order struct {
	ID            string      `json:"id"`
	WorkspaceID   string      `json:"workspace_id"`
	Source        string      `json:"source"` // web | whatsapp
	Kind          string      `json:"kind"`   // order | booking
	CustomerName  string      `json:"customer_name"`
	CustomerPhone string      `json:"customer_phone"`
	CustomerAddr  string      `json:"customer_addr"`
	CustomerID    string      `json:"customer_id,omitempty"` // set when a logged-in store customer placed the order
	Note          string      `json:"note,omitempty"`
	Items         []OrderItem `json:"items"`
	// Charge breakdown (paise). Amount is the grand total the customer pays:
	// Amount = Subtotal − Discount + Tax + DeliveryFee. Older orders have a zero
	// breakdown with Amount = the item subtotal (back-compatible).
	Subtotal        int64  `json:"subtotal"`
	Discount        int64  `json:"discount"`
	DeliveryFee     int64  `json:"delivery_fee"`
	Tax             int64  `json:"tax"`
	TaxLabel        string `json:"tax_label,omitempty"`
	CouponCode      string `json:"coupon_code,omitempty"`
	Amount          int64  `json:"amount"` // grand total, paise
	Currency        string `json:"currency"`
	Status          string `json:"status"`         // pending|confirmed|packed|shipped|delivered|cancelled
	PaymentStatus   string `json:"payment_status"` // unpaid|paid|failed|refunded
	PaymentProvider string `json:"payment_provider"`
	PaymentRef      string `json:"payment_ref"`
	// ScheduledAt is the appointment instant for a booking (kind=="booking"),
	// stored as a UTC timestamptz. Nil for every product order and for any untimed
	// booking — nil means "untimed", never "now", which preserves all pre-column
	// behaviour. Set only by the storefront date/time picker at order-create. The
	// Brain and reminders read it; IST wall-clock bucketing ("weekday afternoon")
	// must derive from `at time zone 'Asia/Kolkata'`, never the raw UTC value.
	ScheduledAt *time.Time `json:"scheduled_at,omitempty"`
	// Courier shipment fields, populated by "approve & ship" (B1). Empty until an
	// order is shipped. DeliveryProvider doubles as the order's fulfilment source
	// shown in the Orders view; TrackingURL feeds the {tracking_link} lifecycle
	// token so the shipped/out-for-delivery message links the customer to tracking.
	DeliveryProvider string `json:"delivery_provider,omitempty"`
	ShipmentID       string `json:"shipment_id,omitempty"`
	AWB              string `json:"awb,omitempty"`
	TrackingURL      string `json:"tracking_url,omitempty"`
	// External-platform provenance (0039), set only for orders SYNCED from a
	// connected store (v1: WooCommerce). ExternalSource is the platform id (empty =
	// a SmartSeller-native order); ExternalID is that platform's order id (the sync
	// upsert key); ExternalStatus is the raw platform status kept verbatim.
	ExternalSource string `json:"external_source,omitempty"`
	ExternalID     string `json:"external_id,omitempty"`
	ExternalStatus string `json:"external_status,omitempty"`
	CreatedAt      string `json:"created_at"`
	UpdatedAt      string `json:"updated_at"`
}

// OrderStore is the order persistence surface the API depends on (Postgres only).
type OrderStore interface {
	CreateOrder(o Order) (Order, error)
	GetOrder(id string) (Order, error)
	MarkOrderPaid(id, provider, paymentRef string) (bool, error)
	MarkOrderPaymentFailed(id string) error
	ListOrdersByWorkspace(wsID string) ([]Order, error)
	ListOrdersByCustomer(wsID, customerID string) ([]Order, error)
	GetOrderInWorkspace(wsID, id string) (Order, error)
	UpdateOrderStatus(wsID, id, status string) (Order, error)
}

var _ OrderStore = (*PostgresStore)(nil)

// StockStore decrements inventory when an order is confirmed. Optional — the API
// type-asserts for it and skips silently when unsupported (file mode).
type StockStore interface {
	DecrementStockForOrder(wsID string, items []OrderItem) error
}

var _ StockStore = (*PostgresStore)(nil)

// trackedStock reports whether a stock display string represents a tracked count.
func trackedStock(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	_, err := strconv.Atoi(s)
	return err == nil
}

// decStock subtracts qty from a tracked stock string, flooring at 0.
func decStock(s string, qty int) string {
	n, _ := strconv.Atoi(strings.TrimSpace(s))
	n -= qty
	if n < 0 {
		n = 0
	}
	return strconv.Itoa(n)
}

// DecrementStockForOrder reduces inventory for a confirmed order's items inside a
// single transaction (rows locked FOR UPDATE so concurrent orders don't race).
// A variant line decrements that option's stock when the option tracks it, else
// the product's; a plain line decrements the product's. Untracked stock is left
// alone. Call this exactly once per order (gated on the paid transition).
func (s *PostgresStore) DecrementStockForOrder(wsID string, items []OrderItem) error {
	byProduct := map[int64][]OrderItem{}
	for _, it := range items {
		byProduct[it.ProductID] = append(byProduct[it.ProductID], it)
	}
	ctx := context.Background()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	for pid, its := range byProduct {
		var stock string
		var variantsRaw []byte
		err := tx.QueryRow(ctx,
			`select stock, variants from products where id=$1 and workspace_id=$2 for update`, pid, wsID).
			Scan(&stock, &variantsRaw)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				continue // product was deleted — nothing to adjust
			}
			return err
		}
		var vg VariantGroup
		if len(variantsRaw) > 0 {
			_ = json.Unmarshal(variantsRaw, &vg)
		}
		for _, it := range its {
			if it.Variant != "" {
				idx := -1
				for i := range vg.Options {
					if strings.EqualFold(strings.TrimSpace(vg.Options[i].Label), strings.TrimSpace(it.Variant)) {
						idx = i
						break
					}
				}
				if idx >= 0 && trackedStock(vg.Options[idx].Stock) {
					vg.Options[idx].Stock = decStock(vg.Options[idx].Stock, it.Qty)
					continue
				}
			}
			if trackedStock(stock) {
				stock = decStock(stock, it.Qty)
			}
		}
		if _, err := tx.Exec(ctx,
			`update products set stock=$1, variants=$2 where id=$3 and workspace_id=$4`,
			stock, marshalVariants(vg), pid, wsID); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// OrderStatuses is the canonical fulfilment progression (also validates updates).
// out_for_delivery + returned are courier-driven (B1): a delivery-partner webhook
// advances a shipment through them. returned is owner-only (no customer message).
var OrderStatuses = []string{"pending", "confirmed", "packed", "shipped", "out_for_delivery", "delivered", "returned", "cancelled"}

// ValidOrderStatus reports whether s is a known fulfilment status.
func ValidOrderStatus(s string) bool {
	for _, v := range OrderStatuses {
		if v == s {
			return true
		}
	}
	return false
}

var priceDigits = regexp.MustCompile(`[0-9]+(?:\.[0-9]{1,2})?`)

// PriceToPaise extracts the first number from a display price string and returns
// it in minor units (paise). "₹1,799" → 179900; "From ₹500" → 50000; "" → 0.
// Amounts are always computed server-side from the catalogue, never trusted from
// the client — this is the single place a display price becomes money.
func PriceToPaise(display string) int64 {
	s := strings.ReplaceAll(display, ",", "")
	m := priceDigits.FindString(s)
	if m == "" {
		return 0
	}
	f, err := strconv.ParseFloat(m, 64)
	if err != nil {
		return 0
	}
	return int64(f*100 + 0.5)
}

// CreateOrder inserts a new order and returns it with id + timestamps populated.
func (s *PostgresStore) CreateOrder(o Order) (Order, error) {
	items, err := json.Marshal(o.Items)
	if err != nil {
		return Order{}, err
	}
	if o.Currency == "" {
		o.Currency = "INR"
	}
	var at time.Time
	err = s.pool.QueryRow(context.Background(),
		`insert into orders
		   (workspace_id,source,kind,customer_name,customer_phone,customer_addr,customer_id,note,items,amount,currency,status,payment_status,payment_provider,subtotal,discount,delivery_fee,tax,tax_label,coupon_code,scheduled_at)
		 values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,'pending','unpaid',$12,$13,$14,$15,$16,$17,$18,$19)
		 returning id, created_at`,
		o.WorkspaceID, nz(o.Source, "web"), nz(o.Kind, "order"), o.CustomerName, o.CustomerPhone, o.CustomerAddr,
		nullUUID(o.CustomerID), o.Note, items, o.Amount, o.Currency, nz(o.PaymentProvider, "dummy"),
		o.Subtotal, o.Discount, o.DeliveryFee, o.Tax, o.TaxLabel, o.CouponCode, o.ScheduledAt).Scan(&o.ID, &at)
	if err != nil {
		return Order{}, err
	}
	o.Source = nz(o.Source, "web")
	o.Kind = nz(o.Kind, "order")
	o.PaymentProvider = nz(o.PaymentProvider, "dummy")
	o.Status = "pending"
	o.PaymentStatus = "unpaid"
	o.CreatedAt = at.Format(time.RFC3339)
	o.UpdatedAt = o.CreatedAt
	// Unified spine: link this order to the one customer profile (best-effort).
	// A native order carries no email, so pass "".
	s.linkOrderProfile(o, "")
	return o, nil
}

// GetOrder fetches an order by its (unguessable uuid) id — used by the public
// confirmation page. The caller verifies the order's workspace matches the slug.
func (s *PostgresStore) GetOrder(id string) (Order, error) {
	row := s.pool.QueryRow(context.Background(), orderSelect+` where id=$1`, id)
	return scanOrder(row)
}

// MarkOrderPaid records a successful payment idempotently: it only transitions an
// unpaid order to paid (a repeat confirm is a no-op). Returns whether THIS call
// performed the transition (so the caller notifies WhatsApp only once).
func (s *PostgresStore) MarkOrderPaid(id, provider, paymentRef string) (bool, error) {
	tag, err := s.pool.Exec(context.Background(),
		`update orders set payment_status='paid', payment_provider=$2, payment_ref=$3,
		   status = case when status='pending' then 'confirmed' else status end
		 where id=$1 and payment_status<>'paid'`,
		id, provider, paymentRef)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// MarkOrderPaymentFailed records a failed payment attempt (stays unfulfilled).
func (s *PostgresStore) MarkOrderPaymentFailed(id string) error {
	_, err := s.pool.Exec(context.Background(),
		`update orders set payment_status='failed' where id=$1 and payment_status='unpaid'`, id)
	return err
}

// ListOrdersByWorkspace returns the workspace's orders, newest first.
func (s *PostgresStore) ListOrdersByWorkspace(wsID string) ([]Order, error) {
	rows, err := s.pool.Query(context.Background(),
		orderSelect+` where workspace_id=$1 order by created_at desc limit 500`, wsID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Order
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// GetOrderInWorkspace fetches one order scoped to a workspace (admin detail).
func (s *PostgresStore) GetOrderInWorkspace(wsID, id string) (Order, error) {
	row := s.pool.QueryRow(context.Background(), orderSelect+` where id=$1 and workspace_id=$2`, id, wsID)
	o, err := scanOrder(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, errors.New("order not found")
	}
	return o, err
}

// UpdateOrderStatus advances the fulfilment status (workspace-scoped) and returns
// the updated order.
func (s *PostgresStore) UpdateOrderStatus(wsID, id, status string) (Order, error) {
	_, err := s.pool.Exec(context.Background(),
		`update orders set status=$3 where id=$1 and workspace_id=$2`, id, wsID, status)
	if err != nil {
		return Order{}, err
	}
	return s.GetOrderInWorkspace(wsID, id)
}

const orderSelect = `select ` + orderColumns + ` from orders`

// orderColumns is the projection scanOrder reads, in order.
const orderColumns = `id::text, workspace_id::text, source, kind, customer_name, customer_phone,
	customer_addr, coalesce(customer_id::text,''), note, items, amount, currency, status, payment_status, payment_provider, payment_ref,
	subtotal, discount, delivery_fee, tax, tax_label, coupon_code, scheduled_at,
	delivery_provider, shipment_id, awb, tracking_url,
	external_source, external_id, external_status,
	created_at, updated_at`

func scanOrder(row pgx.Row) (Order, error) { return scanOrderWith(row) }

// scanOrderWith scans the orderSelect columns followed by extra destinations for
// any columns a caller selects after them.
func scanOrderWith(row pgx.Row, extra ...any) (Order, error) {
	var o Order
	var items []byte
	var created, updated time.Time
	// scheduled_at is nullable: pgx sets o.ScheduledAt to nil on SQL NULL (untimed
	// order/booking) and allocates it otherwise — NULL round-trips as nil.
	dest := []any{&o.ID, &o.WorkspaceID, &o.Source, &o.Kind, &o.CustomerName, &o.CustomerPhone,
		&o.CustomerAddr, &o.CustomerID, &o.Note, &items, &o.Amount, &o.Currency, &o.Status, &o.PaymentStatus,
		&o.PaymentProvider, &o.PaymentRef, &o.Subtotal, &o.Discount, &o.DeliveryFee, &o.Tax, &o.TaxLabel, &o.CouponCode,
		&o.ScheduledAt, &o.DeliveryProvider, &o.ShipmentID, &o.AWB, &o.TrackingURL,
		&o.ExternalSource, &o.ExternalID, &o.ExternalStatus, &created, &updated}
	if err := row.Scan(append(dest, extra...)...); err != nil {
		return Order{}, err
	}
	if len(items) > 0 {
		_ = json.Unmarshal(items, &o.Items)
	}
	o.CreatedAt = created.Format(time.RFC3339)
	o.UpdatedAt = updated.Format(time.RFC3339)
	return o, nil
}

// nz returns def when s is empty.
func nz(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return s
}

// nullUUID returns nil for an empty id (so it inserts SQL NULL into a uuid column),
// otherwise the id string (pgx casts it to uuid).
func nullUUID(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}
