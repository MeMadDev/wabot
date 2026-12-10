package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/consent"
	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/petshop"
	"github.com/memaddev/wabot/internal/products"
	"github.com/memaddev/wabot/internal/scheduler"
	"github.com/memaddev/wabot/internal/subjects"
	"github.com/memaddev/wabot/internal/whatsapp"
)

// DB-gated handler tests for the pet shop API (slice 2). LOCAL test Postgres only.

func petCall(s *Server, wsID, method, path string, body any) *httptest.ResponseRecorder {
	r := chi.NewRouter()
	r.Route("/pet", s.petRoutes)
	r.Route("/admin", func(r chi.Router) { r.Put("/workspaces/{wsID}/vertical", s.adminSetWorkspaceVertical) })
	var rd io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rd = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, rd)
	req = req.WithContext(context.WithValue(req.Context(), ctxKeyWorkspace, wsID))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func decodeInto(t *testing.T, w *httptest.ResponseRecorder, v any) {
	t.Helper()
	if err := json.Unmarshal(w.Body.Bytes(), v); err != nil {
		t.Fatalf("decode %q: %v", w.Body.String(), err)
	}
}

// petWorkspace makes a fresh workspace; pet=true switches it to the vertical and
// grants a trial ("test") pet_shop entitlement, so the pet tools answer.
func petWorkspace(t *testing.T, pg *bot.PostgresStore, pet bool) string {
	t.Helper()
	ws, err := pg.GetOrCreateWorkspace(randomTestUUID(t))
	if err != nil {
		t.Fatal(err)
	}
	if pet {
		if err := pg.SetWorkspaceVertical(context.Background(), ws.ID, bot.VerticalPetShop); err != nil {
			t.Fatal(err)
		}
		if err := pg.SetEntitlement(ws.ID, products.Entitlement{SKU: products.PetShop, State: products.StateTest}); err != nil {
			t.Fatal(err)
		}
	}
	return ws.ID
}

func subjectNamed(profileID, name string) subjects.Subject {
	return subjects.Subject{CustomerProfileID: profileID, Name: name}
}

func timeNowPlusDay() time.Time { return time.Now().Add(24 * time.Hour) }

// petPool opens the local test DB for raw statements (closed with the test).
func petPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// petExec runs a raw statement against the local test DB (to age a row).
func petExec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := petPool(t).Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

// petSentTemplate records a template we sent the customer and returns its wamid,
// so a consent tap can reply to it (taps must answer one of our messages).
func petSentTemplate(t *testing.T, wsID, profileID string) string {
	t.Helper()
	wamid := "wamid.test-" + petshop.NewID()
	petExec(t, `insert into scheduled_messages (workspace_id, customer_profile_id, kind, category, due_at, status, wa_message_id)
		values ($1, $2, 'refill_due', 'reminders', now(), 'cancelled', $3)`, wsID, profileID, wamid)
	return wamid
}

var petGatedRoutes = []struct{ method, path string }{
	{http.MethodGet, "/pet/today"},
	{http.MethodGet, "/pet/customers"},
	{http.MethodGet, "/pet/customers/lookup?phone=9820012345"},
	{http.MethodGet, "/pet/customers/00000000-0000-4000-8000-000000000000"},
	{http.MethodGet, "/pet/customers/00000000-0000-4000-8000-000000000000/scheduled"},
	{http.MethodPut, "/pet/customers/00000000-0000-4000-8000-000000000000/consent"},
	{http.MethodPost, "/pet/customers/00000000-0000-4000-8000-000000000000/consent/ask"},
	{http.MethodPost, "/pet/pets"},
	{http.MethodGet, "/pet/pets/00000000-0000-4000-8000-000000000000"},
	{http.MethodPut, "/pet/pets/00000000-0000-4000-8000-000000000000"},
	{http.MethodPut, "/pet/pets/00000000-0000-4000-8000-000000000000/status"},
	{http.MethodPost, "/pet/bills"},
	{http.MethodGet, "/pet/bills"},
	{http.MethodGet, "/pet/bills/00000000-0000-4000-8000-000000000000"},
	{http.MethodDelete, "/pet/bills/00000000-0000-4000-8000-000000000000"},
	{http.MethodGet, "/pet/settings/send-window"},
	{http.MethodPut, "/pet/settings/send-window"},
	{http.MethodGet, "/pet/templates"},
	{http.MethodPost, "/pet/templates/submit"},
}

func TestPetGatingAndActivation(t *testing.T) {
	s, pg := knowledgeServer(t)
	ws := petWorkspace(t, pg, false)

	// A workspace without the vertical sees none of the pet routes — and nothing is written.
	for _, rt := range petGatedRoutes {
		body := map[string]any{"phone": "9820012345", "name": "Bruno", "idempotency_key": "k", "payment": "cash",
			"items": []map[string]any{{"name": "Toy", "unit_price_paise": 100, "qty": 1}}}
		if w := petCall(s, ws, rt.method, rt.path, body); w.Code != http.StatusNotFound {
			t.Errorf("%s %s on non-pet workspace = %d, want 404", rt.method, rt.path, w.Code)
		}
	}
	if list, _ := pg.ListProductsByWorkspace(ws, bot.VerticalPetShop); len(list) != 0 {
		t.Fatal("a gated route wrote a product")
	}
	// No workspace in context (dev mode) is also 404, including status/activate.
	for _, p := range []string{"/pet/status", "/pet/activate", "/pet/today"} {
		m := http.MethodGet
		if p == "/pet/activate" {
			m = http.MethodPost
		}
		if w := petCall(s, "", m, p, nil); w.Code != http.StatusNotFound {
			t.Errorf("%s without workspace = %d", p, w.Code)
		}
	}

	var st petStatusJSON
	w := petCall(s, ws, http.MethodGet, "/pet/status", nil)
	decodeInto(t, w, &st)
	if w.Code != http.StatusOK || st.Enabled || !st.CanActivate || st.Granted || st.Entitlement != "" {
		t.Fatalf("status = %d %+v", w.Code, st)
	}
	// Turning on pet mode needs no entitlement (it is only the look) and is idempotent.
	for i := 0; i < 2; i++ {
		w = petCall(s, ws, http.MethodPost, "/pet/activate", nil)
		decodeInto(t, w, &st)
		if w.Code != http.StatusOK || !st.Enabled || st.Vertical != bot.VerticalPetShop || st.CanActivate || st.Granted || st.Live {
			t.Fatalf("activate #%d = %d %+v", i+1, w.Code, st)
		}
	}
	// Pet mode alone keeps every tool dark — a pets-host signup sees nothing; All-Access doesn't count.
	if err := pg.SetEntitlement(ws, products.Entitlement{SKU: products.AllAccess, State: products.StateActive}); err != nil {
		t.Fatal(err)
	}
	for _, rt := range petGatedRoutes {
		if w := petCall(s, ws, rt.method, rt.path, nil); w.Code != http.StatusNotFound {
			t.Errorf("%s %s in pet mode without a grant = %d, want 404", rt.method, rt.path, w.Code)
		}
	}
	if live, _ := pg.EntitledTo(ws, products.PetShop); live {
		t.Fatal("All-Access must not entitle the pet shop service")
	}
	if live, _ := pg.EntitledTo(ws, products.WhatsApp); !live {
		t.Fatal("All-Access must still entitle every pillar")
	}
	// test / active / past_due unlock the tools; canceled locks them again.
	for _, c := range []struct {
		state         products.State
		granted, live bool
	}{
		{products.StateTest, true, false},
		{products.StateActive, true, true},
		{products.StatePastDue, true, true},
		{products.StateCanceled, false, false},
	} {
		if err := pg.SetEntitlement(ws, products.Entitlement{SKU: products.PetShop, State: c.state}); err != nil {
			t.Fatal(err)
		}
		decodeInto(t, petCall(s, ws, http.MethodGet, "/pet/status", nil), &st)
		if st.Entitlement != string(c.state) || st.Granted != c.granted || st.Live != c.live || !st.Enabled {
			t.Errorf("status with %s = %+v", c.state, st)
		}
		want := http.StatusNotFound
		if c.granted {
			want = http.StatusOK
		}
		for _, p := range []string{"/pet/today", "/pet/customers"} {
			if w := petCall(s, ws, http.MethodGet, p, nil); w.Code != want {
				t.Errorf("%s with %s = %d, want %d", p, c.state, w.Code, want)
			}
		}
	}
	// A grant without pet mode still keeps the tools dark (the vertical is required too).
	granted := petWorkspace(t, pg, false)
	if err := pg.SetEntitlement(granted, products.Entitlement{SKU: products.PetShop, State: products.StateActive}); err != nil {
		t.Fatal(err)
	}
	if w := petCall(s, granted, http.MethodGet, "/pet/today", nil); w.Code != http.StatusNotFound {
		t.Fatalf("grant without pet mode = %d", w.Code)
	}
	decodeInto(t, petCall(s, granted, http.MethodGet, "/pet/status", nil), &st)
	if st.Enabled || !st.Granted || !st.Live || !st.CanActivate {
		t.Fatalf("granted, not in pet mode: %+v", st)
	}

	// Admin can set and clear the vertical (ws2 holds a grant, so only the vertical gates it).
	ws2 := granted
	if w := petCall(s, "", http.MethodPut, "/admin/workspaces/"+ws2+"/vertical", map[string]string{"vertical": "petshop"}); w.Code != http.StatusBadRequest {
		t.Fatalf("admin unknown vertical = %d", w.Code)
	}
	if w := petCall(s, "", http.MethodPut, "/admin/workspaces/00000000-0000-4000-8000-000000000000/vertical", map[string]string{"vertical": "pet_shop"}); w.Code != http.StatusNotFound {
		t.Fatalf("admin missing workspace = %d", w.Code)
	}
	if w := petCall(s, "", http.MethodPut, "/admin/workspaces/"+ws2+"/vertical", map[string]string{"vertical": "pet_shop"}); w.Code != http.StatusNoContent {
		t.Fatalf("admin set = %d", w.Code)
	}
	if w := petCall(s, ws2, http.MethodGet, "/pet/customers", nil); w.Code != http.StatusOK {
		t.Fatalf("after admin set = %d", w.Code)
	}
	if w := petCall(s, "", http.MethodPut, "/admin/workspaces/"+ws2+"/vertical", map[string]string{"vertical": ""}); w.Code != http.StatusNoContent {
		t.Fatalf("admin clear = %d", w.Code)
	}
	if w := petCall(s, ws2, http.MethodGet, "/pet/customers", nil); w.Code != http.StatusNotFound {
		t.Fatalf("after admin clear = %d", w.Code)
	}
}

// otherVerticalStore is a store whose workspace already runs another vertical
// (only none and pet_shop exist today).
type otherVerticalStore struct{ *bot.PostgresStore }

func (otherVerticalStore) AdoptWorkspaceVertical(context.Context, string, string) (string, error) {
	return "clinic", nil
}

// Self-serve activation never overwrites a different vertical: 409, nothing written.
func TestPetActivateOtherVertical(t *testing.T) {
	s, pg := knowledgeServer(t)
	ws := petWorkspace(t, pg, false)
	other := &Server{store: otherVerticalStore{pg}, log: s.log}
	w := petCall(other, ws, http.MethodPost, "/pet/activate", nil)
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), `"code":"`+petCodeVerticalConflict+`"`) {
		t.Fatalf("activate over another vertical = %d %s", w.Code, w.Body)
	}
	if got, _ := pg.GetWorkspace(ws); got.Vertical != bot.VerticalNone {
		t.Fatalf("vertical written: %q", got.Vertical)
	}
}

func TestPetPetsCustomersAndIDOR(t *testing.T) {
	s, pg := knowledgeServer(t)
	a, b := petWorkspace(t, pg, true), petWorkspace(t, pg, true)

	// "+ Pet" for a brand-new customer by phone creates the customer.
	w := petCall(s, a, http.MethodPost, "/pet/pets", map[string]any{"phone": "98200 11111", "customer_name": "Asha",
		"name": "Bruno", "species": "Dog", "breed": "Indie", "birthday": "2022-03-01"})
	if w.Code != http.StatusCreated {
		t.Fatalf("create pet = %d %s", w.Code, w.Body)
	}
	var pet struct {
		ID, CustomerProfileID, Species, Status string
	}
	var raw map[string]any
	decodeInto(t, w, &raw)
	pet.ID, pet.CustomerProfileID, pet.Species = raw["id"].(string), raw["customer_profile_id"].(string), raw["species"].(string)
	if pet.Species != "dog" {
		t.Fatalf("species = %q", pet.Species)
	}
	for _, bad := range []map[string]any{
		{"phone": "9820011111", "name": "X", "species": "lizard"},
		{"phone": "9820011111", "name": ""},
		{"name": "No owner"},
		{"phone": "9820011111", "name": "X", "birthday": "03/01/2022"},
	} {
		if w := petCall(s, a, http.MethodPost, "/pet/pets", bad); w.Code != http.StatusBadRequest {
			t.Errorf("bad pet %v = %d", bad, w.Code)
		}
	}

	// Counter lookup returns name + pets + consent state.
	var look struct {
		Found    bool
		Customer petCustomerJSON
	}
	w = petCall(s, a, http.MethodGet, "/pet/customers/lookup?phone=%2B91%2098200%2011111", nil)
	decodeInto(t, w, &look)
	if !look.Found || look.Customer.Name != "Asha" || len(look.Customer.Pets) != 1 || look.Customer.Reminders.Status != "not_asked" {
		t.Fatalf("lookup = %+v", look)
	}
	if w := petCall(s, a, http.MethodGet, "/pet/customers/lookup?phone=9820099999", nil); !strings.Contains(w.Body.String(), `"found":false`) {
		t.Fatalf("unknown lookup = %s", w.Body)
	}
	if w := petCall(s, b, http.MethodGet, "/pet/customers/lookup?phone=9820011111", nil); !strings.Contains(w.Body.String(), `"found":false`) {
		t.Fatalf("lookup leaks across workspaces: %s", w.Body)
	}

	cid := pet.CustomerProfileID
	// Workspace B gets 404 on every id of A's.
	for _, c := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, "/pet/customers/" + cid, nil},
		{http.MethodGet, "/pet/customers/" + cid + "/scheduled", nil},
		{http.MethodPut, "/pet/customers/" + cid + "/consent", map[string]string{"status": "granted"}},
		{http.MethodPost, "/pet/customers/" + cid + "/consent/ask", nil},
		{http.MethodGet, "/pet/pets/" + pet.ID, nil},
		{http.MethodPut, "/pet/pets/" + pet.ID, map[string]string{"name": "Stolen"}},
		{http.MethodPut, "/pet/pets/" + pet.ID + "/status", map[string]string{"status": "archived"}},
		{http.MethodPost, "/pet/pets", map[string]string{"customer_id": cid, "name": "Intruder"}},
		{http.MethodGet, "/pet/customers/not-a-uuid", nil},
	} {
		if w := petCall(s, b, c.method, c.path, c.body); w.Code != http.StatusNotFound {
			t.Errorf("B %s %s = %d, want 404", c.method, c.path, w.Code)
		}
	}
	if got, _ := pg.GetSubject(context.Background(), a, pet.ID); got.Name != "Bruno" || got.Status != "active" {
		t.Fatalf("A's pet changed by B: %+v", got)
	}

	// Edit + in memory (cancels the pet's queued reminders).
	if w := petCall(s, a, http.MethodPut, "/pet/pets/"+pet.ID, map[string]string{"name": "Bruno Jr", "species": "dog"}); w.Code != http.StatusOK {
		t.Fatalf("update = %d %s", w.Code, w.Body)
	}
	if _, err := pg.EnqueueScheduled(context.Background(), scheduler.Message{WorkspaceID: a, CustomerProfileID: cid,
		SubjectID: pet.ID, Kind: "care_due", Category: consent.CategoryReminders, DueAt: timeNowPlusDay()}); err != nil {
		t.Fatal(err)
	}
	w = petCall(s, a, http.MethodPut, "/pet/pets/"+pet.ID+"/status", map[string]string{"status": "in_memory"})
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"reminders_cancelled":1`) {
		t.Fatalf("in memory = %d %s", w.Code, w.Body)
	}
	if w := petCall(s, a, http.MethodPut, "/pet/pets/"+pet.ID+"/status", map[string]string{"status": "gone"}); w.Code != http.StatusBadRequest {
		t.Fatalf("bad status = %d", w.Code)
	}

	// Consent: staff verbal grant, then a customer's own stop locks it.
	if w := petCall(s, a, http.MethodPut, "/pet/customers/"+cid+"/consent", map[string]string{"status": "granted"}); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "counter_verbal") {
		t.Fatalf("grant = %d %s", w.Code, w.Body)
	}
	if ok, err := pg.RecordPetConsentTap(context.Background(), a, bot.VerticalPetShop, "919820011111", petSentTemplate(t, a, cid), false); err != nil || !ok {
		t.Fatalf("customer stop: %v %v", ok, err)
	}
	if w := petCall(s, a, http.MethodPut, "/pet/customers/"+cid+"/consent", map[string]string{"status": "granted"}); w.Code != http.StatusConflict {
		t.Fatalf("staff re-grant after customer stop = %d", w.Code)
	}
	// The consent question needs the service live.
	if w := petCall(s, a, http.MethodPost, "/pet/customers/"+cid+"/consent/ask", nil); w.Code != http.StatusForbidden {
		t.Fatalf("ask while not live = %d", w.Code)
	}

	// The list: pet parents AND bill-only customers, each with consent + opt-out state.
	if w := petCall(s, a, http.MethodPost, "/pet/bills", map[string]any{"phone": "9820022222", "name": "Ravi",
		"payment": "cash", "idempotency_key": "list-1",
		"items": []map[string]any{{"name": "Toy", "unit_price_paise": 100, "qty": 1}}}); w.Code != http.StatusCreated {
		t.Fatalf("bill-only customer bill = %d %s", w.Code, w.Body)
	}
	ravi, err := pg.GetProfileByPhone(a, "919820022222")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := pg.SetConsent(context.Background(), consent.Consent{WorkspaceID: a, CustomerProfileID: ravi.ID,
		Category: consent.CategoryWhatsApp, Status: consent.StatusRevoked, Source: consent.SourceStopKeyword}); err != nil {
		t.Fatal(err)
	}
	type listRow struct {
		ID               string
		Pets             []subjects.Subject
		Reminders        petConsentJSON
		WhatsAppOptedOut bool `json:"whatsapp_opted_out"`
	}
	var list struct{ Customers []listRow }
	decodeInto(t, petCall(s, a, http.MethodGet, "/pet/customers", nil), &list)
	byID := map[string]listRow{}
	for _, c := range list.Customers {
		byID[c.ID] = c
	}
	asha, rv := byID[cid], byID[ravi.ID]
	if len(list.Customers) != 2 || len(asha.Pets) != 1 || asha.Reminders.Status != "revoked" ||
		asha.Reminders.Source != string(consent.SourceCustomerTap) || asha.Reminders.CapturedAt == nil || asha.WhatsAppOptedOut {
		t.Fatalf("pet parent row = %+v (list %+v)", asha, list)
	}
	if rv.ID == "" || len(rv.Pets) != 0 || rv.Reminders.Status != "not_asked" || !rv.WhatsAppOptedOut {
		t.Fatalf("bill-only row = %+v", rv)
	}
	decodeInto(t, petCall(s, b, http.MethodGet, "/pet/customers", nil), &list)
	if len(list.Customers) != 0 {
		t.Fatal("B sees A's pet parents")
	}
}

// liveConnected makes a workspace's pet shop live, connects a WhatsApp number and
// approves the English receipt template, so receipts can be queued.
func liveConnected(t *testing.T, pg *bot.PostgresStore, ws string) {
	t.Helper()
	if err := pg.SetEntitlement(ws, products.Entitlement{SKU: products.PetShop, State: products.StateActive}); err != nil {
		t.Fatal(err)
	}
	connectForReceipts(t, pg, ws)
}

// connectForReceipts names the shop, connects a WhatsApp number and approves the
// English receipt template — everything a receipt needs but the entitlements.
func connectForReceipts(t *testing.T, pg *bot.PostgresStore, ws string) {
	t.Helper()
	w, _ := pg.GetWorkspace(ws)
	w.Name = "Happy Paws"
	if _, err := pg.UpdateWorkspace(w); err != nil {
		t.Fatal(err)
	}
	if _, err := pg.SaveInWorkspace(bot.BotConfig{ID: "itest-pet-" + ws[:8], Name: "Pets", SystemPrompt: "x",
		PhoneNumberID: "pn-" + ws[:8], Vertical: bot.VerticalPetShop}, ws); err != nil {
		t.Fatal(err)
	}
	for _, pt := range petshop.Pack() {
		if pt.Key() != petshop.PackKey(petshop.PurposeReceipt, petshop.VariantEnglish) {
			continue
		}
		saved, err := pg.SaveMarketingTemplate(ws, bot.VerticalPetShop, pt.Template)
		if err != nil {
			t.Fatal(err)
		}
		if err := pg.SetMarketingTemplateMeta(ws, saved.ID, saved.Name, marketing.TemplateApproved, ""); err != nil {
			t.Fatal(err)
		}
		if err := pg.SetMarketingTemplateFacts(ws, saved.ID, "UTILITY", saved.Body); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPetBillFlow(t *testing.T) {
	s, pg := knowledgeServer(t)
	ctx := context.Background()
	a, b := petWorkspace(t, pg, true), petWorkspace(t, pg, true)
	food, err := pg.SaveProductInWorkspace(a, bot.VerticalPetShop, bot.Product{Name: "Royal Canin 10 kg", Price: "₹3,200", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	pet, _ := pg.ResolveProfile(a, "919820022222", "", "Ravi", "")
	bruno, err := pg.CreateSubject(ctx, a, subjectNamed(pet.ID, "Bruno"))
	if err != nil {
		t.Fatal(err)
	}

	bill := map[string]any{
		"phone": "98200 22222", "idempotency_key": "bill-1", "payment": "cash",
		"total_paise": 1, "amount": 1, // ignored: the server prices everything
		"items": []map[string]any{
			{"product_id": food.ID, "qty": 2, "pet_id": bruno.ID},
			{"product_id": food.ID, "qty": 1, "unit_price_paise": 300000},
			{"name": "Chew toy", "unit_price_paise": 19950, "qty": 3},
		},
	}
	// Not live yet: the sale is saved, the receipt is not queued (and says why).
	w := petCall(s, a, http.MethodPost, "/pet/bills", bill)
	if w.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", w.Code, w.Body)
	}
	var got billJSON
	decodeInto(t, w, &got)
	if got.TotalPaise != 2*320000+300000+3*19950 || got.Total != "₹9,998.50" || got.Status != petshop.OrderStatus ||
		got.PaymentStatus != "paid" || got.Items[0].PetID != bruno.ID || got.Items[1].UnitPricePaise != 300000 ||
		got.Receipt.Status != petshop.ReceiptNotQueued || got.Receipt.Reason != petshop.ReceiptSkipNotLive || got.CustomerName != "Ravi" {
		t.Fatalf("bill = %+v", got)
	}
	// The quick item now lives in Products; the catalogue price was not overridden.
	list, _ := pg.ListProductsByWorkspace(a, bot.VerticalPetShop)
	var toy int
	for _, p := range list {
		if p.Name == "Chew toy" && p.Price == "₹199.50" {
			toy++
		}
		if p.ID == food.ID && p.Price != "₹3,200" {
			t.Fatalf("catalogue price changed to %s", p.Price)
		}
	}
	if toy != 1 {
		t.Fatalf("quick item saved %d times", toy)
	}
	// Retry with the same key: same bill, 200, nothing duplicated.
	w = petCall(s, a, http.MethodPost, "/pet/bills", bill)
	var again billJSON
	decodeInto(t, w, &again)
	if w.Code != http.StatusOK || !again.Replayed || again.ID != got.ID {
		t.Fatalf("replay = %d %+v", w.Code, again)
	}
	// Another pet's id / bad request shapes.
	other, _ := pg.ResolveProfile(a, "919820033333", "", "Meena", "")
	kitty, _ := pg.CreateSubject(ctx, a, subjectNamed(other.ID, "Kitty"))
	for name, body := range map[string]map[string]any{
		"other customer's pet": {"phone": "9820022222", "idempotency_key": "bill-x", "payment": "upi",
			"items": []map[string]any{{"product_id": food.ID, "qty": 1, "pet_id": kitty.ID}}},
		"bad payment": {"phone": "9820022222", "idempotency_key": "bill-y", "payment": "card",
			"items": []map[string]any{{"product_id": food.ID, "qty": 1}}},
		"other workspace's product": {"phone": "9820022222", "idempotency_key": "bill-z", "payment": "cash",
			"items": []map[string]any{{"product_id": food.ID, "qty": 1}}},
	} {
		ws := a
		if name == "other workspace's product" {
			ws = b
		}
		if w := petCall(s, ws, http.MethodPost, "/pet/bills", body); w.Code != http.StatusBadRequest {
			t.Errorf("%s = %d %s", name, w.Code, w.Body)
		}
	}

	// Live + connected + approved receipt template: the receipt is queued with
	// rupee-formatted params, and the verbal reminders yes is recorded.
	liveConnected(t, pg, a)
	bill["idempotency_key"] = "bill-2"
	bill["reminders_consent"] = true
	w = petCall(s, a, http.MethodPost, "/pet/bills", bill)
	decodeInto(t, w, &got)
	if w.Code != http.StatusCreated || got.Receipt.Status != petshop.ReceiptQueued || got.RemindersConsent != "granted" ||
		got.Receipt.TemplateKey != "ss_pet_receipt" {
		t.Fatalf("live bill = %d %+v", w.Code, got)
	}
	stored, _ := pg.GetCounterBill(ctx, a, got.ID)
	var p scheduler.Payload
	_ = json.Unmarshal(stored.Receipt.Payload, &p)
	if len(p.BodyParams) != 5 || p.BodyParams[0] != "Happy Paws" || p.BodyParams[1] != got.Number ||
		p.BodyParams[3] != "Royal Canin 10 kg ×2 · Royal Canin 10 kg · Chew toy ×3" || p.BodyParams[4] != "₹9,998.50" {
		t.Fatalf("receipt params = %q", p.BodyParams)
	}
	if strings.Contains(string(stored.Receipt.Payload), "999850") {
		t.Fatal("raw paise in the receipt payload")
	}
	// A WhatsApp-opted-out customer gets no receipt.
	if _, err := pg.UpsertMarketingContact(a, bot.VerticalPetShop, marketing.Contact{Phone: "919820022222", Name: "Ravi",
		OptInStatus: marketing.OptedOut, OptInSource: marketing.SourceWhatsApp}); err != nil { // legacy all-mode STOP
		t.Fatal(err)
	}
	bill["idempotency_key"] = "bill-3"
	decodeInto(t, petCall(s, a, http.MethodPost, "/pet/bills", bill), &got)
	if got.Receipt.Status != petshop.ReceiptNotQueued || got.Receipt.Reason != petshop.ReceiptSkipOptedOut {
		t.Fatalf("opted-out receipt = %+v", got.Receipt)
	}

	// No order-lifecycle message for a counter bill, even if its status is edited.
	tx := &fakeTransport{}
	s.deliverOrderLifecycle(ctx, a, stored.Order, marketing.EventOrderDelivered, tx)
	s.deliverOrderLifecycle(ctx, a, stored.Order, marketing.EventOrderConfirmed, tx)
	if len(tx.freeforms) != 0 || tx.templates != 0 {
		t.Fatalf("lifecycle sent %d free-form / %d template", len(tx.freeforms), tx.templates)
	}

	// IDOR + undo.
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, "/pet/bills/" + got.ID}, {http.MethodDelete, "/pet/bills/" + got.ID},
	} {
		if w := petCall(s, b, c.method, c.path, nil); w.Code != http.StatusNotFound {
			t.Errorf("B %s bill = %d", c.method, w.Code)
		}
	}
	w = petCall(s, a, http.MethodDelete, "/pet/bills/"+stored.Order.ID, nil)
	var voided billJSON
	decodeInto(t, w, &voided)
	if w.Code != http.StatusOK || voided.Status != petshop.OrderVoidStatus || voided.Receipt.Status != petshop.ReceiptCancelled {
		t.Fatalf("undo = %d %+v", w.Code, voided)
	}
	petExec(t, `update orders set created_at = now() - interval '1 minute' where id=$1`, got.ID)
	if w := petCall(s, a, http.MethodDelete, "/pet/bills/"+got.ID, nil); w.Code != http.StatusConflict {
		t.Fatalf("late undo = %d", w.Code)
	}

	var today struct {
		BillsCount  int        `json:"bills_count"`
		TotalPaise  int64      `json:"total_paise"`
		RecentBills []billJSON `json:"recent_bills"`
	}
	decodeInto(t, petCall(s, a, http.MethodGet, "/pet/today", nil), &today)
	if today.BillsCount != 2 || len(today.RecentBills) != 3 || today.TotalPaise != 2*got.TotalPaise {
		t.Fatalf("today = %+v", today)
	}
	var bills struct{ Bills []billJSON }
	decodeInto(t, petCall(s, b, http.MethodGet, "/pet/bills", nil), &bills)
	if len(bills.Bills) != 0 {
		t.Fatal("B lists A's bills")
	}
}

func TestPetSendWindow(t *testing.T) {
	s, pg := knowledgeServer(t)
	a := petWorkspace(t, pg, true)
	if w := petCall(s, a, http.MethodGet, "/pet/settings/send-window", nil); !strings.Contains(w.Body.String(), `"open_minute":600`) {
		t.Fatalf("default window = %s", w.Body)
	}
	if w := petCall(s, a, http.MethodPut, "/pet/settings/send-window", map[string]any{"open_minute": 1200, "close_minute": 600}); w.Code != http.StatusBadRequest {
		t.Fatalf("bad window = %d", w.Code)
	}
	if w := petCall(s, a, http.MethodPut, "/pet/settings/send-window", map[string]any{"open_minute": 540, "close_minute": 1260, "closed_day": 2}); w.Code != http.StatusOK {
		t.Fatalf("put window = %d %s", w.Code, w.Body)
	}
	if w := petCall(s, a, http.MethodGet, "/pet/settings/send-window", nil); !strings.Contains(w.Body.String(), `"closed_day":2`) {
		t.Fatalf("saved window = %s", w.Body)
	}
}

// fakePetMeta is the Meta seam for the template pack.
type fakePetMeta struct {
	created     []string
	failOn      string // Meta answers 4xx for this name
	unreachable bool   // every call fails in transport (no answer from Meta)
	infos       []whatsapp.TemplateInfo
}

func (f *fakePetMeta) CreateTemplate(_ context.Context, _, _ string, req whatsapp.CreateTemplateRequest) (whatsapp.CreateTemplateResult, error) {
	if f.unreachable {
		return whatsapp.CreateTemplateResult{}, errors.New("dial tcp: i/o timeout")
	}
	if req.Name == f.failOn {
		return whatsapp.CreateTemplateResult{}, whatsapp.NotSent(errors.New("meta said no"))
	}
	f.created = append(f.created, req.Name)
	return whatsapp.CreateTemplateResult{Status: "PENDING", Category: req.Category}, nil
}

func (f *fakePetMeta) ListTemplates(context.Context, string, string, int) ([]whatsapp.TemplateInfo, error) {
	return f.infos, nil
}

// Meta unreachable (transport error / timeout / 5xx) must not start the resubmit
// cooldown: the owner's "try again" goes straight through.
func TestPetTemplateSubmitUnreachableRetriesImmediately(t *testing.T) {
	_, pg := knowledgeServer(t)
	ctx := context.Background()
	a := petWorkspace(t, pg, true)
	meta := &fakePetMeta{unreachable: true}
	throttle := newRateLimiter(1, petResubmitEvery)
	en := map[string]bool{petshop.VariantEnglish: true}

	res, err := submitPetPack(ctx, pg, meta, throttle, a, "tok", "waba", en)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 1 || res[0].Error != petSubmitUnreachable || res[0].Status != petTemplateNotSubmitted {
		t.Fatalf("unreachable results = %+v", res)
	}
	if rows, _ := pg.ListMarketingTemplates(a, bot.VerticalPetShop); len(rows) != 0 {
		t.Fatalf("an unreached submit left %d rows behind", len(rows))
	}

	meta.unreachable = false
	res, err = submitPetPack(ctx, pg, meta, throttle, a, "tok", "waba", en)
	if err != nil {
		t.Fatal(err)
	}
	if len(meta.created) != 1 || meta.created[0] != "ss_pet_receipt" {
		t.Fatalf("immediate retry created %v, want the receipt", meta.created)
	}
	if len(res) != 1 || res[0].Error != "" || res[0].Status != marketing.TemplatePending {
		t.Fatalf("retried results = %+v", res)
	}
}

func TestPetTemplatePack(t *testing.T) {
	s, pg := knowledgeServer(t)
	ctx := context.Background()
	a := petWorkspace(t, pg, true)
	const hinglish = "ss_pet_receipt_hinglish"
	meta := &fakePetMeta{failOn: hinglish}
	clock := time.Now()
	throttle := newRateLimiter(1, petResubmitEvery)
	throttle.now = func() time.Time { return clock }
	en := map[string]bool{petshop.VariantEnglish: true}
	both := map[string]bool{petshop.VariantEnglish: true, petshop.VariantHinglish: true}

	// Only the receipt goes to Meta: the reminder templates wait for their slices.
	res, err := submitPetPack(ctx, pg, meta, throttle, a, "tok", "waba", en)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 1 || res[0].Key != "ss_pet_receipt" || len(meta.created) != 1 {
		t.Fatalf("english submit: results %+v, created %v", res, meta.created)
	}
	// Both variants: the pending English one is skipped, Meta refuses the Hinglish one.
	res, err = submitPetPack(ctx, pg, meta, throttle, a, "tok", "waba", both)
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 2 || len(meta.created) != 1 {
		t.Fatalf("both variants: results %+v, created %v", res, meta.created)
	}
	for _, r := range res {
		if r.Purpose != petshop.PurposeReceipt {
			t.Fatalf("submitted a template that isn't submittable yet: %s", r.Key)
		}
		if r.Key == hinglish && (r.Error != petSubmitRefused || r.Status != petTemplateNotSubmitted) {
			t.Fatalf("failed one = %+v (Meta's raw text must not leak)", r)
		}
	}
	rows, _ := pg.ListMarketingTemplates(a, bot.VerticalPetShop)
	if len(rows) != 1 || rows[0].Name != "ss_pet_receipt" {
		t.Fatalf("stored rows = %+v, want only the accepted receipt", rows)
	}
	// Meta's 4xx is a definitive answer: an immediate retry is debounced (no Meta
	// call); after the interval it goes.
	meta.failOn, meta.created = "", nil
	res, err = submitPetPack(ctx, pg, meta, throttle, a, "tok", "waba", both)
	if err != nil || len(meta.created) != 0 {
		t.Fatalf("debounced retry created %v err %v", meta.created, err)
	}
	for _, r := range res {
		if r.Key == hinglish && r.Error != petSubmitTooSoon {
			t.Fatalf("debounced one = %+v", r)
		}
	}
	clock = clock.Add(petResubmitEvery + time.Second)
	// Resubmitting skips pending ones and retries the failed one.
	if _, err := submitPetPack(ctx, pg, meta, throttle, a, "tok", "waba", both); err != nil {
		t.Fatal(err)
	}
	if len(meta.created) != 1 || meta.created[0] != hinglish {
		t.Fatalf("resubmit created %v", meta.created)
	}

	// Sync: English approved, Hinglish rejected → the receipts feature is ready.
	meta.infos = []whatsapp.TemplateInfo{{Name: "ss_pet_receipt", Status: "APPROVED", RejectedReason: "NONE"},
		{Name: hinglish, Status: "REJECTED", RejectedReason: "PROMOTIONAL"}}
	if err := syncPetPack(ctx, pg, meta, a, "tok", "waba"); err != nil {
		t.Fatal(err)
	}
	// A reminder row left by a submit made before the allow-list still reads
	// not_available, whatever Meta said about it.
	var care marketing.Template
	for _, pt := range petshop.Pack() {
		if pt.Key() == petshop.PackKey(petshop.PurposeCareDue, petshop.VariantEnglish) {
			if care, err = pg.SaveMarketingTemplate(a, bot.VerticalPetShop, pt.Template); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := pg.SetMarketingTemplateMeta(a, care.ID, care.Name, marketing.TemplateApproved, ""); err != nil {
		t.Fatal(err)
	}
	rows, _ = pg.ListMarketingTemplates(a, bot.VerticalPetShop)
	tpls, features := petPackView(rows)
	if len(tpls) != 12 || len(features) != 6 {
		t.Fatalf("pack view: %d templates, features %v", len(tpls), features)
	}
	for purpose, f := range features {
		want := petshop.FeatureNotAvailable
		if purpose == petshop.PurposeReceipt {
			want = petshop.FeatureReady
		}
		if f != want {
			t.Fatalf("feature %s = %s, want %s", purpose, f, want)
		}
	}
	for _, tp := range tpls {
		switch {
		case tp.Purpose != petshop.PurposeReceipt:
			if tp.Status != petTemplateNotAvailable || tp.RejectReason != "" {
				t.Fatalf("not-yet-available template = %+v", tp)
			}
		case tp.Key == hinglish && (tp.Status != marketing.TemplateRejected || tp.RejectReason != "PROMOTIONAL"):
			t.Fatalf("rejected one = %+v", tp)
		case tp.Key == "ss_pet_receipt" && tp.Status != marketing.TemplateApproved:
			t.Fatalf("approved one = %+v", tp)
		}
	}

	// Handlers: submit needs the service live, then a connected WABA.
	if w := petCall(s, a, http.MethodPost, "/pet/templates/submit", nil); w.Code != http.StatusForbidden {
		t.Fatalf("submit not live = %d", w.Code)
	}
	_ = pg.SetEntitlement(a, products.Entitlement{SKU: products.PetShop, State: products.StateActive})
	if w := petCall(s, a, http.MethodPost, "/pet/templates/submit", map[string]any{"variants": []string{"fr"}}); w.Code != http.StatusBadRequest {
		t.Fatalf("bad variant = %d", w.Code)
	}
	if w := petCall(s, a, http.MethodPost, "/pet/templates/submit", nil); w.Code != http.StatusConflict {
		t.Fatalf("submit unconnected = %d %s", w.Code, w.Body)
	}
	var view struct {
		Connected bool
		Features  map[string]string
		Templates []petTemplateJSON
	}
	decodeInto(t, petCall(s, a, http.MethodGet, "/pet/templates", nil), &view)
	if view.Connected || len(view.Templates) != 12 || view.Features[petshop.PurposeReceipt] != petshop.FeatureReady ||
		view.Features[petshop.PurposeCareDue] != petshop.FeatureNotAvailable {
		t.Fatalf("templates view = %+v", view)
	}
}

// The review fixes on the bill path: honest receipt reasons (WhatsApp plan, caps,
// platform template only), quick items only on a stored bill, no orphan profile
// from a rejected bill, staff never overriding a customer's own stop, and Today
// counting every receipt that isn't on its way.
func TestPetBillReceiptGuards(t *testing.T) {
	s, pg := knowledgeServer(t)
	ctx := context.Background()
	s.processor = bot.NewProcessor(nil, nil, nil, nil, nil, nil, nil, nil, s.log)
	s.processor.SetSendQuota(pg)
	a := petWorkspace(t, pg, true)
	liveConnected(t, pg, a)
	bill := func(key, phone string, items ...map[string]any) map[string]any {
		if len(items) == 0 {
			items = []map[string]any{{"name": "Treats", "unit_price_paise": 9900, "qty": 1}}
		}
		return map[string]any{"phone": phone, "idempotency_key": key, "payment": "upi", "items": items}
	}
	create := func(body map[string]any) (int, billJSON) {
		w := petCall(s, a, http.MethodPost, "/pet/bills", body)
		var out billJSON
		if w.Code < 300 {
			decodeInto(t, w, &out)
		}
		return w.Code, out
	}

	// One price: a live pet_shop row is the WhatsApp plan, so the receipt goes
	// out with no whatsapp entitlement at all.
	if code, got := create(bill("g-1", "9820044401")); code != http.StatusCreated || got.Receipt.Status != petshop.ReceiptQueued {
		t.Fatalf("pet_shop live, no whatsapp row = %d %+v", code, got.Receipt)
	}
	// Per-phone throttle: five receipts a day, then the bill still saves without one.
	for i := 0; i < petshop.ReceiptPerPhoneDaily; i++ {
		if code, got := create(bill("g-p"+string(rune('a'+i)), "9820044402")); code != http.StatusCreated || got.Receipt.Status != petshop.ReceiptQueued {
			t.Fatalf("receipt %d = %d %+v", i, code, got.Receipt)
		}
	}
	if _, got := create(bill("g-p-over", "9820044402")); got.Receipt.Reason != petshop.ReceiptSkipThrottle {
		t.Fatalf("throttled receipt = %+v", got.Receipt)
	}

	// Quick items: a replay never adds a product; more than MaxNewItems new ones is refused, nothing saved.
	countNamed := func(prefix string) int {
		list, _ := pg.ListProductsByWorkspace(a, bot.VerticalPetShop)
		n := 0
		for _, p := range list {
			if strings.HasPrefix(p.Name, prefix) {
				n++
			}
		}
		return n
	}
	quick := bill("g-q", "9820044403", map[string]any{"name": "<Bone toy>\x07", "unit_price_paise": 4900, "qty": 1},
		map[string]any{"name": "bone toy", "unit_price_paise": 4900, "qty": 1})
	if code, _ := create(quick); code != http.StatusCreated {
		t.Fatalf("quick bill = %d", code)
	}
	if code, got := create(quick); code != http.StatusOK || !got.Replayed {
		t.Fatalf("replay = %d", code)
	}
	if n := countNamed("<"); n != 0 {
		t.Fatal("unsafe characters reached Products")
	}
	if n := countNamed("Bone"); n != 1 {
		t.Fatalf("quick item saved %d times, want 1 (deduped by name, not on replay)", n)
	}
	var many []map[string]any
	for i := 0; i <= petshop.MaxNewItems; i++ {
		many = append(many, map[string]any{"name": "Many " + string(rune('A'+i)), "unit_price_paise": 100, "qty": 1})
	}
	if code, _ := create(bill("g-many", "9820044403", many...)); code != http.StatusBadRequest || countNamed("Many ") != 0 {
		t.Fatalf("too many new items = %d, saved %d", code, countNamed("Many "))
	}

	// A rejected bill (pet not this customer's) leaves no customer profile behind.
	if code, _ := create(bill("g-pet", "9820044409", map[string]any{"name": "Treats", "unit_price_paise": 9900, "qty": 1,
		"pet_id": "00000000-0000-4000-8000-000000000000"})); code != http.StatusBadRequest {
		t.Fatalf("bad pet = %d", code)
	}
	if _, err := pg.GetProfileByPhone(a, "919820044409"); !bot.IsNotFound(err) {
		t.Fatalf("rejected bill created a profile: %v", err)
	}

	// Only a platform-pack UTILITY row counts as the receipt template.
	petExec(t, `update marketing_templates set source='' where workspace_id=$1 and name='ss_pet_receipt'`, a)
	if _, got := create(bill("g-owner", "9820044404")); got.Receipt.Reason != petshop.ReceiptSkipNoTemplate {
		t.Fatalf("owner-sourced template used: %+v", got.Receipt)
	}

	// Customer stopped reminders: a staff revoke keeps their source, a later counter yes is locked.
	prof, _ := pg.GetProfileByPhone(a, "919820044401")
	if _, err := pg.RecordPetConsentTap(ctx, a, bot.VerticalPetShop, "919820044401", petSentTemplate(t, a, prof.ID), false); err != nil {
		t.Fatal(err)
	}
	var cons struct{ Reminders petConsentJSON }
	w := petCall(s, a, http.MethodPut, "/pet/customers/"+prof.ID+"/consent", map[string]string{"status": "revoked"})
	decodeInto(t, w, &cons)
	if w.Code != http.StatusOK || cons.Reminders.Source != string(consent.SourceCustomerTap) {
		t.Fatalf("staff revoke over customer stop = %d %+v", w.Code, cons)
	}
	b := bill("g-consent", "9820044401")
	b["reminders_consent"] = true
	if _, got := create(b); got.RemindersConsent != "locked_by_customer" {
		t.Fatalf("revoke-then-bill consent = %q", got.RemindersConsent)
	}

	// Today: receipts not on their way (not queued) are counted.
	var today struct {
		BillsCount     int `json:"bills_count"`
		ReceiptsFailed int `json:"receipts_failed"`
	}
	decodeInto(t, petCall(s, a, http.MethodGet, "/pet/today", nil), &today)
	// Bills: g-1, five per-phone ones, g-p-over, g-q, g-owner, g-consent = 10; no
	// receipt queued for g-p-over, g-owner and g-consent (no platform template).
	if today.BillsCount != 10 || today.ReceiptsFailed != 3 {
		t.Fatalf("today = %+v", today)
	}
}

func TestPetValidationMessages(t *testing.T) {
	s, pg := knowledgeServer(t)
	a := petWorkspace(t, pg, true)
	future := time.Now().AddDate(0, 0, 2).Format(time.DateOnly)
	w := petCall(s, a, http.MethodPost, "/pet/pets", map[string]any{"phone": "9820044501", "name": "Rex", "birthday": future})
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "future") {
		t.Fatalf("future birthday = %d %s", w.Code, w.Body)
	}
	var pet subjects.Subject
	decodeInto(t, petCall(s, a, http.MethodPost, "/pet/pets", map[string]any{"phone": "9820044501", "name": "Rex"}), &pet)
	w = petCall(s, a, http.MethodPut, "/pet/pets/"+pet.ID+"/status", map[string]any{"status": "gone"})
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "active, in_memory or archived") {
		t.Fatalf("bad status = %d %s", w.Code, w.Body)
	}
	if w := petCall(s, a, http.MethodGet, "/pet/customers/not-a-uuid", nil); w.Code != http.StatusNotFound {
		t.Fatalf("bad customer id = %d", w.Code)
	}
}

// The owner template builder can't create or register a template in the
// platform's reserved "ss_" namespace (S1).
func TestOwnerTemplatesCantUsePlatformPrefix(t *testing.T) {
	s, pg := knowledgeServer(t)
	a := petWorkspace(t, pg, false)
	r := chi.NewRouter()
	r.Post("/marketing/templates", s.saveTemplate)
	r.Post("/marketing/templates/existing", s.registerExistingTemplate)
	for i, path := range []string{"/marketing/templates", "/marketing/templates/existing"} {
		for name, want := range map[string]int{"ss_pet_receipt": http.StatusBadRequest, "Diwali offer " + string(rune('a'+i)): http.StatusOK} {
			raw, _ := json.Marshal(map[string]any{"name": name, "category": "utility", "language": "en",
				"body": "Thanks for shopping at {{1}}! See you soon.", "variable_samples": []string{"Happy Paws"}})
			req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
			req = req.WithContext(context.WithValue(req.Context(), ctxKeyWorkspace, a))
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != want {
				t.Errorf("%s %q = %d %s, want %d", path, name, w.Code, w.Body, want)
			}
		}
	}
	rows, _ := pg.ListMarketingTemplates(a, bot.VerticalPetShop)
	for _, row := range rows {
		if marketing.IsPlatformName(row.Name) {
			t.Fatalf("owner row in the reserved namespace: %s", row.Name)
		}
	}
}
