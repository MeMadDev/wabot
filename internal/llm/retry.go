package llm

import (
	"bytes"
	"context"
	"io"
	"math/rand/v2"
	"net/http"
	"strconv"
	"time"
)

// retryDelays are the waits before the 2nd and 3rd attempt (3 attempts total).
// A var so tests can shrink it. Transient LLM failures (rate limit, overload) are
// common under load; a quick retry usually turns a customer-facing fallback reply
// into a real answer.
var retryDelays = []time.Duration{500 * time.Millisecond, 1500 * time.Millisecond}

// maxRetryAfter caps how long we honour a provider's Retry-After header: an
// inbound customer reply runs under a 45s budget, so we never park on a long one.
const maxRetryAfter = 5 * time.Second

// retryableStatus reports whether a response status is worth retrying: rate
// limited or a transient server-side failure. Other 4xx (bad request, auth,
// safety block) are permanent and retrying only burns budget.
func retryableStatus(code int) bool {
	switch code {
	case http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusBadGateway,
		http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}

type attemptResult struct {
	status     int
	body       []byte
	retryAfter time.Duration
	err        error
}

// postJSON POSTs body to url and returns the final status and raw response body,
// retrying transient failures (network errors and retryableStatus) with jittered
// backoff. It never waits past ctx's deadline: if the next wait won't fit, the
// last result is returned so the caller's normal error handling applies.
func postJSON(ctx context.Context, client *http.Client, url string, headers map[string]string, body []byte) (int, []byte, error) {
	for attempt := 0; ; attempt++ {
		r := postOnce(ctx, client, url, headers, body)
		// A 429 that is really "credits depleted" won't clear on retry.
		transient := r.err != nil || (retryableStatus(r.status) && !billingMessage(string(r.body)))
		if ctx.Err() != nil || !transient || attempt >= len(retryDelays) {
			return r.status, r.body, r.err
		}
		wait := max(jitter(retryDelays[attempt]), r.retryAfter)
		if dl, ok := ctx.Deadline(); ok && time.Until(dl) < wait {
			return r.status, r.body, r.err
		}
		select {
		case <-ctx.Done():
			return r.status, r.body, r.err
		case <-time.After(wait):
		}
	}
}

func postOnce(ctx context.Context, client *http.Client, url string, headers map[string]string, body []byte) attemptResult {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return attemptResult{err: err}
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		return attemptResult{err: err}
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	return attemptResult{
		status:     resp.StatusCode,
		body:       raw,
		retryAfter: parseRetryAfter(resp.Header.Get("Retry-After")),
		err:        err,
	}
}

// jitter spreads retries by ±20% so many conversations hitting the same rate
// limit don't retry in lockstep.
func jitter(d time.Duration) time.Duration {
	return time.Duration(float64(d) * (0.8 + 0.4*rand.Float64()))
}

// parseRetryAfter reads a Retry-After header given in seconds, capped at
// maxRetryAfter. HTTP-date values are ignored (these providers send seconds).
func parseRetryAfter(v string) time.Duration {
	secs, err := strconv.Atoi(v)
	if err != nil || secs <= 0 {
		return 0
	}
	return min(time.Duration(secs)*time.Second, maxRetryAfter)
}
