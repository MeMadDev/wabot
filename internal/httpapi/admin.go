package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/bot"
)

// adminRoutes mounts the management API used by the configuration UI. Storage
// is file-backed for now (bot.FileStore); after each mutation the live registry
// is reloaded so the webhook picks up changes without a restart.
func (s *Server) adminRoutes(r chi.Router) {
	r.Use(s.cors)
	r.Use(s.requireAuth)
	r.Options("/*", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })

	r.Get("/bots", s.listBots)
	r.Post("/bots", s.saveBot)
	r.Post("/bots/generate", s.generateBot)
	r.Get("/bots/{id}", s.getBot)
	r.Put("/bots/{id}", s.saveBot)
	r.Delete("/bots/{id}", s.deleteBot)
	r.Get("/bots/{id}/conversations", s.listConversations)
	r.Get("/bots/{id}/conversations/{waId}", s.conversationMessages)
	r.Post("/bots/{id}/conversations/{waId}/reply", s.replyConversation)
}

// generateBot scrapes a business URL and returns a DRAFT bot config (not saved)
// for the user to review and edit before creating.
func (s *Server) generateBot(w http.ResponseWriter, r *http.Request) {
	var body struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.URL) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("url is required"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	cfg, err := s.processor.GenerateConfig(ctx, body.URL)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

// replyConversation sends a staff-written message to a customer from the panel.
func (s *Server) replyConversation(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	waID := chi.URLParam(r, "waId")
	var body struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Text) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("text is required"))
		return
	}
	cfg, err := s.store.Get(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	if err := s.processor.ManualReply(ctx, id, cfg.PhoneNumberID, waID, body.Text); err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listConversations(w http.ResponseWriter, r *http.Request) {
	reader, ok := s.store.(bot.ConversationReader)
	if !ok {
		writeJSON(w, http.StatusOK, []bot.ConversationSummary{})
		return
	}
	convos, err := reader.Conversations(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if convos == nil {
		convos = []bot.ConversationSummary{}
	}
	writeJSON(w, http.StatusOK, convos)
}

func (s *Server) conversationMessages(w http.ResponseWriter, r *http.Request) {
	reader, ok := s.store.(bot.ConversationReader)
	if !ok {
		writeJSON(w, http.StatusOK, []bot.StoredMessage{})
		return
	}
	msgs, err := reader.ConversationMessages(chi.URLParam(r, "id"), chi.URLParam(r, "waId"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if msgs == nil {
		msgs = []bot.StoredMessage{}
	}
	writeJSON(w, http.StatusOK, msgs)
}

func (s *Server) listBots(w http.ResponseWriter, _ *http.Request) {
	bots, err := s.store.List()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if bots == nil {
		bots = []bot.BotConfig{}
	}
	writeJSON(w, http.StatusOK, bots)
}

func (s *Server) getBot(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.store.Get(chi.URLParam(r, "id"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (s *Server) saveBot(w http.ResponseWriter, r *http.Request) {
	var cfg bot.BotConfig
	if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	// On PUT the id comes from the path.
	if id := chi.URLParam(r, "id"); id != "" {
		cfg.ID = id
	}

	saved, err := s.store.Save(cfg)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.registry.Reload(); err != nil {
		// The config was written but the live registry failed to reload.
		s.log.Error("registry reload after save failed", "error", err)
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.log.Info("bot saved", "id", saved.ID, "phone_number_id", saved.PhoneNumberID)
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) deleteBot(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Delete(chi.URLParam(r, "id")); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := s.registry.Reload(); err != nil {
		s.log.Error("registry reload after delete failed", "error", err)
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// cors allows the local Next.js dev server (and the configured origin) to call
// the API from the browser.
func (s *Server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := s.allowOrigin
		if origin == "" {
			origin = "*"
		}
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
