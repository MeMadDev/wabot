package bot

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/products"
)

// Live Postgres test for the WhatsApp allowance + message packs + billing intents.
// Skipped without DATABASE_URL — point it at the local docker Postgres, never prod.
func TestWhatsAppAllowanceStoreLive(t *testing.T) {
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
	var wsID, otherWS string
	for _, p := range []*string{&wsID, &otherWS} {
		if err := s.pool.QueryRow(ctx,
			`insert into workspaces (owner_id, name) values (gen_random_uuid(), 'itest-quota') returning id`).Scan(p); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { _, _ = s.pool.Exec(ctx, `delete from workspaces where id = any($1)`, []string{wsID, otherWS}) })

	// 1. A fresh workspace is not live: testing only.
	a, err := s.WhatsAppAllowance(wsID)
	if err != nil {
		t.Fatal(err)
	}
	if a.Live || a.Used != 0 || a.Limit() != IncludedMonthlyMessages || !errors.Is(a.Check(1), ErrWhatsAppNotLive) {
		t.Fatalf("fresh workspace: %+v", a)
	}

	// 2. Admin go-live grant (no period end) makes it live.
	if err := s.SetEntitlement(wsID, products.Entitlement{SKU: products.WhatsApp, State: products.StateActive}); err != nil {
		t.Fatal(err)
	}
	if a, _ = s.WhatsAppAllowance(wsID); !a.Live || a.Check(1) != nil {
		t.Fatalf("after grant: %+v", a)
	}
	// all_access counts too; canceled doesn't.
	if err := s.SetEntitlement(otherWS, products.Entitlement{SKU: products.AllAccess, State: products.StateActive}); err != nil {
		t.Fatal(err)
	}
	if b, _ := s.WhatsAppAllowance(otherWS); !b.Live {
		t.Fatal("all_access must make WhatsApp live")
	}
	if err := s.SetEntitlement(otherWS, products.Entitlement{SKU: products.AllAccess, State: products.StateCanceled}); err != nil {
		t.Fatal(err)
	}
	if b, _ := s.WhatsAppAllowance(otherWS); b.Live {
		t.Fatal("canceled plan must not be live")
	}

	// 3. Counting reaches the limit; last month's usage doesn't count.
	if err := s.RecordWhatsAppSends(wsID, IncludedMonthlyMessages-1); err != nil {
		t.Fatal(err)
	}
	if err := s.recordWhatsAppSendsAt(wsID, 500, time.Now().AddDate(0, -1, 0)); err != nil {
		t.Fatal(err)
	}
	if a, _ = s.WhatsAppAllowance(wsID); a.Used != IncludedMonthlyMessages-1 || a.Check(1) != nil {
		t.Fatalf("one message left: %+v", a)
	}
	_ = s.RecordWhatsAppSends(wsID, 1)
	if a, _ = s.WhatsAppAllowance(wsID); !errors.Is(a.Check(1), ErrMessageLimitReached) {
		t.Fatalf("at the limit: %+v", a)
	}

	// 4. A pack lifts it; the same ref never credits twice (verify + webhook).
	added, err := s.AddMessagePack(wsID, MessagePackSize, MessagePackPricePaise, "purchase", "order_itest_"+wsID)
	if err != nil || !added {
		t.Fatalf("add pack: added=%v err=%v", added, err)
	}
	if again, _ := s.AddMessagePack(wsID, MessagePackSize, MessagePackPricePaise, "purchase", "order_itest_"+wsID); again {
		t.Fatal("same ref credited twice")
	}
	if a, _ = s.WhatsAppAllowance(wsID); a.Extra != MessagePackSize || a.Remaining() != MessagePackSize || a.Check(1) != nil {
		t.Fatalf("after one pack: %+v", a)
	}
	if _, err := s.AddMessagePack(wsID, 0, 0, "admin", "admin_zero_"+wsID); err == nil {
		t.Fatal("zero-message pack must be rejected")
	}

	// 5. Billing intents round-trip; an unknown id is ErrNoBillingIntent.
	in := BillingIntent{RazorpayID: "order_intent_" + wsID, WorkspaceID: wsID, Kind: "plan", SKU: "whatsapp", Period: "yearly", AmountPaise: 1234500}
	if err := s.SaveBillingIntent(in); err != nil {
		t.Fatal(err)
	}
	got, err := s.BillingIntent(in.RazorpayID)
	if err != nil || got != in {
		t.Fatalf("intent round-trip: %+v err=%v", got, err)
	}
	if _, err := s.BillingIntent("order_missing"); !errors.Is(err, ErrNoBillingIntent) {
		t.Fatalf("missing intent: %v", err)
	}
	_, _ = s.pool.Exec(ctx, `delete from billing_intents where razorpay_id=$1`, in.RazorpayID)
}
