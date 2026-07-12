package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/intel"
	"github.com/memaddev/wabot/internal/marketing"
)

// POST /api/recommendations/{id}/send — execute an approved recommendation
// (BRAIN_V2_PLAN §5.2). Orchestration only: it reuses the existing marketing engine
// and the existing staff-reply path — NO new send machinery. intel stays a leaf
// package (like draftRecommendation, the logic lives here in httpapi).
//
// Two lanes, decided by the capability:
//
//   - INBOX (reply_enquiry, address_complaint) — per-person, not a broadcast. Returns
//     a navigation target + the drafted quick-reply text and marks the rec executed;
//     the owner replies in the conversation via the existing 24h staff-reply path.
//
//   - CAMPAIGN (winback_whatsapp, abandoned_cart_nudge, launch_campaign,
//     recommend_upsell, request_review) — tags the opted-in audience and drafts a
//     campaign in the marketing engine against a Meta-approved template. If no
//     approved single-variable template exists, hands off to Marketing → Templates
//     with the drafted text (no dead button). Opt-in is re-enforced by the engine at
//     send time (ListOptedInContacts).
//
// Response always carries the three pieces the S3 frontend renders: the drafted
// message, the resolved audience (counts + a ≤5-name sample), and the template state
// ({campaign_id} OR {handoff:"template_needed"}). PII (audience phones) is NEVER
// returned. Idempotent: re-sending an already-linked rec returns the existing
// campaign_id, never a second campaign.
func (s *Server) sendRecommendation(w http.ResponseWriter, r *http.Request) {
	st, ok := s.intelStore()
	if !ok || s.intel == nil {
		writeErr(w, http.StatusServiceUnavailable, fmt.Errorf("the intelligence engine is not configured"))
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
	// Status gate: only a live suggestion or an approved rec may be sent. Dismissed and
	// already-executed recs are terminal — acting again would re-blast (or re-tag) a rec
	// the owner already closed out, so we refuse with a clear 409.
	switch rec.Status {
	case "suggested", "approved":
	default:
		writeErr(w, http.StatusConflict,
			fmt.Errorf("this recommendation is %s and can no longer be sent", rec.Status))
		return
	}
	// Optional owner-edited message; falls back to the stored draft, then a fresh draft.
	var body struct {
		Message string `json:"message"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	edited := strings.TrimSpace(body.Message)

	switch intel.Lane(rec.CapabilityID) {
	case intel.LaneInbox:
		s.sendInboxLane(w, wsID, rec, edited)
	case intel.LaneCampaign:
		s.sendCampaignLane(w, r, wsID, rec, edited)
	case intel.LaneBilling:
		s.sendBillingLane(w, wsID, rec)
	default:
		// Informational (e.g. restock_alert): acknowledged, not sent.
		_ = st.MarkRecommendationExecuted(wsID, rec.ID)
		writeJSON(w, http.StatusOK, map[string]any{"lane": intel.LaneNone, "status": "executed"})
	}
}

// sendInboxLane executes a per-person recommendation: it returns where to go in the
// CRM + the drafted quick-reply text and marks the rec executed (the owner sends the
// actual reply through the existing staff-reply path).
func (s *Server) sendInboxLane(w http.ResponseWriter, wsID string, rec intel.Recommendation, edited string) {
	st, _ := s.intelStore()
	ex, _ := st.GetRecommendationExecution(wsID, rec.ID)
	msg := edited
	if msg == "" {
		msg = ex.DraftMessage
	}
	_ = st.MarkRecommendationExecuted(wsID, rec.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"lane":    intel.LaneInbox,
		"nav":     inboxNav(rec.CapabilityID),
		"message": msg,
		// bot_id lets the frontend build /bots/{id}/chats without a listBots round-trip.
		"bot_id": s.firstActiveBotID(wsID),
		"status": "executed",
	})
}

// sendBillingLane executes a cross-sell recommendation (S5): it deep-links the OWNER to
// /billing for the pillar being suggested and marks the rec executed. It resolves NO
// audience, messages NO customer, and carries NO PII — the target is the owner's own
// upgrade, not a send, so it can never 402/paywall-dead-end. The pre-flight terminal-
// status gate already makes a re-send 409 (the rec is executed after the first click).
func (s *Server) sendBillingLane(w http.ResponseWriter, wsID string, rec intel.Recommendation) {
	st, _ := s.intelStore()
	product := strings.TrimPrefix(rec.CapabilityID, "crosssell_")
	_ = st.MarkRecommendationExecuted(wsID, rec.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"lane":    intel.LaneBilling,
		"product": product,
		"url":     "/billing?product=" + product,
		"status":  "executed",
	})
}

// firstActiveBotID returns the id of the workspace's first non-disabled bot — the
// conversation target the inbox lane routes to (/bots/{id}/chats). "" when the
// workspace has no enabled bot (frontend falls back to its bot list).
func (s *Server) firstActiveBotID(wsID string) string {
	bots, err := s.store.ListByWorkspace(wsID)
	if err != nil {
		return ""
	}
	for _, b := range bots {
		if !b.Disabled {
			return b.ID
		}
	}
	return ""
}

// workspaceConnected reports whether the workspace has a connected WhatsApp number
// (a bot with a phone_number_id) — reuses the marketing Connection resolver that
// createCampaign/sendCampaign already use. false when creds aren't resolvable.
func (s *Server) workspaceConnected(wsID string) bool {
	conn, ok := s.marketingConn()
	if !ok {
		return false
	}
	_, _, _, connected := conn.MarketingCreds(wsID)
	return connected
}

// inboxNav maps an inbox-lane capability to the CRM destination the frontend routes
// to: reply_enquiry → the needs-reply Conversations view; address_complaint → the
// Reviews feedback tab.
func inboxNav(capabilityID string) string {
	if capabilityID == "address_complaint" {
		return "reviews_feedback"
	}
	return "conversations"
}

// sendCampaignLane drafts a marketing campaign for a broadcast recommendation: it
// resolves the spine audience, tags the matching opted-in contacts, and (if an
// approved single-variable template exists) binds the drafted message and creates a
// DRAFT campaign — else hands off to Templates. Idempotent on re-send.
func (s *Server) sendCampaignLane(w http.ResponseWriter, r *http.Request, wsID string, rec intel.Recommendation, edited string) {
	st, _ := s.intelStore()
	ex, _ := st.GetRecommendationExecution(wsID, rec.ID)

	// Idempotency: an already-linked rec returns its existing campaign — never a 2nd.
	if ex.CampaignID != "" {
		writeJSON(w, http.StatusOK, map[string]any{
			"lane":           intel.LaneCampaign,
			"campaign_id":    ex.CampaignID,
			"audience_count": ex.Count,
			"opted_in_count": ex.OptedInCount,
			"connected":      s.workspaceConnected(wsID),
			"already_linked": true,
		})
		return
	}

	// The message to send: owner edit → stored draft → a fresh draft (fast model,
	// per-workspace throttled; a throttled fresh draft is skipped rather than blocking).
	msg := edited
	if msg == "" {
		msg = ex.DraftMessage
	}
	if msg == "" {
		bizName, goal := st.WorkspaceMeta(wsID)
		if drafted, derr := s.intel.DraftMessageGuarded(r.Context(), wsID, rec.CapabilityID, bizName, goal); derr == nil {
			msg = drafted
		}
	}

	// Resolve the spine audience (cap 500) → phones (PII, kept server-side) + a
	// ≤5-NAME sample for the response (never a phone — §7.2).
	audience, _ := st.ResolveAudience(wsID, rec.CapabilityID)
	phones := audiencePhones(audience)
	sample := audienceNames(audience)

	// Bridge to the marketing engine: tag the matching contacts (opt-in is NOT
	// granted here — just tagged so the engine's ListOptedInContacts can find them).
	tag := "brain-" + recTag(rec.ID)
	matched, optedIn, terr := st.TagAudienceContacts(wsID, phones, tag)
	if terr != nil {
		writeErr(w, http.StatusInternalServerError, terr)
		return
	}

	// Approved-template gate: an approved template with exactly one body variable can
	// carry the drafted message. Otherwise hand off to Templates with the text.
	tpl, haveTpl := s.approvedSingleVarTemplate(wsID)
	if !haveTpl {
		writeJSON(w, http.StatusOK, map[string]any{
			"lane":            intel.LaneCampaign,
			"handoff":         "template_needed",
			"message":         msg,
			"audience_count":  len(phones),
			"matched":         matched,
			"opted_in_count":  optedIn,
			"connected":       s.workspaceConnected(wsID),
			"audience_sample": sample,
		})
		return
	}

	cs, ok := s.marketingCampaignStore()
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, fmt.Errorf("marketing requires the database backend"))
		return
	}
	metaName := tpl.MetaTemplateName
	if metaName == "" {
		metaName = tpl.Name
	}
	camp, cerr := cs.CreateMarketingCampaign(wsID, marketing.Campaign{
		Name:         campaignName(rec.Title),
		TemplateID:   tpl.ID,
		TemplateName: metaName,
		Language:     tpl.Language,
		Variables:    []marketing.VariableBinding{{Kind: marketing.BindLiteral, Value: msg}},
		Audience:     marketing.AudienceFilter{Tags: []string{tag}},
		Status:       marketing.CampaignDraft,
	})
	if cerr != nil {
		writeErr(w, http.StatusInternalServerError, cerr)
		return
	}

	// Atomic link: claims camp.ID only if no campaign is linked yet, returning whichever
	// campaign the rec actually points at. On a concurrent double-click the loser reuses
	// the winner's campaign_id (its own draft was cleaned up in the store), so exactly
	// one campaign survives and the response is idempotent.
	linkedID, lerr := st.LinkRecommendationCampaign(wsID, rec.ID, intel.RecAudience{
		Phones: phones, Count: len(phones), OptedInCount: optedIn, CampaignID: camp.ID,
	})
	if lerr != nil {
		writeErr(w, http.StatusInternalServerError, lerr)
		return
	}
	campID := linkedID
	if campID == "" {
		campID = camp.ID
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"lane":            intel.LaneCampaign,
		"campaign_id":     campID,
		"message":         msg,
		"audience_count":  len(phones),
		"matched":         matched,
		"opted_in_count":  optedIn,
		"connected":       s.workspaceConnected(wsID),
		"audience_sample": sample,
	})
}

// audiencePhones extracts the non-empty phone numbers (customer PII) from a resolved
// audience — kept server-side (tagging, campaign audience), NEVER serialized to a client.
func audiencePhones(audience []intel.CustomerBrief) []string {
	phones := make([]string, 0, len(audience))
	for _, c := range audience {
		if c.Phone != "" {
			phones = append(phones, c.Phone)
		}
	}
	return phones
}

// audienceNames returns up to 5 display NAMES for the send/draft response's audience
// sample. It NEVER falls back to a phone number for a nameless contact (BRAIN_V2_PLAN
// §7.2 names-only guarantee) — nameless contacts are simply skipped, so a raw phone can
// never surface in the sample. The audience COUNT stays accurate (it is derived from the
// full resolved set, not this sample), so "5 of 30" remains honest even if some of the
// 30 are nameless.
func audienceNames(audience []intel.CustomerBrief) []string {
	sample := make([]string, 0, 5)
	for _, c := range audience {
		if len(sample) >= 5 {
			break
		}
		if name := strings.TrimSpace(c.Name); name != "" {
			sample = append(sample, name)
		}
	}
	return sample
}

// approvedSingleVarTemplate returns the workspace's newest Meta-APPROVED template
// with exactly one body variable — the shape the Brain can auto-fill with the drafted
// message (binding it as the single literal). ok=false → the template_needed handoff.
func (s *Server) approvedSingleVarTemplate(wsID string) (marketing.Template, bool) {
	ms, ok := s.marketingStore()
	if !ok {
		return marketing.Template{}, false
	}
	tpls, err := ms.ListMarketingTemplates(wsID) // newest-first
	if err != nil {
		return marketing.Template{}, false
	}
	for _, t := range tpls {
		if t.MetaStatus == marketing.TemplateApproved && marketing.TemplateVariableCount(t.Body) == 1 {
			return t, true
		}
	}
	return marketing.Template{}, false
}

// recTag is the 8-char recommendation-id fragment (the first uuid block) used to
// build the per-rec marketing tag brain-<rec8> — the linkage between the tagged
// contacts and this recommendation's campaign.
func recTag(id string) string {
	if len(id) >= 8 {
		return id[:8]
	}
	return id
}

// campaignName builds a bounded, recognisable draft-campaign name from a rec title.
func campaignName(title string) string {
	title = strings.TrimSpace(title)
	if title == "" {
		title = "recommendation"
	}
	name := "Brain: " + title
	if len([]rune(name)) > marketing.MaxName {
		name = string([]rune(name)[:marketing.MaxName])
	}
	return name
}
