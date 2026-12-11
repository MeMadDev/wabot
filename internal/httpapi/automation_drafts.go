package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/whatsapp"
)

// Order-updates draft library + one-tap template submission. Owners pick a curated
// draft per lifecycle stage, optionally edit it, and submit it to Meta for approval.
// Everything here is deterministic — zero LLM. The Meta submission reuses the existing
// template-management plumbing (toMetaTemplate / CreateTemplate / SetMarketingTemplateMeta).

// errDraftStore marks a local persistence failure in the draft submit sequence (distinct
// from a Meta rejection), so the handler maps it to a 500 rather than a Meta-shaped status.
var errDraftStore = errors.New("save draft template")

// listAutomationDrafts returns the curated draft library keyed by lifecycle event. The
// library is static (same for every workspace); it's served under the authed group.
func (s *Server) listAutomationDrafts(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, marketing.LifecycleDrafts())
}

// draftTemplateReq is the body for creating an order-update template from a (possibly
// edited) draft. Name is optional — blank derives a default from the event + draft.
type draftTemplateReq struct {
	Name    string `json:"name"`
	Body    string `json:"body"`
	DraftID string `json:"draft_id"`
}

// draftTemplateCreator is the Meta create-template seam, so the create→submit→link
// sequence is unit-testable without a live client. *whatsapp.Client satisfies it via
// CreateTemplate — the SAME Graph plumbing the submit path uses.
type draftTemplateCreator interface {
	CreateTemplate(ctx context.Context, token, wabaID string, req whatsapp.CreateTemplateRequest) (whatsapp.CreateTemplateResult, error)
}

// createAutomationTemplate converts a lifecycle draft's {token} body to a UTILITY
// template, submits it to Meta for approval, and links it to the event's automation.
// Requires a connected WABA (else a clear 400). Preserves the owner's Enabled + free-form
// copy on the automation. Zero LLM.
func (s *Server) createAutomationTemplate(w http.ResponseWriter, r *http.Request) {
	ms, ok := s.marketingStore()
	as, ok2 := s.marketingAutomationStore()
	conn, ok3 := s.marketingConn()
	wsID := workspaceFromCtx(r.Context())
	if !ok || !ok2 || !ok3 || wsID == "" {
		writeErr(w, http.StatusServiceUnavailable, errorString("marketing requires Postgres — set DATABASE_URL"))
		return
	}
	event := chi.URLParam(r, "event")
	if !marketing.IsAutomationEvent(event) {
		writeErr(w, http.StatusBadRequest, errors.New("unknown automation event"))
		return
	}
	var body draftTemplateReq
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}

	name := strings.TrimSpace(body.Name)
	if name == "" {
		label := ""
		if d, found := marketing.FindLifecycleDraft(event, body.DraftID); found {
			label = d.Label
		}
		name = marketing.DefaultDraftTemplateName(event, label, randTemplateSuffix())
	}

	tpl, bindings, err := marketing.ConvertBody(name, body.Body, s.storeNameFor(wsID))
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}

	// A submit needs a connected WABA — surface a human-readable prompt, not a raw error.
	_, token, wabaID, connected := conn.MarketingCreds(wsID, bot.VerticalNone)
	if !connected || wabaID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("Connect your WhatsApp Business Account before submitting a template for approval."))
		return
	}
	client := s.waClient()
	if client == nil {
		writeErr(w, http.StatusServiceUnavailable, errorString("WhatsApp is not configured on the server"))
		return
	}

	auto, saved, err := submitAndLinkDraftTemplate(r.Context(), ms, as, wsID, event, tpl, bindings, token, wabaID, client)
	if err != nil {
		status, uerr := draftSubmitError(err)
		writeErr(w, status, uerr)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"automation": withDefaultBody(auto), "template": saved})
}

// draftSubmitError maps a create→submit failure to a status + user-facing error. A local
// persistence failure (errDraftStore) is our fault → 500. Otherwise it's Meta's create
// call: a duplicate name is the owner's to fix (400, friendly), a Meta refusal is a 422
// carrying Meta's own explanation (metaRejection), anything else a generic 502.
func draftSubmitError(err error) (int, error) {
	if errors.Is(err, errDraftStore) {
		return http.StatusInternalServerError, errorString(msgDraftSaveFailed)
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "already exists") || strings.Contains(msg, "duplicate") {
		return http.StatusBadRequest, errors.New("A template with this name already exists — edit the name and try again.")
	}
	if text, ok := metaRejection(err); ok {
		return http.StatusUnprocessableEntity, text
	}
	return http.StatusBadGateway, err
}

// Owner copy for a template Meta refused (a Graph 4xx), and for our own save failing.
const (
	msgDraftSaveFailed    = "Couldn't save — please try again."
	msgMetaRejectedPrefix = "WhatsApp didn't accept this template: "
	msgMetaRejected       = "WhatsApp didn't accept this template. Check its wording and variables, then try again."
	metaReasonRunes       = 300
)

// metaRejection is the owner-facing 422 text when Meta itself refused the
// request (a whatsapp.APIError with a 4xx): Meta's own explanation when it
// sent one, a fixed line otherwise. ok is false for anything else (transport
// failure, Meta outage), which stays a generic 502.
func metaRejection(err error) (errorString, bool) {
	var apiErr *whatsapp.APIError
	if !errors.As(err, &apiErr) || !apiErr.Refused() {
		return "", false
	}
	reason := []rune(strings.Join(strings.Fields(apiErr.OwnerText()), " "))
	if len(reason) == 0 {
		return msgMetaRejected, true
	}
	if len(reason) > metaReasonRunes {
		reason = append(reason[:metaReasonRunes-1], '…')
	}
	return errorString(msgMetaRejectedPrefix + string(reason)), true
}

// submitAndLinkDraftTemplate is the testable core: persist the draft template, submit it
// to Meta (pending), and attach it to the event's automation while PRESERVING the owner's
// Enabled + free-form copy. Best-effort sequence (not transactional), so it guards its own
// edges: a fresh insert is rolled back on any post-insert failure (no orphan Draft row is
// left to collide with a same-name retry), and a retry / edit-resubmit reuses the event's
// currently-linked DRAFT or REJECTED row in place rather than minting a colliding one. A
// PENDING or APPROVED linked template is never touched (replace-while-approved is a
// separate, deferred flow). An event with no saved automation row is kept ON (its
// default-on state) rather than saved OFF. The Meta create rides draftTemplateCreator.
func submitAndLinkDraftTemplate(ctx context.Context, ms marketing.Store, as marketing.AutomationStore,
	wsID, event string, tpl marketing.Template, bindings []marketing.VariableBinding, token, wabaID string, creator draftTemplateCreator) (marketing.Automation, marketing.Template, error) {
	auto, err := as.GetMarketingAutomation(wsID, event)
	if err != nil {
		return marketing.Automation{}, marketing.Template{}, fmt.Errorf("%w: %v", errDraftStore, err)
	}
	// Reuse the linked row when it's still a draft or was rejected, so a retry / edit-
	// resubmit updates it in place instead of colliding on the unique (workspace, name).
	if auto.TemplateID != "" {
		if prev, perr := ms.GetMarketingTemplate(wsID, bot.VerticalNone, auto.TemplateID); perr == nil && reusableDraftTemplate(prev) {
			tpl.ID = prev.ID
		}
	}
	insertedNew := tpl.ID == ""

	saved, err := ms.SaveMarketingTemplate(wsID, bot.VerticalNone, tpl)
	if err != nil {
		return marketing.Automation{}, marketing.Template{}, fmt.Errorf("%w: %v", errDraftStore, err)
	}
	res, err := creator.CreateTemplate(ctx, token, wabaID, toMetaTemplate(saved, ""))
	if err != nil {
		rollbackDraftInsert(ms, wsID, bot.VerticalNone, saved.ID, insertedNew)
		return marketing.Automation{}, marketing.Template{}, err // raw Meta error
	}
	if err := ms.SetMarketingTemplateMeta(wsID, saved.ID, saved.Name, mapMetaStatus(res.Status), ""); err != nil {
		rollbackDraftInsert(ms, wsID, bot.VerticalNone, saved.ID, insertedNew)
		return marketing.Automation{}, marketing.Template{}, fmt.Errorf("%w: %v", errDraftStore, err)
	}

	auto.Event = event
	auto.TemplateID = saved.ID
	auto.Variables = bindings
	// An unsaved row is effectively ON by default (lifecycleEnabled keys off UpdatedAt);
	// saving it now sets UpdatedAt, so persist Enabled=true to avoid silently disabling it.
	if auto.UpdatedAt == "" {
		auto.Enabled = true
	}
	if err := as.SaveMarketingAutomation(wsID, auto); err != nil {
		return marketing.Automation{}, marketing.Template{}, fmt.Errorf("%w: %v", errDraftStore, err)
	}

	out, _ := ms.GetMarketingTemplate(wsID, bot.VerticalNone, saved.ID)
	linked, _ := as.GetMarketingAutomation(wsID, event)
	return linked, out, nil
}

// reusableDraftTemplate reports whether a linked template row can be updated in place on
// a resubmit — only when it's a local draft (never submitted) or was rejected. A pending
// or approved template is immutable on Meta's side, so it's never reused here.
func reusableDraftTemplate(t marketing.Template) bool {
	switch t.MetaStatus {
	case "", marketing.TemplateDraft, marketing.TemplateRejected:
		return true
	}
	return false
}

// rollbackDraftInsert deletes a just-inserted local template row after a post-insert
// failure, so no orphan Draft is left to collide with a same-name retry. It's a no-op when
// the row was an in-place reuse (not freshly inserted).
func rollbackDraftInsert(ms marketing.Store, wsID, vertical, id string, insertedNew bool) {
	if insertedNew && id != "" {
		_ = ms.DeleteMarketingTemplate(wsID, vertical, id)
	}
}

// randTemplateSuffix returns 4 lowercase-hex chars used to keep a derived template name
// unique across resubmits (Meta rejects duplicate names). Falls back to a fixed stub on a
// crypto/rand error rather than failing the request.
func randTemplateSuffix() string {
	var b [2]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "0000"
	}
	return hex.EncodeToString(b[:])
}
