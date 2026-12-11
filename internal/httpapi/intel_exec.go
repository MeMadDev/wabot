package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/intel"
	"github.com/memaddev/wabot/internal/marketing"
)

// POST /api/recommendations/{id}/send — execute an approved recommendation
// (BRAIN_V2_PLAN §5.2). Orchestration only: it reuses the existing staff-reply path —
// NO new send machinery. intel stays a leaf package (the logic lives here in httpapi).
//
// Lanes, decided by the capability:
//
//   - INBOX (reply_enquiry, address_complaint, follow_up_hot_lead) — per-person, not a
//     broadcast. Returns a CRM nav target + marks the rec executed; the owner replies in
//     the conversation via the existing 24h staff-reply path.
//   - BILLING (cross-sell) — deep-links the OWNER to /billing to unlock a pillar; no
//     audience, no send, no PII.
//   - NONE (e.g. restock_alert) — informational; acknowledged, never sent.
//   - CAMPAIGN (winback_whatsapp, launch_campaign, …) — NOT handled here. A broadcast rec
//     is executed via POST /recommendations/{id}/draft-template (which drafts/reuses a
//     template + a draft campaign); /send returns 400 for it.
//
// PII (audience phones) is NEVER returned.
func (s *Server) sendRecommendation(w http.ResponseWriter, r *http.Request) {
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
		// Campaign recs are executed via POST /recommendations/{id}/draft-template (the
		// flagship path that drafts/reuses a template + a draft campaign). /send no longer
		// drafts campaigns.
		writeErr(w, http.StatusBadRequest,
			fmt.Errorf("campaign recommendations are drafted via draft-template, not send"))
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
	bots, err := s.store.ListByWorkspace(wsID, bot.VerticalNone)
	if err != nil {
		return ""
	}
	for _, b := range bots {
		if !b.Silenced() {
			return b.ID
		}
	}
	return ""
}

// inboxNav maps an inbox-lane capability to the CRM destination the frontend routes
// to: reply_enquiry → the needs-reply Conversations view; address_complaint → the
// Reviews feedback tab; teach_bot_answer → the bot's Teach-your-bot panel.
func inboxNav(capabilityID string) string {
	switch capabilityID {
	case "address_complaint":
		return "reviews_feedback"
	case "teach_bot_answer":
		return "teach_bot" // /bots/{id}/teach
	}
	return "conversations"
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
