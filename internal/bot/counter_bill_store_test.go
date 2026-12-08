package bot

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/consent"
	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/petshop"
	"github.com/memaddev/wabot/internal/scheduler"
	"github.com/memaddev/wabot/internal/subjects"
)

// DB-gated tests for counter bills (pet shop slice 2). LOCAL test Postgres only.

func counterInput(key, phone string, receipt bool, items ...OrderItem) CounterBillInput {
	if len(items) == 0 {
		items = []OrderItem{{ProductID: 1, Name: "Food 10kg", Qty: 2, AmountEach: 320000, Price: "₹3,200", Kind: "product"}}
	}
	var total int64
	for _, it := range items {
		total += it.AmountEach * int64(it.Qty)
	}
	in := CounterBillInput{OrderID: petshop.NewID(), IdempotencyKey: key, Phone: phone, Name: "Asha",
		Items: items, AmountPaise: total, Payment: petshop.PaymentUPI}
	if receipt {
		in.Receipt = &scheduler.Message{Kind: petshop.ReceiptKind, Category: consent.CategoryReceipt,
			TemplateKey: "ss_pet_receipt", Payload: json.RawMessage(`{"body_params":["Shop","X","1 Jan 2027","Food ×2","₹6,400"]}`)}
	}
	return in
}

func TestCounterBillCreateIdempotentNoLifecycle(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	ws, _ := verticalFixture(t, s, "919813000001")

	in := counterInput("k-1", "919813000002", true)
	b, replayed, err := s.CreateCounterBill(ctx, ws, in)
	if err != nil || replayed {
		t.Fatalf("create: replayed=%v err=%v", replayed, err)
	}
	o := b.Order
	if o.ID != in.OrderID || o.Source != petshop.OrderSource || o.Status != petshop.OrderStatus ||
		o.PaymentStatus != "paid" || o.PaymentProvider != "upi" || o.Amount != 640000 || o.Subtotal != 640000 ||
		o.CustomerPhone != "919813000002" || o.CustomerName != "Asha" {
		t.Fatalf("order = %+v", o)
	}
	prof, err := s.GetProfileByPhone(ws, "919813000002")
	if err != nil || b.ProfileID != prof.ID || prof.Name != "Asha" {
		t.Fatalf("profile %+v / bill profile %q (%v)", prof, b.ProfileID, err)
	}
	// The receipt rides the same transaction, due once the undo window closes.
	r := b.Receipt
	created, _ := time.Parse(time.RFC3339, o.CreatedAt)
	if r == nil || r.Status != scheduler.StatusPending || r.DedupeKey != petshop.ReceiptDedupeKey(o.ID) ||
		r.CustomerProfileID != prof.ID || r.Category != consent.CategoryReceipt ||
		r.DueAt.Sub(created) < petshop.UndoWindow-time.Second || r.DueAt.Sub(created) > petshop.UndoWindow+time.Second {
		t.Fatalf("receipt = %+v (created %s)", r, created)
	}
	// Every order-lifecycle stage is pre-claimed: no lifecycle message can ever fire.
	for _, ev := range marketing.AutomationEvents {
		if claimed, err := s.ClaimOrderNotification(o.ID, ev); err != nil || claimed {
			t.Fatalf("lifecycle %s claimable=%v err=%v", ev, claimed, err)
		}
	}

	// Same key again (a retried "Send bill"): the first bill, nothing new written.
	again := counterInput("k-1", "919813000002", true)
	b2, replayed, err := s.CreateCounterBill(ctx, ws, again)
	if err != nil || !replayed || b2.Order.ID != o.ID {
		t.Fatalf("replay: id %s replayed=%v err=%v", b2.Order.ID, replayed, err)
	}
	var orders, receipts int
	_ = s.pool.QueryRow(ctx, `select count(*) from orders where workspace_id=$1`, ws).Scan(&orders)
	_ = s.pool.QueryRow(ctx, `select count(*) from scheduled_messages where workspace_id=$1`, ws).Scan(&receipts)
	if orders != 1 || receipts != 1 {
		t.Fatalf("after replay: %d orders, %d receipts", orders, receipts)
	}

	// The same key in another workspace is a different bill; no receipt when nil.
	ws2, _ := verticalFixture(t, s, "919813000003")
	b3, replayed, err := s.CreateCounterBill(ctx, ws2, counterInput("k-1", "919813000002", false))
	if err != nil || replayed || b3.Order.ID == o.ID || b3.Receipt != nil {
		t.Fatalf("other workspace: %+v replayed=%v err=%v", b3, replayed, err)
	}
	if _, err := s.GetCounterBill(ctx, ws2, o.ID); !errors.Is(err, petshop.ErrBillNotFound) {
		t.Fatalf("cross-workspace get err = %v", err)
	}
	if _, err := s.GetCounterBill(ctx, ws, "not-a-uuid"); !errors.Is(err, petshop.ErrBillNotFound) {
		t.Fatalf("bad id err = %v", err)
	}

	hour := time.Now().Add(-time.Hour)
	list, err := s.ListCounterBills(ctx, ws, CounterBillFilter{Since: hour, Limit: 10})
	if err != nil || len(list) != 1 || list[0].Receipt == nil || list[0].ProfileID != prof.ID {
		t.Fatalf("list = %+v err=%v", list, err)
	}
	// Per customer: theirs only; another workspace's or an unknown customer matches nothing.
	for id, want := range map[string]int{prof.ID: 1, b3.ProfileID: 0, "00000000-0000-4000-8000-000000000000": 0} {
		if got, err := s.ListCounterBills(ctx, ws, CounterBillFilter{Since: hour, Limit: 10, CustomerID: id}); err != nil || len(got) != want {
			t.Errorf("bills of customer %s = %d (%v), want %d", id, len(got), err, want)
		}
	}
	// A normal order is never listed as a counter bill.
	if _, err := s.CreateOrder(Order{WorkspaceID: ws, CustomerPhone: "919813000002", Amount: 100}); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.ListCounterBills(ctx, ws, CounterBillFilter{Since: hour, Limit: 10}); len(list) != 1 {
		t.Fatalf("list includes non-counter orders: %d", len(list))
	}
}

func TestCounterBillPetsMustBeThisCustomers(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	ws, owner := verticalFixture(t, s, "919813000011")
	other, err := s.ResolveProfile(ws, "919813000012", "", "Ravi", "")
	if err != nil {
		t.Fatal(err)
	}
	mine, _ := s.CreateSubject(ctx, ws, subjects.Subject{CustomerProfileID: owner, Name: "Bruno"})
	theirs, _ := s.CreateSubject(ctx, ws, subjects.Subject{CustomerProfileID: other.ID, Name: "Kitty"})
	gone, _ := s.CreateSubject(ctx, ws, subjects.Subject{CustomerProfileID: owner, Name: "Old"})
	if _, err := s.SetSubjectStatus(ctx, ws, gone.ID, subjects.StatusInMemory); err != nil {
		t.Fatal(err)
	}
	line := func(pet string) OrderItem {
		return OrderItem{ProductID: 1, Name: "Food", Qty: 1, AmountEach: 1000, SubjectID: pet}
	}
	for name, pet := range map[string]string{"other customer's pet": theirs.ID, "in-memory pet": gone.ID, "not a uuid": "x"} {
		_, _, err := s.CreateCounterBill(ctx, ws, counterInput("k-"+name, "919813000011", true, line(mine.ID), line(pet)))
		if !errors.Is(err, petshop.ErrPetNotFound) {
			t.Fatalf("%s: err = %v, want ErrPetNotFound", name, err)
		}
	}
	var n int
	_ = s.pool.QueryRow(ctx, `select count(*) from orders where workspace_id=$1`, ws).Scan(&n)
	if n != 0 {
		t.Fatalf("%d orders written by rejected bills", n)
	}
	b, _, err := s.CreateCounterBill(ctx, ws, counterInput("k-ok", "919813000011", false, line(mine.ID), line(mine.ID)))
	if err != nil || b.Order.Items[0].SubjectID != mine.ID {
		t.Fatalf("own pet: %+v err=%v", b.Order.Items, err)
	}
}

func TestVoidCounterBill(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	ws, _ := verticalFixture(t, s, "919813000021")
	ws2, _ := verticalFixture(t, s, "919813000022")

	b, _, err := s.CreateCounterBill(ctx, ws, counterInput("v-1", "919813000023", true))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.VoidCounterBill(ctx, ws2, b.Order.ID, petshop.UndoWindow); !errors.Is(err, petshop.ErrBillNotFound) {
		t.Fatalf("cross-workspace void err = %v", err)
	}
	v, err := s.VoidCounterBill(ctx, ws, b.Order.ID, petshop.UndoWindow)
	if err != nil || v.Order.Status != petshop.OrderVoidStatus || v.Receipt == nil ||
		v.Receipt.Status != scheduler.StatusCancelled || v.Receipt.LastError != scheduler.ReasonBillVoided {
		t.Fatalf("void = %+v / %+v err=%v", v.Order, v.Receipt, err)
	}
	if again, err := s.VoidCounterBill(ctx, ws, b.Order.ID, petshop.UndoWindow); err != nil || again.Order.Status != petshop.OrderVoidStatus {
		t.Fatalf("second void err = %v", err)
	}

	// Past the window: too late.
	old, _, _ := s.CreateCounterBill(ctx, ws, counterInput("v-2", "919813000023", true))
	if _, err := s.pool.Exec(ctx, `update orders set created_at = now() - interval '1 minute' where id=$1`, old.Order.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.VoidCounterBill(ctx, ws, old.Order.ID, petshop.UndoWindow); !errors.Is(err, petshop.ErrUndoExpired) {
		t.Fatalf("expired void err = %v", err)
	}
	// Receipt already claimed by the worker: too late, bill untouched.
	claimed, _, _ := s.CreateCounterBill(ctx, ws, counterInput("v-3", "919813000023", true))
	if _, err := s.pool.Exec(ctx, `update scheduled_messages set status='sending' where id=$1`, claimed.Receipt.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.VoidCounterBill(ctx, ws, claimed.Order.ID, petshop.UndoWindow); !errors.Is(err, petshop.ErrUndoExpired) {
		t.Fatalf("claimed void err = %v", err)
	}
	if got, _ := s.GetCounterBill(ctx, ws, claimed.Order.ID); got.Order.Status != petshop.OrderStatus {
		t.Fatalf("claimed bill status = %s", got.Order.Status)
	}
	// No receipt queued: void still works.
	plain, _, _ := s.CreateCounterBill(ctx, ws, counterInput("v-4", "919813000023", false))
	if v, err := s.VoidCounterBill(ctx, ws, plain.Order.ID, petshop.UndoWindow); err != nil || v.Order.Status != petshop.OrderVoidStatus {
		t.Fatalf("void without receipt err = %v", err)
	}
}

func TestListPetParents(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	ws, owner := verticalFixture(t, s, "919813000031")
	if _, err := s.ResolveProfile(ws, "919813000032", "", "No pets", ""); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"Bruno", "Alfie"} {
		if _, err := s.CreateSubject(ctx, ws, subjects.Subject{CustomerProfileID: owner, Name: n}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.ListPetParents(ctx, ws, 10)
	if err != nil || len(got) != 1 || got[0].Profile.ID != owner || len(got[0].Pets) != 2 || got[0].Pets[0].Name != "Alfie" ||
		got[0].Reminders != nil || got[0].WhatsAppOptedOut {
		t.Fatalf("pet parents = %+v err=%v", got, err)
	}
	// A customer with only a counter bill (no pet) is listed too, with consent + opt-out.
	bill, _, err := s.CreateCounterBill(ctx, ws, counterInput("pp-1", "919813000034", false))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.SetConsent(ctx, consent.Consent{WorkspaceID: ws, CustomerProfileID: owner,
		Category: consent.CategoryReminders, Status: consent.StatusGranted, Source: consent.SourceCounterVerbal}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, `insert into marketing_contacts (workspace_id, phone, name, opt_in_status)
		values ($1, '919813000034', 'Buyer', $2)`, ws, string(marketing.OptedOut)); err != nil {
		t.Fatal(err)
	}
	// A customer whose only bill was voided is not a pet parent (QA D3).
	undone, _, err := s.CreateCounterBill(ctx, ws, counterInput("pp-2", "919813000035", false))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateOrderStatus(ws, undone.Order.ID, petshop.OrderVoidStatus); err != nil {
		t.Fatal(err)
	}
	got, err = s.ListPetParents(ctx, ws, 10)
	if err != nil || len(got) != 2 {
		t.Fatalf("with a bill-only customer = %+v err=%v", got, err)
	}
	for _, p := range got {
		switch p.Profile.ID {
		case owner:
			if p.Reminders == nil || p.Reminders.Status != consent.StatusGranted ||
				p.Reminders.Source != consent.SourceCounterVerbal || p.WhatsAppOptedOut {
				t.Fatalf("owner row = %+v", p)
			}
		case bill.ProfileID:
			if len(p.Pets) != 0 || p.Reminders != nil || !p.WhatsAppOptedOut {
				t.Fatalf("bill-only row = %+v", p)
			}
		default:
			t.Fatalf("unexpected row %+v (no-pet customers without a live bill must be left out)", p)
		}
	}
	if got, _ := s.ListPetParents(ctx, ws, 1); len(got) != 1 {
		t.Fatalf("limit 1 returned %d", len(got))
	}
	ws2, _ := verticalFixture(t, s, "919813000033")
	if got, _ := s.ListPetParents(ctx, ws2, 10); len(got) != 0 {
		t.Fatalf("other workspace sees %d pet parents", len(got))
	}
}

// QA D3: a counter bill cancelled by ANY path (here a status edit in Orders, not
// Undo) makes its receipt "voided" for the worker, which then cancels it as
// bill_voided. Other messages are never "voided".
func TestCounterReceiptVoidedByOrderStatus(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	ws, _ := verticalFixture(t, s, "919813000101")
	env := NewSchedulerEnv(s)
	b, _, err := s.CreateCounterBill(ctx, ws, counterInput("v-1", "919813000102", true))
	if err != nil || b.Receipt == nil {
		t.Fatalf("create: %+v %v", b, err)
	}
	if v, err := env.Voided(ctx, *b.Receipt); err != nil || v {
		t.Fatalf("live bill voided=%v err=%v", v, err)
	}
	if _, err := s.UpdateOrderStatus(ws, b.Order.ID, petshop.OrderVoidStatus); err != nil {
		t.Fatal(err)
	}
	if v, err := env.Voided(ctx, *b.Receipt); err != nil || !v {
		t.Fatalf("cancelled-in-Orders bill voided=%v err=%v", v, err)
	}
	other := *b.Receipt
	other.Kind, other.DedupeKey = "refill_due", "refill:x"
	if v, err := env.Voided(ctx, other); err != nil || v {
		t.Fatalf("a non-receipt message voided=%v err=%v", v, err)
	}
}

// Code-review 1 (webhook path): a receipt hit by Meta 131049 after the send API
// said OK is failed now (meta_131049), not deferred 24 h past its 6 h max age; a
// reminder still gets its one retry.
func TestReceipt131049NotRetried(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	ws, pid := verticalFixture(t, s, "919813000201")
	sent := func(kind, category, wamid string) string {
		m := enq(t, s, scheduler.Message{WorkspaceID: ws, CustomerProfileID: pid, Kind: kind, Category: category,
			DueAt: time.Now()})
		if _, err := s.pool.Exec(ctx, `update scheduled_messages set status='sent', sent_at=now(), attempts=1,
			wa_message_id=$2 where id=$1`, m.ID, wamid); err != nil {
			t.Fatal(err)
		}
		return m.ID
	}
	rc := sent(petshop.ReceiptKind, consent.CategoryReceipt, "wamid.rc-"+ws[:8])
	rm := sent("refill_due", consent.CategoryReminders, "wamid.rm-"+ws[:8])
	for _, w := range []string{"wamid.rc-" + ws[:8], "wamid.rm-" + ws[:8]} {
		if ok, err := s.RecordScheduledFailure(ctx, w, "(#131049) healthy ecosystem engagement"); err != nil || !ok {
			t.Fatalf("record %s: %v %v", w, ok, err)
		}
	}
	if m, _ := s.GetScheduled(ctx, ws, rc); m.Status != scheduler.StatusFailed || m.LastError != scheduler.ReasonPerUserLimit {
		t.Fatalf("receipt after 131049 = %s %q", m.Status, m.LastError)
	}
	if m, _ := s.GetScheduled(ctx, ws, rm); m.Status != scheduler.StatusDeferred || m.LastError != scheduler.ReasonPerUserLimit {
		t.Fatalf("reminder after 131049 = %s %q", m.Status, m.LastError)
	}
}
