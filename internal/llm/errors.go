package llm

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// ErrProviderUnavailable matches (via errors.Is) every *ProviderError: the AI
// vendor could not serve the call for a reason no retry of THIS request will fix
// soon (credits, key, model, outage, timeout). Callers use it to tell the owner
// the truth instead of disguising the failure as a normal bot reply.
var ErrProviderUnavailable = errors.New("ai provider unavailable")

// ErrorKind says why the provider is unavailable.
type ErrorKind string

const (
	KindBilling       ErrorKind = "billing"         // 402 / prepaid credits depleted
	KindAuth          ErrorKind = "auth"            // 401 / 403 / invalid API key
	KindQuota         ErrorKind = "quota"           // 429 still failing after retries
	KindModelNotFound ErrorKind = "model_not_found" // 404
	KindServer        ErrorKind = "server"          // 5xx still failing after retries
	KindTimeout       ErrorKind = "timeout"         // the call ran out of time
	KindNetwork       ErrorKind = "network"         // transport failure after retries
)

// Hard reports whether the failure is account-level and won't clear by itself
// in seconds — the circuit breaker opens only for these.
func (k ErrorKind) Hard() bool {
	return k == KindBilling || k == KindAuth || k == KindModelNotFound
}

// ProviderError is a classified provider failure. Message is the vendor's own
// text (never contains the API key).
type ProviderError struct {
	Kind     ErrorKind
	Status   int // HTTP status, 0 for timeout/network
	Provider string
	Message  string
	// ShortCircuit is set when the circuit breaker answered without calling the
	// provider (repeating the last hard error), so logs don't count it as a
	// fresh AI failure.
	ShortCircuit bool
}

// circuitOpenPrefix marks short-circuited errors (ai_call_logs.error starts with it).
const circuitOpenPrefix = "circuit open: "

func (e *ProviderError) Error() string {
	prefix := ""
	if e.ShortCircuit {
		prefix = circuitOpenPrefix
	}
	if e.Status > 0 {
		return fmt.Sprintf("%s%s unavailable (%s, status %d): %s", prefix, e.Provider, e.Kind, e.Status, e.Message)
	}
	return fmt.Sprintf("%s%s unavailable (%s): %s", prefix, e.Provider, e.Kind, e.Message)
}

func (e *ProviderError) Is(target error) bool { return target == ErrProviderUnavailable }

// AsProviderError unwraps err to a *ProviderError.
func AsProviderError(err error) (*ProviderError, bool) {
	var pe *ProviderError
	ok := errors.As(err, &pe)
	return pe, ok
}

// billingMessage spots real credit exhaustion the vendor reports under a non-402
// status: Gemini sends depleted prepaid credits as 429 RESOURCE_EXHAUSTED, OpenAI
// sends error code "insufficient_quota". It must NOT match "billing"/"quota"
// alone: Gemini's ordinary per-minute 429 says "You exceeded your current quota,
// please check your plan and billing details" and has to stay retryable.
func billingMessage(msg string) bool {
	m := strings.ToLower(msg)
	return strings.Contains(m, "prepayment") || strings.Contains(m, "credits are depleted") ||
		strings.Contains(m, "insufficient_quota")
}

// classifyStatus maps a failed HTTP response to a kind, or "" when the failure
// is request-specific (e.g. a 400 for a bad prompt) rather than the provider
// being unavailable.
func classifyStatus(status int, msg string) ErrorKind {
	switch {
	case status == http.StatusPaymentRequired:
		return KindBilling
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return KindAuth
	case status == http.StatusNotFound:
		return KindModelNotFound
	case status == http.StatusTooManyRequests:
		if billingMessage(msg) {
			return KindBilling
		}
		return KindQuota
	case status >= 500:
		return KindServer
	case status == http.StatusBadRequest && strings.Contains(strings.ToLower(msg), "api key"):
		return KindAuth // Gemini answers an invalid key with 400 INVALID_ARGUMENT
	}
	return ""
}

// statusError builds the error for a non-2xx response: a *ProviderError when the
// provider is unavailable, a plain error otherwise.
func statusError(provider string, status int, msg string) error {
	if kind := classifyStatus(status, msg); kind != "" {
		return &ProviderError{Kind: kind, Status: status, Provider: provider, Message: msg}
	}
	return fmt.Errorf("%s error (status %d): %s", provider, status, msg)
}

// snippet is a short, single-line excerpt of a non-JSON error body (an HTML
// gateway page, say) for the error message.
func snippet(raw []byte) string {
	s := strings.Join(strings.Fields(string(raw)), " ")
	if r := []rune(s); len(r) > 200 {
		s = string(r[:200])
	}
	return s
}

// transportError classifies a failed round trip (after retries). A caller that
// went away (context.Canceled) is not the provider's fault and is returned as is.
func transportError(ctx context.Context, provider string, err error) error {
	if errors.Is(ctx.Err(), context.Canceled) {
		return err
	}
	kind := KindNetwork
	if errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
		kind = KindTimeout
	}
	return &ProviderError{Kind: kind, Provider: provider, Message: err.Error()}
}
