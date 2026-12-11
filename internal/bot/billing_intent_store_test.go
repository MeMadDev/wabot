package bot

import (
	"context"
	"os"
	"testing"

	"github.com/memaddev/wabot/internal/products"
)

// Every PlanApplyStore method runs on the apply's transaction: called inside
// ApplyPlanIntentOnce they work (none reaches the nil pool) and their writes
// commit with the stamp.
func TestPlanApplyStoreMethodsRunInTheTransaction(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL (local test Postgres) to run")
	}
	ctx := context.Background()
	s, err := NewPostgresStore(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	var ws string
	if err := s.pool.QueryRow(ctx,
		`insert into workspaces (owner_id, name) values (gen_random_uuid(), 'itest-plan-apply') returning id`).Scan(&ws); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = s.pool.Exec(ctx, `delete from workspaces where id=$1`, ws) })
	intent := "order_itest_" + ws[:8]
	if err := s.SaveBillingIntent(BillingIntent{RazorpayID: intent, WorkspaceID: ws, Kind: IntentKindPlan,
		SKU: string(products.WhatsApp), Period: "yearly", AmountPaise: 100}); err != nil {
		t.Fatal(err)
	}
	sub := "sub_itest_" + ws[:8]
	linked := products.Entitlement{SKU: products.WhatsApp, State: products.StateActive, Period: products.PeriodMonthly,
		CurrentPeriodEnd: "2030-01-01T00:00:00Z", RazorpaySubscriptionID: sub}
	steps := []struct {
		name string
		run  func(PlanApplyStore) error
	}{
		{"SeedPricing", func(st PlanApplyStore) error { return st.SeedPricing(products.Defaults) }},
		{"Pricing", func(st PlanApplyStore) error { _, err := st.Pricing(); return err }},
		{"SetPrice", func(st PlanApplyStore) error {
			book, err := st.Pricing()
			if err != nil || len(book) == 0 {
				return err
			}
			return st.SetPrice(book[0])
		}},
		{"SeedTestEntitlements", func(st PlanApplyStore) error {
			return st.SeedTestEntitlements(ws, []products.SKU{products.Reviews})
		}},
		{"Entitlements", func(st PlanApplyStore) error { _, err := st.Entitlements(ws); return err }},
		{"SetEntitlement", func(st PlanApplyStore) error { return st.SetEntitlement(ws, linked) }},
		{"SetEntitlementIf", func(st PlanApplyStore) error { return st.SetEntitlementIf(ws, linked, sub) }},
		{"SetEntitlementLinked", func(st PlanApplyStore) error { return st.SetEntitlementLinked(ws, linked, sub) }},
		{"SetSubscriptionState", func(st PlanApplyStore) error {
			return st.SetSubscriptionState(ws, products.WhatsApp, sub, products.StateActive, false)
		}},
		{"AdjustEntitlement", func(st PlanApplyStore) error {
			return st.AdjustEntitlement(ws, products.Entitlement{SKU: products.Marketing, State: products.StateActive})
		}},
		{"RemoveEntitlementIf", func(st PlanApplyStore) error { return st.RemoveEntitlementIf(ws, products.Reviews, "") }},
		{"RemoveEntitlement", func(st PlanApplyStore) error { return st.RemoveEntitlement(ws, products.Marketing) }},
		{"EntitledTo", func(st PlanApplyStore) error { _, err := st.EntitledTo(ws, products.WhatsApp); return err }},
		{"LogBilling", func(st PlanApplyStore) error {
			return st.LogBilling(ws, products.BillingEvent{SKU: products.WhatsApp, Kind: products.KindPurchase, RazorpayRef: "pay_itest"})
		}},
		{"BillingHistory", func(st PlanApplyStore) error { _, err := st.BillingHistory(ws); return err }},
		{"PlanSuperseded", func(st PlanApplyStore) error {
			_, _, err := st.PlanSuperseded(ctx, intent, []products.SKU{products.WhatsApp})
			return err
		}},
		{"PlanPaymentRecorded", func(st PlanApplyStore) error {
			recorded, err := st.PlanPaymentRecorded(ctx, intent, "pay_itest")
			if err == nil && !recorded {
				t.Error("PlanPaymentRecorded does not see the purchase written in the same transaction")
			}
			return err
		}},
		{"writes stay inside the transaction", func(PlanApplyStore) error {
			var seen int
			err := s.pool.QueryRow(ctx, `select count(*) from billing_events where workspace_id=$1 and razorpay_ref='pay_itest'`,
				ws).Scan(&seen)
			if err == nil && seen != 0 {
				t.Error("a write of the apply is visible outside its transaction before the commit")
			}
			return err
		}},
	}
	ran, err := s.ApplyPlanIntentOnce(ctx, intent, func(st PlanApplyStore) (string, error) {
		for _, step := range steps {
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Errorf("%s panicked on the transaction store: %v", step.name, r)
					}
				}()
				if err := step.run(st); err != nil {
					t.Errorf("%s: %v", step.name, err)
				}
			}()
		}
		return IntentApplied, nil
	})
	if err != nil || !ran {
		t.Fatalf("ApplyPlanIntentOnce = %v %v", ran, err)
	}
	var stamped bool
	var history int
	if err := s.pool.QueryRow(ctx,
		`select (select outcome = 'applied' from billing_intents where razorpay_id=$1),
		        (select count(*) from billing_events where workspace_id=$2 and razorpay_ref='pay_itest')`,
		intent, ws).Scan(&stamped, &history); err != nil {
		t.Fatal(err)
	}
	if !stamped || history != 1 {
		t.Fatalf("stamped=%v ledger rows=%d, want the stamp and the in-transaction write committed together", stamped, history)
	}
}

// planApplySlots keeps a share of the pool for everyone else.
func TestPlanApplySlots(t *testing.T) {
	for maxConns, want := range map[int32]int{1: 1, 3: 1, 6: 2, 10: 3, 30: 3} {
		if got := planApplySlots(maxConns); got != want {
			t.Errorf("planApplySlots(%d) = %d, want %d", maxConns, got, want)
		}
	}
}
