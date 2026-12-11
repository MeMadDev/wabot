package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/marketing"
)

// customer360Store is the subset of PostgresStore the unified Customers ("Customer
// 360") view needs — the persisted spine (customer_profiles): list + detail reads
// plus the writable edit/merge and the per-mode re-subscribe. Reads are per mode
// (the active mode from requireWorkspace). Postgres-only (graceful in file mode).
// Named distinctly from the storefront-accounts customerStore() in customers.go.
type customer360Store interface {
	ListCustomersByWorkspace(wsID, vertical string) ([]bot.CustomerSummary, error)
	GetCustomerByPhone(wsID, vertical, phone string) (bot.CustomerProfile, error)
	CustomerInMode(ctx context.Context, wsID, vertical, phone string) (bool, error)
	ResubscribeInMode(ctx context.Context, wsID, vertical, phone, actor, reason string) (bot.ResubscribeResult, error)
	UpdateProfileFields(wsID, phone, name, email string) (bot.Profile, error)
	MergeProfiles(wsID, keepPhone, mergePhone string) (bot.Profile, error)
}

// GET /api/customers — the active mode's customers, unified by phone.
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
	list, err := cs.ListCustomersByWorkspace(wsID, modeFromCtx(r.Context()))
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
		writeErr(w, http.StatusServiceUnavailable, errorString("customers require the database backend"))
		return
	}
	wsID := workspaceFromCtx(r.Context())
	phone := chi.URLParam(r, "phone")
	if wsID == "" || phone == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("missing workspace or phone"))
		return
	}
	prof, err := cs.GetCustomerByPhone(wsID, modeFromCtx(r.Context()), phone)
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
		writeErr(w, http.StatusServiceUnavailable, errorString("customers require the database backend"))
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
	if !customersInMode(w, r, cs, wsID, phone) {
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
		writeErr(w, http.StatusServiceUnavailable, errorString("customers require the database backend"))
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
	if !customersInMode(w, r, cs, wsID, keepPhone, body.MergePhone) {
		return
	}
	p, err := cs.MergeProfiles(wsID, keepPhone, body.MergePhone)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// codeNotCustomerInMode: the phone is not a customer of the active mode.
const codeNotCustomerInMode = "customer_not_in_mode"

// customersInMode reports whether every phone is a customer of the active mode;
// otherwise it writes 404 customer_not_in_mode (or 500) and returns false. A
// write from one mode must never reach a person known only to the other.
func customersInMode(w http.ResponseWriter, r *http.Request, cs customer360Store, wsID string, phones ...string) bool {
	for _, phone := range phones {
		in, err := cs.CustomerInMode(r.Context(), wsID, modeFromCtx(r.Context()), phone)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return false
		}
		if !in {
			writeJSON(w, http.StatusNotFound, map[string]string{
				"error": "this customer is not in this mode", "code": codeNotCustomerInMode})
			return false
		}
	}
	return true
}

// resubscribeMaxReason caps the staff reason kept in the audit trail;
// resubscribeMaxBody caps the request body.
const (
	resubscribeMaxReason = 500
	resubscribeMaxBody   = 4 << 10
)

// resubscribeResp is POST /api/customers/{phone}/resubscribe's body.
type resubscribeResp struct {
	Phone string `json:"phone"`
	bot.ResubscribeResult
}

// POST /api/customers/{phone}/resubscribe — staff turn WhatsApp messages back on
// for this customer in the ACTIVE mode only (founder 2026-12-10): their STOP for
// this mode is removed; an all-mode opt-out from before modes existed is narrowed
// to every other mode. The reminders consent is not changed (only the customer
// can grant it again). 404 customer_not_in_mode for a phone that is not a
// customer of the active mode. Idempotent. Body (optional): {"reason": "..."}
// (≤ resubscribeMaxReason chars); the signed-in user and the reason go to the
// append-only audit trail (contact_optout_events); 401 without a signed-in user.
func (s *Server) resubscribeCustomer(w http.ResponseWriter, r *http.Request) {
	cs, ok := s.store.(customer360Store)
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, errorString("customers require the database backend"))
		return
	}
	wsID, mode := workspaceFromCtx(r.Context()), modeFromCtx(r.Context())
	phone := marketing.NormalizePhone(chi.URLParam(r, "phone"))
	if wsID == "" || phone == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("a valid phone number is required"))
		return
	}
	actor := ownerFromCtx(r.Context())
	if actor == "" {
		writeErr(w, http.StatusUnauthorized, fmt.Errorf("sign in to re-subscribe a customer"))
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, resubscribeMaxBody)).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid body: %w", err))
		return
	}
	if len(body.Reason) > resubscribeMaxReason {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("reason is too long (max %d characters)", resubscribeMaxReason))
		return
	}
	if !customersInMode(w, r, cs, wsID, phone) {
		return
	}
	res, err := cs.ResubscribeInMode(r.Context(), wsID, mode, phone, actor, body.Reason)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.log.Info("customer re-subscribed by staff", "workspace", wsID, "vertical", mode,
		"mode_cleared", res.ModeCleared, "legacy_split", res.LegacySplit)
	writeJSON(w, http.StatusOK, resubscribeResp{Phone: phone, ResubscribeResult: res})
}
