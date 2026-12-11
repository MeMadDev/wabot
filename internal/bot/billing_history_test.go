package bot

import (
	"context"
	"os"
	"testing"

	"github.com/memaddev/wabot/internal/products"
)

// The ledger read carries each row's payment id (a refund_owed row names the
// payment to refund) and only the asked workspace's rows.
func TestBillingHistoryCarriesRazorpayRef(t *testing.T) {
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
	newWS := func(name string) string {
		var ws string
		if err := s.pool.QueryRow(ctx,
			`insert into workspaces (owner_id, name) values (gen_random_uuid(), $1) returning id`, name).Scan(&ws); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = s.pool.Exec(ctx, `delete from workspaces where id=$1`, ws) })
		return ws
	}
	mine, other := newWS("itest-ledger-mine"), newWS("itest-ledger-other")
	if err := s.LogBilling(mine, products.BillingEvent{SKU: products.WhatsApp, Kind: products.KindRefundOwed,
		AmountPaise: 99900, Period: products.PeriodMonthly, RazorpayRef: "pay_itest_mine"}); err != nil {
		t.Fatal(err)
	}
	if err := s.LogBilling(other, products.BillingEvent{SKU: products.WhatsApp, Kind: products.KindPurchase,
		AmountPaise: 99900, Period: products.PeriodMonthly, RazorpayRef: "pay_itest_other"}); err != nil {
		t.Fatal(err)
	}

	recs, err := s.BillingHistory(mine)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 1 {
		t.Fatalf("history = %+v, want only this workspace's one row", recs)
	}
	r := recs[0]
	if r.Kind != products.KindRefundOwed || r.RazorpayRef != "pay_itest_mine" || r.AmountPaise != 99900 {
		t.Errorf("refund_owed row = %+v, want its razorpay_ref pay_itest_mine", r)
	}
}
