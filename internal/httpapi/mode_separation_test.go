package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/petshop"
	"github.com/memaddev/wabot/internal/products"
	"github.com/memaddev/wabot/internal/scheduler"
	"github.com/memaddev/wabot/internal/whatsapp"
)

// Mode separation (S2a), DB-gated: each mode of one workspace shows and writes
// only its own data; switching mode moves and deletes nothing.

func modeDo(t *testing.T, h http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var rd io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rd = bytes.NewReader(raw)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(method, path, rd))
	return w
}

func setMode(t *testing.T, pg *bot.PostgresStore, wsID, vertical string) {
	t.Helper()
	if err := pg.SetWorkspaceVertical(context.Background(), wsID, vertical); err != nil {
		t.Fatal(err)
	}
}

// dualModeWorkspace seeds one workspace with a full Products-mode fixture ("gen")
// and a full Pets fixture ("pet"); the workspace is left in Products mode.
func dualModeWorkspace(t *testing.T, pg *bot.PostgresStore) (owner, wsID string, gen, pet modeFixture) {
	t.Helper()
	owner = randomTestUUID(t)
	ws, err := pg.GetOrCreateWorkspace(owner)
	if err != nil {
		t.Fatal(err)
	}
	gen = seedModeFixture(t, pg, ws.ID, bot.VerticalNone, "gen")
	pet = seedModeFixture(t, pg, ws.ID, bot.VerticalPetShop, "pet")
	return owner, ws.ID, gen, pet
}

// listMentions decodes a JSON list and reports whether any element's field
// contains needle.
func listMentions(t *testing.T, body []byte, field, needle string) (n int, hit bool) {
	t.Helper()
	var rows []map[string]any
	if err := json.Unmarshal(body, &rows); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	for _, r := range rows {
		if strings.Contains(fmt.Sprint(r[field]), needle) {
			hit = true
		}
	}
	return len(rows), hit
}

// assertOnlyMode checks every listed endpoint returns only mine's rows and none
// of other's, and that other's bot-scoped URLs and rows answer 404.
func assertOnlyMode(t *testing.T, h http.Handler, label string, mine, other modeFixture, mineTag, otherTag string) {
	t.Helper()
	for _, c := range []struct{ path, field string }{
		{"/api/bots", "id"},
		{"/api/products", "name"},
		{"/api/categories", "name"},
		{"/api/orders", "customer_name"},
	} {
		body := modeGet(t, h, c.path)
		n, leak := listMentions(t, body, c.field, otherTag)
		_, own := listMentions(t, body, c.field, mineTag)
		if leak || !own || n == 0 {
			t.Errorf("%s: %s returned %s (other mode leaked=%v, own present=%v)", label, c.path, body, leak, own)
		}
	}
	var st bot.DashboardStats
	if err := json.Unmarshal(modeGet(t, h, "/api/stats"), &st); err != nil {
		t.Fatal(err)
	}
	if st.Bots != 1 || st.Products != 2 || st.CommerceOrders != 1 || st.Conversations != 1 || st.Enquiries != 1 ||
		st.NeedsReply != 1 || len(st.Recent) != 1 || st.Recent[0].BotID != mine.botID {
		t.Errorf("%s: stats = %+v", label, st)
	}
	for _, p := range []string{"", "/conversations", "/conversations/" + other.waID, "/events", "/stats", "/knowledge"} {
		if w := modeDo(t, h, http.MethodGet, "/api/bots/"+other.botID+p, nil); w.Code != http.StatusNotFound {
			t.Errorf("%s: GET other-mode bot%s = %d, want 404", label, p, w.Code)
		}
	}
	if w := modeDo(t, h, http.MethodPut, "/api/bots/"+other.botID, map[string]any{"name": "hijack"}); w.Code != http.StatusNotFound {
		t.Errorf("%s: PUT other-mode bot = %d", label, w.Code)
	}
	if w := modeDo(t, h, http.MethodDelete, "/api/bots/"+other.botID, nil); w.Code != http.StatusNotFound {
		t.Errorf("%s: DELETE other-mode bot = %d", label, w.Code)
	}
}

// otherModeRowIDs returns one product, category and order id of the mode the
// workspace is NOT in right now (read straight from the store).
func otherModeRowIDs(t *testing.T, pg *bot.PostgresStore, wsID, vertical string) (pid int64, cid, oid string) {
	t.Helper()
	prods, _ := pg.ListProductsByWorkspace(wsID, vertical)
	cats, _ := pg.ListCategories(wsID, vertical)
	ords, _ := pg.ListOrdersByWorkspace(wsID, vertical)
	if len(prods) == 0 || len(cats) == 0 || len(ords) == 0 {
		t.Fatalf("fixture missing rows in mode %q", vertical)
	}
	return prods[0].ID, cats[0].ID, ords[0].ID
}

// assertRowWritesRefused: product, category and order writes aimed at the other
// mode's rows answer 404 (and, proven by the byte-identical switch back, change nothing).
func assertRowWritesRefused(t *testing.T, h http.Handler, label string, pid int64, cid, oid string) {
	t.Helper()
	pp := "/api/products/" + strconv.FormatInt(pid, 10)
	for _, c := range []struct {
		method, path string
		body         any
	}{
		{http.MethodPut, pp, map[string]any{"name": "hijack", "price": "₹1"}},
		{http.MethodDelete, pp, nil},
		{http.MethodPut, "/api/categories/" + cid, map[string]any{"name": "hijack"}},
		{http.MethodDelete, "/api/categories/" + cid, nil},
		{http.MethodGet, "/api/orders/" + oid, nil},
		{http.MethodPut, "/api/orders/" + oid + "/status", map[string]any{"status": "cancelled"}},
	} {
		if w := modeDo(t, h, c.method, c.path, c.body); w.Code != http.StatusNotFound {
			t.Errorf("%s: %s %s on other mode = %d %s, want 404", label, c.method, c.path, w.Code, w.Body)
		}
	}
}

// Check 2: active Pets never returns Products rows (and the reverse); switching
// back returns the original Products bytes; nothing is deleted.
func TestModePetNeverReturnsGeneral(t *testing.T) {
	s, pg := knowledgeServer(t)
	owner, wsID, gen, pet := dualModeWorkspace(t, pg)
	reg, err := bot.LoadRegistry(pg)
	if err != nil {
		t.Fatal(err)
	}
	s.registry = reg
	h := modeRouter(s, owner)
	endpoints := generalEndpoints(gen)
	before := map[string][]byte{}
	for name, path := range endpoints {
		before[name] = modeGet(t, h, path)
	}

	assertOnlyMode(t, h, "Products", gen, pet, "gen", "pet")
	pid, cid, oid := otherModeRowIDs(t, pg, wsID, bot.VerticalPetShop)
	assertRowWritesRefused(t, h, "Products", pid, cid, oid)

	setMode(t, pg, wsID, bot.VerticalPetShop)
	assertOnlyMode(t, h, "Pets", pet, gen, "pet", "gen")
	pid, cid, oid = otherModeRowIDs(t, pg, wsID, bot.VerticalNone)
	assertRowWritesRefused(t, h, "Pets", pid, cid, oid)

	// Writes in Pets land in Pets: a new bot, product and category.
	w := modeDo(t, h, http.MethodPost, "/api/bots", map[string]any{"name": "Pets helper " + wsID[:8], "system_prompt": "x", "vertical": ""})
	var made bot.BotConfig
	decodeInto(t, w, &made)
	if w.Code != http.StatusOK || made.Vertical != bot.VerticalPetShop {
		t.Fatalf("create bot in Pets = %d %s", w.Code, w.Body)
	}
	if w := modeDo(t, h, http.MethodPost, "/api/products", map[string]any{"name": "Cat litter", "price": "₹299", "active": true}); w.Code != http.StatusOK {
		t.Fatalf("create product in Pets = %d %s", w.Code, w.Body)
	}
	// Contract step (0063): a category name the other mode holds is allowed once
	// per mode — a new Pets row, never the Products one.
	w = modeDo(t, h, http.MethodPost, "/api/categories", map[string]any{"name": "Rooms gen"})
	var petCat struct{ ID, Name string }
	decodeInto(t, w, &petCat)
	genCats, _ := pg.ListCategories(wsID, bot.VerticalNone)
	genCatID := ""
	for _, c := range genCats {
		if c.Name == "Rooms gen" {
			genCatID = c.ID
		}
	}
	if w.Code != http.StatusOK || petCat.ID == "" || genCatID == "" || petCat.ID == genCatID {
		t.Errorf("category name held by Products, created in Pets = %d %s (Products id %q), want 200 with a new id", w.Code, w.Body, genCatID)
	}
	if list, _ := pg.ListProductsByWorkspace(wsID, bot.VerticalPetShop); len(list) != 3 {
		t.Errorf("Pets catalogue = %d products, want 3", len(list))
	}
	if made.ID != "" {
		if w := modeDo(t, h, http.MethodDelete, "/api/bots/"+made.ID, nil); w.Code != http.StatusNoContent {
			t.Errorf("delete own-mode bot = %d", w.Code)
		}
	}

	setMode(t, pg, wsID, bot.VerticalNone)
	for name, path := range endpoints {
		if got := modeGet(t, h, path); !bytes.Equal(got, before[name]) {
			t.Errorf("%s changed across a Pets round trip\n got: %s\nwant: %s", name, got, before[name])
		}
	}
	if list, _ := pg.ListProductsByWorkspace(wsID, bot.VerticalNone); len(list) != 2 {
		t.Errorf("Products catalogue = %d after the round trip, want 2", len(list))
	}
}

// metaFake answers the four Graph calls Embedded Signup makes; the WABA owns
// every number in owned.
type metaFake struct {
	owned []string
	next  http.RoundTripper
}

func (m metaFake) RoundTrip(r *http.Request) (*http.Response, error) {
	if !strings.HasSuffix(r.URL.Host, "facebook.com") {
		return m.next.RoundTrip(r)
	}
	body := `{"success":true}`
	switch {
	case strings.Contains(r.URL.Path, "oauth/access_token"):
		body = `{"access_token":"es-token"}`
	case strings.HasSuffix(r.URL.Path, "/phone_numbers"):
		ids := make([]map[string]string, len(m.owned))
		for i, id := range m.owned {
			ids[i] = map[string]string{"id": id}
		}
		raw, _ := json.Marshal(map[string]any{"data": ids})
		body = string(raw)
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)),
		Header: http.Header{"Content-Type": {"application/json"}}, Request: r}, nil
}

// Check 5: connecting a number in Pets with only a bound Products (hotel) bot
// creates a new Pets bot; the hotel bot's number never moves. The hotel's own
// number is refused in Pets with a clear 409.
func TestModeEmbeddedSignupInPets(t *testing.T) {
	s, pg := knowledgeServer(t)
	if err := bot.SetEncryptionKey(strings.Repeat("cd", 32)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = bot.SetEncryptionKey("") })
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	s.appSecret, s.metaAppID, s.metaConfigID = "sec", "app", "cfg"

	owner := randomTestUUID(t)
	ws, _ := pg.GetOrCreateWorkspace(owner)
	hotelPN := "pn-es-hotel-" + ws.ID[:8]
	if _, err := pg.SaveInWorkspace(bot.BotConfig{ID: "itest-es-hotel-" + ws.ID[:8], Name: "Hotel", SystemPrompt: "x", PhoneNumberID: hotelPN}, ws.ID); err != nil {
		t.Fatal(err)
	}
	if err := pg.SetEntitlement(ws.ID, products.Entitlement{SKU: products.WhatsApp, State: products.StateActive}); err != nil {
		t.Fatal(err)
	}
	setMode(t, pg, ws.ID, bot.VerticalPetShop)
	h := modeRouter(s, owner)

	petPN := "pn-es-pet-" + ws.ID[:8]
	http.DefaultTransport = metaFake{owned: []string{hotelPN, petPN, petPN + "x"}, next: old}
	w := modeDo(t, h, http.MethodPost, "/api/whatsapp/embedded-signup", map[string]string{"code": "c", "waba_id": "waba-1", "phone_number_id": hotelPN})
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "Products-mode bot") {
		t.Fatalf("hotel number connected in Pets = %d %s, want 409", w.Code, w.Body)
	}
	w = modeDo(t, h, http.MethodPost, "/api/whatsapp/embedded-signup", map[string]string{"code": "c", "waba_id": "waba-pet", "phone_number_id": petPN})
	if w.Code != http.StatusOK {
		t.Fatalf("connect in Pets = %d %s", w.Code, w.Body)
	}
	hotel, err := pg.GetInWorkspace("itest-es-hotel-"+ws.ID[:8], ws.ID)
	if err != nil || hotel.PhoneNumberID != hotelPN || hotel.Vertical != bot.VerticalNone {
		t.Fatalf("hotel bot moved: %+v %v", hotel, err)
	}
	pets, _ := pg.ListByWorkspace(ws.ID, bot.VerticalPetShop)
	if len(pets) != 1 || pets[0].PhoneNumberID != petPN {
		t.Fatalf("Pets bots = %+v, want one new bot on %s", pets, petPN)
	}
	if _, _, waba, _ := pg.MarketingCreds(ws.ID, bot.VerticalNone); waba == "waba-pet" {
		t.Error("the Pets WABA was stamped on the Products bot")
	}
	// A named bot of the other mode is not attachable either.
	w = modeDo(t, h, http.MethodPost, "/api/whatsapp/embedded-signup", map[string]string{"code": "c", "waba_id": "waba-pet", "phone_number_id": petPN + "x", "bot_id": hotel.ID})
	if w.Code != http.StatusNotFound {
		t.Errorf("connect onto the Products bot from Pets = %d %s, want 404", w.Code, w.Body)
	}
	if hotel, _ = pg.GetInWorkspace(hotel.ID, ws.ID); hotel.PhoneNumberID != hotelPN {
		t.Fatalf("hotel number re-pointed to %s", hotel.PhoneNumberID)
	}
}

// recordingClient captures which number a scheduled template went out from.
type recordingClient struct{ pnids []string }

func (c *recordingClient) SendTemplate(_ context.Context, _, pnid, _ string, _ whatsapp.TemplateMessage) (string, error) {
	c.pnids = append(c.pnids, pnid)
	return "wamid.mode", nil
}

// Check 4: receipts, reminders and the consent ask go out from the Pets bot's
// number only. With only a Products number bound, nothing is queued or sent.
func TestModePetSendsUsePetNumberOnly(t *testing.T) {
	s, pg := knowledgeServer(t)
	ws := petWorkspace(t, pg, true)
	if err := pg.SetEntitlement(ws, products.Entitlement{SKU: products.PetShop, State: products.StateActive}); err != nil {
		t.Fatal(err)
	}
	connectForReceipts(t, pg, ws)
	petBot, _ := pg.GetInWorkspace("itest-pet-"+ws[:8], ws)
	// Turn the fixture into "only a Products number": the Pets bot loses its
	// number and a Products-mode hotel bot holds one.
	petNumber := petBot.PhoneNumberID
	petBot.PhoneNumberID = ""
	if _, err := pg.SaveInWorkspace(petBot, ws); err != nil {
		t.Fatal(err)
	}
	hotelPN := "pn-hotel-" + ws[:8]
	if _, err := pg.SaveInWorkspace(bot.BotConfig{ID: "itest-hotel-" + ws[:8], Name: "Hotel", SystemPrompt: "x", PhoneNumberID: hotelPN}, ws); err != nil {
		t.Fatal(err)
	}

	bill := func(key string) billJSON {
		t.Helper()
		w := petCall(s, ws, http.MethodPost, "/pet/bills", map[string]any{
			"phone": "98200 33333", "name": "Ravi", "idempotency_key": key, "payment": "cash",
			"items": []map[string]any{{"name": "Chew toy", "unit_price_paise": 19900, "qty": 1}},
		})
		var got billJSON
		decodeInto(t, w, &got)
		if w.Code != http.StatusCreated {
			t.Fatalf("bill %s = %d %s", key, w.Code, w.Body)
		}
		return got
	}
	if got := bill("mode-1"); got.Receipt.Status == petshop.ReceiptQueued || got.Receipt.Reason != "whatsapp_not_connected" {
		t.Fatalf("receipt with only a Products number = %+v, want not_connected", got.Receipt)
	}
	if s.connectedBot(ws, bot.VerticalPetShop) != nil {
		t.Fatal("the consent ask would use a Products number")
	}
	client := &recordingClient{}
	sender := scheduler.NewTemplateSender(pg, pg, client)
	out := scheduler.Outgoing{WorkspaceID: ws, Vertical: bot.VerticalPetShop, To: "919820033333", TemplateKey: "ss_pet_receipt"}
	if _, err := sender.Send(context.Background(), out); !errors.Is(err, scheduler.ErrNotConnected) || len(client.pnids) != 0 {
		t.Fatalf("reminder with only a Products number: err=%v sent from %v", err, client.pnids)
	}

	// The Pets number connected: every pet send uses it, never the hotel's.
	petBot.PhoneNumberID = petNumber
	if _, err := pg.SaveInWorkspace(petBot, ws); err != nil {
		t.Fatal(err)
	}
	if got := bill("mode-2"); got.Receipt.Status != petshop.ReceiptQueued {
		t.Fatalf("receipt with the Pets number = %+v, want queued", got.Receipt)
	}
	if b := s.connectedBot(ws, bot.VerticalPetShop); b == nil || b.PhoneNumberID != petNumber {
		t.Fatalf("consent ask bot = %+v, want the Pets number", b)
	}
	tpls, _ := pg.ListMarketingTemplates(ws, bot.VerticalPetShop)
	for _, tp := range tpls {
		if tp.MetaName() == out.TemplateKey {
			params := make([]string, marketing.TemplateVariableCount(tp.Body))
			for i := range params {
				params[i] = "x"
			}
			out.Payload, _ = json.Marshal(scheduler.Payload{BodyParams: params})
		}
	}
	if _, err := sender.Send(context.Background(), out); err != nil || len(client.pnids) != 1 || client.pnids[0] != petNumber {
		t.Fatalf("reminder sent from %v (err %v), want only %s", client.pnids, err, petNumber)
	}
}
