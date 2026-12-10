package httpapi

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/petshop"
)

// DB-gated tests for POST /api/pet/bills/{id}/payment (settle a due bill).
// LOCAL test Postgres only.

func petStoreBillPaid(t *testing.T, pg *bot.PostgresStore, ws, phone string, pay petshop.Payment) bot.CounterBill {
	t.Helper()
	in := bot.CounterBillInput{OrderID: petshop.NewID(), IdempotencyKey: petshop.NewID(), Phone: phone, Name: "Asha",
		Items:       []bot.OrderItem{{Name: "Food", Qty: 1, AmountEach: 25000, Price: "₹250", Kind: "product"}},
		AmountPaise: 25000, Payment: pay}
	b, _, err := pg.CreateCounterBill(context.Background(), ws, in)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestPetSettleDueBill(t *testing.T) {
	s, pg := knowledgeServer(t)
	ws, other := petWorkspace(t, pg, true), petWorkspace(t, pg, true)
	get := func(id string) billJSON {
		t.Helper()
		var out billJSON
		decodeInto(t, petCall(s, ws, http.MethodGet, "/pet/bills/"+id, nil), &out)
		return out
	}
	due := petStoreBillPaid(t, pg, ws, "919820077701", petshop.PaymentDue)
	petExec(t, `update orders set created_at = now() - interval '2 days' where id=$1`, due.Order.ID) // bought on credit 2 days ago
	due.Order.CreatedAt = get(due.Order.ID).CreatedAt
	cash := petStoreBillPaid(t, pg, ws, "919820077701", petshop.PaymentCash)
	voided := petStoreBillPaid(t, pg, ws, "919820077702", petshop.PaymentDue)
	petExec(t, `update orders set status=$2 where id=$1`, voided.Order.ID, petshop.OrderVoidStatus)

	call := func(wsID, id string, body any) (int, billJSON, string) {
		t.Helper()
		w := petCall(s, wsID, http.MethodPost, "/pet/bills/"+id+"/payment", body)
		var out billJSON
		if w.Code == http.StatusOK {
			decodeInto(t, w, &out)
		}
		var e struct{ Code string }
		if w.Code != http.StatusOK {
			decodeInto(t, w, &e)
		}
		return w.Code, out, e.Code
	}

	// Before: the due bill reads Due ₹250; the cash bill reads paid at creation.
	if b := get(due.Order.ID); b.DuePaise != 25000 || b.Due != "₹250" || b.PaidAt != nil || b.PaidVia != nil || b.PaidLater {
		t.Fatalf("due bill before = %+v", b)
	}
	if b := get(cash.Order.ID); b.DuePaise != 0 || b.PaidAt == nil || *b.PaidAt != b.CreatedAt ||
		b.PaidVia == nil || *b.PaidVia != "cash" || b.PaidLater {
		t.Fatalf("cash bill = %+v", b)
	}

	created, _ := time.Parse(time.RFC3339, due.Order.CreatedAt)
	for name, body := range map[string]any{
		"bad method":      map[string]any{"method": "card"},
		"due as method":   map[string]any{"method": "due"},
		"future":          map[string]any{"method": "upi", "paid_at": time.Now().Add(time.Hour).Format(time.RFC3339)},
		"before the bill": map[string]any{"method": "upi", "paid_at": created.Add(-time.Hour).Format(time.RFC3339)},
	} {
		if code, _, ec := call(ws, due.Order.ID, body); code != http.StatusBadRequest || ec != petCodeInvalid {
			t.Errorf("%s: %d %q, want 400 invalid", name, code, ec)
		}
	}
	for name, c := range map[string]struct {
		ws, id string
		status int
		code   string
	}{
		"cash bill":         {ws, cash.Order.ID, http.StatusConflict, petCodeBillNotDue},
		"cancelled bill":    {ws, voided.Order.ID, http.StatusConflict, petCodeBillCancelled},
		"another workspace": {other, due.Order.ID, http.StatusNotFound, petCodeNotFound},
		"not a uuid":        {ws, "nope", http.StatusNotFound, petCodeNotFound},
		"no such bill":      {ws, "00000000-0000-4000-8000-000000000000", http.StatusNotFound, petCodeNotFound},
	} {
		if code, _, ec := call(c.ws, c.id, map[string]any{"method": "cash"}); code != c.status || ec != c.code {
			t.Errorf("%s: %d %q, want %d %q", name, code, ec, c.status, c.code)
		}
	}

	paidAt := time.Now().Add(-24 * time.Hour).UTC().Truncate(time.Second) // paid yesterday
	code, b, _ := call(ws, due.Order.ID, map[string]any{"method": "upi", "paid_at": paidAt.Format(time.RFC3339)})
	if code != http.StatusOK || b.Replayed || b.PaymentStatus != "paid" || b.Payment != "due" || b.DuePaise != 0 ||
		b.PaidAt == nil || *b.PaidAt != paidAt.Format(time.RFC3339) || b.PaidVia == nil || *b.PaidVia != "upi" || !b.PaidLater {
		t.Fatalf("settle = %d %+v", code, b)
	}
	// A retried tap: 200 replayed, the first settlement kept.
	code, b, _ = call(ws, due.Order.ID, map[string]any{"method": "cash"})
	if code != http.StatusOK || !b.Replayed || b.PaidVia == nil || *b.PaidVia != "upi" || *b.PaidAt != paidAt.Format(time.RFC3339) {
		t.Fatalf("replay = %d %+v", code, b)
	}
	if g := get(due.Order.ID); g.PaidVia == nil || *g.PaidVia != "upi" || !g.PaidLater || g.Replayed {
		t.Fatalf("get after settle = %+v", g)
	}

	// Nothing was queued or sent for the customer.
	var queued, sent int
	pool := petPool(t)
	if err := pool.QueryRow(context.Background(), `select
		(select count(*) from scheduled_messages where workspace_id=$1),
		(select count(*) from messages m join bots b on b.id = m.bot_id where b.workspace_id=$1 and m.direction='out')`,
		ws).Scan(&queued, &sent); err != nil {
		t.Fatal(err)
	}
	if queued != 0 || sent != 0 {
		t.Fatalf("settle queued %d / sent %d messages", queued, sent)
	}

	// The customer's total due drops; total spent stays the same.
	prof, err := pg.GetCustomerByPhone(ws, bot.VerticalPetShop, "919820077701")
	if err != nil || prof.TotalSpent != 50000 || prof.TotalDue != 0 {
		t.Fatalf("customer after settle: spent %d due %d (%v)", prof.TotalSpent, prof.TotalDue, err)
	}
}
