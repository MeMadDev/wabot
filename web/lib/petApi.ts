// Typed client for the pet shop API (/api/pet/*). Contract: docs/reference/PET_API.md.
// Kept out of lib/api.ts on purpose (PET_MODE_PLAN S1); shares its authed req() helper.
// Money: every *_paise field has a pre-formatted rupee string beside it — show those.
import { req } from "./api";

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
  /** Admin pilot grant (test / active / past_due): the pet tools are usable. */
  granted: boolean;
}

export function getPetStatus(): Promise<PetStatus> {
  return req<PetStatus>("/api/pet/status");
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
export type ConsentSource = "customer_tap" | "counter_verbal" | "stop_keyword" | "owner";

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

export function getBill(id: string): Promise<Bill> {
  return req<Bill>(`/api/pet/bills/${encodeURIComponent(id)}`);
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
  /** receipts_failed split by reason (or receipt state when there is none). Always an object. */
  receipts_not_out: Record<string, number>;
  recent_bills: Bill[];
}

export function getPetToday(): Promise<PetToday> {
  return req<PetToday>("/api/pet/today");
}

// ── Settings: template pack + send window ───────────────────────────────────

export type PetTemplateStatus = "not_submitted" | "pending" | "approved" | "rejected";
export type PetFeatureState = "ready" | "waiting_for_approval" | "rejected" | "not_submitted";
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
