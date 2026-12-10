package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/golang-jwt/jwt/v5"

	"github.com/memaddev/wabot/internal/activation"
	"github.com/memaddev/wabot/internal/bot"
)

var errUnauthorized = errors.New("unauthorized")

// context keys for values extracted from the verified JWT.
type ctxKeyType struct{}
type ctxKeyAdminType struct{}
type ctxKeyOwnerType struct{}
type ctxKeyWorkspaceType struct{}
type ctxKeyVerticalType struct{}

var ctxKeyEmail = ctxKeyType{}
var ctxKeyAdmin = ctxKeyAdminType{}
var ctxKeyOwner = ctxKeyOwnerType{}
var ctxKeyWorkspace = ctxKeyWorkspaceType{}
var ctxKeyVertical = ctxKeyVerticalType{}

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

// ownerFromCtx returns the Supabase user UUID ("sub" claim) from context.
func ownerFromCtx(ctx context.Context) string {
	v, _ := ctx.Value(ctxKeyOwner).(string)
	return v
}

// workspaceFromCtx returns the resolved workspace ID from context (set by requireWorkspace).
func workspaceFromCtx(ctx context.Context) string {
	v, _ := ctx.Value(ctxKeyWorkspace).(string)
	return v
}

// modeFromCtx returns the workspace's active mode (workspaces.vertical: "" =
// Products mode, "pet_shop" = Pets), resolved by requireWorkspace on the server.
// CRM reads and writes use it; it is never taken from the client. Absent (dev
// mode, no workspace) it is Products mode.
func modeFromCtx(ctx context.Context) string {
	v, _ := ctx.Value(ctxKeyVertical).(string)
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
// A nil keyFunc leaves the API open. cmd/server only boots that way with the
// explicit AUTH_DISABLED=dev opt-in (config.Load fails closed otherwise);
// httptest servers in this package rely on it too.
func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}
		if s.keyFunc == nil {
			next.ServeHTTP(w, r) // AUTH_DISABLED=dev only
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

		// Extract email, owner ID (sub), and admin flag from JWT claims.
		if claims, ok := tok.Claims.(jwt.MapClaims); ok {
			if email, ok := claims["email"].(string); ok && email != "" {
				r = r.WithContext(context.WithValue(r.Context(), ctxKeyEmail,
					strings.ToLower(strings.TrimSpace(email))))
			}
			// "sub" is the Supabase user UUID — the authoritative owner_id for
			// workspace scoping. Stored separately from email so workspace lookup
			// uses the stable UUID, not the mutable email.
			if sub, ok := claims["sub"].(string); ok && sub != "" {
				r = r.WithContext(context.WithValue(r.Context(), ctxKeyOwner, sub))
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
		// No keyFunc (AUTH_DISABLED=dev only): consistent with requireAuth.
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

// requireWorkspace resolves (or auto-creates) the workspace for the current
// user and stores its ID and active mode in the request context (the row is
// already loaded, so the mode costs no query). Must run after requireAuth.
//
// In dev mode (no keyFunc / FileStore) the owner ID is absent — the middleware
// skips workspace resolution so the route works without a DB workspace row.
func (s *Server) requireWorkspace(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}
		ownerID := ownerFromCtx(r.Context())
		if ownerID == "" {
			// Dev mode or missing JWT — skip workspace enforcement.
			next.ServeHTTP(w, r)
			return
		}
		ws, ok := s.store.(bot.WorkspaceStore)
		if !ok {
			// FileStore has no workspace support — skip enforcement.
			next.ServeHTTP(w, r)
			return
		}
		workspace, err := ws.GetOrCreateWorkspace(ownerID)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		// Activation funnel (S7): "signup" fires at workspace creation. The Emitter
		// dedupes in-process + the unique index makes it once-only, so emitting on
		// every resolve is a no-op after the first — server-side, never client-trusted.
		s.activation.Emit(workspace.ID, activation.Signup)
		ctx := context.WithValue(r.Context(), ctxKeyWorkspace, workspace.ID)
		r = r.WithContext(context.WithValue(ctx, ctxKeyVertical, workspace.Vertical))
		next.ServeHTTP(w, r)
	})
}
