package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/consent"
	"github.com/memaddev/wabot/internal/petshop"
	"github.com/memaddev/wabot/internal/products"
	"github.com/memaddev/wabot/internal/scheduler"
)

// DB-gated tests for the counter's read APIs (Today breakdown, per-customer
// bills, catalogue price_paise). LOCAL test Postgres only.

// petStoreBill stores a counter bill directly; receipt=true queues its receipt row.
func petStoreBill(t *testing.T, pg *bot.PostgresStore, ws, phone, skip string, receipt bool) bot.CounterBill {
	t.Helper()
	in := bot.CounterBillInput{OrderID: petshop.NewID(), IdempotencyKey: petshop.NewID(), Phone: phone, Name: "Asha",
		Items:       []bot.OrderItem{{Name: "Food", Qty: 1, AmountEach: 10000, Price: "₹100", Kind: "product"}},
		AmountPaise: 10000, Payment: petshop.PaymentCash, ReceiptSkip: skip}
	if receipt {
		in.Receipt = &scheduler.Message{Kind: petshop.ReceiptKind, Category: consent.CategoryReceipt,
			TemplateKey: "ss_pet_receipt", Payload: json.RawMessage(`{"body_params":["Shop","X","1 Jan","Food","₹100"]}`)}
	}
	b, _, err := pg.CreateCounterBill(context.Background(), ws, in)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestPetTodayReceiptBreakdown(t *testing.T) {
	s, pg := knowledgeServer(t)
	a := petWorkspace(t, pg, true)
	setReceipt := func(b bot.CounterBill, status, lastErr string) {
		petExec(t, `update scheduled_messages set status=$2, last_error=$3 where id=$1`, b.Receipt.ID, status, lastErr)
	}
	setReceipt(petStoreBill(t, pg, a, "919820055501", "", true), "sent", "")
	petStoreBill(t, pg, a, "919820055502", "", true) // pending → on the way
	setReceipt(petStoreBill(t, pg, a, "919820055503", "", true), "sending", "")
	setReceipt(petStoreBill(t, pg, a, "919820055504", "", true), "failed", scheduler.ReasonSendFailed)
	setReceipt(petStoreBill(t, pg, a, "919820055505", "", true), "deferred", "") // no code → the state
	petStoreBill(t, pg, a, "919820055506", petshop.ReceiptSkipNotLive, false)
	petStoreBill(t, pg, a, "919820055507", petshop.ReceiptSkipNotLive, false)
	voided := petStoreBill(t, pg, a, "919820055508", "", false)
	petExec(t, `update orders set status=$2 where id=$1`, voided.Order.ID, petshop.OrderVoidStatus)

	var today struct {
		BillsCount int            `json:"bills_count"`
		TotalPaise int64          `json:"total_paise"`
		Failed     int            `json:"receipts_failed"`
		Sent       int            `json:"receipts_sent"`
		OnTheWay   int            `json:"receipts_on_the_way"`
		NotNeeded  int            `json:"receipts_not_needed"`
		NotOut     map[string]int `json:"receipts_not_out"`
	}
	w := petCall(s, a, http.MethodGet, "/pet/today", nil)
	decodeInto(t, w, &today)
	want := map[string]int{scheduler.ReasonSendFailed: 1, petshop.ReceiptDelayed: 1, petshop.ReceiptSkipNotLive: 2}
	if w.Code != http.StatusOK || today.BillsCount != 7 || today.TotalPaise != 70000 || today.Sent != 1 ||
		today.OnTheWay != 2 || today.Failed != 4 || today.NotNeeded != 0 || len(today.NotOut) != len(want) {
		t.Fatalf("today = %d %+v", w.Code, today)
	}
	for k, n := range want {
		if today.NotOut[k] != n {
			t.Errorf("receipts_not_out[%s] = %d, want %d (%v)", k, today.NotOut[k], n, today.NotOut)
		}
	}

	// An empty day still answers an object, never null.
	empty := petWorkspace(t, pg, true)
	if w := petCall(s, empty, http.MethodGet, "/pet/today", nil); !json.Valid(w.Body.Bytes()) ||
		!strings.Contains(w.Body.String(), `"receipts_not_out":{}`) {
		t.Fatalf("empty today = %s", w.Body)
	}
}

func TestPetBillsByCustomer(t *testing.T) {
	s, pg := knowledgeServer(t)
	a, b := petWorkspace(t, pg, true), petWorkspace(t, pg, true)
	asha := petStoreBill(t, pg, a, "919820066601", "", false)
	petStoreBill(t, pg, a, "919820066601", "", false)
	petStoreBill(t, pg, a, "919820066602", "", false)
	other := petStoreBill(t, pg, b, "919820066601", "", false)

	count := func(ws, query string) int {
		t.Helper()
		var out struct{ Bills []billJSON }
		w := petCall(s, ws, http.MethodGet, "/pet/bills"+query, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("bills%s = %d %s", query, w.Code, w.Body)
		}
		decodeInto(t, w, &out)
		for _, bl := range out.Bills {
			if q := "?customer_id=" + bl.CustomerID; query != "" && q != query {
				t.Fatalf("bills%s returned another customer's bill %+v", query, bl)
			}
		}
		return len(out.Bills)
	}
	if n := count(a, ""); n != 3 {
		t.Fatalf("all bills = %d", n)
	}
	if n := count(a, "?customer_id="+asha.ProfileID); n != 2 {
		t.Fatalf("Asha's bills = %d", n)
	}
	// Another workspace's customer (same phone, different profile) and junk ids leak nothing.
	for _, id := range []string{other.ProfileID, "not-a-uuid", "00000000-0000-4000-8000-000000000000"} {
		if n := count(a, "?customer_id="+id); n != 0 {
			t.Fatalf("customer_id=%s returned %d bills", id, n)
		}
	}
}

func TestProductsPricePaise(t *testing.T) {
	s, pg := knowledgeServer(t)
	ws := petWorkspace(t, pg, true)
	for _, p := range []bot.Product{
		{Name: "Food", Price: "₹1,299.50", Active: true},
		{Name: "Ask us", Price: "", Active: true},
		{Name: "Free", Price: "Free", Active: true},
		{Name: "Big", Price: "₹25k", Active: true},
		{Name: "Pair", Price: "2 for ₹300", Active: true},
	} {
		if _, err := pg.SaveProductInWorkspace(ws, bot.VerticalPetShop, p); err != nil {
			t.Fatal(err)
		}
	}
	ids := map[string]int64{}
	saved, _ := pg.ListProductsByWorkspace(ws, bot.VerticalPetShop)
	for _, p := range saved {
		ids[p.Name] = p.ID
	}
	// The counter bill reads catalogue prices with the same strict parser (QA D1/D2).
	billOf := func(key, name string) *httptest.ResponseRecorder {
		return petCall(s, ws, http.MethodPost, "/pet/bills", map[string]any{"phone": "9820077701", "payment": "cash",
			"idempotency_key": key, "items": []map[string]any{{"product_id": ids[name], "qty": 2}}})
	}
	for name, total := range map[string]int64{"Big": 5000000, "Free": 0, "Food": 259900} {
		var b billJSON
		w := billOf("p-"+name, name)
		decodeInto(t, w, &b)
		if w.Code != http.StatusCreated || b.TotalPaise != total {
			t.Errorf("bill of 2 × %s = %d %s, want total %d", name, w.Code, w.Body, total)
		}
	}
	for _, name := range []string{"Pair", "Ask us"} {
		if w := billOf("p-"+name, name); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "no price") {
			t.Errorf("bill of %s = %d %s, want 400 no price", name, w.Code, w.Body)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/api/products", nil)
	req = req.WithContext(context.WithValue(context.WithValue(req.Context(), ctxKeyWorkspace, ws), ctxKeyVertical, bot.VerticalPetShop))
	w := httptest.NewRecorder()
	s.listProducts(w, req)
	var list []struct {
		Name       string
		Price      string
		PricePaise *int64 `json:"price_paise"`
	}
	decodeInto(t, w, &list)
	got := map[string]*int64{}
	for _, p := range list {
		got[p.Name] = p.PricePaise
	}
	is := func(name string, want int64) bool { return got[name] != nil && *got[name] == want }
	if len(list) != 5 || !is("Food", 129950) || !is("Free", 0) || !is("Big", 2500000) ||
		got["Ask us"] != nil || got["Pair"] != nil {
		t.Fatalf("products = %s", w.Body)
	}
	if !strings.Contains(w.Body.String(), `"price_paise":null`) || !strings.Contains(w.Body.String(), `"price":"₹1,299.50"`) {
		t.Fatalf("shape = %s", w.Body)
	}
}

// Security M4: pet_shop can't be bought self-serve even when the price book
// marks it live — only an admin grant switches the tools on. N1: it is not a
// pillar, so signup's self-serve "add products" can't seed it either.
func TestPetShopNotSelfServe(t *testing.T) {
	if products.IsPillar(products.PetShop) {
		t.Fatal("pet_shop must not be a pillar (self-serve test seeding, All-Access)")
	}
	e := newBillingEnv(t)
	book, err := e.pg.Pricing()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range book {
		if p.SKU != products.PetShop {
			continue
		}
		live := p
		live.Status = products.StatusLive
		if err := e.pg.SetPrice(live); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = e.pg.SetPrice(p) })
	}
	for _, period := range []string{"monthly", "quarterly", "yearly"} {
		w := call(t, e.s.billingCheckout, e.wsA, map[string]string{"sku": string(products.PetShop), "period": period})
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "not sold self-serve") {
			t.Fatalf("pet_shop %s checkout = %d %s", period, w.Code, w.Body)
		}
	}
	if ok, _ := e.pg.EntitledTo(e.wsA, products.PetShop); ok {
		t.Fatal("a refused checkout entitled pet_shop")
	}
}

// Founder rule (2026-12-09): a bill whose total is ₹0 saves but never queues a
// receipt — reason zero_total, ahead of every other reason (here WhatsApp is not
// live) — and is "no receipt needed" on Today, not a failure. A mixed bill with
// a free line still queues one.
func TestPetFreeBillNoReceipt(t *testing.T) {
	s, pg := knowledgeServer(t)
	ctx := context.Background()
	s.processor = bot.NewProcessor(nil, nil, nil, nil, nil, nil, nil, nil, s.log)
	s.processor.SetSendQuota(pg)
	a := petWorkspace(t, pg, true)
	liveConnected(t, pg, a)
	sample, err := pg.SaveProductInWorkspace(a, bot.VerticalPetShop, bot.Product{Name: "Sample pouch", Price: "₹0", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	food, err := pg.SaveProductInWorkspace(a, bot.VerticalPetShop, bot.Product{Name: "Kibble 1 kg", Price: "₹450", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	free := map[string]any{"phone": "9820077701", "idempotency_key": "free-1", "payment": "cash",
		"reminders_consent": true, "items": []map[string]any{
			{"product_id": sample.ID, "qty": 2},
			{"product_id": food.ID, "unit_price_paise": 0, "qty": 1}}}

	w := petCall(s, a, http.MethodPost, "/pet/bills", free)
	var got billJSON
	decodeInto(t, w, &got)
	if w.Code != http.StatusCreated || got.TotalPaise != 0 || got.Receipt.Status != petshop.ReceiptNotQueued ||
		got.Receipt.Reason != petshop.ReceiptSkipZeroTotal || got.RemindersConsent != "granted" {
		t.Fatalf("free bill = %d %+v", w.Code, got)
	}
	if stored, err := pg.GetCounterBill(ctx, a, got.ID); err != nil || stored.Receipt != nil {
		t.Fatalf("free bill receipt row = %+v, %v", stored.Receipt, err)
	}
	var again, replay billJSON
	decodeInto(t, petCall(s, a, http.MethodGet, "/pet/bills/"+got.ID, nil), &again)
	w = petCall(s, a, http.MethodPost, "/pet/bills", free)
	decodeInto(t, w, &replay)
	if again.Receipt != got.Receipt || w.Code != http.StatusOK || !replay.Replayed || replay.ID != got.ID ||
		replay.Receipt != got.Receipt {
		t.Fatalf("free bill get %+v, replay %d %+v", again.Receipt, w.Code, replay)
	}

	if err := pg.SetEntitlement(a, products.Entitlement{SKU: products.WhatsApp, State: products.StateActive}); err != nil {
		t.Fatal(err)
	}
	mixed := map[string]any{"phone": "9820077702", "idempotency_key": "mixed-1", "payment": "upi",
		"items": []map[string]any{
			{"product_id": sample.ID, "qty": 1},
			{"product_id": food.ID, "qty": 1}}}
	w = petCall(s, a, http.MethodPost, "/pet/bills", mixed)
	decodeInto(t, w, &got)
	if w.Code != http.StatusCreated || got.TotalPaise != 45000 || got.Receipt.Status != petshop.ReceiptQueued {
		t.Fatalf("mixed bill = %d %+v", w.Code, got)
	}

	var today struct {
		BillsCount int            `json:"bills_count"`
		TotalPaise int64          `json:"total_paise"`
		Failed     int            `json:"receipts_failed"`
		Sent       int            `json:"receipts_sent"`
		OnTheWay   int            `json:"receipts_on_the_way"`
		NotNeeded  int            `json:"receipts_not_needed"`
		NotOut     map[string]int `json:"receipts_not_out"`
	}
	decodeInto(t, petCall(s, a, http.MethodGet, "/pet/today", nil), &today)
	if today.BillsCount != 2 || today.TotalPaise != 45000 || today.NotNeeded != 1 || today.OnTheWay != 1 ||
		today.Failed != 0 || today.Sent != 0 || len(today.NotOut) != 0 ||
		today.Sent+today.OnTheWay+today.Failed+today.NotNeeded != today.BillsCount {
		t.Fatalf("today = %+v", today)
	}
}
