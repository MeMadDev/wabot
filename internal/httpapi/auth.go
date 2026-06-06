package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/golang-jwt/jwt/v5"
)

var errUnauthorized = errors.New("unauthorized")

// context keys for values extracted from the verified JWT.
type ctxKeyType struct{}
type ctxKeyAdminType struct{}

var ctxKeyEmail = ctxKeyType{}
var ctxKeyAdmin = ctxKeyAdminType{}

// emailFromCtx retrieves the caller's email from the request context.
func emailFromCtx(ctx context.Context) string {
	v, _ := ctx.Value(ctxKeyEmail).(string)
	return v
}

// isAdminFromCtx returns true when the JWT app_metadata marks the caller as admin.
func isAdminFromCtx(ctx context.Context) bool {
	v, _ := ctx.Value(ctxKeyAdmin).(bool)
	return v
}

// requireAuth verifies a Supabase Auth JWT. On success it extracts the email
// and admin status from the token and stores them in the request context so
// downstream handlers (including requirePlatformAdmin) can use them without
// re-parsing the token.
//
// Admin status is read from app_metadata.role == "admin" — set this in the
// Supabase dashboard (Auth → Users → select user → Edit app_metadata).
//
// If no keyFunc is configured the API is open (dev only, warns at startup).
func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}
		if s.keyFunc == nil {
			next.ServeHTTP(w, r) // unauthenticated dev mode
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

		// Extract email and admin flag from JWT claims and store in context.
		if claims, ok := tok.Claims.(jwt.MapClaims); ok {
			if email, ok := claims["email"].(string); ok && email != "" {
				r = r.WithContext(context.WithValue(r.Context(), ctxKeyEmail,
					strings.ToLower(strings.TrimSpace(email))))
			}

			// app_metadata.role == "admin" is set in the Supabase dashboard and
			// cannot be modified by the user — it's the safe place for admin flags.
			admin := false
			if appMeta, ok := claims["app_metadata"].(map[string]any); ok {
				if appMeta["role"] == "admin" {
					admin = true
				}
				// also accept explicit boolean flag
				if v, ok := appMeta["is_admin"].(bool); ok && v {
					admin = true
				}
			}
			r = r.WithContext(context.WithValue(r.Context(), ctxKeyAdmin, admin))
		}

		next.ServeHTTP(w, r)
	})
}

// requirePlatformAdmin is an additional middleware that restricts a route to
// users whose Supabase app_metadata marks them as admin. Must run after
// requireAuth (which populates the admin flag in context).
func (s *Server) requirePlatformAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}
		// Dev mode (no keyFunc): allow access — consistent with requireAuth.
		if s.keyFunc == nil {
			next.ServeHTTP(w, r)
			return
		}
		if !isAdminFromCtx(r.Context()) {
			writeErr(w, http.StatusForbidden, errors.New("admin access required"))
			return
		}
		next.ServeHTTP(w, r)
	})
}
