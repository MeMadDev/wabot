package httpapi

import (
	"net/http"
	"time"

	"github.com/memaddev/wabot/internal/bot"
)

// GET /api/admin/attention — the operator's "needs you" list (ADMIN_UX_AUDIT
// B2), deterministic, 0 LLM tokens. Items are ordered now → soon → fyi, newest
// first inside a group.
func (s *Server) adminAttention(w http.ResponseWriter, r *http.Request) {
	as, ok := s.store.(bot.AdminAttentionStore)
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, errorString("the attention list requires Postgres — set DATABASE_URL"))
		return
	}
	items, err := as.AdminAttention(r.Context())
	if err != nil {
		s.log.Error("admin attention failed", "error", err)
		writeErr(w, http.StatusInternalServerError, errorString("could not build the attention list"))
		return
	}
	counts := map[string]int{bot.SeverityNow: 0, bot.SeveritySoon: 0, bot.SeverityFYI: 0}
	for _, it := range items {
		counts[it.Severity]++
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items":         items,
		"total":         len(items),
		"counts":        counts,
		"plan_enforced": bot.EnforceWhatsAppPlan,
		"generated_at":  time.Now().UTC(),
	})
}
