package httpapi

import (
	"errors"
	"net/http"

	"github.com/memaddev/wabot/internal/llm"
)

// codeAIUnavailable is the error code the CRM keys on to show "our AI is down"
// instead of treating the response as a normal reply.
const codeAIUnavailable = "ai_unavailable"

// SetAIHealth attaches the process-wide AI health tracker (see llm.NewHealth).
func (s *Server) SetAIHealth(h *llm.Health) { s.aiHealth = h }

// adminAIHealth serves GET /api/admin/ai-health: last success, failures in the
// last 15 minutes, last error kind/message, and whether the AI looks down
// (failures and no success since). In-memory — no DB cost for the admin poll.
func (s *Server) adminAIHealth(w http.ResponseWriter, _ *http.Request) {
	if s.aiHealth == nil {
		writeJSON(w, http.StatusOK, map[string]any{"tracked": false})
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Tracked bool `json:"tracked"`
		llm.HealthSnapshot
	}{true, s.aiHealth.Snapshot()})
}

// aiUnavailable reports whether err means the AI provider can't serve calls.
func aiUnavailable(err error) bool { return errors.Is(err, llm.ErrProviderUnavailable) }
