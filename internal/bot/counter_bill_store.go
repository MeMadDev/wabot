package bot

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/memaddev/wabot/internal/petshop"
	"github.com/memaddev/wabot/internal/scheduler"
)

// Counter bills (pet shop slice 2, PETSHOP_PLAN §2A/§4). A counter bill is an
// ordinary orders row (source='counter', status='delivered') so it shows once in
// Orders and the Brain — but it must NEVER fire an order-lifecycle message:
//   - it is inserted directly in its final state (no status transition happens),
//   - every lifecycle stage is pre-claimed in the order_notifications ledger in
//     the same transaction (CreateExternalOrder's guard), so a later status edit
//     in Orders can't message the customer either,
//   - the only customer message is the receipt, queued in scheduled_messages and
//     sent by the scheduler worker (consent / STOP / entitlement re-checked there).

// CounterBillInput is a priced bill; every amount was computed server-side from
// the catalogue by the caller.
type CounterBillInput struct {
	OrderID        string // pre-minted (petshop.NewID) so the receipt can quote it
	IdempotencyKey string
	Phone          string // normalized
	Name           string
	// Items: SubjectID optional per line. A line with ProductID 0 is a new quick
	// item, added to Products in the bill's own transaction (so a replayed or
	// rejected bill never adds one).
	Items       []OrderItem
	AmountPaise int64
	Payment     petshop.Payment
	// Receipt, when non-nil, is queued in the same transaction (customer profile,
	// workspace, due time and dedupe key are filled in here).
	Receipt *scheduler.Message
	// ReceiptSkip is why the caller queued no receipt (Receipt nil); stored on
	// the bill with any daily-cap reason the store adds.
	ReceiptSkip string
}

// CounterBill is a stored counter bill and its receipt row (nil = none queued).
type CounterBill struct {
	Order     Order
	ProfileID string
	Receipt   *scheduler.Message
	// ReceiptSkip is why no receipt was queued for the bill ("" = one was).
	ReceiptSkip string
	// PaidAt / PaidVia: when and how a due bill was settled later (nil / "" =
	// not settled later; a cash or UPI bill was paid at CreatedAt).
	PaidAt  *time.Time
	PaidVia string
}

// maxCounterBillList caps one ListCounterBills page.
const maxCounterBillList = 500

// CounterBillFilter selects counter bills: created at or after Since, at most
// Limit (clamped to 1..maxCounterBillList), only CustomerID's when set (a uuid —
// callers validate it; another workspace's id simply matches nothing).
type CounterBillFilter struct {
	Since      time.Time
	Limit      int
	CustomerID string
}

const counterSelect = `select ` + orderColumns +
	`, coalesce(customer_profile_id::text, ''), coalesce(receipt_skip, ''), paid_at, coalesce(paid_via, '') from orders`

// errBillReplayed: a concurrent request with the same idempotency key won the insert.
var errBillReplayed = errors.New("counter bill: idempotency key already used")

func scanCounterBill(row pgx.Row) (CounterBill, error) {
	var b CounterBill
	o, err := scanOrderWith(row, &b.ProfileID, &b.ReceiptSkip, &b.PaidAt, &b.PaidVia)
	b.Order = o
	return b, err
}

// CreateCounterBill stores a counter bill idempotently on (workspace,
// idempotency_key): a repeat with the same key returns the first bill and
// replayed=true without writing anything. Every pet on a line must be an ACTIVE
// pet of this customer (petshop.ErrPetNotFound otherwise, and nothing is
// written). The customer profile is upserted by phone inside the bill's
// transaction (an existing name is never overwritten), so concurrent first bills
// for a new number both succeed.
func (s *PostgresStore) CreateCounterBill(ctx context.Context, wsID string, in CounterBillInput) (CounterBill, bool, error) {
	err := s.insertCounterBill(ctx, wsID, in)
	if errors.Is(err, errBillReplayed) {
		b, err := s.CounterBillByKey(ctx, wsID, in.IdempotencyKey)
		return b, err == nil, err
	}
	if err != nil {
		return CounterBill{}, false, err
	}
	b, err := s.GetCounterBill(ctx, wsID, in.OrderID)
	return b, false, err
}

// insertCounterBill writes the customer, the bill, its new quick-item products,
// the no-lifecycle ledger and the receipt in one transaction. The order insert is
// the idempotency claim: when another request already holds the key, everything
// (products and a new customer included) rolls back and errBillReplayed is
// returned. A receipt is queued only under the workspace's receipt lock, after
// re-counting today's receipts, so concurrent bills can't overshoot the daily
// caps; past a cap the bill is stored without one, with the cap reason.
func (s *PostgresStore) insertCounterBill(ctx context.Context, wsID string, in CounterBillInput) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after Commit
	if err := checkBillPets(ctx, tx, wsID, in.Phone, in.Items); err != nil {
		return err
	}
	if in.Receipt != nil {
		skip, err := receiptCapUnderLock(ctx, tx, wsID, in.Phone)
		if err != nil {
			return err
		}
		if skip != "" {
			in.Receipt, in.ReceiptSkip = nil, skip
		}
	}
	prof, err := resolveProfileTx(ctx, tx, wsID, in.Phone, "", in.Name, "")
	if err != nil {
		return err
	}
	// A counter bill is Pets mode by nature: its customer, quick items and the
	// order itself are all stamped pet_shop, whatever mode is active.
	if err := touchProfileVertical(ctx, tx, wsID, prof.ID, VerticalPetShop); err != nil {
		return err
	}
	items, err := saveQuickItems(ctx, tx, wsID, in.Items)
	if err != nil {
		return err
	}
	var created time.Time
	err = tx.QueryRow(ctx, `
		insert into orders (id, workspace_id, source, kind, customer_name, customer_phone, items,
		                    amount, subtotal, currency, status, payment_status, payment_provider,
		                    customer_profile_id, idempotency_key, receipt_skip, vertical)
		values ($1, $2, $3, 'order', $4, $5, $6, $7, $7, 'INR', $8, $9, $10, $11, $12, nullif($13, ''), $14)
		on conflict (workspace_id, idempotency_key) where idempotency_key is not null do nothing
		returning created_at`,
		in.OrderID, wsID, petshop.OrderSource, cmp.Or(in.Name, prof.Name), prof.Phone, items, in.AmountPaise,
		petshop.OrderStatus, in.Payment.PaymentStatus(), string(in.Payment), prof.ID, in.IdempotencyKey,
		in.ReceiptSkip, VerticalPetShop).Scan(&created)
	if errors.Is(err, pgx.ErrNoRows) {
		return errBillReplayed
	}
	if err != nil {
		return err
	}
	if err := preSeedOrderNotifications(ctx, tx, in.OrderID); err != nil {
		return err
	}
	if in.Receipt != nil {
		m := *in.Receipt
		m.WorkspaceID, m.CustomerProfileID = wsID, prof.ID
		m.DueAt = created.Add(petshop.UndoWindow)
		m.DedupeKey = petshop.ReceiptDedupeKey(in.OrderID)
		if _, err := enqueueScheduled(ctx, tx, m); err != nil {
			return fmt.Errorf("queue receipt: %w", err)
		}
	}
	return tx.Commit(ctx)
}

// receiptCapUnderLock takes the workspace's receipt lock (held to commit) and
// applies the daily caps to today's receipts so far ("" = may queue one).
func receiptCapUnderLock(ctx context.Context, tx pgx.Tx, wsID, phone string) (string, error) {
	if err := xactLock(ctx, tx, lockReceipts+wsID); err != nil {
		return "", fmt.Errorf("receipt lock: %w", err)
	}
	all, perPhone, err := countReceiptsSince(ctx, tx, wsID, phone, petshop.DayStart(time.Now()))
	if err != nil {
		return "", err
	}
	return petshop.ReceiptCapReason(all, perPhone), nil
}

// Per-workspace advisory-lock keys (+ workspace id) held to the bill's commit.
// Lock order is always receipts, then quick items.
const (
	// lockReceipts serializes the daily receipt-cap count and the enqueue.
	lockReceipts = "petshop:receipts:"
	// lockQuickItems serializes creating quick-item products: products may
	// legitimately share a name (no unique index), so concurrent bills naming the
	// same new item queue here instead.
	lockQuickItems = "petshop:quick-items:"
)

func xactLock(ctx context.Context, tx pgx.Tx, key string) error {
	_, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended($1, 0))`, key)
	return err
}

// saveQuickItems points each quick item (ProductID 0) at the Pets catalogue's
// product of that name, adding it there when there is none — under the quick-item
// lock, so parallel bills add one product, not one each — and returns the items
// JSON with their product ids.
func saveQuickItems(ctx context.Context, tx pgx.Tx, wsID string, in []OrderItem) ([]byte, error) {
	items := slices.Clone(in)
	if !slices.ContainsFunc(items, func(it OrderItem) bool { return it.ProductID == 0 }) {
		return json.Marshal(items)
	}
	if err := xactLock(ctx, tx, lockQuickItems+wsID); err != nil {
		return nil, fmt.Errorf("quick item lock: %w", err)
	}
	made := map[string]int64{}
	for i := range items {
		it := &items[i]
		if it.ProductID != 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(it.Name))
		if id, ok := made[key]; ok {
			it.ProductID = id
			continue
		}
		var id int64
		err := tx.QueryRow(ctx, `select id from products where workspace_id=$1 and vertical=$3 and lower(btrim(name))=$2
			order by active desc, id limit 1`, wsID, key, VerticalPetShop).Scan(&id)
		if isMissing(err) {
			id, err = insertProduct(ctx, tx, wsID, VerticalPetShop, Product{Name: it.Name, Price: it.Price, Active: true, Kind: it.Kind})
		}
		if err != nil {
			return nil, fmt.Errorf("save quick item: %w", err)
		}
		it.ProductID, made[key] = id, id
	}
	return json.Marshal(items)
}

// checkBillPets fails closed unless every pet named on the bill is an active pet
// of the customer with this phone in this workspace (a new customer has none).
// The pets are share-locked to the bill's commit, so one archived concurrently
// can't slip onto it.
func checkBillPets(ctx context.Context, tx pgx.Tx, wsID, phone string, items []OrderItem) error {
	seen := map[string]bool{}
	var ids []string
	for _, it := range items {
		if it.SubjectID != "" && !seen[it.SubjectID] {
			seen[it.SubjectID] = true
			ids = append(ids, it.SubjectID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, `
		select sj.id from subjects sj
		  join customer_profiles cp on cp.id = sj.customer_profile_id and cp.workspace_id = sj.workspace_id
		 where sj.workspace_id=$1 and cp.phone_normalized=$2 and sj.status='active' and sj.id = any($3::uuid[])
		   for share of sj`,
		wsID, phone, ids)
	var found []string
	if err == nil {
		found, err = pgx.CollectRows(rows, pgx.RowTo[string])
	}
	if pgCode(err) == "22P02" || (err == nil && len(found) != len(ids)) {
		return petshop.ErrPetNotFound
	}
	return err
}

// CounterBillByKey returns the bill created with idempotency key (ErrBillNotFound).
func (s *PostgresStore) CounterBillByKey(ctx context.Context, wsID, key string) (CounterBill, error) {
	return s.oneCounterBill(ctx, `workspace_id=$2 and idempotency_key=$3`, wsID, key)
}

// GetCounterBill returns one counter bill of the workspace (ErrBillNotFound).
func (s *PostgresStore) GetCounterBill(ctx context.Context, wsID, id string) (CounterBill, error) {
	return s.oneCounterBill(ctx, `workspace_id=$2 and id=$3`, wsID, id)
}

// oneCounterBill: where's placeholders start at $2 ($1 is the counter source).
func (s *PostgresStore) oneCounterBill(ctx context.Context, where string, args ...any) (CounterBill, error) {
	b, err := scanCounterBill(s.pool.QueryRow(ctx,
		counterSelect+` where source=$1 and `+where, append([]any{petshop.OrderSource}, args...)...))
	if isMissing(err) {
		return CounterBill{}, petshop.ErrBillNotFound
	}
	if err != nil {
		return CounterBill{}, err
	}
	if err := s.attachReceipts(ctx, b.Order.WorkspaceID, []*CounterBill{&b}); err != nil {
		return CounterBill{}, err
	}
	return b, nil
}

// ListCounterBills returns the workspace's counter bills matching f, newest first.
func (s *PostgresStore) ListCounterBills(ctx context.Context, wsID string, f CounterBillFilter) ([]CounterBill, error) {
	limit := min(max(f.Limit, 1), maxCounterBillList)
	where, args := `where workspace_id=$1 and source=$4 and created_at >= $2`,
		[]any{wsID, f.Since, limit, petshop.OrderSource}
	if f.CustomerID != "" {
		where, args = where+` and customer_profile_id = $5::uuid`, append(args, f.CustomerID)
	}
	rows, err := s.pool.Query(ctx, counterSelect+` `+where+` order by created_at desc limit $3`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CounterBill{}
	for rows.Next() {
		b, err := scanCounterBill(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	ptrs := make([]*CounterBill, len(out))
	for i := range out {
		ptrs[i] = &out[i]
	}
	return out, s.attachReceipts(ctx, wsID, ptrs)
}

// VoidCounterBill undoes a counter bill created less than window ago: the bill
// is cancelled and its receipt (if still open) is cancelled in the same
// transaction. petshop.ErrUndoExpired once the window has passed or the worker
// has already claimed the receipt; voiding a voided bill is a no-op.
func (s *PostgresStore) VoidCounterBill(ctx context.Context, wsID, id string, window time.Duration) (CounterBill, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return CounterBill{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after Commit
	var status string
	var within bool
	err = tx.QueryRow(ctx, `
		select status, now() - created_at <= make_interval(secs => $3) from orders
		 where workspace_id=$1 and id=$2 and source=$4 for update`,
		wsID, id, window.Seconds(), petshop.OrderSource).Scan(&status, &within)
	if isMissing(err) {
		return CounterBill{}, petshop.ErrBillNotFound
	}
	if err != nil {
		return CounterBill{}, err
	}
	if status == petshop.OrderVoidStatus {
		return s.GetCounterBill(ctx, wsID, id)
	}
	if !within {
		return CounterBill{}, petshop.ErrUndoExpired
	}
	// Lock the receipt row: the worker's claim (FOR UPDATE SKIP LOCKED) then skips
	// it, and a row it already claimed shows here as sending/sent.
	rows, err := tx.Query(ctx, `select status from scheduled_messages
		 where workspace_id=$1 and dedupe_key=$2 for update`, wsID, petshop.ReceiptDedupeKey(id))
	if err != nil {
		return CounterBill{}, err
	}
	statuses, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return CounterBill{}, err
	}
	for _, st := range statuses {
		if st == string(scheduler.StatusSending) || st == string(scheduler.StatusSent) {
			return CounterBill{}, petshop.ErrUndoExpired
		}
	}
	if _, err := cancelOpen(ctx, tx, `workspace_id=$2 and dedupe_key=$3`, scheduler.ReasonBillVoided,
		wsID, petshop.ReceiptDedupeKey(id)); err != nil {
		return CounterBill{}, err
	}
	if _, err := tx.Exec(ctx, `update orders set status=$3 where workspace_id=$1 and id=$2`,
		wsID, id, petshop.OrderVoidStatus); err != nil {
		return CounterBill{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return CounterBill{}, err
	}
	return s.GetCounterBill(ctx, wsID, id)
}

// counterBillVoided reports whether the counter bill a receipt is for no longer
// stands: cancelled (Undo, or a status edit in Orders) or gone.
func (s *PostgresStore) counterBillVoided(ctx context.Context, wsID, orderID string) (bool, error) {
	var status string
	err := s.pool.QueryRow(ctx, `select status from orders where workspace_id=$1 and id=$2 and source=$3`,
		wsID, orderID, petshop.OrderSource).Scan(&status)
	if isMissing(err) {
		return true, nil
	}
	return status == petshop.OrderVoidStatus, err
}
