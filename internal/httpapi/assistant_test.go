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
	"github.com/memaddev/wabot/internal/knowledge"
	"github.com/memaddev/wabot/internal/llm"
	"github.com/memaddev/wabot/internal/products"
)

// assistantLLM returns canned outputs and records every user message it was sent.
type assistantLLM struct {
	mu      sync.Mutex
	outs    []string
	users   []string
	systems []string
}

func (s *assistantLLM) Generate(ctx context.Context, sys string, h []llm.Message, u string) (string, int, error) {
	return s.GenerateJSON(ctx, sys, h, u)
}
func (s *assistantLLM) GenerateJSON(_ context.Context, sys string, _ []llm.Message, u string) (string, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.users = append(s.users, u)
	s.systems = append(s.systems, sys)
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

// The pet knowledge and pet links reach Meera only for a pet-mode workspace.
func TestAssistantPetShopFromWorkspace(t *testing.T) {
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
	pet, _ := pg.GetOrCreateWorkspace(randomTestUUID(t))
	plain, _ := pg.GetOrCreateWorkspace(randomTestUUID(t))
	if err := pg.SetWorkspaceVertical(ctx, pet.ID, bot.VerticalPetShop); err != nil {
		t.Fatal(err)
	}
	const reply = `{"reply":"ok","links":[{"label":"Counter bill","href":"/pet/bill"}]}`
	for _, c := range []struct {
		ws  string
		pet bool
	}{{pet.ID, true}, {plain.ID, false}} {
		m := &assistantLLM{outs: []string{reply}}
		s := &Server{store: pg, provider: m, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
		w := assistantCall(t, s, c.ws, map[string]any{"message": "how do I make a bill?"})
		if w.Code != http.StatusOK {
			t.Fatalf("status %d: %s", w.Code, w.Body)
		}
		if got := strings.Contains(m.systems[0], "## Pet shop (SmartSeller Pets)"); got != c.pet {
			t.Errorf("pet=%v: pet knowledge in prompt = %v", c.pet, got)
		}
		if got := strings.Contains(w.Body.String(), `"/pet/bill"`); got != c.pet {
			t.Errorf("pet=%v: /pet/bill link kept = %v", c.pet, got)
		}
	}
}

// Meera's teach tool reads the same checklist as the Teach page, from the
// BOT's mode: a Pets bot gets the pet-shop list even when its name suggests
// another type; a Products bot in a workspace now showing Pets stays generic.
func TestAssistantTeachToolUsesVerticalChecklist(t *testing.T) {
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
	ws, _ := pg.GetOrCreateWorkspace(randomTestUUID(t))
	if err := pg.SetWorkspaceVertical(ctx, ws.ID, bot.VerticalPetShop); err != nil {
		t.Fatal(err)
	}
	s := &Server{store: pg, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	for _, c := range []struct {
		vertical, id string
		pet          bool
	}{{bot.VerticalPetShop, "itest-teach-p-", true}, {bot.VerticalNone, "itest-teach-g-", false}} {
		b, err := pg.SaveInWorkspace(bot.BotConfig{ID: c.id + ws.ID[:8], Name: "Sharma General Store", SystemPrompt: "x", Vertical: c.vertical}, ws.ID)
		if err != nil {
			t.Fatal(err)
		}
		out, err := s.toolUnanswered(ws.ID, c.vertical)
		if err != nil {
			t.Fatal(err)
		}
		want := s.checklistFor(ws.ID, b, nil)
		got := out.(map[string]any)["business_type"]
		if (want.Industry == knowledge.IndustryPetShop) != c.pet || got != want.Label {
			t.Fatalf("%q bot: teach tool business_type = %v, Teach page = %s (%s); want pet=%v in both", c.vertical, got, want.Label, want.Industry, c.pet)
		}
	}
}
