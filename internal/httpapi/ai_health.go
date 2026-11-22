package httpapi

import (
	"errors"
	"net/http"

	"github.com/memaddev/wabot/internal/llm"
)

// codeAIUnavailable is the error code the CRM keys on to show "our AI is down"
// instead of treating the response as a normal reply.
const codeAIUnavailable = "ai_unavailable"

// SetAIHealth attaches the health trackers (see llm.NewHealth): reply tracks the
// customer-reply provider and drives the admin "AI unavailable" banner; other
// (may be nil) tracks the website-builder / Brain models, reported separately so
// a failing secondary model never claims customers are getting holding replies.
func (s *Server) SetAIHealth(reply, other *llm.Health) {
	s.aiHealth, s.aiHealthOther = reply, other
}

// aiHealthView is the GET /api/admin/ai-health body: the reply provider's
// snapshot at the top level, the secondary models' under "other".
type aiHealthView struct {
	Tracked bool `json:"tracked"`
	llm.HealthSnapshot
	Other *llm.HealthSnapshot `json:"other,omitempty"`
}

// adminAIHealth serves GET /api/admin/ai-health: last success, failures in the
// last 15 minutes, last error kind/message, and whether the AI looks down
// (failures and no success since). In-memory — no DB cost for the admin poll.
func (s *Server) adminAIHealth(w http.ResponseWriter, _ *http.Request) {
	if s.aiHealth == nil {
		writeJSON(w, http.StatusOK, map[string]any{"tracked": false})
		return
	}
	v := aiHealthView{Tracked: true, HealthSnapshot: s.aiHealth.Snapshot()}
	if s.aiHealthOther != nil {
		o := s.aiHealthOther.Snapshot()
		v.Other = &o
	}
	writeJSON(w, http.StatusOK, v)
}

// aiUnavailable reports whether err means the AI provider can't serve calls.
func aiUnavailable(err error) bool { return errors.Is(err, llm.ErrProviderUnavailable) }
