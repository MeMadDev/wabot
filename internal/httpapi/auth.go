package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/golang-jwt/jwt/v5"
)

var errUnauthorized = errors.New("unauthorized")

// requireAuth verifies a Supabase Auth JWT on the management API. Supabase now
// signs tokens with an asymmetric key (ES256), so we verify against the
// project's JWKS via s.keyFunc. The frontend sends the token as
// `Authorization: Bearer <token>`.
//
// If no keyFunc is configured the API is left open and a warning is logged at
// startup — intended only for local dev. Set SUPABASE_URL in production.
func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// CORS preflight carries no Authorization header.
		if r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}
		if s.keyFunc == nil {
			next.ServeHTTP(w, r) // unauthenticated mode (dev)
			return
		}

		raw := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if raw == "" || raw == r.Header.Get("Authorization") {
			writeErr(w, http.StatusUnauthorized, errUnauthorized)
			return
		}

		tok, err := jwt.Parse(raw, s.keyFunc,
			jwt.WithValidMethods([]string{"ES256", "RS256"}),
			jwt.WithAudience("authenticated"),
			jwt.WithExpirationRequired(),
		)
		if err != nil || !tok.Valid {
			s.log.Warn("rejected unauthorized api request", "path", r.URL.Path, "error", err)
			writeErr(w, http.StatusUnauthorized, errUnauthorized)
			return
		}

		next.ServeHTTP(w, r)
	})
}
