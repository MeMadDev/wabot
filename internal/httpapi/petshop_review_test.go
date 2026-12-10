package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/petshop"
	"github.com/memaddev/wabot/internal/products"
)

// DB-gated regressions for the slice-2 round-2 review (QA D1–D7, security H1,
// M2–M3, L1). LOCAL test Postgres only.

// parallel runs n calls at once and returns their status codes and bodies.
func parallel(n int, call func(i int) (int, string)) ([]int, []string) {
	codes, bodies := make([]int, n), make([]string, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			codes[i], bodies[i] = call(i)
		}()
	}
	close(start)
	wg.Wait()
	return codes, bodies
}

func petBill(key, phone string) map[string]any {
	return map[string]any{"phone": phone, "idempotency_key": key, "payment": "cash",
		"items": []map[string]any{{"name": "Treats", "unit_price_paise": 9900, "qty": 1}}}
}

// QA D1: concurrent first bills / first pets for a brand-new number all succeed
// (no 25P02 from the customer-profile race), a same-key double submit is one
// 201 and one 200 replay, and exactly one customer exists.
func TestPetConcurrentNewCustomer(t *testing.T) {
	s, pg := knowledgeServer(t)
	a := petWorkspace(t, pg, true)

	codes, bodies := parallel(4, func(i int) (int, string) {
		w := petCall(s, a, http.MethodPost, "/pet/bills", petBill("par-"+string(rune('a'+i)), "9820055501"))
		return w.Code, w.Body.String()
	})
	for i, c := range codes {
		if c != http.StatusCreated {
			t.Fatalf("distinct bill %d = %d %s", i, c, bodies[i])
		}
	}

	codes, bodies = parallel(2, func(int) (int, string) {
		w := petCall(s, a, http.MethodPost, "/pet/bills", petBill("same-key", "9820055502"))
		return w.Code, w.Body.String()
	})
	created, replayed := 0, 0
	for i, c := range codes {
		switch {
		case c == http.StatusCreated:
			created++
		case c == http.StatusOK && strings.Contains(bodies[i], `"replayed":true`):
			replayed++
		default:
			t.Fatalf("double submit = %d %s", c, bodies[i])
		}
	}
	if created != 1 || replayed != 1 {
		t.Fatalf("double submit: %d created, %d replayed", created, replayed)
	}

	codes, bodies = parallel(3, func(i int) (int, string) {
		w := petCall(s, a, http.MethodPost, "/pet/pets",
			map[string]any{"phone": "9820055503", "customer_name": "Asha", "name": "Pet " + string(rune('A'+i))})
		return w.Code, w.Body.String()
	})
	for i, c := range codes {
		if c != http.StatusCreated {
			t.Fatalf("concurrent pet %d = %d %s", i, c, bodies[i])
		}
	}
	for _, phone := range []string{"919820055501", "919820055502", "919820055503"} {
		var n int
		pgCount(t, &n, `select count(*) from customer_profiles where workspace_id=$1 and phone_normalized=$2`, a, phone)
		if n != 1 {
			t.Fatalf("%s: %d customer profiles, want 1", phone, n)
		}
	}
}

// Security M3 / QA D2: the per-phone receipt cap holds under concurrency — eight
// simultaneous bills to one number queue exactly five receipts; every bill saves.
func TestPetReceiptCapUnderConcurrency(t *testing.T) {
	s, pg := knowledgeServer(t)
	a := petWorkspace(t, pg, true)
	liveConnected(t, pg, a)
	if err := pg.SetEntitlement(a, products.Entitlement{SKU: products.WhatsApp, State: products.StateActive}); err != nil {
		t.Fatal(err)
	}
	codes, bodies := parallel(8, func(i int) (int, string) {
		w := petCall(s, a, http.MethodPost, "/pet/bills", petBill("cap-"+string(rune('a'+i)), "9820055511"))
		return w.Code, w.Body.String()
	})
	queued, throttled := 0, 0
	for i, c := range codes {
		if c != http.StatusCreated {
			t.Fatalf("bill %d = %d %s", i, c, bodies[i])
		}
		switch {
		case strings.Contains(bodies[i], `"status":"`+petshop.ReceiptQueued+`"`):
			queued++
		case strings.Contains(bodies[i], `"reason":"`+petshop.ReceiptSkipThrottle+`"`):
			throttled++
		}
	}
	if queued != petshop.ReceiptPerPhoneDaily || throttled != 8-petshop.ReceiptPerPhoneDaily {
		t.Fatalf("queued %d, throttled %d; want %d / %d", queued, throttled, petshop.ReceiptPerPhoneDaily, 8-petshop.ReceiptPerPhoneDaily)
	}
}

// Security H1: after a customer's typed STOP, staff can neither flip the contact
// back to opted_in (the upsert keeps the opt-out) nor delete it — receipts stay
// blocked. M2 / QA D4 / D5: a blank (or link-only) shop name and a non-Indian
// number get a clear not-queued reason.
func TestPetReceiptOptOutAndReasons(t *testing.T) {
	s, pg := knowledgeServer(t)
	ctx := context.Background()
	a := petWorkspace(t, pg, true)
	liveConnected(t, pg, a)
	if err := pg.SetEntitlement(a, products.Entitlement{SKU: products.WhatsApp, State: products.StateActive}); err != nil {
		t.Fatal(err)
	}
	reason := func(key, phone string) string {
		var got billJSON
		w := petCall(s, a, http.MethodPost, "/pet/bills", petBill(key, phone))
		if w.Code != http.StatusCreated {
			t.Fatalf("bill %s = %d %s", key, w.Code, w.Body)
		}
		decodeInto(t, w, &got)
		// The create-time reason is stored: a GET and a same-key replay repeat it.
		var again billJSON
		decodeInto(t, petCall(s, a, http.MethodGet, "/pet/bills/"+got.ID, nil), &again)
		var replay billJSON
		decodeInto(t, petCall(s, a, http.MethodPost, "/pet/bills", petBill(key, phone)), &replay)
		same := func(r billReceiptJSON) bool { return r.Status == got.Receipt.Status && r.Reason == got.Receipt.Reason }
		if !same(again.Receipt) || !replay.Replayed || !same(replay.Receipt) {
			t.Fatalf("bill %s receipt: create %+v, get %+v, replay %+v", key, got.Receipt, again.Receipt, replay.Receipt)
		}
		return got.Receipt.Reason
	}
	const phone = "919820055521"
	if r := reason("h1-before", phone); r != "" {
		t.Fatalf("before STOP: reason %q", r)
	}
	// A legacy (pre-0062, all-mode) STOP: the contact row says opted_out by WhatsApp.
	if _, err := pg.UpsertMarketingContact(a, bot.VerticalPetShop, marketing.Contact{Phone: phone, Name: "Asha",
		OptInStatus: marketing.OptedOut, OptInSource: marketing.SourceWhatsApp}); err != nil {
		t.Fatal(err)
	}
	if _, err := pg.RevokeOnWhatsAppOptOut(ctx, a, bot.VerticalPetShop, phone); err != nil {
		t.Fatal(err)
	}
	saved, err := pg.UpsertMarketingContact(a, bot.VerticalPetShop, marketing.Contact{Phone: phone, Name: "Asha",
		OptInStatus: marketing.OptedIn, OptInSource: marketing.SourceManual})
	if err != nil || saved.OptInStatus != marketing.OptedOut || saved.OptInSource != marketing.SourceWhatsApp {
		t.Fatalf("staff upsert over STOP = %+v, %v", saved, err)
	}
	if err := pg.DeleteMarketingContact(a, bot.VerticalPetShop, saved.ID); err != marketing.ErrOptOutLocked {
		t.Fatalf("delete over STOP = %v, want ErrOptOutLocked", err)
	}
	if r := reason("h1-after", phone); r != petshop.ReceiptSkipOptedOut {
		t.Fatalf("after STOP + staff upsert: reason %q", r)
	}
	// Even if the contact row were gone, the customer's own STOP to the Pets number
	// (a contact_opt_outs row) still blocks.
	if _, err := pg.RecordModeOptOut(ctx, a, bot.VerticalPetShop, phone, ""); err != nil {
		t.Fatal(err)
	}
	petExec(t, `delete from marketing_contacts where workspace_id=$1 and phone=$2`, a, phone)
	if out, err := pg.OptedOutOfMode(ctx, a, bot.VerticalPetShop, phone); err != nil || !out {
		t.Fatalf("OptedOutOfMode without the contact row = %v, %v", out, err)
	}
	// A staff-made opt-out stays theirs to undo.
	staff, _ := pg.UpsertMarketingContact(a, bot.VerticalPetShop, marketing.Contact{Phone: "919820055522", OptInStatus: marketing.OptedOut, OptInSource: marketing.SourceManual})
	if err := pg.DeleteMarketingContact(a, bot.VerticalPetShop, staff.ID); err != nil {
		t.Fatalf("delete staff opt-out = %v", err)
	}

	if r := reason("d5-intl", "+971 50 123 4567"); r != petshop.ReceiptSkipPhone {
		t.Fatalf("foreign number: reason %q", r)
	}
	ws, _ := pg.GetWorkspace(a)
	ws.Name = "www.happypaws.in"
	if _, err := pg.UpdateWorkspace(ws); err != nil {
		t.Fatal(err)
	}
	if r := reason("m2-noname", "9820055523"); r != petshop.ReceiptSkipShopName {
		t.Fatalf("link-only shop name: reason %q", r)
	}
}

// Parallel bills naming the same new quick item ("bowl" / "Bowl ") add ONE
// product, and every bill points at it.
func TestPetQuickItemParallel(t *testing.T) {
	s, pg := knowledgeServer(t)
	a := petWorkspace(t, pg, true)
	codes, bodies := parallel(10, func(i int) (int, string) {
		// Distinct customers: the same one would already serialize on its profile row.
		b := petBill(fmt.Sprintf("bowl-%d", i), fmt.Sprintf("98200556%02d", i))
		b["items"] = []map[string]any{{"name": []string{"Bowl", "bowl"}[i%2], "unit_price_paise": 19900, "qty": 1}}
		w := petCall(s, a, http.MethodPost, "/pet/bills", b)
		return w.Code, w.Body.String()
	})
	ids := map[int64]bool{}
	for i, c := range codes {
		if c != http.StatusCreated {
			t.Fatalf("bill %d = %d %s", i, c, bodies[i])
		}
		var got billJSON
		if err := json.Unmarshal([]byte(bodies[i]), &got); err != nil || len(got.Items) != 1 {
			t.Fatalf("bill %d body %s (%v)", i, bodies[i], err)
		}
		ids[got.Items[0].ProductID] = true
	}
	var n int
	pgCount(t, &n, `select count(*) from products where workspace_id=$1 and lower(name)='bowl'`, a)
	if n != 1 || len(ids) != 1 {
		t.Fatalf("parallel quick items: %d products, bills point at %v", n, ids)
	}
}

// QA D7: an oversized body is 413 request_too_large; pet name / attrs caps hold.
func TestPetRequestLimits(t *testing.T) {
	s, pg := knowledgeServer(t)
	a := petWorkspace(t, pg, true)
	big := strings.Repeat("x", petMaxBody+1)
	if w := petCall(s, a, http.MethodPost, "/pet/pets", map[string]any{"phone": "9820055531", "name": big}); w.Code != http.StatusRequestEntityTooLarge ||
		!strings.Contains(w.Body.String(), petCodeTooLarge) {
		t.Fatalf("oversized body = %d %s", w.Code, w.Body)
	}
	for name, body := range map[string]map[string]any{
		"long name":  {"phone": "9820055531", "name": strings.Repeat("n", 81)},
		"big attrs":  {"phone": "9820055531", "name": "Rex", "attrs": map[string]string{"notes": strings.Repeat("a", 5000)}},
		"long breed": {"phone": "9820055531", "name": "Rex", "breed": strings.Repeat("b", 81)},
	} {
		if w := petCall(s, a, http.MethodPost, "/pet/pets", body); w.Code != http.StatusBadRequest {
			t.Errorf("%s = %d %s", name, w.Code, w.Body)
		}
	}
	// A rejected pet for a new number leaves no customer behind.
	if _, err := pg.GetProfileByPhone(a, "919820055531"); !bot.IsNotFound(err) {
		t.Fatalf("rejected pet created a customer: %v", err)
	}
}

func pgCount(t *testing.T, dst *int, sql string, args ...any) {
	t.Helper()
	pool := petPool(t)
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(dst); err != nil {
		t.Fatal(err)
	}
}
