package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/products"
	"github.com/memaddev/wabot/internal/whatsapp"
)

// windowFileStore is a file store whose 24-hour window answer is fixed.
type windowFileStore struct {
	*bot.FileStore
	open bool
}

var _ marketing.WindowStore = windowFileStore{}

// GetInWorkspace stamps the workspace, as the Postgres store does on reads.
func (w windowFileStore) GetInWorkspace(id, wsID string) (bot.BotConfig, error) {
	cfg, err := w.FileStore.GetInWorkspace(id, wsID)
	cfg.WorkspaceID = wsID
	return cfg, err
}

func (w windowFileStore) InWindowPhones(_, _ string, phones []string) (map[string]bool, error) {
	out := map[string]bool{}
	for _, p := range phones {
		out[p] = w.open
	}
	return out, nil
}

// Offline: a closed window refuses text and media before any upload or send. The
// processor's sender is nil, so reaching a send would panic.
func TestReplyRefusedOutsideWindow(t *testing.T) {
	fs := bot.NewFileStore(t.TempDir())
	if _, err := fs.Save(bot.BotConfig{ID: "b1", Name: "Bot", PhoneNumberID: "pn1"}); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	up := &fakeUploader{enabled: true}
	s := &Server{store: windowFileStore{FileStore: fs}, uploads: up, log: log,
		processor: bot.NewProcessor(nil, nil, nil, nil, nil, nil, nil, nil, log)}
	params := map[string]string{"id": "b1", "waId": "919800000001"}

	w := httptest.NewRecorder()
	s.replyConversation(w, reqWithParams("POST", params, "ws1", `{"text":"hi"}`))
	assertCode(t, "text", w, http.StatusConflict, codeWindowClosed)

	w = httptest.NewRecorder()
	s.replyConversationMedia(w, mediaReq("ws1", params, "document", "", "menu.pdf", pdfBytes))
	assertCode(t, "media", w, http.StatusConflict, codeWindowClosed)
	if up.lastLen != 0 {
		t.Errorf("a file was uploaded for a closed window (%d bytes)", up.lastLen)
	}
}

func assertCode(t *testing.T, label string, w *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var body map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if w.Code != status || body["code"] != code {
		t.Errorf("%s = %d %s, want %d %s", label, w.Code, w.Body, status, code)
	}
}

// graphSends counts Graph /messages calls and answers each with a wamid.
type graphSends struct {
	mu      sync.Mutex
	sends   []string
	errBody string // set: answer 400 with this body (the call is still counted)
	next    http.RoundTripper
}

func (g *graphSends) RoundTrip(r *http.Request) (*http.Response, error) {
	if !strings.HasSuffix(r.URL.Host, "facebook.com") {
		return g.next.RoundTrip(r)
	}
	raw, _ := io.ReadAll(r.Body)
	g.mu.Lock()
	g.sends = append(g.sends, string(raw))
	errBody := g.errBody
	g.mu.Unlock()
	if errBody != "" {
		return &http.Response{StatusCode: http.StatusBadRequest, Body: io.NopCloser(strings.NewReader(errBody)),
			Header: http.Header{"Content-Type": {"application/json"}}, Request: r}, nil
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"messages":[{"id":"wamid.t"}]}`)),
		Header: http.Header{"Content-Type": {"application/json"}}, Request: r}, nil
}

func (g *graphSends) count() int { g.mu.Lock(); defer g.mu.Unlock(); return len(g.sends) }

type tplFixture struct {
	s       *Server
	pg      *bot.PostgresStore
	h       http.Handler
	graph   *graphSends
	wsID    string
	petBot  string
	petTpl  string
	genTpl  string
	packTpl string
}

func seedTemplate(t *testing.T, pg *bot.PostgresStore, wsID, vertical string, tpl marketing.Template, status string) string {
	t.Helper()
	saved, err := pg.SaveMarketingTemplate(wsID, vertical, tpl)
	if err != nil {
		t.Fatal(err)
	}
	if err := pg.SetMarketingTemplateMeta(wsID, saved.ID, saved.Name, status, ""); err != nil {
		t.Fatal(err)
	}
	return saved.ID
}

func ownerTpl(name string) marketing.Template {
	return marketing.Template{Name: name, Category: marketing.CategoryUtility, Language: "en",
		Body: "Hi {{1}}, your order is ready.", VariableSamples: []string{"Asha"}}
}

// inbound records an inbound WhatsApp message hoursAgo old.
func inbound(t *testing.T, pg *bot.PostgresStore, botID, waID, hoursAgo string) {
	t.Helper()
	if _, err := pg.Pool().Exec(context.Background(),
		`insert into messages (bot_id, wa_id, direction, body, channel, created_at)
		 values ($1, $2, 'in', 'hello', 'whatsapp', now() - ($3 || ' hours')::interval)`, botID, waID, hoursAgo); err != nil {
		t.Fatal(err)
	}
	pg.Flag(botID, waID, "enquiry", "hello", "", "")
}

// newTplFixture: one live workspace in Pets mode with a Pets bot (owner template
// approved + pending, a pack row) and a Products bot (an approved template).
func newTplFixture(t *testing.T) *tplFixture {
	t.Helper()
	s, pg := knowledgeServer(t)
	owner := randomTestUUID(t)
	ws, err := pg.GetOrCreateWorkspace(owner)
	if err != nil {
		t.Fatal(err)
	}
	f := &tplFixture{s: s, pg: pg, wsID: ws.ID, petBot: "itest-tpl-pet-" + ws.ID[:8]}
	for _, b := range []bot.BotConfig{
		{ID: f.petBot, Name: "Paws", PhoneNumberID: "pn-tpl-pet-" + ws.ID[:8], SystemPrompt: "x", Vertical: bot.VerticalPetShop},
		{ID: "itest-tpl-gen-" + ws.ID[:8], Name: "Shop", PhoneNumberID: "pn-tpl-gen-" + ws.ID[:8], SystemPrompt: "x"},
	} {
		if _, err := pg.SaveInWorkspace(b, ws.ID); err != nil {
			t.Fatal(err)
		}
	}
	if err := pg.SetEntitlement(ws.ID, products.Entitlement{SKU: products.WhatsApp, State: products.StateActive}); err != nil {
		t.Fatal(err)
	}
	setMode(t, pg, ws.ID, bot.VerticalPetShop)
	f.petTpl = seedTemplate(t, pg, ws.ID, bot.VerticalPetShop, ownerTpl("pet_ready"), marketing.TemplateApproved)
	seedTemplate(t, pg, ws.ID, bot.VerticalPetShop, ownerTpl("pet_waiting"), marketing.TemplatePending)
	seedTemplate(t, pg, ws.ID, bot.VerticalPetShop, ownerTpl("pet_refused"), marketing.TemplateRejected)
	pack := ownerTpl("ss_pet_receipt")
	pack.Source = marketing.SourcePetPack
	f.packTpl = seedTemplate(t, pg, ws.ID, bot.VerticalPetShop, pack, marketing.TemplateApproved)
	f.genTpl = seedTemplate(t, pg, ws.ID, bot.VerticalNone, ownerTpl("gen_ready"), marketing.TemplateApproved)

	reg, err := bot.LoadRegistry(pg)
	if err != nil {
		t.Fatal(err)
	}
	proc := bot.NewProcessor(reg, nil, whatsapp.NewClient("tok"), pg, nil, nil, pg, nil, s.log)
	proc.SetSendQuota(pg)
	s.processor = proc
	s.uploads = &fakeUploader{enabled: true}
	old := http.DefaultTransport
	f.graph = &graphSends{next: old}
	http.DefaultTransport = f.graph
	t.Cleanup(func() { http.DefaultTransport = old })
	f.h = modeRouter(s, owner)
	return f
}

func (f *tplFixture) used(t *testing.T) int {
	t.Helper()
	a, err := f.pg.WhatsAppAllowance(f.wsID)
	if err != nil {
		t.Fatal(err)
	}
	return a.Used
}

func (f *tplFixture) openEvents(t *testing.T, waID string) int {
	t.Helper()
	var n int
	if err := f.pg.Pool().QueryRow(context.Background(),
		`select count(*) from events where bot_id=$1 and wa_id=$2 and status='new'`, f.petBot, waID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (f *tplFixture) chat(waID string) string {
	return "/api/bots/" + f.petBot + "/conversations/" + waID
}

// The window guard: 25 h old → 409 window_closed with no send, quota or
// SetHandled; 23 h old → sent.
func TestWindowGuardDB(t *testing.T) {
	f := newTplFixture(t)
	closed, open := "919811100025", "919811100023"
	inbound(t, f.pg, f.petBot, closed, "25")
	inbound(t, f.pg, f.petBot, open, "23")

	w := modeDo(t, f.h, http.MethodPost, f.chat(closed)+"/reply", map[string]string{"text": "hi"})
	assertCode(t, "25h text", w, http.StatusConflict, codeWindowClosed)
	w = modeDo(t, f.h, http.MethodPost, f.chat(closed)+"/media", nil)
	assertCode(t, "25h media", w, http.StatusConflict, codeWindowClosed)
	if f.graph.count() != 0 || f.used(t) != 0 || f.openEvents(t, closed) != 1 {
		t.Fatalf("closed window: sends=%d used=%d open events=%d, want 0/0/1", f.graph.count(), f.used(t), f.openEvents(t, closed))
	}

	w = modeDo(t, f.h, http.MethodPost, f.chat(open)+"/reply", map[string]string{"text": "hi"})
	if w.Code != http.StatusNoContent {
		t.Fatalf("23h text = %d %s, want 204", w.Code, w.Body)
	}
	if f.graph.count() != 1 || f.used(t) != 1 || f.openEvents(t, open) != 0 {
		t.Errorf("open window: sends=%d used=%d open events=%d, want 1/1/0", f.graph.count(), f.used(t), f.openEvents(t, open))
	}
}

func TestConversationTemplatesListDB(t *testing.T) {
	f := newTplFixture(t)
	waID := "919811100030"
	inbound(t, f.pg, f.petBot, waID, "30")

	w := modeDo(t, f.h, http.MethodGet, f.chat(waID)+"/templates", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("list = %d %s", w.Code, w.Body)
	}
	var got inboxTemplates
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.InWindow || got.OptedOut || got.OptedOutMessage != "" || !got.Connected || got.Pending != 1 || got.Rejected != 1 ||
		!got.HasConversation || got.NoConversationMessage != "" {
		t.Errorf("state = %+v", got)
	}
	if len(got.Templates) != 1 || got.Templates[0].ID != f.petTpl || len(got.Templates[0].Variables) != 1 ||
		got.Templates[0].Variables[0].Sample != "Asha" {
		t.Errorf("templates = %+v, want only the Pets owner template", got.Templates)
	}

	w = modeDo(t, f.h, http.MethodGet, f.chat("919811100039")+"/templates", nil)
	var walkIn inboxTemplates
	if err := json.Unmarshal(w.Body.Bytes(), &walkIn); err != nil || w.Code != http.StatusOK {
		t.Fatalf("walk-in list = %d %s", w.Code, w.Body)
	}
	if walkIn.HasConversation || walkIn.NoConversationMessage != msgNoConversation || len(walkIn.Templates) != 1 {
		t.Errorf("a number that never messaged: %+v", walkIn)
	}

	w = modeDo(t, f.h, http.MethodGet, f.chat("web:sess-1")+"/templates", nil)
	assertCode(t, "web chat", w, http.StatusConflict, "channel_not_replyable")

	if _, err := f.pg.RecordModeOptOut(context.Background(), f.wsID, bot.VerticalPetShop, waID, f.petBot); err != nil {
		t.Fatal(err)
	}
	w = modeDo(t, f.h, http.MethodGet, f.chat(waID)+"/templates", nil)
	_ = json.Unmarshal(w.Body.Bytes(), &got)
	if !got.OptedOut || got.OptedOutMessage != msgOptedOut {
		t.Errorf("after a Pets STOP: opted_out=%v message=%q", got.OptedOut, got.OptedOutMessage)
	}
}

func TestSendConversationTemplateDB(t *testing.T) {
	f := newTplFixture(t)
	waID, stopped := "919811100040", "919811100041"
	inbound(t, f.pg, f.petBot, waID, "40")
	other, err := f.pg.GetOrCreateWorkspace(randomTestUUID(t))
	if err != nil {
		t.Fatal(err)
	}
	foreign := seedTemplate(t, f.pg, other.ID, bot.VerticalPetShop, ownerTpl("pet_foreign"), marketing.TemplateApproved)
	inbound(t, f.pg, f.petBot, stopped, "40")
	if _, err := f.pg.RecordModeOptOut(context.Background(), f.wsID, bot.VerticalPetShop, stopped, f.petBot); err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		name, waID, tpl string
		params          []string
		status          int
		code            string
	}{
		{"products template in a Pets chat", waID, f.genTpl, []string{"Asha"}, http.StatusConflict, codeTemplateNotSendable},
		{"pack row", waID, f.packTpl, []string{"Asha"}, http.StatusConflict, codeTemplateNotSendable},
		{"other workspace's template", waID, foreign, []string{"Asha"}, http.StatusConflict, codeTemplateNotSendable},
		{"opted out", stopped, f.petTpl, []string{"Asha"}, http.StatusConflict, petCodeOptedOut},
		{"missing value", waID, f.petTpl, nil, http.StatusBadRequest, codeParamsInvalid},
		{"web chat", "web:sess-1", f.petTpl, []string{"Asha"}, http.StatusConflict, "channel_not_replyable"},
		{"never messaged", "919811199999", f.petTpl, []string{"Asha"}, http.StatusConflict, codeNoConversation},
		{"plus-prefixed id of a real chat", "+" + waID, f.petTpl, []string{"Asha"}, http.StatusConflict, codeNoConversation},
		{"opted out, never messaged", "919811100042", f.petTpl, []string{"Asha"}, http.StatusConflict, codeNoConversation},
	} {
		w := modeDo(t, f.h, http.MethodPost, f.chat(url.PathEscape(c.waID))+"/template", map[string]any{"template_id": c.tpl, "params": c.params})
		assertCode(t, c.name, w, c.status, c.code)
	}
	if f.graph.count() != 0 || f.used(t) != 0 {
		t.Fatalf("refusals reached Meta: sends=%d used=%d", f.graph.count(), f.used(t))
	}

	w := modeDo(t, f.h, http.MethodPost, f.chat(waID)+"/template", map[string]any{"template_id": f.petTpl, "params": []string{"Asha"}})
	if w.Code != http.StatusOK {
		t.Fatalf("send = %d %s", w.Code, w.Body)
	}
	var msg bot.StoredMessage
	_ = json.Unmarshal(w.Body.Bytes(), &msg)
	if msg.Body != "Hi Asha, your order is ready." || msg.Direction != "out" {
		t.Errorf("echo = %+v", msg)
	}
	if f.graph.count() != 1 || !strings.Contains(f.graph.sends[0], `"name":"pet_ready"`) || f.used(t) != 1 || f.openEvents(t, waID) != 0 {
		t.Errorf("after send: sends=%d used=%d open events=%d", f.graph.count(), f.used(t), f.openEvents(t, waID))
	}
	if st, err := f.pg.IsPaused(f.petBot, waID); err != nil || !st.Paused {
		t.Errorf("AI not paused on the chat: %+v %v", st, err)
	}
	msgs, _ := f.pg.ConversationMessages(f.petBot, waID)
	if len(msgs) != 2 || msgs[1].Body != "Hi Asha, your order is ready." {
		t.Errorf("thread = %+v", msgs)
	}
}

// A platform pack row can't be deleted from the templates page; an owner's can.
func TestDeletePackTemplateRefusedDB(t *testing.T) {
	f := newTplFixture(t)
	w := modeDo(t, f.h, http.MethodDelete, "/api/marketing/templates/"+f.packTpl, nil)
	assertCode(t, "delete pack", w, http.StatusConflict, codeTemplateManaged)
	if _, err := f.pg.GetMarketingTemplate(f.wsID, bot.VerticalPetShop, f.packTpl); err != nil {
		t.Fatalf("pack row gone: %v", err)
	}
	if w := modeDo(t, f.h, http.MethodDelete, "/api/marketing/templates/"+f.petTpl, nil); w.Code != http.StatusNoContent {
		t.Fatalf("delete own = %d %s", w.Code, w.Body)
	}
	if _, err := f.pg.GetMarketingTemplate(f.wsID, bot.VerticalPetShop, f.petTpl); err == nil {
		t.Error("owner template still there")
	}
}

func TestPetTemplateSamplesRoute(t *testing.T) {
	w := httptest.NewRecorder()
	(&Server{}).petTemplateSamples(w, httptest.NewRequest(http.MethodGet, "/", nil))
	var body struct {
		Samples []struct {
			Name, Category, Body string
			Variables            []map[string]any
		}
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || w.Code != http.StatusOK || len(body.Samples) != 10 {
		t.Fatalf("samples = %d %s", w.Code, w.Body)
	}
	if body.Samples[0].Name != "pet_order_ready" || len(body.Samples[0].Variables) != 2 {
		t.Errorf("first sample = %+v", body.Samples[0])
	}
}

// The remaining refusals over the real router: malformed body, admin pause, no
// number, the send gate (402), Meta's 131049, other Meta errors, the rate limit.
func TestSendConversationTemplateRefusalsDB(t *testing.T) {
	f := newTplFixture(t)
	waID := "919811100070"
	inbound(t, f.pg, f.petBot, waID, "30")
	post := func(body any) *httptest.ResponseRecorder {
		return modeDo(t, f.h, http.MethodPost, f.chat(waID)+"/template", body)
	}
	ok := map[string]any{"template_id": f.petTpl, "params": []string{"Asha"}}

	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, f.chat(waID)+"/template", strings.NewReader("{")))
	assertCode(t, "bad json", w, http.StatusBadRequest, codeInvalidRequest)

	if _, err := f.pg.SetBotDisabled(context.Background(), f.petBot, true); err != nil {
		t.Fatal(err)
	}
	assertCode(t, "admin paused", post(ok), http.StatusConflict, codeBotPaused)
	assertCode(t, "admin paused reply", modeDo(t, f.h, http.MethodPost, f.chat(waID)+"/reply", map[string]string{"text": "hi"}),
		http.StatusConflict, codeBotPaused)
	if _, err := f.pg.SetBotDisabled(context.Background(), f.petBot, false); err != nil {
		t.Fatal(err)
	}

	unbound := "itest-tpl-nonum-" + f.wsID[:8]
	if _, err := f.pg.SaveInWorkspace(bot.BotConfig{ID: unbound, Name: "No number", SystemPrompt: "x", Vertical: bot.VerticalPetShop}, f.wsID); err != nil {
		t.Fatal(err)
	}
	w = modeDo(t, f.h, http.MethodPost, "/api/bots/"+unbound+"/conversations/"+waID+"/template", ok)
	assertCode(t, "no number", w, http.StatusConflict, "whatsapp_not_connected")

	if err := f.pg.SetEntitlement(f.wsID, products.Entitlement{SKU: products.WhatsApp, State: products.StateCanceled}); err != nil {
		t.Fatal(err)
	}
	if w := post(ok); w.Code != http.StatusPaymentRequired || !strings.Contains(w.Body.String(), "whatsapp_not_live") {
		t.Errorf("not live = %d %s, want 402 whatsapp_not_live", w.Code, w.Body)
	}
	if f.graph.count() != 0 || f.used(t) != 0 {
		t.Fatalf("refusals reached Meta: sends=%d used=%d", f.graph.count(), f.used(t))
	}
	if err := f.pg.SetEntitlement(f.wsID, products.Entitlement{SKU: products.WhatsApp, State: products.StateActive}); err != nil {
		t.Fatal(err)
	}

	f.graph.mu.Lock()
	f.graph.errBody = `{"error":{"message":"(#131049) This message was not delivered to maintain healthy ecosystem engagement.","code":131049}}`
	f.graph.mu.Unlock()
	w = post(ok)
	assertCode(t, "131049", w, http.StatusConflict, codeMarketingLimit)
	if !strings.Contains(w.Body.String(), msgPerUserLimit) {
		t.Errorf("131049 on a utility template = %s, want the neutral sentence", w.Body)
	}
	for _, c := range []struct{ body, code string }{
		{`{"error":{"message":"(#131026) Message Undeliverable.","code":131026}}`, codeUndeliverable},
		{`{"error":{"message":"(#132001) Template name does not exist in the translation","code":132001}}`, codeTemplateMissing},
		{`{"error":{"message":"Error validating access token: Session has expired","type":"OAuthException","code":190}}`, codeWhatsAppToken},
		{`{"error":{"message":"(#131047) Re-engagement message","code":131047}}`, codeWindowRefused},
	} {
		f.graph.mu.Lock()
		f.graph.errBody = c.body
		f.graph.mu.Unlock()
		assertCode(t, c.code, post(ok), http.StatusConflict, c.code)
	}
	f.graph.mu.Lock()
	f.graph.errBody = `{"error":{"message":"(#100) Invalid parameter secret-internal","code":100}}`
	f.graph.mu.Unlock()
	w = post(ok)
	assertCode(t, "other Meta error", w, http.StatusBadGateway, codeTemplateSendFailed)
	if strings.Contains(w.Body.String(), "secret-internal") {
		t.Errorf("Meta's text leaked: %s", w.Body)
	}
	if f.used(t) != 0 || f.openEvents(t, waID) != 1 {
		t.Errorf("failed sends were counted or handled: used=%d open events=%d", f.used(t), f.openEvents(t, waID))
	}

	limited := false
	for i := 0; i < 25 && !limited; i++ {
		limited = post(map[string]any{"template_id": "none"}).Code == http.StatusTooManyRequests
	}
	if !limited {
		t.Error("no 429 after 25 template sends in a minute")
	}
}

// The inbox list carries a template's static text header ("" when none).
func TestToInboxTemplateHeader(t *testing.T) {
	tpl := ownerTpl("pet_ready")
	if got := toInboxTemplate(tpl).Header; got != "" {
		t.Errorf("no header = %q, want empty", got)
	}
	tpl.HeaderFormat, tpl.Header = marketing.HeaderText, "Order update"
	if got := toInboxTemplate(tpl).Header; got != "Order update" {
		t.Errorf("text header = %q", got)
	}
	raw, _ := json.Marshal(toInboxTemplate(ownerTpl("x")))
	if !strings.Contains(string(raw), `"header":""`) {
		t.Errorf("header key missing from %s", raw)
	}
}

// Each Meta refusal a retry can't fix gets its own code and sentence; the
// per-user limit names marketing only for a marketing template; anything else
// stays the retryable 502.
func TestWriteMetaSendErr(t *testing.T) {
	s := &Server{log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	apiErr := func(status int, msg, userMsg string) error {
		return &whatsapp.APIError{Status: status, Message: msg, UserMsg: userMsg}
	}
	for _, c := range []struct {
		name, category string
		err            error
		status         int
		code, msg      string
	}{
		{"undeliverable", marketing.CategoryUtility, apiErr(400, "(#131026) Message Undeliverable.", ""), http.StatusConflict, codeUndeliverable, msgUndeliverable},
		{"template missing", marketing.CategoryUtility, apiErr(404, "(#132001) Template name does not exist in the translation", ""), http.StatusConflict, codeTemplateMissing, msgTemplateMissing},
		{"token 401", marketing.CategoryUtility, apiErr(401, "Authentication Error", ""), http.StatusConflict, codeWhatsAppToken, msgWhatsAppToken},
		{"token 400", marketing.CategoryUtility, apiErr(400, "Invalid OAuth access token - Cannot parse access token", ""), http.StatusConflict, codeWhatsAppToken, msgWhatsAppToken},
		{"re-engagement", marketing.CategoryUtility, apiErr(400, "(#131047) Re-engagement message", ""), http.StatusConflict, codeWindowRefused, msgWindowRefused},
		{"code only in user msg", marketing.CategoryUtility, apiErr(400, "Bad request", "(#131026) Message Undeliverable."), http.StatusConflict, codeUndeliverable, msgUndeliverable},
		{"limit, utility", marketing.CategoryUtility, apiErr(400, "(#131049) healthy ecosystem engagement", "Not delivered"), http.StatusConflict, codeMarketingLimit, msgPerUserLimit},
		{"limit, marketing", marketing.CategoryMarketing, apiErr(400, "(#131049) healthy ecosystem engagement", "Not delivered"), http.StatusConflict, codeMarketingLimit, msgMarketingLimit},
		{"other meta error", marketing.CategoryUtility, apiErr(400, "(#100) Invalid parameter", ""), http.StatusBadGateway, codeTemplateSendFailed, msgTemplateSendFailed},
		{"meta outage", marketing.CategoryUtility, apiErr(500, "An unknown error occurred", ""), http.StatusBadGateway, codeTemplateSendFailed, msgTemplateSendFailed},
		{"not a meta error", marketing.CategoryUtility, errors.New("dial tcp: timeout"), http.StatusBadGateway, codeTemplateSendFailed, msgTemplateSendFailed},
	} {
		w := httptest.NewRecorder()
		s.writeMetaSendErr(w, bot.BotConfig{ID: "b1"}, c.category, fmt.Errorf("send: %w", c.err))
		var body map[string]string
		_ = json.Unmarshal(w.Body.Bytes(), &body)
		if w.Code != c.status || body["code"] != c.code || body["message"] != c.msg {
			t.Errorf("%s = %d %v, want %d %s %q", c.name, w.Code, body, c.status, c.code, c.msg)
		}
	}
	w := httptest.NewRecorder()
	writePerUserLimit(w, marketing.CategoryMarketing)
	if !strings.Contains(w.Body.String(), "marketing") {
		t.Errorf("marketing limit = %s", w.Body)
	}
}

// The owner-facing chat refusals, pinned word for word (ticket d979a639).
func TestChatRefusalCopy(t *testing.T) {
	for got, want := range map[string]string{
		msgWhatsAppToken:  "WhatsApp has disconnected your business number, so nothing can be sent until it's reconnected.",
		msgBotPaused:      "SmartSeller has paused this bot, so messages can't be sent from it.",
		msgNoConversation: "This customer hasn't messaged your WhatsApp number yet. WhatsApp lets you send a template only after they message you first.",
		msgWindowRefused:  "WhatsApp didn't accept this template for this chat right now. Wait for the customer to message you, then reply.",
	} {
		if got != want {
			t.Errorf("copy:\n got %q\nwant %q", got, want)
		}
	}
}
