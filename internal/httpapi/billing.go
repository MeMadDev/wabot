package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/memaddev/wabot/internal/payment"
	"github.com/memaddev/wabot/internal/products"
)

// Subscription go-live billing (PRODUCTS_PLAN S4). The user pays SmartSeller via
// the PLATFORM Razorpay account (env keys) to flip a product test -> active.
// Server-authoritative throughout: the amount is read from the price book (never
// the client) and the payment is confirmed by Razorpay signature, never a client
// flag. One-time period purchase MVP (manual renew); auto-renew is an S5 add-on.

// productAmount returns the price (paise) for sku/period from the live price book.
func (s *Server) productAmount(sku products.SKU, period string) int64 {
	for _, p := range s.priceBook() {
		if p.SKU == sku {
			if period == "yearly" {
				return p.YearlyPaise
			}
			return p.MonthlyPaise
		}
	}
	return 0
}

// POST /api/billing/checkout {sku, period} -> a platform Razorpay order.
func (s *Server) billingCheckout(w http.ResponseWriter, r *http.Request) {
	if s.billing == nil {
		writeErr(w, http.StatusServiceUnavailable, errorString("billing is not configured"))
		return
	}
	wsID := workspaceFromCtx(r.Context())
	if wsID == "" {
		writeErr(w, http.StatusBadRequest, errorString("no workspace"))
		return
	}
	var body struct {
		Sku    string `json:"sku"`
		Period string `json:"period"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	sku := products.SKU(body.Sku)
	if !products.Valid(sku) || !products.Buyable(sku) {
		writeErr(w, http.StatusBadRequest, errorString("this product is not purchasable yet"))
		return
	}
	amount := s.productAmount(sku, body.Period) // server-side price, never the client's
	if amount < 100 {
		writeErr(w, http.StatusBadRequest, errorString("invalid amount"))
		return
	}
	ref := fmt.Sprintf("sub_%s_%s_%d", sku, body.Period, time.Now().UnixNano())
	intent, err := s.billing.CreateIntent(r.Context(), payment.Order{
		Ref: ref, Amount: amount, Currency: "INR", Customer: emailFromCtx(r.Context()),
	})
	if err != nil {
		// Most often a misconfigured platform key (Razorpay 401). Log the real cause
		// for the operator; show the user a clean, non-alarming message.
		s.log.Error("billing checkout: create order failed", "sku", sku, "error", err)
		writeErr(w, http.StatusBadGateway, errorString("Payment is temporarily unavailable. Please try again in a moment."))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ref":               ref,
		"amount":            amount,
		"currency":          "INR",
		"key_id":            intent.Params["key_id"],
		"razorpay_order_id": intent.Params["razorpay_order_id"],
	})
}

// POST /api/billing/verify {sku, period, razorpay_order_id, razorpay_payment_id,
// razorpay_signature} -> verify the signature and flip the product to active.
// Idempotent: re-verifying just re-asserts active.
func (s *Server) billingVerify(w http.ResponseWriter, r *http.Request) {
	if s.billing == nil {
		writeErr(w, http.StatusServiceUnavailable, errorString("billing is not configured"))
		return
	}
	es, ok := s.entitlementStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeErr(w, http.StatusServiceUnavailable, errorString("requires Postgres"))
		return
	}
	var body struct {
		Sku               string `json:"sku"`
		Period            string `json:"period"`
		RazorpayOrderID   string `json:"razorpay_order_id"`
		RazorpayPaymentID string `json:"razorpay_payment_id"`
		RazorpaySignature string `json:"razorpay_signature"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	sku := products.SKU(body.Sku)
	if !products.Valid(sku) {
		writeErr(w, http.StatusBadRequest, errorString("unknown product"))
		return
	}
	res, err := s.billing.Verify(r.Context(), body.RazorpayOrderID, map[string]any{
		"razorpay_order_id":   body.RazorpayOrderID,
		"razorpay_payment_id": body.RazorpayPaymentID,
		"razorpay_signature":  body.RazorpaySignature,
	})
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	if !res.Paid {
		// Signature mismatch / missing fields — never mark as paid.
		writeErr(w, http.StatusBadRequest, errorString("payment could not be verified"))
		return
	}
	end := time.Now().AddDate(0, 0, 30)
	if body.Period == "yearly" {
		end = time.Now().AddDate(1, 0, 0)
	}
	if err := es.SetEntitlement(wsID, products.Entitlement{
		SKU:              sku,
		State:            products.StateActive,
		Period:           body.Period,
		CurrentPeriodEnd: end.Format(time.RFC3339),
		RazorpayOrderID:  body.RazorpayOrderID,
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	_ = es.LogBilling(wsID, products.BillingEvent{
		SKU: sku, Kind: "purchase", AmountPaise: s.productAmount(sku, body.Period),
		Period: body.Period, RazorpayRef: body.RazorpayPaymentID,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sku": string(sku), "state": "active"})
}
