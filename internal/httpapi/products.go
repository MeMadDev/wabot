package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/products"
)

// Per-product packaging (PRODUCTS_PLAN.md). The price book is admin-editable; each
// workspace holds an entitlement per product. Enforcement (gating the go-live
// endpoints) lands in a later slice — these S1 routes are read + admin only.

func (s *Server) entitlementStore() (products.Store, bool) {
	es, ok := s.store.(products.Store)
	return es, ok
}

// requireEntitlement gates a "go-live" action (publish a site, connect WhatsApp,
// activate reviews). Returns true if the workspace may proceed; otherwise writes
// 402 Payment Required and returns false. Fails OPEN in file/dev mode and on a
// transient store error, so a DB hiccup never breaks a paid customer's go-live.
func (s *Server) requireEntitlement(w http.ResponseWriter, wsID string, sku products.SKU) bool {
	es, ok := s.entitlementStore()
	if !ok || wsID == "" {
		return true
	}
	entitled, err := es.EntitledTo(wsID, sku)
	if err != nil {
		return true // fail open on infra error
	}
	if !entitled {
		writeJSON(w, http.StatusPaymentRequired, map[string]any{
			"error":       "Go live with this product to publish it — upgrade in Plans & Products.",
			"product":     string(sku),
			"upgrade_url": "/billing",
		})
		return false
	}
	return true
}

// entitled reports whether a workspace may use a product's live features (no HTTP
// side effects). Used by runtime gates (e.g. the WhatsApp webhook). Fails OPEN.
func (s *Server) entitled(wsID string, sku products.SKU) bool {
	es, ok := s.entitlementStore()
	if !ok || wsID == "" {
		return true
	}
	ok2, err := es.EntitledTo(wsID, sku)
	if err != nil {
		return true
	}
	return ok2
}

// priceBook returns the live price book, falling back to the Go defaults when
// there's no Postgres store (file/dev mode) or the table is empty.
func (s *Server) priceBook() []products.Product {
	if es, ok := s.entitlementStore(); ok {
		if pricing, err := es.Pricing(); err == nil && len(pricing) > 0 {
			return pricing
		}
	}
	return products.Defaults
}

// getProducts serves GET /api/plans — the per-product price book
// (workspace-independent). NOT /api/products, which is the shared catalogue.
func (s *Server) getProducts(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"products": s.priceBook()})
}

// Public price-book guardrails. The data is PUBLIC (the same prices render on the
// marketing site), so this endpoint is intentionally unauthenticated — auth is not
// possible there (no login) and would protect nothing. Instead we apply the same
// guardrail every other /public endpoint uses: a per-IP rate limit, plus a short
// in-memory cache so an open, DB-backed endpoint can't be hammered into load.
var (
	publicPlansRL = newRateLimiter(60, time.Minute) // per client IP
	plansCacheMu  sync.Mutex
	plansCache    []products.Product
	plansCacheAt  time.Time
)

const plansCacheTTL = time.Minute

// publicPlans serves GET /public/plans for the unauthenticated marketing site.
func (s *Server) publicPlans(w http.ResponseWriter, r *http.Request) {
	if !publicPlansRL.allow(clientIP(r)) {
		writeErr(w, http.StatusTooManyRequests, errorString("rate limit exceeded — try again shortly"))
		return
	}
	plansCacheMu.Lock()
	if plansCache == nil || time.Since(plansCacheAt) > plansCacheTTL {
		plansCache = s.priceBook()
		plansCacheAt = time.Now()
	}
	book := plansCache
	plansCacheMu.Unlock()

	w.Header().Set("Cache-Control", "public, max-age=300")
	writeJSON(w, http.StatusOK, map[string]any{"products": book})
}

// GET /api/workspace/products — the caller's per-product entitlement states.
func (s *Server) getWorkspaceProducts(w http.ResponseWriter, r *http.Request) {
	es, ok := s.entitlementStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeJSON(w, http.StatusOK, map[string]any{"entitlements": []products.Entitlement{}})
		return
	}
	ents, err := es.Entitlements(wsID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if ents == nil {
		ents = []products.Entitlement{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"entitlements": ents})
}

// POST /api/workspace/products — add products to the caller's workspace in test
// mode (idempotent; never downgrades an already-active product). Body {skus:[]}.
func (s *Server) addWorkspaceProducts(w http.ResponseWriter, r *http.Request) {
	es, ok := s.entitlementStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeErr(w, http.StatusServiceUnavailable, errorString("requires Postgres — set DATABASE_URL"))
		return
	}
	var body struct {
		Skus []string `json:"skus"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var skus []products.SKU
	for _, raw := range body.Skus {
		if sku := products.SKU(raw); products.IsPillar(sku) {
			skus = append(skus, sku)
		}
	}
	if err := es.SeedTestEntitlements(wsID, skus); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- Admin (P-D7): pricing editor + per-workspace grant/revoke ---

// GET /api/admin/pricing
func (s *Server) adminGetPricing(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"products": s.priceBook()})
}

// PUT /api/admin/pricing/{sku}
func (s *Server) adminSetPrice(w http.ResponseWriter, r *http.Request) {
	es, ok := s.entitlementStore()
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, errorString("pricing requires Postgres — set DATABASE_URL"))
		return
	}
	sku := products.SKU(chi.URLParam(r, "sku"))
	if !products.Valid(sku) {
		writeErr(w, http.StatusBadRequest, errorString("unknown product"))
		return
	}
	// Every price is the TOTAL for its term. A field left out keeps its current value,
	// so an older admin client can never wipe a plan it doesn't know about.
	var body struct {
		Name           string `json:"name"`
		MonthlyPaise   *int64 `json:"monthly_paise"`
		QuarterlyPaise *int64 `json:"quarterly_paise"`
		AnnualPaise    *int64 `json:"annual_paise"`
		Status         string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	cur := products.Product{SKU: sku}
	for _, p := range s.priceBook() {
		if p.SKU == sku {
			cur = p
		}
	}
	next := cur
	next.Name = body.Name
	if body.MonthlyPaise != nil {
		next.MonthlyPaise = *body.MonthlyPaise
	}
	if body.QuarterlyPaise != nil {
		next.QuarterlyPaise = *body.QuarterlyPaise
	}
	if body.AnnualPaise != nil {
		next.AnnualPaise = *body.AnnualPaise
	}
	if err := validatePrice(next); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	status := products.Status(body.Status)
	if status != products.StatusLive && status != products.StatusComingSoon && status != "hidden" {
		status = products.StatusLive
	}
	next.Status = status
	if err := es.SetPrice(next); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	// One edit, every surface: drop the cached price book (website + Meera re-read it).
	plansCacheMu.Lock()
	plansCache = nil
	plansCacheMu.Unlock()
	if s.processor != nil {
		s.processor.InvalidatePrices()
	}
	w.WriteHeader(http.StatusNoContent)
}

// GET /api/admin/workspaces/{wsID}/products
func (s *Server) adminGetWorkspaceProducts(w http.ResponseWriter, r *http.Request) {
	es, ok := s.entitlementStore()
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, errorString("entitlements require Postgres — set DATABASE_URL"))
		return
	}
	ents, err := es.Entitlements(chi.URLParam(r, "wsID"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if ents == nil {
		ents = []products.Entitlement{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"entitlements": ents})
}

// GET /api/admin/workspaces/{wsID}/billing — the workspace's payment ledger.
func (s *Server) adminWorkspaceBilling(w http.ResponseWriter, r *http.Request) {
	es, ok := s.entitlementStore()
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, errorString("requires Postgres"))
		return
	}
	recs, err := es.BillingHistory(chi.URLParam(r, "wsID"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if recs == nil {
		recs = []products.BillingRecord{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": recs})
}

// PUT /api/admin/workspaces/{wsID}/products/{sku}
// body {state, period?, current_period_end?}. An empty/"none" state revokes (deletes)
// the row. Every change is logged to billing_events as an admin adjustment.
func (s *Server) adminSetWorkspaceProduct(w http.ResponseWriter, r *http.Request) {
	es, ok := s.entitlementStore()
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, errorString("entitlements require Postgres — set DATABASE_URL"))
		return
	}
	wsID := chi.URLParam(r, "wsID")
	sku := products.SKU(chi.URLParam(r, "sku"))
	if !products.Valid(sku) {
		writeErr(w, http.StatusBadRequest, errorString("unknown product"))
		return
	}
	var body struct {
		State            string `json:"state"`
		Period           string `json:"period"`
		CurrentPeriodEnd string `json:"current_period_end"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if body.State == "" || body.State == "none" {
		if err := es.RemoveEntitlement(wsID, sku); err != nil {
			s.adminEntitlementErr(w, wsID, sku, err)
			return
		}
		_ = es.LogBilling(wsID, products.BillingEvent{SKU: sku, Kind: "adjustment"})
		w.WriteHeader(http.StatusNoContent)
		return
	}
	state := products.State(body.State)
	switch state {
	case products.StateTest, products.StateActive, products.StatePastDue, products.StateCanceled:
	default:
		writeErr(w, http.StatusBadRequest, errorString("invalid state"))
		return
	}
	if !products.AdminGrantPeriod(body.Period) {
		writeErr(w, http.StatusBadRequest, errorString("invalid period: use none, monthly, quarterly or yearly (trials have their own control)"))
		return
	}
	if err := es.AdjustEntitlement(wsID, products.Entitlement{
		SKU: sku, State: state, Period: body.Period, CurrentPeriodEnd: body.CurrentPeriodEnd,
	}); err != nil {
		s.adminEntitlementErr(w, wsID, sku, err)
		return
	}
	_ = es.LogBilling(wsID, products.BillingEvent{SKU: sku, Kind: "adjustment", Period: body.Period})
	w.WriteHeader(http.StatusNoContent)
}

// adminEntitlementErr answers a failed admin entitlement write: 404 for an
// unknown workspace, otherwise a generic 500 (the DB error is logged, never echoed).
func (s *Server) adminEntitlementErr(w http.ResponseWriter, wsID string, sku products.SKU, err error) {
	if errors.Is(err, products.ErrWorkspaceNotFound) {
		writeErr(w, http.StatusNotFound, errorString("workspace not found"))
		return
	}
	s.log.Error("admin set workspace product", "ws", wsID, "sku", sku, "error", err)
	writeErr(w, http.StatusInternalServerError, errorString("couldn't update the product"))
}

// validatePrice keeps the price book coherent: no negatives, whole rupees, and a
// longer plan never costs more per month than paying monthly.
func validatePrice(p products.Product) error {
	for _, v := range []int64{p.MonthlyPaise, p.QuarterlyPaise, p.AnnualPaise} {
		if v < 0 {
			return errorString("prices can't be negative")
		}
		if v%100 != 0 {
			return errorString("use whole rupees")
		}
	}
	if p.MonthlyPaise > 0 {
		if p.QuarterlyPaise > 3*p.MonthlyPaise {
			return errorString("the 3-month price is more than 3 × monthly — customers would pay more for a longer plan")
		}
		if p.AnnualPaise > 12*p.MonthlyPaise {
			return errorString("the yearly price is more than 12 × monthly — customers would pay more for a longer plan")
		}
	}
	return nil
}
