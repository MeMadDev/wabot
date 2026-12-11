package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/products"
)

// metaBlocker fails every Graph API call and counts it, so the test proves the
// entitlement gate fires BEFORE we touch Meta (no code exchange, no number
// registration with our WABA for a workspace that isn't live).
type metaBlocker struct {
	calls atomic.Int32
	next  http.RoundTripper
}

func (m *metaBlocker) RoundTrip(r *http.Request) (*http.Response, error) {
	if strings.HasSuffix(r.URL.Host, "facebook.com") {
		m.calls.Add(1)
		return nil, errors.New("meta disabled in test")
	}
	return m.next.RoundTrip(r)
}

// Phase 1 activation is an admin grant of the `whatsapp` entitlement. Before this
// gate, Embedded Signup saved the number straight to the bot (bypassing saveBot's
// gate), so ANY new signup could go live on the platform System-User token.
//
//	DATABASE_URL=... go test -run TestEmbeddedSignupRequiresWhatsAppEntitlement ./internal/httpapi/ -v
func TestEmbeddedSignupRequiresWhatsAppEntitlement(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL to run the embedded-signup entitlement test")
	}
	ctx := context.Background()
	pg, err := bot.NewPostgresStore(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pg.Close()
	if err := pg.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	// A brand-new owner = a brand-new workspace with no entitlements (the state of
	// every fresh signup). The test DB is disposable; never run this against prod.
	owner := make([]byte, 16)
	_, _ = rand.Read(owner)
	owner[6], owner[8] = owner[6]&0x0f|0x40, owner[8]&0x3f|0x80
	w, err := pg.GetOrCreateWorkspace(fmt.Sprintf("%x-%x-%x-%x-%x", owner[0:4], owner[4:6], owner[6:8], owner[8:10], owner[10:]))
	if err != nil {
		t.Fatal(err)
	}
	ws := w.ID
	defer pg.RemoveEntitlement(ws, products.WhatsApp)

	if err := bot.SetEncryptionKey(strings.Repeat("ab", 32)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = bot.SetEncryptionKey("") })

	blocker := &metaBlocker{next: http.DefaultTransport}
	old := http.DefaultTransport
	http.DefaultTransport = blocker
	t.Cleanup(func() { http.DefaultTransport = old })

	s := &Server{store: pg, appSecret: "sec", metaAppID: "app", metaConfigID: "cfg",
		log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	withWS := func(r *http.Request) *http.Request {
		return r.WithContext(context.WithValue(r.Context(), ctxKeyWorkspace, ws))
	}
	connect := func() int {
		r := withWS(httptest.NewRequest(http.MethodPost, "/api/whatsapp/embedded-signup",
			strings.NewReader(`{"code":"c","waba_id":"w","phone_number_id":"p"}`)))
		rec := httptest.NewRecorder()
		s.embeddedSignup(rec, r)
		return rec.Code
	}
	entitledFlag := func() bool {
		rec := httptest.NewRecorder()
		s.embeddedSignupConfig(rec, withWS(httptest.NewRequest(http.MethodGet, "/x", nil)))
		var out struct {
			Entitled bool `json:"entitled"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return out.Entitled
	}

	// Not live yet: rejected with 402 and Meta never contacted.
	if code := connect(); code != http.StatusPaymentRequired {
		t.Fatalf("un-entitled connect: code %d, want 402", code)
	}
	if n := blocker.calls.Load(); n != 0 {
		t.Fatalf("Meta was called %d times for an un-entitled workspace", n)
	}
	if entitledFlag() {
		t.Fatal("config reported entitled=true before any grant")
	}

	// Admin grants go-live → the gate lets the request through to Meta.
	if err := pg.SetEntitlement(ws, products.Entitlement{SKU: products.WhatsApp, State: products.StateActive}); err != nil {
		t.Fatal(err)
	}
	if code := connect(); code == http.StatusPaymentRequired {
		t.Fatal("entitled workspace still got 402")
	}
	if blocker.calls.Load() == 0 {
		t.Fatal("entitled connect never reached the Meta exchange")
	}
	if !entitledFlag() {
		t.Fatal("config reported entitled=false after the grant")
	}

	// A bot id that is not this workspace's fails fast: 404, Meta never contacted.
	before := blocker.calls.Load()
	r := withWS(httptest.NewRequest(http.MethodPost, "/api/whatsapp/embedded-signup",
		strings.NewReader(`{"code":"c","waba_id":"w","phone_number_id":"p","bot_id":"no-such-bot"}`)))
	rec := httptest.NewRecorder()
	s.embeddedSignup(rec, r)
	if rec.Code != http.StatusNotFound || blocker.calls.Load() != before {
		t.Fatalf("unknown bot_id = %d with %d Meta calls, want 404 and none", rec.Code, blocker.calls.Load()-before)
	}
}
