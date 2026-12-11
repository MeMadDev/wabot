package main

// End-to-end tests for the owner-push hook over the real webhook router:
//
//	POST /webhook (signed) → bot.Processor → notifyingConvos / botStoppedAlerter
//	→ notify.Notifier worker → notifications row + push attempt
//
// DB-gated (DATABASE_URL = your own database in ss-testpg). The Graph API is
// intercepted at http.DefaultTransport. The push sender is the real
// webpush.Sender: the test device has an allowlisted endpoint but malformed
// keys, so the attempt fails inside the sender before any network call and is
// recorded on the device (fail_count, disabled_at) and the row ('failed').

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/config"
	"github.com/memaddev/wabot/internal/httpapi"
	"github.com/memaddev/wabot/internal/llm"
	"github.com/memaddev/wabot/internal/notify"
	"github.com/memaddev/wabot/internal/whatsapp"
)

const (
	nAppSecret = "app-secret"
	orderReply = `{"messages":[{"type":"text","body":"Noted, 2 kurtas in M."},` +
		`{"type":"notify","kind":"order","intent":"high","note":"2 kurtas size M"}]}`
)

// orderLLM answers every turn with a reply plus an order notify signal.
type orderLLM struct{}

func (orderLLM) Generate(context.Context, string, []llm.Message, string) (string, int, error) {
	return orderReply, 10, nil
}
func (orderLLM) GenerateJSON(context.Context, string, []llm.Message, string) (string, int, error) {
	return orderReply, 10, nil
}

// graphCounter answers Cloud API sends like Meta and counts them.
type graphCounter struct {
	mu   sync.Mutex
	to   []string
	next http.RoundTripper
}

func (g *graphCounter) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host != "graph.facebook.com" {
		return g.next.RoundTrip(r)
	}
	g.mu.Lock()
	g.to = append(g.to, r.URL.Path)
	g.mu.Unlock()
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}},
		Body: io.NopCloser(strings.NewReader(`{"messages":[{"id":"wamid.out"}]}`)), Request: r}, nil
}

func (g *graphCounter) sends() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.to)
}

// slowStore makes every push take `delay` (the sender's device lookup sleeps).
type slowStore struct {
	*notify.PGStore
	delay time.Duration
}

func (s slowStore) LiveSubscriptions(ctx context.Context, user string) ([]notify.Subscription, error) {
	time.Sleep(s.delay)
	return s.PGStore.LiveSubscriptions(ctx, user)
}

type harness struct {
	pg       *bot.PostgresStore
	st       *notify.PGStore
	n        *notify.Notifier
	proc     *bot.Processor
	router   http.Handler
	srv      *httpapi.Server
	graph    *graphCounter
	ws, user string
	botID    string
	pnid     string
	cfg      bot.BotConfig
}

type harnessOpts struct {
	gated     bool          // meter WhatsApp sends (workspace is not live)
	slowPush  time.Duration // make each push take this long
	noWorker  bool          // do not start the notifier worker
	withAlert bool          // wire the bot-stopped alerter
}

func vapidKeys(t *testing.T) (pub, priv string) {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := k.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	pt, err := k.PublicKey.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(pt), base64.RawURLEncoding.EncodeToString(raw)
}

func uuid4(t *testing.T) string {
	t.Helper()
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func newHarness(t *testing.T, o harnessOpts) *harness {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set: DB-gated notify e2e NOT RUN")
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	pg, err := bot.NewPostgresStore(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pg.Close)
	if err := pg.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	h := &harness{pg: pg, user: uuid4(t)}
	w, err := pg.GetOrCreateWorkspace(h.user)
	if err != nil {
		t.Fatal(err)
	}
	h.ws = w.ID
	t.Cleanup(func() {
		_, _ = pg.Pool().Exec(context.Background(), `delete from workspaces where id = $1::uuid`, h.ws)
	})
	h.botID, h.pnid = "notify-e2e-"+h.user[:8], "PNID-"+h.user[:8]
	h.cfg, err = pg.SaveInWorkspace(bot.BotConfig{ID: h.botID, Name: "Kurta House", PhoneNumberID: h.pnid,
		SystemPrompt: "You are the assistant for Kurta House."}, h.ws)
	if err != nil {
		t.Fatalf("save bot: %v", err)
	}
	reg, err := bot.LoadRegistry(pg)
	if err != nil {
		t.Fatal(err)
	}

	h.graph = &graphCounter{next: http.DefaultTransport}
	old := http.DefaultTransport
	http.DefaultTransport = h.graph
	t.Cleanup(func() { http.DefaultTransport = old })

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	h.st = notify.NewPGStore(pg.Pool())
	var store notify.Store = h.st
	if o.slowPush > 0 {
		store = slowStore{PGStore: h.st, delay: o.slowPush}
	}
	pub, priv := vapidKeys(t)
	h.n, err = notify.New(notify.Config{Enabled: true, VAPIDPublicKey: pub, VAPIDPrivateKey: priv,
		VAPIDSubject: "mailto:test@example.com"}, store, notifyResolver{reg: reg, pg: pg}, log)
	if err != nil || h.n == nil {
		t.Fatalf("notifier: %v", err)
	}
	// Quiet hours off, so the result does not depend on the time of day.
	off := notify.DefaultSettings()
	off.QuietEnabled, off.UserID, off.WorkspaceID = false, h.user, h.ws
	if err := h.st.PutSettings(ctx, off); err != nil {
		t.Fatal(err)
	}
	// A device on an allowlisted host with unusable keys (registration refuses
	// such keys now, so the row is written directly): no network is touched.
	if _, err := pg.Pool().Exec(ctx, `insert into push_subscriptions (workspace_id, user_id, channel, endpoint, p256dh, auth)
		values ($1::uuid, $2::uuid, 'webpush', $3, 'bad', 'bad')`, h.ws, h.user, "https://fcm.googleapis.com/fcm/send/e2e-"+h.user); err != nil {
		t.Fatal(err)
	}

	convos := notifyingConvos{PostgresStore: pg, n: h.n, log: log}
	h.proc = bot.NewProcessor(reg, orderLLM{}, whatsapp.NewClient("global-token"), convos, pg, pg, pg, pg, log)
	if o.gated {
		h.proc.SetSendQuota(pg)
	}
	if o.withAlert {
		h.proc.SetAlerter(botStoppedAlerter{n: h.n, log: log})
	}
	h.srv = httpapi.NewServer("verify", nAppSecret, h.proc, pg, reg, nil, nil, nil, "", nil, "", "", "", nil, log)
	h.srv.SetNotifications(h.n, h.st)
	h.router = h.srv.Router()
	if !o.noWorker {
		startNotifier(ctx, h.n, log)
	}
	return h
}

func (h *harness) inbound(t *testing.T, from, msgID, text string) {
	t.Helper()
	body := []byte(`{"object":"whatsapp_business_account","entry":[{"id":"1","changes":[{"field":"messages","value":{
	  "metadata":{"phone_number_id":"` + h.pnid + `"},
	  "contacts":[{"wa_id":"` + from + `","profile":{"name":"Asha"}}],
	  "messages":[{"from":"` + from + `","id":"` + msgID + `","type":"text","text":{"body":"` + text + `"}}]}}]}]}`)
	m := hmac.New(sha256.New, []byte(nAppSecret))
	m.Write(body)
	req := httptest.NewRequest(http.MethodPost, "/webhook", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(m.Sum(nil)))
	rec := httptest.NewRecorder()
	h.router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("webhook code %d", rec.Code)
	}
}

func (h *harness) drain(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := h.srv.Drain(ctx); err != nil {
		t.Fatalf("drain: %v", err)
	}
}

type row struct{ event, title, reason string }

func (h *harness) rows(t *testing.T) []row {
	t.Helper()
	rs, err := h.pg.Pool().Query(context.Background(), `select event, title, coalesce(suppressed_reason,'')
		from notifications where workspace_id = $1::uuid order by created_at`, h.ws)
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	var out []row
	for rs.Next() {
		var r row
		if err := rs.Scan(&r.event, &r.title, &r.reason); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

// waitRows polls until cond holds on the workspace's rows (the worker is async).
func (h *harness) waitRows(t *testing.T, within time.Duration, cond func([]row) bool) []row {
	t.Helper()
	deadline := time.Now().Add(within)
	for {
		rs := h.rows(t)
		if cond(rs) || time.Now().After(deadline) {
			return rs
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func count(rs []row, event string) int {
	n := 0
	for _, r := range rs {
		if r.event == event {
			n++
		}
	}
	return n
}

func (h *harness) device(t *testing.T) (fails int, disabled bool) {
	t.Helper()
	err := h.pg.Pool().QueryRow(context.Background(), `select fail_count, disabled_at is not null
		from push_subscriptions where workspace_id = $1::uuid`, h.ws).Scan(&fails, &disabled)
	if err != nil {
		t.Fatal(err)
	}
	return fails, disabled
}

// S2b-1: an inbound the model flags as an order → the customer still gets the
// reply, exactly one notifications row (event order, customer named), and one
// push attempt to the owner's device.
func TestNotifyOrderEndToEnd(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	h.inbound(t, "919800000001", "wamid.order1-"+h.user, "2 kurtas in M please")
	h.drain(t)
	if n := h.graph.sends(); n != 1 {
		t.Fatalf("customer replies = %d, want 1", n)
	}
	rs := h.waitRows(t, 5*time.Second, func(rs []row) bool { return len(rs) > 0 && rs[0].reason != "" })
	if len(rs) != 1 || rs[0].event != notify.EventOrder {
		t.Fatalf("rows = %+v, want exactly one order row", rs)
	}
	if rs[0].title != "New order from Asha" {
		t.Errorf("title = %q", rs[0].title)
	}
	if rs[0].reason != notify.ReasonFailed {
		t.Errorf("reason = %q, want failed (the push was attempted and the device refused it)", rs[0].reason)
	}
	if fails, disabled := h.device(t); fails != 1 || !disabled {
		t.Errorf("device fail_count=%d disabled=%v, want one attempt that disabled it", fails, disabled)
	}
	t.Logf("e2e: replies=%d rows=%+v", h.graph.sends(), rs)
}

// S2b-2: a push that takes 5 s, or a full queue, never delays or fails the reply.
func TestNotifySlowPushNeverDelaysReply(t *testing.T) {
	h := newHarness(t, harnessOpts{slowPush: 5 * time.Second})
	start := time.Now()
	h.inbound(t, "919800000002", "wamid.slow1-"+h.user, "2 kurtas")
	h.inbound(t, "919800000003", "wamid.slow2-"+h.user, "3 kurtas")
	h.drain(t)
	took := time.Since(start)
	if h.graph.sends() != 2 {
		t.Fatalf("replies = %d, want 2", h.graph.sends())
	}
	if took > 2*time.Second {
		t.Fatalf("replies took %v with a 5 s push: the reply path waited on push", took)
	}
	rs := h.waitRows(t, 15*time.Second, func(rs []row) bool { return count(rs, notify.EventOrder) == 2 })
	if count(rs, notify.EventOrder) != 2 {
		t.Fatalf("worker lost events: %+v", rs)
	}
	t.Logf("2 replies in %v while each push took 5 s; rows=%d", took, len(rs))
}

func TestNotifyFullQueueNeverBlocksReply(t *testing.T) {
	h := newHarness(t, harnessOpts{noWorker: true})
	filler := notify.Event{BotID: h.botID, WaID: "919800000009", Kind: "enquiry", Source: notify.SourceWhatsApp}
	filled := 0
	for h.n.Enqueue(filler) {
		if filled++; filled > 10000 {
			t.Fatal("queue never filled")
		}
	}
	start := time.Now()
	h.inbound(t, "919800000004", "wamid.full-"+h.user, "2 kurtas")
	h.drain(t)
	took := time.Since(start)
	if h.graph.sends() != 1 {
		t.Fatalf("replies = %d, want 1", h.graph.sends())
	}
	if took > 2*time.Second {
		t.Fatalf("reply took %v with a full queue", took)
	}
	t.Logf("queue full after %d events; reply in %v", filled, took)
}

// S2b-5: bot_stopped fires at most once per IST day per workspace, however many
// customers write while the plan is not live; no customer gets a reply.
func TestNotifyBotStoppedOncePerDay(t *testing.T) {
	h := newHarness(t, harnessOpts{gated: true, withAlert: true})
	for i := 0; i < 3; i++ {
		h.inbound(t, fmt.Sprintf("91980000002%d", i), fmt.Sprintf("wamid.gate%d-%s", i, h.user), "hi")
	}
	h.drain(t)
	if n := h.graph.sends(); n != 0 {
		t.Fatalf("a not-live workspace sent %d replies", n)
	}
	rs := h.waitRows(t, 5*time.Second, func(rs []row) bool { return count(rs, notify.EventWaiting) == 3 })
	time.Sleep(300 * time.Millisecond) // let any late duplicate land
	rs = h.rows(t)
	if got := count(rs, notify.EventBotStopped); got != 1 {
		t.Fatalf("bot_stopped rows = %d, want 1: %+v", got, rs)
	}
	if got := count(rs, notify.EventWaiting); got != 3 {
		t.Fatalf("waiting rows = %d, want 3 (each customer is waiting): %+v", got, rs)
	}
	t.Logf("rows: %+v", rs)
}

// S2b-6: the owner's test chat never notifies, even when the model flags an order.
func TestNotifyOwnerTestChatSilent(t *testing.T) {
	h := newHarness(t, harnessOpts{})
	ctx := context.Background()
	if _, err := h.proc.TestReplyFor(ctx, h.cfg, nil, "2 kurtas please", false); err != nil {
		t.Fatal(err)
	}
	if _, err := h.proc.TestReply(ctx, h.botID, nil, "2 kurtas please", false); err != nil {
		t.Fatal(err)
	}
	// A real order afterwards: the FIFO worker has handled anything the test
	// chat could have queued once this row exists.
	h.inbound(t, "919800000005", "wamid.after-test-"+h.user, "2 kurtas")
	h.drain(t)
	rs := h.waitRows(t, 5*time.Second, func(rs []row) bool { return len(rs) > 0 })
	if len(rs) != 1 || rs[0].event != notify.EventOrder {
		t.Fatalf("rows = %+v, want only the real customer's order", rs)
	}
}

// Default on: dormant (INFO) until the VAPID keys are set; NOTIFY_ENABLED=off
// is the kill switch; keys that are set but invalid are one ERROR line that
// never carries the values.
func TestBuildNotifierDefaults(t *testing.T) {
	pub, priv := vapidKeys(t)
	for _, c := range []struct {
		name  string
		cfg   config.Config
		on    bool
		level string
	}{
		{"keys unset", config.Config{NotifyEnabled: true}, false, "INFO"},
		{"kill switch", config.Config{NotifyEnabled: false, VAPIDPublicKey: pub, VAPIDPrivateKey: priv, VAPIDSubject: "mailto:a@example.com"}, false, "INFO"},
		{"invalid", config.Config{NotifyEnabled: true, VAPIDPublicKey: pub, VAPIDPrivateKey: "SECRET-PRIVATE-VALUE", VAPIDSubject: "mailto:a@example.com"}, false, "ERROR"},
		{"partial", config.Config{NotifyEnabled: true, VAPIDPublicKey: pub}, false, "ERROR"},
		{"configured", config.Config{NotifyEnabled: true, VAPIDPublicKey: pub, VAPIDPrivateKey: priv, VAPIDSubject: "mailto:a@example.com"}, true, "INFO"},
	} {
		var buf bytes.Buffer
		n := buildNotifier(c.cfg, nil, nil, slog.New(slog.NewTextHandler(&buf, nil)))
		out := buf.String()
		if (n != nil) != c.on || !strings.Contains(out, "level="+c.level) || strings.Count(out, "\n") != 1 {
			t.Errorf("%s: on=%v log=%q", c.name, n != nil, out)
		}
		if strings.Contains(out, "SECRET-PRIVATE-VALUE") || strings.Contains(out, priv) {
			t.Errorf("%s: key value logged: %q", c.name, out)
		}
	}
	for k, v := range map[string]string{"WHATSAPP_VERIFY_TOKEN": "v", "WHATSAPP_GRAPH_TOKEN": "g",
		"WHATSAPP_APP_SECRET": "s", "LLM_PROVIDER": "gemini", "GEMINI_API_KEY": "k",
		"SUPABASE_URL": "https://ref.supabase.co", "AUTH_DISABLED": "", "RENDER": ""} {
		t.Setenv(k, v)
	}
	for env, want := range map[string]bool{"": true, "on": true, " OFF ": false, "off": false} {
		t.Setenv("NOTIFY_ENABLED", env)
		cfg, err := config.Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.NotifyEnabled != want {
			t.Errorf("NOTIFY_ENABLED=%q: enabled=%v, want %v", env, cfg.NotifyEnabled, want)
		}
	}
}
