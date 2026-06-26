package httpapi

import (
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/memaddev/wabot/internal/bot"
)

// customer360Store is the subset of PostgresStore the unified Customers ("Customer
// 360") view needs — read-only aggregation by phone across orders, conversations,
// marketing contacts and reputation. Postgres-only (graceful in file mode). Named
// distinctly from the storefront-accounts customerStore() in customers.go.
type customer360Store interface {
	ListCustomersByWorkspace(wsID string) ([]bot.CustomerSummary, error)
	GetCustomerByPhone(wsID, phone string) (bot.CustomerProfile, error)
}

// GET /api/customers — every known customer in the workspace, unified by phone.
func (s *Server) listCustomers(w http.ResponseWriter, r *http.Request) {
	cs, ok := s.store.(customer360Store)
	if !ok {
		writeJSON(w, http.StatusOK, []bot.CustomerSummary{})
		return
	}
	wsID := workspaceFromCtx(r.Context())
	if wsID == "" {
		writeJSON(w, http.StatusOK, []bot.CustomerSummary{})
		return
	}
	list, err := cs.ListCustomersByWorkspace(wsID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if list == nil {
		list = []bot.CustomerSummary{}
	}
	writeJSON(w, http.StatusOK, list)
}

// GET /api/customers/{phone} — the full 360 profile (orders, chat, reviews, timeline).
func (s *Server) getCustomer(w http.ResponseWriter, r *http.Request) {
	cs, ok := s.store.(customer360Store)
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, fmt.Errorf("customers require the database backend"))
		return
	}
	wsID := workspaceFromCtx(r.Context())
	phone := chi.URLParam(r, "phone")
	if wsID == "" || phone == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("missing workspace or phone"))
		return
	}
	prof, err := cs.GetCustomerByPhone(wsID, phone)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, prof)
}
