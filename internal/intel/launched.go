package intel

import "github.com/memaddev/wabot/internal/products"

// LaunchedPillars are the products the Brain may advise on (founder 2026-11-21: Phase 1
// is WhatsApp only — Website, Reviews, Instagram and Ads are "coming soon", so the Daily
// Brief must never suggest them, even to a workspace that happens to be entitled, e.g.
// via All-Access or an old comp). Widen this set as each pillar launches.
var LaunchedPillars = map[string]bool{
	string(products.WhatsApp): true,
}

// scopeToLaunched keeps only launched pillars in the snapshot's live set, so every
// downstream gate (gateExecutable, cross-sell, the agents' "LiveOn" line) sees the
// business as live on WhatsApp at most.
func scopeToLaunched(snap *Snapshot) {
	kept := snap.LiveSKUs[:0:0]
	for _, sku := range snap.LiveSKUs {
		if LaunchedPillars[sku] {
			kept = append(kept, sku)
		}
	}
	snap.LiveSKUs = kept
}
