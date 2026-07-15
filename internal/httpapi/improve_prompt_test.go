package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/llm"
)

// stubProvider is a non-nil llm.Provider so the handler passes its provider guard.
// The 400 empty-input guard returns BEFORE the provider is ever called.
type stubProvider struct{}

func (stubProvider) Generate(context.Context, string, []llm.Message, string) (string, int, error) {
	return "", 0, nil
}
func (stubProvider) GenerateJSON(context.Context, string, []llm.Message, string) (string, int, error) {
	return "", 0, nil
}

// jsonProvider returns a canned JSON payload from GenerateJSON, so the handler can
// be driven end-to-end without a live LLM.
type jsonProvider struct{ out string }

func (jsonProvider) Generate(context.Context, string, []llm.Message, string) (string, int, error) {
	return "", 0, nil
}
func (p jsonProvider) GenerateJSON(context.Context, string, []llm.Message, string) (string, int, error) {
	return p.out, 0, nil
}

func TestImprovePrompt_EmptyInput400(t *testing.T) {
	s := &Server{provider: stubProvider{}}
	cases := []struct {
		name string
		body string
	}{
		{"both empty", `{"draft_prompt":"","change_request":""}`},
		{"whitespace only", `{"draft_prompt":"   ","change_request":"  "}`},
		{"absent fields", `{}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/api/bots/improve-prompt", strings.NewReader(tc.body))
			r = r.WithContext(context.WithValue(r.Context(), ctxKeyWorkspace, "ws-test"))
			w := httptest.NewRecorder()
			s.improvePrompt(w, r)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("want 400 on empty input, got %d", w.Code)
			}
		})
	}
}

// TestImprovePrompt_ConfigModeSerializesEmptyArray guards the frozen "never JSON
// null" contract: in config mode the response must serialize suggested_templates
// as [] even though the model returned a template.
func TestImprovePrompt_ConfigModeSerializesEmptyArray(t *testing.T) {
	raw := `{"system_prompt":"Updated prompt with a refund policy.",` +
		`"templates":[{"name":"greeting","type":"text","response":"Hi","description":"greet"}],` +
		`"summary":["Added a refund policy"]}`
	s := &Server{provider: jsonProvider{out: raw}, log: slog.New(slog.NewTextHandler(io.Discard, nil))}

	r := httptest.NewRequest(http.MethodPost, "/api/bots/improve-prompt",
		strings.NewReader(`{"draft_prompt":"You are a bot.","change_request":"add a refund policy"}`))
	r = r.WithContext(context.WithValue(r.Context(), ctxKeyWorkspace, "ws-serialize"))
	w := httptest.NewRecorder()
	s.improvePrompt(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("want 200, got %d (%s)", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"suggested_templates":[]`) {
		t.Errorf("config mode must serialize an empty array, got: %s", w.Body.String())
	}
}
