package httpapi

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/memaddev/wabot/internal/payment"
	"github.com/memaddev/wabot/internal/products"
)

// activateBilling marks a product live for a workspace after a verified payment.
// Idempotent: if the workspace is already active on this exact Razorpay order it
// does nothing — so the browser callback (/billing/verify) AND the server webhook
// can both fire safely without double-charging the ledger or resetting the period.
func (s *Server) activateBilling(es products.Store, wsID string, sku products.SKU, period, orderID, paymentID string, amountPaise int64) (bool, error) {
	if orderID != "" {
		ents, _ := es.Entitlements(wsID)
		for _, e := range ents {
			if e.SKU == sku && e.State == products.StateActive && e.RazorpayOrderID == orderID {
				return false, nil // already processed this order
			}
		}
	}
	end := time.Now().AddDate(0, 0, 30)
	if period == "yearly" {
		end = time.Now().AddDate(1, 0, 0)
	}
	if err := es.SetEntitlement(wsID, products.Entitlement{
		SKU: sku, State: products.StateActive, Period: period,
		CurrentPeriodEnd: end.Format(time.RFC3339), RazorpayOrderID: orderID,
	}); err != nil {
		return false, err
	}
	_ = es.LogBilling(wsID, products.BillingEvent{
		SKU: sku, Kind: "purchase", AmountPaise: amountPaise, Period: period, RazorpayRef: paymentID,
	})
	return true, nil
}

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

// buyable reports whether sku can be purchased right now, honouring the LIVE,
// admin-editable price book (not the compile-time defaults). This makes a
// "coming soon" / "hidden" status a real purchase block, not just a UI label —
// so the marketing site and CRM can hide the buttons AND the checkout endpoint
// agrees. Falls back to products.Buyable when the sku is absent from the book.
func (s *Server) buyable(sku products.SKU) bool {
	for _, p := range s.priceBook() {
		if p.SKU == sku {
			return p.Status == products.StatusLive
		}
	}
	return products.Buyable(sku)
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
	if !products.Valid(sku) || !s.buyable(sku) {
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
		// Echoed back in the order.paid webhook so it can map the payment to us.
		Notes: map[string]string{"workspace_id": wsID, "sku": string(sku), "period": body.Period},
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
	if _, err := s.activateBilling(es, wsID, sku, body.Period, body.RazorpayOrderID, body.RazorpayPaymentID, s.productAmount(sku, body.Period)); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sku": string(sku), "state": "active"})
}

// POST /public/billing/webhook — Razorpay server-to-server confirmation for PLATFORM
// subscription payments. Authoritative + browser-independent: if a customer pays but
// closes the tab before the verify callback, this still activates their product.
// Signature-verified against RAZORPAY_WEBHOOK_SECRET; idempotent via activateBilling.
func (s *Server) billingWebhook(w http.ResponseWriter, r *http.Request) {
	es, ok := s.entitlementStore()
	if !ok {
		w.WriteHeader(http.StatusOK) // file/dev mode — nothing to do
		return
	}
	if s.billingWebhookSecret == "" {
		writeErr(w, http.StatusBadRequest, errorString("billing webhook not configured"))
		return
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if !payment.VerifyWebhookSignature(body, r.Header.Get("X-Razorpay-Signature"), s.billingWebhookSecret) {
		writeErr(w, http.StatusUnauthorized, errorString("bad signature"))
		return
	}
	var evt struct {
		Event   string `json:"event"`
		Payload struct {
			Order struct {
				Entity struct {
					ID     string            `json:"id"`
					Amount int64             `json:"amount"`
					Notes  map[string]string `json:"notes"`
				} `json:"entity"`
			} `json:"order"`
			Payment struct {
				Entity struct {
					ID string `json:"id"`
				} `json:"entity"`
			} `json:"payment"`
		} `json:"payload"`
	}
	_ = json.Unmarshal(body, &evt)
	if evt.Event != "order.paid" {
		w.WriteHeader(http.StatusOK) // ack all other events (Razorpay stops retrying)
		return
	}
	n := evt.Payload.Order.Entity.Notes
	wsID, sku, period := n["workspace_id"], products.SKU(n["sku"]), n["period"]
	if wsID == "" || !products.Valid(sku) {
		w.WriteHeader(http.StatusOK) // not one of ours / can't map — ack to stop retries
		return
	}
	activated, err := s.activateBilling(es, wsID, sku, period, evt.Payload.Order.Entity.ID, evt.Payload.Payment.Entity.ID, evt.Payload.Order.Entity.Amount)
	if err != nil {
		// Return 500 so Razorpay retries the webhook later.
		s.log.Error("billing webhook: activation failed", "ws", wsID, "sku", sku, "error", err)
		writeErr(w, http.StatusInternalServerError, errorString("activation failed"))
		return
	}
	if activated {
		s.log.Info("billing webhook: product activated", "ws", wsID, "sku", sku, "order", evt.Payload.Order.Entity.ID)
	}
	w.WriteHeader(http.StatusOK)
}
