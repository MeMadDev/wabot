package intel

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// The campaign-template drafting call (brain-campaign-loop T2b). When an owner turns a
// campaign recommendation into a broadcast, the Brain drafts ONE WhatsApp marketing
// template for it. Every prompt input is deterministic and PRICE-FREE (no prices,
// catalogue, paise, or customer PII ever enters the prompt). The model returns strict
// JSON; the deterministic cage in httpapi price-scans it, maps the button ids, and runs
// the marketing Meta validator before anything is stored. intel stays a leaf: this file
// only owns the model-facing draft; orchestration + the cage live in internal/httpapi.

// templateDraftMaxChars bounds the customer-visible text the model may write.
const templateDraftMaxChars = 550

// draftPurpose describes, per capability, what the drafted message should achieve — the
// goal line handed to the drafting model. Capabilities not listed get a generic nudge.
var draftPurpose = map[string]string{
	"follow_up_hot_lead":   "follow up warmly with a customer who is ready to buy — reference what they wanted, make it easy to confirm the order/booking now, and offer to help with payment or the next step",
	"reply_enquiry":        "reply warmly to a customer who asked a question and is waiting — thank them, invite them to tell you what they need, and offer to help right away",
	"address_complaint":    "reach out to an unhappy customer — apologise sincerely, take responsibility, and offer to make it right (a fix, a free redo, or a small goodwill gesture)",
	"winback_whatsapp":     "warmly invite a customer who hasn't visited in a while to come back — say you miss them and offer a small reason to return",
	"abandoned_cart_nudge": "gently remind a customer who started an order but didn't finish — make it easy to complete and offer help",
	"launch_campaign":      "announce a friendly offer/update to customers who opted in — make it appealing and easy to act on",
	"recommend_upsell":     "suggest a relevant add-on or next product to a happy recent buyer — helpful, not pushy",
	"request_review":       "kindly ask a happy customer for a quick Google review — thank them and make it effortless",
}

// TemplateDraftInput carries the deterministic prompt inputs for a template draft.
type TemplateDraftInput struct {
	CapabilityID  string   // selects the purpose line (draftPurpose)
	BusinessName  string   // the workspace's display name
	Identity      string   // one-line "what this business is/sells" (BusinessIdentity)
	AudienceTitle string   // the segment's owner-facing title
	AudienceDesc  string   // the segment's description
	ButtonIDs     []string // the closed button-id set the model may choose from
}

// DraftedTemplate is the raw structured output of the drafting model, before the cage.
type DraftedTemplate struct {
	Name       string   `json:"name"`
	HeaderText string   `json:"header_text"`
	Body       string   `json:"body"`
	Footer     string   `json:"footer"`
	Buttons    []string `json:"buttons"`
}

// DraftTemplate makes ONE bounded fast-model call to draft a WhatsApp marketing template
// for a campaign recommendation, returning the raw structured fields. It is UNGUARDED;
// the per-workspace throttle lives in DraftTemplateGuarded, and the caller runs the
// price/Meta cage. No prices are permitted in the prompt or output.
func (e *Engine) DraftTemplate(ctx context.Context, in TemplateDraftInput) (DraftedTemplate, error) {
	purpose := draftPurpose[in.CapabilityID]
	if purpose == "" {
		purpose = "send a short, friendly message that helps the customer"
	}
	system := "You draft ONE WhatsApp marketing template for a small Indian business to send to opted-in customers. " +
		"Return STRICT JSON only: {\"name\":\"short_snake_case_name\",\"header_text\":\"\",\"body\":\"...\",\"footer\":\"\",\"buttons\":[\"id\"]}. " +
		"The body MUST start with 'Hi {{1}},' and contain {{1}} exactly once (it is the customer's first name — keep the literal {{1}}). " +
		"Plain, warm, everyday English (a Hindi word or two is fine), 1-2 short sentences, at most " + strconv.Itoa(templateDraftMaxChars) + " characters total, 1-2 emojis ok. " +
		"buttons: choose 1-2 ids ONLY from this exact set: " + strings.Join(in.ButtonIDs, ", ") + ". " +
		"ABSOLUTELY NO prices, amounts, discounts, percentages, rupees, ₹, Rs, INR, or offer numbers — never mention any number or money. " +
		"No markdown, no links, no other placeholders. Return only the JSON."
	user := fmt.Sprintf("Business: %s\nWhat they do: %s\nWho you're messaging: %s — %s\nGoal of the message: %s",
		nz(in.BusinessName, "this business"), nz(in.Identity, ""), nz(in.AudienceTitle, "customers"), in.AudienceDesc, purpose)

	raw, _, err := e.models.pick("fast").GenerateJSON(ctx, system, nil, user)
	if err != nil {
		return DraftedTemplate{}, err
	}
	var d DraftedTemplate
	if err := json.Unmarshal([]byte(stripJSONFence(raw)), &d); err != nil {
		return DraftedTemplate{}, err
	}
	d.Name = strings.TrimSpace(d.Name)
	d.HeaderText = strings.TrimSpace(d.HeaderText)
	d.Body = strings.TrimSpace(d.Body)
	d.Footer = strings.TrimSpace(d.Footer)
	return d, nil
}

// DraftTemplateGuarded wraps DraftTemplate behind the SAME per-workspace throttle the
// on-demand message drafts use (e.lastDraft) — one shared draft-abuse bound, no new call
// path. Within draftThrottle of the last successful draft it returns ErrThrottled; the
// caller then falls back to its code-built default template (the flow never dead-ends).
// A failed draft does not arm the throttle.
func (e *Engine) DraftTemplateGuarded(ctx context.Context, wsID string, in TemplateDraftInput) (DraftedTemplate, error) {
	e.mu.Lock()
	if last, ok := e.lastDraft[wsID]; ok && e.now().Sub(last) < draftThrottle {
		e.mu.Unlock()
		return DraftedTemplate{}, ErrThrottled
	}
	e.mu.Unlock()

	d, err := e.DraftTemplate(ctx, in)
	if err != nil {
		return DraftedTemplate{}, err
	}
	e.mu.Lock()
	e.lastDraft[wsID] = e.now()
	e.mu.Unlock()
	return d, nil
}

// nz returns fallback when s is blank, else s.
func nz(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return s
}
