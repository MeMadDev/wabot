package llm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const geminiOK = `{"candidates":[{"content":{"parts":[{"text":"hello"}]}}],"usageMetadata":{"totalTokenCount":7}}`

// fastRetries shrinks the backoff so tests run in milliseconds.
func fastRetries(t *testing.T) {
	t.Helper()
	old := retryDelays
	retryDelays = []time.Duration{time.Millisecond, time.Millisecond}
	t.Cleanup(func() { retryDelays = old })
}

// scripted serves the given statuses in order (the last one repeats), counting calls.
func scripted(t *testing.T, statuses []int, okBody string, header http.Header) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i := int(calls.Add(1)) - 1
		if i >= len(statuses) {
			i = len(statuses) - 1
		}
		for k, v := range header {
			w.Header()[k] = v
		}
		code := statuses[i]
		w.WriteHeader(code)
		if code == http.StatusOK {
			_, _ = w.Write([]byte(okBody))
		} else {
			_, _ = w.Write([]byte(`{"error":{"message":"status ` + http.StatusText(code) + `"}}`))
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

func newTestGemini(url string) *Gemini {
	g := NewGemini("k", "gemini-2.5-flash")
	g.baseURL = url
	return g
}

func TestGeminiRetriesTransientThenSucceeds(t *testing.T) {
	fastRetries(t)
	for _, code := range []int{429, 500, 502, 503, 504} {
		srv, calls := scripted(t, []int{code, http.StatusOK}, geminiOK, nil)
		text, tokens, err := newTestGemini(srv.URL).Generate(context.Background(), "sys", nil, "hi")
		if err != nil {
			t.Fatalf("status %d: unexpected error %v", code, err)
		}
		if text != "hello" || tokens != 7 {
			t.Fatalf("status %d: got %q/%d", code, text, tokens)
		}
		if got := calls.Load(); got != 2 {
			t.Fatalf("status %d: %d calls, want 2 (one retry)", code, got)
		}
	}
}

func TestGeminiDoesNotRetryPermanentErrors(t *testing.T) {
	fastRetries(t)
	for _, code := range []int{400, 401, 403, 404} {
		srv, calls := scripted(t, []int{code}, geminiOK, nil)
		_, _, err := newTestGemini(srv.URL).Generate(context.Background(), "sys", nil, "hi")
		if err == nil {
			t.Fatalf("status %d: expected an error", code)
		}
		if got := calls.Load(); got != 1 {
			t.Fatalf("status %d: %d calls, want 1 (no retry)", code, got)
		}
	}
}

func TestGeminiGivesUpAfterThreeAttempts(t *testing.T) {
	fastRetries(t)
	srv, calls := scripted(t, []int{503}, geminiOK, nil)
	_, _, err := newTestGemini(srv.URL).Generate(context.Background(), "sys", nil, "hi")
	if err == nil || !strings.Contains(err.Error(), "503") {
		t.Fatalf("want a 503 error after exhausting retries, got %v", err)
	}
	if got := calls.Load(); got != 3 {
		t.Fatalf("%d calls, want 3", got)
	}
}

func TestRetryHonoursRetryAfter(t *testing.T) {
	fastRetries(t)
	srv, calls := scripted(t, []int{429, http.StatusOK}, geminiOK, http.Header{"Retry-After": {"1"}})
	start := time.Now()
	if _, _, err := newTestGemini(srv.URL).Generate(context.Background(), "sys", nil, "hi"); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed < 900*time.Millisecond {
		t.Fatalf("retried after %v; Retry-After: 1 should hold it ~1s", elapsed)
	}
	if calls.Load() != 2 {
		t.Fatalf("%d calls, want 2", calls.Load())
	}
}

// When the next wait won't fit in the caller's deadline (the 45s inbound budget),
// return the last result immediately rather than sleeping into a timeout.
func TestRetryStopsWhenDeadlineTooShort(t *testing.T) {
	old := retryDelays
	retryDelays = []time.Duration{2 * time.Second, 2 * time.Second}
	t.Cleanup(func() { retryDelays = old })
	srv, calls := scripted(t, []int{503}, geminiOK, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, _, err := newTestGemini(srv.URL).Generate(ctx, "sys", nil, "hi")
	if err == nil {
		t.Fatal("expected an error")
	}
	if time.Since(start) > 250*time.Millisecond {
		t.Fatalf("waited %v despite a deadline too short for the backoff", time.Since(start))
	}
	if calls.Load() != 1 {
		t.Fatalf("%d calls, want 1", calls.Load())
	}
}

func TestOpenAIRetriesTransientThenSucceeds(t *testing.T) {
	fastRetries(t)
	const ok = `{"choices":[{"message":{"role":"assistant","content":"hi there"}}],"usage":{"total_tokens":9}}`
	srv, calls := scripted(t, []int{429, http.StatusOK}, ok, nil)
	o := NewOpenAI("k", "gpt-4o-mini")
	o.url = srv.URL
	text, tokens, err := o.Generate(context.Background(), "sys", nil, "hi")
	if err != nil || text != "hi there" || tokens != 9 {
		t.Fatalf("got %q/%d/%v", text, tokens, err)
	}
	if calls.Load() != 2 {
		t.Fatalf("%d calls, want 2", calls.Load())
	}
}

func TestParseRetryAfter(t *testing.T) {
	cases := map[string]time.Duration{
		"":                              0,
		"0":                             0,
		"-3":                            0,
		"2":                             2 * time.Second,
		"120":                           maxRetryAfter,
		"Wed, 21 Oct 2026 07:28:00 GMT": 0,
	}
	for in, want := range cases {
		if got := parseRetryAfter(in); got != want {
			t.Errorf("parseRetryAfter(%q) = %v, want %v", in, got, want)
		}
	}
}
