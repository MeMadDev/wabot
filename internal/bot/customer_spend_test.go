package bot

import (
	"context"
	"testing"

	"github.com/memaddev/wabot/internal/petshop"
)

func TestCountsAsSpend(t *testing.T) {
	counter := func(status, pay string) Order {
		return Order{Source: petshop.OrderSource, Status: status, PaymentStatus: pay}
	}
	cases := []struct {
		name       string
		o          Order
		spend, due bool
	}{
		{"counter paid", counter(petshop.OrderStatus, "paid"), true, false},
		{"counter due", counter(petshop.OrderStatus, "unpaid"), true, true},
		{"counter voided paid", counter(petshop.OrderVoidStatus, "paid"), false, false},
		{"counter voided due", counter(petshop.OrderVoidStatus, "unpaid"), false, false},
		{"web paid", Order{Source: "web", Status: "pending", PaymentStatus: "paid"}, true, false},
		{"web unpaid", Order{Source: "web", Status: "pending", PaymentStatus: "unpaid"}, false, false},
		{"web paid cancelled (unchanged rule)", Order{Source: "web", Status: "cancelled", PaymentStatus: "paid"}, true, false},
	}
	for _, c := range cases {
		if got := countsAsSpend(c.o); got != c.spend {
			t.Errorf("%s: countsAsSpend = %v, want %v", c.name, got, c.spend)
		}
		if got := counterBillDue(c.o); got != c.due {
			t.Errorf("%s: counterBillDue = %v, want %v", c.name, got, c.due)
		}
	}
}

// DB-gated: the Customers list and the 360 profile agree on total spent / due
// (spendSQL ≡ countsAsSpend, dueSQL ≡ counterBillDue), and the rollup matches.
func TestCustomerTotalsCountDueBills(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	ws, _ := verticalFixture(t, s, "919813100001")
	const phone = "919813100002"

	bill := func(key string, pay petshop.Payment, paise int64) CounterBill {
		in := counterInput(key, phone, false, OrderItem{ProductID: 1, Name: "Food", Qty: 1, AmountEach: paise, Kind: "product"})
		in.Payment = pay
		b, _, err := s.CreateCounterBill(ctx, ws, in)
		if err != nil {
			t.Fatalf("bill %s: %v", key, err)
		}
		return b
	}
	bill("paid", petshop.PaymentCash, 100_00)
	bill("due", petshop.PaymentDue, 250_00)
	voidedDue := bill("voided-due", petshop.PaymentDue, 1_000_00)
	voidedPaid := bill("voided-paid", petshop.PaymentUPI, 2_000_00)
	for _, b := range []CounterBill{voidedDue, voidedPaid} {
		if _, err := s.VoidCounterBill(ctx, ws, b.Order.ID, petshop.UndoWindow); err != nil {
			t.Fatalf("void: %v", err)
		}
	}
	// An abandoned online checkout for the same customer is not spend.
	if _, err := s.pool.Exec(ctx, `insert into orders (workspace_id, source, amount, payment_status, customer_profile_id)
		values ($1, 'web', 500000, 'unpaid', $2)`, ws, voidedDue.ProfileID); err != nil {
		t.Fatalf("web order: %v", err)
	}

	const wantSpent, wantDue = 350_00, 250_00
	// Pets mode: the counter bills; the abandoned web order is Products mode.
	list, err := s.ListCustomersByWorkspace(ws, VerticalPetShop)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, c := range list {
		if c.Phone == phone {
			found = true
			if c.TotalSpent != wantSpent || c.TotalDue != wantDue || c.Orders != 4 {
				t.Errorf("list row: spent %d due %d orders %d, want %d / %d / 4", c.TotalSpent, c.TotalDue, c.Orders, wantSpent, wantDue)
			}
		}
	}
	if !found {
		t.Fatalf("customer %s not in list %+v", phone, list)
	}
	prof, err := s.GetCustomerByPhone(ws, VerticalPetShop, phone)
	if err != nil || prof.TotalSpent != wantSpent || prof.TotalDue != wantDue {
		t.Fatalf("360: spent %d due %d (%v), want %d / %d", prof.TotalSpent, prof.TotalDue, err, wantSpent, wantDue)
	}
	if err := s.rollupProfiles(ctx, ws); err != nil {
		t.Fatal(err)
	}
	p, err := s.GetProfileByPhone(ws, phone)
	if err != nil || p.TotalSpentPaise != wantSpent {
		t.Fatalf("rollup total_spent_paise = %d (%v), want %d", p.TotalSpentPaise, err, wantSpent)
	}
}
