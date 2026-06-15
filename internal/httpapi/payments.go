package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/payment"
)

func (s *Server) paymentAccountStore() (bot.PaymentAccountStore, bool) {
	ps, ok := s.store.(bot.PaymentAccountStore)
	return ps, ok
}

// paymentFor returns the gateway to use for a workspace: the workspace's own
// connected provider (Razorpay) when configured + enabled, else the global
// fallback (sandbox dummy). This is how each shop takes payments to its own
// account while unconnected shops still get a working sandbox checkout.
func (s *Server) paymentFor(wsID string) payment.Provider {
	if ps, ok := s.paymentAccountStore(); ok && wsID != "" {
		if c, ok := ps.GetPaymentCredentials(wsID); ok && c.Enabled && c.Provider == "razorpay" {
			return payment.NewRazorpay(c.KeyID, c.KeySecret)
		}
	}
	return s.payments
}

// testPaymentAccount validates the stored credentials against the gateway (so the
// owner gets immediate "connected ✓" feedback before going live). The frontend
// saves first, then calls this; it works even while the connection is disabled.
func (s *Server) testPaymentAccount(w http.ResponseWriter, r *http.Request) {
	ps, ok := s.paymentAccountStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("unavailable"))
		return
	}
	c, ok := ps.GetPaymentCredentials(wsID)
	if !ok {
		writeErr(w, http.StatusBadRequest, errors.New("add your Key ID and Key Secret first"))
		return
	}
	if err := payment.NewRazorpay(c.KeyID, c.KeySecret).Validate(r.Context()); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "message": "Keys rejected by Razorpay. Double-check the Key ID and Secret."})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// getPaymentAccount returns the owner-facing connection status (never secrets).
func (s *Server) getPaymentAccount(w http.ResponseWriter, r *http.Request) {
	ps, ok := s.paymentAccountStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeJSON(w, http.StatusOK, bot.PaymentAccount{Provider: "razorpay"})
		return
	}
	acc, err := ps.GetPaymentAccount(wsID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, acc)
}

type paymentAccountReq struct {
	Provider      string `json:"provider"`
	KeyID         string `json:"key_id"`
	KeySecret     string `json:"key_secret"`      // write-only; blank keeps the stored one
	WebhookSecret string `json:"webhook_secret"`  // write-only; blank keeps the stored one
	Enabled       bool   `json:"enabled"`
}

// savePaymentAccount upserts the workspace's gateway credentials (encrypted).
func (s *Server) savePaymentAccount(w http.ResponseWriter, r *http.Request) {
	ps, ok := s.paymentAccountStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("unavailable"))
		return
	}
	var body paymentAccountReq
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	// Enabling requires a usable connection (key id + a secret, stored or provided).
	if body.Enabled {
		acc, _ := ps.GetPaymentAccount(wsID)
		hasSecret := body.KeySecret != "" || acc.Connected
		if body.KeyID == "" || !hasSecret {
			writeErr(w, http.StatusBadRequest, errors.New("add your Key ID and Key Secret before enabling"))
			return
		}
	}
	if err := ps.SavePaymentAccount(wsID, bot.PaymentAccountInput{
		Provider:      body.Provider,
		KeyID:         body.KeyID,
		KeySecret:     body.KeySecret,
		WebhookSecret: body.WebhookSecret,
		Enabled:       body.Enabled,
	}); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	acc, _ := ps.GetPaymentAccount(wsID)
	writeJSON(w, http.StatusOK, acc)
}

// razorpayWebhook is the authoritative server-to-server payment confirmation. The
// slug identifies the merchant (their dashboard points the webhook at their store
// URL); we verify the signature with THAT workspace's webhook secret, map the
// event to our order via the Razorpay order's receipt (= our order id), and mark
// it paid idempotently. Always 200s after auth so Razorpay stops retrying.
func (s *Server) razorpayWebhook(w http.ResponseWriter, r *http.Request) {
	ws, ok := s.websiteStore()
	os, ok2 := s.orderStore()
	ps, ok3 := s.paymentAccountStore()
	if !ok || !ok2 || !ok3 {
		writeErr(w, http.StatusNotFound, errors.New("not found"))
		return
	}
	slug := strings.ToLower(chi.URLParam(r, "slug"))
	site, err := ws.GetPublishedBySlug(slug)
	if err != nil || !site.Exists {
		writeErr(w, http.StatusNotFound, errors.New("store not found"))
		return
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	creds, ok := ps.GetPaymentCredentials(site.WorkspaceID)
	if !ok || creds.WebhookSecret == "" {
		writeErr(w, http.StatusBadRequest, errors.New("webhook not configured"))
		return
	}
	if !payment.VerifyWebhookSignature(body, r.Header.Get("X-Razorpay-Signature"), creds.WebhookSecret) {
		writeErr(w, http.StatusUnauthorized, errors.New("bad signature"))
		return
	}
	var evt struct {
		Event   string `json:"event"`
		Payload struct {
			Order struct {
				Entity struct {
					Receipt string `json:"receipt"`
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
	if evt.Event != "order.paid" && evt.Event != "payment.captured" {
		w.WriteHeader(http.StatusOK) // ack other events
		return
	}
	ourRef := evt.Payload.Order.Entity.Receipt
	if ourRef == "" {
		w.WriteHeader(http.StatusOK) // can't map (no receipt) — ack to stop retries
		return
	}
	order, err := os.GetOrder(ourRef)
	if err != nil || order.WorkspaceID != site.WorkspaceID {
		w.WriteHeader(http.StatusOK)
		return
	}
	payRef := evt.Payload.Payment.Entity.ID
	if payRef == "" {
		payRef = ourRef
	}
	transitioned, err := os.MarkOrderPaid(order.ID, "razorpay", payRef)
	if err == nil && transitioned {
		s.finalizePaidOrder(order)
	}
	w.WriteHeader(http.StatusOK)
}

// deletePaymentAccount disconnects the gateway (back to sandbox).
func (s *Server) deletePaymentAccount(w http.ResponseWriter, r *http.Request) {
	ps, ok := s.paymentAccountStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("unavailable"))
		return
	}
	if err := ps.DeletePaymentAccount(wsID); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
