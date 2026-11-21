package httpapi

import (
	"net/http"
	"time"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/products"
)

// aiBudgetStore is the daily AI budget (PostgresStore). Absent in file mode.
type aiBudgetStore interface {
	ReserveAICall(wsID, kind string, limit int) (bool, error)
}

// testChatRL bounds Test chat per workspace per minute (the daily budget is the
// real ceiling; this stops a tight loop), testChatIPRL per client IP across
// workspaces (one person scripting many free signups).
var (
	testChatRL   = newRateLimiter(20, time.Minute)
	testChatIPRL = newRateLimiter(40, time.Minute)
)

// Test chat input caps: what one request may send to the LLM.
const (
	maxTestChatBody    = 64 << 10
	maxTestChatText    = 1000 // chars in the new message
	maxTestChatHistory = 12   // prior turns kept (matches the live bot's history window)
	maxTestChatTurn    = 1000 // chars per prior turn
)

// reserveAI takes one call from the workspace's daily budget for an AI feature.
// On refusal it writes a 429 and returns false. A lookup error fails OPEN (logged)
// so a database blip never breaks the product; the per-minute limiters still apply.
func (s *Server) reserveAI(w http.ResponseWriter, wsID, kind string) bool {
	st, ok := s.store.(aiBudgetStore)
	if !ok || wsID == "" {
		return true
	}
	live := s.entitled(wsID, products.WhatsApp)
	ok, err := st.ReserveAICall(wsID, kind, bot.AIDailyLimit(kind, live))
	if err != nil {
		s.log.Error("ai budget reserve failed, allowing call", "workspace", wsID, "kind", kind, "error", err)
		return true
	}
	if !ok {
		s.log.Warn("ai daily budget reached", "workspace", wsID, "kind", kind, "live", live)
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"error": aiBudgetMessage(kind),
			"code":  "ai_daily_limit",
		})
		return false
	}
	return true
}

func aiBudgetMessage(kind string) string {
	switch kind {
	case bot.AITestChat:
		return "You've reached today's Test chat limit. It resets at midnight — your live bot is not affected."
	case bot.AIBrief:
		return "The Daily Brief has been refreshed as often as it can be today. Try again tomorrow."
	default:
		return "You've reached today's limit for this AI feature. It resets at midnight."
	}
}

// trimTestHistory keeps the newest maxTestChatHistory turns, each capped, so a
// client can't stuff a huge transcript into one LLM call.
func trimTestHistory[T any](h []T, text func(*T) *string) []T {
	if len(h) > maxTestChatHistory {
		h = h[len(h)-maxTestChatHistory:]
	}
	for i := range h {
		if p := text(&h[i]); len([]rune(*p)) > maxTestChatTurn {
			*p = string([]rune(*p)[:maxTestChatTurn])
		}
	}
	return h
}
