// SmartSeller Pets free trial — the ONE copy source for the request form, the Early access
// card, the trial banner and Billing's Pets row (PET_TRIAL_PLAN §4 + §8; §8 wins). The owner
// requests, an admin grants with an end date, every feature is included. No ₹ amounts.
import type { TrialRequest } from "@/lib/petApi";
import type { PetEntitlement } from "@/lib/petApi";
import type { PetFeatureStatus } from "@/lib/pets";
import { dateIST, daysLeftLabel, isIndianMobile, localDigits } from "./format";

export const TRIAL_LIMITS = { shopName: 80, city: 60, note: 500 } as const;

/** Days left at which the trial banner turns into a warning. */
export const TRIAL_WARN_DAYS = 5;

export const TRIAL_COPY = {
  request: "Request free trial",
  sending: "Sending…",
  askMoreTime: "Ask for more time",
  talk: "Talk to us",
  formTitle: "Request a free trial",
  fields: {
    shopName: "Shop name",
    city: "City",
    phone: "WhatsApp number",
    note: "Anything we should know? (optional)",
  },
  errors: {
    shopName: "Enter your shop name.",
    city: "Enter your city.",
    phone: "Check the WhatsApp number — 10 digits starting with 6–9.",
    rateLimited: "Too many tries — please try again in a while.",
    notPetShop: "This request is only for pet shops. Contact us and we'll help.",
    network: "Couldn't send your request. Check your internet and try again.",
  },
  /** The Early access card's headline per stage (its eyebrow is the stage label). */
  none: {
    title: "Try SmartSeller Pets free",
    body: "Counter bills on WhatsApp, pet profiles, reminders and WhatsApp replies. Tell us about your shop and we'll switch on a free trial with every feature. No payment needed.",
  },
  open: { title: "We've got your request", after: "Your WhatsApp setup works meanwhile." },
  moreTime: {
    title: "We've got your request for more time",
    formBody: "Tell us how the trial went and what you need. We'll get back to you on WhatsApp.",
  },
  ended: {
    title: (date: string) => `Your free trial ended on ${date}`,
    body: "Your bills are in Orders and your customers are saved. Pet tools are switched off for now. Talk to us to keep going.",
  },
  paused: {
    title: "Your pet tools are paused",
    body: "Your bills are in Orders and your customers are saved. Talk to us to turn the pet tools back on.",
  },
  plansHeader: "SmartSeller Pets starts with a free trial. Its price isn't out yet.",
  planSub: "Counter bills on WhatsApp, pet profiles, reminders and WhatsApp replies. One price for everything.",
  whatsappIncluded: (date: string) => `Included in your free trial until ${date}`,
  whatsappIncludedActive: "Included in SmartSeller Pets",
  /** Billing's subscription card in pet mode before anything is switched on. */
  subscriptionNone: { title: "SmartSeller Pets", sub: "Ask for a free trial to switch on every feature, WhatsApp replies included." },
  subscriptionRequested: (date: string) => ({
    title: `SmartSeller Pets — request sent on ${date}`,
    sub: "We'll switch on your free trial and tell you here.",
  }),
  /** Today's WhatsApp card when SmartSeller Pets is off and no WhatsApp plan of its own. */
  whatsappPaused: (trial: boolean) =>
    trial ? "WhatsApp replies are paused with your trial." : "WhatsApp replies are paused while your pet tools are off.",
  /** Billing's message card while WhatsApp isn't live yet in pet mode. */
  messagesNotLive: "WhatsApp replies start with your free trial. Test chat is free and doesn't count.",
} as const;

/** Where a shop stands with SmartSeller Pets — one rule for every owner screen. */
export type PetTrialStage =
  | "none" // nothing granted, nothing asked
  | "requested" // a first request is open
  | "more_time" // the trial ended and a request for more time is open
  | "trial" // free trial running
  | "setup" // `test`: screens work, bills save, nothing sends
  | "active" // on with no end date (or in grace)
  | "trial_ended" // canceled trial row
  | "ended"; // canceled, not a trial

export function petTrialStage(entitlement: PetEntitlement, period: string, request: TrialRequest | null): PetTrialStage {
  const open = request?.status === "open";
  if (entitlement === "active" || entitlement === "past_due") return period === "trial" ? "trial" : "active";
  if (open) return entitlement === "canceled" && period === "trial" ? "more_time" : "requested";
  if (entitlement === "test") return "setup";
  if (entitlement === "canceled") return period === "trial" ? "trial_ended" : "ended";
  return "none";
}

/** Each stage as one pill label + one status line — read by Billing's Pets row, Settings'
 *  summary, the subscription card and the Early access card's eyebrow. */
export const TRIAL_STAGE: Record<PetTrialStage, { label: string; status: PetFeatureStatus; line: (c: { ends: string; requested: string }) => string }> = {
  none: { label: "Free trial available", status: "early", line: () => "Try every feature free. No payment needed." },
  requested: {
    label: "Request sent",
    status: "early",
    line: (c) => `Request sent on ${c.requested}. We'll switch on your free trial soon.`,
  },
  more_time: {
    label: "More time asked",
    status: "early",
    line: (c) =>
      `${c.ends ? `Your free trial ended on ${c.ends}. ` : ""}You asked for more time on ${c.requested}. We'll get back to you on WhatsApp.`,
  },
  trial: {
    label: "Free trial",
    status: "live",
    line: (c) => `Everything is on until ${c.ends}, including WhatsApp replies and receipts.`,
  },
  active: { label: "Active", status: "live", line: () => "Everything is on, including WhatsApp replies and receipts." },
  setup: { label: "Setup mode", status: "early", line: () => "Bills save. Receipts start when your free trial begins." },
  trial_ended: {
    label: "Trial ended",
    status: "later",
    line: (c) => `Your free trial ended on ${c.ends}. Your bills and customers are saved.`,
  },
  ended: { label: "Paused", status: "later", line: () => "Your pet tools are paused. Your bills and customers are saved — talk to us." },
};

/** The banner on pet screens while a free trial runs. `ownWhatsApp` = the shop has its own
 *  live WhatsApp plan, so replies don't stop with the trial. `short` = the same line without
 *  the closing "Talk to us" sentence, for a header that puts a "Talk to us" link after it. */
export function trialBanner(endsAt: string, daysLeft: number, ownWhatsApp: boolean): { warn: boolean; text: string; short: string } {
  const date = dateIST(endsAt);
  if (daysLeft > TRIAL_WARN_DAYS) {
    const text = ownWhatsApp
      ? `Free trial — everything is on until ${date}.`
      : `Free trial — everything is on until ${date}, including WhatsApp replies.`;
    return { warn: false, text, short: text };
  }
  const short = `Your free trial ends on ${date} (${daysLeftLabel(daysLeft)}). After that, pet tools${ownWhatsApp ? "" : " and WhatsApp replies"} stop.`;
  return { warn: true, text: `${short} Talk to us to keep going.`, short };
}

export type TrialForm = { shopName: string; city: string; phone: string; note: string };
export type TrialFormErrors = Partial<Record<"shopName" | "city" | "phone", string>>;

/** Mirrors the server's cleaner (internal/trial): (1) tags go whole — a "<" starts a tag
 *  unless whitespace or a digit follows ("5 < 6", "<3" stay); a tag runs to the next ">"
 *  or the end; a stray ">" stays. (2) Whitespace becomes a space; other control characters
 *  (C0, DEL, C1) go. (3) Spaces collapse, ends trimmed. Lengths are counted after it. */
export function cleanTrialText(v: string): string {
  return v
    .replace(/<(?![\s\d])[^>]*(?:>|$)/g, "")
    .replace(/\s/g, " ")
    // eslint-disable-next-line no-control-regex
    .replace(/[\u0000-\u001F\u007F-\u009F]/g, "")
    .replace(/ +/g, " ")
    .trim();
}

/** Length in code points, as the server counts it. */
const codePoints = (s: string) => [...s].length;

/** Mirrors the server: shop name 1–80, city 1–60, an Indian mobile (10 digits, 6–9 first).
 *  The note's 500 cap is held by the field itself. */
export function validateTrialForm(f: TrialForm): TrialFormErrors {
  const e: TrialFormErrors = {};
  const shop = cleanTrialText(f.shopName);
  const city = cleanTrialText(f.city);
  if (!shop || codePoints(shop) > TRIAL_LIMITS.shopName) e.shopName = TRIAL_COPY.errors.shopName;
  if (!city || codePoints(city) > TRIAL_LIMITS.city) e.city = TRIAL_COPY.errors.city;
  if (!isIndianMobile(localDigits(f.phone))) e.phone = TRIAL_COPY.errors.phone;
  return e;
}
