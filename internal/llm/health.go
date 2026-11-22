package llm

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

const (
	// healthWindow is how far back the failure count looks (admin ai-health).
	healthWindow = 15 * time.Minute
	// alertEvery dedupes the ERROR-level "AI PROVIDER UNAVAILABLE" log.
	alertEvery = 5 * time.Minute
	// breakerCooldown is how long a hard failure (billing/auth/model) short-
	// circuits further calls to the same provider instance, so callers fail in
	// microseconds instead of each paying a network round trip; one call per
	// cooldown probes whether the provider is back.
	breakerCooldown = 30 * time.Second
	// maxTrackedFailures bounds the in-memory failure timestamps.
	maxTrackedFailures = 10000
)

// Health tracks AI call outcomes across every provider instance in the process
// (they share one API key/account). In-memory: cheap, no DB load; it resets on
// restart, which is fine — an outage that persists shows up again within one call.
type Health struct {
	log *slog.Logger
	now func() time.Time

	mu          sync.Mutex
	lastSuccess time.Time
	lastFailure time.Time
	lastKind    ErrorKind
	lastMsg     string
	lastModel   string
	failures    []time.Time
	lastAlert   time.Time
}

// NewHealth builds a tracker; log receives the deduped outage alert (nil = silent).
func NewHealth(log *slog.Logger) *Health {
	return &Health{log: log, now: time.Now}
}

// HealthSnapshot is the admin view of AI health.
type HealthSnapshot struct {
	LastSuccess     *time.Time `json:"last_success"`
	LastFailure     *time.Time `json:"last_failure"`
	FailuresLast15m int        `json:"failures_last_15m"`
	LastErrorKind   string     `json:"last_error_kind"`
	LastError       string     `json:"last_error"`
	LastErrorModel  string     `json:"last_error_model"`
	Unavailable     bool       `json:"unavailable"` // failures in the window and no success since
	WindowMinutes   int        `json:"window_minutes"`
}

func (h *Health) recordSuccess() {
	h.mu.Lock()
	h.lastSuccess = h.now()
	h.mu.Unlock()
}

func (h *Health) recordFailure(model string, pe *ProviderError) {
	now := h.now()
	h.mu.Lock()
	h.lastFailure, h.lastKind, h.lastMsg, h.lastModel = now, pe.Kind, pe.Message, model
	h.failures = append(pruneBefore(h.failures, now.Add(-healthWindow)), now)
	if len(h.failures) > maxTrackedFailures {
		h.failures = h.failures[len(h.failures)-maxTrackedFailures:]
	}
	alert := now.Sub(h.lastAlert) >= alertEvery
	if alert {
		h.lastAlert = now
	}
	h.mu.Unlock()
	if alert && h.log != nil {
		h.log.Error("AI PROVIDER UNAVAILABLE", "provider", pe.Provider, "kind", string(pe.Kind),
			"model", model, "status", pe.Status, "error", pe.Message)
	}
}

// Snapshot returns the current health view.
func (h *Health) Snapshot() HealthSnapshot {
	now := h.now()
	h.mu.Lock()
	defer h.mu.Unlock()
	h.failures = pruneBefore(h.failures, now.Add(-healthWindow))
	s := HealthSnapshot{
		FailuresLast15m: len(h.failures),
		LastErrorKind:   string(h.lastKind),
		LastError:       h.lastMsg,
		LastErrorModel:  h.lastModel,
		WindowMinutes:   int(healthWindow / time.Minute),
	}
	if !h.lastSuccess.IsZero() {
		t := h.lastSuccess
		s.LastSuccess = &t
	}
	if !h.lastFailure.IsZero() {
		t := h.lastFailure
		s.LastFailure = &t
	}
	s.Unavailable = s.FailuresLast15m > 0 && h.lastSuccess.Before(h.lastFailure)
	return s
}

func pruneBefore(ts []time.Time, cutoff time.Time) []time.Time {
	i := 0
	for i < len(ts) && ts[i].Before(cutoff) {
		i++
	}
	return ts[i:]
}

// guardedProvider records outcomes into Health and, after a hard failure,
// short-circuits calls for breakerCooldown (returning the same classified error).
type guardedProvider struct {
	inner  Provider
	health *Health
	model  string

	mu        sync.Mutex
	openUntil time.Time
	lastErr   *ProviderError
}

// NewGuarded wraps inner with outcome tracking + the circuit breaker. When inner
// is a VisionProvider the wrapper is too (same contract as NewLogging). A nil
// health returns inner unchanged.
func NewGuarded(inner Provider, health *Health, model string) Provider {
	if health == nil {
		return inner
	}
	g := &guardedProvider{inner: inner, health: health, model: model}
	if v, ok := inner.(VisionProvider); ok {
		return &guardedVisionProvider{guardedProvider: g, vision: v}
	}
	return g
}

type guardedVisionProvider struct {
	*guardedProvider
	vision VisionProvider
}

func (g *guardedVisionProvider) GenerateJSONFromMedia(ctx context.Context, systemPrompt string, media []Blob, userMessage string) (string, int, error) {
	return g.call(func() (string, int, error) {
		return g.vision.GenerateJSONFromMedia(ctx, systemPrompt, media, userMessage)
	})
}

func (g *guardedProvider) Generate(ctx context.Context, systemPrompt string, history []Message, userMessage string) (string, int, error) {
	return g.call(func() (string, int, error) { return g.inner.Generate(ctx, systemPrompt, history, userMessage) })
}

func (g *guardedProvider) GenerateJSON(ctx context.Context, systemPrompt string, history []Message, userMessage string) (string, int, error) {
	return g.call(func() (string, int, error) { return g.inner.GenerateJSON(ctx, systemPrompt, history, userMessage) })
}

func (g *guardedProvider) call(do func() (string, int, error)) (string, int, error) {
	now := g.health.now()
	g.mu.Lock()
	if now.Before(g.openUntil) {
		pe := *g.lastErr
		pe.ShortCircuit = true
		g.mu.Unlock()
		g.health.recordFailure(g.model, &pe)
		return "", 0, &pe
	}
	if !g.openUntil.IsZero() {
		// Half-open: let this one call probe; concurrent callers keep failing fast
		// until it reports back.
		g.openUntil = now.Add(breakerCooldown)
	}
	g.mu.Unlock()

	text, tokens, err := do()
	pe, isProviderErr := AsProviderError(err)
	if isProviderErr && pe.Kind.Hard() {
		g.health.recordFailure(g.model, pe)
		g.mu.Lock()
		g.openUntil, g.lastErr = g.health.now().Add(breakerCooldown), pe
		g.mu.Unlock()
		return text, tokens, err
	}
	// Anything else — success, a soft provider error, or a non-provider error
	// (safety block, decode error, request-specific 400, caller cancel) — proves
	// the provider answered or is not account-blocked: close the breaker and
	// drop the stale hard error.
	g.mu.Lock()
	g.openUntil, g.lastErr = time.Time{}, nil
	g.mu.Unlock()
	switch {
	case err == nil:
		g.health.recordSuccess()
	case isProviderErr:
		g.health.recordFailure(g.model, pe)
	}
	return text, tokens, err
}
