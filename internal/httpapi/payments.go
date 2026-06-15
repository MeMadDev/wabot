package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/memaddev/wabot/internal/bot"
)

func (s *Server) paymentAccountStore() (bot.PaymentAccountStore, bool) {
	ps, ok := s.store.(bot.PaymentAccountStore)
	return ps, ok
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
