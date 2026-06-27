package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/whatsapp"
)

// WhatsApp Embedded Signup — the one-click "Connect WhatsApp" flow. The frontend
// runs the Meta popup (using app_id + config_id) and posts back the code + the
// waba_id/phone_number_id; this handler does the server-side steps (exchange code →
// token, subscribe our app to the WABA, register the number) and stores the token
// (encrypted) on the workspace's bot — reusing the exact send/receive engine the
// manual connect uses. Gated on config: hidden unless META_APP_ID + WHATSAPP_APP_SECRET
// + META_CONFIG_ID are set.

func (s *Server) embeddedSignupEnabled() bool {
	return s.metaAppID != "" && s.appSecret != "" && s.metaConfigID != ""
}

// GET /api/whatsapp/embedded-signup/config — what the frontend needs to launch the
// Meta popup (never returns the app secret).
func (s *Server) embeddedSignupConfig(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled":   s.embeddedSignupEnabled(),
		"app_id":    s.metaAppID,
		"config_id": s.metaConfigID,
	})
}

type embeddedSignupReq struct {
	Code          string `json:"code"`
	WabaID        string `json:"waba_id"`
	PhoneNumberID string `json:"phone_number_id"`
	BotID         string `json:"bot_id"` // optional — which bot to attach to
}

// POST /api/whatsapp/embedded-signup — finish onboarding + store the token.
func (s *Server) embeddedSignup(w http.ResponseWriter, r *http.Request) {
	if !s.embeddedSignupEnabled() {
		writeErr(w, http.StatusNotImplemented, errors.New("embedded signup not configured (set META_APP_ID, META_CONFIG_ID, WHATSAPP_APP_SECRET)"))
		return
	}
	if !bot.EncryptionEnabled() {
		writeErr(w, http.StatusBadRequest, errors.New("set ENCRYPTION_KEY before connecting a WhatsApp number"))
		return
	}
	wsID := workspaceFromCtx(r.Context())
	if wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("no workspace"))
		return
	}
	var body embeddedSignupReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if body.Code == "" || body.PhoneNumberID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("missing code or phone_number_id"))
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()

	// 1. code → access token (server-to-server, app secret).
	token, err := whatsapp.ExchangeEmbeddedSignupCode(ctx, s.metaAppID, s.appSecret, body.Code)
	if err != nil {
		writeErr(w, http.StatusBadGateway, fmt.Errorf("token exchange failed: %w", err))
		return
	}

	// 2. subscribe our app to the WABA so inbound messages reach our webhook.
	if body.WabaID != "" {
		if err := whatsapp.SubscribeApp(ctx, body.WabaID, token); err != nil {
			s.log.Warn("embedded signup: subscribe_apps failed", "err", err, "waba", body.WabaID)
		}
	}

	// 3. register the number for the Cloud API (best-effort — may already be registered).
	if err := whatsapp.RegisterPhone(ctx, body.PhoneNumberID, token, randomPIN()); err != nil {
		s.log.Warn("embedded signup: register failed (continuing)", "err", err, "phone_number_id", body.PhoneNumberID)
	}

	// 4. store the token (encrypted) + number on the workspace's bot, reusing the
	//    existing save path. Update an existing bot or create one.
	cfg, err := s.resolveBotForConnect(wsID, body.BotID, body.PhoneNumberID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	cfg.PhoneNumberID = body.PhoneNumberID
	cfg.AccessToken = token // SaveInWorkspace encrypts it at rest
	cfg.WorkspaceID = wsID
	cfg.Disabled = false
	if _, err := s.store.SaveInWorkspace(cfg, wsID); err != nil {
		writeErr(w, http.StatusInternalServerError, fmt.Errorf("save failed: %w", err))
		return
	}
	// Store the WABA id on the connected bot too, so Marketing → Templates resolves it
	// automatically (the seller never has to paste a WABA id). Runs after the save so
	// the bot already has a phone_number_id for the update's WHERE clause to match.
	if body.WabaID != "" {
		if conn, ok := s.store.(interface{ SetMarketingWABA(string, string) error }); ok {
			if err := conn.SetMarketingWABA(wsID, body.WabaID); err != nil {
				s.log.Warn("embedded signup: store waba_id failed", "err", err, "waba", body.WabaID)
			}
		}
	}
	if s.registry != nil {
		_ = s.registry.Reload()
	}

	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "phone_number_id": body.PhoneNumberID, "bot_id": cfg.ID})
}

// resolveBotForConnect returns the bot to attach the number to: the named bot, else
// the first bot in the workspace, else a new bot config to create.
func (s *Server) resolveBotForConnect(wsID, botID, phoneNumberID string) (bot.BotConfig, error) {
	if botID != "" {
		return s.store.GetInWorkspace(botID, wsID)
	}
	bots, err := s.store.ListByWorkspace(wsID)
	if err != nil {
		return bot.BotConfig{}, err
	}
	if len(bots) > 0 {
		return bots[0], nil
	}
	// No bot yet — create one tied to this number (phone_number_id is unique).
	return bot.BotConfig{ID: "wa-" + phoneNumberID, Name: "WhatsApp Assistant", WorkspaceID: wsID}, nil
}

// randomPIN returns a cryptographically-random 6-digit string for number registration.
func randomPIN() string {
	b := make([]byte, 3)
	_, _ = rand.Read(b)
	n := (int(b[0])<<16 | int(b[1])<<8 | int(b[2])) % 1000000
	return fmt.Sprintf("%06d", n)
}
