package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/memaddev/wabot/internal/activation"
)

// Onboarding activation funnel read API (website-v4 S7). The milestones THEMSELVES
// fire server-side at the real state transitions (auth / website / orders
// handlers), never from a client flag — these endpoints only let the frontend
// render the onboarding checklist and fire the one-time celebration. Both are
// workspace-scoped (registered inside requireWorkspace).

// getActivation returns the five milestones (timestamp or null, in ladder order)
// plus the celebrations fired-but-not-acked (the confetti list). It never errors
// the UI: file/dev mode returns an empty ladder.
func (s *Server) getActivation(w http.ResponseWriter, r *http.Request) {
	wsID := workspaceFromCtx(r.Context())
	if wsID == "" || s.activation == nil {
		writeJSON(w, http.StatusOK, emptyActivation())
		return
	}
	events, err := s.activation.List(r.Context(), wsID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	milestones := map[string]any{}
	for _, name := range activation.Order {
		milestones[name] = nil
	}
	for _, e := range events {
		milestones[e.Event] = e.At
	}
	celebrate, _ := s.activation.Celebrations(r.Context(), wsID)
	if celebrate == nil {
		celebrate = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"milestones": milestones, "celebrate": celebrate})
}

// emptyActivation is the zero ladder (all milestones null, no celebrations).
func emptyActivation() map[string]any {
	milestones := map[string]any{}
	for _, name := range activation.Order {
		milestones[name] = nil
	}
	return map[string]any{"milestones": milestones, "celebrate": []string{}}
}

// ackActivation clears a fired celebration so it won't replay on the next load.
func (s *Server) ackActivation(w http.ResponseWriter, r *http.Request) {
	wsID := workspaceFromCtx(r.Context())
	if wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("no workspace"))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<10)
	var body struct {
		Event string `json:"event"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if !activation.Valid(body.Event) {
		writeErr(w, http.StatusBadRequest, errors.New("unknown event"))
		return
	}
	if err := s.activation.Ack(r.Context(), wsID, body.Event); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
