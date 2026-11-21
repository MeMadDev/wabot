package intel

import (
	"strings"

	"github.com/memaddev/wabot/internal/products"
)

// The entitlement gate (S5, BRAIN_V2_S5_SPEC §D3): a capability whose pillar isn't LIVE
// is not executable, so the Brain must never surface it — no paywall dead-ends. This is
// the ONE intel→products coupling: intel imports products for the SKU string CONSTANTS
// only (a leaf-safe, no-cycle dependency); entitlement READS stay in the bot store. The
// authoritative send-time gates (sendCampaign, ManualReply) are unchanged and have the
// last word — this is the earlier, honest-advice filter, deterministic and 0-token.

// capabilityRequiredSKUs maps a capability to the pillars that must ALL be live for it to
// be executable (§D3). A capability absent from the map is ungated (e.g. restock_alert —
// an internal heads-up with no send). The binding constraint for a campaign cap is the
// SEND channel (WhatsApp), regardless of its topical pillar.
var capabilityRequiredSKUs = map[string][]string{
	"follow_up_hot_lead":   {string(products.WhatsApp)},
	"reply_enquiry":        {string(products.WhatsApp)},
	"address_complaint":    {string(products.Reviews)},
	"winback_whatsapp":     {string(products.WhatsApp)},
	"abandoned_cart_nudge": {string(products.WhatsApp)},
	"launch_campaign":      {string(products.WhatsApp)},
	"recommend_upsell":     {string(products.WhatsApp)},
	"request_review":       {string(products.WhatsApp), string(products.Reviews)},
	// restock_alert: intentionally absent (ungated) — a useful WhatsApp-seller alert.
	// teach_bot_answer: ungated — improves the bot itself, sends nothing.
}

// liveSet turns a snapshot's LiveSKUs into a lookup set for the gate.
func liveSet(s Snapshot) map[string]bool {
	set := make(map[string]bool, len(s.LiveSKUs))
	for _, sku := range s.LiveSKUs {
		set[sku] = true
	}
	return set
}

// gateExecutable drops any finding whose required pillars aren't ALL live (§D3). Runs
// right after groundFindings so an un-executable action never reaches suppression,
// ranking, or the chief-of-staff synthesis. Ungated capabilities always pass.
func gateExecutable(findings []Finding, live map[string]bool) []Finding {
	kept := findings[:0:0]
	for _, f := range findings {
		if allLive(capabilityRequiredSKUs[f.CapabilityID], live) {
			kept = append(kept, f)
		}
	}
	return kept
}

// allLive reports whether every required sku is in the live set (empty required ⇒ true).
func allLive(required []string, live map[string]bool) bool {
	for _, sku := range required {
		if !live[sku] {
			return false
		}
	}
	return true
}

// pillarLabels are the terse, LLM-facing channel names for the LiveOn headline —
// deliberately shorter than products.Defaults names ("WhatsApp AI", "Website Builder"):
// a conversational channel label, one place (R1 within intel).
var pillarLabels = map[string]string{
	string(products.WhatsApp):  "WhatsApp",
	string(products.Website):   "Website",
	string(products.Reviews):   "Reviews",
	string(products.Instagram): "Instagram",
	string(products.Marketing): "Marketing",
}

// liveOnLine renders the LLM-safe "WhatsApp, Website" headline from the live skus (the
// only entitlement signal the agents see — the raw map/list is stripped by present.go).
// Empty ⇒ a plain sentinel so the agent understands the business is not live anywhere.
func liveOnLine(liveSKUs []string) string {
	if len(liveSKUs) == 0 {
		return "no channels yet (still in trial/setup)"
	}
	labels := make([]string, 0, len(liveSKUs))
	for _, sku := range liveSKUs {
		if label := pillarLabels[sku]; label != "" {
			labels = append(labels, label)
		}
	}
	return strings.Join(labels, ", ")
}
