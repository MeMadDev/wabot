package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// AI bot generation (scrape + large LLM call) is capped per workspace so an open
// signup can't be used to run up the LLM bill. The cap is checked before the body
// is read, so these requests never reach the scraper.
func TestGenerateBotRateLimitedPerWorkspace(t *testing.T) {
	s := &Server{log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	call := func(ws string) int {
		r := httptest.NewRequest(http.MethodPost, "/api/bots/generate", strings.NewReader(""))
		r = r.WithContext(context.WithValue(r.Context(), ctxKeyWorkspace, ws))
		w := httptest.NewRecorder()
		s.generateBot(w, r)
		return w.Code
	}
	for i := 0; i < 8; i++ {
		if code := call("ws-gen-rl"); code != http.StatusBadRequest {
			t.Fatalf("call %d: code %d, want 400 (allowed, empty body)", i+1, code)
		}
	}
	if code := call("ws-gen-rl"); code != http.StatusTooManyRequests {
		t.Fatalf("9th call: code %d, want 429", code)
	}
	if code := call("ws-gen-other"); code != http.StatusBadRequest {
		t.Fatalf("another workspace must not share the cap: code %d", code)
	}
}
