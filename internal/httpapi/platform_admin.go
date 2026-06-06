package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
)

// platformAdminRoutes mounts routes accessible only to platform admins.
// They are grouped inside /api and already benefit from cors + requireAuth.
func (s *Server) platformAdminRoutes(r chi.Router) {
	// /api/admin/me — any authenticated user can call this to discover their
	// email and whether they have admin access.
	r.Get("/me", s.adminMe)

	// Everything below this line requires the caller to be a platform admin.
	r.Group(func(r chi.Router) {
		r.Use(s.requirePlatformAdmin)
		r.Get("/users", s.platformListUsers)
		r.Put("/users/{uid}/plan", s.platformUpdatePlan)
		r.Get("/bots", s.platformListBots)
	})
}

// adminMe returns the caller's email and whether they are a platform admin.
// The is_admin flag comes from app_metadata.role == "admin" in the Supabase JWT
// (set in the Supabase dashboard — not from any env var).
func (s *Server) adminMe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"email":    emailFromCtx(r.Context()),
		"is_admin": isAdminFromCtx(r.Context()),
	})
}

// ── Supabase admin user types ─────────────────────────────────────────────

type supabaseUser struct {
	ID             string            `json:"id"`
	Email          string            `json:"email"`
	CreatedAt      time.Time         `json:"created_at"`
	LastSignInAt   *time.Time        `json:"last_sign_in_at,omitempty"`
	UserMetadata   map[string]any    `json:"user_metadata"`
	AppMetadata    map[string]any    `json:"app_metadata"`
}

type supabaseUsersResp struct {
	Users []supabaseUser `json:"users"`
	Total int            `json:"total_users"`
}

// AdminUserView is what we send to the frontend.
type AdminUserView struct {
	ID           string     `json:"id"`
	Email        string     `json:"email"`
	CreatedAt    time.Time  `json:"created_at"`
	LastSignInAt *time.Time `json:"last_sign_in_at,omitempty"`
	Plan         string     `json:"plan"`
	Notes        string     `json:"notes"`
}

// platformListUsers calls Supabase Auth Admin API and returns all users.
func (s *Server) platformListUsers(w http.ResponseWriter, r *http.Request) {
	if s.supabaseURL == "" || s.supabaseServiceKey == "" {
		writeErr(w, http.StatusServiceUnavailable, errors.New("SUPABASE_URL and SUPABASE_SERVICE_ROLE_KEY must be set for user listing"))
		return
	}

	url := fmt.Sprintf("%s/auth/v1/admin/users?per_page=1000", s.supabaseURL)
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, url, nil)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	req.Header.Set("Authorization", "Bearer "+s.supabaseServiceKey)
	req.Header.Set("apikey", s.supabaseServiceKey)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		writeErr(w, http.StatusBadGateway, fmt.Errorf("supabase admin api: %w", err))
		return
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		writeErr(w, http.StatusBadGateway, fmt.Errorf("supabase admin api returned %d: %s", resp.StatusCode, body))
		return
	}

	var raw supabaseUsersResp
	if err := json.Unmarshal(body, &raw); err != nil {
		writeErr(w, http.StatusBadGateway, fmt.Errorf("supabase admin api parse: %w", err))
		return
	}

	views := make([]AdminUserView, 0, len(raw.Users))
	for _, u := range raw.Users {
		plan, _ := u.UserMetadata["plan"].(string)
		if plan == "" {
			plan = "Free Trial"
		}
		notes, _ := u.UserMetadata["notes"].(string)
		views = append(views, AdminUserView{
			ID:           u.ID,
			Email:        u.Email,
			CreatedAt:    u.CreatedAt,
			LastSignInAt: u.LastSignInAt,
			Plan:         plan,
			Notes:        notes,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"users": views,
		"total": len(views),
	})
}

// platformUpdatePlan sets user_metadata.plan (and optionally notes) for a user.
func (s *Server) platformUpdatePlan(w http.ResponseWriter, r *http.Request) {
	if s.supabaseURL == "" || s.supabaseServiceKey == "" {
		writeErr(w, http.StatusServiceUnavailable, errors.New("service role key not configured"))
		return
	}
	uid := chi.URLParam(r, "uid")
	if uid == "" {
		writeErr(w, http.StatusBadRequest, errors.New("uid required"))
		return
	}

	var body struct {
		Plan  string `json:"plan"`
		Notes string `json:"notes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}

	meta := map[string]any{
		"user_metadata": map[string]any{
			"plan":  body.Plan,
			"notes": body.Notes,
		},
	}
	payload, _ := json.Marshal(meta)

	url := fmt.Sprintf("%s/auth/v1/admin/users/%s", s.supabaseURL, uid)
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPut, url, strings.NewReader(string(payload)))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	req.Header.Set("Authorization", "Bearer "+s.supabaseServiceKey)
	req.Header.Set("apikey", s.supabaseServiceKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		writeErr(w, http.StatusBadGateway, fmt.Errorf("supabase admin api: %w", err))
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		writeErr(w, http.StatusBadGateway, fmt.Errorf("supabase returned %d: %s", resp.StatusCode, b))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// platformListBots returns all bots on the platform (admin view).
// Reuses the existing store.List() which has no owner filtering yet.
func (s *Server) platformListBots(w http.ResponseWriter, r *http.Request) {
	s.listBots(w, r)
}
