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
	"github.com/memaddev/wabot/internal/products"
	"github.com/memaddev/wabot/internal/whatsapp"
)

// WhatsApp Embedded Signup — the one-click "Connect WhatsApp" flow. The frontend
// runs the Meta popup (using app_id + config_id) and posts back the code + the
// waba_id/phone_number_id; this handler does the server-side steps (exchange code →
// token, verify the number belongs to that WABA, subscribe our app, register the
// number) and saves the NUMBER (not the token) on the workspace's bot. The exchanged
// token is used only for this one-time handshake and is never persisted; ongoing
// send/receive runs on the permanent global System-User token. Gated on config: hidden
// unless META_APP_ID + WHATSAPP_APP_SECRET + META_CONFIG_ID are set.

func (s *Server) embeddedSignupEnabled() bool {
	return s.metaAppID != "" && s.appSecret != "" && s.metaConfigID != ""
}

// GET /api/whatsapp/embedded-signup/config — what the frontend needs to launch the
// Meta popup (never returns the app secret).
// entitled tells the UI up front whether connecting a number will be accepted, so
// an owner whose WhatsApp plan isn't active isn't sent through Meta's whole popup
// only to be rejected at the end. Advisory only; the POST enforces it.
func (s *Server) embeddedSignupConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled":   s.embeddedSignupEnabled(),
		"app_id":    s.metaAppID,
		"config_id": s.metaConfigID,
		"entitled":  s.entitled(workspaceFromCtx(r.Context()), products.WhatsApp),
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
		writeErr(w, http.StatusNotImplemented, errorString("embedded signup not configured (set META_APP_ID, META_CONFIG_ID, WHATSAPP_APP_SECRET)"))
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
	// Connecting a real number IS going live: the bot then answers customers on the
	// platform's System-User token. Gate it exactly like the manual saveBot path,
	// BEFORE the code exchange / number registration with Meta.
	if !s.requireEntitlement(w, wsID, products.WhatsApp) {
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
	// The number joins the ACTIVE mode's bot. One number = one bot = one mode, so
	// a number already serving this workspace's other mode is refused before any
	// Meta call (it is never re-pointed).
	mode := modeFromCtx(r.Context())
	other, inOther, err := s.numberInOtherMode(wsID, mode, body.PhoneNumberID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, errorString("could not check the number"))
		return
	}
	if inOther {
		writeJSON(w, http.StatusConflict, map[string]string{
			"error": fmt.Sprintf("This number is used by your %s-mode bot. Each mode needs its own WhatsApp number.", modeLabel(other)),
			"code":  "number_in_other_mode",
		})
		return
	}
	if body.WabaID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("missing waba_id"))
		return
	}
	// The target bot (named, the mode's first, or a new one) is resolved BEFORE
	// any Meta call, so a bad bot id fails fast with no side effect on the WABA.
	cfg, isNew, err := s.resolveBotForConnect(wsID, mode, body.BotID, body.PhoneNumberID)
	if errors.Is(err, bot.ErrNotFound) {
		writeErr(w, http.StatusNotFound, errors.New("bot not found"))
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()

	// 1. code → access token (server-to-server, app secret). The error is sanitized
	//    at the source (never carries the secret-bearing URL).
	token, err := whatsapp.ExchangeEmbeddedSignupCode(ctx, s.metaAppID, s.appSecret, body.Code)
	if err != nil {
		writeErr(w, http.StatusBadGateway, errorString("token exchange failed"))
		return
	}

	// 1b. Ownership gate: the number MUST belong to the WABA the caller just proved
	//     control of (via the exchanged token). Without this, a workspace could claim
	//     an arbitrary phone_number_id and send on the shared global System-User token.
	//     This — not RegisterPhone success — is the authoritative ownership check.
	owns, err := whatsapp.PhoneNumberBelongsToWABA(ctx, body.WabaID, body.PhoneNumberID, token)
	if err != nil {
		writeErr(w, http.StatusBadGateway, errorString("could not verify number ownership"))
		return
	}
	if !owns {
		writeErr(w, http.StatusBadRequest, errors.New("phone_number_id does not belong to the provided waba_id"))
		return
	}

	// 2. subscribe our app to the WABA so inbound messages reach our webhook.
	if err := whatsapp.SubscribeApp(ctx, body.WabaID, token); err != nil {
		s.log.Warn("embedded signup: subscribe_apps failed", "err", err, "waba", body.WabaID)
	}

	// 3. register the number for the Cloud API (best-effort — may already be registered).
	if err := whatsapp.RegisterPhone(ctx, body.PhoneNumberID, token, randomPIN()); err != nil {
		s.log.Warn("embedded signup: register failed (continuing)", "err", err, "phone_number_id", body.PhoneNumberID)
	}

	// 4. save the NUMBER (not the token) on the bot resolved above. The exchanged
	//    ES token is one-time — used above for SubscribeApp + RegisterPhone only.
	//    Ongoing send/receive uses the permanent global System-User token via the
	//    botToken()=="" fallback, so we do NOT persist the 60-day ES token as a send
	//    credential (persisting it would silently expire and kill the bot at day 60).
	botID, err := s.saveConnectedNumber(cfg, isNew, wsID, mode, body.PhoneNumberID)
	switch {
	case errors.Is(err, bot.ErrNotFound):
		writeErr(w, http.StatusNotFound, errors.New("bot not found"))
		return
	case errors.Is(err, bot.ErrNumberUnavailable), errors.Is(err, bot.ErrAdminPaused):
		writeErr(w, http.StatusConflict, err)
		return
	case writeBotExists(w, err):
		return
	case errors.Is(err, bot.ErrBotIDTaken):
		writeErr(w, http.StatusConflict, err)
		return
	case err != nil:
		writeErr(w, http.StatusInternalServerError, errorString("save failed"))
		s.log.Error("embedded signup: save failed", "err", err)
		return
	}
	// Store the WABA id on the connected bot too, so Marketing → Templates resolves it
	// automatically (the seller never has to paste a WABA id). Runs after the save so
	// the bot already has a phone_number_id for the update's WHERE clause to match.
	// body.WabaID is non-empty: checked before any Meta call.
	if conn, ok := s.store.(interface {
		SetMarketingWABA(string, string, string) error
	}); ok {
		if err := conn.SetMarketingWABA(wsID, mode, body.WabaID); err != nil {
			s.log.Warn("embedded signup: store waba_id failed", "err", err, "waba", body.WabaID)
		}
	}
	if s.registry != nil {
		_ = s.registry.Reload()
	}

	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "phone_number_id": body.PhoneNumberID, "bot_id": botID})
}

// resolveBotForConnect returns the bot of mode to attach the number to: the named
// bot (ErrNotFound when it is not in this workspace and mode), else the mode's
// first bot, else a new bot config of that mode to create (isNew). It never
// returns the other mode's bot, so connecting in Pets never re-points the
// Products bot's number.
func (s *Server) resolveBotForConnect(wsID, mode, botID, phoneNumberID string) (cfg bot.BotConfig, isNew bool, err error) {
	if botID != "" {
		cfg, err := s.store.GetInWorkspace(botID, wsID)
		if err != nil || cfg.Vertical != mode {
			return bot.BotConfig{}, false, bot.ErrNotFound
		}
		return cfg, false, nil
	}
	bots, err := s.store.ListByWorkspace(wsID, mode)
	if err != nil {
		return bot.BotConfig{}, false, err
	}
	if len(bots) > 0 {
		return bots[0], false, nil
	}
	// No bot in this mode yet — create one with a free id (bot ids are global, so a
	// derived id may already belong to another workspace or mode).
	return bot.BotConfig{ID: s.uniqueBotID("wa-" + phoneNumberID), Name: "WhatsApp Assistant", WorkspaceID: wsID, Vertical: mode}, true, nil
}

// numberConnector binds a number to one existing bot without rewriting the rest
// of its config (PostgresStore).
type numberConnector interface {
	ConnectBotNumber(wsID, vertical, botID, phoneNumberID string) error
}

// saveConnectedNumber stores the connected number: a new bot is created with it
// (insert-only); an existing bot gets ONLY its number set and is enabled,
// scoped to the workspace and mode, so edits the owner saved while the Meta
// calls ran are kept. File mode falls back to the full save. Returns the bot's
// id (a new bot's may differ from cfg.ID after an id race).
func (s *Server) saveConnectedNumber(cfg bot.BotConfig, isNew bool, wsID, mode, phoneNumberID string) (string, error) {
	cfg.PhoneNumberID, cfg.WorkspaceID, cfg.Disabled = phoneNumberID, wsID, false
	if isNew {
		saved, err := s.createBotInWorkspace(cfg, wsID)
		return saved.ID, err
	}
	if nc, ok := s.store.(numberConnector); ok {
		return cfg.ID, nc.ConnectBotNumber(wsID, mode, cfg.ID, phoneNumberID)
	}
	_, err := s.store.SaveInWorkspace(cfg, wsID)
	return cfg.ID, err
}

// numberInOtherMode reports the mode of this workspace's bot outside mode that
// already holds phoneNumberID. A lookup error is returned (the caller fails
// closed). File mode has no lookup and reports none.
func (s *Server) numberInOtherMode(wsID, mode, phoneNumberID string) (string, bool, error) {
	ns, ok := s.store.(interface {
		BotVerticalForNumber(wsID, phoneNumberID string) (string, bool, error)
	})
	if !ok {
		return "", false, nil
	}
	v, found, err := ns.BotVerticalForNumber(wsID, phoneNumberID)
	if err != nil {
		return "", false, err
	}
	return v, found && v != mode, nil
}

// modeLabel is the owner-facing name of a mode.
func modeLabel(vertical string) string {
	if vertical == bot.VerticalPetShop {
		return "Pets"
	}
	return "Products"
}

// randomPIN returns a cryptographically-random 6-digit string for number registration.
func randomPIN() string {
	b := make([]byte, 3)
	_, _ = rand.Read(b)
	n := (int(b[0])<<16 | int(b[1])<<8 | int(b[2])) % 1000000
	return fmt.Sprintf("%06d", n)
}
