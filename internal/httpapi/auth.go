package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/golang-jwt/jwt/v5"
)

var errUnauthorized = errors.New("unauthorized")

// requireAuth verifies a Supabase Auth JWT (HS256, signed with the project's JWT
// secret) on the management API. Supabase issues these to logged-in users; the
// frontend sends them as `Authorization: Bearer <token>`.
//
// If no JWT secret is configured the API is left open and a warning is logged at
// startup — intended only for local dev. Set SUPABASE_JWT_SECRET in production.
func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// CORS preflight carries no Authorization header.
		if r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}
		if s.jwtSecret == "" {
			next.ServeHTTP(w, r) // unauthenticated mode (dev)
			return
		}

		raw := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if raw == "" || raw == r.Header.Get("Authorization") {
			writeErr(w, http.StatusUnauthorized, errUnauthorized)
			return
		}

		tok, err := jwt.Parse(raw, func(t *jwt.Token) (any, error) {
			if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, jwt.ErrTokenSignatureInvalid
			}
			return []byte(s.jwtSecret), nil
		},
			jwt.WithValidMethods([]string{"HS256"}),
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
