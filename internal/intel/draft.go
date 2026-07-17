package intel

import (
	"context"
	"fmt"
	"strings"
)

// The execution bridge: when an owner approves a recommendation, the Brain drafts a
// short, plain-language WhatsApp message for it (personalised with {name}) and the
// store resolves the exact audience. The owner reviews it, then sends — turning a
// recommendation into a ready-to-go message. (Live send needs a connected WhatsApp
// number + an approved template; until then this prepares the draft.)

// draftPurpose describes, per capability, what the message should achieve. Used to
// guide the drafting LLM. Capabilities not listed get a generic friendly nudge.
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

// DraftMessage writes a short WhatsApp message for a recommendation. businessName +
// the action's purpose go in; the message uses {name} so it personalises per
// recipient. Plain, warm, under ~300 chars. Uses the fast model (cheap, high volume).
func (e *Engine) DraftMessage(ctx context.Context, capabilityID, businessName, goal string) (string, error) {
	purpose := draftPurpose[capabilityID]
	if purpose == "" {
		purpose = "send a short, friendly message that helps the customer"
	}
	system := "You write ONE short WhatsApp message for a small Indian business to send to a customer. " +
		"Plain, warm, everyday English (a Hindi word or two is fine), 1-2 short sentences, max ~300 characters, " +
		"1-2 emojis ok. Start with 'Hi {name},' — keep the literal text {name} so it can be personalised. " +
		"No markdown, no quotes around the message, no placeholders other than {name}. Return ONLY the message text."
	user := fmt.Sprintf("Business: %s\nBusiness goal: %s\nWrite a message to: %s", businessName, nzGoal(goal), purpose)
	out, _, err := e.models.pick("fast").Generate(ctx, system, nil, user)
	if err != nil {
		return "", err
	}
	out = strings.TrimSpace(strings.Trim(strings.TrimSpace(out), `"`))
	if !strings.Contains(out, "{name}") {
		out = "Hi {name}, " + out
	}
	return out, nil
}

func nzGoal(g string) string {
	if strings.TrimSpace(g) == "" {
		return "(grow the business)"
	}
	return g
}
