package intel

import (
	"testing"

	"github.com/memaddev/wabot/internal/products"
)

// withAllPillarsLaunched widens LaunchedPillars for a test (logic for pillars that
// will launch later) and restores the Phase 1 set afterwards.
func withAllPillarsLaunched(t *testing.T) {
	t.Helper()
	prev := LaunchedPillars
	all := map[string]bool{}
	for _, p := range products.Pillars {
		all[string(p)] = true
	}
	LaunchedPillars = all
	t.Cleanup(func() { LaunchedPillars = prev })
}

// Phase 1: even a workspace entitled to everything (All-Access / an old comp) is
// only advised on WhatsApp — no website or review suggestions, no cross-sell to them.
func TestPhase1BrainAdvisesWhatsAppOnly(t *testing.T) {
	snap := Snapshot{LiveSKUs: []string{"whatsapp", "website", "reviews", "instagram"}}
	scopeToLaunched(&snap)
	if len(snap.LiveSKUs) != 1 || snap.LiveSKUs[0] != "whatsapp" {
		t.Fatalf("LiveSKUs = %v, want [whatsapp]", snap.LiveSKUs)
	}
	findings := []Finding{{CapabilityID: "address_complaint"}, {CapabilityID: "request_review"}, {CapabilityID: "follow_up_hot_lead"}}
	kept := gateExecutable(findings, liveSet(snap))
	if len(kept) != 1 || kept[0].CapabilityID != "follow_up_hot_lead" {
		t.Fatalf("kept %v, want only the WhatsApp action", kept)
	}
	// Plenty of WhatsApp orders would normally earn a website cross-sell — not in Phase 1.
	busy := Snapshot{LiveSKUs: []string{"whatsapp"}, Orders7d: 50, OrdersPaid: 50}
	if cs := selectCrossSell(busy, nil); cs != nil {
		t.Fatalf("Phase 1 must not cross-sell a coming-soon product, got %s", cs.CapabilityID)
	}
}
