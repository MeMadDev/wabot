// Counter bill draft model (PET_MODE_PLAN App. B §4, limits §10). Pure functions + the
// device-local memory (recent items, payment, language, the unsent bill). The client
// total is an ESTIMATE shown before Send; the server prices every bill.
import { formatINR } from "@/lib/api";
import { moneyOrFree } from "./format";
import type { Bill, BillPayment, NewBill, NewBillItem } from "@/lib/petApi";

export const BILL_LIMITS = {
  lines: 50,
  quickItems: 10,
  qty: 999,
  maxUnitPaise: 100_000_000, // ₹10,00,000
  name: 80,
  recent: 12,
  session: 5,
} as const;

export type ReceiptLanguage = "en" | "hinglish";

/** One line on the ticket. `pet`: undefined = the bill's pet, null = no pet, id = that pet. */
export interface DraftLine {
  key: string;
  product_id?: number;
  name: string;
  qty: number;
  /** Catalogue price (paise) or null when the product has no usable price. Quick items: unused. */
  catalogPaise: number | null;
  /** Price for this bill only (catalogue lines) or the quick item's price. */
  overridePaise?: number;
  quick: boolean;
  pet?: string | null;
}

export interface DraftSnapshot {
  phone: string; // 10-digit local part
  phoneText?: string; // what the counter typed (shown as typed unless it's a mobile)
  name: string;
  lines: DraftLine[];
  payment: BillPayment;
  language: ReceiptLanguage;
  consent: boolean;
  billPet: string | null;
}

export function newKey(): string {
  return crypto.randomUUID();
}

export function lineKey(): string {
  return crypto.randomUUID().slice(0, 8);
}

export function unitPaise(l: DraftLine): number | null {
  return l.overridePaise ?? (l.quick ? null : l.catalogPaise);
}

export function unpricedCount(lines: DraftLine[]): number {
  return lines.filter((l) => unitPaise(l) == null).length;
}

/** Sum of the priced lines (null when any line still needs a price). */
export function estimatePaise(lines: DraftLine[]): number | null {
  let sum = 0;
  for (const l of lines) {
    const u = unitPaise(l);
    if (u == null) return null;
    sum += u * l.qty;
  }
  return sum;
}

/** The estimate's price text: null → "Set price", 0 → "Free", else ₹ (client estimate only). */
export function paiseLabel(p: number | null): string {
  if (p == null) return "Set price";
  return moneyOrFree(p, formatINR(p));
}

/** Why another line can't be added (null = it can). Products already on the bill can
 *  still be incremented at the line limit. */
export const LIMIT_COPY = {
  lines: `A bill can have up to ${BILL_LIMITS.lines} items.`,
  quick: `Up to ${BILL_LIMITS.quickItems} new items per bill.`,
  maxPrice: `The most a line can cost is ${formatINR(BILL_LIMITS.maxUnitPaise)}.`,
} as const;

/** `<`, `>` and control characters are stripped by the server too; mirror it on input. */
export function cleanName(s: string): string {
  // eslint-disable-next-line no-control-regex
  return s.replace(/[<>\u0000-\u001f\u007f]/g, "").slice(0, BILL_LIMITS.name);
}

/** What still blocks Send, in the spec's priority order (null = ready). */
export function missingHint(phone: string, lines: DraftLine[]): string | null {
  if (phone.length < 10) return "Add the customer's phone number";
  if (!lines.length) return "Add at least one item";
  const n = unpricedCount(lines);
  if (n) return `Set a price for ${n} ${n === 1 ? "item" : "items"}`;
  return null;
}

export function buildBill(d: DraftSnapshot, key: string, opts: { newCustomer: boolean; askConsent: boolean }): NewBill {
  const items: NewBillItem[] = d.lines.map((l) => {
    const pet = l.pet === undefined ? d.billPet : l.pet;
    const petPart = pet ? { pet_id: pet } : {};
    // A price is sent only when the counter set one; never a made-up 0.
    const pricePart = l.overridePaise != null ? { unit_price_paise: l.overridePaise } : {};
    if (l.quick || l.product_id == null) {
      return { name: l.name, qty: l.qty, ...pricePart, ...petPart };
    }
    return { product_id: l.product_id, qty: l.qty, ...pricePart, ...petPart };
  });
  const body: NewBill = {
    phone: `+91 ${d.phone}`,
    payment: d.payment,
    idempotency_key: key,
    language: d.language,
    items,
  };
  const name = d.name.trim();
  if (opts.newCustomer && name) body.name = name;
  if (opts.askConsent && d.consent) body.reminders_consent = true;
  return body;
}

// ── Device memory ───────────────────────────────────────────────────────────

const RECENT_KEY = "ss-pet-recent-items";
const PAYMENT_KEY = "ss-pet-payment";
const LANG_KEY = "ss-pet-receipt-lang";
const PENDING_KEY = "ss-pet-pending-bill";
const SESSION_KEY = "ss-pet-session-bills";

function read<T>(store: Storage | undefined, key: string, fallback: T): T {
  try {
    const raw = store?.getItem(key);
    return raw ? (JSON.parse(raw) as T) : fallback;
  } catch {
    return fallback;
  }
}

function write(store: Storage | undefined, key: string, value: unknown) {
  try {
    if (value === null) store?.removeItem(key);
    else store?.setItem(key, JSON.stringify(value));
  } catch {
    /* private mode / quota: memory is a convenience only */
  }
}

const local = () => (typeof window === "undefined" ? undefined : window.localStorage);
const session = () => (typeof window === "undefined" ? undefined : window.sessionStorage);

/** "Recent on this phone": product ids, most recent first. */
export function loadRecent(): number[] {
  const v = read<unknown>(local(), RECENT_KEY, []);
  return Array.isArray(v) ? v.filter((x): x is number => typeof x === "number") : [];
}

export function pushRecent(ids: number[]) {
  const next = [...new Set([...ids, ...loadRecent()])].slice(0, BILL_LIMITS.recent);
  write(local(), RECENT_KEY, next);
}

export function loadPayment(): BillPayment {
  const v = read<string>(local(), PAYMENT_KEY, "cash");
  return v === "upi" || v === "due" ? v : "cash";
}

export function savePayment(p: BillPayment) {
  write(local(), PAYMENT_KEY, p);
}

export function loadLanguage(): ReceiptLanguage {
  return read<string>(local(), LANG_KEY, "en") === "hinglish" ? "hinglish" : "en";
}

export function saveLanguage(l: ReceiptLanguage) {
  write(local(), LANG_KEY, l);
}

/** A bill whose outcome is unknown (network / 5xx): kept for this tab so a reload still
 *  offers "Try again" with the SAME idempotency key. */
export interface PendingBill {
  body: NewBill;
  snapshot: DraftSnapshot;
}

export function loadPending(): PendingBill | null {
  const v = read<PendingBill | null>(session(), PENDING_KEY, null);
  return v && v.body?.idempotency_key && v.snapshot ? v : null;
}

export function savePending(p: PendingBill | null) {
  write(session(), PENDING_KEY, p);
}

/** The session's "Just now" strip (newest first). */
export function loadSessionBills(): Bill[] {
  const v = read<unknown>(session(), SESSION_KEY, []);
  return Array.isArray(v) ? (v as Bill[]).filter((b) => b && typeof b.id === "string").slice(0, BILL_LIMITS.session) : [];
}

export function saveSessionBills(bills: Bill[]) {
  write(session(), SESSION_KEY, bills.slice(0, BILL_LIMITS.session));
}
