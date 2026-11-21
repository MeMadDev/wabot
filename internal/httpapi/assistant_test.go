package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/llm"
	"github.com/memaddev/wabot/internal/products"
)

// assistantLLM returns canned outputs and records every user message it was sent.
type assistantLLM struct {
	mu    sync.Mutex
	outs  []string
	users []string
}

func (s *assistantLLM) Generate(ctx context.Context, sys string, h []llm.Message, u string) (string, int, error) {
	return s.GenerateJSON(ctx, sys, h, u)
}
func (s *assistantLLM) GenerateJSON(_ context.Context, _ string, _ []llm.Message, u string) (string, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.users = append(s.users, u)
	if len(s.outs) == 0 {
		return `{"reply":"ok"}`, 1, nil
	}
	o := s.outs[0]
	s.outs = s.outs[1:]
	return o, 5, nil
}

func assistantCall(t *testing.T, s *Server, wsID string, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, _ := json.Marshal(body)
	r := httptest.NewRequest(http.MethodPost, "/api/assistant/chat", bytes.NewReader(raw))
	r = r.WithContext(context.WithValue(r.Context(), ctxKeyWorkspace, wsID))
	w := httptest.NewRecorder()
	s.assistantChat(w, r)
	return w
}

// Meera reads only the signed-in workspace: the tool result for workspace A never
// contains workspace B's bot, and customer phones reach the model masked.
func TestAssistantReadsOnlyOwnWorkspace(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL (local test Postgres) to run")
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
	a, _ := pg.GetOrCreateWorkspace(randomTestUUID(t))
	b, _ := pg.GetOrCreateWorkspace(randomTestUUID(t))
	ba, err := pg.SaveInWorkspace(bot.BotConfig{ID: "itest-alpha-" + a.ID[:8], Name: "Alpha Salon Bot", SystemPrompt: "x"}, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pg.SaveInWorkspace(bot.BotConfig{ID: "itest-beta-" + b.ID[:8], Name: "Beta Secret Bot", SystemPrompt: "y"}, b.ID); err != nil {
		t.Fatal(err)
	}
	pg.RecordInbound(ba.ID, "919876543210", "price of facial?", "wamid.itest."+a.ID, "whatsapp", "")
	_ = pg.SetEntitlement(a.ID, products.Entitlement{SKU: products.WhatsApp, State: products.StateActive})

	m := &assistantLLM{outs: []string{
		`{"tool":"setup_status"}`,
		`{"tool":"conversations_summary"}`,
		`{"reply":"Aapka number connect nahi hai.","links":[{"label":"Connect","href":"/bots/{bot}/settings"},{"label":"x","href":"https://evil.example"}]}`,
	}}
	s := &Server{store: pg, provider: m, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	w := assistantCall(t, s, a.ID, map[string]any{"message": "mera bot reply kyun nahi kar raha?", "page": "/"})
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	var out struct {
		Text  string
		Links []struct{ Label, Href string }
	}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	if out.Text == "" || len(out.Links) != 1 || out.Links[0].Href != "/bots/"+ba.ID+"/settings" {
		t.Fatalf("reply = %+v", out)
	}
	seen := strings.Join(m.users, "\n")
	if !strings.Contains(seen, "Alpha Salon Bot") {
		t.Fatal("setup_status must describe workspace A's bot")
	}
	if strings.Contains(seen, "Beta Secret Bot") {
		t.Fatal("workspace B's data leaked into A's assistant")
	}
	if strings.Contains(seen, "919876543210") || !strings.Contains(seen, "3210") {
		t.Fatal("customer phone must reach the model masked (last 4 only)")
	}
	if !strings.Contains(seen, `"whatsapp_connected":false`) {
		t.Fatalf("setup status should say the number isn't connected: %s", seen)
	}

	// Input caps.
	if w := assistantCall(t, s, a.ID, map[string]any{"message": strings.Repeat("a", 1001)}); w.Code != http.StatusBadRequest {
		t.Fatalf("oversized: %d", w.Code)
	}
	if w := assistantCall(t, s, a.ID, map[string]any{"message": "  "}); w.Code != http.StatusBadRequest {
		t.Fatalf("empty: %d", w.Code)
	}
}

func TestMaskPhoneAndCleanPage(t *testing.T) {
	if got := maskPhone("+91 98765 43210"); got != "•••• 3210" {
		t.Fatalf("maskPhone = %q", got)
	}
	if maskPhone("web:abc") != "customer" {
		t.Fatal("short ids must not leak")
	}
	for in, want := range map[string]string{"/billing": "/billing", "https://x.com": "/", "/a?b=1": "/", "": "/"} {
		if got := cleanPage(in); got != want {
			t.Errorf("cleanPage(%q) = %q, want %q", in, got, want)
		}
	}
}
