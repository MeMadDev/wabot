// Typed client for the pet shop API (/api/pet/*). Contract: docs/reference/PET_API.md.
// Kept out of lib/api.ts on purpose (PET_MODE_PLAN S1); shares its authed req() helper.
// Money: every *_paise field has a pre-formatted rupee string beside it — show those.
import { req, type ApiError } from "./api";
import { isVertical, verticalActivatedKey, type Vertical } from "./vertical";

/** The workspace's pet_shop entitlement state ("" = none). */
export type PetEntitlement = "" | "test" | "active" | "past_due" | "canceled";

/** GET /api/pet/status — answers for every workspace. */
export interface PetStatus {
  /** "pet_shop" = pet mode (the look + nav); "" = the standard CRM. */
  vertical: string;
  /** Pet mode is on (same fact as vertical === "pet_shop"). */
  enabled: boolean;
  entitlement: PetEntitlement;
  /** Sends possible (entitlement active / past_due; a live WhatsApp plan is still needed per send). */
  live: boolean;
  /** POST /api/pet/activate would turn pet mode on (vertical is ""). */
  can_activate: boolean;
  /** Admin grant (test / active / past_due): the pet tools are usable. */
  granted: boolean;
  /** "trial" when the entitlement is a free trial, running (`active`) or ended (`canceled`). */
  period: "" | "trial";
  /** The trial's end (RFC 3339); "" unless `period` is "trial". */
  ends_at: string;
}

export function getPetStatus(): Promise<PetStatus> {
  return req<PetStatus>("/api/pet/status");
}

/** POST /api/pet/activate — turns pet mode (the look) on: '' → pet_shop only, idempotent,
 *  ungated. Never grants the tools. 409 `vertical_conflict` when another vertical is set;
 *  409 `admin_switch_required` when the workspace already has Products data (a bot,
 *  products or orders): only the admin can switch it. */
export function activatePet(): Promise<PetStatus> {
  return req<PetStatus>("/api/pet/activate", { method: "POST" });
}

/** GET /api/pet/trial-request — the workspace's latest free-trial request (any workspace). */
/** A free-trial request as the owner filed it (GET/POST /api/pet/trial-request, and
 *  `open_request` on the admin pet payload). */
export interface TrialRequest {
  id: string;
  status: "open" | "approved" | "declined";
  shop_name: string;
  city: string;
  whatsapp_phone: string; // normalised, 91XXXXXXXXXX
  note: string;
  created_at: string;
}

export async function getTrialRequest(): Promise<TrialRequest | null> {
  return (await req<{ request: TrialRequest | null }>("/api/pet/trial-request")).request ?? null;
}

export type NewTrialRequest = { shop_name: string; city: string; whatsapp_phone: string; note?: string };

/** POST /api/pet/trial-request — 400 `invalid`, 409 `request_open` / `already_on`,
 *  429 `rate_limited`. Never changes the vertical or any entitlement. */
export async function postTrialRequest(body: NewTrialRequest): Promise<TrialRequest> {
  return (await req<{ request: TrialRequest }>("/api/pet/trial-request", { method: "POST", body: JSON.stringify(body) })).request;
}

/** 409 code: the workspace has Products data, so only the admin can switch it to Pets. */
export const ADMIN_SWITCH_REQUIRED = "admin_switch_required";

/** "activated" = pet mode is on now; "settled" = nothing more to do (no hint, already done,
 *  another vertical, or no pet API); "retry" = transient, try again on a later load;
 *  "needs_admin" = 409 `admin_switch_required`, `message` is the server's text for the owner
 *  (not settled: once the admin switches the workspace, the vertical is set and it stops). */
export type SignupVerticalOutcome = {
  outcome: "activated" | "settled" | "retry" | "needs_admin";
  vertical: Vertical | null;
  message?: string;
};

/** Per-user flag: the owner dismissed the "ask support to switch to Pets" banner. */
export const adminSwitchDismissedKey = (userId: string) => `ss-admin-switch-dismissed-${userId}`;

/** A signup from the pets landing stored `user_metadata.vertical`. Once per user, turn that
 *  vertical's look on (POST /api/pet/activate — pet_shop is the only vertical today). The
 *  server only ever sets an empty vertical, so a spoofed hint gets the look and nothing else.
 *  `timeoutMs` caps the wait (login); the request itself is idempotent, so a late success
 *  followed by a VerticalBootstrap retry is harmless. Never touches entitlements. */
export async function activateSignupVertical(
  user: { id: string; user_metadata?: Record<string, unknown> } | null | undefined,
  timeoutMs?: number,
): Promise<SignupVerticalOutcome> {
  const v = user?.user_metadata?.vertical;
  if (!user || !isVertical(v)) return { outcome: "settled", vertical: null };
  const key = verticalActivatedKey(user.id);
  try {
    if (localStorage.getItem(key)) return { outcome: "settled", vertical: null };
    // The owner read the "ask support" message: only the admin's switch is left, which sets
    // the vertical server-side, so stop asking.
    if (localStorage.getItem(adminSwitchDismissedKey(user.id))) return { outcome: "settled", vertical: null };
  } catch {
    /* storage blocked: activating again is harmless */
  }
  const setFlag = () => {
    try {
      localStorage.setItem(key, "1");
    } catch {
      /* ignore */
    }
  };
  try {
    const call = activatePet();
    if (timeoutMs) {
      let timer: ReturnType<typeof setTimeout> | undefined;
      await Promise.race([
        call,
        new Promise((_, reject) => {
          timer = setTimeout(() => reject(new Error("timeout")), timeoutMs);
        }),
      ]).finally(() => clearTimeout(timer));
    } else {
      await call;
    }
    setFlag();
    return { outcome: "activated", vertical: v };
  } catch (e) {
    const err = e as ApiError;
    if (err.code === ADMIN_SWITCH_REQUIRED) {
      return { outcome: "needs_admin", vertical: null, message: err.message };
    }
    // 409 vertical_conflict: another vertical is set — leave it. 404: no pet API (file-store mode).
    const status = err.status;
    if (status === 409 || status === 404) {
      setFlag();
      return { outcome: "settled", vertical: null };
    }
    return { outcome: "retry", vertical: null };
  }
}

// ── Pets + pet parents ──────────────────────────────────────────────────────

export type PetSpecies = "dog" | "cat" | "other" | "";
export type PetLifeStatus = "active" | "in_memory" | "archived";

export interface Pet {
  id: string;
  workspace_id: string;
  customer_profile_id: string;
  kind: "pet";
  name: string;
  species: PetSpecies;
  breed: string;
  birthday: string; // YYYY-MM-DD or ""
  status: PetLifeStatus;
  attrs: Record<string, unknown>;
  created_at: string;
  updated_at: string;
}

export type RemindersStatus = "granted" | "revoked" | "not_asked";
export type ConsentSource = "customer_tap" | "counter_verbal" | "stop_keyword" | "customer_start" | "owner";

export interface RemindersConsent {
  status: RemindersStatus;
  source?: ConsentSource;
  captured_at?: string;
}

export interface PetCustomer {
  id: string;
  name: string;
  phone: string; // normalized, 91XXXXXXXXXX
  pets: Pet[];
  reminders: RemindersConsent;
  whatsapp_opted_out: boolean;
  last_activity_at?: string;
}

export type CustomerLookup = { found: true; customer: PetCustomer } | { found: false; phone: string };

/** GET /customers/lookup — any Indian format; 400 `invalid` for an unusable number. */
export function lookupPetCustomer(phone: string): Promise<CustomerLookup> {
  return req<CustomerLookup>(`/api/pet/customers/lookup?phone=${encodeURIComponent(phone)}`);
}

export type NewPet = {
  name: string;
  species: PetSpecies;
  breed?: string;
  birthday?: string;
} & ({ customer_id: string } | { phone: string; customer_name?: string });

/** POST /pets → 201 pet. With `phone` (+ `customer_name`) it creates the customer too. */
export function createPet(body: NewPet): Promise<Pet> {
  return req<Pet>("/api/pet/pets", { method: "POST", body: JSON.stringify(body) });
}

/** GET /customers returns at most this many (most recent first). */
export const PET_CUSTOMERS_MAX = 200;

/** GET /customers — customers with ≥1 pet or ≥1 live counter bill, most recent first (max 200).
 *  `pets` includes in-memory and archived pets: filter on `status`. */
export async function listPetCustomers(): Promise<PetCustomer[]> {
  const r = await req<{ customers: PetCustomer[] | null }>("/api/pet/customers");
  return r.customers ?? [];
}

/** GET /customers/{id} — 404 `not_found` when it isn't this workspace's. */
export function getPetCustomer(id: string): Promise<PetCustomer> {
  return req<PetCustomer>(`/api/pet/customers/${encodeURIComponent(id)}`);
}

/** PUT /customers/{id}/consent — "granted" = a yes heard at the counter (409 `consent_locked`
 *  when they stopped reminders themselves); "revoked" = the owner turns reminders off. */
export function setPetConsent(id: string, status: "granted" | "revoked"): Promise<{ reminders: RemindersConsent; cancelled: number }> {
  return req(`/api/pet/customers/${encodeURIComponent(id)}/consent`, { method: "PUT", body: JSON.stringify({ status }) });
}

/** POST /customers/{id}/consent/ask — the WhatsApp question (24 h window, once a day). 202. */
export function askPetConsent(id: string): Promise<{ sent: boolean }> {
  return req(`/api/pet/customers/${encodeURIComponent(id)}/consent/ask`, { method: "POST" });
}

/** The editable part of a pet. PUT replaces every field: send the whole pet. */
export type PetEdit = Pick<Pet, "name" | "species" | "breed" | "birthday" | "attrs">;

/** PUT /pets/{id} → pet. A field left out is cleared (`attrs` → {}). */
export function updatePet(id: string, body: PetEdit): Promise<Pet> {
  return req<Pet>(`/api/pet/pets/${encodeURIComponent(id)}`, { method: "PUT", body: JSON.stringify(body) });
}

/** PUT /pets/{id}/status — leaving `active` cancels every queued message about that pet. */
export function setPetStatus(id: string, status: PetLifeStatus): Promise<{ pet: Pet; reminders_cancelled: number }> {
  return req(`/api/pet/pets/${encodeURIComponent(id)}/status`, { method: "PUT", body: JSON.stringify({ status }) });
}

export type ScheduledStatus = "pending" | "sending" | "sent" | "failed" | "deferred" | "cancelled";

/** One scheduled_messages row (receipts and, from slice 3, reminders). */
export interface ScheduledMessage {
  id: string;
  kind: string;
  /** Consent category: "receipt" | "reminders". */
  category: string;
  template_key: string;
  due_at: string;
  status: ScheduledStatus | string;
  last_error?: string;
  sent_at?: string;
  subject_id?: string;
}

/** GET /customers/{id}/scheduled — newest due first (max 100). */
export async function getCustomerScheduled(id: string): Promise<ScheduledMessage[]> {
  const r = await req<{ messages: ScheduledMessage[] | null }>(`/api/pet/customers/${encodeURIComponent(id)}/scheduled`);
  return r.messages ?? [];
}

// ── Counter bills ───────────────────────────────────────────────────────────

export type BillPayment = "cash" | "upi" | "due";
export type ReceiptStatus = "queued" | "sending" | "sent" | "delayed" | "failed" | "cancelled" | "not_queued";

export interface BillReceipt {
  status: ReceiptStatus;
  /** Why a receipt isn't (or wasn't) sent — see lib/pets/receipt.ts for the copy. */
  reason?: string;
  template_key?: string;
  due_at?: string;
}

export interface BillLine {
  product_id?: number;
  name: string;
  qty: number;
  unit_price_paise: number;
  unit_price: string;
  line_total_paise: number;
  line_total: string;
  pet_id?: string;
}

export interface Bill {
  id: string;
  /** Short reference the receipt quotes (first 8 of id, upper-cased). */
  number: string;
  customer_id: string;
  customer_name: string;
  customer_phone: string;
  items: BillLine[];
  total_paise: number;
  total: string;
  payment: BillPayment;
  payment_status: "paid" | "unpaid" | string;
  /** Still owed: the total of a standing unpaid due bill, else 0. `due` is its rupee string (absent at 0). */
  due_paise: number;
  due?: string;
  /** When and how the money came in; null while unpaid and on a cancelled bill. */
  paid_at: string | null;
  paid_via: "cash" | "upi" | null;
  /** A due bill settled afterwards. */
  paid_later: boolean;
  /** "delivered" = a live bill; "cancelled" = undone or cancelled in Orders. */
  status: string;
  created_at: string;
  undo_until: string;
  receipt: BillReceipt;
  /** Create only. */
  reminders_consent?: "granted" | "locked_by_customer" | string;
  /** Same idempotency key seen before: the stored bill, nothing written. */
  replayed?: boolean;
}

export type NewBillItem =
  | { product_id: number; qty: number; unit_price_paise?: number; pet_id?: string }
  // A quick item needs a price > 0; the bill screen never sends one without it (the
  // server answers 400 `invalid` if it's missing).
  | { name: string; unit_price_paise?: number; qty: number; pet_id?: string };

export interface NewBill {
  phone: string;
  name?: string;
  payment: BillPayment;
  idempotency_key: string;
  reminders_consent?: boolean;
  language: "en" | "hinglish";
  items: NewBillItem[];
}

/** POST /bills — reuse `idempotency_key` on every retry of the same bill. */
export function createBill(body: NewBill, signal?: AbortSignal): Promise<Bill> {
  return req<Bill>("/api/pet/bills", { method: "POST", body: JSON.stringify(body), signal });
}

/** GET /bills — newest first. `since` reaches back at most 366 days; limit ≤ 500 (default 50).
 *  `customerId` = only that customer's bills (an unknown id is an empty list). */
export async function listPetBills(opts: { customerId?: string; since?: string; limit?: number } = {}): Promise<Bill[]> {
  const q = new URLSearchParams();
  if (opts.customerId) q.set("customer_id", opts.customerId);
  if (opts.since) q.set("since", opts.since);
  if (opts.limit) q.set("limit", String(opts.limit));
  const qs = q.toString();
  const r = await req<{ bills: Bill[] | null }>(`/api/pet/bills${qs ? `?${qs}` : ""}`);
  return r.bills ?? [];
}

export function getBill(id: string): Promise<Bill> {
  return req<Bill>(`/api/pet/bills/${encodeURIComponent(id)}`);
}

/** POST /bills/{id}/payment — record a due bill as paid. `paidAt` (RFC 3339) defaults to now;
 *  not in the future, not before the bill (400 `invalid`). 409 `bill_cancelled` / `bill_not_due`,
 *  404 `not_found`. Idempotent: an already-settled bill answers 200 `replayed`, unchanged. Sends nothing. */
export function recordBillPayment(id: string, method: "cash" | "upi", paidAt?: string): Promise<Bill> {
  return req<Bill>(`/api/pet/bills/${encodeURIComponent(id)}/payment`, {
    method: "POST",
    body: JSON.stringify(paidAt ? { method, paid_at: paidAt } : { method }),
  });
}

/** DELETE /bills/{id} — Undo within the window; 409 `undo_expired` after. */
export function undoBill(id: string): Promise<Bill> {
  return req<Bill>(`/api/pet/bills/${encodeURIComponent(id)}`, { method: "DELETE" });
}

// ── Today ───────────────────────────────────────────────────────────────────

export interface PetToday {
  date: string;
  bills_count: number;
  total_paise: number;
  total: string;
  receipts_sent: number;
  receipts_on_the_way: number;
  receipts_failed: number;
  /** Free (₹0) bills: no receipt on purpose. sent + on_the_way + failed + not_needed = bills_count. */
  receipts_not_needed?: number;
  /** receipts_failed split by reason (or receipt state when there is none). Always an object. */
  receipts_not_out: Record<string, number>;
  recent_bills: Bill[];
}

export function getPetToday(): Promise<PetToday> {
  return req<PetToday>("/api/pet/today");
}

// ── Settings: template pack + send window ───────────────────────────────────

/** "not_available" = a purpose that isn't shipped yet (never submitted to WhatsApp). */
export type PetTemplateStatus = "not_available" | "not_submitted" | "pending" | "approved" | "rejected";
export type PetFeatureState = "not_available" | "ready" | "waiting_for_approval" | "rejected" | "not_submitted";
export type PetTemplatePurpose = "receipt" | "refill_due" | "grooming_confirmed" | "grooming_day_before" | "grooming_due" | "care_due";

export interface PetTemplate {
  key: string;
  purpose: PetTemplatePurpose | string;
  variant: "en" | "hinglish" | string;
  category: string;
  body: string;
  footer?: string;
  buttons?: { type: string; text: string }[];
  status: PetTemplateStatus;
  reject_reason?: string;
  /** Submit only: one of two fixed, safe lines. */
  error?: string;
}

export interface PetTemplates {
  connected: boolean;
  synced: boolean;
  features: Partial<Record<PetTemplatePurpose, PetFeatureState>>;
  templates: PetTemplate[];
}

export function getPetTemplates(): Promise<PetTemplates> {
  return req<PetTemplates>("/api/pet/templates");
}

/** POST /templates/submit — 403 pet_shop_not_live, 409 whatsapp_not_connected, 503 unavailable. */
export function submitPetTemplates(variants: ("en" | "hinglish")[] = ["en"]): Promise<{ templates: PetTemplate[] }> {
  return req<{ templates: PetTemplate[] }>("/api/pet/templates/submit", { method: "POST", body: JSON.stringify({ variants }) });
}

/** One body variable of a sample: {{index}}, what it stands for, and an example value. */
export interface PetSampleVariable {
  index: number;
  label: string;
  sample: string;
}

/** A ready-made owner template draft (no buttons) the owner reviews in the template builder. */
export interface PetTemplateSample {
  name: string;
  purpose: string;
  variant: "en" | "hinglish";
  category: "utility" | "marketing";
  language: string;
  body: string;
  variables: PetSampleVariable[];
}

/** GET /templates/samples — static drafts, English then Hinglish per purpose. */
export function getPetTemplateSamples(): Promise<{ samples: PetTemplateSample[] }> {
  return req<{ samples: PetTemplateSample[] }>("/api/pet/templates/samples");
}

/** Minutes after midnight IST, [open, close); closed_day 0 = Sunday … 6, null = open daily. */
export interface SendWindow {
  open_minute: number;
  close_minute: number;
  closed_day?: number | null;
}

export function getSendWindow(): Promise<SendWindow> {
  return req<SendWindow>("/api/pet/settings/send-window");
}

export function saveSendWindow(w: SendWindow): Promise<SendWindow> {
  return req<SendWindow>("/api/pet/settings/send-window", { method: "PUT", body: JSON.stringify(w) });
}
