package httpapi

import (
	"context"
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/intel"
	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/products"
)

// POST /api/recommendations/{id}/draft-template — the flagship campaign execution path
// (brain-campaign-loop T2b). It turns a campaign recommendation into a ready-to-review
// WhatsApp broadcast: draft (or reuse) a Meta template, create a DRAFT campaign against
// a dynamic audience segment, and link it to the rec. The Brain NEVER sends — the owner
// submits the template, Meta approves it, and the owner sends from Marketing (the T1
// approved-template guard blocks a send until the wired template is approved).
//
// Orchestration only (intel stays a leaf): the model call lives in intel.DraftTemplate;
// the deterministic cage (price scan → button map → Meta validation → code default),
// persistence, and the audience resolution live here.
//
//  1. IDEMPOTENT — an already-linked rec returns its stored {template_id, campaign_id}.
//  2. REUSE — a previously Meta-approved Brain template for this capability is reused
//     verbatim (0 tokens); the response mode is "ready".
//  3. DRAFT — otherwise one bounded fast-model call drafts a template; the deterministic
//     cage price-scans it, retries once on a price hit, and falls to a fixed price-free
//     code default on a persistent hit — so a price can NEVER be emitted and the flow
//     never dead-ends. The template is stored UNSUBMITTED (meta_status=draft); mode is
//     "template_drafted".
func (s *Server) draftRecommendationTemplate(w http.ResponseWriter, r *http.Request) {
	st, ok := s.intelStore()
	if !ok || s.intel == nil {
		writeErr(w, http.StatusServiceUnavailable, errorString("the intelligence engine is not configured"))
		return
	}
	wsID := workspaceFromCtx(r.Context())
	id := chi.URLParam(r, "id")
	if wsID == "" || id == "" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("missing workspace or id"))
		return
	}
	rec, err := st.GetRecommendation(wsID, id)
	if err != nil {
		writeErr(w, http.StatusNotFound, fmt.Errorf("recommendation not found"))
		return
	}
	// Only a live suggestion or an approved rec may be drafted (dismissed/executed are terminal).
	switch rec.Status {
	case "suggested", "approved":
	default:
		writeErr(w, http.StatusConflict,
			fmt.Errorf("this recommendation is %s and can no longer be drafted", rec.Status))
		return
	}
	// Campaign lane only — inbox/billing/informational recs have no broadcast template.
	if intel.Lane(rec.CapabilityID) != intel.LaneCampaign {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("this recommendation isn't a broadcast campaign action"))
		return
	}
	// Entitlement: drafting a WhatsApp campaign requires the WhatsApp product live.
	if !s.requireEntitlement(w, wsID, products.WhatsApp) {
		return
	}
	ms, ok := s.marketingStore()
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, errorString("marketing requires the database backend"))
		return
	}
	cs, ok := s.marketingCampaignStore()
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, errorString("marketing requires the database backend"))
		return
	}

	// Resolve the audience once: names for the ≤5-name sample (never a phone — §7.2),
	// phones for the stored cohort + the opted-in (send-eligible) count.
	audience, _ := st.ResolveAudience(wsID, rec.CapabilityID)
	phones := audiencePhones(audience)
	sample := audienceNames(audience)
	optedIn, _ := st.CountOptedInAmong(wsID, phones)
	seg := segmentFor(rec.CapabilityID)

	// (1) Idempotency: a rec already linked to a campaign returns its stored template +
	// campaign — never a second of either.
	if ex, gerr := st.GetRecommendationExecution(wsID, id); gerr == nil && ex.CampaignID != "" {
		s.writeTemplateResult(w, s.templateMode(wsID, ex.TemplateID), ex.TemplateID, ex.CampaignID,
			len(phones), optedIn, sample, seg, rec.CapabilityID)
		return
	}

	// (2) Reuse an approved Brain template for this capability (0 tokens), else (3) draft one.
	tpl, reused, _ := ms.ReuseBrainTemplate(wsID, rec.CapabilityID)
	mode := "ready"
	if !reused {
		draft := s.acquireBrainTemplate(r.Context(), wsID, rec, s.templateDraftInput(wsID, rec))
		saved, serr := ms.SaveMarketingTemplate(wsID, bot.VerticalNone, draft)
		if serr != nil {
			writeErr(w, http.StatusInternalServerError, serr)
			return
		}
		tpl, mode = saved, "template_drafted"
	}

	// (5) Create the DRAFT campaign against the template, targeting the dynamic segment.
	metaName := tpl.MetaName()
	audienceFilter, aerr := s.campaignAudience(wsID, rec, phones, seg, st)
	if aerr != nil {
		s.cleanupDraftTemplate(wsID, ms, tpl.ID, mode)
		writeErr(w, http.StatusInternalServerError, aerr)
		return
	}
	camp, cerr := cs.CreateMarketingCampaign(wsID, bot.VerticalNone, marketing.Campaign{
		Name:         campaignName(rec.Title),
		TemplateID:   tpl.ID,
		TemplateName: metaName,
		Language:     tpl.Language,
		Variables:    []marketing.VariableBinding{{Kind: marketing.BindName}},
		Audience:     audienceFilter,
		Status:       marketing.CampaignDraft,
	})
	if cerr != nil {
		s.cleanupDraftTemplate(wsID, ms, tpl.ID, mode)
		writeErr(w, http.StatusInternalServerError, cerr)
		return
	}

	// Atomic link: claims camp.ID only when the rec has no campaign yet, and returns the
	// EFFECTIVE campaign the rec points at (the concurrent winner's on a lost double-click).
	linkedID, lerr := st.LinkRecommendationCampaign(wsID, rec.ID, intel.RecAudience{
		Phones: phones, Count: len(phones), OptedInCount: optedIn, CampaignID: camp.ID, TemplateID: tpl.ID,
	})
	if lerr != nil {
		s.cleanupDraftTemplate(wsID, ms, tpl.ID, mode)
		writeErr(w, http.StatusInternalServerError, lerr)
		return
	}
	// Lost the race: LinkRecommendationCampaign already deleted our orphaned draft
	// campaign; delete our orphaned draft template too (never a reused approved one), then
	// return the winner's stored template + campaign (idempotent — exactly one survives).
	if linkedID != "" && linkedID != camp.ID {
		s.cleanupDraftTemplate(wsID, ms, tpl.ID, mode)
		ex, _ := st.GetRecommendationExecution(wsID, rec.ID)
		s.writeTemplateResult(w, s.templateMode(wsID, ex.TemplateID), ex.TemplateID, linkedID,
			len(phones), optedIn, sample, seg, rec.CapabilityID)
		return
	}

	s.writeTemplateResult(w, mode, tpl.ID, camp.ID, len(phones), optedIn, sample, seg, rec.CapabilityID)
}

// cleanupDraftTemplate deletes a just-created draft template on a failed/lost create,
// but ONLY when this handler authored it (mode=="template_drafted") — a reused approved
// template ("ready") is shared and must never be deleted. Best-effort.
func (s *Server) cleanupDraftTemplate(wsID string, ms marketing.Store, templateID, mode string) {
	if mode == "template_drafted" && templateID != "" {
		_ = ms.DeleteMarketingTemplate(wsID, bot.VerticalNone, templateID)
	}
}

// templateMode reports the response mode for a stored template: "ready" once Meta has
// approved it (the owner can send), else "template_drafted" (awaiting submit/approval).
func (s *Server) templateMode(wsID, templateID string) string {
	if ms, ok := s.marketingStore(); ok && templateID != "" {
		if t, err := ms.GetMarketingTemplate(wsID, bot.VerticalNone, templateID); err == nil && t.MetaStatus == marketing.TemplateApproved {
			return "ready"
		}
	}
	return "template_drafted"
}

// writeTemplateResult writes the FROZEN draft-template response (the frontend builds
// against this): mode + the template/campaign ids + audience counts + a ≤5-NAME sample
// (never phones) + the resolved segment + the builder deep link.
func (s *Server) writeTemplateResult(w http.ResponseWriter, mode, templateID, campaignID string,
	audienceCount, optedIn int, sample []string, seg marketing.SegmentID, capabilityID string) {
	if sample == nil {
		sample = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"mode":            mode,
		"template_id":     templateID,
		"campaign_id":     campaignID,
		"audience_count":  audienceCount,
		"opted_in_count":  optedIn,
		"audience_sample": sample,
		"segment":         segmentResponse(seg, capabilityID),
		"builder_url":     "/broadcasts/templates?open=" + templateID,
	})
}

// campaignAudience builds the campaign's AudienceFilter. A capability with an exact
// dynamic segment (winback→lapsed, upsell→recent) targets that segment (resolved fresh
// at send time). "Send an offer to your list" targets the whole opted-in list. Any
// other campaign lane (e.g. abandoned carts) has no matching segment, so the exact
// resolved recipients are tagged and the tag is targeted — the send is never broadened
// to the whole list.
func (s *Server) campaignAudience(wsID string, rec intel.Recommendation, phones []string,
	seg marketing.SegmentID, st intelStore) (marketing.AudienceFilter, error) {
	if seg != "" {
		return marketing.AudienceFilter{Segment: string(seg)}, nil
	}
	if rec.CapabilityID == "launch_campaign" {
		return marketing.AudienceFilter{}, nil // the whole opted-in list
	}
	tag := "brain-" + recTag(rec.ID)
	if _, _, err := st.TagAudienceContacts(wsID, phones, tag); err != nil {
		return marketing.AudienceFilter{}, err
	}
	return marketing.AudienceFilter{Tags: []string{tag}}, nil
}

// segmentFor maps a campaign capability to the dynamic audience segment its broadcast
// targets. Only capabilities whose Brain audience EXACTLY equals a T1 segment are mapped
// (so the draft-time count equals the send cohort); the empty cases are resolved by
// campaignAudience (launch → whole list; others → tagged recipients).
func segmentFor(capabilityID string) marketing.SegmentID {
	switch capabilityID {
	case "winback_whatsapp":
		return marketing.SegmentLapsedBuyers30d
	case "recommend_upsell", "request_review":
		return marketing.SegmentRecentBuyers14d
	default:
		return ""
	}
}

// segmentResponse renders the frozen {id,title} segment object. A mapped segment uses
// its catalogue title; the segment-less cases carry a plain-language audience label.
func segmentResponse(seg marketing.SegmentID, capabilityID string) map[string]string {
	if seg != "" {
		for _, sgm := range marketing.Segments {
			if sgm.ID == seg {
				return map[string]string{"id": string(seg), "title": sgm.Title}
			}
		}
		return map[string]string{"id": string(seg), "title": ""}
	}
	title := "Selected customers"
	switch capabilityID {
	case "launch_campaign":
		title = "Everyone who opted in"
	case "abandoned_cart_nudge":
		title = "People who didn't finish paying"
	}
	return map[string]string{"id": "", "title": title}
}

// templateDraftInput assembles the deterministic, price-free prompt inputs for the model.
func (s *Server) templateDraftInput(wsID string, rec intel.Recommendation) intel.TemplateDraftInput {
	st, _ := s.intelStore()
	bizName, _ := st.WorkspaceMeta(wsID)
	seg := segmentFor(rec.CapabilityID)
	title, desc := segmentPromptCopy(seg, rec.CapabilityID)
	return intel.TemplateDraftInput{
		CapabilityID:  rec.CapabilityID,
		BusinessName:  bizName,
		Identity:      st.BusinessIdentity(wsID),
		AudienceTitle: title,
		AudienceDesc:  desc,
		ButtonIDs:     brainButtonIDs(),
	}
}

// segmentPromptCopy returns the audience title + description for the drafting prompt —
// the catalogue copy for a mapped segment, else a plain-language label for the capability.
func segmentPromptCopy(seg marketing.SegmentID, capabilityID string) (title, desc string) {
	for _, sgm := range marketing.Segments {
		if seg != "" && sgm.ID == seg {
			return sgm.Title, sgm.Description
		}
	}
	r := segmentResponse(seg, capabilityID)
	return r["title"], r["title"]
}

// acquireBrainTemplate returns a validated, PRICE-FREE marketing template for the rec.
// It makes the guarded first model call; on a price hit (or an invalid shape) it retries
// once (unguarded); on a persistent hit — or a throttle/model error — it falls to the
// fixed, warm, code-built default. A price can therefore never survive to storage.
func (s *Server) acquireBrainTemplate(ctx context.Context, wsID string, rec intel.Recommendation, in intel.TemplateDraftInput) marketing.Template {
	if d, err := s.intel.DraftTemplateGuarded(ctx, wsID, in); err == nil {
		if t, ok := buildBrainTemplate(wsID, rec.CapabilityID, rec.ID, d); ok {
			return t
		}
		if d2, err2 := s.intel.DraftTemplate(ctx, in); err2 == nil {
			if t, ok := buildBrainTemplate(wsID, rec.CapabilityID, rec.ID, d2); ok {
				return t
			}
		}
	}
	return codeDefaultBrainTemplate(wsID, rec.CapabilityID, rec.ID)
}
