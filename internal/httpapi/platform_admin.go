package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/bot"
)

// platformAdminRoutes mounts routes accessible only to platform admins.
// They sit inside /api so cors + requireAuth middleware already apply.
func (s *Server) platformAdminRoutes(r chi.Router) {
	// /api/admin/me — any authenticated user: returns email + is_admin flag.
	r.Get("/me", s.adminMe)

	// Everything below requires platform admin (app_metadata.role == "admin").
	r.Group(func(r chi.Router) {
		r.Use(s.requirePlatformAdmin)
		r.Get("/users", s.platformListUsers)
		r.Put("/users/{uid}/plan", s.platformUpdatePlan)
		r.Get("/bots", s.platformListBots)
		r.Put("/bots/{id}/disabled", s.adminSetBotDisabled)
		r.Get("/attention", s.adminAttention)
		r.Get("/workspaces", s.platformListWorkspaces)
		// Remove workspaces whose owner was deleted from auth.users (leftover
		// orphans → "—" rows on the bots list). Cascades to their bots + content.
		r.Post("/workspaces/cleanup-orphans", s.adminCleanupOrphanWorkspaces)
		// Reviews pillar — admin can customise any client's reputation config.
		r.Get("/reputation/{wsID}", s.adminGetReputation)
		r.Put("/reputation/{wsID}", s.adminSaveReputation)
		// The Brain — global agent roster (admin edits the default skills) +
		// per-business tuning (admin-only for now; the owner CRM comes later).
		r.Get("/agents", s.adminListAgents)
		r.Put("/agents/{slug}", s.adminUpdateAgent)
		r.Get("/capabilities", s.adminCapabilities)
		r.Get("/workspaces/{wsID}/agents", s.adminWorkspaceAgents)
		r.Put("/workspaces/{wsID}/agents/{slug}", s.adminSetWorkspaceAgent)
		r.Put("/workspaces/{wsID}/goals", s.adminSetWorkspaceGoals)
		// Per-product packaging (PRODUCTS_PLAN P-D7): edit the price book, and
		// grant/revoke products per workspace.
		r.Get("/pricing", s.adminGetPricing)
		r.Put("/pricing/{sku}", s.adminSetPrice)
		r.Get("/workspaces/{wsID}/products", s.adminGetWorkspaceProducts)
		r.Put("/workspaces/{wsID}/products/{sku}", s.adminSetWorkspaceProduct)
		r.Put("/workspaces/{wsID}/vertical", s.adminSetWorkspaceVertical)
		r.Get("/workspaces/{wsID}/pet", s.adminWorkspacePet)
		// Free trials (PET_TRIAL_PLAN): the request inbox + start/extend/end.
		r.Get("/trial-requests", s.adminListTrialRequests)
		r.Post("/trial-requests/{id}/decline", s.adminDeclineTrialRequest)
		r.Post("/workspaces/{wsID}/pet/trial", s.adminStartPetTrial)
		r.Delete("/workspaces/{wsID}/pet/trial", s.adminEndPetTrial)
		r.Get("/workspaces/{wsID}/billing", s.adminWorkspaceBilling)
		// Comp extra WhatsApp messages (friends & family / support) + view usage.
		r.Get("/workspaces/{wsID}/usage", s.adminWorkspaceUsage)
		r.Post("/workspaces/{wsID}/message-packs", s.adminAddMessages)
		// Owner push notifications: devices, settings summary, recent outcomes (no text).
		r.Get("/workspaces/{wsID}/notifications", s.adminGetNotifications)
		r.Delete("/workspaces/{wsID}/notifications/devices", s.adminDeleteNotificationDevices)
		r.Post("/workspaces/{wsID}/notifications/test", s.adminSendTestNotification)
		// Reset a workspace's CONTENT (bots/products/website/orders/… ) to scratch.
		// Keeps the workspace, subscription entitlements, and billing history.
		r.Post("/workspaces/{wsID}/reset", s.adminResetWorkspace)
		// Admin task board (ADMIN_TASKS_LOGGING_PLAN.md Part A).
		r.Get("/tasks", s.adminListTasks)
		r.Post("/tasks", s.adminCreateTask)
		r.Put("/tasks/{id}", s.adminUpdateTask)
		r.Delete("/tasks/{id}", s.adminDeleteTask)
		// Dev-flow / agent-ticketing read API (DEV-001 T2). Read-only — writes go
		// through the cmd/ticket CLI, not the API.
		r.Get("/developments", s.adminListDevelopments)
		r.Get("/developments/{id}", s.adminGetDevelopment)
		// Logs & Analytics (ADMIN_TASKS_LOGGING_PLAN.md Part B).
		r.Get("/logs/requests", s.adminLogRequests)
		r.Get("/logs/outbound", s.adminLogOutbound)
		r.Get("/logs/ai", s.adminLogAI)
		r.Get("/logs/stats", s.adminLogStats)
		// AI provider health (credits/auth/outage) — drives the admin red banner.
		r.Get("/ai-health", s.adminAIHealth)
		r.Post("/logs/ask", s.adminLogsAsk)
	})
}

// adminMe returns the caller's email and admin status from the verified JWT.
func (s *Server) adminMe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"email":    emailFromCtx(r.Context()),
		"is_admin": isAdminFromCtx(r.Context()),
	})
}

// authUserStore is the subset of PostgresStore used by the admin panel.
type authUserStore interface {
	ListAuthUsers(ctx context.Context) ([]bot.AuthUser, error)
	UpdateAuthUserPlan(ctx context.Context, uid, plan, notes string) error
}

// platformListUsers queries auth.users directly via the existing DB connection.
// No SUPABASE_SERVICE_ROLE_KEY required.
func (s *Server) platformListUsers(w http.ResponseWriter, r *http.Request) {
	aus, ok := s.store.(authUserStore)
	if !ok {
		writeErr(w, http.StatusServiceUnavailable,
			errorString("user listing requires Postgres — set DATABASE_URL"))
		return
	}
	users, err := aus.ListAuthUsers(r.Context())
	if err != nil {
		s.serverErr(w, "couldn't list users", err)
		return
	}
	if users == nil {
		users = []bot.AuthUser{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"users": users,
		"total": len(users),
	})
}

// platformUpdatePlan sets plan + notes in raw_user_meta_data via direct SQL.
func (s *Server) platformUpdatePlan(w http.ResponseWriter, r *http.Request) {
	aus, ok := s.store.(authUserStore)
	if !ok {
		writeErr(w, http.StatusServiceUnavailable,
			errorString("user update requires Postgres — set DATABASE_URL"))
		return
	}
	uid := chi.URLParam(r, "uid")
	if uid == "" {
		writeErr(w, http.StatusBadRequest, errorString("uid required"))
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
	if err := aus.UpdateAuthUserPlan(r.Context(), uid, body.Plan, body.Notes); err != nil {
		s.serverErr(w, "couldn't update the user's plan", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// platformListBots returns all bots (admin view — no owner filtering).
func (s *Server) platformListBots(w http.ResponseWriter, r *http.Request) {
	s.listBots(w, r)
}

// platformListWorkspaces returns all workspaces with owner + bots + channel statuses.
func (s *Server) platformListWorkspaces(w http.ResponseWriter, r *http.Request) {
	aws, ok := s.store.(bot.AdminWorkspaceStore)
	if !ok {
		writeErr(w, http.StatusServiceUnavailable,
			errorString("workspace listing requires Postgres — set DATABASE_URL"))
		return
	}
	details, err := aws.ListAdminWorkspaces(r.Context())
	if err != nil {
		s.serverErr(w, "couldn't list workspaces", err)
		return
	}
	if details == nil {
		details = []bot.AdminWorkspaceDetail{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"workspaces":    details,
		"total":         len(details),
		"plan_enforced": bot.EnforceWhatsAppPlan,
	})
}

// adminResetWorkspace wipes a workspace's content (bots, products, website,
// orders, customers, reviews, reputation, categories, payment connection) so the
// owner can start fresh. Keeps the workspace, subscription entitlements, and the
// billing ledger. Platform-admin only.
func (s *Server) adminResetWorkspace(w http.ResponseWriter, r *http.Request) {
	rs, ok := s.store.(interface {
		ResetWorkspace(context.Context, string) error
	})
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, errorString("reset requires Postgres — set DATABASE_URL"))
		return
	}
	wsID := chi.URLParam(r, "wsID")
	if !s.adminWorkspaceFound(w, r, wsID) {
		return
	}
	if err := rs.ResetWorkspace(r.Context(), wsID); err != nil {
		s.serverErr(w, "couldn't reset the workspace", err)
		return
	}
	// The deleted bots may still sit in the in-memory registry — reload so the live
	// webhook and test chat stop routing to them.
	if err := s.registry.Reload(); err != nil {
		s.log.Error("registry reload after workspace reset failed", "error", err)
	}
	s.log.Info("admin reset workspace", "ws", wsID)
	w.WriteHeader(http.StatusNoContent)
}

// adminCleanupOrphanWorkspaces deletes workspaces whose owner no longer exists in
// auth.users (left behind when a Supabase auth user is deleted). The cascade also
// removes their bots + content, so the bots list stops showing owner-less "—" rows.
// Platform-admin only.
func (s *Server) adminCleanupOrphanWorkspaces(w http.ResponseWriter, r *http.Request) {
	cs, ok := s.store.(interface {
		DeleteOrphanWorkspaces(context.Context) (bot.OrphanCleanupResult, error)
	})
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, errorString("cleanup requires Postgres — set DATABASE_URL"))
		return
	}
	res, err := cs.DeleteOrphanWorkspaces(r.Context())
	if err != nil {
		s.serverErr(w, "couldn't clean up orphan workspaces", err)
		return
	}
	// Cascade-deleted bots may still sit in the in-memory registry — reload so the
	// live webhook and test chat stop routing to them.
	if res.Workspaces > 0 {
		if err := s.registry.Reload(); err != nil {
			s.log.Error("registry reload after orphan cleanup failed", "error", err)
		}
	}
	s.log.Info("admin cleaned up orphan workspaces", "workspaces", res.Workspaces, "bots", res.Bots)
	writeJSON(w, http.StatusOK, res)
}

// adminSetWorkspaceVertical sets (or clears with "") the business system a
// workspace runs — PUT /api/admin/workspaces/{wsID}/vertical {"vertical":"pet_shop"}.
// Platform-admin only; the self-serve path is POST /api/pet/activate.
func (s *Server) adminSetWorkspaceVertical(w http.ResponseWriter, r *http.Request) {
	vs, ok := s.store.(interface {
		SetWorkspaceVertical(ctx context.Context, wsID, vertical string) error
	})
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, errorString("verticals require Postgres — set DATABASE_URL"))
		return
	}
	var body struct {
		Vertical string `json:"vertical"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	switch err := vs.SetWorkspaceVertical(r.Context(), chi.URLParam(r, "wsID"), body.Vertical); {
	case errors.Is(err, bot.ErrUnknownVertical):
		writeErr(w, http.StatusBadRequest, errorString("unknown vertical"))
	case errors.Is(err, bot.ErrNotFound):
		writeErr(w, http.StatusNotFound, errorString("workspace not found"))
	case err != nil:
		s.serverErr(w, "couldn't set the workspace's business system", err)
	default:
		s.log.Info("admin set workspace vertical", "ws", chi.URLParam(r, "wsID"), "vertical", body.Vertical)
		w.WriteHeader(http.StatusNoContent)
	}
}

// errorString is a convenience so we can return plain errors inline.
type errorString string

func (e errorString) Error() string { return string(e) }
