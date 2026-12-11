package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/products"
)

// PUT /api/admin/workspaces/{wsID}/products/{sku}
// body {state, period?, current_period_end?}. An empty/"none" state revokes (deletes)
// the row. Every change is logged to billing_events as an admin adjustment.
//
// Every write goes through products.AutopayGuard.AdminSet:
// a running Razorpay subscription the write does not keep is cancelled at
// Razorpay first. A failed cancel (502) or no billing client (409) leaves the
// row untouched, so the customer is never charged for access an admin took away.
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
		writeErr(w, http.StatusBadRequest, errorString("invalid request body"))
		return
	}
	revoke := body.State == "" || body.State == "none"
	state := products.State(body.State)
	if !revoke {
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
	}
	if !s.adminWorkspaceFound(w, r, wsID) {
		return
	}
	var next *products.Entitlement
	if !revoke {
		next = &products.Entitlement{SKU: sku, State: state, Period: body.Period, CurrentPeriodEnd: body.CurrentPeriodEnd}
	}
	subID, err := s.autopayGuard(es).AdminSet(r.Context(), wsID, sku, next)
	if subID != "" {
		s.log.Info("admin entitlement: autopay subscription cancelled", "ws", wsID, "sku", sku, "sub", subID)
	}
	switch {
	case err != nil && subID != "":
		s.log.Error("admin set workspace product: write failed after the autopay cancel", "ws", wsID, "sku", sku, "sub", subID, "error", err)
		petErr(w, http.StatusConflict, petCodeAutopayCancelled, "The autopay subscription was cancelled at Razorpay, but the product was not changed. Try again.")
	case s.autopayErrResponse(w, wsID, sku, err):
	case err != nil:
		s.adminEntitlementErr(w, wsID, sku, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// autopayGuard is the guarded entitlement write path over es, cancelling
// running autopay through the platform billing client (nil when unset).
func (s *Server) autopayGuard(es products.Store) products.AutopayGuard {
	return products.AutopayGuard{Store: es, Billing: s.billing}
}

// autopayErrResponse answers an autopay-guard refusal (nothing was written) and
// reports whether err was one. Shared by the product grant and the Pets trial.
func (s *Server) autopayErrResponse(w http.ResponseWriter, wsID string, sku products.SKU, err error) bool {
	switch {
	case errors.Is(err, products.ErrNoBillingClient):
		petErr(w, http.StatusConflict, petCodeAutopayRunning, "This product's autopay is still running and billing isn't set up on this server, so it couldn't be cancelled. Nothing was changed.")
	case errors.Is(err, products.ErrAutopayCancel):
		s.log.Error("admin entitlement: razorpay cancel failed", "ws", wsID, "sku", sku, "error", err)
		petErr(w, http.StatusBadGateway, petCodeAutopayRunning, "Couldn't cancel the autopay subscription with Razorpay, so the product was not changed: try again in a moment, or ask the owner to cancel it on Billing.")
	case errors.Is(err, products.ErrAutopayRunning):
		petErr(w, http.StatusConflict, petCodeAutopayRunning, "An autopay subscription is running on this product, so nothing was changed: reload and try again.")
	default:
		return false
	}
	return true
}

// adminEntitlementErr answers a failed admin entitlement write: 404 for an
// unknown workspace, otherwise a generic 500 (the DB error is logged, never
// echoed).
func (s *Server) adminEntitlementErr(w http.ResponseWriter, wsID string, sku products.SKU, err error) {
	if errors.Is(err, products.ErrWorkspaceNotFound) {
		writeErr(w, http.StatusNotFound, errorString("workspace not found"))
		return
	}
	s.log.Error("admin set workspace product", "ws", wsID, "sku", sku, "error", err)
	writeErr(w, http.StatusInternalServerError, errorString("couldn't update the product"))
}
