package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/outbound"
	"github.com/memaddev/wabot/internal/products"
	"github.com/memaddev/wabot/internal/whatsapp"
)

// Header text and link-button variables are filled per recipient from the
// owner's bindings, never from the template's Meta samples (QA: a header
// "नमस्ते {{1}}" with sample "Priya" reached every recipient as "Priya").

// captureGraph routes every Graph call of the test to a graphSends fake
// (conversation_templates_test.go).
func captureGraph(t *testing.T) *graphSends {
	t.Helper()
	old := http.DefaultTransport
	g := &graphSends{next: old}
	http.DefaultTransport = g
	t.Cleanup(func() { http.DefaultTransport = old })
	return g
}

// componentsByRecipient maps each recipient to its template components,
// re-encoded as JSON for an exact comparison.
func componentsByRecipient(t *testing.T, g *graphSends) map[string]string {
	t.Helper()
	g.mu.Lock()
	defer g.mu.Unlock()
	out := map[string]string{}
	for _, raw := range g.sends {
		var b map[string]any
		if err := json.Unmarshal([]byte(raw), &b); err != nil {
			t.Fatal(err)
		}
		tpl, _ := b["template"].(map[string]any)
		comps, _ := json.Marshal(tpl["components"])
		out[b["to"].(string)] = string(comps)
	}
	return out
}

func headerTpl() marketing.Template {
	return marketing.Template{
		Name: "greet_hi", Category: marketing.CategoryMarketing, Language: "hi",
		HeaderFormat: marketing.HeaderText, Header: "नमस्ते {{1}}", HeaderSample: "Priya",
		Body: "Hi {{1}}, your order {{2}} is ready.", VariableSamples: []string{"Priya", "X1"},
		Buttons: []marketing.TemplateButton{
			{Type: marketing.ButtonURL, Text: "Track", URL: "https://t.example/o/{{1}}", URLExample: "https://t.example/o/SAMPLE"},
		},
	}
}

func headerBindings() marketing.CampaignBindings {
	return marketing.CampaignBindings{
		Header: []marketing.VariableBinding{{Kind: marketing.BindName, Fallback: "दोस्त"}},
		Body:   []marketing.VariableBinding{{Kind: marketing.BindName, Fallback: "friend"}, {Kind: marketing.BindAttribute, Value: "order"}},
		URL:    []marketing.VariableBinding{{Kind: marketing.BindAttribute, Value: "order"}},
	}
}

// wantComponents is the exact Graph components array for one recipient.
func wantComponents(header, name, order string) string {
	return `[{"parameters":[{"text":"` + header + `","type":"text"}],"type":"header"},` +
		`{"parameters":[{"text":"` + name + `","type":"text"},{"text":"` + order + `","type":"text"}],"type":"body"},` +
		`{"index":"0","parameters":[{"text":"` + order + `","type":"text"}],"sub_type":"url","type":"button"}]`
}

func TestCampaignSendFillsHeaderBodyURLPerRecipient(t *testing.T) {
	g := captureGraph(t)
	tpl := headerTpl()
	cs := newFakeCampaignStore()
	cs.campaigns["c1"] = &marketing.Campaign{ID: "c1"}
	camp := marketing.Campaign{ID: "c1", Variables: headerBindings().Packed()}
	audience := []marketing.Contact{
		{ID: "a", Phone: "919811100001", Name: "Asha", Attributes: map[string]string{"order": "A100"}},
		{ID: "b", Phone: "919811100002", Name: "", Attributes: map[string]string{"order": "B200"}},
		{ID: "c", Phone: "919811100003", Name: "Ravi"}, // no order value, no fallback: refused
	}
	if err := sendCampaignBatch(cs, whatsapp.NewClient("tok"), buildBaseTemplateMessage("greet_hi", "hi", tpl), tpl,
		"ws", "pnid", "tok", camp, audience, nil, false, nil, 0, nil); err != nil {
		t.Fatal(err)
	}
	got := componentsByRecipient(t, g)
	want := map[string]string{
		"919811100001": wantComponents("Asha", "Asha", "A100"),
		"919811100002": wantComponents("दोस्त", "friend", "B200"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("components =\n%v\nwant\n%v", got, want)
	}
	rows, _ := cs.ListCampaignSends("ws", "c1")
	var refused []string
	for _, r := range rows {
		if r.Status == marketing.SendSkipped {
			refused = append(refused, r.Phone+": "+r.ErrorReason)
		}
	}
	if len(refused) != 1 || refused[0] != `919811100003: blank 2 in the message: this contact has no "order" value` {
		t.Fatalf("refused = %v", refused)
	}
}

// The Smart Send mirror carries the same per-recipient header and link.
func TestCampaignFreeformMirrorFillsHeaderAndLink(t *testing.T) {
	tpl := headerTpl()
	cs := newFakeCampaignStore()
	cs.campaigns["c1"] = &marketing.Campaign{ID: "c1"}
	sender := &mirrorCapture{}
	camp := marketing.Campaign{ID: "c1", Variables: headerBindings().Packed()}
	audience := []marketing.Contact{
		{ID: "a", Phone: "A", Name: "Asha", Attributes: map[string]string{"order": "A100"}},
		{ID: "b", Phone: "B", Attributes: map[string]string{"order": "B200"}},
	}
	sendCampaignBatch(cs, sender, whatsapp.TemplateMessage{}, tpl, "ws", "pnid", "tok",
		camp, audience, nil, true, map[string]bool{"A": true, "B": true}, 0, nil)
	want := []string{
		"*नमस्ते Asha*\n\nHi Asha, your order A100 is ready.\n\nTrack: https://t.example/o/A100",
		"*नमस्ते दोस्त*\n\nHi friend, your order B200 is ready.\n\nTrack: https://t.example/o/B200",
	}
	if !reflect.DeepEqual(sender.bodies, want) {
		t.Fatalf("mirrors = %q\nwant %q", sender.bodies, want)
	}
}

// mirrorCapture records each free-form mirror's text.
type mirrorCapture struct {
	fakeCampaignSender
	bodies []string
}

func (m *mirrorCapture) SendAs(_ context.Context, _, _, _ string, msg outbound.Message) (string, error) {
	m.bodies = append(m.bodies, msg.Body)
	return "wamid.ff", nil
}

// A campaign stored before header bindings existed is refused per recipient
// (the backstop behind the send handler's 400): nothing reaches Meta.
func TestCampaignWithoutHeaderBindingNeverSends(t *testing.T) {
	g := captureGraph(t)
	tpl := headerTpl()
	cs := newFakeCampaignStore()
	cs.campaigns["c1"] = &marketing.Campaign{ID: "c1"}
	camp := marketing.Campaign{ID: "c1", Variables: headerBindings().Body} // the pre-fix shape
	sendCampaignBatch(cs, whatsapp.NewClient("tok"), buildBaseTemplateMessage("greet_hi", "hi", tpl), tpl,
		"ws", "pnid", "tok", camp, []marketing.Contact{{ID: "a", Phone: "919811100001", Name: "Asha",
			Attributes: map[string]string{"order": "A1"}}}, nil, false, nil, 0, nil)
	if n := len(componentsByRecipient(t, g)); n != 0 {
		t.Fatalf("%d Graph sends for a campaign without a header binding", n)
	}
	rows, _ := cs.ListCampaignSends("ws", "c1")
	if len(rows) != 1 || rows[0].Status != marketing.SendSkipped || !strings.Contains(rows[0].ErrorReason, "the heading at the top") {
		t.Fatalf("rows = %+v", rows)
	}
}

// DB: create through the real router (400 naming what is missing, then 200),
// send, and read the Graph payload per recipient; an old campaign without a
// header binding is refused at send with a 400 and nothing is sent.
// sendFixture is a live workspace with a bound bot, a processor that sends
// through the real WhatsApp client, and every Graph call captured.
type sendFixture struct {
	s  *Server
	pg *bot.PostgresStore
	ws string
	h  http.Handler
	g  *graphSends
}

func newSendFixture(t *testing.T) sendFixture {
	t.Helper()
	s, pg := knowledgeServer(t)
	owner := randomTestUUID(t)
	ws, err := pg.GetOrCreateWorkspace(owner)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pg.SaveInWorkspace(bot.BotConfig{ID: "itest-cb-" + ws.ID[:8], Name: "Shop",
		PhoneNumberID: "pn-cb-" + ws.ID[:8], SystemPrompt: "x"}, ws.ID); err != nil {
		t.Fatal(err)
	}
	if err := pg.SetEntitlement(ws.ID, products.Entitlement{SKU: products.WhatsApp, State: products.StateActive}); err != nil {
		t.Fatal(err)
	}
	reg, err := bot.LoadRegistry(pg)
	if err != nil {
		t.Fatal(err)
	}
	proc := bot.NewProcessor(reg, nil, whatsapp.NewClient("tok"), pg, nil, nil, pg, nil, s.log)
	proc.SetSendQuota(pg)
	s.processor = proc
	return sendFixture{s: s, pg: pg, ws: ws.ID, h: modeRouter(s, owner), g: captureGraph(t)}
}

func TestCampaignHeaderBindingsDB(t *testing.T) {
	f := newSendFixture(t)
	s, pg, g, h := f.s, f.pg, f.g, f.h
	tplID := seedTemplate(t, pg, f.ws, bot.VerticalNone, headerTpl(), marketing.TemplateApproved)
	for _, c := range []marketing.Contact{
		{Phone: "919811100011", Name: "Asha", Attributes: map[string]string{"order": "A100"}},
		{Phone: "919811100012", Name: "", Attributes: map[string]string{"order": "B200"}},
	} {
		c.OptInStatus, c.OptInSource = marketing.OptedIn, marketing.SourceManual
		if _, err := pg.UpsertMarketingContact(f.ws, bot.VerticalNone, c); err != nil {
			t.Fatal(err)
		}
	}
	b := headerBindings()
	w := modeDo(t, h, http.MethodPost, "/api/marketing/campaigns", map[string]any{
		"name": "No header", "template_id": tplID, "variables": b.Body,
	})
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "Choose a value for the heading at the top and the link in the button.") {
		t.Fatalf("create without header/link = %d %s", w.Code, w.Body)
	}

	w = modeDo(t, h, http.MethodPost, "/api/marketing/campaigns", map[string]any{
		"name": "Greet", "template_id": tplID, "variables": b.Body, "header_variables": b.Header, "url_variables": b.URL,
	})
	if w.Code != http.StatusOK {
		t.Fatalf("create = %d %s", w.Code, w.Body)
	}
	var camp map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &camp)
	if hv, _ := json.Marshal(camp["header_variables"]); string(hv) != `[{"fallback":"दोस्त","kind":"name"}]` {
		t.Fatalf("header_variables = %s", hv)
	}
	w = modeDo(t, h, http.MethodPost, "/api/marketing/campaigns/"+camp["id"].(string)+"/send", nil)
	if w.Code != http.StatusAccepted {
		t.Fatalf("send = %d %s", w.Code, w.Body)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := s.Drain(ctx); err != nil {
		t.Fatal(err)
	}
	got := componentsByRecipient(t, g)
	want := map[string]string{
		"919811100011": wantComponents("Asha", "Asha", "A100"),
		"919811100012": wantComponents("दोस्त", "friend", "B200"),
	}
	if !reflect.DeepEqual(got, want) {
		keys := make([]string, 0, len(got))
		for k := range got {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		t.Fatalf("components (%v) =\n%v\nwant\n%v", keys, got, want)
	}

	// A campaign saved the old way (body bindings only) is refused at send.
	old, err := pg.CreateMarketingCampaign(f.ws, bot.VerticalNone, marketing.Campaign{
		Name: "Old", TemplateID: tplID, TemplateName: "greet_hi", Language: "hi",
		Variables: b.Body, Status: marketing.CampaignDraft,
	})
	if err != nil {
		t.Fatal(err)
	}
	before := len(componentsByRecipient(t, g))
	w = modeDo(t, h, http.MethodPost, "/api/marketing/campaigns/"+old.ID+"/send", nil)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "This campaign has no value for the heading at the top and the link in the button, so it can't be sent. Create it again from this template and choose what fills each blank.") {
		t.Fatalf("old campaign send = %d %s", w.Code, w.Body)
	}
	if err := s.Drain(ctx); err != nil {
		t.Fatal(err)
	}
	if after := len(componentsByRecipient(t, g)); after != before {
		t.Fatalf("old campaign reached Graph: %d sends", after-before)
	}
	if c, _ := pg.GetMarketingCampaign(f.ws, bot.VerticalNone, old.ID); c.Status != marketing.CampaignDraft {
		t.Fatalf("old campaign status = %q, want draft (refused before the claim)", c.Status)
	}

	// Order updates bind body variables only, so a template with a header or
	// link variable is refused rather than sent with its samples.
	w = modeDo(t, h, http.MethodPut, "/api/marketing/automations/"+marketing.EventOrderConfirmed, map[string]any{
		"enabled": true, "template_id": tplID, "variables": b.Body,
	})
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "no blank in the heading at the top or in the link in the button") {
		t.Fatalf("automation with a header-variable template = %d %s", w.Code, w.Body)
	}
}

// Meta's button "index" is the button's position among all the template's
// buttons; two button components never share one (review: [dynamic link, copy
// code] sent both at index 0).
func TestTemplateButtonIndices(t *testing.T) {
	dyn := marketing.TemplateButton{Type: marketing.ButtonURL, Text: "Track", URL: "https://t.example/{{1}}", URLExample: "https://t.example/S"}
	static := marketing.TemplateButton{Type: marketing.ButtonURL, Text: "Shop", URL: "https://t.example/shop"}
	code := marketing.TemplateButton{Type: marketing.ButtonCopyCode, Text: "Copy", Code: "SAVE10"}
	quick := marketing.TemplateButton{Type: marketing.ButtonQuickReply, Text: "Yes"}
	cases := []struct {
		name    string
		buttons []marketing.TemplateButton
		want    string
	}{
		{"url", []marketing.TemplateButton{dyn}, `url:0:A1`},
		{"copy", []marketing.TemplateButton{code}, `copy_code:0:SAVE10`},
		{"url, copy", []marketing.TemplateButton{dyn, code}, `url:0:A1 copy_code:1:SAVE10`},
		{"copy, url", []marketing.TemplateButton{code, dyn}, `url:1:A1 copy_code:0:SAVE10`},
		{"quick reply, url", []marketing.TemplateButton{quick, dyn}, `url:1:A1`},
		{"static url, copy (order automation)", []marketing.TemplateButton{static, code}, `copy_code:1:SAVE10`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			g := captureGraph(t)
			tpl := marketing.Template{Name: "t", Language: "en", Body: "Hi", Buttons: c.buttons}
			var p marketing.TemplateParams
			if marketing.NeedsOf(tpl).URL > 0 {
				p.URL = []string{"A1"}
			}
			msg := withRecipientParams(buildBaseTemplateMessage("t", "en", tpl), p)
			if _, err := whatsapp.NewClient("tok").SendTemplate(context.Background(), "", "pn", "91", msg); err != nil {
				t.Fatal(err)
			}
			var comps []struct {
				Type       string              `json:"type"`
				SubType    string              `json:"sub_type"`
				Index      string              `json:"index"`
				Parameters []map[string]string `json:"parameters"`
			}
			if err := json.Unmarshal([]byte(componentsByRecipient(t, g)["91"]), &comps); err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, comp := range comps {
				if comp.Type == "button" {
					v := comp.Parameters[0]["text"] + comp.Parameters[0]["coupon_code"]
					got = append(got, comp.SubType+":"+comp.Index+":"+v)
				}
			}
			if strings.Join(got, " ") != c.want {
				t.Fatalf("buttons = %q, want %q", strings.Join(got, " "), c.want)
			}
		})
	}
}

// The send preview's examples come from the send's own resolver: the link
// value is encoded, a nameless contact and a contact whose name has a hidden
// character take the fallback, and the template send carries exactly the previewed values.
func TestCampaignSendPreviewExamplesDB(t *testing.T) {
	f := newSendFixture(t)
	tplID := seedTemplate(t, f.pg, f.ws, bot.VerticalNone, headerTpl(), marketing.TemplateApproved)
	for _, c := range []marketing.Contact{ // newest first is send order: the tab contact goes first
		{Phone: "919811100032", Name: "", Attributes: map[string]string{"order": "N1"}},
		{Phone: "919811100031", Name: "Asha\u200bRao", Attributes: map[string]string{"order": "a b&c"}},
	} {
		c.OptInStatus, c.OptInSource = marketing.OptedIn, marketing.SourceManual
		if _, err := f.pg.UpsertMarketingContact(f.ws, bot.VerticalNone, c); err != nil {
			t.Fatal(err)
		}
	}
	create := func(b marketing.CampaignBindings) string {
		t.Helper()
		w := modeDo(t, f.h, http.MethodPost, "/api/marketing/campaigns", map[string]any{
			"name": "Greet", "template_id": tplID, "variables": b.Body, "header_variables": b.Header, "url_variables": b.URL,
		})
		if w.Code != http.StatusOK {
			t.Fatalf("create = %d %s", w.Code, w.Body)
		}
		var c map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &c)
		return c["id"].(string)
	}
	preview := func(id, query string) map[string]json.RawMessage {
		t.Helper()
		w := modeDo(t, f.h, http.MethodGet, "/api/marketing/campaigns/"+id+"/send-preview"+query, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("preview = %d %s", w.Code, w.Body)
		}
		var out map[string]json.RawMessage
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return out
	}

	id := create(headerBindings())
	if _, ok := preview(id, "")["examples"]; ok {
		t.Fatal("examples sent without ?examples=1")
	}
	want := `[{"kind":"first","contact_name":"Asha` + "\u200b" + `Rao","phone":"919811100031","header":"नमस्ते दोस्त",` +
		`"body":"Hi friend, your order a b&c is ready.","link":"https://t.example/o/a%20b&c","skipped":false,"skip_reason":""},` +
		`{"kind":"no_name","contact_name":"","phone":"919811100032","header":"नमस्ते दोस्त",` +
		`"body":"Hi friend, your order N1 is ready.","link":"https://t.example/o/N1","skipped":false,"skip_reason":""}]`
	if got := unescapeAmp(preview(id, "?examples=1")["examples"]); got != want {
		t.Fatalf("examples =\n%s\nwant\n%s", got, want)
	}

	// The send carries exactly the previewed values.
	if w := modeDo(t, f.h, http.MethodPost, "/api/marketing/campaigns/"+id+"/send", nil); w.Code != http.StatusAccepted {
		t.Fatalf("send = %d %s", w.Code, w.Body)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := f.s.Drain(ctx); err != nil {
		t.Fatal(err)
	}
	sent := unescapeAmp([]byte(componentsByRecipient(t, f.g)["919811100031"]))
	if want := strings.Replace(wantComponents("दोस्त", "friend", "a b&c"), `"a b&c","type":"text"}],"sub_type"`,
		`"a%20b&c","type":"text"}],"sub_type"`, 1); sent != want {
		t.Fatalf("sent components =\n%s\nwant\n%s", sent, want)
	}

	// A recipient the send would refuse is a skipped example with the reason.
	refused := headerBindings()
	refused.URL = []marketing.VariableBinding{{Kind: marketing.BindAttribute, Value: "coupon"}}
	ex := string(preview(create(refused), "?examples=1")["examples"])
	if !strings.Contains(ex, `"kind":"skipped","contact_name":"Asha`+"\u200b"+`Rao","phone":"919811100031","header":null,"body":"","link":null,"skipped":true,"skip_reason":"the link in the button: this contact has no \"coupon\" value"`) {
		t.Fatalf("refused example = %s", ex)
	}

	// A recipient who opted out of this mode is not an example, as the send skips them.
	if _, err := f.pg.RecordModeOptOut(context.Background(), f.ws, bot.VerticalNone, "919811100031", "itest-cb-"+f.ws[:8]); err != nil {
		t.Fatal(err)
	}
	ex = string(preview(id, "?examples=1")["examples"])
	if !strings.HasPrefix(ex, `[{"kind":"first","contact_name":"","phone":"919811100032"`) || strings.Count(ex, `"kind"`) != 1 {
		t.Fatalf("examples after an opt-out = %s", ex)
	}

	// An old draft (body bindings only): no examples, the send's refusal.
	old, err := f.pg.CreateMarketingCampaign(f.ws, bot.VerticalNone, marketing.Campaign{
		Name: "Old", TemplateID: tplID, TemplateName: "greet_hi", Language: "hi",
		Variables: headerBindings().Body, Status: marketing.CampaignDraft,
	})
	if err != nil {
		t.Fatal(err)
	}
	p := preview(old.ID, "?examples=1")
	if string(p["examples"]) != "[]" || !strings.HasPrefix(string(p["examples_refusal"]), `"This campaign has no value for the heading at the top and the link in the button`) {
		t.Fatalf("old draft preview = examples %s refusal %s", p["examples"], p["examples_refusal"])
	}
}

// unescapeAmp undoes encoding/json's HTML escaping of "&" for a readable compare.
func unescapeAmp(b []byte) string {
	return strings.ReplaceAll(string(b), "\\u0026", "&")
}

// Every campaign route that reads {id} answers a malformed id with the same
// plain 404, never the store's error text; a link literal that would leave the
// approved prefix is refused at create.
func TestCampaignRoutesBadIDAndUnsafeLinkDB(t *testing.T) {
	f := newSendFixture(t)
	for _, rt := range []struct{ method, path string }{
		{http.MethodGet, ""}, {http.MethodGet, "/analytics"}, {http.MethodGet, "/send-preview?examples=1"},
		{http.MethodPost, "/send"}, {http.MethodPost, "/resume"},
	} {
		w := modeDo(t, f.h, rt.method, "/api/marketing/campaigns/not-a-uuid"+rt.path, nil)
		if w.Code != http.StatusNotFound || strings.TrimSpace(w.Body.String()) != `{"error":"campaign not found"}` {
			t.Errorf("%s %s = %d %s", rt.method, rt.path, w.Code, w.Body)
		}
	}
	tplID := seedTemplate(t, f.pg, f.ws, bot.VerticalNone, headerTpl(), marketing.TemplateApproved)
	b := headerBindings()
	w := modeDo(t, f.h, http.MethodPost, "/api/marketing/campaigns", map[string]any{
		"name": "Evil", "template_id": tplID, "variables": b.Body, "header_variables": b.Header,
		"url_variables": []marketing.VariableBinding{{Kind: marketing.BindLiteral, Value: "@evil.com"}},
	})
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `the link in the button can't be \".\" or \"..\" or contain @ or :`) {
		t.Fatalf("create with an @ link literal = %d %s", w.Code, w.Body)
	}
}

// Contact whitespace is collapsed on every slot, in the preview and the send;
// the forecast counts recipients the send would refuse, grouped by reason.
func TestCampaignSendPreviewForecastDB(t *testing.T) {
	f := newSendFixture(t)
	tplID := seedTemplate(t, f.pg, f.ws, bot.VerticalNone, headerTpl(), marketing.TemplateApproved)
	b := headerBindings()
	b.URL = []marketing.VariableBinding{{Kind: marketing.BindName}}
	addContacts := func(f sendFixture, cs ...marketing.Contact) {
		t.Helper()
		for _, c := range cs {
			c.OptInStatus, c.OptInSource = marketing.OptedIn, marketing.SourceManual
			if _, err := f.pg.UpsertMarketingContact(f.ws, bot.VerticalNone, c); err != nil {
				t.Fatal(err)
			}
		}
	}
	createAndPreview := func(f sendFixture, b marketing.CampaignBindings) (string, map[string]json.RawMessage) {
		t.Helper()
		w := modeDo(t, f.h, http.MethodPost, "/api/marketing/campaigns", map[string]any{
			"name": "Greet", "template_id": tplID, "variables": b.Body, "header_variables": b.Header, "url_variables": b.URL,
		})
		if w.Code != http.StatusOK {
			t.Fatalf("create = %d %s", w.Code, w.Body)
		}
		var c map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &c)
		w = modeDo(t, f.h, http.MethodGet, "/api/marketing/campaigns/"+c["id"].(string)+"/send-preview?examples=1", nil)
		if w.Code != http.StatusOK {
			t.Fatalf("preview = %d %s", w.Code, w.Body)
		}
		var out map[string]json.RawMessage
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return c["id"].(string), out
	}

	addContacts(f, marketing.Contact{Phone: "919811100041", Name: "Amit\tKumar", Attributes: map[string]string{"order": "A1"}})
	id, p := createAndPreview(f, b)
	if got, want := string(p["examples"]), `[{"kind":"first","contact_name":"Amit Kumar","phone":"919811100041",`+
		`"header":"नमस्ते Amit Kumar","body":"Hi Amit Kumar, your order A1 is ready.","link":"https://t.example/o/Amit%20Kumar",`+
		`"skipped":false,"skip_reason":""}]`; got != want {
		t.Fatalf("examples =\n%s\nwant\n%s", got, want)
	}
	if got := string(p["will_send"]) + "/" + string(p["will_skip"]) + " " + string(p["skip_reasons"]); got != "1/0 []" {
		t.Fatalf("forecast = %s", got)
	}
	if w := modeDo(t, f.h, http.MethodPost, "/api/marketing/campaigns/"+id+"/send", nil); w.Code != http.StatusAccepted {
		t.Fatalf("send = %d %s", w.Code, w.Body)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := f.s.Drain(ctx); err != nil {
		t.Fatal(err)
	}
	if got, want := componentsByRecipient(t, f.g)["919811100041"], strings.Replace(wantComponents("Amit Kumar", "Amit Kumar", "A1"),
		`"A1","type":"text"}],"sub_type"`, `"Amit%20Kumar","type":"text"}],"sub_type"`, 1); got != want {
		t.Fatalf("sent =\n%s\nwant\n%s", got, want)
	}

	// Three contacts the send would refuse, none with a fallback.
	g := newSendFixture(t)
	tplID = seedTemplate(t, g.pg, g.ws, bot.VerticalNone, headerTpl(), marketing.TemplateApproved)
	addContacts(g,
		marketing.Contact{Phone: "919811100051", Name: "A@b", Attributes: map[string]string{"order": "1"}},
		marketing.Contact{Phone: "919811100052", Name: "C:d", Attributes: map[string]string{"order": "2"}},
		marketing.Contact{Phone: "919811100053", Name: "E@f", Attributes: map[string]string{"order": "3"}},
	)
	noFallback := marketing.CampaignBindings{
		Header: []marketing.VariableBinding{{Kind: marketing.BindLiteral, Value: "Hi"}},
		Body:   []marketing.VariableBinding{{Kind: marketing.BindLiteral, Value: "x"}, {Kind: marketing.BindAttribute, Value: "order"}},
		URL:    []marketing.VariableBinding{{Kind: marketing.BindName}},
	}
	_, p = createAndPreview(g, noFallback)
	got := string(p["count"]) + " " + string(p["will_send"]) + "/" + string(p["will_skip"]) + " " + string(p["skip_reasons"])
	if want := `3 0/3 [{"reason":"the link in the button can't be \".\" or \"..\" or contain @ or :","count":3}]`; got != want {
		t.Fatalf("forecast = %s\nwant %s", got, want)
	}
}

// A template name already used in the workspace is a 409 the owner can act on,
// on create and on the already-approved path; a new name still saves.
func TestTemplateDuplicateNameConflictDB(t *testing.T) {
	f := newSendFixture(t)
	tpl := map[string]any{"name": "spring_sale", "category": marketing.CategoryMarketing, "language": "en", "body": "Hi there"}
	if w := modeDo(t, f.h, http.MethodPost, "/api/marketing/templates", tpl); w.Code != http.StatusOK {
		t.Fatalf("first save = %d %s", w.Code, w.Body)
	}
	const want = `{"error":"You already have a template called \"spring_sale\". Use a different name."}`
	for _, path := range []string{"/api/marketing/templates", "/api/marketing/templates/existing"} {
		w := modeDo(t, f.h, http.MethodPost, path, tpl)
		if w.Code != http.StatusConflict || strings.TrimSpace(w.Body.String()) != want {
			t.Errorf("POST %s duplicate = %d %s", path, w.Code, w.Body)
		}
	}
	tpl["name"] = "summer_sale"
	if w := modeDo(t, f.h, http.MethodPost, "/api/marketing/templates", tpl); w.Code != http.StatusOK {
		t.Fatalf("new name = %d %s", w.Code, w.Body)
	}
}
