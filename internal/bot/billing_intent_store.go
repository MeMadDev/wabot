package bot

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/memaddev/wabot/internal/products"
)

// BillingIntent is what the server decided to charge at checkout.
type BillingIntent struct {
	RazorpayID  string
	WorkspaceID string
	Kind        string // plan | message_pack
	SKU         string
	Period      string
	Packs       int
	AmountPaise int64
}

// ErrNoBillingIntent: no server-side record of this Razorpay order/subscription.
var ErrNoBillingIntent = errors.New("no billing intent for this payment")

// IntentKindPlan is the billing_intents.kind of a plan checkout (the other
// kind is a message pack).
const IntentKindPlan = "plan"

// SaveBillingIntent records a checkout. Idempotent on the Razorpay id.
func (s *PostgresStore) SaveBillingIntent(in BillingIntent) error {
	_, err := s.db().Exec(context.Background(),
		`insert into billing_intents (razorpay_id, workspace_id, kind, sku, period, packs, amount_paise)
		 values ($1,$2,$3,$4,$5,$6,$7) on conflict (razorpay_id) do nothing`,
		in.RazorpayID, in.WorkspaceID, in.Kind, in.SKU, in.Period, in.Packs, in.AmountPaise)
	return err
}

// BillingIntent loads a checkout by its Razorpay order/subscription id.
func (s *PostgresStore) BillingIntent(razorpayID string) (BillingIntent, error) {
	var in BillingIntent
	err := s.db().QueryRow(context.Background(),
		`select razorpay_id, workspace_id, kind, sku, period, packs, amount_paise
		   from billing_intents where razorpay_id=$1`, razorpayID).
		Scan(&in.RazorpayID, &in.WorkspaceID, &in.Kind, &in.SKU, &in.Period, &in.Packs, &in.AmountPaise)
	if errors.Is(err, pgx.ErrNoRows) {
		return BillingIntent{}, ErrNoBillingIntent
	}
	return in, err
}

// What applying a plan checkout did (billing_intents.outcome, 0069). Only an
// applied checkout can supersede an older one.
const (
	IntentApplied   = "applied"   // the purchase was written
	IntentDiscarded = "discarded" // a paid duplicate, refused: a refund is owed
)

// PlanApplyStore is the surface the ApplyPlanIntentOnce callback runs on: the
// workspace's entitlements, ledger and checkout records, all on the intent's
// locked transaction.
type PlanApplyStore interface {
	products.Store
	PlanSuperseded(ctx context.Context, razorpayID string, skus []products.SKU) (superseded, cancelled bool, err error)
	PlanPaymentRecorded(ctx context.Context, razorpayID, paymentRef string) (bool, error)
}

var _ PlanApplyStore = (*PostgresStore)(nil)

const (
	// planApplyLockTimeout bounds every lock wait of a plan apply (the
	// workspace lock, the intent row, entitlement rows): a stuck holder makes
	// the next payment fail and retry, never queue on a pooled connection.
	planApplyLockTimeout = "5s"
	// lockPlanApply (+ workspace id) serializes applying the workspace's plan
	// payments, whatever the SKU: a bundle and a pillar paid at once are
	// decided one after the other, so both can't link a running autopay.
	lockPlanApply = "billing:plan-apply:"
	// maxPlanApplySlots caps plan applies at once in this process.
	maxPlanApplySlots = 3
)

// planApplySlots is how many plan applies may hold a connection at once on a
// pool of maxConns: at most a third of the pool (at least one, at most
// maxPlanApplySlots), so a slow gateway never starves other tenants.
func planApplySlots(maxConns int32) int {
	return max(1, min(maxPlanApplySlots, int(maxConns)/3))
}

// takeApplySlot waits for a plan-apply slot (none to take on a store built
// without one); the returned func gives it back.
func (s *PostgresStore) takeApplySlot(ctx context.Context) (func(), error) {
	if s.applySlots == nil {
		return func() {}, nil
	}
	select {
	case s.applySlots <- struct{}{}:
		return func() { <-s.applySlots }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// ApplyPlanIntentOnce runs apply for the plan checkout razorpayID at most once
// to success, in one transaction: under the workspace's plan-apply lock, with
// the intent row locked, apply runs on a store bound to that transaction (so
// one connection serves the whole apply), and the intent is stamped applied_at
// + the outcome apply returns (IntentApplied or IntentDiscarded). Its writes
// and the stamp commit together or not at all. ran is false, and apply is not
// called, when the intent was applied before (a replayed verify or a retried
// webhook). ErrNoBillingIntent when there is no plan checkout record.
func (s *PostgresStore) ApplyPlanIntentOnce(ctx context.Context, razorpayID string,
	apply func(PlanApplyStore) (outcome string, err error)) (ran bool, err error) {
	release, err := s.takeApplySlot(ctx)
	if err != nil {
		return false, err
	}
	defer release()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // a no-op after Commit
	if _, err := tx.Exec(ctx, `select set_config('lock_timeout', $1, true)`, planApplyLockTimeout); err != nil {
		return false, err
	}
	var wsID string
	err = tx.QueryRow(ctx, `select workspace_id::text from billing_intents where razorpay_id=$1 and kind=$2`,
		razorpayID, IntentKindPlan).Scan(&wsID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, ErrNoBillingIntent
	}
	if err != nil {
		return false, err
	}
	if err := xactLock(ctx, tx, lockPlanApply+wsID); err != nil {
		return false, err
	}
	var done bool
	if err := tx.QueryRow(ctx,
		`select applied_at is not null from billing_intents where razorpay_id=$1 for update`,
		razorpayID).Scan(&done); err != nil || done {
		return false, err
	}
	outcome, err := apply(s.inTx(tx))
	if err != nil {
		return false, err
	}
	if outcome != IntentApplied && outcome != IntentDiscarded {
		return false, fmt.Errorf("plan apply: unknown outcome %q", outcome)
	}
	if _, err := tx.Exec(ctx, `update billing_intents set applied_at=now(), outcome=$2 where razorpay_id=$1`,
		razorpayID, outcome); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

// PlanSuperseded reports whether the plan checkout razorpayID must not apply:
// a NEWER plan checkout of the same workspace, for one of skus, was already
// applied (a discarded one does not count), or the ledger records that
// SmartSeller cancelled razorpayID (an adjustment carrying it). cancelled
// tells the second case apart. 'plan' and 'applied' are SQL literals so a
// generic plan still matches the partial index billing_intents_ws_applied.
func (s *PostgresStore) PlanSuperseded(ctx context.Context, razorpayID string, skus []products.SKU) (superseded, cancelled bool, err error) {
	err = s.db().QueryRow(ctx,
		`select exists (select 1 from billing_intents me
		                  join billing_intents b on b.workspace_id = me.workspace_id
		                 where me.razorpay_id = $1 and b.razorpay_id <> me.razorpay_id
		                   and b.kind = 'plan' and b.outcome = 'applied'
		                   and b.sku = any($2) and b.created_at > me.created_at),
		        exists (select 1 from billing_events ev
		                  join billing_intents me on me.workspace_id = ev.workspace_id
		                 where me.razorpay_id = $1 and ev.kind = $3 and ev.razorpay_ref = $1)`,
		razorpayID, skuStrings(skus), products.KindAdjustment).Scan(&superseded, &cancelled)
	return superseded || cancelled, cancelled, err
}

// PlanPaymentRecorded reports whether the ledger already holds the purchase of
// razorpayID in its workspace (a purchase row carrying the payment id, or the
// subscription id as builds before 0069 wrote it): the checkout was applied by
// a build that stamped nothing, so it must not apply again.
func (s *PostgresStore) PlanPaymentRecorded(ctx context.Context, razorpayID, paymentRef string) (bool, error) {
	var found bool
	err := s.db().QueryRow(ctx,
		`select exists (select 1 from billing_events ev
		                  join billing_intents me on me.workspace_id = ev.workspace_id
		                 where me.razorpay_id = $1 and ev.kind = $2
		                   and ev.razorpay_ref in ($1, nullif($3, '')))`,
		razorpayID, products.KindPurchase, paymentRef).Scan(&found)
	return found, err
}
