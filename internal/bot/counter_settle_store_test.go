package bot

import (
	"context"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/petshop"
)

// DB-gated: concurrent settles of one due bill — exactly one writes, the rest replay it.
func TestSettleCounterBillConcurrent(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	ws, _ := verticalFixture(t, s, "919813200001")
	in := counterInput("due-1", "919813200002", false)
	in.Payment = petshop.PaymentDue
	b, _, err := s.CreateCounterBill(ctx, ws, in)
	if err != nil {
		t.Fatal(err)
	}
	const n = 6
	type res struct {
		replayed bool
		via      string
		err      error
	}
	out := make(chan res, n)
	for i := range n {
		method := petshop.PaymentCash
		if i%2 == 1 {
			method = petshop.PaymentUPI
		}
		go func() {
			got, replayed, err := s.SettleCounterBill(ctx, ws, b.Order.ID, method, time.Time{}) // "now", as the API sends it
			out <- res{replayed, got.PaidVia, err}
		}()
	}
	writes, via := 0, ""
	for range n {
		r := <-out
		if r.err != nil {
			t.Fatalf("settle: %v", r.err)
		}
		if !r.replayed {
			writes++
		}
		if via != "" && r.via != via {
			t.Fatalf("settlements disagree: %q vs %q", via, r.via)
		}
		via = r.via
	}
	if writes != 1 {
		t.Fatalf("%d settles wrote, want 1", writes)
	}
}

// DB-gated: a client-given paid_at is kept and may not precede the bill; no
// paid_at is stamped with the database clock.
func TestSettleCounterBillPaidAt(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	ws, _ := verticalFixture(t, s, "919813200011")
	due := func(ref string) CounterBill {
		in := counterInput(ref, "919813200012", false)
		in.Payment = petshop.PaymentDue
		b, _, err := s.CreateCounterBill(ctx, ws, in)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	b := due("due-paid-at-1")
	if _, _, err := s.SettleCounterBill(ctx, ws, b.Order.ID, petshop.PaymentCash, time.Now().Add(-time.Hour)); err != petshop.ErrPaidBeforeBill {
		t.Fatalf("paid an hour before the bill: err = %v, want ErrPaidBeforeBill", err)
	}
	given := time.Now().Add(time.Minute).Truncate(time.Second)
	got, _, err := s.SettleCounterBill(ctx, ws, b.Order.ID, petshop.PaymentUPI, given)
	if err != nil {
		t.Fatal(err)
	}
	if got.PaidAt == nil || !got.PaidAt.Equal(given) {
		t.Fatalf("paid_at = %v, want the given %v", got.PaidAt, given)
	}
	b2 := due("due-paid-at-2")
	got, _, err = s.SettleCounterBill(ctx, ws, b2.Order.ID, petshop.PaymentCash, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	created, _ := time.Parse(time.RFC3339, b2.Order.CreatedAt)
	if got.PaidAt == nil || got.PaidAt.Before(created) {
		t.Fatalf("paid_at = %v, want the DB's now (not before the bill at %v)", got.PaidAt, b2.Order.CreatedAt)
	}
}
