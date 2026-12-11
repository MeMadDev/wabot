package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/bot"
)

// maxAdminBotDisabledBody caps PUT /api/admin/bots/{id}/disabled.
const maxAdminBotDisabledBody = 1 << 10

// PUT /api/admin/bots/{id}/disabled {"disabled": bool} — pause or resume any
// bot, across workspaces (ADMIN_UX_AUDIT B3). The registry reloads before the
// reply, so a 200 means the live webhook path already follows the new state.
func (s *Server) adminSetBotDisabled(w http.ResponseWriter, r *http.Request) {
	bd, ok := s.store.(bot.BotDisabler)
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, errorString("pausing a bot requires a bot store"))
		return
	}
	var body struct {
		Disabled *bool `json:"disabled"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxAdminBotDisabledBody)).Decode(&body); err != nil || body.Disabled == nil {
		writeErr(w, http.StatusBadRequest, errorString(`body must be {"disabled": true|false}`))
		return
	}
	id := chi.URLParam(r, "id")
	cfg, err := bd.SetBotDisabled(r.Context(), id, *body.Disabled)
	if errors.Is(err, bot.ErrNotFound) {
		writeErr(w, http.StatusNotFound, errorString("bot not found"))
		return
	}
	if errors.Is(err, bot.ErrPauseRefused) {
		writeErr(w, http.StatusConflict, err)
		return
	}
	if err != nil {
		s.log.Error("admin set bot disabled failed", "bot", id, "error", err)
		writeErr(w, http.StatusInternalServerError, errorString("could not update the bot"))
		return
	}
	s.log.Info("admin set bot disabled", "bot", cfg.ID, "workspace", cfg.WorkspaceID,
		"disabled", cfg.Disabled, "admin_id", ownerFromCtx(r.Context()))
	if s.registry != nil {
		if err := s.registry.Reload(); err != nil {
			s.log.Error("registry reload after admin bot pause failed", "bot", cfg.ID, "error", err)
			writeErr(w, http.StatusInternalServerError,
				errorString("saved, but the running bot did not reload yet; try again"))
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"bot": cfg})
}
