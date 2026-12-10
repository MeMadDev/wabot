// The ONE copy map for counter-bill receipts (PET_MODE_PLAN App. B §4.7): every receipt
// status → chip label + tone, every reason → owner copy + optional fix link. Today, the
// bill screen, the bill sheet and the toast all read from here. Codes come from
// docs/reference/PET_API.md (not-queued reasons + worker codes) and
// internal/scheduler/worker.go (Reason* constants).
import type { Bill, BillReceipt, ReceiptStatus } from "@/lib/petApi";
import { timeIST } from "./format";

export type ReceiptTone = "neutral" | "success" | "warn" | "danger";

export const RECEIPT_CHIP: Record<ReceiptStatus, { label: string; tone: ReceiptTone }> = {
  queued: { label: "On its way", tone: "neutral" },
  sending: { label: "Sending", tone: "neutral" },
  sent: { label: "Sent", tone: "success" },
  delayed: { label: "Delayed", tone: "warn" },
  failed: { label: "Didn't go out", tone: "danger" },
  cancelled: { label: "Not sent", tone: "neutral" },
  not_queued: { label: "Not sent", tone: "warn" },
};

/** A ₹0 bill (all items free): saved, and no receipt on purpose — never a failure. */
export const ZERO_TOTAL = "zero_total";

/** Chip for a receipt: a reason can override the status chip (a free bill reads "No
 *  receipt", neutral); an unknown future status is never a blank pill. */
export function receiptChip(status: string, reason?: string): { label: string; tone: ReceiptTone } {
  if (reason === ZERO_TOTAL) return { label: "No receipt", tone: "neutral" };
  return RECEIPT_CHIP[status as ReceiptStatus] ?? { label: "Not sent", tone: "warn" };
}

/** Terminal = polling can stop. `delayed` retries, so it isn't. */
export function receiptSettled(status: string): boolean {
  return status === "sent" || status === "failed" || status === "cancelled" || status === "not_queued";
}

/** Nothing more will change for this bill's receipt: it's terminal, the bill was undone,
 *  or there is no receipt to wait for. */
export function billSettled(b: Pick<Bill, "status" | "receipt">): boolean {
  return b.status === "cancelled" || !b.receipt || receiptSettled(b.receipt.status);
}

/** Mirrors petshop.ReceiptOnItsWay: queued / sending / sent. */
export function receiptOnItsWay(status: string): boolean {
  return status === "queued" || status === "sending" || status === "sent";
}

/** A link, the shop's own "Connect WhatsApp" card (resolved by the renderer), or a local
 *  "focus the phone field" button. */
export type ReceiptAction = { label: string; href: string } | { label: string; connectWhatsApp: true } | { label: string; focusPhone: true };

export type ReasonCopy = { copy: string; action?: ReceiptAction };

/** Server receipt caps (PET_API decision 11) and the stale cut-off (decision 10). */
const SHOP_DAILY_RECEIPTS = 500;
const PHONE_DAILY_RECEIPTS = 5;
const STALE_HOURS = 6;
const SETTINGS_RECEIPTS = "/settings#pet-receipts";

const GO_LIVE: ReceiptAction = { label: "Go live", href: "/billing" };
/** Where every "connect your number" message points (receipts and the consent ask). */
export const CONNECT_WHATSAPP = { label: "Connect WhatsApp", connectWhatsApp: true } as const;
const ADD_MESSAGES: ReceiptAction = { label: "Add messages", href: "/billing" };
const GENERIC: ReasonCopy = { copy: "The receipt didn't go out. Bill saved." };

export const RECEIPT_REASONS: Record<string, ReasonCopy> = {
  // Not queued at create (stored with the bill).
  pet_shop_not_live: { copy: "Receipts start once your pet tools are switched on. Bill saved." },
  whatsapp_not_live: { copy: "WhatsApp isn't live on your account yet, so no receipt went. Bill saved.", action: GO_LIVE },
  quota_exhausted: { copy: "This month's WhatsApp messages are used up. Bill saved.", action: ADD_MESSAGES },
  opted_out: { copy: "This customer has stopped WhatsApp messages from your shop. Bill saved, no receipt sent." },
  whatsapp_not_connected: {
    copy: "Connect your Pets WhatsApp number to send receipts. Bill saved.",
    action: CONNECT_WHATSAPP,
  },
  not_indian_mobile: {
    copy: "Receipts go only to Indian mobile numbers (10 digits starting with 6–9). Bill saved.",
    action: { label: "Check number", focusPhone: true },
  },
  shop_name_missing: { copy: "Add your shop name so receipts can go out. Bill saved.", action: { label: "Add shop name", href: "/settings" } },
  template_not_approved: {
    copy: "WhatsApp is still approving your receipt message. Bill saved.",
    action: { label: "Check status", href: SETTINGS_RECEIPTS },
  },
  receipt_cap: { copy: `Your shop has sent ${SHOP_DAILY_RECEIPTS} receipts today — that's the daily limit. Receipts start again tomorrow. Bill saved.` },
  [ZERO_TOTAL]: { copy: "Free bill — no receipt sent." },
  phone_throttle: { copy: `This number already got ${PHONE_DAILY_RECEIPTS} receipts today, so we didn't send another. Bill saved.` },
  // Worker codes (later states).
  quota_blocked: { copy: "Messages ran out before this receipt could go. Bill saved.", action: ADD_MESSAGES },
  meta_131049: { copy: "WhatsApp held this receipt back so this person doesn't get too many business messages. Bill saved." },
  meta_131049_retry_exhausted: { copy: "WhatsApp held this receipt back so this person doesn't get too many business messages. Bill saved." },
  receipt_stale: { copy: `Couldn't send within ${STALE_HOURS} hours, so we didn't send it late. Bill saved.` },
  bill_voided: { copy: "This bill was undone, so no receipt was sent." },
  delivery_failed: { copy: "WhatsApp couldn't deliver this receipt. Check the number with the customer." },
  send_failed: GENERIC,
  // Worker codes the design spec didn't list (internal/scheduler/worker.go).
  not_entitled: { copy: "Receipts stopped because your pet tools were switched off. Bill saved." },
  vertical_off: { copy: "Receipts stopped because pet tools are off for your shop. Bill saved." },
  template_unavailable: {
    copy: "Your receipt message isn't approved on WhatsApp right now. Bill saved.",
    action: { label: "Check status", href: SETTINGS_RECEIPTS },
  },
  no_phone: { copy: "There was no number to send the receipt to. Bill saved." },
  interrupted: { copy: "We couldn't confirm this receipt went out, so we didn't try again. It may have reached them. Bill saved." },
  // Receipt state used as the key when there is no reason (GET /today receipts_not_out).
  failed: GENERIC,
  cancelled: { copy: "The receipt was not sent. Bill saved." },
  not_queued: GENERIC,
  delayed: { copy: "Receipt is taking a little longer. We'll try again shortly." },
};

/** Copy for a receipt that isn't on its way (or is delayed). Null when there's nothing to explain. */
export function receiptReason(r: BillReceipt | undefined, billStatus?: string): ReasonCopy | null {
  if (!r) return null;
  if (r.status === "delayed") {
    const at = timeIST(r.due_at);
    return { copy: at ? `Receipt is taking a little longer. We'll try again at ${at}.` : RECEIPT_REASONS.delayed.copy };
  }
  if (receiptOnItsWay(r.status)) return null;
  if (billStatus === "cancelled" && (!r.reason || r.reason === "bill_voided")) return RECEIPT_REASONS.bill_voided;
  return RECEIPT_REASONS[r.reason ?? ""] ?? RECEIPT_REASONS[r.status] ?? GENERIC;
}

/** Copy keyed by a /today receipts_not_out key (a reason, or a receipt state). */
export function reasonCopy(key: string): ReasonCopy {
  return RECEIPT_REASONS[key] ?? GENERIC;
}

/** The same copy without the "Bill saved" reassurance — for Today's grouped card, whose
 *  heading already says the bills are saved. */
export function reasonCopyShort(key: string): ReasonCopy {
  const r = reasonCopy(key);
  return { ...r, copy: r.copy.replace(/\s*Bill saved(, no receipt sent)?\./g, "").trim() };
}

/** "1 bill" / "3 bills" (Today's not-sent groups). */
export function billsCount(n: number): string {
  return `${n.toLocaleString("en-IN")} ${n === 1 ? "bill" : "bills"}`;
}

/** The toast's second line while a fresh receipt is pending. */
export function receiptProgressLine(r: BillReceipt): string {
  switch (r.status) {
    case "queued":
      return "Receipt goes on WhatsApp in a few seconds.";
    case "sending":
      return "Sending the receipt on WhatsApp…";
    case "sent":
      return "Receipt sent on WhatsApp.";
    default:
      return receiptReason(r)?.copy ?? GENERIC.copy;
  }
}

// ── Toast, undo and consent lines (the bill screen) ─────────────────────────

export const TOAST_COPY = {
  replayed: "This bill was already saved.",
  undone: "Nothing was sent.",
  undoneRestored: "Nothing was sent. It's back in the form to fix.",
  undoNetwork: "Couldn't undo — check your internet and try again.",
  /** 409 undo_expired after the receipt had started going out. */
  tooLate: "Too late to undo — the receipt is already on its way. You can cancel the bill in Orders.",
  /** 409 undo_expired for a bill whose receipt never queued. */
  tooLateNoReceipt: "Too late to undo — cancel it in Orders. No receipt was sent.",
  consentLocked: "They stopped reminders themselves, so we didn't turn them on.",
  consentOn: "Reminders: on",
} as const;

/** The late-undo line, by the receipt's state. */
export function tooLateCopy(r: BillReceipt | undefined): string {
  return r?.status === "not_queued" || r?.status === "cancelled" ? TOAST_COPY.tooLateNoReceipt : TOAST_COPY.tooLate;
}

// ── Setup banners (what stands between a bill and its receipt) ──────────────

export const SETUP_COPY = {
  setupTitle: "Setup mode",
  setup: "Bills save and customers are added. Receipts start when your free trial begins.",
  setupShort: "Setup mode — bills save. Receipts start when your free trial begins.",
  connectTitle: "Connect your WhatsApp number",
  connect: "Receipts go from your shop's own WhatsApp number.",
  approvingTitle: "WhatsApp is approving your receipt message",
  approving: "Bills save now. Receipts start as soon as WhatsApp approves it — usually within a day.",
  rejectedTitle: "WhatsApp didn't approve your receipt message",
  rejected: "Bills save, but receipts can't go out until it's approved.",
  submitTitle: "Turn on WhatsApp receipts",
  submit: "Send the receipt message to WhatsApp for approval once. It takes a minute.",
  shopNameTitle: "Add your shop name",
  shopName: "It prints on every WhatsApp receipt. Receipts can't go out without it.",
  settingsHref: SETTINGS_RECEIPTS,
} as const;

/** A live bill whose receipt isn't on its way (the "didn't go out" rule). */
export function billReceiptMissed(b: Pick<Bill, "status" | "receipt">): boolean {
  return b.status !== "cancelled" && b.receipt?.reason !== ZERO_TOTAL && !receiptOnItsWay(b.receipt?.status ?? "");
}

/** Today's Receipts tile foot for free bills (neither sent nor "didn't go out"). */
export function freeBillsLine(n: number): string {
  return `${n.toLocaleString("en-IN")} free ${n === 1 ? "bill" : "bills"}, no receipt needed`;
}
