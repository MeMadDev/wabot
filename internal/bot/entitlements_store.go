package bot

import (
	"context"
	"time"

	"github.com/memaddev/wabot/internal/products"
)

// PostgresStore implements products.Store — per-product packaging / entitlements
// (PRODUCTS_PLAN.md). Kept in its own file so postgres.go stays focused (TEAM R2).
var _ products.Store = (*PostgresStore)(nil)

// SeedPricing inserts any missing price rows from the Go defaults. Idempotent:
// `on conflict do nothing` so an admin-edited price is never overwritten. This is
// the single source for the SEED values (R1) — the DB row is authoritative after.
func (s *PostgresStore) SeedPricing(defaults []products.Product) error {
	ctx := context.Background()
	for _, p := range defaults {
		if _, err := s.db().Exec(ctx,
			`insert into product_pricing (sku, name, monthly_paise, quarterly_paise, annual_paise, status)
			 values ($1,$2,$3,$4,$5,$6) on conflict (sku) do nothing`,
			string(p.SKU), p.Name, p.MonthlyPaise, p.QuarterlyPaise, p.AnnualPaise, string(p.Status)); err != nil {
			return err
		}
	}
	return nil
}

// Pricing returns the live, admin-editable price book ordered by sku.
func (s *PostgresStore) Pricing() ([]products.Product, error) {
	rows, err := s.db().Query(context.Background(),
		`select sku, name, monthly_paise, quarterly_paise, annual_paise, status from product_pricing order by sku`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []products.Product
	for rows.Next() {
		var p products.Product
		var sku, status string
		if err := rows.Scan(&sku, &p.Name, &p.MonthlyPaise, &p.QuarterlyPaise, &p.AnnualPaise, &status); err != nil {
			return nil, err
		}
		p.SKU = products.SKU(sku)
		p.Status = products.Status(status)
		out = append(out, p)
	}
	return out, rows.Err()
}

// SetPrice upserts one product's price/status (admin).
func (s *PostgresStore) SetPrice(p products.Product) error {
	_, err := s.db().Exec(context.Background(),
		`insert into product_pricing (sku, name, monthly_paise, quarterly_paise, annual_paise, status, updated_at)
		 values ($1,$2,$3,$4,$5,$6,now())
		 on conflict (sku) do update set
		   name=excluded.name, monthly_paise=excluded.monthly_paise, quarterly_paise=excluded.quarterly_paise,
		   annual_paise=excluded.annual_paise, status=excluded.status, updated_at=now()`,
		string(p.SKU), p.Name, p.MonthlyPaise, p.QuarterlyPaise, p.AnnualPaise, string(p.Status))
	return err
}

// SeedTestEntitlements adds the given pillars in test state. Idempotent and
// non-destructive — `on conflict do nothing` never downgrades an active product.
func (s *PostgresStore) SeedTestEntitlements(workspaceID string, skus []products.SKU) error {
	ctx := context.Background()
	for _, sku := range skus {
		if _, err := s.db().Exec(ctx,
			`insert into workspace_products (workspace_id, sku, state)
			 values ($1,$2,'test') on conflict (workspace_id, sku) do nothing`,
			workspaceID, string(sku)); err != nil {
			return err
		}
	}
	return nil
}

// Entitlements returns every entitlement row for a workspace.
func (s *PostgresStore) Entitlements(workspaceID string) ([]products.Entitlement, error) {
	rows, err := s.db().Query(context.Background(),
		`select sku, state, period, current_period_end, razorpay_subscription_id, razorpay_order_id, cancel_at_period_end
		   from workspace_products where workspace_id=$1 order by sku`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []products.Entitlement
	for rows.Next() {
		var e products.Entitlement
		var sku, state string
		var end *time.Time
		if err := rows.Scan(&sku, &state, &e.Period, &end, &e.RazorpaySubscriptionID, &e.RazorpayOrderID, &e.CancelAtPeriodEnd); err != nil {
			return nil, err
		}
		e.SKU = products.SKU(sku)
		e.State = products.State(state)
		if end != nil {
			e.CurrentPeriodEnd = end.Format(time.RFC3339)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// periodEnd parses an RFC3339 period end; "" (or unparseable) is NULL — no
// expiry / lifetime grant.
func periodEnd(v string) *time.Time {
	if v == "" {
		return nil
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return &t
	}
	return nil
}

// setEntitlementSQL upserts every column of one (workspace, sku) entitlement.
const setEntitlementSQL = `insert into workspace_products
	   (workspace_id, sku, state, period, current_period_end,
	    razorpay_subscription_id, razorpay_order_id, cancel_at_period_end, updated_at)
	 values ($1,$2,$3,$4,$5,$6,$7,$8,now())
	 on conflict (workspace_id, sku) do update set
	   state=excluded.state, period=excluded.period,
	   current_period_end=excluded.current_period_end,
	   razorpay_subscription_id=excluded.razorpay_subscription_id,
	   razorpay_order_id=excluded.razorpay_order_id,
	   cancel_at_period_end=excluded.cancel_at_period_end, updated_at=now()`

func setEntitlementArgs(workspaceID string, e products.Entitlement) []any {
	return []any{workspaceID, string(e.SKU), string(e.State), e.Period, periodEnd(e.CurrentPeriodEnd),
		e.RazorpaySubscriptionID, e.RazorpayOrderID, e.CancelAtPeriodEnd}
}

// SetEntitlement upserts one (workspace, sku) entitlement, every column.
func (s *PostgresStore) SetEntitlement(workspaceID string, e products.Entitlement) error {
	_, err := s.db().Exec(context.Background(), setEntitlementSQL, setEntitlementArgs(workspaceID, e)...)
	return err
}

// SetEntitlementIf is SetEntitlement only while the row's subscription id is empty
// or expectSub; otherwise products.ErrAutopayRunning, nothing written.
func (s *PostgresStore) SetEntitlementIf(workspaceID string, e products.Entitlement, expectSub string) error {
	tag, err := s.db().Exec(context.Background(),
		setEntitlementSQL+` where workspace_products.razorpay_subscription_id in ('', $9)`,
		append(setEntitlementArgs(workspaceID, e), expectSub)...)
	if err != nil {
		return notFoundIfBadRef(err, products.ErrWorkspaceNotFound)
	}
	if tag.RowsAffected() == 0 {
		return products.ErrAutopayRunning
	}
	return nil
}

// SetEntitlementLinked writes every column of the row still linked to subID
// (strict: never a row with no subscription); products.ErrAutopayRunning, with
// nothing written, when no row is. It never clears cancel_at_period_end: a late
// or retried event of a subscription the owner already cancelled at the cycle
// end must not make the row look like it still renews.
func (s *PostgresStore) SetEntitlementLinked(workspaceID string, e products.Entitlement, subID string) error {
	tag, err := s.db().Exec(context.Background(),
		`update workspace_products set
		   state=$3, period=$4, current_period_end=$5, razorpay_subscription_id=$6,
		   razorpay_order_id=$7, cancel_at_period_end = cancel_at_period_end or $8, updated_at=now()
		 where workspace_id=$1 and sku=$2 and razorpay_subscription_id=$9 and $9 <> ''`,
		append(setEntitlementArgs(workspaceID, e), subID)...)
	if err != nil {
		return notFoundIfBadRef(err, products.ErrWorkspaceNotFound)
	}
	if tag.RowsAffected() == 0 {
		return products.ErrAutopayRunning
	}
	return nil
}

// AdjustEntitlement upserts state/period/current_period_end. A running monthly
// autopay keeps its Razorpay subscription link (the webhook finds the row by
// it) when the write keeps it active, monthly and dated (products.KeepsAutopay). A row
// whose autopay was already cancelled is unlinked: a later event of that old
// subscription (completed, cancelled, halted) must not cancel or degrade the
// grant. Any other write over a RUNNING subscription is refused with
// products.ErrAutopayRunning and writes nothing: the subscription must be
// cancelled at Razorpay first (products.Entitlements), or it keeps charging.
func (s *PostgresStore) AdjustEntitlement(workspaceID string, e products.Entitlement) error {
	return adjustEntitlement(context.Background(), s.db(), workspaceID, e)
}

func adjustEntitlement(ctx context.Context, q dbtx, workspaceID string, e products.Entitlement) error {
	tag, err := q.Exec(ctx,
		`insert into workspace_products (workspace_id, sku, state, period, current_period_end, updated_at)
		 values ($1,$2,$3,$4,$5,now())
		 on conflict (workspace_id, sku) do update set
		   state=excluded.state, period=excluded.period,
		   current_period_end=excluded.current_period_end,
		   razorpay_subscription_id = case when excluded.period <> $6 or workspace_products.cancel_at_period_end
		                                   then '' else workspace_products.razorpay_subscription_id end,
		   cancel_at_period_end = false,
		   updated_at=now()
		 where workspace_products.razorpay_subscription_id = ''
		    or workspace_products.cancel_at_period_end
		    or (excluded.state = $7 and excluded.period = $6 and workspace_products.period = $6
		        and excluded.current_period_end is not null)`,
		workspaceID, string(e.SKU), string(e.State), e.Period, periodEnd(e.CurrentPeriodEnd),
		products.PeriodMonthly, string(products.StateActive))
	if err != nil {
		return notFoundIfBadRef(err, products.ErrWorkspaceNotFound)
	}
	if tag.RowsAffected() == 0 {
		return products.ErrAutopayRunning
	}
	return nil
}

// RemoveEntitlement hard-deletes a (workspace, sku) row. Deleting a row that
// doesn't exist in a real workspace is a no-op; an unknown workspace is
// ErrWorkspaceNotFound.
func (s *PostgresStore) RemoveEntitlement(workspaceID string, sku products.SKU) error {
	var found bool
	err := s.db().QueryRow(context.Background(),
		`with ws as (select id from workspaces where id=$1),
		      gone as (delete from workspace_products
		                where workspace_id in (select id from ws) and sku=$2)
		 select exists (select 1 from ws)`,
		workspaceID, string(sku)).Scan(&found)
	if err != nil {
		return notFoundIfBadRef(err, products.ErrWorkspaceNotFound)
	}
	if !found {
		return products.ErrWorkspaceNotFound
	}
	return nil
}

// SetSubscriptionState updates only the row still linked to subID (strict
// compare): state when non-empty; unlink clears the subscription id and
// cancel_at_period_end. products.ErrAutopayRunning when no row matches.
func (s *PostgresStore) SetSubscriptionState(workspaceID string, sku products.SKU, subID string, state products.State, unlink bool) error {
	tag, err := s.db().Exec(context.Background(),
		`update workspace_products set
		   state = coalesce(nullif($4, ''), state),
		   razorpay_subscription_id = case when $5 then '' else razorpay_subscription_id end,
		   cancel_at_period_end = case when $5 then false else cancel_at_period_end end,
		   updated_at = now()
		 where workspace_id = $1 and sku = $2 and razorpay_subscription_id = $3 and $3 <> ''`,
		workspaceID, string(sku), subID, string(state), unlink)
	if err != nil {
		return notFoundIfBadRef(err, products.ErrWorkspaceNotFound)
	}
	if tag.RowsAffected() == 0 {
		return products.ErrAutopayRunning
	}
	return nil
}

// MarkCancelAtPeriodEnd sets cancel_at_period_end on the row still linked to
// subID (strict compare, nothing else written): the owner's cancel at the
// cycle end. products.ErrAutopayRunning when the row moved off subID (a newer
// purchase linked meanwhile), with nothing written.
func (s *PostgresStore) MarkCancelAtPeriodEnd(workspaceID string, sku products.SKU, subID string) error {
	tag, err := s.db().Exec(context.Background(),
		`update workspace_products set cancel_at_period_end = true, updated_at = now()
		 where workspace_id = $1 and sku = $2 and razorpay_subscription_id = $3 and $3 <> ''`,
		workspaceID, string(sku), subID)
	if err != nil {
		return notFoundIfBadRef(err, products.ErrWorkspaceNotFound)
	}
	if tag.RowsAffected() == 0 {
		return products.ErrAutopayRunning
	}
	return nil
}

// RemoveEntitlementIf is RemoveEntitlement only while the row's subscription
// id is empty or expectSub; otherwise products.ErrAutopayRunning, nothing deleted.
// A missing row is a no-op.
func (s *PostgresStore) RemoveEntitlementIf(workspaceID string, sku products.SKU, expectSub string) error {
	var found, existed, deleted bool
	err := s.db().QueryRow(context.Background(),
		`with ws as (select id from workspaces where id=$1),
		      gone as (delete from workspace_products
		                where workspace_id in (select id from ws) and sku=$2
		                  and razorpay_subscription_id in ('', $3)
		            returning 1)
		 select exists (select 1 from ws),
		        exists (select 1 from workspace_products where workspace_id in (select id from ws) and sku=$2),
		        exists (select 1 from gone)`,
		workspaceID, string(sku), expectSub).Scan(&found, &existed, &deleted)
	switch {
	case err != nil:
		return notFoundIfBadRef(err, products.ErrWorkspaceNotFound)
	case !found:
		return products.ErrWorkspaceNotFound
	case existed && !deleted:
		return products.ErrAutopayRunning
	}
	return nil
}

// EntitledTo reports whether the workspace may use sku's LIVE features — an
// active (or in-grace past_due) row for any SKU in products.Satisfies(sku).
// past_due counts as live so a lapsed customer keeps serving through the grace
// window (P-D8); ProcessLapses flips it to canceled (not live) once grace expires.
// A free trial stops being live at its current_period_end (liveEntitlementSQL).
func (s *PostgresStore) EntitledTo(workspaceID string, sku products.SKU) (bool, error) {
	return s.entitledTo(context.Background(), workspaceID, sku)
}

func (s *PostgresStore) entitledTo(ctx context.Context, workspaceID string, sku products.SKU) (bool, error) {
	var ok bool
	err := s.db().QueryRow(ctx,
		`select exists (
		   select 1 from workspace_products wp
		    where wp.workspace_id=$1 and `+liveEntitlementSQL("wp")+` and wp.sku = any($2))`,
		workspaceID, skuStrings(products.Satisfies(sku))).Scan(&ok)
	return ok, err
}

// liveEntitlementSQL is the one SQL predicate for "this workspace_products row is
// live": active or in-grace past_due, and a free trial only until its end. The
// end check makes a trial stop at current_period_end instead of when the hourly
// ProcessLapses next runs; paid terms keep their state-only meaning (grace is
// ProcessLapses' job). alias must be the table alias, so the columns never bind
// to a subquery's own columns.
func liveEntitlementSQL(alias string) string {
	return "(" + alias + ".state in ('active','past_due') and not (" + alias + ".period = '" + products.PeriodTrial +
		"' and " + alias + ".current_period_end is not null and " + alias + ".current_period_end <= now()))"
}

func skuStrings(skus []products.SKU) []string {
	out := make([]string, len(skus))
	for i, s := range skus {
		out[i] = string(s)
	}
	return out
}

// ProcessLapses advances the entitlement lifecycle (run periodically): a free
// trial (period 'trial') past its end -> canceled at once (no grace, and the
// row keeps its period + end so "trial ended on" stays readable); any other
// active product whose paid period has ended -> past_due (grace begins); a
// past_due product past the grace window -> canceled (no longer live). Lifetime
// grants (NULL current_period_end — e.g. the grandfathered workspaces) never lapse.
func (s *PostgresStore) ProcessLapses(graceDays int) error {
	ctx := context.Background()
	if _, err := s.db().Exec(ctx,
		`update workspace_products set state='canceled', updated_at=now()
		   where state='active' and period=$1
		     and current_period_end is not null and current_period_end < now()`, products.PeriodTrial); err != nil {
		return err
	}
	if _, err := s.db().Exec(ctx,
		`update workspace_products set state='past_due', updated_at=now()
		   where state='active' and period<>$1
		     and current_period_end is not null and current_period_end < now()`, products.PeriodTrial); err != nil {
		return err
	}
	_, err := s.db().Exec(ctx,
		`update workspace_products set state='canceled', updated_at=now()
		   where state='past_due' and current_period_end is not null
		     and current_period_end < now() - make_interval(days => $1)`, graceDays)
	return err
}

// LogBilling appends a ledger entry.
func (s *PostgresStore) LogBilling(workspaceID string, ev products.BillingEvent) error {
	_, err := s.db().Exec(context.Background(),
		`insert into billing_events (workspace_id, sku, kind, amount_paise, period, razorpay_ref)
		 values ($1,$2,$3,$4,$5,$6)`,
		workspaceID, string(ev.SKU), ev.Kind, ev.AmountPaise, ev.Period, ev.RazorpayRef)
	return err
}

// BillingHistory returns a workspace's ledger newest-first (admin view).
func (s *PostgresStore) BillingHistory(workspaceID string) ([]products.BillingRecord, error) {
	rows, err := s.db().Query(context.Background(),
		`select sku, kind, amount_paise, period, created_at, razorpay_ref
		   from billing_events where workspace_id=$1 order by created_at desc limit 100`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []products.BillingRecord
	for rows.Next() {
		var r products.BillingRecord
		var at time.Time
		if err := rows.Scan(&r.SKU, &r.Kind, &r.AmountPaise, &r.Period, &at, &r.RazorpayRef); err != nil {
			return nil, err
		}
		r.CreatedAt = at.Format(time.RFC3339)
		out = append(out, r)
	}
	return out, rows.Err()
}
