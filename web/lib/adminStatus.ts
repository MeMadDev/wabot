// One derived status per business for the admin panel (ADMIN_UX_AUDIT §3.1): the access
// chip, an optional problem chip and the mode chip. Every admin list and the business page
// read these, so the same shop never shows two different states on two screens. The
// "is WhatsApp live?" rule itself is lib/entitlements.ts.

import type {
  AdminUser,
  AdminWorkspaceDetail,
  AdminWorkspaceEntitlement,
  AdminWorkspaceUsageSummary,
  BotConfig,
  Entitlement,
} from "@/lib/api";
import { isWhatsAppConnected } from "@/lib/api";
import { botModeLabel } from "@/lib/botMode";
import { isAdminGranted, isLiveState, isPetTrial, whatsappPlan } from "@/lib/entitlements";
import { ALL_ACCESS, PET_SHOP_SKU, type ProductSku } from "@/lib/products";
import { dayMonth, daysLeftIST, daysLeftLabel } from "@/lib/pets/format";
import { PET_VERTICAL } from "@/lib/vertical";
import type { StatusTone } from "@/components/StatusBadge";

export type AdminChip = { label: string; tone: StatusTone };

/** The bucket a business falls in, for the list filters and tiles. */
export type AccessKind = "trial" | "live" | "trial_ended" | "plan_ended" | "not_live";

export type AccessSummary = AdminChip & { kind: AccessKind };

/** The WhatsApp AI product's SKU (typed against the catalogue, so a rename breaks the build). */
export const WHATSAPP_SKU: ProductSku = "whatsapp";
/** A Pets trial this close to its end turns the chip to warn and names the days left. */
const TRIAL_WARN_DAYS = 5;
/** Share of the monthly limit that raises the "messages used" warning. */
export const USAGE_WARN_SHARE = 0.9;
const USAGE_WARN_LABEL = `${Math.round(USAGE_WARN_SHARE * 100)}% of messages used`;

/** Shown wherever a workspace has no name yet. */
export const UNNAMED_SHOP = "Unnamed shop";

/** The workspace's trimmed name, else `fallback` (pass "" to tell "no name" apart). */
export function shopName(ws: { name?: string } | null | undefined, fallback: string = UNNAMED_SHOP): string {
  return ws?.name?.trim() || fallback;
}

type ChipBot = Pick<BotConfig, "vertical" | "phone_number_id" | "whatsapp_number" | "disabled" | "admin_paused">;

/** `disabled` is the owner's on/off, `admin_paused` SmartSeller's pause: a bot replies only when neither is set. */
export const botReplies = (b: ChipBot) => isWhatsAppConnected(b) && !b.disabled && !b.admin_paused;

/** Days left on a trial, one rule on every admin screen: IST calendar days to `endsAt`.
 *  The server's `days_left` is used only when there is no end date to count from. */
export function trialDaysLeft(endsAt?: string | null, serverDaysLeft?: number, now: Date = new Date()): number | null {
  return daysLeftIST(endsAt ?? undefined, now) ?? serverDaysLeft ?? null;
}

/** Everything the chips are derived from. */
export interface AccessInput {
  vertical: string;
  entitlements: AdminWorkspaceEntitlement[];
  /** Real customer messages get replies now (the server's go-live rule). */
  whatsappLive: boolean;
  usage?: AdminWorkspaceUsageSummary;
  bots: ChipBot[];
}

/** A business with no workspace yet has no products and no bots: "Not live". */
export function accessInputFor(user?: AdminUser | null, ws?: AdminWorkspaceDetail | null): AccessInput {
  return {
    vertical: ws?.vertical ?? user?.vertical ?? "",
    entitlements: ws?.entitlements ?? [],
    whatsappLive: ws?.whatsapp_live ?? false,
    usage: ws?.usage,
    bots: ws?.bots ?? [],
  };
}

/** The admin rows in the shape lib/entitlements.ts reads. */
const planRows = (ents: AdminWorkspaceEntitlement[]) =>
  ents.map((e) => ({ sku: e.sku, state: e.state, period: e.period, current_period_end: e.ends_at ?? undefined }));

function trialChip(endsAt: string, now: Date): AccessSummary {
  const left = trialDaysLeft(endsAt, undefined, now) ?? 0;
  const soon = left <= TRIAL_WARN_DAYS;
  return {
    kind: "trial",
    label: `Pets trial · ends ${dayMonth(endsAt)}${soon ? ` (${daysLeftLabel(left)})` : ""}`,
    tone: soon ? "warn" : "info",
  };
}

/** The access chip, in the §3.1 order of precedence. */
export function accessSummary(i: AccessInput, now: Date = new Date()): AccessSummary {
  const pet = i.entitlements.find((x) => x.sku === PET_SHOP_SKU);
  const petTrial = !!pet && (pet.source === "trial" || isPetTrial(pet));
  const petEnds = pet?.ends_at ?? "";
  const inPets = i.vertical === PET_VERTICAL;

  if (pet && petTrial && isLiveState(pet.state) && petEnds && new Date(petEnds).getTime() > now.getTime()) {
    return trialChip(petEnds, now);
  }
  if (pet && isLiveState(pet.state) && !petTrial) {
    return pet.state === "past_due"
      ? { kind: "live", label: "Pets · renewal due", tone: "warn" }
      : { kind: "live", label: "Pets · active", tone: "success" };
  }
  // An old Pets row must not hide a live WhatsApp plan on a Products-mode shop.
  const petEnded = !!pet && (pet.state === "canceled" || (petTrial && isLiveState(pet.state)));
  if (pet && petEnded && (inPets || !i.whatsappLive)) {
    return petTrial
      ? { kind: "trial_ended", label: "Pets · trial ended", tone: "muted" }
      : { kind: "not_live", label: "Pets · paused", tone: "muted" };
  }

  const plan = whatsappPlan(planRows(i.entitlements));
  if (plan.via === WHATSAPP_SKU || plan.via === "all_access") {
    if (plan.state === "past_due") return { kind: "live", label: "Renewal due", tone: "warn" };
    const row = i.entitlements.find((x) => x.sku === plan.via);
    const how = plan.via === "all_access" ? ALL_ACCESS.name : row?.source === "paid" ? "paid" : "free (admin)";
    return { kind: "live", label: `WhatsApp live · ${how}`, tone: "success" };
  }
  if (pet?.state === "test") return { kind: "not_live", label: "Pets · setup only", tone: "muted" };
  const lapsed = i.entitlements.find((x) => (x.sku === WHATSAPP_SKU || x.sku === "all_access") && x.state === "canceled" && (x.source === "paid" || PAID_PERIODS.has(x.period)));
  if (lapsed && !i.whatsappLive) {
    const end = dayMonth(lapsed.ends_at ?? undefined);
    return { kind: "plan_ended", label: end ? `Plan ended ${end}` : "Plan ended", tone: "warn" };
  }
  if (i.whatsappLive) return { kind: "live", label: "WhatsApp live", tone: "success" };
  return { kind: "not_live", label: "Not live · test only", tone: "muted" };
}

/** The second chip, only when something is wrong (danger or warn). */
export function problemChip(i: AccessInput): AdminChip | null {
  // Usage only matters while WhatsApp is live: a test-only shop is "blocked" at 0 used.
  const u = i.whatsappLive && i.usage && i.usage.limit > 0 ? i.usage : null;
  if (u && u.used >= u.limit) return { label: "Limit reached", tone: "danger" };
  if (!i.whatsappLive && i.bots.some(botReplies)) return { label: "Number connected, not live", tone: "danger" };
  if (u && u.used >= u.limit * USAGE_WARN_SHARE) return { label: USAGE_WARN_LABEL, tone: "warn" };
  if (i.bots.some((b) => isWhatsAppConnected(b) && b.admin_paused)) return { label: "Bot paused by SmartSeller", tone: "warn" };
  return null;
}

/** Products (muted) / Pets (info), from the workspace vertical. */
export function modeChip(vertical?: string): AdminChip {
  const label = botModeLabel({ vertical: vertical ?? "", phone_number_id: "" });
  return { label, tone: label === "Pets" ? "info" : "muted" };
}

export const ADMIN_PAUSED_LABEL = "Paused by SmartSeller";
export const OWNER_OFF_LABEL = "Off (owner)";

/** A bot's state on the admin lists (§3.4): "Paused by SmartSeller" and/or "Off (owner)" (both
 *  can show), else Replying / No number / Number connected, not live. `live` undefined (a bot
 *  with no workspace) never claims "Replying". */
export function botStateChips(b: ChipBot, live?: boolean): AdminChip[] {
  const off: AdminChip[] = [
    ...(b.admin_paused ? [{ label: ADMIN_PAUSED_LABEL, tone: "warn" as const }] : []),
    ...(b.disabled ? [{ label: OWNER_OFF_LABEL, tone: "muted" as const }] : []),
  ];
  if (off.length) return off;
  if (!isWhatsAppConnected(b)) return [{ label: "No number", tone: "muted" }];
  if (live === false) return [{ label: "Number connected, not live", tone: "danger" }];
  if (live === undefined) return [{ label: "Number connected", tone: "info" }];
  return [{ label: "Replying", tone: "success" }];
}

// ── One product row on the business page (GET /api/admin/workspaces/{id}/products) ──

const PAID_PERIODS = new Set(["monthly", "quarterly", "yearly"]);

export function isPaid(e: Entitlement | undefined): boolean {
  return !!e && PAID_PERIODS.has(e.period ?? "");
}

/** The products endpoint's rows in the shape the shared access chip reads. */
export function toAdminEntitlements(ents: Entitlement[]): AdminWorkspaceEntitlement[] {
  return ents.map((e) => ({
    sku: e.sku,
    state: e.state,
    period: e.period ?? "",
    ends_at: e.current_period_end || null,
    cancel_at_period_end: !!e.cancel_at_period_end,
    source: isPetTrial(e) ? "trial" : isAdminGranted(e) || !e.period ? "admin" : "paid",
  }));
}

/** State line for one product row: "Active · free (admin) · no end date", "Active · paid · renews 3 Jan". */
export function productState(e: Entitlement | undefined): AdminChip {
  if (!e) return { label: "Not added", tone: "muted" };
  const end = dayMonth(e.current_period_end);
  switch (e.state) {
    case "active":
      if (isPaid(e)) return { label: `Active · paid · ${e.cancel_at_period_end ? "ends" : "renews"} ${end || "—"}`, tone: "success" };
      return { label: end ? `Active · free (admin) · ends ${end}` : "Active · free (admin) · no end date", tone: "success" };
    case "past_due":
      return { label: `Renewal due${end ? ` since ${end}` : ""}`, tone: "warn" };
    case "test":
      return { label: "Test only · not live", tone: "info" };
    case "canceled":
      return isPaid(e) ? { label: end ? `Plan ended ${end}` : "Plan ended", tone: "warn" } : { label: "Turned off", tone: "muted" };
    default:
      return { label: "Not added", tone: "muted" };
  }
}
