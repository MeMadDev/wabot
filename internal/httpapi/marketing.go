package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/marketing"
)

// maxContactsCSV bounds a contact import. The whole request is capped (memory +
// abuse); ParseContactsCSV further caps at marketing.MaxImportRows.
const maxContactsCSV = 5 << 20 // 5 MB

// marketingStore returns the marketing persistence if supported (Postgres only).
func (s *Server) marketingStore() (marketing.Store, bool) {
	ms, ok := s.store.(marketing.Store)
	return ms, ok
}

// marketingRoutes registers the workspace-scoped Marketing pillar API. M0 covers
// the contact audience (list / add / delete / CSV import). Mounted inside the
// requireWorkspace group, so every handler is scoped to the caller's workspace.
// Managing contacts is ungated; the paid entitlement gate lands on the *send*
// action in a later phase (M2), where real money/quality-rating risk lives.
func (s *Server) marketingRoutes(r chi.Router) {
	r.Get("/marketing/contacts", s.listContacts)
	r.Post("/marketing/contacts", s.saveContact)
	r.Post("/marketing/contacts/import", s.importContacts)
	r.Delete("/marketing/contacts/{id}", s.deleteContact)
}

// listContacts returns the workspace's marketing contacts (newest first).
func (s *Server) listContacts(w http.ResponseWriter, r *http.Request) {
	ms, ok := s.marketingStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeJSON(w, http.StatusOK, []marketing.Contact{})
		return
	}
	contacts, err := ms.ListMarketingContacts(wsID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if contacts == nil {
		contacts = []marketing.Contact{}
	}
	writeJSON(w, http.StatusOK, contacts)
}

// contactReq is the body for adding/editing one contact by hand.
type contactReq struct {
	Phone       string            `json:"phone"`
	Name        string            `json:"name"`
	OptInStatus string            `json:"opt_in_status"`
	Tags        []string          `json:"tags"`
	Attributes  map[string]string `json:"attributes"`
}

// saveContact upserts one contact (manual add/edit). Honours the passed opt-in
// status (explicit-control path). Phone is normalized + validated server-side.
func (s *Server) saveContact(w http.ResponseWriter, r *http.Request) {
	ms, ok := s.marketingStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeErr(w, http.StatusServiceUnavailable, errors.New("marketing requires Postgres — set DATABASE_URL"))
		return
	}
	var body contactReq
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	c, valid := marketing.CleanContact(marketing.Contact{
		Phone:       body.Phone,
		Name:        body.Name,
		OptInStatus: marketing.OptInStatus(body.OptInStatus),
		OptInSource: marketing.SourceManual,
		Tags:        body.Tags,
		Attributes:  body.Attributes,
	})
	if !valid {
		writeErr(w, http.StatusBadRequest, errors.New("a valid phone number is required"))
		return
	}
	saved, err := ms.UpsertMarketingContact(wsID, c)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

// deleteContact removes one contact (workspace-scoped — a foreign id is a no-op).
func (s *Server) deleteContact(w http.ResponseWriter, r *http.Request) {
	ms, ok := s.marketingStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeErr(w, http.StatusServiceUnavailable, errors.New("marketing requires Postgres — set DATABASE_URL"))
		return
	}
	if err := ms.DeleteMarketingContact(wsID, chi.URLParam(r, "id")); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// importContacts ingests a CSV (multipart "file"). A "consent" form field set to
// "true" means the seller attests these contacts opted in → they import as
// opted_in; otherwise they import as unknown (and must opt in before any campaign
// can reach them). Returns add/update/skip counts + per-row warnings.
func (s *Server) importContacts(w http.ResponseWriter, r *http.Request) {
	ms, ok := s.marketingStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeErr(w, http.StatusServiceUnavailable, errors.New("marketing requires Postgres — set DATABASE_URL"))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxContactsCSV+(1<<16))
	if err := r.ParseMultipartForm(maxContactsCSV); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("file too large or invalid (max 5MB)"))
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("missing CSV file"))
		return
	}
	defer file.Close()

	status := marketing.OptInUnknown
	if strings.EqualFold(strings.TrimSpace(r.FormValue("consent")), "true") {
		status = marketing.OptedIn
	}

	contacts, warnings, err := marketing.ParseContactsCSV(file, marketing.SourceImport, status)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	res, err := ms.ImportMarketingContacts(wsID, contacts)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	res.Skipped = len(warnings)
	res.Warnings = warnings
	writeJSON(w, http.StatusOK, res)
}
