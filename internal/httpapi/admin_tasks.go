package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/bot"
)

// taskStore is the subset of PostgresStore the admin task board needs.
type taskStore interface {
	ListTasks(ctx context.Context) ([]bot.AdminTask, error)
	CreateTask(ctx context.Context, t bot.AdminTask) (bot.AdminTask, error)
	UpdateTask(ctx context.Context, id string, t bot.AdminTask) error
	DeleteTask(ctx context.Context, id string) error
}

// adminListTasks returns every task on the board (parents + sub-tasks, flat with
// parent_id; the frontend nests them).
func (s *Server) adminListTasks(w http.ResponseWriter, r *http.Request) {
	ts, ok := s.store.(taskStore)
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, errorString("tasks require Postgres — set DATABASE_URL"))
		return
	}
	tasks, err := ts.ListTasks(r.Context())
	if err != nil {
		s.serverErr(w, "couldn't load the tasks", err)
		return
	}
	if tasks == nil {
		tasks = []bot.AdminTask{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"tasks": tasks, "total": len(tasks)})
}

// validateTask applies defaults and rejects unknown enum values.
func validateTask(t *bot.AdminTask) error {
	t.Title = strings.TrimSpace(t.Title)
	if t.Title == "" {
		return errorString("title required")
	}
	if t.Category == "" {
		t.Category = "development"
	}
	if t.Status == "" {
		t.Status = "backlog"
	}
	if t.Priority == "" {
		t.Priority = "medium"
	}
	if !bot.TaskCategories[t.Category] {
		return errorString("invalid category")
	}
	if !bot.TaskStatuses[t.Status] {
		return errorString("invalid status")
	}
	if !bot.TaskPriorities[t.Priority] {
		return errorString("invalid priority")
	}
	return nil
}

// adminCreateTask inserts a task.
func (s *Server) adminCreateTask(w http.ResponseWriter, r *http.Request) {
	ts, ok := s.store.(taskStore)
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, errorString("tasks require Postgres — set DATABASE_URL"))
		return
	}
	var t bot.AdminTask
	if err := json.NewDecoder(r.Body).Decode(&t); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := validateTask(&t); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	created, err := ts.CreateTask(r.Context(), t)
	if err != nil {
		s.serverErr(w, "couldn't create the task", err)
		return
	}
	writeJSON(w, http.StatusOK, created)
}

// adminUpdateTask updates an existing task.
func (s *Server) adminUpdateTask(w http.ResponseWriter, r *http.Request) {
	ts, ok := s.store.(taskStore)
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, errorString("tasks require Postgres — set DATABASE_URL"))
		return
	}
	id := chi.URLParam(r, "id")
	if id == "" {
		writeErr(w, http.StatusBadRequest, errorString("id required"))
		return
	}
	var t bot.AdminTask
	if err := json.NewDecoder(r.Body).Decode(&t); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := validateTask(&t); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if !s.adminTaskFound(w, r, id) {
		return
	}
	if err := ts.UpdateTask(r.Context(), id, t); err != nil {
		s.serverErr(w, "couldn't update the task", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// adminDeleteTask removes a task (sub-tasks cascade).
func (s *Server) adminDeleteTask(w http.ResponseWriter, r *http.Request) {
	ts, ok := s.store.(taskStore)
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, errorString("tasks require Postgres — set DATABASE_URL"))
		return
	}
	id := chi.URLParam(r, "id")
	if id == "" {
		writeErr(w, http.StatusBadRequest, errorString("id required"))
		return
	}
	if !s.adminTaskFound(w, r, id) {
		return
	}
	if err := ts.DeleteTask(r.Context(), id); err != nil {
		s.serverErr(w, "couldn't delete the task", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
