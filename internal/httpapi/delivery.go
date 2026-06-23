package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/memaddev/wabot/internal/bot"
)

func (s *Server) deliveryAccountStore() (bot.DeliveryAccountStore, bool) {
	ds, ok := s.store.(bot.DeliveryAccountStore)
	return ds, ok
}

// getDeliveryAccount returns the owner-facing connection status (never secrets).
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
	writeJSON(w, http.StatusOK, acc)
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
	writeJSON(w, http.StatusOK, acc)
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
