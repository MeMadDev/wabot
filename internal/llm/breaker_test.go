package llm

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// Real Gemini 429 bodies: the ordinary per-minute rate limit mentions "quota"
// and "billing details" but must stay retryable (KindQuota, soft); only depleted
// prepaid credits are billing.
const (
	geminiRateLimit429 = `{
  "error": {
    "code": 429,
    "message": "You exceeded your current quota, please check your plan and billing details. For more information on this error, head to: https://ai.google.dev/gemini-api/docs/rate-limits. To monitor your current usage, head to: https://ai.dev/usage?tab=rate-limit. \n* Quota exceeded for metric: generativelanguage.googleapis.com/generate_content_free_tier_requests, limit: 10, model: gemini-2.5-flash\nPlease retry in 41.373291054s.",
    "status": "RESOURCE_EXHAUSTED",
    "details": [
      {"@type": "type.googleapis.com/google.rpc.QuotaFailure", "violations": [{"quotaMetric": "generativelanguage.googleapis.com/generate_content_free_tier_requests", "quotaId": "GenerateRequestsPerMinutePerProjectPerModel-FreeTier", "quotaDimensions": {"location": "global", "model": "gemini-2.5-flash"}, "quotaValue": "10"}]},
      {"@type": "type.googleapis.com/google.rpc.Help", "links": [{"description": "Learn more about Gemini API quotas", "url": "https://ai.google.dev/gemini-api/docs/rate-limits"}]},
      {"@type": "type.googleapis.com/google.rpc.RetryInfo", "retryDelay": "41s"}
    ]
  }
}`
	geminiCreditsDepleted429 = `{
  "error": {
    "code": 429,
    "message": "Your prepayment credits are depleted. Please go to AI Studio at https://ai.studio/projects to manage your project and billing.",
    "status": "RESOURCE_EXHAUSTED"
  }
}`
)

func TestGeminiReal429Bodies(t *testing.T) {
	fastRetries(t)
	srv, calls := bodyServer(t, 429, geminiRateLimit429)
	_, _, err := newTestGemini(srv.URL).GenerateJSON(context.Background(), "s", nil, "hi")
	checkKind(t, err, KindQuota)
	if pe, _ := AsProviderError(err); pe.Kind.Hard() {
		t.Fatal("rate-limit 429 must not be hard (it would open the breaker)")
	}
	if calls.Load() != 3 {
		t.Errorf("rate-limit calls = %d, want 3 (retried)", calls.Load())
	}

	srv2, calls2 := bodyServer(t, 429, geminiCreditsDepleted429)
	_, _, err = newTestGemini(srv2.URL).GenerateJSON(context.Background(), "s", nil, "hi")
	checkKind(t, err, KindBilling)
	if calls2.Load() != 1 {
		t.Errorf("credits calls = %d, want 1 (not retried)", calls2.Load())
	}
}

// OpenAI's real exhausted-credits body: the message reads like a rate limit, the
// code says insufficient_quota. A real rate limit stays KindQuota.
func TestOpenAIReal429Bodies(t *testing.T) {
	fastRetries(t)
	srv, calls := bodyServer(t, 429, `{"error":{"message":"You exceeded your current quota, please check your plan and billing details. For more information on this error, read the docs: https://platform.openai.com/docs/guides/error-codes/api-errors.","type":"insufficient_quota","param":null,"code":"insufficient_quota"}}`)
	o := NewOpenAI("k", "gpt-4o-mini")
	o.url = srv.URL
	_, _, err := o.Generate(context.Background(), "s", nil, "hi")
	checkKind(t, err, KindBilling)
	if calls.Load() != 1 {
		t.Errorf("billing calls = %d, want 1", calls.Load())
	}

	srv2, calls2 := bodyServer(t, 429, `{"error":{"message":"Rate limit reached for gpt-4o-mini in organization org-x on requests per min (RPM): Limit 3, Used 3, Requested 1. Please try again in 20s.","type":"requests","param":null,"code":"rate_limit_exceeded"}}`)
	o.url = srv2.URL
	_, _, err = o.Generate(context.Background(), "s", nil, "hi")
	checkKind(t, err, KindQuota)
	if calls2.Load() != 3 {
		t.Errorf("rate-limit calls = %d, want 3", calls2.Load())
	}
}

func openBreaker(t *testing.T) (*clock, *fakeProvider, Provider) {
	t.Helper()
	c := &clock{t: time.Unix(1_800_000_000, 0)}
	h := NewHealth(nil)
	h.now = c.now
	inner := &fakeProvider{err: &ProviderError{Kind: KindBilling, Status: 402, Provider: "gemini", Message: "credits depleted"}}
	p := NewGuarded(inner, h, "m")
	_, _, _ = p.GenerateJSON(context.Background(), "s", nil, "hi") // opens
	c.t = c.t.Add(breakerCooldown + time.Second)                   // next call is the half-open probe
	return c, inner, p
}

// In half-open, any answer that is not a new hard ProviderError proves the
// provider is reachable: the breaker closes and the stale hard error is dropped.
func TestBreakerHalfOpenClosesOnNonHardOutcomes(t *testing.T) {
	outcomes := map[string]error{
		"success":           nil,
		"safety no content": errors.New("gemini returned no content (status 200)"),
		"decode error":      errors.New("decode gemini response (status 200): bad"),
		"request 400":       errors.New("gemini error (status 400): Invalid JSON payload"),
		"caller cancel":     context.Canceled,
		"soft quota":        &ProviderError{Kind: KindQuota, Status: 429, Provider: "gemini", Message: "rate"},
	}
	for name, probe := range outcomes {
		t.Run(name, func(t *testing.T) {
			_, inner, p := openBreaker(t)
			inner.err = probe
			_, _, _ = p.GenerateJSON(context.Background(), "s", nil, "hi")
			inner.err = nil
			// Still inside what would be the next cooldown: must reach inner.
			if _, _, err := p.GenerateJSON(context.Background(), "s", nil, "hi"); err != nil {
				t.Fatalf("err = %v, want breaker closed", err)
			}
			if inner.calls != 3 {
				t.Fatalf("inner calls = %d, want 3", inner.calls)
			}
		})
	}
}

// A new hard error in half-open keeps the breaker open, and the short-circuited
// error is marked so ai_call_logs doesn't count it as a fresh failure.
func TestBreakerHalfOpenStaysOpenOnHardError(t *testing.T) {
	_, inner, p := openBreaker(t)
	_, _, _ = p.GenerateJSON(context.Background(), "s", nil, "hi") // probe fails hard again
	_, _, err := p.GenerateJSON(context.Background(), "s", nil, "hi")
	checkKind(t, err, KindBilling)
	if inner.calls != 2 {
		t.Fatalf("inner calls = %d, want 2 (still open)", inner.calls)
	}
	if !strings.HasPrefix(err.Error(), circuitOpenPrefix) {
		t.Fatalf("short-circuited error %q should start with %q", err, circuitOpenPrefix)
	}
}
