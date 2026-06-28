package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/memaddev/wabot/internal/bot"
)

// customer360Store is the subset of PostgresStore the unified Customers ("Customer
// 360") view needs — the persisted spine (customer_profiles): list + detail reads
// plus the writable edit/merge. Postgres-only (graceful in file mode). Named
// distinctly from the storefront-accounts customerStore() in customers.go.
type customer360Store interface {
	ListCustomersByWorkspace(wsID string) ([]bot.CustomerSummary, error)
	GetCustomerByPhone(wsID, phone string) (bot.CustomerProfile, error)
	UpdateProfileFields(wsID, phone, name, email string) (bot.Profile, error)
	MergeProfiles(wsID, keepPhone, mergePhone string) (bot.Profile, error)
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

// PUT /api/customers/{phone} — edit a customer's name/email (writable 360).
func (s *Server) updateCustomer(w http.ResponseWriter, r *http.Request) {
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
	var body struct {
		Name  string `json:"name"`
		Email string `json:"email"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid body: %w", err))
		return
	}
	if e := strings.TrimSpace(body.Email); e != "" && !strings.Contains(e, "@") {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid email"))
		return
	}
	p, err := cs.UpdateProfileFields(wsID, phone, body.Name, body.Email)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// POST /api/customers/{phone}/merge — merge another profile into this one.
// Body: {"merge_phone": "<the duplicate's phone>"} — that profile folds into {phone}.
func (s *Server) mergeCustomer(w http.ResponseWriter, r *http.Request) {
	cs, ok := s.store.(customer360Store)
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, fmt.Errorf("customers require the database backend"))
		return
	}
	wsID := workspaceFromCtx(r.Context())
	keepPhone := chi.URLParam(r, "phone")
	if wsID == "" || keepPhone == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("missing workspace or phone"))
		return
	}
	var body struct {
		MergePhone string `json:"merge_phone"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid body: %w", err))
		return
	}
	if strings.TrimSpace(body.MergePhone) == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("merge_phone is required"))
		return
	}
	p, err := cs.MergeProfiles(wsID, keepPhone, body.MergePhone)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}
