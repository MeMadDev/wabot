package intel

import "strings"

// Capability is something SmartSeller can actually DO. Agents may only recommend a
// capability that exists here, so recommendations are always executable (no
// hallucinated actions). Executors are wired in a later slice (reuse the marketing
// campaign worker, ManualReply, etc.) — v1 records the recommendation approve-first.
type Capability struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

// Registry is the catalog the agents are told about. Keep it small and real.
var Registry = []Capability{
	{"reply_enquiry", "Reply to waiting customers", "Reply to customers who asked something and are waiting for an answer (these are urgent — they want to buy)."},
	{"address_complaint", "Make an unhappy customer happy", "Reach out to a customer who left a low rating or complaint, apologise, and make it right."},
	{"winback_whatsapp", "Win-back message", "Send a friendly WhatsApp message to customers who haven't come back in a while."},
	{"abandoned_cart_nudge", "Remind people who didn't pay", "Remind customers who started an order but didn't finish paying."},
	{"launch_campaign", "Send an offer to your list", "Send a WhatsApp offer/announcement to customers who agreed to receive messages."},
	{"recommend_upsell", "Suggest an add-on", "Suggest a relevant product/add-on to recent or repeat buyers."},
	{"request_review", "Ask for a review", "Ask happy customers for a Google review."},
	{"restock_alert", "Restock alert", "Flag a best-seller that is low or out of stock."},
}

// capabilityIDs is the set of valid ids (for validating agent output).
var capabilityIDs = func() map[string]bool {
	m := map[string]bool{}
	for _, c := range Registry {
		m[c.ID] = true
	}
	return m
}()

// ValidCapability reports whether id is a real, executable capability.
func ValidCapability(id string) bool { return capabilityIDs[strings.TrimSpace(id)] }

// capabilityCatalog renders the registry for an agent prompt.
func capabilityCatalog() string {
	var b strings.Builder
	for _, c := range Registry {
		b.WriteString("- ")
		b.WriteString(c.ID)
		b.WriteString(": ")
		b.WriteString(c.Description)
		b.WriteString("\n")
	}
	return b.String()
}
