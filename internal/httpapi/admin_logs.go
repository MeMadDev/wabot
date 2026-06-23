package httpapi

import (
	"context"
	"net/http"
	"strconv"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/obs"
)

// logStore is the subset of PostgresStore the Logs & Analytics section needs.
type logStore interface {
	QueryRequestLogs(ctx context.Context, kind string, errorsOnly bool, q string, limit int) ([]obs.RequestLog, error)
	QueryOutboundLogs(ctx context.Context, provider string, errorsOnly bool, limit int) ([]obs.OutboundLog, error)
	QueryAICalls(ctx context.Context, limit int) ([]obs.AICallLog, error)
	LogStats(ctx context.Context, hours int) (bot.LogStats, error)
}

func (s *Server) logStoreOr503(w http.ResponseWriter) (logStore, bool) {
	ls, ok := s.store.(logStore)
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, errorString("logs require Postgres — set DATABASE_URL"))
		return nil, false
	}
	return ls, true
}

func qint(r *http.Request, key string, def int) int {
	if v := r.URL.Query().Get(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

// adminLogRequests — GET /api/admin/logs/requests?kind=&errors=1&q=&limit=
func (s *Server) adminLogRequests(w http.ResponseWriter, r *http.Request) {
	ls, ok := s.logStoreOr503(w)
	if !ok {
		return
	}
	rows, err := ls.QueryRequestLogs(r.Context(),
		r.URL.Query().Get("kind"),
		r.URL.Query().Get("errors") == "1",
		r.URL.Query().Get("q"),
		qint(r, "limit", 100))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if rows == nil {
		rows = []obs.RequestLog{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"rows": rows, "total": len(rows)})
}

// adminLogOutbound — GET /api/admin/logs/outbound?provider=&errors=1&limit=
func (s *Server) adminLogOutbound(w http.ResponseWriter, r *http.Request) {
	ls, ok := s.logStoreOr503(w)
	if !ok {
		return
	}
	rows, err := ls.QueryOutboundLogs(r.Context(),
		r.URL.Query().Get("provider"),
		r.URL.Query().Get("errors") == "1",
		qint(r, "limit", 100))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if rows == nil {
		rows = []obs.OutboundLog{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"rows": rows, "total": len(rows)})
}

// adminLogAI — GET /api/admin/logs/ai?limit=
func (s *Server) adminLogAI(w http.ResponseWriter, r *http.Request) {
	ls, ok := s.logStoreOr503(w)
	if !ok {
		return
	}
	rows, err := ls.QueryAICalls(r.Context(), qint(r, "limit", 100))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if rows == nil {
		rows = []obs.AICallLog{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"rows": rows, "total": len(rows)})
}

// adminLogStats — GET /api/admin/logs/stats?hours=24
func (s *Server) adminLogStats(w http.ResponseWriter, r *http.Request) {
	ls, ok := s.logStoreOr503(w)
	if !ok {
		return
	}
	stats, err := ls.LogStats(r.Context(), qint(r, "hours", 24))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}
