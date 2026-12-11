package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/products"
	"github.com/memaddev/wabot/internal/trial"
)

// SmartSeller Pets free trial (PET_TRIAL_PLAN.md; contract in PET_API.md): the
// owner asks, a platform admin grants a timed trial. The trial is the pet_shop
// entitlement row alone — a live pet_shop row also makes WhatsApp live
// (products.Satisfies), so no other product's row is ever written here.

// Trial requests are rare; the limits only stop a script filling the admin inbox.
var (
	petTrialWSRL = newRateLimiter(3, time.Hour)  // per workspace
	petTrialIPRL = newRateLimiter(10, time.Hour) // per client IP
)

const (
	adminTrialRequestsMax = 200
	// WhatsApp during a Pets trial: the shop's own live plan, or the trial itself.
	trialWhatsAppOwnPlan = "own_plan"
	trialWhatsAppCovered = "covered_by_trial"
)

type trialRequestJSON struct {
	ID            string `json:"id"`
	Status        string `json:"status"`
	ShopName      string `json:"shop_name"`
	City          string `json:"city"`
	WhatsAppPhone string `json:"whatsapp_phone"`
	Note          string `json:"note"`
	CreatedAt     string `json:"created_at"`
}

func toTrialRequestJSON(r trial.Request) trialRequestJSON {
	return trialRequestJSON{ID: r.ID, Status: r.Status, ShopName: r.ShopName, City: r.City,
		WhatsAppPhone: r.WhatsAppPhone, Note: r.Note, CreatedAt: r.CreatedAt.UTC().Format(time.RFC3339)}
}

type adminTrialRequestJSON struct {
	trialRequestJSON
	SKU         string `json:"sku"`
	WorkspaceID string `json:"workspace_id"`
	OwnerID     string `json:"owner_id"`
	OwnerEmail  string `json:"owner_email"`
}

// GET /api/pet/trial-request — the caller's latest request, or null.
func (s *Server) petGetTrialRequest(w http.ResponseWriter, r *http.Request) {
	ps, ok := s.petStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		petNotFound(w)
		return
	}
	req, found, err := ps.LatestTrialRequest(r.Context(), wsID, string(products.PetShop))
	if err != nil {
		s.petInternal(w, err)
		return
	}
	var out *trialRequestJSON
	if found {
		v := toTrialRequestJSON(req)
		out = &v
	}
	writeJSON(w, http.StatusOK, map[string]any{"request": out})
}

// POST /api/pet/trial-request {shop_name, city, whatsapp_phone, note?} — ask for
// a free trial. Only a pet-mode workspace may ask (pets signup sets the vertical
// before the form shows); it changes nothing but the inbox: no entitlement.
func (s *Server) petCreateTrialRequest(w http.ResponseWriter, r *http.Request) {
	ps, ok := s.petStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		petNotFound(w)
		return
	}
	ws, err := ps.GetWorkspace(wsID)
	if err != nil {
		s.petInternal(w, err)
		return
	}
	if ws.Vertical != bot.VerticalPetShop {
		petErr(w, http.StatusForbidden, petCodeNotPetShop, "SmartSeller Pets trials are for pet shop accounts")
		return
	}
	var body struct {
		ShopName      string `json:"shop_name"`
		City          string `json:"city"`
		WhatsAppPhone string `json:"whatsapp_phone"`
		Note          string `json:"note"`
	}
	if !decodePet(w, r, &body) {
		return
	}
	req := trial.Request{WorkspaceID: wsID, SKU: string(products.PetShop), ShopName: body.ShopName, City: body.City,
		WhatsAppPhone: body.WhatsAppPhone, Note: body.Note, RequestedBy: ownerFromCtx(r.Context())}
	if err := req.Clean(); err != nil {
		petInvalid(w, err)
		return
	}
	if !petTrialWSRL.allow(wsID) || !petTrialIPRL.allow(clientIP(r)) {
		petErr(w, http.StatusTooManyRequests, petCodeRateLimited, "too many requests — please try again later")
		return
	}
	live, err := petLive(ps, wsID)
	if err != nil {
		s.petInternal(w, err)
		return
	}
	if live {
		petErr(w, http.StatusConflict, petCodeAlreadyOn, "SmartSeller Pets is already on for this account")
		return
	}
	created, err := ps.CreateTrialRequest(r.Context(), req)
	switch {
	case errors.Is(err, trial.ErrRequestOpen):
		writeJSON(w, http.StatusConflict, map[string]any{"error": "your request is already with us",
			"code": petCodeRequestOpen, "request": toTrialRequestJSON(created)})
	case errors.Is(err, trial.ErrNotFound):
		petNotFound(w)
	case err != nil:
		s.petInternal(w, err)
	default:
		s.log.Info("pet trial requested", "ws", wsID, "request", created.ID)
		writeJSON(w, http.StatusCreated, map[string]any{"request": toTrialRequestJSON(created)})
	}
}

// GET /api/admin/trial-requests?status=open|approved|declined|all (default open).
func (s *Server) adminListTrialRequests(w http.ResponseWriter, r *http.Request) {
	ps, ok := s.petStore()
	if !ok {
		petErr(w, http.StatusServiceUnavailable, petCodeUnavailable, "trial requests require Postgres")
		return
	}
	status := r.URL.Query().Get("status")
	switch status {
	case "":
		status = trial.StatusOpen
	case "all":
		status = ""
	case trial.StatusOpen, trial.StatusApproved, trial.StatusDeclined:
	default:
		petErr(w, http.StatusBadRequest, petCodeInvalid, "status must be open, approved, declined or all")
		return
	}
	list, open, err := ps.ListTrialRequests(r.Context(), status, adminTrialRequestsMax)
	if err != nil {
		s.petInternal(w, err)
		return
	}
	out := make([]adminTrialRequestJSON, 0, len(list))
	for _, req := range list {
		out = append(out, adminTrialRequestJSON{trialRequestJSON: toTrialRequestJSON(req.Request), SKU: req.SKU,
			WorkspaceID: req.WorkspaceID, OwnerID: req.OwnerID, OwnerEmail: req.OwnerEmail})
	}
	writeJSON(w, http.StatusOK, map[string]any{"requests": out, "open_count": open})
}

// POST /api/admin/trial-requests/{id}/decline — close an open request.
func (s *Server) adminDeclineTrialRequest(w http.ResponseWriter, r *http.Request) {
	ps, ok := s.petStore()
	if !ok {
		petErr(w, http.StatusServiceUnavailable, petCodeUnavailable, "trial requests require Postgres")
		return
	}
	id := chi.URLParam(r, "id")
	switch err := ps.DeclineTrialRequest(r.Context(), id, ownerFromCtx(r.Context())); {
	case errors.Is(err, trial.ErrNotFound):
		petErr(w, http.StatusNotFound, petCodeNotFound, "no open request with that id")
	case err != nil:
		s.petInternal(w, err)
	default:
		s.log.Info("admin declined trial request", "request", id, "admin", emailFromCtx(r.Context()))
		w.WriteHeader(http.StatusNoContent)
	}
}

type adminPetTrialJSON struct {
	PetTools string `json:"pet_tools"`
	Period   string `json:"period"`
	EndsAt   string `json:"ends_at"`
	WhatsApp string `json:"whatsapp"` // own_plan | covered_by_trial (informational)
	Vertical string `json:"vertical"`
}

// POST /api/admin/workspaces/{wsID}/pet/trial {"days":1..90,"pet_mode":true} —
// start the free trial, or move a running trial's end (days count from today).
func (s *Server) adminStartPetTrial(w http.ResponseWriter, r *http.Request) {
	ps, ok := s.petStore()
	if !ok {
		petErr(w, http.StatusServiceUnavailable, petCodeUnavailable, "trials require Postgres")
		return
	}
	var body struct {
		Days    int  `json:"days"`
		PetMode bool `json:"pet_mode"`
	}
	if !decodePet(w, r, &body) {
		return
	}
	if !trial.ValidDays(body.Days) {
		petErr(w, http.StatusBadRequest, petCodeInvalid, "days must be between 1 and 90")
		return
	}
	wsID := chi.URLParam(r, "wsID")
	vertical := bot.VerticalNone
	if body.PetMode {
		vertical = bot.VerticalPetShop
	}
	ctx := r.Context()
	start := func() (trial.Grant, error) {
		return ps.StartTrial(ctx, wsID, products.PetShop, trial.EndsAt(time.Now(), body.Days), body.Days,
			vertical, ownerFromCtx(ctx))
	}
	grant, err := start()
	if errors.Is(err, products.ErrAutopayRunning) {
		var done bool
		if grant, done, err = s.startTrialAfterAutopayCancel(ctx, w, wsID, start); done {
			return
		}
	}
	switch {
	case s.autopayErrResponse(w, wsID, products.PetShop, err):
		return
	case errors.Is(err, trial.ErrNotFound):
		petErr(w, http.StatusNotFound, petCodeNotFound, "workspace not found")
		return
	case errors.Is(err, trial.ErrVerticalConflict):
		petErr(w, http.StatusConflict, petCodeVerticalConflict, "this account already runs a different business system")
		return
	case errors.Is(err, trial.ErrPaidPlan):
		petErr(w, http.StatusConflict, petCodePaidPlan, "SmartSeller Pets is already active here on a paid or lifetime plan — a trial would replace it")
		return
	case err != nil:
		s.petInternal(w, err)
		return
	}
	out := adminPetTrialJSON{PetTools: string(products.StateActive), Period: products.PeriodTrial,
		EndsAt: grant.EndsAt.Format(time.RFC3339), WhatsApp: trialWhatsAppCovered, Vertical: grant.Vertical}
	if grant.OwnWhatsApp {
		out.WhatsApp = trialWhatsAppOwnPlan
	}
	s.log.Info("admin started pet trial", "ws", wsID, "days", body.Days, "ends_at", out.EndsAt,
		"whatsapp", out.WhatsApp, "admin", emailFromCtx(r.Context()))
	writeJSON(w, http.StatusOK, out)
}

// startTrialAfterAutopayCancel handles a Pets row still linked to a running
// subscription (a lapsed plan): it cancels the subscription at Razorpay (the
// trial replaces it), then runs start again. done means it already answered:
// nothing was cancelled, or the cancel went through and the trial still could
// not start (said so truthfully: the subscription IS cancelled).
func (s *Server) startTrialAfterAutopayCancel(ctx context.Context, w http.ResponseWriter, wsID string, start func() (trial.Grant, error)) (trial.Grant, bool, error) {
	es, ok := s.entitlementStore()
	if !ok {
		return trial.Grant{}, s.autopayErrResponse(w, wsID, products.PetShop, products.ErrAutopayRunning), nil
	}
	subID, err := s.autopayGuard(es).CancelRunning(ctx, wsID, products.PetShop)
	switch {
	case subID == "" && err != nil: // nothing was cancelled
		if !s.autopayErrResponse(w, wsID, products.PetShop, err) {
			s.petInternal(w, err)
		}
		return trial.Grant{}, true, nil
	case subID == "": // no longer running: just retry
		grant, err := start()
		return grant, false, err
	}
	s.log.Info("admin entitlement: autopay subscription cancelled", "ws", wsID, "sku", products.PetShop, "sub", subID)
	var grant trial.Grant
	if err == nil {
		grant, err = start()
	}
	if err != nil {
		s.log.Error("admin pet trial: not started after the autopay cancel", "ws", wsID, "sub", subID, "error", err)
		petErr(w, http.StatusConflict, petCodeAutopayCancelled, "The autopay subscription was cancelled at Razorpay, but the trial was not started ("+trialRefusal(err)+"). Nothing else changed: try Start trial again.")
		return trial.Grant{}, true, nil
	}
	return grant, false, nil
}

// trialRefusal is a short reason a trial start was refused, for an operator.
func trialRefusal(err error) string {
	switch {
	case errors.Is(err, trial.ErrVerticalConflict):
		return "this workspace runs a different business system"
	case errors.Is(err, trial.ErrPaidPlan):
		return "SmartSeller Pets is active on a paid or lifetime plan"
	case errors.Is(err, products.ErrAutopayRunning):
		return "another autopay subscription was linked meanwhile"
	}
	return "a server error"
}

// DELETE /api/admin/workspaces/{wsID}/pet/trial — end a running trial now.
// Idempotent: 204 as well when no trial is running.
func (s *Server) adminEndPetTrial(w http.ResponseWriter, r *http.Request) {
	ps, ok := s.petStore()
	if !ok {
		petErr(w, http.StatusServiceUnavailable, petCodeUnavailable, "trials require Postgres")
		return
	}
	wsID := chi.URLParam(r, "wsID")
	switch err := ps.EndTrial(r.Context(), wsID, products.PetShop); {
	case errors.Is(err, trial.ErrNotFound):
		petErr(w, http.StatusNotFound, petCodeNotFound, "workspace not found")
	case errors.Is(err, trial.ErrPaidPlan):
		petErr(w, http.StatusConflict, petCodePaidPlan, "SmartSeller Pets is not on a trial here — change it from the product grant instead")
	case err != nil:
		s.petInternal(w, err)
	default:
		s.log.Info("admin ended pet trial", "ws", wsID, "admin", emailFromCtx(r.Context()))
		w.WriteHeader(http.StatusNoContent)
	}
}
