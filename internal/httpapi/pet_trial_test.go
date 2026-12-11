package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/petshop"
	"github.com/memaddev/wabot/internal/products"
	"github.com/memaddev/wabot/internal/trial"
)

func adminSend(t *testing.T, h http.Handler, method, path, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// authUsersStandIn gives the local test Postgres the auth.users columns the
// admin queries join (Supabase owns the real table; never touched).
func authUsersStandIn(t *testing.T) {
	t.Helper()
	pool := petPool(t)
	var real bool
	if err := pool.QueryRow(context.Background(), `select exists (select 1 from information_schema.columns
		where table_schema='auth' and table_name='users' and column_name='encrypted_password')`).Scan(&real); err != nil {
		t.Fatal(err)
	}
	if real {
		t.Skip("auth.users is a real Supabase schema; this test needs a local test Postgres")
	}
	petExec(t, `create schema if not exists auth;
		create table if not exists auth.users (id uuid primary key, email text);
		alter table auth.users add column if not exists created_at timestamptz not null default now();
		alter table auth.users add column if not exists last_sign_in_at timestamptz;
		alter table auth.users add column if not exists raw_user_meta_data jsonb not null default '{}'::jsonb`)
}

func freshTrialLimiters(t *testing.T) {
	t.Helper()
	ws, ip := petTrialWSRL, petTrialIPRL
	petTrialWSRL, petTrialIPRL = newRateLimiter(3, time.Hour), newRateLimiter(10, time.Hour)
	t.Cleanup(func() { petTrialWSRL, petTrialIPRL = ws, ip })
}

// petModeWorkspace is a workspace a pets signup made: pet mode on, no pet_shop row.
func petModeWorkspace(t *testing.T, pg *bot.PostgresStore) string {
	t.Helper()
	ws := petWorkspace(t, pg, false)
	if err := pg.SetWorkspaceVertical(context.Background(), ws, bot.VerticalPetShop); err != nil {
		t.Fatal(err)
	}
	return ws
}

type trialRequestResp struct {
	Request *trialRequestJSON `json:"request"`
	Code    string            `json:"code"`
}

func whatsAppRow(t *testing.T, pg *bot.PostgresStore, ws string) products.Entitlement {
	t.Helper()
	ents, err := pg.Entitlements(ws)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		if e.SKU == products.WhatsApp {
			return e
		}
	}
	return products.Entitlement{}
}

// The owner's side: ask once, see the request, never get a trial by asking.
func TestPetTrialRequestOwner(t *testing.T) {
	s, pg := knowledgeServer(t)
	freshTrialLimiters(t)
	ws := petModeWorkspace(t, pg)
	const path = "/pet/trial-request"
	valid := map[string]any{"shop_name": " Happy <b>Paws</b> ", "city": "Noida", "whatsapp_phone": "+91 98200 12345", "note": "two counters"}

	// A general shop can't file a Pets trial; the refusal uses none of its allowance.
	plain := petWorkspace(t, pg, false)
	for i := 0; i < 4; i++ {
		w := petCall(s, plain, http.MethodPost, path, valid)
		var e trialRequestResp
		decodeInto(t, w, &e)
		if w.Code != http.StatusForbidden || e.Code != petCodeNotPetShop {
			t.Fatalf("non-pet request %d = %d %s, want 403 not_pet_shop", i+1, w.Code, w.Body)
		}
	}
	if w := petCall(s, plain, http.MethodGet, path, nil); strings.TrimSpace(w.Body.String()) != `{"request":null}` {
		t.Fatalf("a refused non-pet request was stored: %s", w.Body)
	}

	var got trialRequestResp
	if w := petCall(s, ws, http.MethodGet, path, nil); w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"request":null}` {
		t.Fatalf("no request yet = %d %s", w.Code, w.Body)
	}
	for name, body := range map[string]map[string]any{
		"no shop":       {"shop_name": "", "city": "Noida", "whatsapp_phone": "9820012345"},
		"no city":       {"shop_name": "Paws", "city": " ", "whatsapp_phone": "9820012345"},
		"landline":      {"shop_name": "Paws", "city": "Noida", "whatsapp_phone": "01123456789"},
		"foreign phone": {"shop_name": "Paws", "city": "Noida", "whatsapp_phone": "+971501234567"},
		"long shop":     {"shop_name": strings.Repeat("a", trial.MaxShopNameRunes+1), "city": "Noida", "whatsapp_phone": "9820012345"},
		"long note":     {"shop_name": "Paws", "city": "Noida", "whatsapp_phone": "9820012345", "note": strings.Repeat("a", trial.MaxNoteRunes+1)},
	} {
		w := petCall(s, ws, http.MethodPost, path, body)
		decodeInto(t, w, &got)
		if w.Code != http.StatusBadRequest || got.Code != petCodeInvalid {
			t.Errorf("%s = %d %s, want 400 invalid", name, w.Code, w.Body)
		}
	}
	huge := map[string]any{"shop_name": "Paws", "city": "Noida", "whatsapp_phone": "9820012345", "note": strings.Repeat("a", petMaxBody+1)}
	if w := petCall(s, ws, http.MethodPost, path, huge); w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized body = %d, want 413", w.Code)
	}
	// Refused submissions used none of the hourly allowance.
	w := petCall(s, ws, http.MethodPost, path, valid)
	if w.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", w.Code, w.Body)
	}
	decodeInto(t, w, &got)
	first := got.Request
	if first == nil || first.ID == "" || first.Status != trial.StatusOpen || first.ShopName != "Happy Paws" ||
		first.WhatsAppPhone != "919820012345" || first.Note != "two counters" {
		t.Fatalf("created = %+v", first)
	}
	if _, err := time.Parse(time.RFC3339, first.CreatedAt); err != nil {
		t.Fatalf("created_at %q: %v", first.CreatedAt, err)
	}
	// Asking changes nothing but the inbox.
	if wsRow, _ := pg.GetWorkspace(ws); wsRow.Vertical != bot.VerticalPetShop {
		t.Fatalf("a request changed the vertical to %q", wsRow.Vertical)
	}
	if ents, _ := pg.Entitlements(ws); len(ents) != 0 {
		t.Fatalf("a request wrote entitlements: %+v", ents)
	}
	got = trialRequestResp{}
	decodeInto(t, petCall(s, ws, http.MethodGet, path, nil), &got)
	if got.Request == nil || *got.Request != *first {
		t.Fatalf("GET after create = %+v, want %+v", got.Request, first)
	}
	// Second and third: 409 with the open request. Fourth in the hour: 429.
	for i := 2; i <= 3; i++ {
		w := petCall(s, ws, http.MethodPost, path, valid)
		got = trialRequestResp{}
		decodeInto(t, w, &got)
		if w.Code != http.StatusConflict || got.Code != petCodeRequestOpen || got.Request == nil || got.Request.ID != first.ID {
			t.Fatalf("request %d = %d %s, want 409 request_open carrying the request", i, w.Code, w.Body)
		}
	}
	w = petCall(s, ws, http.MethodPost, path, valid)
	got = trialRequestResp{}
	decodeInto(t, w, &got)
	if w.Code != http.StatusTooManyRequests || got.Code != petCodeRateLimited {
		t.Fatalf("fourth request = %d %s, want 429 rate_limited", w.Code, w.Body)
	}

	// Another workspace never sees it; the per-IP limit holds across workspaces.
	other := petModeWorkspace(t, pg)
	if w := petCall(s, other, http.MethodGet, path, nil); strings.TrimSpace(w.Body.String()) != `{"request":null}` {
		t.Fatalf("workspace B sees A's request: %s", w.Body)
	}
	freshTrialLimiters(t)
	for i := 0; i < 10; i++ {
		if w := petCall(s, petModeWorkspace(t, pg), http.MethodPost, path, valid); w.Code != http.StatusCreated {
			t.Fatalf("request %d from one IP = %d %s", i+1, w.Code, w.Body)
		}
	}
	if w := petCall(s, other, http.MethodPost, path, valid); w.Code != http.StatusTooManyRequests {
		t.Fatalf("11th request from one IP = %d, want 429", w.Code)
	}

	// Declined today: the owner may ask once more the same day; that new request is
	// open again, so a further ask is 409 until an admin answers it.
	freshTrialLimiters(t)
	if err := pg.DeclineTrialRequest(context.Background(), first.ID, ""); err != nil {
		t.Fatal(err)
	}
	decodeInto(t, petCall(s, ws, http.MethodGet, path, nil), &got)
	if got.Request == nil || got.Request.Status != trial.StatusDeclined {
		t.Fatalf("latest after decline = %+v", got.Request)
	}
	w = petCall(s, ws, http.MethodPost, path, valid)
	got = trialRequestResp{}
	decodeInto(t, w, &got)
	if w.Code != http.StatusCreated || got.Request == nil || got.Request.ID == first.ID || got.Request.Status != trial.StatusOpen {
		t.Fatalf("re-file the day it was declined = %d %s, want 201", w.Code, w.Body)
	}
	again := got.Request.ID
	w = petCall(s, ws, http.MethodPost, path, valid)
	got = trialRequestResp{}
	decodeInto(t, w, &got)
	if w.Code != http.StatusConflict || got.Code != petCodeRequestOpen || got.Request == nil || got.Request.ID != again {
		t.Fatalf("second re-file = %d %s, want 409 request_open", w.Code, w.Body)
	}

	// Pets already on: nothing to ask for.
	on := petWorkspace(t, pg, true)
	if err := pg.SetEntitlement(on, products.Entitlement{SKU: products.PetShop, State: products.StateActive}); err != nil {
		t.Fatal(err)
	}
	w = petCall(s, on, http.MethodPost, path, valid)
	got = trialRequestResp{}
	decodeInto(t, w, &got)
	if w.Code != http.StatusConflict || got.Code != petCodeAlreadyOn {
		t.Fatalf("already on = %d %s, want 409 already_on", w.Code, w.Body)
	}
}

// trialEndFor reports whether end is the trial end for days counted from a
// request sent at sentAt: the server reads its clock after sentAt, so the day
// may have rolled over (IST midnight) in between.
func trialEndFor(end, sentAt time.Time, days int) bool {
	return end.Equal(trial.EndsAt(sentAt, days)) || end.Equal(trial.EndsAt(time.Now(), days))
}

// dbNow is the test database's clock (the clock now() stamps with).
func dbNow(t *testing.T) time.Time {
	t.Helper()
	var now time.Time
	if err := petPool(t).QueryRow(context.Background(), `select clock_timestamp()`).Scan(&now); err != nil {
		t.Fatal(err)
	}
	return now
}

// The admin's side, end to end through the real Router: inbox → start → extend →
// end, with the shop's own rows left alone.
func TestAdminPetTrial(t *testing.T) {
	s, pg := knowledgeServer(t)
	authUsersStandIn(t)
	freshTrialLimiters(t)
	az := newAdminAuthz(t)
	s.keyFunc = az.keyFunc
	s.processor = bot.NewProcessor(nil, nil, nil, nil, nil, nil, nil, nil, s.log)
	s.processor.SetSendQuota(pg)
	h := s.Router()
	admin := az.token(t, map[string]any{"role": "admin"})
	user := az.token(t, map[string]any{"role": "user"})
	trialPath := func(ws string) string { return "/api/admin/workspaces/" + ws + "/pet/trial" }
	status := func(ws string) petStatusJSON {
		t.Helper()
		var st petStatusJSON
		decodeInto(t, petCall(s, ws, http.MethodGet, "/pet/status", nil), &st)
		return st
	}

	// A shop that signed up on the pets site (WhatsApp seeded in test) asks for a trial.
	shop := petModeWorkspace(t, pg)
	if err := pg.SeedTestEntitlements(shop, []products.SKU{products.WhatsApp}); err != nil {
		t.Fatal(err)
	}
	waBefore := whatsAppRow(t, pg, shop)
	owner, _ := pg.GetWorkspace(shop)
	petExec(t, `insert into auth.users (id, email) values ($1, $2) on conflict (id) do nothing`, owner.OwnerID, "owner@example.test")
	t.Cleanup(func() { petExec(t, `delete from auth.users where id=$1`, owner.OwnerID) })
	if st := status(shop); st.Period != "" || st.EndsAt != "" || st.Entitlement != "" {
		t.Fatalf("status before = %+v", st)
	}
	if w := petCall(s, shop, http.MethodPost, "/pet/trial-request",
		map[string]any{"shop_name": "Happy Paws", "city": "Noida", "whatsapp_phone": "9820012345", "note": "hi"}); w.Code != http.StatusCreated {
		t.Fatalf("request = %d %s", w.Code, w.Body)
	}

	// Inbox.
	var inbox struct {
		Requests  []adminTrialRequestJSON `json:"requests"`
		OpenCount int                     `json:"open_count"`
	}
	inboxOf := func(query string) {
		t.Helper()
		rec := adminGet(t, h, "/api/admin/trial-requests"+query, admin)
		if rec.Code != http.StatusOK {
			t.Fatalf("inbox%s = %d %s", query, rec.Code, rec.Body)
		}
		inbox.Requests, inbox.OpenCount = nil, 0
		decodeInto(t, rec, &inbox)
	}
	find := func() *adminTrialRequestJSON {
		for i := range inbox.Requests {
			if inbox.Requests[i].WorkspaceID == shop {
				return &inbox.Requests[i]
			}
		}
		return nil
	}
	inboxOf("?status=open")
	req := find()
	if req == nil || inbox.OpenCount < 1 || req.OwnerID != owner.OwnerID || req.OwnerEmail != "owner@example.test" ||
		req.ShopName != "Happy Paws" || req.City != "Noida" || req.WhatsAppPhone != "919820012345" || req.Note != "hi" ||
		req.Status != trial.StatusOpen || req.SKU != string(products.PetShop) || req.CreatedAt == "" {
		t.Fatalf("inbox row = %+v (open_count %d)", req, inbox.OpenCount)
	}
	if rec := adminGet(t, h, "/api/admin/trial-requests?status=bogus", admin); rec.Code != http.StatusBadRequest {
		t.Fatalf("bogus status = %d", rec.Code)
	}
	var health adminPetJSON
	decodeInto(t, adminGet(t, h, "/api/admin/workspaces/"+shop+"/pet", admin), &health)
	if health.OpenRequest == nil || health.OpenRequest.ID != req.ID || health.Period != "" || health.EndsAt != "" {
		t.Fatalf("admin pet view before = %+v", health)
	}

	// Start: validation, authz, unknown workspace.
	if rec := adminSend(t, h, http.MethodPost, trialPath(shop), user, `{"days":15,"pet_mode":true}`); rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin start = %d, want 403", rec.Code)
	}
	if rec := adminSend(t, h, http.MethodDelete, trialPath(shop), user, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin end = %d, want 403", rec.Code)
	}
	for _, body := range []string{`{"days":0,"pet_mode":true}`, `{"days":91}`, `{"days":-3}`, `{}`, `{"days":"15"}`, `not json`} {
		if rec := adminSend(t, h, http.MethodPost, trialPath(shop), admin, body); rec.Code != http.StatusBadRequest {
			t.Errorf("start %s = %d, want 400", body, rec.Code)
		}
	}
	for _, id := range []string{"not-a-uuid", "00000000-0000-4000-8000-00000000dead"} {
		for _, method := range []string{http.MethodPost, http.MethodDelete} {
			rec := adminSend(t, h, method, trialPath(id), admin, `{"days":15,"pet_mode":true}`)
			if b := rec.Body.String(); rec.Code != http.StatusNotFound || strings.Contains(b, "SQLSTATE") {
				t.Errorf("%s trial on %q = %d %s, want a clean 404", method, id, rec.Code, b)
			}
		}
	}
	if ents, _ := pg.Entitlements(shop); len(ents) != 1 {
		t.Fatalf("refused starts wrote entitlements: %+v", ents)
	}

	// Start a 15-day trial.
	startedAt := time.Now()
	rec := adminSend(t, h, http.MethodPost, trialPath(shop), admin, `{"days":15,"pet_mode":true}`)
	var grant adminPetTrialJSON
	if rec.Code != http.StatusOK {
		t.Fatalf("start = %d %s", rec.Code, rec.Body)
	}
	decodeInto(t, rec, &grant)
	wantEnd, _ := time.Parse(time.RFC3339, grant.EndsAt)
	if !trialEndFor(wantEnd, startedAt, 15) || grant.PetTools != "active" || grant.Period != "trial" ||
		grant.WhatsApp != trialWhatsAppCovered || grant.Vertical != bot.VerticalPetShop {
		t.Fatalf("grant = %+v, want end %s", grant, wantEnd)
	}
	st := status(shop)
	if stEnd, _ := time.Parse(time.RFC3339, st.EndsAt); !st.Enabled || !st.Granted || !st.Live || st.Entitlement != "active" ||
		st.Period != "trial" || !stEnd.Equal(wantEnd) {
		t.Fatalf("status on trial = %+v", st)
	}
	if after := whatsAppRow(t, pg, shop); after != waBefore {
		t.Fatalf("the trial wrote the shop's whatsapp row: %+v → %+v", waBefore, after)
	}
	if err := s.processor.CheckWhatsAppSend(shop, 1); err != nil {
		t.Fatalf("WhatsApp send gate on a Pets trial: %v", err)
	}
	inboxOf("")
	if find() != nil {
		t.Fatal("the approved request is still in the open inbox")
	}
	inboxOf("?status=approved")
	if r := find(); r == nil || r.Status != trial.StatusApproved {
		t.Fatalf("approved inbox = %+v", r)
	}
	decodeInto(t, adminGet(t, h, "/api/admin/workspaces/"+shop+"/pet", admin), &health)
	// The same instant: the two endpoints may format it in different zones.
	if healthEnd, _ := time.Parse(time.RFC3339, health.EndsAt); health.OpenRequest != nil || health.Period != "trial" ||
		!healthEnd.Equal(wantEnd) || !health.WhatsAppPlanLive {
		t.Fatalf("admin pet view on trial = %+v", health)
	}
	if w := petCall(s, shop, http.MethodPost, "/pet/trial-request",
		map[string]any{"shop_name": "Happy Paws", "city": "Noida", "whatsapp_phone": "9820012345"}); w.Code != http.StatusConflict {
		t.Fatalf("request while on trial = %d, want 409 already_on", w.Code)
	}

	// Every feature: with a number and an approved template, the receipt queues.
	connectForReceipts(t, pg, shop)
	w := petCall(s, shop, http.MethodPost, "/pet/bills", map[string]any{"phone": "9820077701", "idempotency_key": "trial-1",
		"payment": "cash", "items": []map[string]any{{"name": "Treats", "unit_price_paise": 9900, "qty": 1}}})
	var bill billJSON
	if w.Code != http.StatusCreated {
		t.Fatalf("bill on trial = %d %s", w.Code, w.Body)
	}
	decodeInto(t, w, &bill)
	if bill.Receipt.Status != petshop.ReceiptQueued {
		t.Fatalf("receipt on trial = %+v, want queued", bill.Receipt)
	}

	// Extend to 30 days from today.
	extendedAt := time.Now()
	rec = adminSend(t, h, http.MethodPost, trialPath(shop), admin, `{"days":30,"pet_mode":true}`)
	decodeInto(t, rec, &grant)
	if end, _ := time.Parse(time.RFC3339, grant.EndsAt); rec.Code != http.StatusOK || !trialEndFor(end, extendedAt, 30) {
		t.Fatalf("extend = %d %+v", rec.Code, grant)
	}

	// End now: tools lock, sends stop, the row stays readable as an ended trial.
	endFrom := dbNow(t)
	for i := 0; i < 2; i++ {
		if rec := adminSend(t, h, http.MethodDelete, trialPath(shop), admin, ""); rec.Code != http.StatusNoContent {
			t.Fatalf("end #%d = %d %s", i+1, rec.Code, rec.Body)
		}
	}
	endTo := dbNow(t)
	st = status(shop)
	// EndsAt is the DB's now() of the first end (the second is a no-op), so it
	// is bracketed by DB-clock reads; the host clock never enters (RFC3339
	// drops the fraction, hence the truncation).
	ended, _ := time.Parse(time.RFC3339, st.EndsAt)
	if st.Granted || st.Live || st.Entitlement != "canceled" || st.Period != "trial" ||
		ended.Before(endFrom.Truncate(time.Second)) || ended.After(endTo) {
		t.Fatalf("status after end = %+v", st)
	}
	if w := petCall(s, shop, http.MethodGet, "/pet/today", nil); w.Code != http.StatusNotFound {
		t.Fatalf("pet route after the trial = %d, want 404", w.Code)
	}
	if err := s.processor.CheckWhatsAppSend(shop, 1); !errors.Is(err, bot.ErrWhatsAppNotLive) {
		t.Fatalf("send gate after the trial = %v, want ErrWhatsAppNotLive", err)
	}
	if after := whatsAppRow(t, pg, shop); after != waBefore {
		t.Fatalf("ending the trial wrote the whatsapp row: %+v", after)
	}
	// Ended today, the owner can ask for more time today; it lands in the inbox.
	w = petCall(s, shop, http.MethodPost, "/pet/trial-request",
		map[string]any{"shop_name": "Happy Paws", "city": "Noida", "whatsapp_phone": "9820012345", "note": "more time"})
	if w.Code != http.StatusCreated {
		t.Fatalf("ask for more time the day the trial ended = %d %s, want 201", w.Code, w.Body)
	}
	inboxOf("?status=open")
	if r := find(); r == nil || r.Note != "more time" {
		t.Fatalf("more-time request in the inbox = %+v", r)
	}

	// A shop with its own paid WhatsApp plan: reported, never written; the sweep
	// ends the trial without a past_due step and the paid plan keeps sending.
	paid := petWorkspace(t, pg, false)
	if err := pg.SetEntitlement(paid, products.Entitlement{SKU: products.WhatsApp, State: products.StateActive, Period: "monthly",
		CurrentPeriodEnd:       time.Now().Add(72 * time.Hour).UTC().Truncate(time.Second).Format(time.RFC3339),
		RazorpaySubscriptionID: "sub_paid", RazorpayOrderID: "order_paid", CancelAtPeriodEnd: true}); err != nil {
		t.Fatal(err)
	}
	paidBefore := whatsAppRow(t, pg, paid)
	rec = adminSend(t, h, http.MethodPost, trialPath(paid), admin, `{"days":1}`)
	decodeInto(t, rec, &grant)
	if rec.Code != http.StatusOK || grant.WhatsApp != trialWhatsAppOwnPlan || grant.Vertical != "" {
		t.Fatalf("start without pet mode on a paid shop = %d %+v", rec.Code, grant)
	}
	petExec(t, `update workspace_products set current_period_end = now() - interval '1 minute' where workspace_id=$1 and sku='pet_shop'`, paid)
	if err := pg.ProcessLapses(7); err != nil {
		t.Fatal(err)
	}
	if st := status(paid); st.Entitlement != "canceled" || st.Period != "trial" {
		t.Fatalf("after the sweep = %+v, want canceled (never past_due)", st)
	}
	if after := whatsAppRow(t, pg, paid); after != paidBefore {
		t.Fatalf("the paid whatsapp row changed: %+v → %+v", paidBefore, after)
	}
	if err := s.processor.CheckWhatsAppSend(paid, 1); err != nil {
		t.Fatalf("a paid WhatsApp plan must outlive the Pets trial: %v", err)
	}

	// A lifetime / "Make active" grant is never shortened into a trial, nor ended as one.
	lifetime := petWorkspace(t, pg, true)
	if err := pg.SetEntitlement(lifetime, products.Entitlement{SKU: products.PetShop, State: products.StateActive}); err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{http.MethodPost, http.MethodDelete} {
		rec := adminSend(t, h, method, trialPath(lifetime), admin, `{"days":15,"pet_mode":true}`)
		var e struct {
			Code string `json:"code"`
		}
		decodeInto(t, rec, &e)
		if rec.Code != http.StatusConflict || e.Code != petCodePaidPlan {
			t.Fatalf("%s trial over a lifetime grant = %d %s, want 409 paid_plan", method, rec.Code, rec.Body)
		}
	}
	if st := status(lifetime); st.Entitlement != "active" || st.Period != "" || st.EndsAt != "" {
		t.Fatalf("lifetime grant changed: %+v", st)
	}

	// Decline.
	asker := petModeWorkspace(t, pg)
	freshTrialLimiters(t)
	w = petCall(s, asker, http.MethodPost, "/pet/trial-request", map[string]any{"shop_name": "Paws", "city": "Pune", "whatsapp_phone": "9820012346"})
	var filed trialRequestResp
	decodeInto(t, w, &filed)
	if w.Code != http.StatusCreated {
		t.Fatalf("request = %d %s", w.Code, w.Body)
	}
	decline := "/api/admin/trial-requests/" + filed.Request.ID + "/decline"
	if rec := adminSend(t, h, http.MethodPost, decline, user, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin decline = %d, want 403", rec.Code)
	}
	if rec := adminSend(t, h, http.MethodPost, decline, admin, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("decline = %d %s", rec.Code, rec.Body)
	}
	for _, p := range []string{decline, "/api/admin/trial-requests/not-a-uuid/decline"} {
		if rec := adminSend(t, h, http.MethodPost, p, admin, ""); rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "SQLSTATE") {
			t.Fatalf("POST %s = %d %s, want a clean 404", p, rec.Code, rec.Body)
		}
	}
	decodeInto(t, petCall(s, asker, http.MethodGet, "/pet/trial-request", nil), &filed)
	if filed.Request.Status != trial.StatusDeclined {
		t.Fatalf("owner sees %+v after the decline", filed.Request)
	}
	if ents, _ := pg.Entitlements(asker); len(ents) != 0 {
		t.Fatalf("a declined request wrote entitlements: %+v", ents)
	}
}
