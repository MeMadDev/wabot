package httpapi

// End-to-end tests for the Phase 1 core path, fully offline:
//
//	Meta POST /webhook (signed) → signature check → ACK → inbound task →
//	bot.Processor (real reply engine, fake LLM) → whatsapp.Client → Graph API
//
// The Graph API is intercepted at http.DefaultTransport (the WhatsApp client's
// http.Client has no Transport of its own), so no production seam is needed.

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/llm"
	"github.com/memaddev/wabot/internal/store"
	"github.com/memaddev/wabot/internal/whatsapp"
)

const (
	e2eVerifyToken = "verify-me"
	e2eAppSecret   = "app-secret"
	e2ePhoneID     = "PNID-E2E"
	e2eCustomer    = "919876543210"
	e2eReply       = "Namaste! Our kurtas start at ₹799."
)

// graphSend is one message the bot tried to send through the Cloud API.
type graphSend struct {
	PhoneNumberID string
	To            string
	Type          string
	Text          string
}

// fakeGraph records Cloud API /messages calls and answers like Meta does.
type fakeGraph struct {
	mu    sync.Mutex
	sends []graphSend
	next  http.RoundTripper
}

func (g *fakeGraph) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host != "graph.facebook.com" {
		return g.next.RoundTrip(r)
	}
	body, _ := io.ReadAll(r.Body)
	var p struct {
		To   string `json:"to"`
		Type string `json:"type"`
		Text struct {
			Body string `json:"body"`
		} `json:"text"`
	}
	_ = json.Unmarshal(body, &p)
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/") // v21.0/<pnid>/messages
	pnid := ""
	if len(parts) >= 2 {
		pnid = parts[1]
	}
	g.mu.Lock()
	g.sends = append(g.sends, graphSend{PhoneNumberID: pnid, To: p.To, Type: p.Type, Text: p.Text.Body})
	n := len(g.sends)
	g.mu.Unlock()
	resp := `{"messages":[{"id":"wamid.out` + string(rune('0'+n%10)) + `"}]}`
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": {"application/json"}},
		Body:       io.NopCloser(strings.NewReader(resp)),
		Request:    r,
	}, nil
}

func (g *fakeGraph) all() []graphSend {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]graphSend(nil), g.sends...)
}

// replyLLM answers every turn with one text message; the first `panics` calls
// panic instead, to prove a crashing reply can't take the server down.
type replyLLM struct {
	calls  atomic.Int32
	panics int32
}

func (r *replyLLM) answer() (string, int, error) {
	if n := r.calls.Add(1); n <= r.panics {
		panic("simulated bug in the reply path")
	}
	return `{"messages":[{"type":"text","body":"` + e2eReply + `"}]}`, 42, nil
}

func (r *replyLLM) Generate(context.Context, string, []llm.Message, string) (string, int, error) {
	return r.answer()
}

func (r *replyLLM) GenerateJSON(context.Context, string, []llm.Message, string) (string, int, error) {
	return r.answer()
}

type e2eHarness struct {
	srv    *Server
	router http.Handler
	graph  *fakeGraph
	llm    *replyLLM
}

func newE2E(t *testing.T, provider *replyLLM, bots ...bot.BotConfig) *e2eHarness {
	t.Helper()
	graph := &fakeGraph{next: http.DefaultTransport}
	old := http.DefaultTransport
	http.DefaultTransport = graph
	t.Cleanup(func() { http.DefaultTransport = old })

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	fs := bot.NewFileStore(t.TempDir())
	for _, b := range bots {
		if _, err := fs.Save(b); err != nil {
			t.Fatalf("save bot: %v", err)
		}
	}
	reg, err := bot.LoadRegistry(fs)
	if err != nil {
		t.Fatalf("load registry: %v", err)
	}
	// File-mode wiring, exactly as cmd/server does without DATABASE_URL.
	proc := bot.NewProcessor(reg, provider, whatsapp.NewClient("global-token"),
		store.NewConversationStore(20), nil, nil, nil, nil, log)
	s := NewServer(e2eVerifyToken, e2eAppSecret, proc, fs, reg, nil, nil, nil, "", nil, "", "", "", nil, log)
	return &e2eHarness{srv: s, router: s.Router(), graph: graph, llm: provider}
}

func liveBot() bot.BotConfig {
	return bot.BotConfig{ID: "kurta-house", Name: "Kurta House", PhoneNumberID: e2ePhoneID,
		SystemPrompt: "You are the assistant for Kurta House, a clothing shop. Kurtas start at ₹799."}
}

func inboundBody(phoneID, from, msgID, text string) []byte {
	return []byte(`{"object":"whatsapp_business_account","entry":[{"id":"1","changes":[{"field":"messages","value":{
	  "metadata":{"phone_number_id":"` + phoneID + `"},
	  "contacts":[{"wa_id":"` + from + `","profile":{"name":"Asha"}}],
	  "messages":[{"from":"` + from + `","id":"` + msgID + `","type":"text","text":{"body":"` + text + `"}}]}}]}]}`)
}

func sign(body []byte) string {
	m := hmac.New(sha256.New, []byte(e2eAppSecret))
	m.Write(body)
	return "sha256=" + hex.EncodeToString(m.Sum(nil))
}

func (h *e2eHarness) post(t *testing.T, body []byte, signature string) int {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/webhook", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if signature != "" {
		req.Header.Set("X-Hub-Signature-256", signature)
	}
	rec := httptest.NewRecorder()
	h.router.ServeHTTP(rec, req)
	return rec.Code
}

// drain waits for every inbound task the webhook spawned — the same call a
// graceful shutdown makes.
func (h *e2eHarness) drain(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := h.srv.Drain(ctx); err != nil {
		t.Fatalf("drain: %v", err)
	}
}

func TestWebhookVerifyHandshake(t *testing.T) {
	h := newE2E(t, &replyLLM{})
	cases := []struct {
		name, query string
		wantCode    int
		wantBody    string
	}{
		{"correct token echoes challenge", "hub.mode=subscribe&hub.verify_token=" + e2eVerifyToken + "&hub.challenge=12345", 200, "12345"},
		{"wrong token rejected", "hub.mode=subscribe&hub.verify_token=nope&hub.challenge=12345", 403, ""},
		{"wrong mode rejected", "hub.mode=unsubscribe&hub.verify_token=" + e2eVerifyToken + "&hub.challenge=1", 403, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/webhook?"+c.query, nil))
			if rec.Code != c.wantCode {
				t.Fatalf("code = %d, want %d", rec.Code, c.wantCode)
			}
			if c.wantBody != "" && rec.Body.String() != c.wantBody {
				t.Fatalf("body = %q, want %q", rec.Body.String(), c.wantBody)
			}
		})
	}
}

// The core promise of Phase 1: a customer messages the business and gets the
// bot's reply, from the business's own number, to the customer's number.
func TestWebhookInboundGetsReply(t *testing.T) {
	h := newE2E(t, &replyLLM{}, liveBot())
	body := inboundBody(e2ePhoneID, e2eCustomer, "wamid.in1", "price of kurta?")
	if code := h.post(t, body, sign(body)); code != http.StatusOK {
		t.Fatalf("webhook code = %d, want 200", code)
	}
	h.drain(t)

	sends := h.graph.all()
	if len(sends) != 1 {
		t.Fatalf("want exactly 1 send, got %d: %+v", len(sends), sends)
	}
	s := sends[0]
	if s.PhoneNumberID != e2ePhoneID || s.To != e2eCustomer || s.Type != "text" || s.Text != e2eReply {
		t.Fatalf("unexpected send %+v", s)
	}
}

// Forged or unsigned webhooks must be rejected before any processing — otherwise
// anyone could make the bot message arbitrary numbers at our expense.
func TestWebhookRejectsBadSignature(t *testing.T) {
	h := newE2E(t, &replyLLM{}, liveBot())
	body := inboundBody(e2ePhoneID, e2eCustomer, "wamid.forged", "hi")
	for name, sig := range map[string]string{
		"missing":       "",
		"wrong secret":  "sha256=" + strings.Repeat("ab", 32),
		"tampered body": sign([]byte("something else")),
	} {
		if code := h.post(t, body, sig); code != http.StatusUnauthorized {
			t.Errorf("%s signature: code = %d, want 401", name, code)
		}
	}
	h.drain(t)
	if n := len(h.graph.all()); n != 0 {
		t.Fatalf("forged webhooks caused %d sends", n)
	}
	if n := h.llm.calls.Load(); n != 0 {
		t.Fatalf("forged webhooks reached the LLM %d times", n)
	}
}

// Meta retries a webhook it thinks failed (e.g. during a cold start). The
// customer must get one reply, not two, and we must not pay for a second LLM call.
func TestWebhookDedupsMetaRetry(t *testing.T) {
	h := newE2E(t, &replyLLM{}, liveBot())
	body := inboundBody(e2ePhoneID, e2eCustomer, "wamid.retry", "hi")
	for i := 0; i < 3; i++ {
		if code := h.post(t, body, sign(body)); code != http.StatusOK {
			t.Fatalf("attempt %d: code = %d", i, code)
		}
		h.drain(t)
	}
	if n := len(h.graph.all()); n != 1 {
		t.Fatalf("a retried webhook produced %d replies, want 1", n)
	}
	if n := h.llm.calls.Load(); n != 1 {
		t.Fatalf("a retried webhook made %d LLM calls, want 1", n)
	}
}

// A number that isn't bound to any bot (another tenant's leftover webhook, a
// misconfigured WABA) is ACKed and ignored — never answered by some other bot.
func TestWebhookUnknownNumberIgnored(t *testing.T) {
	h := newE2E(t, &replyLLM{}, liveBot())
	body := inboundBody("PNID-NOT-OURS", e2eCustomer, "wamid.stranger", "hi")
	if code := h.post(t, body, sign(body)); code != http.StatusOK {
		t.Fatalf("code = %d, want 200 (ACK so Meta stops retrying)", code)
	}
	h.drain(t)
	if n := len(h.graph.all()); n != 0 {
		t.Fatalf("unbound number got %d replies", n)
	}
}

// A disabled bot stays silent (the owner switched it off).
func TestWebhookDisabledBotSilent(t *testing.T) {
	b := liveBot()
	b.Disabled = true
	h := newE2E(t, &replyLLM{}, b)
	body := inboundBody(e2ePhoneID, e2eCustomer, "wamid.off", "hi")
	h.post(t, body, sign(body))
	h.drain(t)
	if n := len(h.graph.all()); n != 0 {
		t.Fatalf("disabled bot sent %d messages", n)
	}
}

// Two businesses on the platform: each customer's message is answered only by
// the bot that owns the receiving number (tenant isolation on the send path).
func TestWebhookRoutesByReceivingNumber(t *testing.T) {
	other := bot.BotConfig{ID: "glow-salon", Name: "Glow Salon", PhoneNumberID: "PNID-SALON", SystemPrompt: "salon"}
	h := newE2E(t, &replyLLM{}, liveBot(), other)
	b1 := inboundBody(e2ePhoneID, "911111111111", "wamid.a", "hi")
	b2 := inboundBody("PNID-SALON", "912222222222", "wamid.b", "hi")
	h.post(t, b1, sign(b1))
	h.post(t, b2, sign(b2))
	h.drain(t)
	got := map[string]string{}
	for _, s := range h.graph.all() {
		got[s.To] = s.PhoneNumberID
	}
	if got["911111111111"] != e2ePhoneID || got["912222222222"] != "PNID-SALON" || len(got) != 2 {
		t.Fatalf("replies sent from the wrong number: %v", got)
	}
}

// Regression for the Phase 1 crash bug: a panic while handling one message used
// to kill the whole process (every tenant's bot down until Render restarted it).
// Now it is logged, and the very next message is still answered.
func TestWebhookSurvivesPanicInReplyPath(t *testing.T) {
	h := newE2E(t, &replyLLM{panics: 1}, liveBot())
	first := inboundBody(e2ePhoneID, e2eCustomer, "wamid.boom", "first")
	if code := h.post(t, first, sign(first)); code != http.StatusOK {
		t.Fatalf("code = %d", code)
	}
	h.drain(t) // the test binary is still alive here == the server would be too

	second := inboundBody(e2ePhoneID, e2eCustomer, "wamid.after", "second")
	h.post(t, second, sign(second))
	h.drain(t)
	sends := h.graph.all()
	if len(sends) != 1 || sends[0].Text != e2eReply {
		t.Fatalf("after a panic the next message should be answered once; sends = %+v", sends)
	}
}

// A burst of customers (e.g. right after a broadcast) is processed with bounded
// concurrency and every one of them still gets a reply.
func TestWebhookBurstAllAnsweredWithCap(t *testing.T) {
	h := newE2E(t, &replyLLM{}, liveBot())
	h.srv.SetInboundConcurrency(4) // before first use, as cmd/server does
	const n = 40
	for i := 0; i < n; i++ {
		from := "9190000000" + string(rune('0'+i/10)) + string(rune('0'+i%10))
		body := inboundBody(e2ePhoneID, from, "wamid.burst"+from, "hi")
		if code := h.post(t, body, sign(body)); code != http.StatusOK {
			t.Fatalf("msg %d: code %d", i, code)
		}
	}
	h.drain(t)
	seen := map[string]bool{}
	for _, s := range h.graph.all() {
		seen[s.To] = true
	}
	if len(seen) != n {
		t.Fatalf("%d of %d customers answered", len(seen), n)
	}
}

// Delivery/read status callbacks are ACKed and never trigger a reply.
func TestWebhookStatusCallbackNoReply(t *testing.T) {
	h := newE2E(t, &replyLLM{}, liveBot())
	body := []byte(`{"object":"whatsapp_business_account","entry":[{"id":"1","changes":[{"field":"messages","value":{
	  "metadata":{"phone_number_id":"` + e2ePhoneID + `"},
	  "statuses":[{"id":"wamid.out1","status":"read","timestamp":"1","recipient_id":"` + e2eCustomer + `"}]}}]}]}`)
	if code := h.post(t, body, sign(body)); code != http.StatusOK {
		t.Fatalf("code = %d", code)
	}
	h.drain(t)
	if n := len(h.graph.all()); n != 0 {
		t.Fatalf("a status callback triggered %d sends", n)
	}
	if n := h.llm.calls.Load(); n != 0 {
		t.Fatalf("a status callback reached the LLM %d times", n)
	}
}
