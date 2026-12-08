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
		if _, err := s.pool.Exec(ctx,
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
	rows, err := s.pool.Query(context.Background(),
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
	_, err := s.pool.Exec(context.Background(),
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
		if _, err := s.pool.Exec(ctx,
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
	rows, err := s.pool.Query(context.Background(),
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

// SetEntitlement upserts one (workspace, sku) entitlement. A zero CurrentPeriodEnd
// stores NULL (no expiry / lifetime grant).
func (s *PostgresStore) SetEntitlement(workspaceID string, e products.Entitlement) error {
	var end *time.Time
	if e.CurrentPeriodEnd != "" {
		if t, err := time.Parse(time.RFC3339, e.CurrentPeriodEnd); err == nil {
			end = &t
		}
	}
	_, err := s.pool.Exec(context.Background(),
		`insert into workspace_products
		   (workspace_id, sku, state, period, current_period_end,
		    razorpay_subscription_id, razorpay_order_id, cancel_at_period_end, updated_at)
		 values ($1,$2,$3,$4,$5,$6,$7,$8,now())
		 on conflict (workspace_id, sku) do update set
		   state=excluded.state, period=excluded.period,
		   current_period_end=excluded.current_period_end,
		   razorpay_subscription_id=excluded.razorpay_subscription_id,
		   razorpay_order_id=excluded.razorpay_order_id,
		   cancel_at_period_end=excluded.cancel_at_period_end, updated_at=now()`,
		workspaceID, string(e.SKU), string(e.State), e.Period, end,
		e.RazorpaySubscriptionID, e.RazorpayOrderID, e.CancelAtPeriodEnd)
	return err
}

// RemoveEntitlement hard-deletes a (workspace, sku) row.
func (s *PostgresStore) RemoveEntitlement(workspaceID string, sku products.SKU) error {
	_, err := s.pool.Exec(context.Background(),
		`delete from workspace_products where workspace_id=$1 and sku=$2`,
		workspaceID, string(sku))
	return err
}

// EntitledTo reports whether the workspace may use sku's LIVE features — an
// active (or in-grace past_due) row for sku, or for All-Access when sku is a
// pillar (a vertical service like pet_shop is sold separately). past_due counts
// as live so a lapsed customer keeps serving through the grace window (P-D8);
// ProcessLapses flips it to canceled (not live) once grace expires.
func (s *PostgresStore) EntitledTo(workspaceID string, sku products.SKU) (bool, error) {
	return s.entitledTo(context.Background(), workspaceID, sku)
}

func (s *PostgresStore) entitledTo(ctx context.Context, workspaceID string, sku products.SKU) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx,
		`select exists (
		   select 1 from workspace_products
		    where workspace_id=$1 and state in ('active','past_due')
		      and (sku=$2 or (sku='all_access' and $3)))`,
		workspaceID, string(sku), products.IsPillar(sku)).Scan(&ok)
	return ok, err
}

// ProcessLapses advances the entitlement lifecycle (run periodically): an active
// product whose paid period has ended -> past_due (grace begins); a past_due
// product past the grace window -> canceled (no longer live). Lifetime grants
// (NULL current_period_end — e.g. the grandfathered workspaces) never lapse.
func (s *PostgresStore) ProcessLapses(graceDays int) error {
	ctx := context.Background()
	if _, err := s.pool.Exec(ctx,
		`update workspace_products set state='past_due', updated_at=now()
		   where state='active' and current_period_end is not null and current_period_end < now()`); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx,
		`update workspace_products set state='canceled', updated_at=now()
		   where state='past_due' and current_period_end is not null
		     and current_period_end < now() - make_interval(days => $1)`, graceDays)
	return err
}

// LogBilling appends a ledger entry.
func (s *PostgresStore) LogBilling(workspaceID string, ev products.BillingEvent) error {
	_, err := s.pool.Exec(context.Background(),
		`insert into billing_events (workspace_id, sku, kind, amount_paise, period, razorpay_ref)
		 values ($1,$2,$3,$4,$5,$6)`,
		workspaceID, string(ev.SKU), ev.Kind, ev.AmountPaise, ev.Period, ev.RazorpayRef)
	return err
}

// BillingHistory returns a workspace's ledger newest-first (admin view).
func (s *PostgresStore) BillingHistory(workspaceID string) ([]products.BillingRecord, error) {
	rows, err := s.pool.Query(context.Background(),
		`select sku, kind, amount_paise, period, created_at
		   from billing_events where workspace_id=$1 order by created_at desc limit 100`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []products.BillingRecord
	for rows.Next() {
		var r products.BillingRecord
		var at time.Time
		if err := rows.Scan(&r.SKU, &r.Kind, &r.AmountPaise, &r.Period, &at); err != nil {
			return nil, err
		}
		r.CreatedAt = at.Format(time.RFC3339)
		out = append(out, r)
	}
	return out, rows.Err()
}
