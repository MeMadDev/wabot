package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/consent"
	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/petshop"
	"github.com/memaddev/wabot/internal/products"
	"github.com/memaddev/wabot/internal/scheduler"
	"github.com/memaddev/wabot/internal/subjects"
	"github.com/memaddev/wabot/internal/trial"
)

// The pet shop API (PETSHOP_PLAN slice 2; contract: docs/reference/PET_API.md).
// Everything under /api/pet is workspace-scoped and DARK: every route except
// /status and /activate answers 404 unless the caller's workspace has
// vertical='pet_shop' (pet mode — the look, self-serve) AND a granted pet_shop
// entitlement (admin-granted: test/active/past_due). Actions that put a real
// WhatsApp message (or a Meta template) out additionally need the entitlement
// to be live (403).

// petStore is the store surface the pet shop API uses (PostgresStore).
type petStore interface {
	subjects.Store
	consent.Store
	marketing.Store
	marketing.Connection
	marketing.OptOutStore
	GetWorkspace(id string) (bot.Workspace, error)
	AdoptWorkspaceVertical(ctx context.Context, wsID, vertical string) (string, error)
	WorkspaceHasProductsData(ctx context.Context, wsID string) (bool, error)
	Entitlements(wsID string) ([]products.Entitlement, error)
	EntitledTo(wsID string, sku products.SKU) (bool, error)
	CreateSubjectForPhone(ctx context.Context, wsID, phone, customerName string, sub subjects.Subject) (subjects.Subject, error)
	GetProfileByID(wsID, id string) (bot.Profile, error)
	GetProfileByPhone(wsID, rawPhone string) (bot.Profile, error)
	ListProductsByWorkspace(wsID, vertical string) ([]bot.Product, error)
	SaveProductInWorkspace(wsID, vertical string, p bot.Product) (bot.Product, error)
	CreateCounterBill(ctx context.Context, wsID string, in bot.CounterBillInput) (bot.CounterBill, bool, error)
	CounterBillByKey(ctx context.Context, wsID, key string) (bot.CounterBill, error)
	CounterDaySummary(ctx context.Context, wsID string, since time.Time) (bot.CounterDay, error)
	PetPilotSummary(ctx context.Context, wsID string, since time.Time) (bot.PetPilot, error)
	SetMarketingTemplateFacts(wsID, id, category, body string) error
	GetCounterBill(ctx context.Context, wsID, id string) (bot.CounterBill, error)
	ListCounterBills(ctx context.Context, wsID string, f bot.CounterBillFilter) ([]bot.CounterBill, error)
	VoidCounterBill(ctx context.Context, wsID, id string, window time.Duration) (bot.CounterBill, error)
	SettleCounterBill(ctx context.Context, wsID, id string, method petshop.Payment, at time.Time) (bot.CounterBill, bool, error)
	ListPetParents(ctx context.Context, wsID string, limit int) ([]bot.PetParent, error)
	ListScheduledByCustomer(ctx context.Context, wsID, profileID string, limit int) ([]scheduler.Message, error)
	GetSendWindow(ctx context.Context, wsID string) (scheduler.SendWindow, error)
	SetSendWindow(ctx context.Context, wsID string, w scheduler.SendWindow) error
	CreateTrialRequest(ctx context.Context, r trial.Request) (trial.Request, error)
	LatestTrialRequest(ctx context.Context, wsID, sku string) (trial.Request, bool, error)
	ListTrialRequests(ctx context.Context, status string, limit int) ([]trial.AdminRequest, int, error)
	DeclineTrialRequest(ctx context.Context, id, by string) error
	StartTrial(ctx context.Context, wsID string, sku products.SKU, endsAt time.Time, days int, vertical, by string) (trial.Grant, error)
	EndTrial(ctx context.Context, wsID string, sku products.SKU) error
}

var _ petStore = (*bot.PostgresStore)(nil)

// Error codes returned in {"error": "...", "code": "..."} (PET_API.md).
const (
	petCodeNotFound         = "not_found"
	petCodeInvalid          = "invalid"
	petCodeVerticalConflict = "vertical_conflict"
	petCodeAdminSwitch      = "admin_switch_required" // Products data exists: only the admin switches mode
	petCodeNotLive          = "pet_shop_not_live"
	petCodeNotConnected     = "whatsapp_not_connected"
	petCodeOptedOut         = "opted_out"
	petCodeOutsideWindow    = "outside_window"
	petCodeConsentLocked    = "consent_locked"
	petCodeUndoExpired      = "undo_expired"
	petCodeBillCancelled    = "bill_cancelled"
	petCodeBillNotDue       = "bill_not_due"
	petCodeSendBlocked      = "send_blocked"
	petCodePetNotFound      = "pet_not_found"
	petCodeInternal         = "internal"
	petCodeUnavailable      = "unavailable"
	petCodeRateLimited      = "rate_limited"
	petCodeTooLarge         = "request_too_large"
	petCodeRequestOpen      = "request_open"
	petCodeAlreadyOn        = "already_on"
	petCodePaidPlan         = "paid_plan"
	petCodeAutopayRunning   = "autopay_running"   // a running autopay could not be cancelled: nothing changed
	petCodeAutopayCancelled = "autopay_cancelled" // autopay was cancelled, but the write after it failed
	petCodeNotPetShop       = "not_pet_shop"
)

// petMsgAdminSwitch is the owner-facing line for petCodeAdminSwitch (the web
// shows it as-is after a Pets-landing signup into a Products workspace).
const petMsgAdminSwitch = "Your account already has a WhatsApp bot, products or orders, so it can't switch to SmartSeller Pets by itself. Ask SmartSeller support to switch it for you. Nothing is deleted."

const petMaxBody = 64 << 10

func petErr(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]string{"error": msg, "code": code})
}

func petNotFound(w http.ResponseWriter) { petErr(w, http.StatusNotFound, petCodeNotFound, "not found") }

// petInvalid writes 400 with a validation error's user-facing message (the
// sentinel's "…: " prefix stripped).
func petInvalid(w http.ResponseWriter, err error) {
	msg := err.Error()
	for _, sentinel := range []error{petshop.ErrInvalid, subjects.ErrInvalid, trial.ErrInvalid} {
		if errors.Is(err, sentinel) {
			msg = strings.TrimPrefix(msg, sentinel.Error()+": ")
		}
	}
	petErr(w, http.StatusBadRequest, petCodeInvalid, msg)
}

// petInternal logs err and writes a generic 500 — a raw Go/driver/transport
// error never reaches the client.
func (s *Server) petInternal(w http.ResponseWriter, err error) {
	s.log.Error("pet shop request failed", "error", err)
	petErr(w, http.StatusInternalServerError, petCodeInternal, "something went wrong — please try again")
}

func (s *Server) petStore() (petStore, bool) {
	ps, ok := s.store.(petStore)
	return ps, ok
}

// petRoutes mounts /api/pet (inside the requireWorkspace group).
func (s *Server) petRoutes(r chi.Router) {
	r.Get("/status", s.petStatus)
	r.Post("/activate", s.petActivate)
	r.Get("/trial-request", s.petGetTrialRequest)
	r.Post("/trial-request", s.petCreateTrialRequest)
	r.Group(func(r chi.Router) {
		r.Use(s.requirePetShop)
		r.Get("/today", s.petToday)
		r.Get("/customers", s.petListParents)
		r.Get("/customers/lookup", s.petLookup)
		r.Get("/customers/{cid}", s.petGetCustomer)
		r.Get("/customers/{cid}/scheduled", s.petCustomerScheduled)
		r.Put("/customers/{cid}/consent", s.petSetConsent)
		r.Post("/customers/{cid}/consent/ask", s.petConsentAsk)
		r.Post("/pets", s.petCreate)
		r.Get("/pets/{pid}", s.petGet)
		r.Put("/pets/{pid}", s.petUpdate)
		r.Put("/pets/{pid}/status", s.petSetStatus)
		r.Post("/bills", s.petCreateBill)
		r.Get("/bills", s.petListBills)
		r.Get("/bills/{bid}", s.petGetBill)
		r.Delete("/bills/{bid}", s.petVoidBill)
		r.Post("/bills/{bid}/payment", s.petSettleBill)
		r.Get("/settings/send-window", s.petGetSendWindow)
		r.Put("/settings/send-window", s.petPutSendWindow)
		r.Get("/templates", s.petListTemplates)
		r.Get("/templates/samples", s.petTemplateSamples)
		r.Post("/templates/submit", s.petSubmitTemplates)
	})
}

// requirePetShop answers 404 unless the caller's workspace is in pet mode AND
// holds a granted pet_shop entitlement — the routes behave as if they did not
// exist for everyone else (a pets-host signup alone sees nothing).
func (s *Server) requirePetShop(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ps, ok := s.petStore()
		wsID := workspaceFromCtx(r.Context())
		if !ok || wsID == "" {
			petNotFound(w)
			return
		}
		ws, err := ps.GetWorkspace(wsID)
		if err != nil || ws.Vertical != bot.VerticalPetShop {
			petNotFound(w)
			return
		}
		state, err := petEntitlementState(ps, wsID)
		if err != nil {
			s.petInternal(w, err)
			return
		}
		if !petGranted(state) {
			petNotFound(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// petLive reports whether the workspace's pet shop service is live (active or
// in-grace pet_shop entitlement; All-Access does not count).
func petLive(ps petStore, wsID string) (bool, error) { return ps.EntitledTo(wsID, products.PetShop) }

// requirePetLive writes 403 pet_shop_not_live (or 500) and returns false unless live.
func (s *Server) requirePetLive(w http.ResponseWriter, ps petStore, wsID string) bool {
	live, err := petLive(ps, wsID)
	if err != nil {
		s.petInternal(w, err)
		return false
	}
	if !live {
		petErr(w, http.StatusForbidden, petCodeNotLive, "the pet shop service is not active for this workspace yet")
		return false
	}
	return true
}

type petStatusJSON struct {
	Vertical    string `json:"vertical"`
	Enabled     bool   `json:"enabled"`     // pet mode is on (vertical = pet_shop)
	Entitlement string `json:"entitlement"` // "" (none) | test | active | past_due | canceled
	Granted     bool   `json:"granted"`     // the entitlement unlocks the pet tools
	Live        bool   `json:"live"`
	CanActivate bool   `json:"can_activate"` // pet mode can be turned on self-serve (no vertical, no Products data)
	Period      string `json:"period"`       // "trial" on a free-trial entitlement (running or ended), else ""
	EndsAt      string `json:"ends_at"`      // the trial's end (RFC3339), "" unless Period is "trial"
}

// GET /api/pet/status — available to every workspace (the pets host uses it to
// pick between the activation screen and Today). Reveals only the caller's own state.
func (s *Server) petStatus(w http.ResponseWriter, r *http.Request) {
	ps, ok := s.petStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		petNotFound(w)
		return
	}
	st, err := s.petStatusOf(r.Context(), ps, wsID)
	if err != nil {
		s.petInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) petStatusOf(ctx context.Context, ps petStore, wsID string) (petStatusJSON, error) {
	ws, err := ps.GetWorkspace(wsID)
	if err != nil {
		return petStatusJSON{}, err
	}
	canActivate := ws.Vertical == bot.VerticalNone
	if canActivate {
		has, err := ps.WorkspaceHasProductsData(ctx, wsID)
		if err != nil {
			return petStatusJSON{}, err
		}
		canActivate = !has
	}
	ent, err := petEntitlement(ps, wsID)
	if err != nil {
		return petStatusJSON{}, err
	}
	state := string(ent.State)
	period, endsAt := trialPeriod(ent)
	return petStatusJSON{
		Period:      period,
		EndsAt:      endsAt,
		Vertical:    ws.Vertical,
		Enabled:     ws.Vertical == bot.VerticalPetShop,
		Entitlement: state,
		Granted:     petGranted(state),
		Live:        petEntitlementLive(ent),
		CanActivate: canActivate,
	}, nil
}

// petEntitlement is the workspace's pet_shop entitlement (zero value = none).
func petEntitlement(ps petStore, wsID string) (products.Entitlement, error) {
	ents, err := ps.Entitlements(wsID)
	if err != nil {
		return products.Entitlement{}, err
	}
	for _, e := range ents {
		if e.SKU == products.PetShop {
			return e, nil
		}
	}
	return products.Entitlement{}, nil
}

// petEntitlementState is the workspace's pet_shop entitlement state ("" = none).
func petEntitlementState(ps petStore, wsID string) (string, error) {
	e, err := petEntitlement(ps, wsID)
	return string(e.State), err
}

// trialPeriod is the (period, ends_at) pair the API shows for an entitlement:
// set only for a free trial, running or ended.
func trialPeriod(e products.Entitlement) (period, endsAt string) {
	if e.Period != products.PeriodTrial {
		return "", ""
	}
	return e.Period, e.CurrentPeriodEnd
}

// petGranted: an admin-granted pet_shop entitlement (products.VerticalGranted:
// test, active, past_due) unlocks the pet tools; none / canceled does not.
func petGranted(state string) bool { return products.VerticalGranted(products.State(state)) }

// petEntitlementLive: the entitlement lets real WhatsApp sends out now (as
// petLive: a free trial stops at its end, not at the next ProcessLapses run).
func petEntitlementLive(e products.Entitlement) bool { return e.LiveAt(time.Now()) }

// POST /api/pet/activate — turn on pet mode (the pets look) for the caller's
// workspace. No entitlement needed: the tools stay dark until an admin grants
// pet_shop. Only sets an empty vertical on a workspace with no Products-mode
// data; idempotent when already pet_shop; 409 vertical_conflict for any other
// vertical (never overwritten) and 409 admin_switch_required when Products data
// exists (founder ruling 2026-12-10). Any other switch is admin-only.
func (s *Server) petActivate(w http.ResponseWriter, r *http.Request) {
	ps, ok := s.petStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		petNotFound(w)
		return
	}
	cur, err := ps.AdoptWorkspaceVertical(r.Context(), wsID, bot.VerticalPetShop)
	switch {
	case errors.Is(err, bot.ErrNotFound):
		petNotFound(w)
		return
	case errors.Is(err, bot.ErrHasProductsData):
		petErr(w, http.StatusConflict, petCodeAdminSwitch, petMsgAdminSwitch)
		return
	case err != nil:
		s.petInternal(w, err)
		return
	case cur != bot.VerticalPetShop:
		petErr(w, http.StatusConflict, petCodeVerticalConflict, "this account already runs a different business system")
		return
	}
	st, err := s.petStatusOf(r.Context(), ps, wsID)
	if err != nil {
		s.petInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// decodePet reads a JSON body capped at petMaxBody; on failure it writes 413
// request_too_large (over the cap) or 400 invalid.
func decodePet(w http.ResponseWriter, r *http.Request, v any) bool {
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, petMaxBody)).Decode(v)
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		petErr(w, http.StatusRequestEntityTooLarge, petCodeTooLarge, fmt.Sprintf("request too large (max %d KB)", petMaxBody>>10))
		return false
	case err != nil:
		petErr(w, http.StatusBadRequest, petCodeInvalid, "invalid JSON body")
		return false
	}
	return true
}
