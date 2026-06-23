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
	QueryRequestLogs(ctx context.Context, kind, statusClass, q string, limit, offset int) ([]obs.RequestLog, int, error)
	QueryOutboundLogs(ctx context.Context, provider, statusClass string, limit, offset int) ([]obs.OutboundLog, int, error)
	QueryAICalls(ctx context.Context, success string, limit, offset int) ([]obs.AICallLog, int, error)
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

// pageParams reads page (1-based) + page_size and returns (limit, offset). page_size
// is clamped to [1,200].
func pageParams(r *http.Request) (limit, offset int) {
	size := qint(r, "page_size", 25)
	if size < 1 {
		size = 1
	}
	if size > 200 {
		size = 200
	}
	page := qint(r, "page", 1)
	if page < 1 {
		page = 1
	}
	return size, (page - 1) * size
}

// adminLogRequests — GET /api/admin/logs/requests?kind=&status=&q=&page=&page_size=
func (s *Server) adminLogRequests(w http.ResponseWriter, r *http.Request) {
	ls, ok := s.logStoreOr503(w)
	if !ok {
		return
	}
	limit, offset := pageParams(r)
	rows, total, err := ls.QueryRequestLogs(r.Context(),
		r.URL.Query().Get("kind"),
		r.URL.Query().Get("status"),
		r.URL.Query().Get("q"),
		limit, offset)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if rows == nil {
		rows = []obs.RequestLog{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"rows": rows, "total": total})
}

// adminLogOutbound — GET /api/admin/logs/outbound?provider=&status=&page=&page_size=
func (s *Server) adminLogOutbound(w http.ResponseWriter, r *http.Request) {
	ls, ok := s.logStoreOr503(w)
	if !ok {
		return
	}
	limit, offset := pageParams(r)
	rows, total, err := ls.QueryOutboundLogs(r.Context(),
		r.URL.Query().Get("provider"),
		r.URL.Query().Get("status"),
		limit, offset)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if rows == nil {
		rows = []obs.OutboundLog{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"rows": rows, "total": total})
}

// adminLogAI — GET /api/admin/logs/ai?success=&page=&page_size=
func (s *Server) adminLogAI(w http.ResponseWriter, r *http.Request) {
	ls, ok := s.logStoreOr503(w)
	if !ok {
		return
	}
	limit, offset := pageParams(r)
	rows, total, err := ls.QueryAICalls(r.Context(), r.URL.Query().Get("success"), limit, offset)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if rows == nil {
		rows = []obs.AICallLog{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"rows": rows, "total": total})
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
