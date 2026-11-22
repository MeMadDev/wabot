package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/llm"
)

// creditsGoneLLM behaves like Gemini with depleted prepaid credits: a fast
// rejection (~200 ms) with the classified error.
type creditsGoneLLM struct{ calls int }

func (c *creditsGoneLLM) Generate(ctx context.Context, s string, h []llm.Message, u string) (string, int, error) {
	return c.GenerateJSON(ctx, s, h, u)
}
func (c *creditsGoneLLM) GenerateJSON(context.Context, string, []llm.Message, string) (string, int, error) {
	c.calls++
	time.Sleep(200 * time.Millisecond)
	return "", 0, &llm.ProviderError{Kind: llm.KindBilling, Status: 402, Provider: "gemini", Message: "Your prepayment credits are depleted."}
}

func aiDownServer(t *testing.T) (*Server, *llm.Health, *creditsGoneLLM) {
	t.Helper()
	fs := bot.NewFileStore(t.TempDir())
	if _, err := fs.SaveInWorkspace(bot.BotConfig{ID: "b1", Name: "Bot", SystemPrompt: "x"}, "ws-ai"); err != nil {
		t.Fatalf("seed: %v", err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	health := llm.NewHealth(log)
	inner := &creditsGoneLLM{}
	p := llm.NewGuarded(inner, health, "gemini-2.5-flash")
	s := &Server{store: fs, provider: p, processor: bot.NewProcessor(nil, p, nil, nil, nil, nil, nil, nil, log), log: log}
	s.SetAIHealth(health, nil)
	return s, health, inner
}

// Test chat tells the owner the AI is down (503 + code) instead of showing the
// customer holding reply as if it were their bot's answer.
func TestTestChat_AIUnavailable_503(t *testing.T) {
	s, _, _ := aiDownServer(t)
	w := httptest.NewRecorder()
	s.testMessage(w, reqWithParams("POST", map[string]string{"id": "b1"}, "ws-ai", `{"text":"hi, price?"}`))

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503 (body %s)", w.Code, w.Body)
	}
	var body struct{ Error, Code string }
	_ = json.NewDecoder(w.Body).Decode(&body)
	if body.Code != codeAIUnavailable || body.Error == "" {
		t.Fatalf("body = %+v", body)
	}
}

// Meera answers "temporarily unavailable" within a few seconds, and repeated
// questions during the outage short-circuit (no provider round trip).
func TestAssistant_AIUnavailable_FailsFast(t *testing.T) {
	s, _, inner := aiDownServer(t)
	for i := 0; i < 3; i++ {
		start := time.Now()
		w := assistantCall(t, s, "ws-ai", map[string]any{"message": "why isn't my bot replying?"})
		if el := time.Since(start); el > 5*time.Second {
			t.Fatalf("call %d took %v, want < 5s", i, el)
		}
		var body struct {
			Text  string
			Code  string
			Links []struct{ Label, Href string }
		}
		_ = json.NewDecoder(w.Body).Decode(&body)
		if w.Code != http.StatusOK || body.Code != codeAIUnavailable || len(body.Links) != 1 || body.Links[0].Href != "/help" {
			t.Fatalf("call %d: status %d body %+v", i, w.Code, body)
		}
	}
	if inner.calls != 1 {
		t.Fatalf("provider calls = %d, want 1 (breaker short-circuits the rest)", inner.calls)
	}
}

func TestAdminAIHealth(t *testing.T) {
	s, _, _ := aiDownServer(t)
	get := func() map[string]any {
		w := httptest.NewRecorder()
		s.adminAIHealth(w, httptest.NewRequest("GET", "/api/admin/ai-health", nil))
		var m map[string]any
		_ = json.NewDecoder(w.Body).Decode(&m)
		return m
	}
	if m := get(); m["tracked"] != true || m["unavailable"] != false || m["failures_last_15m"] != float64(0) {
		t.Fatalf("healthy = %+v", m)
	}
	_, _, _ = s.provider.GenerateJSON(context.Background(), "s", nil, "hi")
	m := get()
	if m["unavailable"] != true || m["failures_last_15m"] != float64(1) || m["last_error_kind"] != "billing" ||
		m["last_error_model"] != "gemini-2.5-flash" || m["last_success"] != nil {
		t.Fatalf("down = %+v", m)
	}

	// A failing secondary (website/Brain) model is reported under "other" and
	// never flips the reply-provider banner.
	other := llm.NewHealth(nil)
	reply := llm.NewHealth(nil)
	s.SetAIHealth(reply, other)
	_, _, _ = llm.NewGuarded(&creditsGoneLLM{}, other, "gemini-2.5-pro").GenerateJSON(context.Background(), "s", nil, "hi")
	m = get()
	o, _ := m["other"].(map[string]any)
	if m["unavailable"] != false || o == nil || o["unavailable"] != true || o["last_error_model"] != "gemini-2.5-pro" {
		t.Fatalf("secondary down = %+v", m)
	}

	var untracked Server
	w := httptest.NewRecorder()
	untracked.adminAIHealth(w, httptest.NewRequest("GET", "/", nil))
	if w.Body.String() != "{\"tracked\":false}\n" {
		t.Fatalf("untracked = %q", w.Body)
	}
}
