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
)

// The pet shop API (PETSHOP_PLAN slice 2; contract: docs/reference/PET_API.md).
// Everything under /api/pet is workspace-scoped and DARK: every route except
// /status and /activate answers 404 unless the caller's workspace has
// vertical='pet_shop'. Actions that put a real WhatsApp message (or a Meta
// template) out additionally need the pet_shop entitlement to be live (403).

// petStore is the store surface the pet shop API uses (PostgresStore).
type petStore interface {
	subjects.Store
	consent.Store
	marketing.Store
	marketing.Connection
	marketing.OptOutStore
	GetWorkspace(id string) (bot.Workspace, error)
	SetWorkspaceVertical(ctx context.Context, wsID, vertical string) error
	Entitlements(wsID string) ([]products.Entitlement, error)
	EntitledTo(wsID string, sku products.SKU) (bool, error)
	CreateSubjectForPhone(ctx context.Context, wsID, phone, customerName string, sub subjects.Subject) (subjects.Subject, error)
	WhatsAppOptedOut(ctx context.Context, wsID, phone string) (bool, error)
	GetProfileByID(wsID, id string) (bot.Profile, error)
	GetProfileByPhone(wsID, rawPhone string) (bot.Profile, error)
	ListProductsByWorkspace(wsID string) ([]bot.Product, error)
	SaveProductInWorkspace(wsID string, p bot.Product) (bot.Product, error)
	CreateCounterBill(ctx context.Context, wsID string, in bot.CounterBillInput) (bot.CounterBill, bool, error)
	CounterBillByKey(ctx context.Context, wsID, key string) (bot.CounterBill, error)
	CounterDaySummary(ctx context.Context, wsID string, since time.Time) (bot.CounterDay, error)
	SetMarketingTemplateFacts(wsID, id, category, body string) error
	GetCounterBill(ctx context.Context, wsID, id string) (bot.CounterBill, error)
	ListCounterBills(ctx context.Context, wsID string, since time.Time, limit int) ([]bot.CounterBill, error)
	VoidCounterBill(ctx context.Context, wsID, id string, window time.Duration) (bot.CounterBill, error)
	ListPetParents(ctx context.Context, wsID string, limit int) ([]bot.PetParent, error)
	ListScheduledByCustomer(ctx context.Context, wsID, profileID string, limit int) ([]scheduler.Message, error)
	GetSendWindow(ctx context.Context, wsID string) (scheduler.SendWindow, error)
	SetSendWindow(ctx context.Context, wsID string, w scheduler.SendWindow) error
}

var _ petStore = (*bot.PostgresStore)(nil)

// Error codes returned in {"error": "...", "code": "..."} (PET_API.md).
const (
	petCodeNotFound      = "not_found"
	petCodeInvalid       = "invalid"
	petCodeNotGranted    = "pet_shop_not_granted"
	petCodeNotLive       = "pet_shop_not_live"
	petCodeNotConnected  = "whatsapp_not_connected"
	petCodeOptedOut      = "opted_out"
	petCodeOutsideWindow = "outside_window"
	petCodeConsentLocked = "consent_locked"
	petCodeUndoExpired   = "undo_expired"
	petCodeSendBlocked   = "send_blocked"
	petCodePetNotFound   = "pet_not_found"
	petCodeInternal      = "internal"
	petCodeUnavailable   = "unavailable"
	petCodeRateLimited   = "rate_limited"
	petCodeTooLarge      = "request_too_large"
)

const petMaxBody = 64 << 10

func petErr(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]string{"error": msg, "code": code})
}

func petNotFound(w http.ResponseWriter) { petErr(w, http.StatusNotFound, petCodeNotFound, "not found") }

// petInvalid writes 400 with a validation error's user-facing message (the
// sentinel's "…: " prefix stripped).
func petInvalid(w http.ResponseWriter, err error) {
	msg := err.Error()
	for _, sentinel := range []error{petshop.ErrInvalid, subjects.ErrInvalid} {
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
		r.Get("/settings/send-window", s.petGetSendWindow)
		r.Put("/settings/send-window", s.petPutSendWindow)
		r.Get("/templates", s.petListTemplates)
		r.Post("/templates/submit", s.petSubmitTemplates)
	})
}

// requirePetShop answers 404 unless the caller's workspace runs the pet shop
// vertical — the routes behave as if they did not exist for everyone else.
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
	Enabled     bool   `json:"enabled"`
	Entitlement string `json:"entitlement"` // "" (none) | test | active | past_due | canceled
	Live        bool   `json:"live"`
	CanActivate bool   `json:"can_activate"`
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
	st, err := s.petStatusOf(ps, wsID)
	if err != nil {
		s.petInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) petStatusOf(ps petStore, wsID string) (petStatusJSON, error) {
	ws, err := ps.GetWorkspace(wsID)
	if err != nil {
		return petStatusJSON{}, err
	}
	ents, err := ps.Entitlements(wsID)
	if err != nil {
		return petStatusJSON{}, err
	}
	st := petStatusJSON{Vertical: ws.Vertical, Enabled: ws.Vertical == bot.VerticalPetShop}
	for _, e := range ents {
		if e.SKU == products.PetShop {
			st.Entitlement = string(e.State)
		}
	}
	st.Live = st.Entitlement == string(products.StateActive) || st.Entitlement == string(products.StatePastDue)
	st.CanActivate = !st.Enabled && petActivatable(st.Entitlement)
	return st, nil
}

// petActivatable: a granted (or trial "test") pet_shop entitlement may switch the
// workspace to the vertical; none / canceled may not.
func petActivatable(state string) bool {
	switch products.State(state) {
	case products.StateTest, products.StateActive, products.StatePastDue:
		return true
	}
	return false
}

// POST /api/pet/activate — switch the caller's workspace to the pet shop
// vertical. Only with a pet_shop entitlement (granted by an admin), so a plain
// signup can never turn it on by itself. Idempotent.
func (s *Server) petActivate(w http.ResponseWriter, r *http.Request) {
	ps, ok := s.petStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		petNotFound(w)
		return
	}
	st, err := s.petStatusOf(ps, wsID)
	if err != nil {
		s.petInternal(w, err)
		return
	}
	if !st.Enabled {
		if !petActivatable(st.Entitlement) {
			petErr(w, http.StatusForbidden, petCodeNotGranted, "the pet shop service has not been enabled for this account")
			return
		}
		if err := ps.SetWorkspaceVertical(r.Context(), wsID, bot.VerticalPetShop); err != nil {
			s.petInternal(w, err)
			return
		}
		st.Vertical, st.Enabled, st.CanActivate = bot.VerticalPetShop, true, false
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
