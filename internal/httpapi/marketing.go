package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/whatsapp"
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
	// Contacts (M0)
	r.Get("/marketing/contacts", s.listContacts)
	r.Post("/marketing/contacts", s.saveContact)
	r.Post("/marketing/contacts/import", s.importContacts)
	r.Delete("/marketing/contacts/{id}", s.deleteContact)

	// Connection — the WhatsApp Business Account id needed for template management.
	r.Get("/marketing/connection", s.getMarketingConnection)
	r.Put("/marketing/connection", s.setMarketingConnection)

	// Templates (M1)
	r.Get("/marketing/templates", s.listTemplates)
	r.Post("/marketing/templates", s.saveTemplate)                  // create/edit a draft
	r.Post("/marketing/templates/existing", s.registerExistingTemplate) // paste an already-approved name
	r.Post("/marketing/templates/sync", s.syncTemplates)            // pull statuses from Meta
	r.Get("/marketing/templates/{id}", s.getTemplate)
	r.Delete("/marketing/templates/{id}", s.deleteTemplate)
	r.Post("/marketing/templates/{id}/submit", s.submitTemplate)    // submit a draft to Meta
}

// marketingConn returns the WhatsApp-creds resolver if supported (Postgres).
func (s *Server) marketingConn() (marketing.Connection, bool) {
	c, ok := s.store.(marketing.Connection)
	return c, ok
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

// ── Connection (WABA id for template management) ─────────────────────────────

type marketingConnResp struct {
	Connected     bool   `json:"connected"`      // a WhatsApp number is attached to the workspace
	PhoneNumberID string `json:"phone_number_id"`
	WABAID        string `json:"waba_id"`
	HasToken      bool   `json:"has_token"`      // a per-bot access token is set (never the token itself)
}

func (s *Server) getMarketingConnection(w http.ResponseWriter, r *http.Request) {
	conn, ok := s.marketingConn()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeJSON(w, http.StatusOK, marketingConnResp{})
		return
	}
	phone, token, waba, connected := conn.MarketingCreds(wsID)
	writeJSON(w, http.StatusOK, marketingConnResp{Connected: connected, PhoneNumberID: phone, WABAID: waba, HasToken: token != ""})
}

func (s *Server) setMarketingConnection(w http.ResponseWriter, r *http.Request) {
	conn, ok := s.marketingConn()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeErr(w, http.StatusServiceUnavailable, errors.New("marketing requires Postgres — set DATABASE_URL"))
		return
	}
	var body struct {
		WABAID string `json:"waba_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := conn.SetMarketingWABA(wsID, strings.TrimSpace(body.WABAID)); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.getMarketingConnection(w, r)
}

// ── Templates ────────────────────────────────────────────────────────────────

type templateReq struct {
	ID              string                     `json:"id"`
	Name            string                     `json:"name"`
	Category        string                     `json:"category"`
	Language        string                     `json:"language"`
	Header          string                     `json:"header"`
	Body            string                     `json:"body"`
	Footer          string                     `json:"footer"`
	Buttons         []marketing.TemplateButton `json:"buttons"`
	VariableSamples []string                   `json:"variable_samples"`
}

func (r templateReq) toTemplate() marketing.Template {
	return marketing.CleanTemplate(marketing.Template{
		ID: r.ID, Name: r.Name, Category: r.Category, Language: r.Language,
		Header: r.Header, Body: r.Body, Footer: r.Footer,
		Buttons: r.Buttons, VariableSamples: r.VariableSamples,
	})
}

func (s *Server) listTemplates(w http.ResponseWriter, r *http.Request) {
	ms, ok := s.marketingStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeJSON(w, http.StatusOK, []marketing.Template{})
		return
	}
	ts, err := ms.ListMarketingTemplates(wsID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if ts == nil {
		ts = []marketing.Template{}
	}
	writeJSON(w, http.StatusOK, ts)
}

func (s *Server) getTemplate(w http.ResponseWriter, r *http.Request) {
	ms, ok := s.marketingStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeErr(w, http.StatusServiceUnavailable, errors.New("marketing requires Postgres — set DATABASE_URL"))
		return
	}
	t, err := ms.GetMarketingTemplate(wsID, chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

// saveTemplate creates or edits a DRAFT template. An already-submitted (pending) or
// approved template is immutable on Meta's side, so we refuse to edit it here —
// the owner must create a new one (WhatsApp templates can't be changed in place).
func (s *Server) saveTemplate(w http.ResponseWriter, r *http.Request) {
	ms, ok := s.marketingStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeErr(w, http.StatusServiceUnavailable, errors.New("marketing requires Postgres — set DATABASE_URL"))
		return
	}
	var body templateReq
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if body.ID != "" {
		existing, err := ms.GetMarketingTemplate(wsID, body.ID)
		if err != nil {
			writeErr(w, http.StatusNotFound, err)
			return
		}
		if existing.MetaStatus == marketing.TemplateApproved || existing.MetaStatus == marketing.TemplatePending {
			writeErr(w, http.StatusBadRequest, errors.New("a submitted or approved template can't be edited — create a new one"))
			return
		}
	}
	t := body.toTemplate()
	if err := marketing.ValidateTemplate(t); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	saved, err := ms.SaveMarketingTemplate(wsID, t)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) deleteTemplate(w http.ResponseWriter, r *http.Request) {
	ms, ok := s.marketingStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeErr(w, http.StatusServiceUnavailable, errors.New("marketing requires Postgres — set DATABASE_URL"))
		return
	}
	if err := ms.DeleteMarketingTemplate(wsID, chi.URLParam(r, "id")); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// registerExistingTemplate records an ALREADY-approved Meta template by name so it
// can be used in campaigns without re-submitting. We trust the seller that it
// exists + is approved on their WABA (a later sync confirms). Body is still
// captured so we know the variable count for campaign mapping.
func (s *Server) registerExistingTemplate(w http.ResponseWriter, r *http.Request) {
	ms, ok := s.marketingStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeErr(w, http.StatusServiceUnavailable, errors.New("marketing requires Postgres — set DATABASE_URL"))
		return
	}
	var body templateReq
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	t := body.toTemplate()
	if err := marketing.ValidateTemplate(t); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	saved, err := ms.SaveMarketingTemplate(wsID, t)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if err := ms.SetMarketingTemplateMeta(wsID, saved.ID, saved.Name, marketing.TemplateApproved, ""); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	out, _ := ms.GetMarketingTemplate(wsID, saved.ID)
	writeJSON(w, http.StatusOK, out)
}

// submitTemplate sends a draft to Meta for approval and records the pending status.
func (s *Server) submitTemplate(w http.ResponseWriter, r *http.Request) {
	ms, ok := s.marketingStore()
	conn, ok2 := s.marketingConn()
	wsID := workspaceFromCtx(r.Context())
	if !ok || !ok2 || wsID == "" {
		writeErr(w, http.StatusServiceUnavailable, errors.New("marketing requires Postgres — set DATABASE_URL"))
		return
	}
	client := s.waClient()
	if client == nil {
		writeErr(w, http.StatusServiceUnavailable, errors.New("WhatsApp is not configured on the server"))
		return
	}
	t, err := ms.GetMarketingTemplate(wsID, chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if t.MetaStatus == marketing.TemplateApproved {
		writeErr(w, http.StatusBadRequest, errors.New("this template is already approved"))
		return
	}
	_, token, wabaID, connected := conn.MarketingCreds(wsID)
	if !connected || wabaID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("connect your WhatsApp Business Account ID before submitting templates"))
		return
	}
	res, err := client.CreateTemplate(r.Context(), token, wabaID, toMetaTemplate(t))
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	if err := ms.SetMarketingTemplateMeta(wsID, t.ID, t.Name, mapMetaStatus(res.Status), ""); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	out, _ := ms.GetMarketingTemplate(wsID, t.ID)
	writeJSON(w, http.StatusOK, out)
}

// syncTemplates pulls template statuses from Meta and updates our pending rows
// (pending → approved/rejected), so the owner sees review outcomes.
func (s *Server) syncTemplates(w http.ResponseWriter, r *http.Request) {
	ms, ok := s.marketingStore()
	conn, ok2 := s.marketingConn()
	wsID := workspaceFromCtx(r.Context())
	if !ok || !ok2 || wsID == "" {
		writeErr(w, http.StatusServiceUnavailable, errors.New("marketing requires Postgres — set DATABASE_URL"))
		return
	}
	client := s.waClient()
	if client == nil {
		writeErr(w, http.StatusServiceUnavailable, errors.New("WhatsApp is not configured on the server"))
		return
	}
	_, token, wabaID, connected := conn.MarketingCreds(wsID)
	if !connected || wabaID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("connect your WhatsApp Business Account ID first"))
		return
	}
	infos, err := client.ListTemplates(r.Context(), token, wabaID, 200)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	byName := make(map[string]whatsapp.TemplateInfo, len(infos))
	for _, i := range infos {
		byName[i.Name] = i
	}
	templates, err := ms.ListMarketingTemplates(wsID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	for _, t := range templates {
		key := t.MetaTemplateName
		if key == "" {
			key = t.Name
		}
		info, found := byName[key]
		if !found {
			continue
		}
		reason := ""
		if !strings.EqualFold(info.RejectedReason, "NONE") {
			reason = info.RejectedReason
		}
		_ = ms.SetMarketingTemplateMeta(wsID, t.ID, key, mapMetaStatus(info.Status), reason)
	}
	refreshed, _ := ms.ListMarketingTemplates(wsID)
	if refreshed == nil {
		refreshed = []marketing.Template{}
	}
	writeJSON(w, http.StatusOK, refreshed)
}

// waClient returns the shared WhatsApp client (token is passed per call), or nil.
func (s *Server) waClient() *whatsapp.Client {
	if s.processor == nil {
		return nil
	}
	return s.processor.Sender()
}

// toMetaTemplate maps our Template into Meta's create-template request (component
// shape; category + button types upper-cased). Samples become the body example.
func toMetaTemplate(t marketing.Template) whatsapp.CreateTemplateRequest {
	var comps []whatsapp.TemplateComponent
	if strings.TrimSpace(t.Header) != "" {
		comps = append(comps, whatsapp.TemplateComponent{Type: "HEADER", Format: "TEXT", Text: t.Header})
	}
	bodyComp := whatsapp.TemplateComponent{Type: "BODY", Text: t.Body}
	if len(t.VariableSamples) > 0 {
		bodyComp.Example = &whatsapp.TemplateExample{BodyText: [][]string{t.VariableSamples}}
	}
	comps = append(comps, bodyComp)
	if strings.TrimSpace(t.Footer) != "" {
		comps = append(comps, whatsapp.TemplateComponent{Type: "FOOTER", Text: t.Footer})
	}
	if len(t.Buttons) > 0 {
		var bs []whatsapp.TemplateButton
		for _, b := range t.Buttons {
			bs = append(bs, whatsapp.TemplateButton{Type: strings.ToUpper(b.Type), Text: b.Text, URL: b.URL})
		}
		comps = append(comps, whatsapp.TemplateComponent{Type: "BUTTONS", Buttons: bs})
	}
	return whatsapp.CreateTemplateRequest{
		Name:       t.Name,
		Language:   t.Language,
		Category:   strings.ToUpper(t.Category),
		Components: comps,
	}
}

// mapMetaStatus folds Meta's template review states into ours.
func mapMetaStatus(metaStatus string) string {
	switch strings.ToUpper(metaStatus) {
	case "APPROVED":
		return marketing.TemplateApproved
	case "REJECTED":
		return marketing.TemplateRejected
	default:
		return marketing.TemplatePending
	}
}
