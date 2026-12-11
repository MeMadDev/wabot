package bot

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/whatsapp"
)

// tplOptOut is a mode-keyed opt-out store: "ws|vertical|phone" → opted out.
type tplOptOut struct {
	out map[string]bool
	err error
}

var _ marketing.OptOutStore = (*tplOptOut)(nil)

func (f *tplOptOut) OptedOutOfMode(_ context.Context, ws, vertical, phone string) (bool, error) {
	return f.out[ws+"|"+vertical+"|"+phone], f.err
}
func (f *tplOptOut) RecordModeOptOut(context.Context, string, string, string, string) (bool, error) {
	return false, nil
}
func (f *tplOptOut) ClearModeOptOut(context.Context, string, string, string, string) (bool, error) {
	return false, nil
}

// handledConvos counts SetHandled on top of the shared fake.
type handledConvos struct {
	*fakeConvos
	handled int
}

func (h *handledConvos) SetHandled(string, string) { h.handled++ }

// graphRecorder answers every Graph call with reply (status 200 unless errBody is
// set) and records the request bodies.
type graphRecorder struct {
	calls   []map[string]any
	errBody string
}

func (g *graphRecorder) RoundTrip(r *http.Request) (*http.Response, error) {
	var body map[string]any
	raw, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(raw, &body)
	g.calls = append(g.calls, body)
	status, resp := http.StatusOK, `{"messages":[{"id":"wamid.tpl1"}]}`
	if g.errBody != "" {
		status, resp = http.StatusBadRequest, g.errBody
	}
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(resp)),
		Header: http.Header{"Content-Type": {"application/json"}}, Request: r}, nil
}

func approvedTpl() marketing.Template {
	return marketing.Template{ID: "t1", Name: "pet_order_ready", Category: marketing.CategoryUtility, Language: "en",
		Body: "Hi {{1}}, your order is ready at {{2}}.", Footer: "Happy Paws", VariableSamples: []string{"Asha", "Happy Paws"},
		MetaStatus: marketing.TemplateApproved}
}

type tplEnv struct {
	p      *Processor
	convos *handledConvos
	quota  *fakeQuota
	graph  *graphRecorder
	optOut *tplOptOut
}

func newTplEnv(t *testing.T, a Allowance) *tplEnv {
	t.Helper()
	e := &tplEnv{convos: &handledConvos{fakeConvos: newFakeConvos()}, quota: &fakeQuota{a: a},
		graph: &graphRecorder{}, optOut: &tplOptOut{out: map[string]bool{}}}
	old := http.DefaultTransport
	http.DefaultTransport = e.graph
	t.Cleanup(func() { http.DefaultTransport = old })
	e.p = quietProcessor(e.convos)
	e.p.quota = e.quota
	e.p.optOut = e.optOut
	e.p.sender = whatsapp.NewClient("tok")
	e.p.registry = &Registry{byBotID: map[string]*Bot{"b1": {ID: "b1", WorkspaceID: "ws-1", Vertical: VerticalPetShop}}}
	return e
}

func (e *tplEnv) send(tpl *marketing.Template, to string, params ...string) (string, error) {
	return e.p.ManualTemplate(context.Background(), tplSend(tpl, to, params...))
}

func tplSend(tpl *marketing.Template, to string, params ...string) TemplateSend {
	return TemplateSend{SendFrom: SendFrom{BotID: "b1", PhoneNumberID: "pn-1", WorkspaceID: "ws-1"}, Vertical: VerticalPetShop,
		To: to, HasConversation: true, Template: tpl, Params: params}
}

func (e *tplEnv) assertNothingSent(t *testing.T, label string) {
	t.Helper()
	if len(e.graph.calls) != 0 || e.quota.recorded != 0 || len(e.convos.outbound) != 0 || e.convos.handled != 0 || len(e.convos.pauseCalls) != 0 {
		t.Errorf("%s: meta=%d quota=%d outbound=%d handled=%d paused=%d, want all 0", label,
			len(e.graph.calls), e.quota.recorded, len(e.convos.outbound), e.convos.handled, len(e.convos.pauseCalls))
	}
}

var liveAllowance = Allowance{Live: true, Included: 100}

func TestManualTemplateSends(t *testing.T) {
	e := newTplEnv(t, liveAllowance)
	tpl := approvedTpl()
	text, err := e.send(&tpl, "919800000001", " Asha ", "Happy Paws")
	if err != nil {
		t.Fatal(err)
	}
	want := "Hi Asha, your order is ready at Happy Paws.\n\n_Happy Paws_"
	if text != want {
		t.Errorf("text = %q, want %q", text, want)
	}
	if len(e.graph.calls) != 1 {
		t.Fatalf("meta calls = %d", len(e.graph.calls))
	}
	sent := e.graph.calls[0]["template"].(map[string]any)
	if sent["name"] != "pet_order_ready" || e.graph.calls[0]["to"] != "919800000001" {
		t.Errorf("sent %+v", e.graph.calls[0])
	}
	params := sent["components"].([]any)[0].(map[string]any)["parameters"].([]any)
	if params[0].(map[string]any)["text"] != "Asha" {
		t.Errorf("params = %+v (want trimmed)", params)
	}
	if e.quota.recorded != 1 || e.convos.handled != 1 || len(e.convos.outbound) != 1 ||
		e.convos.outbound[0].body != want || e.convos.outbound[0].msgID != "wamid.tpl1" {
		t.Errorf("quota=%d handled=%d outbound=%+v", e.quota.recorded, e.convos.handled, e.convos.outbound)
	}
	if len(e.convos.pauseCalls) != 1 || !e.convos.pauseCalls[0].paused {
		t.Errorf("pause calls = %+v, want the AI paused", e.convos.pauseCalls)
	}
}

// Every refusal happens before any Meta call, quota count or SetHandled.
func TestManualTemplateRefusals(t *testing.T) {
	tpl := approvedTpl()
	pending := approvedTpl()
	pending.MetaStatus = marketing.TemplatePending
	const to = "919800000001"
	cases := []struct {
		name  string
		a     Allowance
		setup func(*tplEnv, *TemplateSend)
		want  error
	}{
		{"web peer", liveAllowance, func(_ *tplEnv, s *TemplateSend) { s.To = "web:s1" }, ErrChannelNotReplyable},
		{"ig peer", liveAllowance, func(_ *tplEnv, s *TemplateSend) { s.To = "ig:1" }, ErrChannelNotReplyable},
		{"no number", liveAllowance, func(_ *tplEnv, s *TemplateSend) { s.PhoneNumberID = "" }, ErrWhatsAppNotConnected},
		{"admin paused (request)", liveAllowance, func(_ *tplEnv, s *TemplateSend) { s.AdminPaused = true }, ErrBotAdminPaused},
		{"admin paused (registry)", liveAllowance, func(e *tplEnv, _ *TemplateSend) { e.p.registry.byBotID["b1"].AdminPaused = true }, ErrBotAdminPaused},
		{"never messaged", liveAllowance, func(_ *tplEnv, s *TemplateSend) { s.HasConversation = false }, ErrNoConversation},
		{"plus prefix", liveAllowance, func(_ *tplEnv, s *TemplateSend) { s.To = "+" + to }, ErrNoConversation},
		{"leading zero", liveAllowance, func(_ *tplEnv, s *TemplateSend) { s.To = "0" + to }, ErrNoConversation},
		{"bare ten digits", liveAllowance, func(_ *tplEnv, s *TemplateSend) { s.To = "9800000001" }, ErrNoConversation},
		{"arabic-indic digits", liveAllowance, func(_ *tplEnv, s *TemplateSend) { s.To = "٩١٩٨٠٠٠٠٠٠٠١" }, ErrNoConversation},
		{"opted out of pets", liveAllowance, func(e *tplEnv, s *TemplateSend) { e.optOut.out["ws-1|pet_shop|"+to] = true; s.Template = nil }, ErrOptedOut},
		{"opt-out lookup error", liveAllowance, func(e *tplEnv, _ *TemplateSend) { e.optOut.err = errors.New("db down") }, ErrOptOutCheck},
		{"not found", liveAllowance, func(_ *tplEnv, s *TemplateSend) { s.Template = nil }, ErrTemplateNotSendable},
		{"not approved", liveAllowance, func(_ *tplEnv, s *TemplateSend) { s.Template = &pending }, ErrTemplateNotSendable},
		{"missing value", liveAllowance, func(_ *tplEnv, s *TemplateSend) { s.Params = []string{"a"} }, marketing.ErrTemplateParams},
		{"no workspace", liveAllowance, func(e *tplEnv, s *TemplateSend) { delete(e.p.registry.byBotID, "b1"); s.WorkspaceID = "" }, ErrNoWorkspace},
		{"registry holds another workspace", liveAllowance, func(_ *tplEnv, s *TemplateSend) { s.WorkspaceID = "ws-2" }, ErrSendWorkspaceMismatch},
		{"registry workspace, request has none", liveAllowance, func(_ *tplEnv, s *TemplateSend) { s.WorkspaceID = "" }, ErrSendWorkspaceMismatch},
		{"not live", Allowance{Live: false}, nil, ErrWhatsAppNotLive},
		{"limit reached", Allowance{Live: true, Used: 5, Included: 5}, nil, ErrMessageLimitReached},
		// The bot is not in the registry: the request's workspace still meters it.
		{"not live, bot not loaded", Allowance{Live: false}, func(e *tplEnv, _ *TemplateSend) { delete(e.p.registry.byBotID, "b1") }, ErrWhatsAppNotLive},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newTplEnv(t, c.a)
			in := tplSend(&tpl, to, "a", "b")
			if c.setup != nil {
				c.setup(e, &in)
			}
			_, err := e.p.ManualTemplate(context.Background(), in)
			if !errors.Is(err, c.want) {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
			e.assertNothingSent(t, c.name)
		})
	}
}

// An admin pause stops staff text and media replies too; the owner's own AI
// pause on a chat does not block them.
func TestManualReplyObeysAdminPause(t *testing.T) {
	e := newTplEnv(t, liveAllowance)
	e.p.registry.byBotID["b1"].AdminPaused = true
	ctx := context.Background()
	if err := e.p.ManualReply(ctx, SendFrom{WorkspaceID: "ws-1", BotID: "b1", PhoneNumberID: "pn-1"}, "919800000001", "hi"); !errors.Is(err, ErrBotAdminPaused) {
		t.Errorf("text = %v, want ErrBotAdminPaused", err)
	}
	if err := e.p.ManualReplyMedia(ctx, SendFrom{WorkspaceID: "ws-1", BotID: "b1", PhoneNumberID: "pn-1"}, "919800000001", MediaKindImage, "https://x/a.jpg", "", 1, "image/jpeg", ""); !errors.Is(err, ErrBotAdminPaused) {
		t.Errorf("media = %v, want ErrBotAdminPaused", err)
	}
	e.assertNothingSent(t, "admin paused")

	e.p.registry.byBotID["b1"].AdminPaused = false
	e.convos.paused[pauseKey("b1", "919800000001")] = true
	if err := e.p.ManualReply(ctx, SendFrom{WorkspaceID: "ws-1", BotID: "b1", PhoneNumberID: "pn-1"}, "919800000001", "hi"); err != nil {
		t.Fatalf("reply on an AI-paused chat = %v", err)
	}
	if len(e.graph.calls) != 1 {
		t.Errorf("meta calls = %d, want 1", len(e.graph.calls))
	}
}

// A request whose workspace disagrees with the registry's sends nothing and
// meters neither workspace; a registry bot with no workspace defers to the request.
func TestStaffSendWorkspaceMismatch(t *testing.T) {
	e := newTplEnv(t, liveAllowance)
	ctx := context.Background()
	from := SendFrom{WorkspaceID: "ws-2", BotID: "b1", PhoneNumberID: "pn-1"}
	if err := e.p.ManualReply(ctx, from, "919800000001", "hi"); !errors.Is(err, ErrSendWorkspaceMismatch) {
		t.Errorf("text = %v, want ErrSendWorkspaceMismatch", err)
	}
	if err := e.p.ManualReplyMedia(ctx, from, "919800000001", MediaKindImage, "https://x/a.jpg", "", 1, "image/jpeg", ""); !errors.Is(err, ErrSendWorkspaceMismatch) {
		t.Errorf("media = %v, want ErrSendWorkspaceMismatch", err)
	}
	if err := e.p.SendConsentAsk(ctx, from, "919800000001", "Shop"); !errors.Is(err, ErrSendWorkspaceMismatch) {
		t.Errorf("consent ask = %v, want ErrSendWorkspaceMismatch", err)
	}
	if len(e.graph.calls) != 0 {
		t.Fatalf("meta calls = %d, want 0", len(e.graph.calls))
	}
	e.assertNothingSent(t, "workspace mismatch")

	e.p.registry.byBotID["b1"].WorkspaceID = ""
	if err := e.p.ManualReply(ctx, SendFrom{WorkspaceID: "ws-1", BotID: "b1", PhoneNumberID: "pn-1"}, "919800000001", "hi"); err != nil {
		t.Fatalf("registry bot without workspace = %v, want sent", err)
	}
	if len(e.graph.calls) != 1 {
		t.Errorf("meta calls = %d, want 1", len(e.graph.calls))
	}
}

// An opt-out of the other mode does not block this mode's send.
func TestManualTemplateOptOutIsPerMode(t *testing.T) {
	e := newTplEnv(t, liveAllowance)
	e.optOut.out["ws-1||919800000001"] = true // Products STOP
	tpl := approvedTpl()
	if _, err := e.send(&tpl, "919800000001", "a", "b"); err != nil {
		t.Fatalf("Pets send blocked by a Products STOP: %v", err)
	}
}

func TestManualTemplateMarketingLimit(t *testing.T) {
	e := newTplEnv(t, liveAllowance)
	e.graph.errBody = `{"error":{"message":"(#131049) This message was not delivered to maintain healthy ecosystem engagement.","code":131049}}`
	tpl := approvedTpl()
	_, err := e.send(&tpl, "919800000001", "a", "b")
	if !errors.Is(err, ErrMarketingLimit) {
		t.Fatalf("err = %v, want ErrMarketingLimit", err)
	}
	if e.quota.recorded != 0 || e.convos.handled != 0 || len(e.convos.outbound) != 0 {
		t.Errorf("a refused send was counted/recorded: quota=%d handled=%d", e.quota.recorded, e.convos.handled)
	}
	e.graph.errBody = `{"error":{"message":"boom","code":131000}}`
	if _, err := e.send(&tpl, "919800000001", "a", "b"); err == nil || errors.Is(err, ErrMarketingLimit) {
		t.Errorf("other Meta error = %v, want a plain error", err)
	}
}

// Metering on and the caller gave no workspace: a staff reply is refused, never
// sent past the plan gate.
func TestManualReplyUnknownWorkspaceFailsClosed(t *testing.T) {
	e := newTplEnv(t, liveAllowance)
	delete(e.p.registry.byBotID, "b1") // a loaded bot with a workspace refuses earlier, as a mismatch
	if err := e.p.ManualReply(context.Background(), SendFrom{BotID: "b1", PhoneNumberID: "pn-1"}, "919800000001", "hi"); !errors.Is(err, ErrNoWorkspace) {
		t.Fatalf("err = %v, want ErrNoWorkspace", err)
	}
	e.assertNothingSent(t, "unknown workspace")
}
