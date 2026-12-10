// Owned-channel derivation — the single source of truth for "what did this
// workspace subscribe to" (R1). Both the Sidebar (which pillars to light) and
// the dashboard activation checklist (which journey to show) derive from this
// exact rule, so a WhatsApp-only user never sees a website-first flow.

import type { Entitlement } from "@/lib/api";
import { PET_SHOP_SKU } from "@/lib/products";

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
  // SmartSeller Pets has one price that includes WhatsApp replies.
  if (whatsappPlan(entitlements).via === PET_SHOP_SKU) set.add("whatsapp");
  return set;
}

// ── "Is WhatsApp live?" — the one rule on the web ───────────────────────────────
// Mirror of products.Satisfies(whatsapp) on the server: a live whatsapp, all_access
// or pet_shop row lets real WhatsApp messages flow. Every screen that shows a
// WhatsApp go-live state reads it from whatsappPlan(), never from a raw sku check.

type Row = Pick<Entitlement, "sku" | "state" | "period" | "current_period_end">;

/** Real sends are allowed in this state (active, or past_due = grace). */
export function isLiveState(state: string | undefined): boolean {
  return state === "active" || state === "past_due";
}

/** A pet_shop row that is a free trial: running (`active`) or ended (`canceled`). */
export function isPetTrial(e: Pick<Entitlement, "period"> | undefined): boolean {
  return e?.period === "trial";
}

/** Granted by an admin: active with no billing period and no end date (no payment). */
export function isAdminGranted(e: Pick<Entitlement, "state" | "period" | "current_period_end"> | undefined): boolean {
  return !!e && e.state === "active" && !e.period && !e.current_period_end;
}

export type WhatsAppPlan = {
  /** The effective WhatsApp state: a live covering row wins, else the whatsapp row's own. */
  state: "none" | Entitlement["state"];
  /** Which product makes WhatsApp live (null when it isn't). */
  via: "all_access" | "whatsapp" | typeof PET_SHOP_SKU | null;
  /** Set when WhatsApp is live only through a SmartSeller Pets free trial: its end date. */
  trialEndsAt?: string;
};

export function whatsappPlan(entitlements: readonly Row[]): WhatsAppPlan {
  const row = (sku: string) => entitlements.find((e) => e.sku === sku);
  const all = row("all_access");
  if (all && isLiveState(all.state)) return { state: all.state, via: "all_access" };
  const wa = row("whatsapp");
  if (wa && isLiveState(wa.state)) return { state: wa.state, via: "whatsapp" };
  const pet = row(PET_SHOP_SKU);
  if (pet && isLiveState(pet.state)) {
    return { state: pet.state, via: PET_SHOP_SKU, trialEndsAt: isPetTrial(pet) ? pet.current_period_end : undefined };
  }
  return { state: wa?.state ?? "none", via: null };
}

export function whatsappLive(entitlements: readonly Row[]): boolean {
  return whatsappPlan(entitlements).via !== null;
}
