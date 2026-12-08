package httpapi

import (
	"sync"
	"time"
)

// rateLimiter is a tiny fixed-window per-key limiter for the public endpoints
// (in-process; on a single Render instance that's sufficient, and it resets on
// restart which only ever loosens the limit, never tightens it unfairly).
type rateLimiter struct {
	mu     sync.Mutex
	m      map[string]*rlEntry
	limit  int
	window time.Duration
	now    func() time.Time // injectable for tests
}

type rlEntry struct {
	count   int
	resetAt time.Time
}

func newRateLimiter(limit int, window time.Duration) *rateLimiter {
	return &rateLimiter{m: make(map[string]*rlEntry), limit: limit, window: window, now: time.Now}
}

// allow reports whether the key may proceed, counting this request.
func (r *rateLimiter) allow(key string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	if len(r.m) > 10000 { // bound memory: drop expired entries
		for k, e := range r.m {
			if now.After(e.resetAt) {
				delete(r.m, k)
			}
		}
	}
	e := r.m[key]
	if e == nil || now.After(e.resetAt) {
		r.m[key] = &rlEntry{count: 1, resetAt: now.Add(r.window)}
		return true
	}
	if e.count >= r.limit {
		return false
	}
	e.count++
	return true
}

// release refunds one request counted by allow for key in the current window —
// for a reserve-then-act caller whose action didn't happen.
func (r *rateLimiter) release(key string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if e := r.m[key]; e != nil && e.count > 0 && !r.now().After(e.resetAt) {
		e.count--
	}
}
