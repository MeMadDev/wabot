package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/config"
	"github.com/memaddev/wabot/internal/delivery"
)

// deliveryWebhookPath is the top-level route a courier POSTs status updates to
// (registered in Router, mirroring /webhook/instagram).
const deliveryWebhookPath = "/webhook/shiprocket"

func (s *Server) deliveryAccountStore() (bot.DeliveryAccountStore, bool) {
	ds, ok := s.store.(bot.DeliveryAccountStore)
	return ds, ok
}

func (s *Server) deliveryShipmentStore() (bot.DeliveryShipmentStore, bool) {
	ss, ok := s.store.(bot.DeliveryShipmentStore)
	return ss, ok
}

// deliveryProvider returns the configured courier adapter, or a lazily-built
// default (tests / unset). MapStatus on the default is pure, so a fresh instance
// is harmless; the ship path always runs with the shared, cache-holding instance
// wired in main.
func (s *Server) deliveryProvider() delivery.Provider {
	if s.delivery != nil {
		return s.delivery
	}
	return delivery.New("")
}

// deliveryWebhookURL is the public URL a courier posts status updates to, built
// from the backend's own origin (not the CRM origin).
func (s *Server) deliveryWebhookURL() string {
	base := strings.TrimRight(strings.TrimSpace(s.publicBaseURL), "/")
	if base == "" {
		base = config.DefaultPublicBaseURL
	}
	return base + deliveryWebhookPath
}

// newWebhookToken mints a random 256-bit webhook secret (hex). It fails closed:
// a crypto/rand read error returns an error rather than a zero/partial token.
func newWebhookToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// deliveryAccountResponse is the owner-facing delivery connection (never secrets)
// plus the courier webhook URL + token the owner pastes into their courier panel.
type deliveryAccountResponse struct {
	bot.DeliveryAccount
	WebhookURL   string `json:"webhook_url,omitempty"`
	WebhookToken string `json:"webhook_token,omitempty"`
}

// getDeliveryAccount returns the owner-facing connection status (never secrets),
// plus the courier webhook URL + token for a connected account. It has NO side
// effects — the token is minted on connect (saveDeliveryAccount), not on read.
func (s *Server) getDeliveryAccount(w http.ResponseWriter, r *http.Request) {
	ds, ok := s.deliveryAccountStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeJSON(w, http.StatusOK, bot.DeliveryAccount{Provider: "shiprocket"})
		return
	}
	acc, err := ds.GetDeliveryAccount(wsID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	resp := deliveryAccountResponse{DeliveryAccount: acc}
	if ss, ok := s.deliveryShipmentStore(); ok && acc.Connected {
		if token, _ := ss.GetDeliveryWebhookToken(wsID); token != "" {
			resp.WebhookURL = s.deliveryWebhookURL()
			resp.WebhookToken = token
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

// mintWebhookTokenIfMissing mints + stores a courier webhook token on connect,
// once, when the account is connected and has none yet. Best-effort + fail-closed
// (a rand/store error simply leaves the token unset — the owner can regenerate).
func (s *Server) mintWebhookTokenIfMissing(wsID string, connected bool) {
	if !connected {
		return
	}
	ss, ok := s.deliveryShipmentStore()
	if !ok {
		return
	}
	if existing, _ := ss.GetDeliveryWebhookToken(wsID); existing != "" {
		return
	}
	token, err := newWebhookToken()
	if err != nil {
		return
	}
	_ = ss.SetDeliveryWebhookToken(wsID, token)
}

// regenerateDeliveryWebhook rotates the workspace's courier webhook token,
// invalidating the old one. Errors clearly when no delivery account is connected.
func (s *Server) regenerateDeliveryWebhook(w http.ResponseWriter, r *http.Request) {
	ss, ok := s.deliveryShipmentStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("delivery is unavailable"))
		return
	}
	token, err := newWebhookToken()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, errorString("could not generate a webhook token"))
		return
	}
	if err := ss.SetDeliveryWebhookToken(wsID, token); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("connect a delivery account before generating a webhook token"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"webhook_url": s.deliveryWebhookURL(), "webhook_token": token})
}

type deliveryAccountReq struct {
	Provider    string            `json:"provider"`
	Credentials map[string]string `json:"credentials"` // write-only; blank keeps stored
	Pickup      map[string]string `json:"pickup"`
	Enabled     bool              `json:"enabled"`
}

// saveDeliveryAccount upserts the workspace's aggregator credentials (encrypted).
func (s *Server) saveDeliveryAccount(w http.ResponseWriter, r *http.Request) {
	ds, ok := s.deliveryAccountStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("unavailable"))
		return
	}
	var body deliveryAccountReq
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if body.Enabled {
		acc, _ := ds.GetDeliveryAccount(wsID)
		if len(body.Credentials) == 0 && !acc.Connected {
			writeErr(w, http.StatusBadRequest, errors.New("add your provider credentials before enabling"))
			return
		}
	}
	if err := ds.SaveDeliveryAccount(wsID, bot.DeliveryAccountInput{
		Provider: body.Provider, Credentials: body.Credentials, Pickup: body.Pickup, Enabled: body.Enabled,
	}); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	acc, _ := ds.GetDeliveryAccount(wsID)
	// Mint the courier webhook token on connect (once), so an API-only enable still
	// gets one and the GET stays side-effect free.
	s.mintWebhookTokenIfMissing(wsID, acc.Connected)
	acc, _ = ds.GetDeliveryAccount(wsID)
	resp := deliveryAccountResponse{DeliveryAccount: acc}
	if ss, ok := s.deliveryShipmentStore(); ok && acc.Connected {
		if token, _ := ss.GetDeliveryWebhookToken(wsID); token != "" {
			resp.WebhookURL = s.deliveryWebhookURL()
			resp.WebhookToken = token
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

// deleteDeliveryAccount disconnects the logistics provider.
func (s *Server) deleteDeliveryAccount(w http.ResponseWriter, r *http.Request) {
	ds, ok := s.deliveryAccountStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("unavailable"))
		return
	}
	if err := ds.DeleteDeliveryAccount(wsID); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
