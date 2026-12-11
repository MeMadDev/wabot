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
// Every admin write here passes the autopay guard: when the row carries a running
// Razorpay subscription and the write does anything but keep it active on the same
// monthly plan, the subscription is cancelled at Razorpay first. A failed cancel
// (502) or no billing client (409) leaves the row untouched, so the customer is
// never charged for access an admin took away.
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
	cur, err := entitlementRow(es, wsID, sku)
	if err != nil {
		s.adminEntitlementErr(w, wsID, sku, err)
		return
	}
	subID := runningSubscription(cur)
	keepsAutopay := !revoke && state == products.StateActive &&
		body.Period == products.PeriodMonthly && cur.Period == products.PeriodMonthly
	if subID != "" && !keepsAutopay {
		if !s.cancelAutopayFirst(w, r, wsID, sku, subID) {
			return
		}
	} else {
		subID = ""
	}

	switch {
	case revoke:
		err = es.RemoveEntitlement(wsID, sku)
	case subID != "":
		// The subscription is cancelled: unlink it, so its cancelled event can't
		// touch the row the admin just set. The order id is kept.
		err = es.SetEntitlement(wsID, products.Entitlement{
			SKU: sku, State: state, Period: body.Period, CurrentPeriodEnd: body.CurrentPeriodEnd,
			RazorpayOrderID: cur.RazorpayOrderID,
		})
	default:
		err = es.AdjustEntitlement(wsID, products.Entitlement{
			SKU: sku, State: state, Period: body.Period, CurrentPeriodEnd: body.CurrentPeriodEnd,
		})
	}
	if err != nil {
		s.adminEntitlementErr(w, wsID, sku, err)
		return
	}
	_ = es.LogBilling(wsID, products.BillingEvent{SKU: sku, Kind: "adjustment", Period: body.Period, RazorpayRef: subID})
	w.WriteHeader(http.StatusNoContent)
}

// entitlementRow returns the workspace's row for sku (zero value when absent).
func entitlementRow(es products.Store, wsID string, sku products.SKU) (products.Entitlement, error) {
	ents, err := es.Entitlements(wsID)
	if err != nil {
		return products.Entitlement{}, err
	}
	for _, e := range ents {
		if e.SKU == sku {
			return e, nil
		}
	}
	return products.Entitlement{}, nil
}

// runningSubscription is the row's Razorpay subscription id when it can still
// charge: linked and not already set to cancel at the cycle end ("" otherwise).
func runningSubscription(e products.Entitlement) string {
	if e.CancelAtPeriodEnd {
		return ""
	}
	return e.RazorpaySubscriptionID
}

// cancelAutopayFirst cancels subID at Razorpay now. On failure it answers 409
// (no billing client) or 502 and returns false: the caller must not write.
func (s *Server) cancelAutopayFirst(w http.ResponseWriter, r *http.Request, wsID string, sku products.SKU, subID string) bool {
	if s.billing == nil {
		writeErr(w, http.StatusConflict, errorString("this product has an autopay subscription and billing is not configured here, so it can't be cancelled: cancel it in Razorpay first"))
		return false
	}
	if err := s.billing.CancelSubscriptionNow(r.Context(), subID); err != nil {
		s.log.Error("admin entitlement: razorpay cancel failed", "ws", wsID, "sku", sku, "sub", subID, "error", err)
		writeErr(w, http.StatusBadGateway, errorString("couldn't cancel the autopay subscription with Razorpay, so the product was not changed: try again in a moment"))
		return false
	}
	s.log.Info("admin entitlement: autopay subscription cancelled", "ws", wsID, "sku", sku, "sub", subID)
	return true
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
