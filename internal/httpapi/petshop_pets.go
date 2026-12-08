package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/petshop"
	"github.com/memaddev/wabot/internal/scheduler"
	"github.com/memaddev/wabot/internal/subjects"
)

// Pets and pet settings (PET_API.md "Pets" / "Settings").

// petBody is the create/update body for a pet.
type petBody struct {
	CustomerID   string          `json:"customer_id"`
	Phone        string          `json:"phone"`
	CustomerName string          `json:"customer_name"`
	Name         string          `json:"name"`
	Species      string          `json:"species"`
	Breed        string          `json:"breed"`
	Birthday     string          `json:"birthday"`
	Attrs        json.RawMessage `json:"attrs"`
}

// subject validates the body into a pet; msg is the user-facing reason when not ok.
func (b petBody) subject() (sub subjects.Subject, msg string) {
	sp := strings.ToLower(strings.TrimSpace(b.Species))
	if !petshop.ValidSpecies(sp) {
		return subjects.Subject{}, "species must be dog, cat or other"
	}
	if bd := strings.TrimSpace(b.Birthday); bd != "" {
		day, err := time.ParseInLocation(time.DateOnly, bd, scheduler.IST)
		if err != nil {
			return subjects.Subject{}, "birthday must be a date like 2022-03-01"
		}
		if day.After(time.Now().In(scheduler.IST)) {
			return subjects.Subject{}, "birthday can't be in the future"
		}
	}
	return subjects.Subject{Name: b.Name, Species: sp, Breed: b.Breed, Birthday: strings.TrimSpace(b.Birthday), Attrs: b.Attrs}, ""
}

// writeSubjectErr maps a subjects error onto the response.
func (s *Server) writeSubjectErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, subjects.ErrNotFound):
		petNotFound(w)
	case errors.Is(err, subjects.ErrInvalid):
		petInvalid(w, err)
	default:
		s.petInternal(w, err)
	}
}

// POST /api/pet/pets — add a pet to a customer, by customer_id or by phone (the
// counter's "+ Pet" for a new customer creates the profile).
func (s *Server) petCreate(w http.ResponseWriter, r *http.Request) {
	ps, _ := s.petStore()
	wsID := workspaceFromCtx(r.Context())
	var body petBody
	if !decodePet(w, r, &body) {
		return
	}
	sub, msg := body.subject()
	if msg != "" {
		petErr(w, http.StatusBadRequest, petCodeInvalid, msg)
		return
	}
	var out subjects.Subject
	var err error
	switch {
	case body.CustomerID != "":
		sub.CustomerProfileID = body.CustomerID
		out, err = ps.CreateSubject(r.Context(), wsID, sub)
	case marketing.NormalizePhone(body.Phone) != "":
		out, err = ps.CreateSubjectForPhone(r.Context(), wsID, body.Phone, stripUnsafeField(body.CustomerName), sub)
	default:
		petErr(w, http.StatusBadRequest, petCodeInvalid, "customer_id or a valid phone is required")
		return
	}
	if err != nil {
		s.writeSubjectErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

// GET /api/pet/pets/{pid}
func (s *Server) petGet(w http.ResponseWriter, r *http.Request) {
	ps, _ := s.petStore()
	out, err := ps.GetSubject(r.Context(), workspaceFromCtx(r.Context()), chi.URLParam(r, "pid"))
	if err != nil {
		s.writeSubjectErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// PUT /api/pet/pets/{pid} — replaces name/species/breed/birthday/attrs (a field
// left out is cleared; never the owner or status).
func (s *Server) petUpdate(w http.ResponseWriter, r *http.Request) {
	ps, _ := s.petStore()
	var body petBody
	if !decodePet(w, r, &body) {
		return
	}
	sub, msg := body.subject()
	if msg != "" {
		petErr(w, http.StatusBadRequest, petCodeInvalid, msg)
		return
	}
	sub.ID = chi.URLParam(r, "pid")
	out, err := ps.UpdateSubject(r.Context(), workspaceFromCtx(r.Context()), sub)
	if err != nil {
		s.writeSubjectErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// PUT /api/pet/pets/{pid}/status {"status":"active"|"in_memory"|"archived"} —
// leaving active cancels every queued message for that pet (same transaction).
func (s *Server) petSetStatus(w http.ResponseWriter, r *http.Request) {
	ps, _ := s.petStore()
	wsID, id := workspaceFromCtx(r.Context()), chi.URLParam(r, "pid")
	var body struct {
		Status subjects.Status `json:"status"`
	}
	if !decodePet(w, r, &body) {
		return
	}
	if !body.Status.Valid() {
		petErr(w, http.StatusBadRequest, petCodeInvalid, "status must be active, in_memory or archived")
		return
	}
	n, err := ps.SetSubjectStatus(r.Context(), wsID, id, body.Status)
	if err != nil {
		s.writeSubjectErr(w, err)
		return
	}
	out, err := ps.GetSubject(r.Context(), wsID, id)
	if err != nil {
		s.writeSubjectErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"pet": out, "reminders_cancelled": n})
}

// GET /api/pet/settings/send-window
func (s *Server) petGetSendWindow(w http.ResponseWriter, r *http.Request) {
	ps, _ := s.petStore()
	win, err := ps.GetSendWindow(r.Context(), workspaceFromCtx(r.Context()))
	if err != nil {
		s.petInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, win)
}

// PUT /api/pet/settings/send-window {open_minute, close_minute, closed_day}
func (s *Server) petPutSendWindow(w http.ResponseWriter, r *http.Request) {
	ps, _ := s.petStore()
	wsID := workspaceFromCtx(r.Context())
	var win scheduler.SendWindow
	if !decodePet(w, r, &win) {
		return
	}
	err := ps.SetSendWindow(r.Context(), wsID, win)
	if errors.Is(err, scheduler.ErrInvalidWindow) {
		petErr(w, http.StatusBadRequest, petCodeInvalid, "send window must be open < close, within 00:00–24:00, closed_day 0–6")
		return
	}
	if err != nil {
		s.petInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, win)
}
