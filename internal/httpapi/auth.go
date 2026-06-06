package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/golang-jwt/jwt/v5"
)

var errUnauthorized = errors.New("unauthorized")

// ctxKeyEmail is the context key for the authenticated user's email.
type ctxKeyType struct{}

var ctxKeyEmail = ctxKeyType{}

// emailFromCtx retrieves the caller's email from the request context.
func emailFromCtx(ctx context.Context) string {
	v, _ := ctx.Value(ctxKeyEmail).(string)
	return v
}

// requireAuth verifies a Supabase Auth JWT on the management API. Supabase now
// signs tokens with an asymmetric key (ES256), so we verify against the
// project's JWKS via s.keyFunc. The frontend sends the token as
// `Authorization: Bearer <token>`.
//
// On success it also extracts the `email` claim and stores it in the request
// context (used by requirePlatformAdmin).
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

		// Extract email from JWT and store in context for downstream handlers.
		if claims, ok := tok.Claims.(jwt.MapClaims); ok {
			if email, ok := claims["email"].(string); ok && email != "" {
				r = r.WithContext(context.WithValue(r.Context(), ctxKeyEmail, strings.ToLower(strings.TrimSpace(email))))
			}
		}

		next.ServeHTTP(w, r)
	})
}

// requirePlatformAdmin is an additional middleware that restricts a route to
// users whose email appears in s.adminEmails. It must run after requireAuth
// (which populates the email in context).
func (s *Server) requirePlatformAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}
		// Dev mode (no keyFunc): allow all (consistent with requireAuth bypass).
		if s.keyFunc == nil {
			next.ServeHTTP(w, r)
			return
		}
		email := emailFromCtx(r.Context())
		if !s.isAdmin(email) {
			writeErr(w, http.StatusForbidden, errors.New("admin access required"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// isAdmin returns true if email (already lower-cased) is in the admin list.
func (s *Server) isAdmin(email string) bool {
	for _, e := range s.adminEmails {
		if e == email {
			return true
		}
	}
	return false
}
