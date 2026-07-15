// Owned-channel derivation — the single source of truth for "what did this
// workspace subscribe to" (R1). Both the Sidebar (which pillars to light) and
// the dashboard activation checklist (which journey to show) derive from this
// exact rule, so a WhatsApp-only user never sees a website-first flow.

import type { Entitlement } from "@/lib/api";

// deriveOwned turns the workspace's entitlements into the set of owned SKUs.
// An sku is owned when its state is test / active / past_due. An all_access
// entitlement that is active or past_due (NOT test) additionally unlocks the
// three per-pillar SKUs it bundles.
export function deriveOwned(entitlements: Entitlement[]): Set<string> {
  const set = new Set<string>();
  const hasAll = entitlements.some(
    (e) => e.sku === "all_access" && (e.state === "active" || e.state === "past_due"),
  );
  entitlements.forEach((e) => {
    if (e.state === "active" || e.state === "past_due" || e.state === "test") set.add(e.sku);
  });
  if (hasAll) ["website", "whatsapp", "reviews"].forEach((s) => set.add(s));
  return set;
}
