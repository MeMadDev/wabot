package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/bot"
)

func (s *Server) categoryStore() (bot.CategoryStore, bool) {
	cs, ok := s.store.(bot.CategoryStore)
	return cs, ok
}

func (s *Server) listCategories(w http.ResponseWriter, r *http.Request) {
	cs, ok := s.categoryStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeJSON(w, http.StatusOK, []bot.Category{})
		return
	}
	cats, err := cs.ListCategories(wsID, modeFromCtx(r.Context()))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if cats == nil {
		cats = []bot.Category{}
	}
	writeJSON(w, http.StatusOK, cats)
}

func (s *Server) createCategory(w http.ResponseWriter, r *http.Request) {
	cs, ok := s.categoryStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("unavailable"))
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	c, err := cs.CreateCategory(wsID, modeFromCtx(r.Context()), body.Name)
	if errors.Is(err, bot.ErrCategoryNameTaken) {
		writeErr(w, http.StatusConflict, err)
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) renameCategory(w http.ResponseWriter, r *http.Request) {
	cs, ok := s.categoryStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("unavailable"))
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := cs.RenameCategory(wsID, modeFromCtx(r.Context()), chi.URLParam(r, "id"), body.Name); err != nil {
		if errors.Is(err, bot.ErrNotFound) {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		if errors.Is(err, bot.ErrCategoryNameTaken) {
			writeErr(w, http.StatusConflict, err)
			return
		}
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) deleteCategory(w http.ResponseWriter, r *http.Request) {
	cs, ok := s.categoryStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("unavailable"))
		return
	}
	if err := cs.DeleteCategory(wsID, modeFromCtx(r.Context()), chi.URLParam(r, "id")); err != nil {
		if errors.Is(err, bot.ErrNotFound) {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) reorderCategories(w http.ResponseWriter, r *http.Request) {
	cs, ok := s.categoryStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("unavailable"))
		return
	}
	var body struct {
		IDs []string `json:"ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := cs.ReorderCategories(wsID, modeFromCtx(r.Context()), body.IDs); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
