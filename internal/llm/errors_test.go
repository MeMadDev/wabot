package llm

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// bodyServer always answers status + body, counting calls.
func bodyServer(t *testing.T, status int, body string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

func TestGeminiClassifiesProviderErrors(t *testing.T) {
	fastRetries(t)
	cases := []struct {
		name      string
		status    int
		msg       string
		kind      ErrorKind
		wantCalls int32
	}{
		{"402 credits", 402, "Your prepayment credits are depleted.", KindBilling, 1},
		{"429 credits (Gemini's real shape)", 429, "Your prepayment credits are depleted. Please go to AI Studio.", KindBilling, 1},
		{"401", 401, "unauthenticated", KindAuth, 1},
		{"403", 403, "permission denied", KindAuth, 1},
		{"400 bad key", 400, "API key not valid. Please pass a valid API key.", KindAuth, 1},
		{"404 model", 404, "models/gemini-9 is not found", KindModelNotFound, 1},
		{"429 rate limit after retries", 429, "Resource has been exhausted (e.g. check quota).", KindQuota, 3},
		{"503 after retries", 503, "The model is overloaded.", KindServer, 3},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv, calls := bodyServer(t, tc.status, `{"error":{"code":`+http.StatusText(tc.status)+`,"message":"`+tc.msg+`"}}`)
			// the code field above is deliberately non-numeric → exercises the
			// non-JSON branch too; repeat with valid JSON below.
			_, _, err := newTestGemini(srv.URL).GenerateJSON(context.Background(), "s", nil, "hi")
			checkKind(t, err, tc.kind)
			srv2, calls2 := bodyServer(t, tc.status, `{"error":{"message":"`+tc.msg+`"}}`)
			_, _, err = newTestGemini(srv2.URL).GenerateJSON(context.Background(), "s", nil, "hi")
			checkKind(t, err, tc.kind)
			if calls.Load() != tc.wantCalls || calls2.Load() != tc.wantCalls {
				t.Errorf("calls = %d/%d, want %d (402/401/403/404/credits must not retry)", calls.Load(), calls2.Load(), tc.wantCalls)
			}
		})
	}
}

func checkKind(t *testing.T, err error, want ErrorKind) {
	t.Helper()
	if !errors.Is(err, ErrProviderUnavailable) {
		t.Fatalf("err = %v, want ErrProviderUnavailable", err)
	}
	pe, _ := AsProviderError(err)
	if pe.Kind != want {
		t.Fatalf("kind = %q, want %q (%v)", pe.Kind, want, err)
	}
}

// A request-specific 400 is NOT "the provider is down".
func TestBadRequestIsNotUnavailable(t *testing.T) {
	srv, _ := bodyServer(t, 400, `{"error":{"message":"Invalid JSON payload"}}`)
	_, _, err := newTestGemini(srv.URL).GenerateJSON(context.Background(), "s", nil, "hi")
	if err == nil || errors.Is(err, ErrProviderUnavailable) {
		t.Fatalf("err = %v, want a plain error", err)
	}
}

func TestOpenAIClassifiesBilling(t *testing.T) {
	srv, calls := bodyServer(t, 429, `{"error":{"message":"You exceeded your current quota, please check your plan and billing details.","type":"insufficient_quota"}}`)
	o := NewOpenAI("k", "gpt-4o-mini")
	o.url = srv.URL
	_, _, err := o.Generate(context.Background(), "s", nil, "hi")
	checkKind(t, err, KindBilling)
	if calls.Load() != 1 {
		t.Errorf("calls = %d, want 1", calls.Load())
	}
}

func TestTimeoutIsUnavailableButCancelIsNot(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body) // lets the server notice the client hanging up
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, _, err := newTestGemini(srv.URL).GenerateJSON(ctx, "s", nil, "hi")
	checkKind(t, err, KindTimeout)

	ctx2, cancel2 := context.WithCancel(context.Background())
	go func() { time.Sleep(30 * time.Millisecond); cancel2() }()
	_, _, err = newTestGemini(srv.URL).GenerateJSON(ctx2, "s", nil, "hi")
	if err == nil || errors.Is(err, ErrProviderUnavailable) {
		t.Fatalf("caller cancel: err = %v, want plain error", err)
	}
}

// fakeProvider returns err (or "ok") and counts calls.
type fakeProvider struct {
	err   error
	calls int
}

func (f *fakeProvider) Generate(ctx context.Context, s string, h []Message, u string) (string, int, error) {
	return f.GenerateJSON(ctx, s, h, u)
}
func (f *fakeProvider) GenerateJSON(context.Context, string, []Message, string) (string, int, error) {
	f.calls++
	if f.err != nil {
		return "", 0, f.err
	}
	return "ok", 1, nil
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func TestBreakerFailsFastThenProbes(t *testing.T) {
	c := &clock{t: time.Unix(1_800_000_000, 0)}
	var logs bytes.Buffer
	h := NewHealth(slog.New(slog.NewTextHandler(&logs, nil)))
	h.now = c.now
	inner := &fakeProvider{err: &ProviderError{Kind: KindBilling, Status: 402, Provider: "gemini", Message: "credits depleted"}}
	p := NewGuarded(inner, h, "gemini-2.5-flash")

	for i := 0; i < 5; i++ {
		_, _, err := p.GenerateJSON(context.Background(), "s", nil, "hi")
		checkKind(t, err, KindBilling)
	}
	if inner.calls != 1 {
		t.Fatalf("inner calls = %d, want 1 (breaker open after a hard failure)", inner.calls)
	}
	if n := strings.Count(logs.String(), "AI PROVIDER UNAVAILABLE"); n != 1 {
		t.Fatalf("alert logged %d times, want 1 (deduped)", n)
	}
	s := h.Snapshot()
	if !s.Unavailable || s.FailuresLast15m != 5 || s.LastErrorKind != "billing" || s.LastSuccess != nil {
		t.Fatalf("snapshot = %+v", s)
	}

	// After the cooldown one call probes; the provider is back → healthy.
	c.t = c.t.Add(breakerCooldown + time.Second)
	inner.err = nil
	if _, _, err := p.GenerateJSON(context.Background(), "s", nil, "hi"); err != nil {
		t.Fatal(err)
	}
	if inner.calls != 2 {
		t.Fatalf("inner calls = %d, want 2", inner.calls)
	}
	if s := h.Snapshot(); s.Unavailable || s.LastSuccess == nil {
		t.Fatalf("after recovery snapshot = %+v", s)
	}

	// The failure window ages out; a new outage alerts again after 5 min.
	c.t = c.t.Add(healthWindow + time.Minute)
	if s := h.Snapshot(); s.FailuresLast15m != 0 {
		t.Fatalf("failures after window = %d", s.FailuresLast15m)
	}
	inner.err = &ProviderError{Kind: KindAuth, Status: 401, Provider: "gemini", Message: "bad key"}
	_, _, _ = p.GenerateJSON(context.Background(), "s", nil, "hi")
	if n := strings.Count(logs.String(), "AI PROVIDER UNAVAILABLE"); n != 2 {
		t.Fatalf("alert logged %d times, want 2", n)
	}
}

// Soft failures (quota/server) are tracked but never open the breaker.
func TestBreakerStaysClosedOnSoftFailures(t *testing.T) {
	h := NewHealth(nil)
	inner := &fakeProvider{err: &ProviderError{Kind: KindQuota, Status: 429, Provider: "gemini", Message: "rate"}}
	p := NewGuarded(inner, h, "m")
	for i := 0; i < 3; i++ {
		_, _, _ = p.GenerateJSON(context.Background(), "s", nil, "hi")
	}
	if inner.calls != 3 {
		t.Fatalf("inner calls = %d, want 3", inner.calls)
	}
	// Plain (request-specific) errors are not counted as outages.
	inner.err = errors.New("bad request")
	_, _, _ = p.GenerateJSON(context.Background(), "s", nil, "hi")
	if s := h.Snapshot(); s.FailuresLast15m != 3 {
		t.Fatalf("failures = %d, want 3", s.FailuresLast15m)
	}
}

func TestGuardedKeepsVision(t *testing.T) {
	g := NewGemini("k", "gemini-2.5-flash")
	if _, ok := NewGuarded(g, NewHealth(nil), "m").(VisionProvider); !ok {
		t.Fatal("guarded Gemini lost VisionProvider")
	}
}
