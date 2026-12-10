package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/intel"
	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/products"
	"github.com/memaddev/wabot/internal/whatsapp"
)

// Mode separation S2b, DB-gated: audiences, templates, campaigns, customers and
// the Brain are per mode; a STOP and a staff re-subscribe act on one mode.

// seedPetsMarketing adds a full Pets side to a workspace that already has the
// Products marketing fixture: a Pets bot and data, a Pets contact, template and
// campaign, a Pets order for the Products customer, and that customer's STOP to
// the Pets number.
func seedPetsMarketing(t *testing.T, pg *bot.PostgresStore, wsID, genPhone string) (pet modeFixture, tplID string) {
	t.Helper()
	pet = seedModeFixture(t, pg, wsID, bot.VerticalPetShop, "pet")
	if _, err := pg.UpsertMarketingContact(wsID, bot.VerticalPetShop, marketing.Contact{Phone: pet.waID, Name: "Asha pet",
		OptInStatus: marketing.OptedIn, OptInSource: marketing.SourceManual, Tags: []string{"vip"}}); err != nil {
		t.Fatal(err)
	}
	tpl, err := pg.SaveMarketingTemplate(wsID, bot.VerticalPetShop, marketing.Template{
		Name: "groom_offer_pet", Category: "marketing", Language: "en", Body: "Hi {{1}}, grooming is 10% off.", VariableSamples: []string{"Asha"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := pg.SetMarketingTemplateMeta(wsID, tpl.ID, tpl.Name, marketing.TemplateApproved, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := pg.CreateMarketingCampaign(wsID, bot.VerticalPetShop, marketing.Campaign{Name: "Groom pet", TemplateID: tpl.ID,
		TemplateName: tpl.Name, Language: "en", Status: marketing.CampaignDraft}); err != nil {
		t.Fatal(err)
	}
	if _, err := pg.CreateOrder(bot.Order{WorkspaceID: wsID, Source: "web", CustomerName: "Asha gen", CustomerPhone: genPhone,
		Items:  []bot.OrderItem{{Name: "Kibble", Price: "₹499", AmountEach: 49900, Qty: 2, Kind: "product"}},
		Amount: 99800, Subtotal: 99800, Vertical: bot.VerticalPetShop}); err != nil {
		t.Fatal(err)
	}
	if _, err := pg.RecordModeOptOut(context.Background(), wsID, bot.VerticalPetShop, genPhone, pet.botID); err != nil {
		t.Fatal(err)
	}
	return pet, tpl.ID
}

// customersByPhone drops last_activity (the profile's, across modes) and sorts
// the customer list by phone.
func customersByPhone(t *testing.T, raw []byte) []byte {
	t.Helper()
	var rows []map[string]any
	mustJSON(t, raw, &rows)
	for _, r := range rows {
		delete(r, "last_activity")
	}
	sort.Slice(rows, func(i, j int) bool { return fmt.Sprint(rows[i]["phone"]) < fmt.Sprint(rows[j]["phone"]) })
	out, _ := json.Marshal(rows)
	return out
}

func mustJSON(t *testing.T, raw []byte, v any) {
	t.Helper()
	if err := json.Unmarshal(raw, v); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
}

// Acceptance 1, 2, 3, 5: adding a whole Pets side changes no Products read (the
// marketing goldens' endpoints and the Brain snapshot), and Pets reads show only
// Pets rows.
func TestModeMarketingPerMode(t *testing.T) {
	s, pg := knowledgeServer(t)
	s.SetIntelEngine(intel.New(pg, intel.Models{Fast: stubDrafter{}}))
	owner := randomTestUUID(t)
	ws, err := pg.GetOrCreateWorkspace(owner)
	if err != nil {
		t.Fatal(err)
	}
	gen := seedModeFixture(t, pg, ws.ID, bot.VerticalNone, "gen")
	m := seedMarketingFixture(t, pg, ws.ID, gen)
	h := modeRouter(s, owner)
	read := func() map[string][]byte {
		out := map[string][]byte{}
		for name, path := range generalMarketingGets(m) {
			out[name] = modeGet(t, h, path)
		}
		for name, body := range generalMarketingPosts {
			out[name] = modePost(t, h, "/api/marketing/campaigns/preview", body)
		}
		return out
	}
	before := read()
	snapBefore, err := pg.BusinessSnapshot(ws.ID)
	if err != nil {
		t.Fatal(err)
	}

	pet, petTpl := seedPetsMarketing(t, pg, ws.ID, gen.waID)
	for name, raw := range read() {
		switch name {
		case "brief": // regenerated, not cached: generated_at moves; the snapshot is compared below
			continue
		case "customers": // ordered by the profile's last activity, which any mode bumps
			raw, before[name] = customersByPhone(t, raw), customersByPhone(t, before[name])
		}
		if !bytes.Equal(raw, before[name]) {
			t.Errorf("Products %s changed after adding Pets data\n got: %s\nwant: %s", name, raw, before[name])
		}
	}
	snapAfter, err := pg.BusinessSnapshot(ws.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(snapBefore, snapAfter) {
		a, _ := json.Marshal(snapBefore)
		b, _ := json.Marshal(snapAfter)
		t.Errorf("Brain snapshot changed after adding Pets data\nbefore: %s\nafter:  %s", a, b)
	}

	if err := pg.SetEntitlement(ws.ID, products.Entitlement{SKU: products.WhatsApp, State: products.StateActive}); err != nil {
		t.Fatal(err)
	}
	s.processor = bot.NewProcessor(nil, nil, whatsapp.NewClient("tok"), nil, nil, nil, nil, nil, s.log) // send/resume reach the campaign lookup
	setMode(t, pg, ws.ID, bot.VerticalPetShop)
	var contacts []marketing.Contact
	mustJSON(t, modeGet(t, h, "/api/marketing/contacts"), &contacts)
	status := map[string]marketing.OptInStatus{}
	for _, c := range contacts {
		status[c.Phone] = c.OptInStatus
	}
	if _, leak := status["919800001111"]; leak || status[pet.waID] != marketing.OptedIn || status[gen.waID] != marketing.OptedOut {
		t.Errorf("Pets contacts = %v: want the Pets contact opted in, the shared customer opted out (Pets STOP), no Products-only contact", status)
	}
	var preview struct{ Count int }
	mustJSON(t, modePost(t, h, "/api/marketing/campaigns/preview", `{}`), &preview)
	if preview.Count != 1 {
		t.Errorf("Pets audience = %d, want 1 (the Pets contact; the shared customer STOPped Pets)", preview.Count)
	}
	var tpls []marketing.Template
	mustJSON(t, modeGet(t, h, "/api/marketing/templates"), &tpls)
	if len(tpls) != 1 || tpls[0].ID != petTpl {
		t.Errorf("Pets templates = %+v, want only the Pets template", tpls)
	}
	if w := modeDo(t, h, http.MethodGet, "/api/marketing/templates/"+m.templateID, nil); w.Code != http.StatusNotFound {
		t.Errorf("Products template read in Pets = %d", w.Code)
	}
	var camps []marketing.Campaign
	mustJSON(t, modeGet(t, h, "/api/marketing/campaigns"), &camps)
	if len(camps) != 1 || camps[0].Name != "Groom pet" {
		t.Errorf("Pets campaigns = %+v", camps)
	}
	for _, p := range []string{"", "/send", "/resume", "/send-preview", "/analytics"} {
		method := http.MethodGet
		if p == "/send" || p == "/resume" {
			method = http.MethodPost
		}
		if w := modeDo(t, h, method, "/api/marketing/campaigns/"+m.campaignID+p, nil); w.Code != http.StatusNotFound {
			t.Errorf("Products campaign%s in Pets = %d %s, want 404", p, w.Code, w.Body)
		}
	}
	var customers []struct{ Phone string }
	mustJSON(t, modeGet(t, h, "/api/customers"), &customers)
	got := map[string]bool{}
	for _, c := range customers {
		got[c.Phone] = true
	}
	if !got[pet.waID] || !got[gen.waID] || got["919800001111"] {
		t.Errorf("Pets customers = %v, want the Pets customer and the shared one, not the Products-only one", got)
	}
	if w := modeDo(t, h, http.MethodGet, "/api/marketing/automations", nil); w.Code != http.StatusConflict {
		t.Errorf("automations in Pets = %d, want 409", w.Code)
	}
}

// Staff re-subscribe: clears the active mode's STOP only; 404 for a customer
// of the other mode only; 400 for a bad phone.
func TestCustomerResubscribe(t *testing.T) {
	s, pg := knowledgeServer(t)
	owner := randomTestUUID(t)
	ws, err := pg.GetOrCreateWorkspace(owner)
	if err != nil {
		t.Fatal(err)
	}
	gen := seedModeFixture(t, pg, ws.ID, bot.VerticalNone, "gen")
	seedMarketingFixture(t, pg, ws.ID, gen)
	seedPetsMarketing(t, pg, ws.ID, gen.waID)
	ctx := context.Background()
	if _, err := pg.RecordModeOptOut(ctx, ws.ID, bot.VerticalNone, gen.waID, gen.botID); err != nil {
		t.Fatal(err)
	}
	setMode(t, pg, ws.ID, bot.VerticalPetShop)
	h := modeRouter(s, owner)

	w := modeDo(t, h, http.MethodPost, "/api/customers/+"+gen.waID+"/resubscribe", map[string]string{"reason": "asked in store"})
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"mode_cleared":true`) || !strings.Contains(w.Body.String(), `"opted_out":false`) {
		t.Fatalf("resubscribe = %d %s", w.Code, w.Body)
	}
	var actor, reason string
	if err := petPool(t).QueryRow(ctx, `select actor_user_id, reason from contact_optout_events
		 where workspace_id=$1 and phone=$2 and action='staff_resubscribe'`, ws.ID, gen.waID).Scan(&actor, &reason); err != nil ||
		actor != owner || reason != "asked in store" {
		t.Errorf("audit row = %q %q, %v; want the signed-in user and the reason", actor, reason, err)
	}
	if w := modeDo(t, h, http.MethodPost, "/api/customers/"+gen.waID+"/resubscribe",
		map[string]string{"reason": strings.Repeat("x", resubscribeMaxReason+1)}); w.Code != http.StatusBadRequest {
		t.Errorf("over-long reason = %d", w.Code)
	}
	if out, _ := pg.OptedOutOfMode(ctx, ws.ID, bot.VerticalPetShop, gen.waID); out {
		t.Error("still opted out of Pets after re-subscribe")
	}
	if out, _ := pg.OptedOutOfMode(ctx, ws.ID, bot.VerticalNone, gen.waID); !out {
		t.Error("a Pets re-subscribe lifted the Products STOP")
	}
	w = modeDo(t, h, http.MethodPost, "/api/customers/919800001111/resubscribe", nil)
	if w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), `"code":"customer_not_in_mode"`) {
		t.Errorf("other-mode customer = %d %s", w.Code, w.Body)
	}
	if w := modeDo(t, h, http.MethodPost, "/api/customers/abc/resubscribe", nil); w.Code != http.StatusBadRequest {
		t.Errorf("bad phone = %d %s", w.Code, w.Body)
	}
}

// Acceptance 4: Meera in Pets with no Pets bot says the bot is "none yet",
// never the Products bot.
func TestAssistantSetupStatusPetsNoBot(t *testing.T) {
	s, pg := knowledgeServer(t)
	ws, err := pg.GetOrCreateWorkspace(randomTestUUID(t))
	if err != nil {
		t.Fatal(err)
	}
	seedModeFixture(t, pg, ws.ID, bot.VerticalNone, "gen")
	setMode(t, pg, ws.ID, bot.VerticalPetShop)
	for _, tl := range s.assistantTools(ws.ID, bot.VerticalPetShop) {
		if tl.Name != "setup_status" {
			continue
		}
		out, err := tl.Run(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(out)
		if !strings.Contains(string(raw), "none yet") || strings.Contains(string(raw), "Lake View gen") {
			t.Fatalf("setup_status in Pets = %s", raw)
		}
		return
	}
	t.Fatal("setup_status tool not registered")
}

// A1: a Pets edit of a contact shared with Products can never lift a legacy
// all-mode opt-out: the person stays out of the Products audience. A3: merge
// and edit need every phone to be a customer of the active mode.
func TestContactEditKeepsLegacyOptOut(t *testing.T) {
	s, pg := knowledgeServer(t)
	owner := randomTestUUID(t)
	ws, err := pg.GetOrCreateWorkspace(owner)
	if err != nil {
		t.Fatal(err)
	}
	gen := seedModeFixture(t, pg, ws.ID, bot.VerticalNone, "gen")
	seedMarketingFixture(t, pg, ws.ID, gen)
	seedPetsMarketing(t, pg, ws.ID, gen.waID) // gen.waID is now a customer of both modes
	if _, err := pg.UpsertMarketingContact(ws.ID, bot.VerticalNone, marketing.Contact{Phone: gen.waID, Name: "Asha gen",
		OptInStatus: marketing.OptedOut, OptInSource: marketing.SourceManual}); err != nil {
		t.Fatal(err)
	}
	setMode(t, pg, ws.ID, bot.VerticalPetShop)
	h := modeRouter(s, owner)
	if w := modeDo(t, h, http.MethodPost, "/api/marketing/contacts",
		map[string]any{"phone": gen.waID, "name": "Asha", "opt_in_status": "opted_in"}); w.Code != http.StatusOK {
		t.Fatalf("Pets contact edit = %d %s", w.Code, w.Body)
	}
	aud, err := pg.ListOptedInContacts(ws.ID, bot.VerticalNone, marketing.AudienceFilter{})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range aud {
		if c.Phone == gen.waID {
			t.Fatal("a Pets contact edit put a legacy opt-out back in the Products audience")
		}
	}
	if out, _ := pg.OptedOutOfMode(context.Background(), ws.ID, bot.VerticalNone, gen.waID); !out {
		t.Fatal("legacy opt-out lifted by a contact edit")
	}

	// Merge / edit with a phone known only to Products: 404, nothing merged.
	w := modeDo(t, h, http.MethodPost, "/api/customers/"+gen.waID+"/merge", map[string]string{"merge_phone": "919800001111"})
	if w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), codeNotCustomerInMode) {
		t.Fatalf("merge with a Products-only phone = %d %s", w.Code, w.Body)
	}
	if w := modeDo(t, h, http.MethodPut, "/api/customers/919800001111", map[string]string{"name": "x"}); w.Code != http.StatusNotFound {
		t.Fatalf("edit of a Products-only customer in Pets = %d %s", w.Code, w.Body)
	}
	if _, err := pg.GetProfileByPhone(ws.ID, "919800001111"); err != nil {
		t.Fatalf("Products-only profile gone after a refused merge: %v", err)
	}
}

// B1: a bot's broadcasts_sent counts only its own mode's campaigns.
func TestBroadcastsSentPerMode(t *testing.T) {
	_, pg := knowledgeServer(t)
	ws, err := pg.GetOrCreateWorkspace(randomTestUUID(t))
	if err != nil {
		t.Fatal(err)
	}
	gen := seedModeFixture(t, pg, ws.ID, bot.VerticalNone, "gen")
	seedMarketingFixture(t, pg, ws.ID, gen)
	seedPetsMarketing(t, pg, ws.ID, gen.waID)
	sent := map[string]int{bot.VerticalNone: 1, bot.VerticalPetShop: 2}
	for mode, n := range sent {
		camps, err := pg.ListMarketingCampaigns(ws.ID, mode)
		if err != nil || len(camps) != 1 {
			t.Fatalf("%q campaigns = %d, %v", mode, len(camps), err)
		}
		for i := 0; i < n; i++ {
			snd, err := pg.CreateCampaignSend(marketing.CampaignSend{CampaignID: camps[0].ID, WorkspaceID: ws.ID,
				Phone: fmt.Sprintf("91980000%04d", i), Status: marketing.SendQueued})
			if err != nil {
				t.Fatal(err)
			}
			if err := pg.SetCampaignSendResult(snd.ID, "wamid", marketing.SendSent, "", marketing.TransportTemplate); err != nil {
				t.Fatal(err)
			}
		}
	}
	for mode, want := range sent {
		if got, err := pg.CountBroadcastsSent(ws.ID, mode); err != nil || got != want {
			t.Errorf("%q broadcasts = %d, %v; want %d", mode, got, err, want)
		}
	}
}
