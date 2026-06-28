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
	{"winback_whatsapp", "Win-back message", "Send a win-back WhatsApp message to lapsed customers (opted-in)."},
	{"abandoned_cart_nudge", "Abandoned-cart nudge", "Remind customers who started but didn't finish checkout."},
	{"launch_campaign", "Launch a campaign", "Send an approved WhatsApp template campaign to a chosen audience."},
	{"recommend_upsell", "Upsell suggestion", "Offer a relevant product to recent or high-value buyers."},
	{"request_review", "Request a review", "Ask happy customers for a Google review via the Reviews pillar."},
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
