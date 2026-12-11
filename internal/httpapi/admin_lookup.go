package httpapi

import (
	"context"
	"net/http"

	"github.com/memaddev/wabot/internal/bot"
)

// adminLookupStore is the existence check the admin routes run before acting on
// a workspace or task named in the URL.
type adminLookupStore interface {
	WorkspaceExists(ctx context.Context, id string) (bool, error)
	AdminTaskExists(ctx context.Context, id string) (bool, error)
}

var _ adminLookupStore = (*bot.PostgresStore)(nil)

// adminWorkspaceFound answers 404 {"error":"workspace not found"} for an
// unknown or malformed workspace id and returns false: the handler stops. With
// no Postgres store it returns true and the handler answers as it always has.
func (s *Server) adminWorkspaceFound(w http.ResponseWriter, r *http.Request, wsID string) bool {
	ls, ok := s.store.(adminLookupStore)
	if !ok {
		return true
	}
	return s.adminFound(w, "workspace", wsID, func() (bool, error) { return ls.WorkspaceExists(r.Context(), wsID) })
}

// adminTaskFound is adminWorkspaceFound for an admin task id.
func (s *Server) adminTaskFound(w http.ResponseWriter, r *http.Request, id string) bool {
	ls, ok := s.store.(adminLookupStore)
	if !ok {
		return true
	}
	return s.adminFound(w, "task", id, func() (bool, error) { return ls.AdminTaskExists(r.Context(), id) })
}

// serverErr answers 500 with a fixed message and logs the cause; the error
// text (SQLSTATE, table names) never reaches the response body.
func (s *Server) serverErr(w http.ResponseWriter, msg string, err error) {
	s.log.Error(msg, "error", err)
	writeErr(w, http.StatusInternalServerError, errorString(msg))
}

func (s *Server) adminFound(w http.ResponseWriter, what, id string, exists func() (bool, error)) bool {
	found, err := exists()
	if err != nil {
		s.log.Error("admin lookup failed", "kind", what, "id", id, "error", err)
		writeErr(w, http.StatusInternalServerError, errorString("couldn't look up the "+what))
		return false
	}
	if !found {
		writeErr(w, http.StatusNotFound, errorString(what+" not found"))
		return false
	}
	return true
}
