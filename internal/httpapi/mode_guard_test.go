package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/products"
)

// Mode separation (S2a review fixes): writes and sends that must not cross
// modes. DB-gated unless noted.

// esServer wires a DB-backed server for Embedded Signup with a faked Graph API
// that owns the given numbers; the workspace is Live and in Pets mode.
func esServer(t *testing.T, owned ...string) (*Server, *bot.PostgresStore, http.Handler, string) {
	t.Helper()
	s, pg := knowledgeServer(t)
	if err := bot.SetEncryptionKey(strings.Repeat("cd", 32)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = bot.SetEncryptionKey("") })
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	http.DefaultTransport = metaFake{owned: owned, next: old}
	s.appSecret, s.metaAppID, s.metaConfigID = "sec", "app", "cfg"
	owner := randomTestUUID(t)
	ws, err := pg.GetOrCreateWorkspace(owner)
	if err != nil {
		t.Fatal(err)
	}
	if err := pg.SetEntitlement(ws.ID, products.Entitlement{SKU: products.WhatsApp, State: products.StateActive}); err != nil {
		t.Fatal(err)
	}
	setMode(t, pg, ws.ID, bot.VerticalPetShop)
	return s, pg, modeRouter(s, owner), ws.ID
}

func connectES(t *testing.T, h http.Handler, pnid string) {
	t.Helper()
	w := modeDo(t, h, http.MethodPost, "/api/whatsapp/embedded-signup",
		map[string]string{"code": "c", "waba_id": "waba-pet", "phone_number_id": pnid})
	if w.Code != http.StatusOK {
		t.Fatalf("connect %s in Pets = %d %s", pnid, w.Code, w.Body)
	}
}

// onlyPetsBotOn asserts the workspace has exactly one Pets bot, bound to pnid,
// whose id is not the squatted one.
func onlyPetsBotOn(t *testing.T, pg *bot.PostgresStore, wsID, pnid, notID string) {
	t.Helper()
	pets, _ := pg.ListByWorkspace(wsID, bot.VerticalPetShop)
	if len(pets) != 1 || pets[0].PhoneNumberID != pnid || pets[0].ID == notID {
		t.Fatalf("Pets bots = %+v, want one new bot (not %s) on %s", pets, notID, pnid)
	}
}

// F1: the new ES bot's id "wa-<pnid>" is taken by this workspace's own
// (unbound) Products bot. The connect makes a fresh Pets bot; the Products bot
// is not re-pointed or moved into Pets.
func TestModeESSameIDRepoint(t *testing.T) {
	pn := "pn-es-same-" + randomTestUUID(t)[:8]
	_, pg, h, ws := esServer(t, pn)
	held := "wa-" + pn
	if _, err := pg.SaveInWorkspace(bot.BotConfig{ID: held, Name: "Hotel", SystemPrompt: "x"}, ws); err != nil {
		t.Fatal(err)
	}
	connectES(t, h, pn)
	hotel, err := pg.GetInWorkspace(held, ws)
	if err != nil || hotel.Vertical != bot.VerticalNone || hotel.PhoneNumberID != "" || hotel.Name != "Hotel" {
		t.Fatalf("Products bot changed: %+v %v", hotel, err)
	}
	onlyPetsBotOn(t, pg, ws, pn, held)
}

// F1/F5: another workspace already owns the id "wa-<pnid>". The connect makes a
// real bot in the caller's workspace (no silent 200 that saved nothing) and the
// other workspace's bot is untouched.
func TestModeESSquat(t *testing.T) {
	pn := "pn-es-squat-" + randomTestUUID(t)[:8]
	_, pg, h, ws := esServer(t, pn)
	squatter, err := pg.GetOrCreateWorkspace(randomTestUUID(t))
	if err != nil {
		t.Fatal(err)
	}
	held := "wa-" + pn
	if _, err := pg.SaveInWorkspace(bot.BotConfig{ID: held, Name: "Squatter", SystemPrompt: "x"}, squatter.ID); err != nil {
		t.Fatal(err)
	}
	connectES(t, h, pn)
	got, err := pg.GetInWorkspace(held, squatter.ID)
	if err != nil || got.PhoneNumberID != "" || got.Name != "Squatter" {
		t.Fatalf("other workspace's bot changed: %+v %v", got, err)
	}
	onlyPetsBotOn(t, pg, ws, pn, held)
}

// F2: a client cannot pass a connector identity. A Pets product POSTed with the
// external key of a Products (WooCommerce) product is a plain new Pets product;
// the Products row keeps its price. Same for the bulk path.
func TestModeExternalUpsertCrossMode(t *testing.T) {
	s, pg := knowledgeServer(t)
	owner := randomTestUUID(t)
	ws, err := pg.GetOrCreateWorkspace(owner)
	if err != nil {
		t.Fatal(err)
	}
	woo, err := pg.SaveProductInWorkspace(ws.ID, bot.VerticalNone, bot.Product{Name: "Kurta", Price: "₹999", Active: true,
		ExternalSource: "woocommerce", ExternalID: "42"})
	if err != nil {
		t.Fatal(err)
	}
	setMode(t, pg, ws.ID, bot.VerticalPetShop)
	h := modeRouter(s, owner)
	ext := map[string]any{"name": "Kurta", "price": "1", "active": true, "external_source": "woocommerce", "external_id": "42"}
	w := modeDo(t, h, http.MethodPost, "/api/products", ext)
	var made bot.Product
	decodeInto(t, w, &made)
	if w.Code != http.StatusOK || made.ID == woo.ID || made.ExternalSource != "" {
		t.Fatalf("POST with an external key in Pets = %d %s (Products id %d)", w.Code, w.Body, woo.ID)
	}
	if w := modeDo(t, h, http.MethodPost, "/api/products/bulk", map[string]any{"products": []any{ext}}); w.Code != http.StatusOK {
		t.Fatalf("bulk with an external key in Pets = %d %s", w.Code, w.Body)
	}
	list, _ := pg.ListProductsByWorkspace(ws.ID, bot.VerticalNone)
	if len(list) != 1 || list[0].ID != woo.ID || list[0].Price != "₹999" {
		t.Fatalf("Products row after the Pets writes = %+v", list)
	}
	pets, _ := pg.ListProductsByWorkspace(ws.ID, bot.VerticalPetShop)
	if len(pets) != 2 {
		t.Fatalf("Pets catalogue = %+v, want the two plain products", pets)
	}
	for _, p := range pets {
		if p.ExternalSource != "" || p.ExternalID != "" {
			t.Errorf("Pets product kept a client external key: %+v", p)
		}
	}
}

// F3: "approve & ship" on the other mode's order is a 404 before any courier
// lookup; the own mode's order gets past the mode check.
func TestModeShipOtherModeOrder(t *testing.T) {
	s, pg := knowledgeServer(t)
	owner, wsID, _, _ := dualModeWorkspace(t, pg)
	h := modeRouter(s, owner)
	_, _, genOrder := otherModeRowIDs(t, pg, wsID, bot.VerticalNone)
	_, _, petOrder := otherModeRowIDs(t, pg, wsID, bot.VerticalPetShop)
	setMode(t, pg, wsID, bot.VerticalPetShop)
	if w := modeDo(t, h, http.MethodPost, "/api/orders/"+genOrder+"/ship", nil); w.Code != http.StatusNotFound {
		t.Fatalf("ship a Products order from Pets = %d %s, want 404", w.Code, w.Body)
	}
	if w := modeDo(t, h, http.MethodPost, "/api/orders/"+petOrder+"/ship", nil); w.Code == http.StatusNotFound {
		t.Fatalf("ship an own-mode order = 404 %s", w.Body)
	}
}

// F4 (no DB): until campaigns are mode-scoped (S2b), every campaign route that
// sends or prices a send answers 409 outside Products mode.
func TestCampaignSendsRefusedOutsideProducts(t *testing.T) {
	reached := false
	h := campaignSendsInProductsOnly(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	for _, mode := range []string{bot.VerticalPetShop, bot.VerticalNone} {
		reached = false
		r := httptest.NewRequest(http.MethodPost, "/api/marketing/campaigns/c1/send", nil)
		r = r.WithContext(context.WithValue(r.Context(), ctxKeyVertical, mode))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		pets := mode == bot.VerticalPetShop
		if pets && (w.Code != http.StatusConflict || reached || !strings.Contains(w.Body.String(), "Broadcasts in Pets are coming soon")) {
			t.Fatalf("Pets: %d %s reached=%v, want 409", w.Code, w.Body, reached)
		}
		if !pets && !reached {
			t.Fatal("Products: the campaign handler was not reached")
		}
	}
}

// F4 over the real router (DB): send, resume and send-preview are refused in
// Pets; listing campaigns is not.
func TestModeCampaignRoutesInPets(t *testing.T) {
	s, pg := knowledgeServer(t)
	owner, wsID, _, _ := dualModeWorkspace(t, pg)
	setMode(t, pg, wsID, bot.VerticalPetShop)
	h := modeRouter(s, owner)
	for _, c := range []struct{ method, path string }{
		{http.MethodPost, "/api/marketing/campaigns/c1/send"},
		{http.MethodPost, "/api/marketing/campaigns/c1/resume"},
		{http.MethodGet, "/api/marketing/campaigns/c1/send-preview"},
	} {
		if w := modeDo(t, h, c.method, c.path, nil); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "broadcasts_not_in_mode") {
			t.Errorf("%s %s in Pets = %d %s, want 409", c.method, c.path, w.Code, w.Body)
		}
	}
	if w := modeDo(t, h, http.MethodGet, "/api/marketing/campaigns", nil); w.Code == http.StatusConflict {
		t.Errorf("list campaigns in Pets = 409")
	}
}
