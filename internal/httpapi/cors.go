package httpapi

import (
	"net/http"
	"strings"
)

// parseOrigins splits ADMIN_CORS_ORIGIN (a comma-separated list) into exact
// origins, trimming spaces and trailing slashes — browsers send Origin without one.
func parseOrigins(raw string) []string {
	var out []string
	for _, o := range strings.Split(raw, ",") {
		o = strings.TrimRight(strings.TrimSpace(o), "/")
		if o != "" {
			out = append(out, o)
		}
	}
	return out
}

// corsOrigin picks the Access-Control-Allow-Origin value: "*" when none is
// configured, the single origin as-is, else the request Origin if it is listed
// (falling back to the first, which the browser then rejects).
func corsOrigin(allowed []string, reqOrigin string) string {
	switch len(allowed) {
	case 0:
		return "*"
	case 1:
		return allowed[0]
	}
	for _, o := range allowed {
		if o == reqOrigin {
			return o
		}
	}
	return allowed[0]
}

// cors allows the local Next.js dev server (and the configured origins) to call
// the API from the browser.
func (s *Server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", corsOrigin(s.allowOrigins, r.Header.Get("Origin")))
		if len(s.allowOrigins) > 1 {
			// The response varies by request Origin, so shared caches must key on it.
			w.Header().Add("Vary", "Origin")
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		// Cache the preflight for a day so the browser doesn't re-do an OPTIONS
		// round-trip before every authed call (cross-origin app → API).
		w.Header().Set("Access-Control-Max-Age", "86400")
		next.ServeHTTP(w, r)
	})
}

// answerPreflight ends every OPTIONS request with 204. It is mounted as router
// middleware, after the CORS headers are set, because a chi subrouter
// (r.Route / r.Mount) answers 405 to OPTIONS for its whole prefix before a
// parent's Options("/*") route can match — so a per-router OPTIONS route is
// silently lost on every newly mounted subrouter and the browser blocks its calls.
func answerPreflight(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
