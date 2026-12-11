package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/consent"
	"github.com/memaddev/wabot/internal/petshop"
	"github.com/memaddev/wabot/internal/products"
	"github.com/memaddev/wabot/internal/scheduler"
)

func adminGet(t *testing.T, h http.Handler, path, token string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// The admin pilot view through the real Router: platform admins only, 404 for an
// unknown workspace, zeros for a workspace outside pet mode, and for a pet shop
// the owner's own blocker codes plus the week's numbers. LOCAL test Postgres only.
func TestAdminWorkspacePet(t *testing.T) {
	s, pg := knowledgeServer(t)
	ctx := context.Background()
	az := newAdminAuthz(t)
	s.keyFunc = az.keyFunc
	s.processor = bot.NewProcessor(nil, nil, nil, nil, nil, nil, nil, nil, s.log)
	s.processor.SetSendQuota(pg)
	h := s.Router()
	admin := az.token(t, map[string]any{"role": "admin"})
	path := func(ws string) string { return "/api/admin/workspaces/" + ws + "/pet" }
	view := func(ws string) adminPetJSON {
		t.Helper()
		rec := adminGet(t, h, path(ws), admin)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d %s", path(ws), rec.Code, rec.Body)
		}
		var out adminPetJSON
		decodeInto(t, rec, &out)
		return out
	}

	shop := petWorkspace(t, pg, true) // pet mode + a trial grant
	if rec := adminGet(t, h, path(shop), ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("no token = %d, want 401", rec.Code)
	}
	if rec := adminGet(t, h, path(shop), az.token(t, map[string]any{"role": "user"})); rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin = %d, want 403", rec.Code)
	}
	for _, id := range []string{"00000000-0000-4000-8000-00000000dead", "not-a-uuid"} {
		rec := adminGet(t, h, path(id), admin)
		if b := rec.Body.String(); rec.Code != http.StatusNotFound || strings.Contains(b, "SQLSTATE") || strings.Contains(b, "uuid") {
			t.Errorf("workspace %q = %d %s, want a clean 404", id, rec.Code, b)
		}
	}

	// A workspace outside pet mode: 200, vertical "", zeros, every prerequisite
	// listed; the active mode itself is not a blocker (sends follow the Pets bot).
	plain := petWorkspace(t, pg, false)
	rec := adminGet(t, h, path(plain), admin)
	got := view(plain)
	wantBlockers := []string{petshop.ReceiptSkipNotLive, petshop.ReceiptSkipWANotLive,
		petshop.ReceiptSkipNotConnected, petshop.ReceiptSkipShopName, petshop.ReceiptSkipNoTemplate}
	if got.Vertical != "" || got.PetTools != "" || got.Granted || got.Live || got.WhatsAppPlanLive || got.WhatsAppConnected ||
		got.ShopNameSet || got.ReceiptsReady || got.ReceiptTemplate != petshop.FeatureNotSubmitted ||
		!slices.Equal(got.Blockers, wantBlockers) || got.Last7Days.Bills != 0 || got.Totals != (adminPetCountsJSON{}) {
		t.Fatalf("non-pet workspace = %+v", got)
	}
	if !strings.Contains(rec.Body.String(), `"receipts_failed_by_reason":{}`) {
		t.Fatalf("empty week must carry an object, not null: %s", rec.Body)
	}

	// The trial shop: granted but not live, nothing connected yet.
	got = view(shop)
	if got.Vertical != bot.VerticalPetShop || got.PetTools != string(products.StateTest) || !got.Granted || got.Live ||
		got.ReceiptsReady || !slices.Equal(got.Blockers, wantBlockers) {
		t.Fatalf("trial shop = %+v", got)
	}

	// Everything in place: the shop can send receipts.
	liveConnected(t, pg, shop)
	if err := pg.SetEntitlement(shop, products.Entitlement{SKU: products.WhatsApp, State: products.StateActive}); err != nil {
		t.Fatal(err)
	}
	got = view(shop)
	if !got.Live || !got.WhatsAppPlanLive || !got.WhatsAppConnected || !got.ShopNameSet ||
		got.ReceiptTemplate != petshop.FeatureReady || !got.ReceiptsReady || len(got.Blockers) != 0 {
		t.Fatalf("ready shop = %+v", got)
	}
	// The admin switched the shop back to Products: the Pets bot still sends
	// receipts, so nothing is blocked.
	setMode(t, pg, shop, bot.VerticalNone)
	if got = view(shop); got.Vertical != bot.VerticalNone || !got.ReceiptsReady || len(got.Blockers) != 0 {
		t.Fatalf("ready shop in Products mode = %+v", got)
	}
	setMode(t, pg, shop, bot.VerticalPetShop)

	// The week: bills by receipt outcome, pets, customers and reminder consents.
	sent := petStoreBill(t, pg, shop, "919820066601", "", true)
	petExec(t, `update scheduled_messages set status='sent' where id=$1`, sent.Receipt.ID)
	petStoreBill(t, pg, shop, "919820066602", "", true)
	failed := petStoreBill(t, pg, shop, "919820066603", "", true)
	petExec(t, `update scheduled_messages set status='failed', last_error=$2 where id=$1`, failed.Receipt.ID, scheduler.ReasonSendFailed)
	petStoreBill(t, pg, shop, "919820066604", petshop.ReceiptSkipNoTemplate, false)
	old := petStoreBill(t, pg, shop, "919820066605", "", false)
	petExec(t, `update orders set created_at = now() - interval '9 days' where id=$1`, old.Order.ID)
	petExec(t, `update customer_profiles set created_at = now() - interval '9 days' where id=$1`, old.ProfileID)
	if _, err := pg.CreateSubject(ctx, shop, subjectNamed(sent.ProfileID, "Bruno")); err != nil {
		t.Fatal(err)
	}
	for profile, status := range map[string]consent.Status{sent.ProfileID: consent.StatusGranted,
		failed.ProfileID: consent.StatusRevoked, old.ProfileID: consent.StatusGranted} {
		if _, _, err := pg.SetConsent(ctx, consent.Consent{WorkspaceID: shop, CustomerProfileID: profile,
			Category: consent.CategoryReminders, Status: status, Source: consent.SourceCounterVerbal}); err != nil {
			t.Fatal(err)
		}
	}
	petExec(t, `update contact_consents set captured_at = now() - interval '9 days' where workspace_id=$1 and customer_profile_id=$2`,
		shop, old.ProfileID)

	got = view(shop)
	week := got.Last7Days
	if week.Bills != 4 || week.TotalPaise != 40000 || week.Total != "₹400" || week.ReceiptsSent != 1 || week.ReceiptsOnTheWay != 1 ||
		week.ReceiptsFailed != 2 || week.ReceiptsNotNeeded != 0 || week.ReceiptsFailedByReason[scheduler.ReasonSendFailed] != 1 ||
		week.ReceiptsFailedByReason[petshop.ReceiptSkipNoTemplate] != 1 || len(week.ReceiptsFailedByReason) != 2 {
		t.Fatalf("week receipts = %+v", week)
	}
	if want := (adminPetCountsJSON{Customers: 4, Pets: 1, ConsentsYes: 1, ConsentsStopped: 1}); week.adminPetCountsJSON != want {
		t.Fatalf("week counts = %+v, want %+v", week.adminPetCountsJSON, want)
	}
	if want := (adminPetCountsJSON{Customers: 5, Pets: 1, ConsentsYes: 2, ConsentsStopped: 1}); got.Totals != want {
		t.Fatalf("totals = %+v, want %+v", got.Totals, want)
	}
	var raw map[string]json.RawMessage
	decodeInto(t, adminGet(t, h, path(shop), admin), &raw)
	for _, k := range []string{"vertical", "pet_tools", "granted", "whatsapp_plan_live", "whatsapp_connected",
		"receipt_template", "shop_name_set", "receipts_ready", "blockers", "last_7_days", "totals"} {
		if _, ok := raw[k]; !ok {
			t.Errorf("response is missing %q", k)
		}
	}

	// One price: the shop's own WhatsApp plan lapsing changes nothing while Pets is live.
	petExec(t, `update workspace_products set state='canceled' where workspace_id=$1 and sku='whatsapp'`, shop)
	if got = view(shop); !got.WhatsAppPlanLive || !got.ReceiptsReady {
		t.Fatalf("whatsapp canceled, pets live = %+v", got)
	}
	// Pets lapses too: receipts stop, and the blockers say why.
	petExec(t, `update workspace_products set state='canceled' where workspace_id=$1 and sku='pet_shop'`, shop)
	if got = view(shop); got.WhatsAppPlanLive || !slices.Equal(got.Blockers, []string{petshop.ReceiptSkipNotLive, petshop.ReceiptSkipWANotLive}) {
		t.Fatalf("pets canceled = %+v", got)
	}
}
