package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/memaddev/wabot/internal/llm"
)

// promptRecorder records every system and user prompt the handler sends and
// fails the call, so a test sees exactly what reached the model.
type promptRecorder struct{ prompts []string }

func (p *promptRecorder) record(system, user string) (string, int, error) {
	p.prompts = append(p.prompts, system, user)
	return "", 0, errors.New("recorded")
}
func (p *promptRecorder) Generate(_ context.Context, system string, _ []llm.Message, user string) (string, int, error) {
	return p.record(system, user)
}
func (p *promptRecorder) GenerateJSON(_ context.Context, system string, _ []llm.Message, user string) (string, int, error) {
	return p.record(system, user)
}

// sent asserts the model got valid UTF-8 and every want substring.
func (p *promptRecorder) sent(t *testing.T, want ...string) {
	t.Helper()
	if len(p.prompts) == 0 {
		t.Fatal("no prompt reached the model")
	}
	all := strings.Join(p.prompts, "\n")
	if !utf8.ValidString(all) {
		t.Fatal("a prompt carries invalid UTF-8: a field was cut inside a character")
	}
	for _, w := range want {
		if !strings.Contains(all, w) {
			t.Errorf("prompt is missing the capped field prefix (%d bytes)", len(w))
		}
	}
}

// across puts a 3-byte character across a cap of n bytes, one byte in.
func across(fill string, n int) string { return strings.Repeat(fill, n-1) + "₹ और" }

func jsonBody(t *testing.T, v any) io.Reader {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return strings.NewReader(string(b))
}

func wsRequest(path string, body io.Reader) *http.Request {
	r := httptest.NewRequest(http.MethodPost, path, body)
	return r.WithContext(context.WithValue(r.Context(), ctxKeyWorkspace, "ws-utf8cut"))
}

func TestImprovePromptCapsFieldsOnCharacter(t *testing.T) {
	rec := &promptRecorder{}
	s := &Server{provider: rec, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	body := map[string]string{
		"business_name":  across("n", maxImproveName),
		"draft_prompt":   across("d", maxImproveDraft),
		"change_request": across("c", maxImproveChange),
	}
	s.improvePrompt(httptest.NewRecorder(), wsRequest("/api/bots/improve-prompt", jsonBody(t, body)))
	rec.sent(t, strings.Repeat("n", maxImproveName-1), strings.Repeat("d", maxImproveDraft-1), strings.Repeat("c", maxImproveChange-1))
}

func TestGenerateWebsiteCapsDescriptionOnCharacter(t *testing.T) {
	rec := &promptRecorder{}
	s := &Server{provider: rec, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	body := map[string]string{"business_name": "Neha Boutique", "description": across("w", maxWebsiteDescription)}
	s.generateWebsite(httptest.NewRecorder(), wsRequest("/api/website/generate", jsonBody(t, body)))
	rec.sent(t, strings.Repeat("w", maxWebsiteDescription-1))
}

func TestAdminLogsAskCapsQuestionOnCharacter(t *testing.T) {
	model := &askFakeLLM{sql: "select count(*) from request_logs"}
	s := newAskServer(&askFakeStore{}, model)
	q := across("q", maxLogsQuestionBytes)
	r := httptest.NewRequest(http.MethodPost, "/api/admin/logs/ask", jsonBody(t, map[string]string{"question": q}))
	r = r.WithContext(context.WithValue(r.Context(), ctxKeyOwner, "owner-utf8cut"))
	w := httptest.NewRecorder()
	s.adminLogsAsk(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", w.Code, w.Body)
	}
	if !utf8.ValidString(model.lastPrompt) {
		t.Fatal("answer prompt carries invalid UTF-8")
	}
	if !strings.Contains(model.lastPrompt, "Question: "+strings.Repeat("q", maxLogsQuestionBytes-1)+"\n") {
		t.Error("question not cut just before the split character")
	}
}
