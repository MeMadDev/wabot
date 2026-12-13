package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/ids"
	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/outbound"
	"github.com/memaddev/wabot/internal/products"
	"github.com/memaddev/wabot/internal/whatsapp"
)

// campaignSendInterval throttles broadcast sends to protect the number's quality
// rating (≈3 messages/sec). MVP background worker; a queue comes later if needed.
const campaignSendInterval = 300 * time.Millisecond

// maxContactsCSV bounds a contact import. The whole request is capped (memory +
// abuse); ReadContactsCSV further caps at marketing.MaxImportRows.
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
	r.Post("/marketing/templates", s.saveTemplate)                      // create/edit a draft
	r.Post("/marketing/templates/existing", s.registerExistingTemplate) // paste an already-approved name
	r.Post("/marketing/templates/sync", s.syncTemplates)                // pull statuses from Meta
	r.Get("/marketing/templates/{id}", s.getTemplate)
	r.Delete("/marketing/templates/{id}", s.deleteTemplate)
	r.Post("/marketing/templates/{id}/submit", s.submitTemplate) // submit a draft to Meta

	// Campaigns (M2)
	r.Get("/marketing/campaigns", s.listCampaigns)
	r.Post("/marketing/campaigns", s.createCampaign)
	r.Post("/marketing/campaigns/preview", s.previewAudience) // count the opted-in audience
	r.Get("/marketing/campaigns/{id}", s.getCampaign)
	r.Get("/marketing/campaigns/{id}/analytics", s.campaignAnalytics)
	r.Get("/marketing/campaigns/{id}/send-preview", s.campaignSendPreview) // Smart Send estimate
	r.Post("/marketing/campaigns/{id}/send", s.sendCampaign)               // entitlement-gated; launches the bg worker
	r.Post("/marketing/campaigns/{id}/resume", s.resumeCampaign)           // restart a partial/failed run, skipping reached

	// Automations (M3) — order-event → template. Products mode only: the table is
	// keyed per workspace until its per-mode key lands (MODE_SEPARATION_SCHEMA §2).
	r.Group(func(r chi.Router) {
		r.Use(automationsInProductsOnly)
		r.Get("/marketing/automations", s.listAutomations)
		r.Put("/marketing/automations/{event}", s.saveAutomation)
		// Order-updates draft library + one-tap create→submit→link an approved template.
		r.Get("/marketing/automations/drafts", s.listAutomationDrafts)
		r.Post("/marketing/automations/{event}/template", s.createAutomationTemplate)
	})
}

// codeAutomationsNotInMode: order-update automations exist in Products mode only.
const codeAutomationsNotInMode = "automations_not_in_mode"

// automationsInProductsOnly refuses the order-update automation routes outside
// Products mode: marketing_automations has one row per (workspace, event), so a
// Pets edit would rewrite the Products messages (and Pets counter bills never
// send order updates).
func automationsInProductsOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if modeFromCtx(r.Context()) != bot.VerticalNone {
			writeJSON(w, http.StatusConflict, map[string]string{
				"error": "Order update messages are part of Products mode", "code": codeAutomationsNotInMode})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// marketingAutomationStore returns the automations persistence if supported.
func (s *Server) marketingAutomationStore() (marketing.AutomationStore, bool) {
	a, ok := s.store.(marketing.AutomationStore)
	return a, ok
}

// marketingCampaignStore returns the campaign persistence if supported (Postgres).
func (s *Server) marketingCampaignStore() (marketing.CampaignStore, bool) {
	c, ok := s.store.(marketing.CampaignStore)
	return c, ok
}

// marketingConn returns the WhatsApp-creds resolver if supported (Postgres).
func (s *Server) marketingConn() (marketing.Connection, bool) {
	c, ok := s.store.(marketing.Connection)
	return c, ok
}

// listContacts returns the workspace's marketing contacts (newest first). With
// ?phone (any spelling) it is a lookup: the mode's contact with exactly that
// normalized phone, as a list of 0 or 1; an unusable phone finds none.
func (s *Server) listContacts(w http.ResponseWriter, r *http.Request) {
	ms, ok := s.marketingStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeJSON(w, http.StatusOK, []marketing.Contact{})
		return
	}
	var contacts []marketing.Contact
	var err error
	if q := r.URL.Query(); q.Has("phone") {
		lookup, canLookup := s.store.(marketing.ContactLookup)
		if phone := marketing.NormalizePhone(q.Get("phone")); canLookup && phone != "" {
			contacts, err = lookup.FindMarketingContact(wsID, modeFromCtx(r.Context()), phone)
		}
	} else {
		contacts, err = ms.ListMarketingContacts(wsID, modeFromCtx(r.Context()))
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if contacts == nil {
		contacts = []marketing.Contact{}
	}
	writeJSON(w, http.StatusOK, contacts)
}

// contactReq is the body for adding/editing one contact by hand. On an existing
// phone it merges: an omitted (or null) "tags" keeps the stored tags while a
// sent list, even [], replaces them; attributes merge, where a null value
// deletes that key and a blank one keeps it; a null name clears the name, while
// an omitted or empty one and an omitted or "unknown" opt_in_status change nothing.
type contactReq struct {
	Phone       string             `json:"phone"`
	Name        nullableString     `json:"name"`
	OptInStatus string             `json:"opt_in_status"`
	Tags        []string           `json:"tags"`
	Attributes  map[string]*string `json:"attributes"`
}

// attrs splits the sent attributes into values to set and keys to delete (null).
func (b contactReq) attrs() (set map[string]string, remove []string) {
	set = make(map[string]string, len(b.Attributes))
	for k, v := range b.Attributes {
		if v == nil {
			remove = append(remove, k)
		} else {
			set[k] = *v
		}
	}
	return set, remove
}

// saveContact upserts one contact (manual add/edit, merge rules on contactReq).
// An explicit opted_in or opted_out applies; an opt-out is never lifted here.
// Phone is normalized + validated server-side.
func (s *Server) saveContact(w http.ResponseWriter, r *http.Request) {
	ms, ok := s.marketingStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeErr(w, http.StatusServiceUnavailable, errorString("marketing requires Postgres — set DATABASE_URL"))
		return
	}
	var body contactReq
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	set, remove := body.attrs()
	c, valid := marketing.CleanContact(marketing.Contact{
		Phone:            body.Phone,
		Name:             body.Name.Value,
		ClearName:        body.Name.Null,
		OptInStatus:      marketing.OptInStatus(body.OptInStatus),
		OptInSource:      marketing.SourceManual,
		Tags:             body.Tags,
		Attributes:       set,
		RemoveAttributes: remove,
	})
	if !valid {
		writeErr(w, http.StatusBadRequest, errors.New("a valid phone number is required"))
		return
	}
	saved, err := ms.UpsertMarketingContact(wsID, modeFromCtx(r.Context()), c)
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
		writeErr(w, http.StatusServiceUnavailable, errorString("marketing requires Postgres — set DATABASE_URL"))
		return
	}
	err := ms.DeleteMarketingContact(wsID, modeFromCtx(r.Context()), chi.URLParam(r, "id"))
	if errors.Is(err, marketing.ErrOptOutLocked) {
		writeErr(w, http.StatusConflict, err)
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// importContacts ingests a CSV (multipart "file"). A "consent" form field set to
// "true" means the seller attests these contacts opted in → they import as
// opted_in; otherwise they import as unknown (and must opt in before any campaign
// can reach them). Returns add/update/skip counts + warnings: notices that skip
// nothing (consent-looking or ignored columns, merged rows, contacts already
// full of details) first, then one per skipped row.
func (s *Server) importContacts(w http.ResponseWriter, r *http.Request) {
	ms, ok := s.marketingStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeErr(w, http.StatusServiceUnavailable, errorString("marketing requires Postgres — set DATABASE_URL"))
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

	parsed, err := marketing.ReadContactsCSV(file, marketing.SourceImport, status)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	res, err := ms.ImportMarketingContacts(wsID, modeFromCtx(r.Context()), parsed.Contacts)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	res.Skipped = len(parsed.Skips)
	res.Warnings = parsed.Notices
	if res.FullContacts > 0 {
		res.Warnings = append(res.Warnings, marketing.FullNotice(res.FullContacts, res.FullDetails))
	}
	res.Warnings = append(res.Warnings, parsed.Skips...)
	writeJSON(w, http.StatusOK, res)
}

// ── Connection (WABA id for template management) ─────────────────────────────

type marketingConnResp struct {
	Connected     bool   `json:"connected"` // a WhatsApp number is attached to the workspace
	PhoneNumberID string `json:"phone_number_id"`
	WABAID        string `json:"waba_id"`
	HasToken      bool   `json:"has_token"` // a per-bot access token is set (never the token itself)
}

func (s *Server) getMarketingConnection(w http.ResponseWriter, r *http.Request) {
	conn, ok := s.marketingConn()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeJSON(w, http.StatusOK, marketingConnResp{})
		return
	}
	phone, token, waba, connected := conn.MarketingCreds(wsID, modeFromCtx(r.Context()))
	writeJSON(w, http.StatusOK, marketingConnResp{Connected: connected, PhoneNumberID: phone, WABAID: waba, HasToken: token != ""})
}

func (s *Server) setMarketingConnection(w http.ResponseWriter, r *http.Request) {
	conn, ok := s.marketingConn()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeErr(w, http.StatusServiceUnavailable, errorString("marketing requires Postgres — set DATABASE_URL"))
		return
	}
	var body struct {
		WABAID string `json:"waba_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := conn.SetMarketingWABA(wsID, modeFromCtx(r.Context()), strings.TrimSpace(body.WABAID)); err != nil {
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
	HeaderFormat    string                     `json:"header_format"`
	Header          string                     `json:"header"`
	HeaderSample    string                     `json:"header_sample"`
	HeaderMediaURL  string                     `json:"header_media_url"`
	Body            string                     `json:"body"`
	Footer          string                     `json:"footer"`
	Buttons         []marketing.TemplateButton `json:"buttons"`
	VariableSamples []string                   `json:"variable_samples"`
}

func (r templateReq) toTemplate() marketing.Template {
	return marketing.CleanTemplate(marketing.Template{
		ID: r.ID, Name: r.Name, Category: r.Category, Language: r.Language,
		HeaderFormat: r.HeaderFormat, Header: r.Header, HeaderSample: r.HeaderSample, HeaderMediaURL: r.HeaderMediaURL,
		Body: r.Body, Footer: r.Footer,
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
	ts, err := ms.ListMarketingTemplates(wsID, modeFromCtx(r.Context()))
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
		writeErr(w, http.StatusServiceUnavailable, errorString("marketing requires Postgres — set DATABASE_URL"))
		return
	}
	t, err := ms.GetMarketingTemplate(wsID, modeFromCtx(r.Context()), chi.URLParam(r, "id"))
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
		writeErr(w, http.StatusServiceUnavailable, errorString("marketing requires Postgres — set DATABASE_URL"))
		return
	}
	var body templateReq
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if body.ID != "" {
		existing, err := ms.GetMarketingTemplate(wsID, modeFromCtx(r.Context()), body.ID)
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
	if err := marketing.ValidateOwnerTemplate(t); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	saved, err := ms.SaveMarketingTemplate(wsID, modeFromCtx(r.Context()), t)
	if err != nil {
		writeTemplateSaveErr(w, err, t.Name)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

// templateNameUniq is the unique index on a template name per workspace
// (migration 0003).
const templateNameUniq = "marketing_templates_ws_name_uniq"

// pgUniqueViolation is Postgres's SQLSTATE for a unique index violation.
const pgUniqueViolation = "23505"

// writeTemplateSaveErr answers a failed template save: a name already used in
// the workspace is a 409 the owner can fix, anything else a 500.
func writeTemplateSaveErr(w http.ResponseWriter, err error, name string) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation && pgErr.ConstraintName == templateNameUniq {
		writeErr(w, http.StatusConflict, fmt.Errorf("You already have a template called %q. Use a different name.", name))
		return
	}
	writeErr(w, http.StatusInternalServerError, err)
}

// codeTemplateManaged: the template belongs to a platform pack (source pet_pack).
const codeTemplateManaged = "template_managed"

func (s *Server) deleteTemplate(w http.ResponseWriter, r *http.Request) {
	ms, ok := s.marketingStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeErr(w, http.StatusServiceUnavailable, errorString("marketing requires Postgres — set DATABASE_URL"))
		return
	}
	mode, id := modeFromCtx(r.Context()), chi.URLParam(r, "id")
	// Platform pack rows (the pet receipt and reminders) are SmartSeller's: the
	// scheduler sends them by name, so deleting one would stop those messages.
	// A failed read is "not found" (404), so a pack row is never deleted blind.
	if !ids.ValidUUID(id) {
		writeErr(w, http.StatusNotFound, errorString("template not found"))
		return
	}
	t, err := ms.GetMarketingTemplate(wsID, mode, id)
	if err != nil {
		writeErr(w, http.StatusNotFound, errorString("template not found"))
		return
	}
	if t.Source == marketing.SourcePetPack {
		writeJSON(w, http.StatusConflict, map[string]string{"code": codeTemplateManaged,
			"error": "SmartSeller manages this template for your automatic messages, so it can't be deleted."})
		return
	}
	if err := ms.DeleteMarketingTemplate(wsID, mode, id); err != nil {
		s.log.Error("delete template failed", "workspace", wsID, "template", id, "error", err)
		writeErr(w, http.StatusInternalServerError, errorString("couldn't delete the template — please try again"))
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
		writeErr(w, http.StatusServiceUnavailable, errorString("marketing requires Postgres — set DATABASE_URL"))
		return
	}
	var body templateReq
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	t := body.toTemplate()
	if err := marketing.ValidateOwnerTemplate(t); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	saved, err := ms.SaveMarketingTemplate(wsID, modeFromCtx(r.Context()), t)
	if err != nil {
		writeTemplateSaveErr(w, err, t.Name)
		return
	}
	if err := ms.SetMarketingTemplateMeta(wsID, saved.ID, saved.Name, marketing.TemplateApproved, ""); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	out, _ := ms.GetMarketingTemplate(wsID, modeFromCtx(r.Context()), saved.ID)
	writeJSON(w, http.StatusOK, out)
}

// submitTemplate sends a draft to Meta for approval and records the pending status.
func (s *Server) submitTemplate(w http.ResponseWriter, r *http.Request) {
	ms, ok := s.marketingStore()
	conn, ok2 := s.marketingConn()
	wsID := workspaceFromCtx(r.Context())
	if !ok || !ok2 || wsID == "" {
		writeErr(w, http.StatusServiceUnavailable, errorString("marketing requires Postgres — set DATABASE_URL"))
		return
	}
	client := s.waClient()
	if client == nil {
		writeErr(w, http.StatusServiceUnavailable, errorString("WhatsApp is not configured on the server"))
		return
	}
	t, err := ms.GetMarketingTemplate(wsID, modeFromCtx(r.Context()), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if t.MetaStatus == marketing.TemplateApproved {
		writeErr(w, http.StatusBadRequest, errors.New("this template is already approved"))
		return
	}
	_, token, wabaID, connected := conn.MarketingCreds(wsID, modeFromCtx(r.Context()))
	if !connected || wabaID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("connect your WhatsApp Business Account ID before submitting templates"))
		return
	}
	// Media headers need a Meta "handle" (uploaded sample) in the create example.
	headerHandle := ""
	if t.HeaderFormat == marketing.HeaderImage || t.HeaderFormat == marketing.HeaderVideo || t.HeaderFormat == marketing.HeaderDocument {
		headerHandle, err = client.UploadResumableFromURL(r.Context(), token, t.HeaderMediaURL)
		if err != nil {
			writeErr(w, http.StatusBadGateway, err)
			return
		}
	}
	res, err := client.CreateTemplate(r.Context(), token, wabaID, toMetaTemplate(t, headerHandle))
	if err != nil {
		if text, ok := metaRejection(err); ok {
			writeErr(w, http.StatusUnprocessableEntity, text)
			return
		}
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	if err := ms.SetMarketingTemplateMeta(wsID, t.ID, t.Name, mapMetaStatus(res.Status), ""); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	out, _ := ms.GetMarketingTemplate(wsID, modeFromCtx(r.Context()), t.ID)
	writeJSON(w, http.StatusOK, out)
}

// syncTemplates pulls template statuses from Meta and updates our pending rows
// (pending → approved/rejected), so the owner sees review outcomes.
func (s *Server) syncTemplates(w http.ResponseWriter, r *http.Request) {
	ms, ok := s.marketingStore()
	conn, ok2 := s.marketingConn()
	wsID := workspaceFromCtx(r.Context())
	if !ok || !ok2 || wsID == "" {
		writeErr(w, http.StatusServiceUnavailable, errorString("marketing requires Postgres — set DATABASE_URL"))
		return
	}
	client := s.waClient()
	if client == nil {
		writeErr(w, http.StatusServiceUnavailable, errorString("WhatsApp is not configured on the server"))
		return
	}
	_, token, wabaID, connected := conn.MarketingCreds(wsID, modeFromCtx(r.Context()))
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
	templates, err := ms.ListMarketingTemplates(wsID, modeFromCtx(r.Context()))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	for _, t := range templates {
		key := t.MetaName()
		info, found := byName[key]
		if !found {
			continue
		}
		reason := ""
		if !strings.EqualFold(info.RejectedReason, "NONE") {
			reason = info.RejectedReason
		}
		_ = ms.SetMarketingTemplateMeta(wsID, t.ID, key, mapMetaStatus(info.Status), reason)
		_ = ms.SetMarketingTemplateFacts(wsID, t.ID, info.Category, info.BodyText())
	}
	refreshed, _ := ms.ListMarketingTemplates(wsID, modeFromCtx(r.Context()))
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

// toMetaTemplate maps our Template into Meta's create-template request. headerHandle
// is the uploaded sample handle for a media header (empty for text/none). Button
// types are grouped/upper-cased; examples carry the required sample values.
func toMetaTemplate(t marketing.Template, headerHandle string) whatsapp.CreateTemplateRequest {
	var comps []whatsapp.TemplateComponent

	// Header.
	switch t.HeaderFormat {
	case marketing.HeaderText:
		h := whatsapp.TemplateComponent{Type: "HEADER", Format: "TEXT", Text: t.Header}
		if marketing.TemplateVariableCount(t.Header) == 1 && t.HeaderSample != "" {
			h.Example = &whatsapp.TemplateExample{HeaderText: []string{t.HeaderSample}}
		}
		comps = append(comps, h)
	case marketing.HeaderImage, marketing.HeaderVideo, marketing.HeaderDocument:
		h := whatsapp.TemplateComponent{Type: "HEADER", Format: strings.ToUpper(t.HeaderFormat)}
		if headerHandle != "" {
			h.Example = &whatsapp.TemplateExample{HeaderHandle: []string{headerHandle}}
		}
		comps = append(comps, h)
	}

	// Body.
	bodyComp := whatsapp.TemplateComponent{Type: "BODY", Text: t.Body}
	if len(t.VariableSamples) > 0 {
		bodyComp.Example = &whatsapp.TemplateExample{BodyText: [][]string{t.VariableSamples}}
	}
	comps = append(comps, bodyComp)

	// Footer.
	if strings.TrimSpace(t.Footer) != "" {
		comps = append(comps, whatsapp.TemplateComponent{Type: "FOOTER", Text: t.Footer})
	}

	// Buttons — grouped CTA-then-quick-reply (Meta requires same-type grouping).
	if len(t.Buttons) > 0 {
		var cta, quick []whatsapp.TemplateButton
		for _, b := range t.Buttons {
			switch b.Type {
			case marketing.ButtonQuickReply:
				quick = append(quick, whatsapp.TemplateButton{Type: "QUICK_REPLY", Text: b.Text})
			case marketing.ButtonURL:
				wb := whatsapp.TemplateButton{Type: "URL", Text: b.Text, URL: b.URL}
				if marketing.TemplateVariableCount(b.URL) == 1 && b.URLExample != "" {
					wb.Example = []string{b.URLExample}
				}
				cta = append(cta, wb)
			case marketing.ButtonPhone:
				cta = append(cta, whatsapp.TemplateButton{Type: "PHONE_NUMBER", Text: b.Text, PhoneNumber: b.PhoneNumber})
			case marketing.ButtonCopyCode:
				cta = append(cta, whatsapp.TemplateButton{Type: "COPY_CODE", Example: []string{b.Code}})
			}
		}
		comps = append(comps, whatsapp.TemplateComponent{Type: "BUTTONS", Buttons: append(cta, quick...)})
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

// ── Campaigns ────────────────────────────────────────────────────────────────

// campaignTemplateReady gates a broadcast on its wired template still being approved
// and every template variable (header, body, link) having a binding. A template can be
// rejected or removed on Meta's side after the campaign was created; sending against a
// non-approved one would burn a per-recipient Meta rejection on every contact. A
// campaign created before header and link bindings existed has none, and is refused
// rather than sent with the template's sample values. A template-less campaign is
// exempt. Returns the loaded template, and false (with a 400 written) when the send
// must not proceed.
func (s *Server) campaignTemplateReady(w http.ResponseWriter, wsID string, camp marketing.Campaign) (marketing.Template, bool) {
	if camp.TemplateID == "" {
		return marketing.Template{}, true
	}
	ms, ok := s.marketingStore()
	if !ok {
		return marketing.Template{}, true
	}
	tpl, err := ms.GetMarketingTemplate(wsID, camp.Vertical, camp.TemplateID)
	if reason := campaignRefusal(tpl, err, camp); reason != "" {
		writeErr(w, http.StatusBadRequest, errors.New(reason))
		return marketing.Template{}, false
	}
	return tpl, true
}

// errCampaignNotFound is every {id} campaign route's 404: a missing, foreign or
// malformed id, never the store's own error text (a non-uuid id is a raw
// Postgres error).
const errCampaignNotFound = errorString("campaign not found")

func (s *Server) listCampaigns(w http.ResponseWriter, r *http.Request) {
	cs, ok := s.marketingCampaignStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeJSON(w, http.StatusOK, []marketing.Campaign{})
		return
	}
	camps, err := cs.ListMarketingCampaigns(wsID, modeFromCtx(r.Context()))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if camps == nil {
		camps = []marketing.Campaign{}
	}
	writeJSON(w, http.StatusOK, camps)
}

func (s *Server) getCampaign(w http.ResponseWriter, r *http.Request) {
	cs, ok := s.marketingCampaignStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeErr(w, http.StatusServiceUnavailable, errorString("marketing requires Postgres — set DATABASE_URL"))
		return
	}
	camp, err := cs.GetMarketingCampaign(wsID, modeFromCtx(r.Context()), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, errCampaignNotFound)
		return
	}
	sends, _ := cs.ListCampaignSends(wsID, camp.ID)
	if sends == nil {
		sends = []marketing.CampaignSend{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"campaign": camp, "sends": sends})
}

// attributionSince is the UTC instant reply attribution went live (migration
// 0029): inbound replies before it were never campaign-stamped, so a campaign
// created before this date under-counts its earliest replies. The analytics
// response surfaces that as replies_tracked_from; a campaign created after it is
// fully tracked and returns null.
var attributionSince = time.Date(2026, time.July, 18, 0, 0, 0, 0, time.UTC)

// campaignAnalyticsResp — the original fields are FROZEN (the frontend is built
// against them). freeform_delivered + savings_paise are ADDITIVE (Smart Send).
type campaignAnalyticsResp struct {
	Total              int     `json:"total"`
	Sent               int     `json:"sent"`
	Delivered          int     `json:"delivered"`
	Read               int     `json:"read"`
	Failed             int     `json:"failed"`
	Replied            int     `json:"replied"`
	Leads              int     `json:"leads"`
	RepliesTrackedFrom *string `json:"replies_tracked_from"`
	FreeformDelivered  int     `json:"freeform_delivered"` // Smart Send messages actually received
	SavingsPaise       int     `json:"savings_paise"`      // freeform_delivered × the message rate
	// Skipped is the recipients refused before Meta was called (omitted when 0);
	// Failed does not include them.
	Skipped int `json:"skipped,omitempty"`
}

// campaignAnalytics returns one campaign's funnel (straight off its counter
// columns — never re-derived) plus the live replied/leads attribution counts.
func (s *Server) campaignAnalytics(w http.ResponseWriter, r *http.Request) {
	cs, ok := s.marketingCampaignStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeErr(w, http.StatusServiceUnavailable, errorString("marketing requires Postgres — set DATABASE_URL"))
		return
	}
	camp, err := cs.GetMarketingCampaign(wsID, modeFromCtx(r.Context()), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, errCampaignNotFound)
		return
	}
	replied, leads, err := cs.CampaignAttributionCounts(camp.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	resp := campaignAnalyticsResp{
		Total:     camp.TotalCount,
		Sent:      camp.SentCount,
		Delivered: camp.DeliveredCount,
		Read:      camp.ReadCount,
		Failed:    camp.FailedCount,
		Skipped:   camp.SkippedCount,
		Replied:   replied,
		Leads:     leads,
	}
	// Smart Send savings — confirmed free-form messages × the message rate.
	if freeform, ferr := cs.CampaignFreeformDelivered(camp.ID); ferr == nil {
		resp.FreeformDelivered = freeform
		resp.SavingsPaise = freeform * s.marketingRate()
	}
	// null = fully tracked (created after attribution shipped). An unparseable
	// created_at conservatively claims partial tracking.
	if created, perr := time.Parse(time.RFC3339, camp.CreatedAt); perr != nil || !created.After(attributionSince) {
		tf := attributionSince.Format(time.RFC3339)
		resp.RepliesTrackedFrom = &tf
	}
	writeJSON(w, http.StatusOK, resp)
}

// campaignSendPreviewResp estimates a campaign's Smart Send outcome before launch:
// the opted-in audience size, how many are currently in the free-form window, whether
// the template can be mirrored at all, and the resulting estimated savings.
//
// The embedded detail is set only for ?examples=1, so the response without it
// stays byte-identical (mode golden mkt_send_preview).
type campaignSendPreviewResp struct {
	Count            int  `json:"count"`
	InWindow         int  `json:"in_window"`
	FreeformEligible bool `json:"freeform_eligible"`
	EstSavingsPaise  int  `json:"est_savings_paise"`
	RatePaise        int  `json:"rate_paise"`
	*sendPreviewDetail
}

// campaignSendPreview returns the pre-send Smart Send estimate for one campaign
// (workspace-scoped, same gate as getCampaign). in_window/est_savings are 0 when the
// template can't be mirrored free-form; rate_paise is always the configured rate.
// With ?examples=1 it adds sendPreviewDetail: example messages and how many
// recipients the send would reach or refuse.
func (s *Server) campaignSendPreview(w http.ResponseWriter, r *http.Request) {
	cs, ok := s.marketingCampaignStore()
	ms, ok2 := s.marketingStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || !ok2 || wsID == "" {
		writeErr(w, http.StatusServiceUnavailable, errorString("marketing requires Postgres — set DATABASE_URL"))
		return
	}
	camp, err := cs.GetMarketingCampaign(wsID, modeFromCtx(r.Context()), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, errCampaignNotFound)
		return
	}
	audience, err := cs.ListOptedInContacts(wsID, camp.Vertical, camp.Audience)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	// A deleted/missing template must not preview as freeform-eligible (a zero-value
	// Template would report eligible=true and over-state savings). Degrade honestly to
	// "no savings" rather than 500 the preview.
	tpl, terr := ms.GetMarketingTemplate(wsID, camp.Vertical, camp.TemplateID)
	rate := s.marketingRate()
	eligible := terr == nil && tpl.ID != "" && marketing.FreeformEligible(tpl)
	resp := campaignSendPreviewResp{Count: len(audience), FreeformEligible: eligible, RatePaise: rate}
	if r.URL.Query().Get("examples") == "1" {
		resp.sendPreviewDetail = buildSendPreviewDetail(r.Context(), cs, wsID, camp, tpl, terr, audience)
	}
	if resp.FreeformEligible {
		if ws, wok := cs.(marketing.WindowStore); wok {
			if conn, cok := s.marketingConn(); cok {
				if phoneNumberID, _, _, connected := conn.MarketingCreds(wsID, camp.Vertical); connected {
					phones := make([]string, 0, len(audience))
					for _, c := range audience {
						phones = append(phones, c.Phone)
					}
					if inW, werr := ws.InWindowPhones(wsID, phoneNumberID, phones); werr == nil {
						resp.InWindow = len(inW)
						resp.EstSavingsPaise = resp.InWindow * rate
					}
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) previewAudience(w http.ResponseWriter, r *http.Request) {
	cs, ok := s.marketingCampaignStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || wsID == "" {
		writeJSON(w, http.StatusOK, map[string]int{"count": 0})
		return
	}
	var body struct {
		Tags    []string `json:"tags"`
		Segment string   `json:"segment"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	if body.Segment != "" && !marketing.ValidSegment(body.Segment) {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("unknown audience segment %q", body.Segment))
		return
	}
	contacts, err := cs.ListOptedInContacts(wsID, modeFromCtx(r.Context()), marketing.AudienceFilter{Tags: body.Tags, Segment: body.Segment})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"count": len(contacts)})
}

type campaignReq struct {
	Name       string   `json:"name"`
	TemplateID string   `json:"template_id"`
	Tags       []string `json:"tags"`
	Segment    string   `json:"segment"` // a dynamic audience segment; wins over tags
	// One binding per variable, in order: body {{1}}..{{n}}, the text header's
	// {{1}}, the dynamic link button's {{1}}.
	Variables       []marketing.VariableBinding `json:"variables"`
	HeaderVariables []marketing.VariableBinding `json:"header_variables"`
	URLVariables    []marketing.VariableBinding `json:"url_variables"`
}

// createCampaign drafts a campaign against an APPROVED template. Every template
// variable (header, body, link) must have a usable binding.
func (s *Server) createCampaign(w http.ResponseWriter, r *http.Request) {
	cs, ok := s.marketingCampaignStore()
	ms, ok2 := s.marketingStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || !ok2 || wsID == "" {
		writeErr(w, http.StatusServiceUnavailable, errorString("marketing requires Postgres — set DATABASE_URL"))
		return
	}
	var body campaignReq
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	tpl, err := ms.GetMarketingTemplate(wsID, modeFromCtx(r.Context()), body.TemplateID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("pick a template"))
		return
	}
	if tpl.MetaStatus != marketing.TemplateApproved {
		writeErr(w, http.StatusBadRequest, errors.New("the template must be approved before you can send it"))
		return
	}
	bindings := marketing.CampaignBindings{Header: body.HeaderVariables, Body: body.Variables, URL: body.URLVariables}
	if err := marketing.CheckCampaignBindings(tpl, bindings); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if body.Segment != "" && !marketing.ValidSegment(body.Segment) {
		writeErr(w, http.StatusBadRequest, errors.New("unknown audience segment"))
		return
	}
	metaName := tpl.MetaName()
	saved, err := cs.CreateMarketingCampaign(wsID, modeFromCtx(r.Context()), marketing.Campaign{
		Name:         strings.TrimSpace(body.Name),
		TemplateID:   tpl.ID,
		TemplateName: metaName,
		Language:     tpl.Language,
		Variables:    bindings.Packed(),
		Audience:     marketing.AudienceFilter{Tags: body.Tags, Segment: body.Segment},
		Status:       marketing.CampaignDraft,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

// sendCampaign starts a broadcast. This is the paid go-live action, so it's gated
// on the WhatsApp entitlement. It resolves the opted-in audience, marks the
// campaign 'sending', and launches the throttled background worker, returning 202.
func (s *Server) sendCampaign(w http.ResponseWriter, r *http.Request) {
	cs, ok := s.marketingCampaignStore()
	conn, ok2 := s.marketingConn()
	wsID := workspaceFromCtx(r.Context())
	if !ok || !ok2 || wsID == "" {
		writeErr(w, http.StatusServiceUnavailable, errorString("marketing requires Postgres — set DATABASE_URL"))
		return
	}
	// Entitlement gate — sending real messages is the paid action (rides WhatsApp).
	if !s.requireEntitlement(w, wsID, products.WhatsApp) {
		return
	}
	client := s.waClient()
	if client == nil {
		writeErr(w, http.StatusServiceUnavailable, errorString("WhatsApp is not configured on the server"))
		return
	}
	camp, err := cs.GetMarketingCampaign(wsID, modeFromCtx(r.Context()), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, errCampaignNotFound)
		return
	}
	tpl, ready := s.campaignTemplateReady(w, wsID, camp)
	if !ready {
		return
	}
	phoneNumberID, token, _, connected := conn.MarketingCreds(wsID, camp.Vertical) // the campaign's own mode's number
	if !connected {
		writeErr(w, http.StatusBadRequest, errors.New("connect a WhatsApp number first"))
		return
	}
	audience, err := cs.ListOptedInContacts(wsID, camp.Vertical, camp.Audience)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if len(audience) == 0 {
		writeErr(w, http.StatusBadRequest, errors.New("no opted-in contacts match this audience"))
		return
	}
	if s.writeBroadcastAllowanceErr(w, wsID, campaignWillSend(tpl, camp, audience, nil)) {
		return
	}
	// Claim the campaign for sending atomically. A fresh send is valid only from
	// 'draft' — a partial/failed run must go through Resume (never re-blast contacts a
	// prior run already reached), and an in-flight/completed one is rejected. The
	// conditional UPDATE also closes the double-send race: only one caller wins the row.
	claimed, err := cs.TryMarkCampaignSending(wsID, camp.ID, []string{marketing.CampaignDraft}, len(audience))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if !claimed {
		writeErr(w, http.StatusConflict, errors.New("this campaign is already sending or has been sent — use Resume to continue a stopped one"))
		return
	}
	s.goBackground("broadcast send", func() { s.runCampaign(wsID, phoneNumberID, token, camp, audience, nil) })
	writeJSON(w, http.StatusAccepted, map[string]any{"status": marketing.CampaignSending, "total": len(audience)})
}

// resumeCampaign restarts a broadcast that stopped mid-send — a 'partial' run (a
// server restart orphaned its worker) or a 'failed' one. It re-resolves the audience,
// skips recipients a prior run already reached (sent/delivered/read), and re-attempts
// the rest via the shared worker. Same paid entitlement gate as send. Idempotent: a
// resume with nothing left to send is a clean no-op that finishes 'done'.
func (s *Server) resumeCampaign(w http.ResponseWriter, r *http.Request) {
	cs, ok := s.marketingCampaignStore()
	conn, ok2 := s.marketingConn()
	wsID := workspaceFromCtx(r.Context())
	if !ok || !ok2 || wsID == "" {
		writeErr(w, http.StatusServiceUnavailable, errorString("marketing requires Postgres — set DATABASE_URL"))
		return
	}
	// Entitlement gate — same paid action as an initial send (rides WhatsApp).
	if !s.requireEntitlement(w, wsID, products.WhatsApp) {
		return
	}
	client := s.waClient()
	if client == nil {
		writeErr(w, http.StatusServiceUnavailable, errorString("WhatsApp is not configured on the server"))
		return
	}
	camp, err := cs.GetMarketingCampaign(wsID, modeFromCtx(r.Context()), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, errCampaignNotFound)
		return
	}
	tpl, ready := s.campaignTemplateReady(w, wsID, camp)
	if !ready {
		return
	}
	phoneNumberID, token, _, connected := conn.MarketingCreds(wsID, camp.Vertical) // the campaign's own mode's number
	if !connected {
		writeErr(w, http.StatusBadRequest, errors.New("connect a WhatsApp number first"))
		return
	}
	audience, err := cs.ListOptedInContacts(wsID, camp.Vertical, camp.Audience)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if len(audience) == 0 {
		writeErr(w, http.StatusBadRequest, errors.New("no opted-in contacts match this audience"))
		return
	}
	// Skip everyone a prior run already reached; re-attempt phones with no row or a
	// failed/queued row, and re-resolve skipped ones (their contact may be fixed).
	sends, err := cs.ListCampaignSends(wsID, camp.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	skip := marketing.DonePhones(sends)
	reached := 0
	keep := make([]string, 0, len(audience))
	for _, c := range audience {
		keep = append(keep, c.Phone)
		if skip[c.Phone] {
			reached++
		}
	}
	remaining := campaignWillSend(tpl, camp, audience, skip)
	if s.writeBroadcastAllowanceErr(w, wsID, remaining) {
		return
	}
	// Claim the campaign for resume atomically — valid only from a stopped state
	// (partial/failed). The conditional UPDATE closes the resume-vs-resume and
	// resume-vs-send race (only one caller wins the row) and re-syncs total_count to
	// the current audience. Launch the worker only once we've won the claim.
	claimed, err := cs.TryMarkCampaignSending(wsID, camp.ID, []string{marketing.CampaignPartial, marketing.CampaignFailed}, len(audience))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if !claimed {
		writeErr(w, http.StatusConflict, errors.New("this campaign can't be resumed — it hasn't started, is already sending, or has been sent"))
		return
	}
	// A contact who left the audience since the last run is no longer skipped.
	// Best-effort: the claim has already moved the campaign to sending.
	if err := cs.DropStaleCampaignSkips(wsID, camp.ID, keep); err != nil {
		s.log.Warn("campaign resume: stale skips not dropped", "campaign", camp.ID, "error", err)
	}
	s.goBackground("broadcast resume", func() { s.runCampaign(wsID, phoneNumberID, token, camp, audience, skip) })
	writeJSON(w, http.StatusAccepted, map[string]any{
		"status":    marketing.CampaignSending,
		"total":     len(audience),
		"remaining": remaining, // recipients this run will send to (the allowance it needs)
		"skipped":   reached,   // already reached by an earlier run
	})
}

// campaignWillSend counts the audience members not in done whom the send's
// resolver would fill (the send preview's will_send): the allowance a send or
// resume needs, as a skipped recipient is never sent or metered.
func campaignWillSend(tpl marketing.Template, camp marketing.Campaign, audience []marketing.Contact, done map[string]bool) int {
	left := make([]marketing.Contact, 0, len(audience))
	for _, c := range audience {
		if !done[c.Phone] {
			left = append(left, c)
		}
	}
	willSend, _, _, _ := campaignSendForecast(marketing.NewCampaignFill(tpl, marketing.SplitBindings(camp.Variables)), left)
	return willSend
}

// campaignSender is the subset of the WhatsApp client the broadcast worker needs —
// narrowed so the worker is unit-testable with a fake. *whatsapp.Client satisfies it.
// SendTemplate sends the paid approved template; SendAs sends a free-form message
// (the Smart Send in-window mirror).
type campaignSender interface {
	SendTemplate(ctx context.Context, token, phoneNumberID, to string, m whatsapp.TemplateMessage) (string, error)
	SendAs(ctx context.Context, token, phoneNumberID, to string, msg outbound.Message) (string, error)
}

// runCampaign is the detached send worker: for each opted-in contact not already
// reached (skip) it records a send, fills the template variables, sends the approved
// template (throttled), and records the per-recipient outcome. Delivery/read updates
// arrive later via the status webhook. skip is nil for a fresh send and the
// already-reached phones for a resume. Marks the campaign 'done' when the audience is
// exhausted. Uses a fresh context (the request's is cancelled on return).
//
// Smart Send: when the template's shape can be mirrored free-form (FreeformEligible)
// and the store exposes the window capability, we fetch the in-window recipients ONCE
// (fresh, even on resume) and reach them with a zero-fee free-form mirror; everyone
// else gets the paid template. An ineligible template disables mirroring entirely, so
// a normal campaign behaves exactly as before.
func (s *Server) runCampaign(wsID, phoneNumberID, token string, camp marketing.Campaign, audience []marketing.Contact, skip map[string]bool) {
	cs, ok := s.marketingCampaignStore()
	ms, ok2 := s.marketingStore()
	client := s.waClient()
	if !ok || !ok2 || client == nil {
		return
	}
	// Load the template for its header media + copy code (same for everyone); its
	// variables are filled per recipient.
	tpl, _ := ms.GetMarketingTemplate(wsID, camp.Vertical, camp.TemplateID)
	base := buildBaseTemplateMessage(camp.TemplateName, camp.Language, tpl)

	eligible := marketing.FreeformEligible(tpl)
	var inWindow map[string]bool
	if eligible {
		if ws, wok := cs.(marketing.WindowStore); wok {
			phones := make([]string, 0, len(audience))
			for _, c := range audience {
				phones = append(phones, c.Phone)
			}
			if m, err := ws.InWindowPhones(wsID, phoneNumberID, phones); err == nil {
				inWindow = m
			} else {
				s.log.Warn("campaign window check failed — sending all as template", "campaign", camp.ID, "error", err)
			}
		}
	}

	stopped := sendCampaignBatch(cs, client, base, tpl, wsID, phoneNumberID, token, camp, audience, skip, eligible, inWindow, campaignSendInterval, serverCampaignMeter{s, wsID})
	if stopped != nil {
		// Out of messages (or the plan lapsed) mid-run: leave it resumable — Resume
		// re-sends only to contacts not yet reached, once a pack is added.
		_ = cs.SetMarketingCampaignStatus(wsID, camp.ID, marketing.CampaignPartial)
		s.log.Warn("marketing campaign stopped by whatsapp plan gate", "campaign", camp.ID, "reason", stopped.Error())
		return
	}
	_ = cs.SetMarketingCampaignStatus(wsID, camp.ID, marketing.CampaignDone)
	s.log.Info("marketing campaign finished", "campaign", camp.ID, "recipients", len(audience), "in_window", len(inWindow))
}

// sendCampaignBatch is the throttled per-recipient send loop shared by the initial
// send and resume. It skips any phone already reached (in skip), records each
// recipient's outcome + the transport used, and returns when the audience is
// exhausted. Kept free of *Server so it's unit-testable with a fake sender + store.
//
// When eligible && inWindow[phone], it builds a free-form mirror of the template and,
// if it Validates, sends it via SendAs (transport=freeform). On ANY send error it
// retries ONCE with the paid template in the same run and records that outcome under
// transport=template. Every other recipient takes the plain template path.
func sendCampaignBatch(cs marketing.CampaignStore, sender campaignSender, base whatsapp.TemplateMessage,
	tpl marketing.Template, wsID, phoneNumberID, token string, camp marketing.Campaign, audience []marketing.Contact,
	skip map[string]bool, eligible bool, inWindow map[string]bool, interval time.Duration, meter campaignMeter) error {
	ctx := context.Background()
	optOuts, _ := cs.(modeOptOutReader)
	fill := marketing.NewCampaignFill(tpl, marketing.SplitBindings(camp.Variables))
	for _, c := range audience {
		if skip[c.Phone] {
			continue
		}
		// The audience was resolved when the send started; a STOP since then (the
		// send can run for minutes) is honoured per recipient. A failed lookup
		// skips the recipient (fail closed); Resume retries them later.
		if optOuts != nil {
			if out, err := optOuts.OptedOutOfMode(ctx, wsID, camp.Vertical, c.Phone); err != nil || out {
				continue
			}
		}
		// A recipient the campaign cannot fill is skipped before the allowance
		// check: nothing goes to Meta, so nothing is metered. The store keeps one
		// skipped row per phone (the newest reason).
		params, perr := fill.Resolve(c)
		if perr != nil {
			if snd, err := cs.CreateCampaignSend(marketing.CampaignSend{
				CampaignID: camp.ID, WorkspaceID: wsID, ContactID: c.ID, Phone: c.Phone, Status: marketing.SendQueued,
			}); err == nil {
				_ = cs.SetCampaignSendResult(snd.ID, "", marketing.SendSkipped, perr.Error(), marketing.TransportTemplate)
			}
			continue
		}
		if meter != nil {
			if err := meter.allow(); err != nil {
				return err // stop before creating a row: Resume picks this contact up later
			}
		}
		snd, err := cs.CreateCampaignSend(marketing.CampaignSend{
			CampaignID: camp.ID, WorkspaceID: wsID, ContactID: c.ID, Phone: c.Phone, Status: marketing.SendQueued,
		})
		if err != nil {
			continue
		}
		msg := withRecipientParams(base, params)

		transport := marketing.TransportTemplate
		var wamid string
		var serr error
		if eligible && inWindow[c.Phone] {
			if mirror, ok := marketing.FreeformMirrorParams(tpl, params); ok && mirror.Validate() == nil {
				transport = marketing.TransportFreeform
				wamid, serr = sender.SendAs(ctx, token, phoneNumberID, c.Phone, mirror)
				if serr != nil {
					// Free-form failed — retry once with the paid template this run.
					transport = marketing.TransportTemplate
					wamid, serr = sender.SendTemplate(ctx, token, phoneNumberID, c.Phone, msg)
				}
			} else {
				wamid, serr = sender.SendTemplate(ctx, token, phoneNumberID, c.Phone, msg)
			}
		} else {
			wamid, serr = sender.SendTemplate(ctx, token, phoneNumberID, c.Phone, msg)
		}

		if serr != nil {
			_ = cs.SetCampaignSendResult(snd.ID, "", marketing.SendFailed, serr.Error(), transport)
		} else {
			_ = cs.SetCampaignSendResult(snd.ID, wamid, marketing.SendSent, "", transport)
			if meter != nil {
				meter.sent()
			}
		}
		time.Sleep(interval)
	}
	return nil
}

// modeOptOutReader is the per-recipient opt-out re-check of a campaign send
// (PostgresStore, through the campaign store).
type modeOptOutReader interface {
	OptedOutOfMode(ctx context.Context, wsID, vertical, phone string) (bool, error)
}

// campaignMeter enforces and counts the WhatsApp allowance per broadcast message.
// nil = unmetered (tests, file mode).
type campaignMeter interface {
	allow() error
	sent()
}

type serverCampaignMeter struct {
	s    *Server
	wsID string
}

func (m serverCampaignMeter) allow() error { return m.s.checkWhatsAppSend(m.wsID, 1) }
func (m serverCampaignMeter) sent()        { m.s.recordWhatsAppSends(m.wsID, 1) }

// writeBroadcastAllowanceErr refuses a broadcast up front when the workspace isn't
// live or doesn't have n messages left this month, with the numbers in the copy.
func (s *Server) writeBroadcastAllowanceErr(w http.ResponseWriter, wsID string, n int) bool {
	err := s.checkWhatsAppSend(wsID, n)
	if err == nil {
		return false
	}
	if errors.Is(err, bot.ErrMessageLimitReached) {
		left := 0
		if v, verr := s.usageViewFor(wsID); verr == nil {
			left = v.Remaining
		}
		writeJSON(w, http.StatusPaymentRequired, map[string]any{
			"error":     fmt.Sprintf("This broadcast needs %d messages but only %d are left this month. Add a message pack to send it.", n, left),
			"code":      "message_limit",
			"needed":    n,
			"remaining": left,
		})
		return true
	}
	return writeSendGateErr(w, err)
}

// buildBaseTemplateMessage builds a TemplateMessage with the header media, the
// copy code and the button positions from a template: the parts that are the
// same for every recipient. A header text or link value is per recipient
// (withRecipientParams), never the template's sample. Shared by campaign sends
// and order automations.
func buildBaseTemplateMessage(metaName, language string, tpl marketing.Template) whatsapp.TemplateMessage {
	m := whatsapp.TemplateMessage{Name: metaName, Language: language}
	switch tpl.HeaderFormat {
	case marketing.HeaderImage:
		m.HeaderImageURL = tpl.HeaderMediaURL
	case marketing.HeaderVideo:
		m.HeaderVideoURL = tpl.HeaderMediaURL
	case marketing.HeaderDocument:
		m.HeaderDocURL = tpl.HeaderMediaURL
	}
	for i, b := range tpl.Buttons {
		switch {
		case b.Type == marketing.ButtonCopyCode:
			m.CopyCode, m.CopyCodeIndex = b.Code, i
		case marketing.DynamicURLButton(b):
			m.URLButtonIndex = i
		}
	}
	return m
}

// withRecipientParams is base filled with one recipient's resolved values.
// CheckCampaignBindings allows at most one header and one link variable.
func withRecipientParams(base whatsapp.TemplateMessage, p marketing.TemplateParams) whatsapp.TemplateMessage {
	m := base
	m.BodyParams = p.Body
	if len(p.Header) > 0 {
		m.HeaderTextParam = p.Header[0]
	}
	if len(p.URL) > 0 {
		m.URLButtonParam = p.URL[0]
	}
	return m
}

// ── Automations (M3) ─────────────────────────────────────────────────────────

// automationView is an automation as the CRM lists it. NeedsNewTemplate: its
// template has a header or link variable, which an order update cannot fill, so
// it is skipped at send (sendOrderTemplate) until the owner picks another one.
type automationView struct {
	marketing.Automation
	NeedsNewTemplate bool `json:"needs_new_template,omitempty"`
}

// listAutomations returns one entry per event (AutomationEvents), merging any saved
// config so unconfigured events show as disabled defaults.
func (s *Server) listAutomations(w http.ResponseWriter, r *http.Request) {
	as, ok := s.marketingAutomationStore()
	ms, ok2 := s.marketingStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || !ok2 || wsID == "" {
		writeJSON(w, http.StatusOK, []automationView{})
		return
	}
	saved, err := as.ListMarketingAutomations(wsID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	byEvent := make(map[string]marketing.Automation, len(saved))
	for _, a := range saved {
		byEvent[a.Event] = a
	}
	out := make([]automationView, 0, len(marketing.AutomationEvents))
	for _, ev := range marketing.AutomationEvents {
		if a, found := byEvent[ev]; found {
			v := automationView{Automation: withDefaultBody(a)}
			if a.TemplateID != "" {
				tpl, terr := ms.GetMarketingTemplate(wsID, bot.VerticalNone, a.TemplateID)
				v.NeedsNewTemplate = terr == nil && marketing.HasHeaderOrLinkVariable(tpl)
			}
			out = append(out, v)
		} else {
			// Unconfigured lifecycle stages are ON by default with the seeded copy —
			// the editor reflects the message the customer actually receives today.
			out = append(out, automationView{Automation: marketing.Automation{
				WorkspaceID: wsID, Event: ev, Enabled: true,
				FreeformBody: marketing.DefaultAutomationBody(ev, "order"),
				Variables:    []marketing.VariableBinding{},
			}})
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// withDefaultBody fills a saved automation's empty free-form copy with the seeded
// default so the editor always shows editable text (an empty stored body means "use
// the default" at send time; the API surfaces what that default is).
func withDefaultBody(a marketing.Automation) marketing.Automation {
	if strings.TrimSpace(a.FreeformBody) == "" {
		a.FreeformBody = marketing.DefaultAutomationBody(a.Event, "order")
	}
	return a
}

// maxAutomationBody caps an owner's free-form lifecycle copy (well under WhatsApp's
// text limit; leaves room for token expansion).
const maxAutomationBody = 1024

type automationReq struct {
	Enabled      bool                        `json:"enabled"`
	FreeformBody string                      `json:"freeform_body"`
	TemplateID   string                      `json:"template_id"`
	Variables    []marketing.VariableBinding `json:"variables"`
}

// saveAutomation upserts one lifecycle event's automation: the owner's editable
// free-form copy (sent in the 24h window) plus an OPTIONAL approved template (sent out
// of window). A template, when attached, must be approved and its variable count must
// match the bindings; the free-form copy needs no template.
func (s *Server) saveAutomation(w http.ResponseWriter, r *http.Request) {
	as, ok := s.marketingAutomationStore()
	ms, ok2 := s.marketingStore()
	wsID := workspaceFromCtx(r.Context())
	if !ok || !ok2 || wsID == "" {
		writeErr(w, http.StatusServiceUnavailable, errorString("marketing requires Postgres — set DATABASE_URL"))
		return
	}
	event := chi.URLParam(r, "event")
	if !marketing.IsAutomationEvent(event) {
		writeErr(w, http.StatusBadRequest, errors.New("unknown automation event"))
		return
	}
	var body automationReq
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	body.FreeformBody = strings.TrimSpace(body.FreeformBody)
	if utf8.RuneCountInString(body.FreeformBody) > maxAutomationBody {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("message is too long (max %d characters)", maxAutomationBody))
		return
	}
	if body.TemplateID != "" {
		tpl, err := ms.GetMarketingTemplate(wsID, bot.VerticalNone, body.TemplateID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, errors.New("template not found"))
			return
		}
		if tpl.MetaStatus != marketing.TemplateApproved {
			writeErr(w, http.StatusBadRequest, errors.New("the template must be approved first"))
			return
		}
		if marketing.HasHeaderOrLinkVariable(tpl) {
			writeErr(w, http.StatusBadRequest, errors.New("order updates fill only the blanks in the message: pick a template with no blank in the heading at the top or in the link in the button"))
			return
		}
		if need := marketing.TemplateVariableCount(tpl.Body); len(body.Variables) != need {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("this template needs %d variable value(s)", need))
			return
		}
	}
	if err := as.SaveMarketingAutomation(wsID, marketing.Automation{
		Event: event, Enabled: body.Enabled, FreeformBody: body.FreeformBody,
		TemplateID: body.TemplateID, Variables: body.Variables,
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	a, _ := as.GetMarketingAutomation(wsID, event)
	writeJSON(w, http.StatusOK, withDefaultBody(a))
}
