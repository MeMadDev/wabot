package httpapi

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/devflow"
	"github.com/memaddev/wabot/internal/ids"
)

// Dev-flow read API (development DEV-001, ticket T2). READ-ONLY — all writes go
// through the cmd/ticket CLI (the founder's monitor-not-editor decision). Mounted
// under /api/admin behind requirePlatformAdmin.

// adminListDevelopments returns every development (no nested tickets).
func (s *Server) adminListDevelopments(w http.ResponseWriter, r *http.Request) {
	if s.devflow == nil {
		writeErr(w, http.StatusServiceUnavailable, errorString("dev-flow requires Postgres — set DATABASE_URL"))
		return
	}
	devs, err := s.devflow.ListDevelopments(r.Context())
	if err != nil {
		s.log.Error("list developments failed", "error", err)
		writeErr(w, http.StatusInternalServerError, errorString("failed to load developments"))
		return
	}
	if devs == nil {
		devs = []devflow.Development{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"developments": devs, "total": len(devs)})
}

// adminGetDevelopment returns one development with its tickets + each ticket's
// comments, nested (the flow view).
func (s *Server) adminGetDevelopment(w http.ResponseWriter, r *http.Request) {
	if s.devflow == nil {
		writeErr(w, http.StatusServiceUnavailable, errorString("dev-flow requires Postgres — set DATABASE_URL"))
		return
	}
	id := chi.URLParam(r, "id")
	if id == "" {
		writeErr(w, http.StatusBadRequest, errorString("id required"))
		return
	}
	// Reject a malformed id before the store: a non-UUID would otherwise reach
	// `id=$1::uuid` and surface as a Postgres 22P02 → raw-text 500. Validate → 400.
	if !ids.ValidUUID(id) {
		writeErr(w, http.StatusBadRequest, errorString("invalid development id"))
		return
	}
	dev, err := s.devflow.GetDevelopment(r.Context(), id)
	if errors.Is(err, devflow.ErrNotFound) {
		writeErr(w, http.StatusNotFound, errorString("development not found"))
		return
	}
	if err != nil {
		s.log.Error("get development failed", "id", id, "error", err)
		writeErr(w, http.StatusInternalServerError, errorString("failed to load development"))
		return
	}
	if dev.Tickets == nil {
		dev.Tickets = []devflow.Ticket{}
	}
	writeJSON(w, http.StatusOK, dev)
}
