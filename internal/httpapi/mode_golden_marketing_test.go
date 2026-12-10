package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/intel"
	"github.com/memaddev/wabot/internal/marketing"
)

// Mode separation S2b, acceptance check 5: the marketing, customers and brief
// reads of a Products-mode workspace are byte-identical before and after per-mode
// audiences. Captured on the pre-S2b code (main at a24ceed); never regenerated to
// make a failing run pass.

// marketingFixture is the Products-mode marketing data seeded on top of a modeFixture.
type marketingFixture struct {
	templateID string
	campaignID string
	phone      string
}

func seedMarketingFixture(t *testing.T, pg *bot.PostgresStore, wsID string, f modeFixture) marketingFixture {
	t.Helper()
	for _, c := range []marketing.Contact{
		{Phone: f.waID, Name: "Asha gen", OptInStatus: marketing.OptedIn, OptInSource: marketing.SourceManual, Tags: []string{"vip"}},
		{Phone: "919800001111", Name: "Ravi gen", OptInStatus: marketing.OptInUnknown, OptInSource: marketing.SourceImport},
	} {
		if _, err := pg.UpsertMarketingContact(wsID, bot.VerticalNone, c); err != nil {
			t.Fatal(err)
		}
	}
	tpl, err := pg.SaveMarketingTemplate(wsID, bot.VerticalNone, marketing.Template{
		Name: "weekend_offer_gen", Category: "marketing", Language: "en",
		Body: "Hi {{1}}, rooms are 10% off this weekend.", VariableSamples: []string{"Asha"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := pg.SetMarketingTemplateMeta(wsID, tpl.ID, tpl.Name, marketing.TemplateApproved, ""); err != nil {
		t.Fatal(err)
	}
	camp, err := pg.CreateMarketingCampaign(wsID, bot.VerticalNone, marketing.Campaign{
		Name: "Weekend gen", TemplateID: tpl.ID, TemplateName: tpl.Name, Language: "en",
		Variables: []marketing.VariableBinding{{Kind: marketing.BindName}},
		Audience:  marketing.AudienceFilter{Tags: []string{"vip"}}, Status: marketing.CampaignDraft,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := pg.SaveMarketingAutomation(wsID, marketing.Automation{
		Event: marketing.EventOrderConfirmed, Enabled: true, FreeformBody: "Hi {customer_name}, order {order_number} is confirmed.",
	}); err != nil {
		t.Fatal(err)
	}
	return marketingFixture{templateID: tpl.ID, campaignID: camp.ID, phone: f.waID}
}

// generalMarketingGets are the GET reads check 5 freezes.
func generalMarketingGets(m marketingFixture) map[string]string {
	return map[string]string{
		"mkt_contacts":           "/api/marketing/contacts",
		"mkt_connection":         "/api/marketing/connection",
		"mkt_templates":          "/api/marketing/templates",
		"mkt_template":           "/api/marketing/templates/" + m.templateID,
		"mkt_campaigns":          "/api/marketing/campaigns",
		"mkt_campaign":           "/api/marketing/campaigns/" + m.campaignID,
		"mkt_campaign_analytics": "/api/marketing/campaigns/" + m.campaignID + "/analytics",
		"mkt_send_preview":       "/api/marketing/campaigns/" + m.campaignID + "/send-preview",
		"mkt_automations":        "/api/marketing/automations",
		"mkt_automation_drafts":  "/api/marketing/automations/drafts",
		"customers":              "/api/customers",
		"customer":               "/api/customers/" + m.phone,
		"brief":                  "/api/brief",
	}
}

// generalMarketingPosts are the read-only POSTs check 5 freezes (name → body).
var generalMarketingPosts = map[string]string{
	"mkt_preview_all": `{}`,
	"mkt_preview_vip": `{"tags":["vip"]}`,
}

// goldenFestivals masks the brief's calendar-relative festival list (it moves daily).
var goldenFestivals = regexp.MustCompile(`"upcoming_festivals":\[[^\]]*\]`)

func modePost(t *testing.T, h http.Handler, path, body string) []byte {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)))
	if w.Code != http.StatusOK {
		t.Fatalf("POST %s = %d %s", path, w.Code, w.Body.String())
	}
	return w.Body.Bytes()
}

func TestModeGeneralMarketingByteIdentical(t *testing.T) {
	s, pg := knowledgeServer(t)
	s.SetIntelEngine(intel.New(pg, intel.Models{Fast: stubDrafter{}}))
	owner := randomTestUUID(t)
	ws, err := pg.GetOrCreateWorkspace(owner)
	if err != nil {
		t.Fatal(err)
	}
	f := seedModeFixture(t, pg, ws.ID, bot.VerticalNone, "gen")
	m := seedMarketingFixture(t, pg, ws.ID, f)
	h := modeRouter(s, owner)

	got := map[string][]byte{}
	for name, path := range generalMarketingGets(m) {
		got[name] = modeGet(t, h, path)
	}
	for name, body := range generalMarketingPosts {
		got[name] = modePost(t, h, "/api/marketing/campaigns/preview", body)
	}

	dir := filepath.Join("testdata", "mode_golden")
	for name, raw := range got {
		norm := normalizeGolden(goldenFestivals.ReplaceAll(raw, []byte(`"upcoming_festivals":"<masked>"`)), ws.ID)
		file := filepath.Join(dir, name+".json")
		if *updateModeGolden {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, norm, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if name == "customer" { // the timeline sorts by second-resolution time: seeding can straddle a second
			norm, want = sortedTimeline(t, norm), sortedTimeline(t, want)
		}
		if !bytes.Equal(norm, want) {
			t.Errorf("%s changed for a general workspace\n got: %s\nwant: %s", name, norm, want)
		}
	}
}

// sortedTimeline re-encodes a customer 360 body with its timeline in a fixed
// order (kind, then text), so the comparison does not depend on the clock.
func sortedTimeline(t *testing.T, raw []byte) []byte {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	if tl, ok := body["timeline"].([]any); ok {
		sort.SliceStable(tl, func(i, j int) bool { return fmt.Sprint(tl[i]) < fmt.Sprint(tl[j]) })
	}
	out, _ := json.Marshal(body)
	return out
}
