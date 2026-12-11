package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/petshop"
	"github.com/memaddev/wabot/internal/whatsapp"
)

// The pet template pack on the workspace's own WhatsApp account (PET_API.md
// "Templates"). Pack rows live in marketing_templates (source 'pet_pack') — the
// same table, submit plumbing (toMetaTemplate → CreateTemplate) and status sync
// (ListTemplates) the owner's own templates use — so the scheduler's
// TemplateSender finds them by name once approved.

// petTemplateClient is the Meta seam (*whatsapp.Client).
type petTemplateClient interface {
	CreateTemplate(ctx context.Context, token, wabaID string, req whatsapp.CreateTemplateRequest) (whatsapp.CreateTemplateResult, error)
	ListTemplates(ctx context.Context, token, wabaID string, limit int) ([]whatsapp.TemplateInfo, error)
}

type petTemplateJSON struct {
	Key          string                     `json:"key"`
	Purpose      string                     `json:"purpose"`
	Variant      string                     `json:"variant"`
	Category     string                     `json:"category"`
	Body         string                     `json:"body"`
	Footer       string                     `json:"footer,omitempty"`
	Buttons      []marketing.TemplateButton `json:"buttons,omitempty"`
	Status       string                     `json:"status"` // not_available | not_submitted | pending | approved | rejected
	RejectReason string                     `json:"reject_reason,omitempty"`
	Error        string                     `json:"error,omitempty"` // submit only: why this one failed
}

const (
	petTemplateNotSubmitted = "not_submitted"
	// petTemplateNotAvailable: the template's purpose is not petshop.Submittable yet.
	petTemplateNotAvailable = petshop.FeatureNotAvailable
)

// Meta call budgets (per workspace, per process): the GET syncs review states at
// most once a minute; a template is (re)submitted at most once per 10 minutes —
// counted only when Meta answered (accepted or 4xx), so an unreachable Meta never
// blocks the retry.
const (
	petSyncEvery     = time.Minute
	petResubmitEvery = 10 * time.Minute
	petMetaListLimit = 200 // templates read per sync (one Meta page)
)

var (
	petSyncThrottle   = newRateLimiter(1, petSyncEvery)
	petSubmitThrottle = newRateLimiter(1, petResubmitEvery)
)

// Per-template submit outcomes shown to the owner (Meta's raw text is logged only).
const (
	petSubmitRefused     = "WhatsApp didn't accept this template — try again later"
	petSubmitUnreachable = "couldn't reach WhatsApp — please try again"
	petSubmitTooSoon     = "submitted recently — try again in a few minutes"
)

// petPackView joins the pack with the workspace's stored rows and folds the
// per-purpose feature readiness. A purpose that is not petshop.Submittable yet
// reads not_available whatever an earlier submit left stored.
func petPackView(rows []marketing.Template) ([]petTemplateJSON, map[string]string) {
	byName := make(map[string]marketing.Template, len(rows))
	for _, t := range rows {
		byName[t.Name] = t
	}
	var out []petTemplateJSON
	statuses := map[string][]string{}
	for _, pt := range petshop.Pack() {
		v := petTemplateJSON{Key: pt.Key(), Purpose: pt.Purpose, Variant: pt.Variant, Category: pt.Template.Category,
			Body: pt.Template.Body, Footer: pt.Template.Footer, Buttons: pt.Template.Buttons, Status: petTemplateNotSubmitted}
		if !petshop.Submittable(pt.Purpose) {
			v.Status = petTemplateNotAvailable
		} else if row, ok := byName[pt.Key()]; ok && row.MetaStatus != marketing.TemplateDraft && row.MetaStatus != "" {
			v.Status, v.RejectReason = row.MetaStatus, row.MetaRejectReason
			statuses[pt.Purpose] = append(statuses[pt.Purpose], row.MetaStatus)
		}
		out = append(out, v)
	}
	features := map[string]string{}
	for _, pt := range petshop.Pack() {
		features[pt.Purpose] = petshop.FeatureNotAvailable
		if petshop.Submittable(pt.Purpose) {
			features[pt.Purpose] = petshop.FeatureStatus(statuses[pt.Purpose])
		}
	}
	return out, features
}

// syncPetPack pulls review states from Meta into the stored pack rows.
func syncPetPack(ctx context.Context, ms marketing.Store, client petTemplateClient, wsID, token, wabaID string) error {
	infos, err := client.ListTemplates(ctx, token, wabaID, petMetaListLimit)
	if err != nil {
		return err
	}
	byName := make(map[string]whatsapp.TemplateInfo, len(infos))
	for _, i := range infos {
		byName[i.Name] = i
	}
	rows, err := ms.ListMarketingTemplates(wsID, bot.VerticalPetShop)
	if err != nil {
		return err
	}
	pack := map[string]bool{}
	for _, pt := range petshop.Pack() {
		pack[pt.Key()] = true
	}
	for _, t := range rows {
		info, ok := byName[t.MetaName()]
		if !pack[t.Name] || !ok {
			continue
		}
		reason := ""
		if !strings.EqualFold(info.RejectedReason, "NONE") {
			reason = info.RejectedReason
		}
		if err := ms.SetMarketingTemplateMeta(wsID, t.ID, t.MetaName(), mapMetaStatus(info.Status), reason); err != nil {
			return err
		}
		if err := ms.SetMarketingTemplateFacts(wsID, t.ID, info.Category, info.BodyText()); err != nil {
			return err
		}
	}
	return nil
}

// submitPetPack submits every pack template of the chosen variants whose purpose
// is petshop.Submittable and that is not already pending or approved: a fresh row is inserted (and removed again if
// Meta refuses it), a draft or rejected row is updated in place and resubmitted —
// each at most once per throttle interval. The throttle slot is claimed before
// the call (no double submit in flight) and released when Meta gave no definitive
// answer (transport error, timeout, 5xx). One failure never stops the rest; each
// result carries its own error.
func submitPetPack(ctx context.Context, ms marketing.Store, client petTemplateClient, throttle *rateLimiter, wsID, token, wabaID string, variants map[string]bool) ([]petTemplateJSON, error) {
	rows, err := ms.ListMarketingTemplates(wsID, bot.VerticalPetShop)
	if err != nil {
		return nil, err
	}
	byName := make(map[string]marketing.Template, len(rows))
	for _, t := range rows {
		byName[t.Name] = t
	}
	views, _ := petPackView(rows)
	var out []petTemplateJSON
	for i, pt := range petshop.Pack() {
		v := views[i]
		if !variants[pt.Variant] || !petshop.Submittable(pt.Purpose) {
			continue
		}
		prev, exists := byName[pt.Key()]
		if exists && (prev.MetaStatus == marketing.TemplatePending || prev.MetaStatus == marketing.TemplateApproved) {
			out = append(out, v)
			continue
		}
		key := wsID + "|" + pt.Key()
		if !throttle.allow(key) {
			v.Error = petSubmitTooSoon
			out = append(out, v)
			continue
		}
		tpl := pt.Template
		if exists {
			tpl.ID = prev.ID
		}
		saved, err := ms.SaveMarketingTemplate(wsID, bot.VerticalPetShop, tpl)
		if err != nil {
			throttle.release(key)
			return nil, err
		}
		res, err := client.CreateTemplate(ctx, token, wabaID, toMetaTemplate(saved, ""))
		if err != nil {
			rollbackDraftInsert(ms, wsID, bot.VerticalPetShop, saved.ID, !exists)
			if errors.Is(err, whatsapp.ErrNotSent) {
				slog.Warn("pet template submit refused", "workspace", wsID, "template", pt.Key(), "error", err)
				v.Error = petSubmitRefused
			} else {
				slog.Warn("pet template submit: Meta unreachable", "workspace", wsID, "template", pt.Key(), "error", err)
				throttle.release(key)
				v.Error = petSubmitUnreachable
			}
			out = append(out, v)
			continue
		}
		status := mapMetaStatus(res.Status)
		if err := ms.SetMarketingTemplateMeta(wsID, saved.ID, saved.Name, status, ""); err != nil {
			return nil, err
		}
		if err := ms.SetMarketingTemplateFacts(wsID, saved.ID, res.Category, ""); err != nil {
			return nil, err
		}
		v.Status, v.RejectReason = status, ""
		out = append(out, v)
	}
	return out, nil
}

// petTemplateCreds returns the Meta client + creds, writing the error response
// when unavailable. connected=false (no error written) when no WABA is linked.
func (s *Server) petTemplateCreds(w http.ResponseWriter, wsID string) (client petTemplateClient, token, wabaID string, connected, ok bool) {
	conn, cok := s.marketingConn()
	if !cok {
		petErr(w, http.StatusServiceUnavailable, petCodeUnavailable, "templates require Postgres")
		return nil, "", "", false, false
	}
	_, token, wabaID, connected = conn.MarketingCreds(wsID, bot.VerticalPetShop)
	connected = connected && wabaID != ""
	if c := s.waClient(); c != nil {
		client = c
	}
	return client, token, wabaID, connected, true
}

// petPackState is the workspace's pack as stored, after syncing review states
// from Meta when a WhatsApp account is connected and the per-workspace sync
// budget allows (synced=false: not connected, throttled or Meta unreachable).
func (s *Server) petPackState(ctx context.Context, ps petStore, client petTemplateClient, wsID, token, wabaID string, connected bool) (rows []marketing.Template, synced bool, err error) {
	if connected && client != nil && petSyncThrottle.allow(wsID) {
		if err := syncPetPack(ctx, ps, client, wsID, token, wabaID); err != nil {
			s.log.Warn("pet template sync failed", "workspace", wsID, "error", err)
		} else {
			synced = true
		}
	}
	rows, err = ps.ListMarketingTemplates(wsID, bot.VerticalPetShop)
	return rows, synced, err
}

// GET /api/pet/templates — the pack with each template's review state (synced
// from Meta when connected, at most once a minute; otherwise — or on a Meta
// error — the stored state with synced=false) and per-feature readiness.
func (s *Server) petListTemplates(w http.ResponseWriter, r *http.Request) {
	ps, _ := s.petStore()
	wsID := workspaceFromCtx(r.Context())
	client, token, wabaID, connected, ok := s.petTemplateCreds(w, wsID)
	if !ok {
		return
	}
	rows, synced, err := s.petPackState(r.Context(), ps, client, wsID, token, wabaID, connected)
	if err != nil {
		s.petInternal(w, err)
		return
	}
	tpls, features := petPackView(rows)
	writeJSON(w, http.StatusOK, map[string]any{"connected": connected, "synced": synced,
		"templates": tpls, "features": features})
}

// POST /api/pet/templates/submit {"variants":["en","hinglish"]} (default ["en"])
func (s *Server) petSubmitTemplates(w http.ResponseWriter, r *http.Request) {
	ps, _ := s.petStore()
	wsID := workspaceFromCtx(r.Context())
	var body struct {
		Variants []string `json:"variants"`
	}
	if r.ContentLength != 0 && !decodePet(w, r, &body) {
		return
	}
	variants := map[string]bool{}
	for _, v := range body.Variants {
		if v != petshop.VariantEnglish && v != petshop.VariantHinglish {
			petErr(w, http.StatusBadRequest, petCodeInvalid, "variants must be en and/or hinglish")
			return
		}
		variants[v] = true
	}
	if len(variants) == 0 {
		variants[petshop.VariantEnglish] = true
	}
	if !s.requirePetLive(w, ps, wsID) {
		return
	}
	client, token, wabaID, connected, ok := s.petTemplateCreds(w, wsID)
	if !ok {
		return
	}
	if !connected {
		petErr(w, http.StatusConflict, petCodeNotConnected, "connect your WhatsApp Business Account before submitting templates")
		return
	}
	if client == nil {
		petErr(w, http.StatusServiceUnavailable, petCodeUnavailable, "WhatsApp is not configured on the server")
		return
	}
	results, err := submitPetPack(r.Context(), ps, client, petSubmitThrottle, wsID, token, wabaID, variants)
	if err != nil {
		s.petInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"templates": results})
}

// GET /api/pet/templates/samples — the static sample drafts the owner can review
// and submit from the template builder (no DB, no Meta call).
func (s *Server) petTemplateSamples(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"samples": petshop.Samples()})
}
