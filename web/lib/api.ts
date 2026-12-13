// Typed client for the SmartSeller Go management API.
import { supabase } from "./supabase";
import type { PetFeatureState, TrialRequest } from "./petApi";
import { API_BASE, ROOT_DOMAIN, storefrontUrl } from "./config";

// Re-exported so existing imports of API_BASE from "@/lib/api" keep working.
export { API_BASE };

export type Trigger = "exact" | "keyword" | "regex";
export type TemplateType = "text" | "image" | "buttons" | "list";

export interface ButtonSpec {
  id: string;
  title: string;
}
export interface RowSpec {
  id: string;
  title: string;
  description?: string;
}
export interface SectionSpec {
  title?: string;
  rows: RowSpec[];
}

export interface Template {
  name: string;
  trigger: Trigger;
  pattern: string;
  priority?: number;
  // description tells the AI when to use this template (AI-judged selection).
  description?: string;
  type: TemplateType;
  // text
  response?: string;
  // image
  image?: string;
  caption?: string;
  // interactive
  body?: string;
  cta?: string;
  buttons?: ButtonSpec[];
  sections?: SectionSpec[];
}

export interface Product {
  id?: number;
  name: string;
  description?: string;
  price?: string;
  // Read-only, from GET /api/products: `price` parsed by the server's strict bill parser;
  // null = no usable price. Used for the pet counter bill's pre-send estimate only.
  price_paise?: number | null;
  mrp?: string; // optional original price; when higher than price, shows a strikethrough + "% off"
  unit?: string; // optional pricing unit the bot quotes after the price ("per night", "per kg")
  image_url?: string;
  buy_url?: string;
  category?: string;
  position?: number;
  active?: boolean;
  kind?: "product" | "service";
  images?: string[];
  details?: string;
  ai_notes?: string; // AI-only knowledge: fed to the assistant's prompt, NEVER sent to customers or shown on the website
  stock?: string; // optional inventory: "" = untracked, "0" = sold out, "N" = "Only N left"
  variants?: VariantGroup; // optional single option group (Size/Colour/…)
  handle?: string; // storefront payload only: derived /p/<handle> product-page path (Slugify(name)-id)
}
export interface Variant {
  label: string;
  price?: string; // optional price override; blank = inherit product price
  stock?: string; // optional per-variant stock; blank = inherit product stock
}
export interface VariantGroup {
  name?: string; // group label shown to the buyer (e.g. "Size")
  options?: Variant[];
}
// Category — the optional, ordered top layer for products.
export interface Category {
  id: string;
  name: string;
  position: number;
}

// "Teach your bot" (GET /api/bots/{id}/knowledge — internal/httpapi/knowledge.go).
export interface KnowledgeFact {
  id: number;
  question: string;
  answer: string;
  topic_key?: string;
  position?: number;
  updated_at?: string;
}
export interface UnansweredQuestion {
  id: number;
  question: string;
  count: number;
  channel?: string;
  first_asked_at: string;
  last_asked_at: string;
  status: "open" | "resolved" | "dismissed";
  /** Safe pre-fill for the fact's detail name ("" = owner names it). Never the raw question. */
  suggested_name?: string;
}
export interface ChecklistItem {
  key: string;
  question: string;
  example: string;
  covered: boolean;
  source?: "fact" | "instructions";
}
export interface KnowledgeChecklist {
  industry: string;
  label: string;
  detected: boolean;
  locked?: boolean;
  items: ChecklistItem[];
  covered: number;
  total: number;
  industries: { id: string; label: string }[];
}
export interface KnowledgeView {
  facts: KnowledgeFact[];
  questions: UnansweredQuestion[];
  checklist: KnowledgeChecklist;
  max_facts: number;
  /** Open unanswered questions (the list shows the top 50). */
  open_questions?: number;
  /** At the cap new questions aren't captured — ask the owner to answer or dismiss some. */
  questions_full?: boolean;
}

export interface BotConfig {
  id?: string;
  name: string;
  phone_number_id: string;
  model?: string;
  disabled?: boolean;
  admin_paused?: boolean; // a SmartSeller admin paused it; independent of the owner's `disabled`, and the bot replies only when both are off
  system_prompt: string;
  templates: Template[];
  products?: Product[]; // tolerated on reads; never sent on create/save — the Products page owns the catalogue
  access_token?: string; // write-only: per-bot WhatsApp token (never returned)
  whatsapp_connected?: boolean; // read-only: whether a per-bot token is stored
  public_enabled?: boolean; // expose the bot via the public link/widget
  whatsapp_number?: string; // dialable WhatsApp number (digits, country code first) for wa.me links
  vertical?: string; // omitted/"" = Products, "pet_shop" = Pets (read-only)
  workspace_id?: string; // set on admin reads so bots can be grouped by workspace
  // Draft/publish (#7). getBot returns the LIVE (published) system_prompt/templates
  // above PLUS these draft fields. has_draft is true when an unpublished draft
  // exists; the editor autosaves to the draft (saveBotDraft) and publishes it.
  has_draft?: boolean;
  draft_system_prompt?: string;
  draft_templates?: Template[];
}

/** The workspace's working bot: the first enabled one, else the first. One rule everywhere. */
export function primaryBot(bots: BotConfig[]): BotConfig | null {
  return bots.find((b) => !b.disabled) ?? bots[0] ?? null;
}

// isWhatsAppConnected is THE "is this bot's WhatsApp number live" rule (a real
// phone_number_id, not the seed placeholder) — the same derivation the dashboard
// uses. Prefer this over re-writing the check inline.
export function isWhatsAppConnected(bot: Pick<BotConfig, "phone_number_id"> | null | undefined): boolean {
  return !!bot?.phone_number_id && !bot.phone_number_id.startsWith("REPLACE_");
}

/** An error thrown by req(): the HTTP status plus the server's stable `code`, when any. */
export type ApiError = Error & { status?: number; code?: string };

/** The authed JSON fetch every API client uses (this file and the domain clients, e.g.
 *  lib/petApi.ts): Supabase bearer token, no-store, and a thrown ApiError carrying the
 *  HTTP status + server `code` on any non-2xx (a 402 also opens the paywall). */
export async function req<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await authedFetch(path, (token) => ({
    ...init,
    headers: {
      "Content-Type": "application/json",
      ...(token ? { Authorization: `Bearer ${token}` } : {}),
      ...(init?.headers ?? {}),
    },
    cache: "no-store",
  }));
  if (!res.ok) {
    let msg = `HTTP ${res.status}`;
    let body: { error?: string; message?: string; code?: string; product?: string; upgrade_url?: string } | null = null;
    try {
      body = await res.json();
      // Handlers answer either {error} (writeErr) or {code, message} (typed errors).
      if (body?.error) msg = body.error;
      else if (body?.message) msg = body.message;
    } catch {
      /* ignore */
    }
    if (res.status === 402) announcePaymentRequired(body, msg);
    // Carry the HTTP status + server code so callers can branch on them (e.g. 409 =
    // conflict, code "whatsapp_not_connected") without string-matching the message.
    const err: ApiError = new Error(msg);
    err.status = res.status;
    err.code = body?.code;
    throw err;
  }
  if (res.status === 204) return undefined as T;
  return res.json() as Promise<T>;
}

// authedFetch attaches the Supabase access token. A 401 (a phone left open overnight:
// the token expired between refreshes) refreshes the session ONCE and retries; a second 401
// is returned as is. A refresh that fails signs the session out, and AuthGuard sends the
// owner to /login?next= (components/AuthGuard.tsx).
async function authedFetch(path: string, build: (token?: string) => RequestInit): Promise<Response> {
  const { data } = await supabase.auth.getSession();
  const token = data.session?.access_token;
  const res = await fetch(`${API_BASE}${path}`, build(token));
  if (res.status !== 401 || !token) return res;
  const { data: fresh } = await supabase.auth.refreshSession().catch(() => ({ data: { session: null } }));
  const next = fresh.session?.access_token;
  if (!next || next === token) return res;
  return fetch(`${API_BASE}${path}`, build(next));
}

// ── Mode separation 409s (docs/plans/MODE_SEPARATION_PLAN.md §4) ───────────────
/** Campaign send / resume / send-preview in Pets: 409 `broadcasts_not_in_mode`. */
export const BROADCASTS_NOT_IN_MODE = "Broadcasts are coming soon in Pets mode. Nothing was sent.";
/** Embedded Signup: 409 `number_in_other_mode` (the server names the mode; this is the fallback). */
export const NUMBER_IN_OTHER_MODE = "This number is used by your bot in your other mode. Each mode needs its own WhatsApp number.";

/** Order-update automations in Pets: 409 `automations_not_in_mode`. */
export const AUTOMATIONS_NOT_IN_MODE = "Order updates (automations) are available in Products mode.";
/** A campaign from the other mode (or deleted) answers 404. */
export const CAMPAIGN_NOT_IN_MODE = "This campaign isn't in this mode. Campaigns stay with the mode they were made in.";

/** POST /api/customers/{phone}/resubscribe (staff, active mode only). `opted_out` true
 *  afterwards = still opted out (an older opt-out this mode could not lift); `legacy_split`
 *  = an all-mode opt-out was narrowed, so the broadcast status is "unknown", not opted in. */
export type ResubscribeResult = { phone: string; mode_cleared: boolean; legacy_split: boolean; opted_out: boolean };

/** The owner-facing line for a thrown API error: the mode-separation codes get the copy
 *  above (the server's own line when it names the mode), anything else its message. */
export function apiErrorText(e: unknown): string {
  const err = e as ApiError | null;
  switch (err?.code) {
    case "broadcasts_not_in_mode":
      return BROADCASTS_NOT_IN_MODE;
    case "automations_not_in_mode":
      return AUTOMATIONS_NOT_IN_MODE;
    case "customer_not_in_mode":
      return "This customer isn't part of this mode, so there is nothing to turn back on here.";
    case "number_in_other_mode":
      return err.message?.startsWith("This number is used by your") ? err.message : NUMBER_IN_OTHER_MODE;
  }
  return err?.message || "Something went wrong. Please try again.";
}

/** One llm.HealthSnapshot. */
export type AIHealthSnapshot = {
  last_success?: string | null;
  last_failure?: string | null;
  failures_last_15m?: number;
  last_error_kind?: string;
  last_error?: string;
  last_error_model?: string;
  unavailable?: boolean;
  window_minutes?: number;
};

/** GET /api/admin/ai-health: the customer-reply provider at the top level;
 *  the website-builder / Brain models under `other`. */
export type AIHealth = {
  tracked: boolean;
  other?: AIHealthSnapshot;
  last_success?: string | null;
  last_failure?: string | null;
  failures_last_15m?: number;
  last_error_kind?: string; // billing | auth | quota | model_not_found | server | timeout | network
  last_error?: string;
  last_error_model?: string;
  unavailable?: boolean; // failures in the window and no success since
  window_minutes?: number;
};

/** A deep link Meera suggests under an answer (always a CRM path). */
export type AssistantLink = { label: string; href: string };

/** A workspace's WhatsApp messages this month (mirror of httpapi usageView). */
export type WhatsAppUsage = {
  live: boolean; // WhatsApp plan active (paid or admin-granted)
  used: number;
  included: number; // monthly allowance
  extra: number; // packs bought / comped this month
  month: string; // YYYY-MM
  limit: number;
  remaining: number;
  blocked: boolean; // real sends are refused right now
  enforced: boolean;
  pack_size: number;
  pack_price_paise: number;
  max_packs: number;
  can_buy: boolean; // online payment configured
  metered: boolean;
};

// multipartReq POSTs a multipart FormData body (file uploads) with the Supabase
// bearer token. It exists because req() forces Content-Type: application/json,
// which would break the multipart boundary — the browser must set it. Error
// bodies are surfaced the same way as req().
async function multipartReq<T>(path: string, fd: FormData): Promise<T> {
  const res = await authedFetch(path, (token) => ({
    method: "POST",
    headers: token ? { Authorization: `Bearer ${token}` } : ({} as Record<string, string>),
    body: fd,
  }));
  if (!res.ok) {
    let msg = `HTTP ${res.status}`;
    let b: { error?: string; code?: string; product?: string; upgrade_url?: string } | null = null;
    try {
      b = await res.json();
      if (b?.error) msg = b.error;
      else if ((b as { message?: string })?.message) msg = (b as { message: string }).message;
    } catch {
      /* ignore */
    }
    if (res.status === 402) announcePaymentRequired(b, msg);
    throw new Error(msg);
  }
  return res.json() as Promise<T>;
}

// announcePaymentRequired turns a 402 into the right global popup: "message_limit"
// (this month's WhatsApp messages are used up) opens MessageLimitModal; anything
// else is a go-live paywall (product not active) → PaywallModal → /billing.
function announcePaymentRequired(
  body: { code?: string; product?: string; upgrade_url?: string } | null,
  message: string,
) {
  if (typeof window === "undefined") return;
  if (body?.code === "message_limit") {
    window.dispatchEvent(new CustomEvent("smartseller:message-limit", { detail: { message } }));
    return;
  }
  window.dispatchEvent(
    new CustomEvent("smartseller:paywall", {
      detail: { product: body?.product, upgradeUrl: body?.upgrade_url || "/billing", message },
    }),
  );
}

// ── Marketing pillar (M0: contacts) ──────────────────────────────────────────
export type OptInStatus = "unknown" | "opted_in" | "opted_out";

export interface MarketingContact {
  id: string;
  workspace_id: string;
  phone: string;
  name: string;
  opt_in_status: OptInStatus;
  opt_in_source: string;
  tags: string[];
  attributes: Record<string, string>;
  last_contacted_at?: string;
  created_at: string;
  updated_at: string;
}

export interface ContactImportResult {
  added: number;
  updated: number;
  skipped: number;
  warnings?: string[];
}

export type TemplateStatus = "draft" | "pending" | "approved" | "rejected";
export type TemplateCategory = "marketing" | "utility" | "authentication";
/** How a template category reads to an owner. */
export const TEMPLATE_CATEGORY_LABEL: Record<TemplateCategory, string> = {
  marketing: "Marketing",
  utility: "Utility",
  authentication: "Authentication",
};

export type ButtonType = "quick_reply" | "url" | "phone_number" | "copy_code";
export type HeaderFormat = "" | "text" | "image" | "video" | "document";

export interface TemplateButton {
  type: ButtonType;
  text?: string;
  url?: string;
  url_example?: string;
  phone_number?: string;
  code?: string;
}

export interface MarketingTemplate {
  id: string;
  workspace_id: string;
  name: string;
  category: TemplateCategory;
  language: string;
  header_format?: HeaderFormat;
  header?: string; // header text (when header_format = text)
  header_sample?: string; // sample for a header text variable
  header_media_url?: string; // sample/sent media (when header_format is media)
  body: string;
  footer?: string;
  buttons?: TemplateButton[];
  variable_samples?: string[];
  meta_template_name?: string;
  meta_status: TemplateStatus;
  meta_reject_reason?: string;
  /** Set on templates SmartSeller manages for the pet pack (receipts); never owner-edited. */
  source?: "pet_pack";
  created_at: string;
  updated_at: string;
}

export interface MarketingConnection {
  connected: boolean;
  phone_number_id: string;
  waba_id: string;
  has_token: boolean;
}

// 'partial' = a run stopped mid-send (worker orphaned by a restart / errors) — resumable.
export type CampaignStatus = "draft" | "sending" | "done" | "failed" | "partial";
// Campaign kinds (contact-sourced) + automation kinds (order-sourced).
export type VariableKind =
  | "literal" | "name" | "phone" | "attribute"
  | "customer_name" | "order_number" | "amount" | "status";
export interface VariableBinding {
  kind: VariableKind;
  value?: string;
  // Campaigns: what a name/field binding sends when this contact's value is blank.
  fallback?: string;
}
export interface Campaign {
  id: string;
  workspace_id: string;
  name: string;
  template_id: string;
  template_name: string;
  language: string;
  variables: VariableBinding[]; // body {{1}}..{{n}}
  header_variables?: VariableBinding[]; // the text header's {{1}}; absent when none
  url_variables?: VariableBinding[]; // the dynamic link button's {{1}}; absent when none
  // segment (a smart-audience id) is set on Brain-wired / smart-audience campaigns; tags
  // is the manual path. The two are mutually exclusive (segment wins server-side).
  audience: { tags?: string[]; segment?: string };
  status: CampaignStatus;
  total_count: number;
  sent_count: number;
  delivered_count: number;
  read_count: number;
  failed_count: number; // WhatsApp/Meta failures only, never the skipped
  // Recipients refused before WhatsApp was called (e.g. a blank with no value and no
  // fallback). Absent when 0 and on campaigns from before it was counted.
  skipped_count?: number;
  created_at: string;
  updated_at: string;
}
export interface CampaignSend {
  id: string;
  campaign_id: string;
  phone: string;
  wa_message_id?: string;
  status: "queued" | "sent" | "delivered" | "read" | "failed" | "skipped";
  // failed: WhatsApp's reason. skipped: why it was never sent (the wording Review shows).
  error_reason?: string;
  // How this recipient was messaged: a paid template, or free inside their 24-hour
  // window. Optional — absent on deploy-skew responses.
  transport?: "template" | "freeform";
  created_at: string;
}
// Pre-send estimate for a draft campaign: audience size, how many are inside their
// 24-hour chat window (free freeform sends), and the paise saved by sending those
// free instead of as paid templates. in_window and est_savings_paise are 0 when
// freeform_eligible is false.
export interface CampaignSendPreview {
  count: number;
  in_window: number;
  freeform_eligible: boolean;
  est_savings_paise: number;
  rate_paise: number;
  // Only with campaignSendPreview(id, { examples: true }). An old draft the send would
  // refuse gets [] plus examples_refusal (the send's own words).
  examples?: CampaignSendExample[];
  examples_refusal?: string;
  // Also only with examples: of `count`, how many the send will message and how many it
  // will skip, with the commonest skip reasons (up to 5); skip_reasons_other = the
  // skipped contacts those reasons don't cover.
  will_send?: number;
  will_skip?: number;
  skip_reasons?: { reason: string; count: number }[];
  skip_reasons_other?: number;
}
// One recipient's message exactly as the send builds it (the send's resolver, send
// order, opt-outs). header is null without a text header, link without a link blank;
// a skipped recipient has skipped + skip_reason and no text.
export interface CampaignSendExample {
  kind: "first" | "no_name" | "skipped"; // in this order; at most one of each
  contact_name: string;
  phone: string;
  header: string | null;
  body: string;
  link: string | null;
  skipped: boolean;
  skip_reason: string;
}
// Response of resuming a stopped ('partial'/'failed') campaign: the worker relaunches
// (status → 'sending'), skipping the `skipped` contacts already reached, re-attempting
// the `remaining` out of `total` opted-in contacts.
export interface ResumeCampaignResult {
  status: string;
  total: number;
  remaining: number;
  skipped: number;
}
// Funnel analytics for one campaign — the ONLY source for replied/leads (they are
// not counters on Campaign). replies_tracked_from is null when the campaign is
// fully tracked; a date string when it predates reply tracking (pre-attribution).
export interface CampaignAnalytics {
  total: number;
  sent: number;
  delivered: number;
  read: number;
  failed: number; // excludes skipped
  skipped?: number; // refused before WhatsApp was called; absent when 0
  // Optional: absent on deploy-skew responses — the UI treats missing as pre-attribution.
  replied?: number;
  leads?: number;
  // How many messages went out free inside the recipient's 24-hour window, and the
  // paise that saved. Additive/optional — absent on deploy-skew responses.
  freeform_delivered?: number;
  savings_paise?: number;
  replies_tracked_from: string | null;
}

// The 5 order-lifecycle stages, IN ORDER (mirrors the backend seed). Each stage is an
// automated WhatsApp message; unconfigured stages come back enabled with a seeded default
// freeform_body (the copy customers already get today).
export type AutomationEvent =
  | "order_confirmed" | "order_shipped" | "order_out_for_delivery" | "order_delivered" | "order_cancelled";
export interface Automation {
  workspace_id: string;
  event: AutomationEvent;
  enabled: boolean;
  // The message we send. Carries inline tokens ({customer_name} {order_number} {amount}
  // {tracking_link} {store_name} {review_link}) the server resolves at send time. Covers
  // the in-window (24h) free-form send; a template is only needed outside that window.
  freeform_body: string;
  template_id: string; // optional approved template for out-of-window sends ("" = none)
  variables: VariableBinding[];
  // Its template has a blank in the heading or link, which an order update cannot
  // fill, so the server skips it at send until another template is picked.
  needs_new_template?: boolean;
  created_at?: string;
  updated_at?: string;
}

// One curated, ready-to-edit order-update message for a lifecycle stage. `name` doubles
// as the draft id echoed back on create; `body` carries {token} chips; `description` is
// the one-line "when to use this" shown in the picker.
export interface LifecycleDraft {
  name: string;
  label: string;
  body: string;
  description: string;
}

// ── Smart audiences (Brain campaign loop) ────────────────────────────────────
// The 4 backend segments (internal/marketing/segments.go is the authority). The ids are
// the contract; titles/descriptions mirror the backend's owner-facing copy. ONE const the
// campaign wizard + the campaign label share — never re-typed. segment wins over tags.
export type SegmentId =
  | "lapsed_buyers_30d" | "recent_buyers_14d" | "repeat_buyers" | "high_intent_no_order_72h";
export interface AudienceSegment { id: SegmentId; title: string; description: string }
export const SEGMENTS: AudienceSegment[] = [
  { id: "lapsed_buyers_30d", title: "Lapsed buyers", description: "Bought before but not in the last 30 days" },
  { id: "recent_buyers_14d", title: "Recent buyers", description: "Bought in the last 14 days" },
  { id: "repeat_buyers", title: "Repeat buyers", description: "Paid for two or more orders" },
  { id: "high_intent_no_order_72h", title: "Warm leads, no order yet", description: "Asked with buying intent this week but haven't ordered" },
];
// segmentTitle resolves a stored segment id to its owner-facing title ("" if unknown).
export function segmentTitle(id?: string): string {
  return SEGMENTS.find((s) => s.id === id)?.title ?? "";
}

// A comment-to-DM funnel rule (Instagram pillar). PINNED CONTRACT with H-7.
export interface InstagramFunnel {
  id: string;
  keyword: string;
  response: string;
  enabled: boolean;
}

export interface ConversationSummary {
  wa_id: string;
  last_message: string;
  last_at: string;
  count: number;
  needs_attention?: boolean;
  note?: string;
  // Friendly name (E1): the WhatsApp push name, folded into the customer's spine
  // profile server-side. Absent until the customer has sent at least one message
  // with a name attached — screens must fall back to the identifier.
  name?: string;
  // Media (E6): the last message's media type/name, so the list can show a placeholder
  // ("🖼 Photo" / "📎 <file>") when a media message's body is empty. Absent for text.
  media_type?: "image" | "document";
  media_name?: string;
  // Pause state (E3): staff took over this thread — mirrors PauseState below so the
  // list row can show the same pill glyph/tint the opened thread already renders.
  bot_paused?: boolean;
  paused_at?: string;
}

export interface StoredMessage {
  direction: "in" | "out";
  body: string;
  status?: string; // outbound: sent | delivered | read | failed
  error_reason?: string; // why a failed message failed (Meta)
  created_at: string;
  // Media (E6): present only on image/document messages; plain-text messages omit
  // all five, so an existing text bubble renders byte-identically.
  media_type?: "image" | "document";
  media_url?: string; // hosted URL of the sent/received file
  media_name?: string; // original filename (documents)
  media_size?: number; // bytes
  media_mime?: string;
}

// MediaSendError carries the HTTP status + optional server error code so the chat
// panel can map a friendly message (backlog H1). Thrown by replyConversationMedia.
export interface MediaSendError extends Error {
  status?: number;
  code?: string;
}

// The approved templates a closed chat can be sent (GET .../conversations/{waId}/templates).
// in_window = the 24-hour reply window is open (free-form replies allowed); connected =
// the bot has a WhatsApp number; pending / rejected count the mode's other templates.
export interface InboxTemplateVar {
  index: number;
  label: string;
  sample: string;
}
export interface InboxTemplate {
  id: string;
  name: string;
  category: string;
  language: string;
  /** Static text header, "" when none. */
  header: string;
  body: string;
  footer: string;
  buttons: TemplateButton[];
  variables: InboxTemplateVar[];
}
export interface ConversationTemplates {
  in_window: boolean;
  opted_out: boolean;
  /** The server's words for an opted-out customer (present when opted_out). */
  opted_out_message?: string;
  /** The customer has messaged this number (a template can only go to such a customer).
   *  Meaningful only when connected; absent from an older server. */
  has_conversation?: boolean;
  /** The server's words when connected and has_conversation is false. */
  no_conversation_message?: string;
  connected: boolean;
  templates: InboxTemplate[];
  pending: number;
  rejected: number;
}

/** The `code` on a refused POST .../conversations/{waId}/template: 409 unless noted
 *  (402 whatsapp_not_live / message_limit, 400 params_invalid / invalid_request,
 *  429 rate_limited, 502 send_failed). Only send_failed is worth sending again. */
export type TemplateSendCode =
  | "send_failed"
  | "undeliverable"
  | "template_missing"
  | "whatsapp_token_invalid"
  | "window_refused"
  | "window_closed"
  | "no_conversation"
  | "opted_out"
  | "bot_paused"
  | "template_not_sendable"
  | "params_invalid"
  | "invalid_request"
  | "marketing_limit"
  | "rate_limited"
  | "whatsapp_not_live"
  | "message_limit";

// PauseState is the per-conversation auto-reply switch. bot_paused = a human took
// over (the AI won't auto-reply here); paused_at (RFC3339) anchors the fixed-12h
// auto-resume. Returned by setConversationPause and carried on the thread envelope.
export interface PauseState {
  bot_paused: boolean;
  paused_at?: string;
}

// ConversationThread is the messages-fetch envelope (backend 9cb95cb changed this
// endpoint from a bare StoredMessage[] to an object): the thread PLUS its live pause
// state. conversationMessages returns this — read `.messages` for the list.
export interface ConversationThread extends PauseState {
  messages: StoredMessage[];
}

export interface BotStats {
  conversations: number;
  orders: number;
  enquiries: number;
  // Conversations waiting for a staff reply (internal/bot/metrics.go) — the same
  // number as the dashboard, sidebar badge, Brief and the Conversations list.
  needs_reply: number;
  hot_leads?: number; // open high-intent lead events (= sidebar Leads badge)
  tokens: number;
  calls: number;
  cost: number; // estimated ₹
  broadcasts_sent: number;
}

export interface RecentConversation {
  bot_id: string;
  wa_id: string;
  last_message: string;
  last_at: string;
  needs_attention?: boolean;
  name?: string; // customer profile name (WhatsApp push name); "" when unknown
}

export interface DashboardStats {
  bots: number;
  active_bots: number;
  conversations: number;
  products: number;
  orders: number; // WhatsApp bot-flagged order events
  commerce_orders: number; // real storefront/checkout orders (web + WhatsApp)
  enquiries: number;
  // Conversations waiting for a staff reply — one definition everywhere
  // (internal/bot/metrics.go), not a count of open events.
  needs_reply: number;
  // Open WhatsApp order/booking events the bot flagged (they live in Leads).
  open_whatsapp_orders?: number;
  // Open (status="new"), high-buying-intent events — customers the bot flagged
  // as ready to buy who haven't been handled yet (E2).
  hot_leads?: number;
  tokens: number;
  cost: number; // estimated ₹
  recent: RecentConversation[];
}

// ── Per-product packaging (PRODUCTS_PLAN.md) ──────────────────────────────────

// ProductPrice is one row of the admin-editable price book (paise).
export interface ProductPrice {
  sku: string;
  name: string;
  // Each is the TOTAL charged for its term (0 = plan not offered). Per-month
  // figures + savings are derived in lib/pricing.ts.
  monthly_paise: number;
  quarterly_paise: number;
  annual_paise: number;
  status: "live" | "coming_soon" | "hidden";
}

// Entitlement is a workspace's relationship to one product.
export interface Entitlement {
  sku: string;
  state: "test" | "active" | "past_due" | "canceled";
  period?: string; // "" | monthly | yearly
  current_period_end?: string; // RFC3339, "" = no expiry
  cancel_at_period_end?: boolean; // monthly plan cancelled; live until the period end
}

// SubscriptionDetail is an entitlement plus the dates/amounts the Subscriptions
// page shows (mirror of bot.SubscriptionDetail).
export interface SubscriptionDetail extends Entitlement {
  started_at?: string; // RFC3339 — latest purchase, or the admin grant
  admin_granted: boolean; // free, no payment, no end date
  last_paid_paise?: number;
  last_paid_at?: string;
}

export type MessagePackRecord = {
  created_at: string;
  month: string; // YYYY-MM the messages are valid in
  messages: number;
  amount_paise: number;
  source: "purchase" | "admin";
};

/** GET /api/billing/overview — the caller's own subscription view. */
export type BillingOverview = {
  can_buy: boolean; // online payment configured on the server
  subscriptions: SubscriptionDetail[];
  packs: MessagePackRecord[];
  daily: { day: string; sent: number }[]; // this IST month, days with sends only
  payments: BillingRecord[];
};

// BillingRecord is one ledger entry (admin view).
export interface BillingRecord {
  sku: string;
  kind: string; // purchase | renewal | refund | refund_owed | adjustment
  amount_paise: number;
  period: string;
  created_at: string;
  razorpay_ref?: string; // the Razorpay payment id (set on refund_owed rows)
}

// TestMessage is one rendered reply from the in-app test chat.
export interface TestMessage {
  type: string;
  text?: string;
  image?: string;
  options?: string[];
  note?: string;
  kind?: string;
}

export interface TestTurn {
  role: "user" | "assistant";
  text: string;
}

export interface BotEvent {
  id: number;
  wa_id: string;
  // Friendly name (E1), same source as ConversationSummary.name.
  name?: string;
  /** "complaint" = an unhappy customer the bot flagged — never a lead to convert. */
  kind: "order" | "enquiry" | "complaint";
  summary: string;
  /** Buying-intent signal the bot attached when flagging; absent/"" = unclassified (older events). */
  intent?: "none" | "low" | "medium" | "high" | "";
  status: "new" | "handled";
  created_at: string;
  /** Set when this event was converted into an order (the order's id). */
  order_id?: string;
}

// ── Website builder (Phase G1) ────────────────────────────────────────────────

// WebsiteScheme is one global colour scheme — the 7 roles the renderer maps to CSS
// vars (WEBSITE_V4 S3). Mirrors internal/website Scheme (Go is the authority).
export interface WebsiteScheme {
  id: string; // "scheme-N"; Schemes[0] is always "scheme-1" (Default)
  label: string;
  background: string;
  heading: string;
  text: string;
  button: string;
  on_button: string;
  accent: string;
  border: string;
}
export interface WebsiteTheme {
  // Legacy anchors (v1) — retained; render a legacy site with today's neutrals.
  preset?: string;
  primary?: string;
  accent?: string;
  font?: string;
  // ── design system v2 (all optional; absent/zero = derive / feature-off) ──
  template_version?: number; // template-refresh opt-in; absent/<2 = v1 = today's EXACT render, >=2 = refreshed descriptor
  look?: string; // applied curated-look id (informational)
  schemes?: WebsiteScheme[]; // 1-6 global schemes; synthesized on read so the panel has one
  heading_font?: string; // curated family; "" = derive from font
  body_font?: string; // "" = derive from font
  heading_scale?: number; // % 90-140; 0 = 100
  body_scale?: number; // % 90-125; 0 = 100 (renderer floors effective body ≥16px mobile)
  section_spacing?: number; // px 32-96; 0 = 64
  content_width?: number; // px 1040-1440; 0 = 1152
  corner_radius?: number | null; // px 0-32; 0 is valid (sharp); null/undefined = derive
  border_width?: number | null; // px 0-2; null/undefined = 1
  shadow?: string; // none | soft | medium; "" = soft
  // ── floating WhatsApp button (S4 §5b; all default off = freeze-safe) ──
  whatsapp_float?: boolean; // master on/off; renders once, storefront-wide
  whatsapp_float_text?: string; // prefilled chat message
  whatsapp_float_label?: string; // optional hover pill label (≤30)
  whatsapp_float_color?: string; // whatsapp | button ("" = WhatsApp brand green)
}
export interface WebsiteBusiness {
  name: string;
  tagline?: string;
  about?: string;
  phone?: string;
  whatsapp?: string;
  email?: string;
  address?: string;
  hours?: string;
}
// Legacy 7 section types (flat fields). S4 adds richer, data-only types keyed by a
// plain string (price-list, google-reviews, hours-location, trust-strip,
// whatsapp-banner, booking-cta, offer-festival) stored in settings/blocks.
export type WebsiteSectionType =
  | "hero" | "services" | "gallery" | "about" | "testimonials" | "contact" | "cta"
  | (string & {});
export interface WebsiteSectionItem {
  title?: string;
  body?: string;
  author?: string;
}
// WebsiteImageValue is the stored shape of a KindImage setting: a hosted URL plus an
// optional focal point in [0,1] (mirrors internal/website ImageValue). A bare URL
// string is the legacy/simple form; renderers accept both (resolveImageValue).
export interface WebsiteImageValue {
  url: string;
  focal_x?: number;
  focal_y?: number;
}
// WebsiteBlock is one repeating row inside an S4 new-type section (a price row, an
// hours line, a badge, a booking service, an offer card). Mirrors the Go Block.
export interface WebsiteBlock {
  type: string;
  settings?: Record<string, unknown>;
}
export interface WebsiteSection {
  type: WebsiteSectionType;
  heading?: string;
  subheading?: string;
  body?: string;
  cta?: string;
  image?: string; // optional uploaded image (hero background / about photo)
  product_ids?: number[];
  items?: WebsiteSectionItem[];
  // color_scheme references a Theme.schemes[].id; "" = the legacy literal colour path
  // (today's exact render). Unknown ids are cleared by the backend on validate.
  color_scheme?: string;
  visible?: boolean;
  // S4 section library: new-type sections carry their copy in `settings` (a map keyed
  // by the registry setting id) and their repeating rows in `blocks`. Legacy sections
  // leave both absent → byte-identical stored bytes + render. The hero's S4 extras
  // (layout/overlay/content_align + focal image) also ride in `settings`.
  settings?: Record<string, unknown>;
  blocks?: WebsiteBlock[];
}
export interface Coupon {
  code: string;
  percent?: number; // % off subtotal
  amount?: number; // flat paise off
  min_order?: number; // min subtotal (paise) for the code to apply
  active: boolean;
}
export interface Commerce {
  delivery_fee?: number; // paise
  free_delivery_over?: number; // paise; subtotal-after-discount ≥ this ⇒ free delivery
  min_order?: number; // paise; block checkout below this
  tax_percent?: number; // GST/tax %
  tax_label?: string; // e.g. "GST"
  coupons?: Coupon[]; // stripped from the public storefront payload
}
// Breakdown is the server-computed order total (the storefront only displays it).
export interface Breakdown {
  subtotal: number;
  discount: number;
  delivery_fee: number;
  tax: number;
  tax_label?: string;
  total: number;
  coupon_code?: string;
  coupon_error?: string;
  below_min: boolean;
  min_order?: number;
}
// ── Multi-page (WEBSITE_V4 S9) — Home stays Config.sections (the freeze anchor);
// standalone Pages + ONE shared ProductTemplate are additive data (0-token, no migration).
// Mirrors internal/website Page / ProductTemplate (Go is the authority).
export interface PageNav {
  in_header?: boolean;
  in_footer?: boolean;
  order?: number; // sorts links within a nav region (ascending)
}
export interface WebsitePage {
  handle: string; // url-safe, unique per site (path segment: /<handle> or /policies/<handle>)
  title: string;
  kind?: "page" | "policy"; // default "page"; policy pages live under /policies/<handle>
  nav?: PageNav;
  seo?: { title?: string; description?: string; keywords?: string[] };
  sections?: WebsiteSection[]; // reuses the exact Section shape + renderers
}
// The ONE shared layout for every /p/<handle>. A stored value = the owner's explicit
// settings; the storefront payload always carries the RESOLVED template (defaults applied).
export interface WebsiteProductTemplate {
  show_related?: boolean;
  related_heading?: string;
  show_reviews?: boolean;
  trust?: string[]; // product-page trust-row badge ids (secure/whatsapp/delivery/returns/cod)
  sections?: WebsiteSection[]; // appended BELOW the product core (extra marketing rows)
  seo_title_pattern?: string; // only {product}/{store} substituted
}
export interface WebsiteConfig {
  template: string;
  // kind selects the site's shape: "" / absent = an online store (cart + checkout +
  // orders; today's exact behaviour), "landing" = a simple one-page site that hides all
  // commerce and funnels enquiries to WhatsApp. Mirrors the Go Config.Kind (omitempty), so
  // a legacy store config never carries it (byte-identical). Rides save/publish like any
  // other config field.
  kind?: "" | "landing";
  theme: WebsiteTheme;
  business: WebsiteBusiness;
  sections: WebsiteSection[];
  seo: { title?: string; description?: string; keywords?: string[] };
  announcement?: string; // optional store-wide banner at the top of the storefront
  commerce?: Commerce; // delivery / tax / coupons / min-order
  pages?: WebsitePage[]; // S9 standalone pages (About/Contact/Policies); absent = single-page
  product_template?: WebsiteProductTemplate; // S9 shared product-page template (null = defaults)
}
export interface Site {
  workspace_id: string;
  slug: string;
  template: string;
  config: WebsiteConfig;
  published: boolean;
  updated_at: string;
  exists: boolean;
}
export interface WebsiteTemplate {
  id: string;
  name: string;
  business_type: string;
  best_for: string[];
  description: string;
  sections: WebsiteSectionType[];
}
export interface ThemePreset {
  id: string;
  name: string;
  primary: string;
  accent: string;
  font: string;
}

// ── Website v4: draft/publish + design-system registry ────────────────────────
// EditableSite is what the authed editor reads (GET /api/website): the WORKING
// config (the draft if one is open, else the published config), plus the
// draft/publish status the top bar badges. Extends Site (the public shape).
export interface EditableSite extends Site {
  has_draft: boolean; // unpublished edits exist (draft_config not null)
  config_version: number; // schema version of the returned config (always current)
  published_at?: string;
}

// ── Activation ladder (WEBSITE_V4 S7 §2.3) ────────────────────────────────────
// The onboarding funnel is SERVER-AUTHORITATIVE: milestones fire server-side at the
// real state transitions (signup / draft generated / published / first edit / first
// order) — never from a client flag. The frontend reads them for the checklist and
// fires each one-time celebration from `celebrate` (the fired-but-unacked set =
// published + first_order), then POSTs /api/activation/ack to clear it so it never
// replays. See api.getActivation/ackActivation + components/Celebrate.tsx.
export type ActivationEvent = "signup" | "draft_generated" | "published" | "first_edit" | "first_order";
export interface ActivationLadder {
  milestones: Record<ActivationEvent, string | null>; // RFC3339 timestamp, or null if not reached
  celebrate: ActivationEvent[]; // fired-but-unacked celebrations → fire confetti, then ack each
}
// WebsiteVersion is one stored config snapshot (a publish or an autosave) backing
// the version history + restore-to-draft. `config` is present only on GetVersion.
export interface WebsiteVersion {
  id: string;
  kind: "publish" | "autosave";
  config_version: number;
  config?: WebsiteConfig;
  created_at: string;
}

// The section registry (GET /api/website/registry) — the single source of truth the
// editor builds its settings panels + theme panel from. Mirrors internal/website
// (registry.go + looks.go); Go is the authority, this is the hand-written TS twin.
export type WebsiteSettingKind =
  | "text" | "textarea" | "richtext" | "image" | "color_scheme"
  | "range" | "select" | "checkbox" | "product_list" | "url"
  | "date" | "embed_url";
export interface WebsiteSettingOption { value: string; label: string }
export interface WebsiteSetting {
  id: string;
  label: string;
  kind: WebsiteSettingKind;
  help?: string;
  default?: unknown;
  max_len?: number; // text/textarea/richtext/url/color_scheme rune cap
  max_items?: number; // product_list id cap
  min?: number; // range
  max?: number;
  step?: number;
  unit?: string;
  options?: WebsiteSettingOption[]; // select
  allow_hosts?: string[]; // embed_url: the iframe-src host allow-list (S4: Google Maps only)
  // embed selects the embed_url normalizer/cage (S6 §0.1): "" = the Maps host-allow-list
  // path (untouched); "youtube"/"instagram" = reconstruct-not-allow-list to a fixed
  // nocookie / /embed src. Defense-in-depth is still on allow_hosts.
  embed?: string; // "" | "youtube" | "instagram"
  // appearance marks a pure-visual display option (WEBSITE_SECTION_OPTIONS_SPEC §1a): the
  // editor groups it under an "Appearance" header and the generation vocab omits it.
  // Render-side the flag is inert — every appearance setting still rides Section.settings.
  appearance?: boolean;
}
export interface WebsiteBlockDef { type: string; label: string; max: number; settings: WebsiteSetting[] }
export interface WebsitePreset {
  id: string;
  name: string;
  settings?: Record<string, unknown>;
  blocks?: { type: string; settings?: Record<string, unknown> }[];
}
export interface WebsiteSectionDef {
  type: string;
  label: string;
  legacy: boolean;
  settings: WebsiteSetting[];
  blocks?: WebsiteBlockDef[];
  presets: WebsitePreset[];
}
export interface WebsiteSchemeRole { id: string; label: string; contrast?: string }
export interface WebsiteNumberControl {
  id: string;
  label: string;
  min: number;
  max: number;
  step: number;
  default: number;
  unit?: string;
}
export interface WebsiteLook {
  id: string;
  name: string;
  schemes: WebsiteScheme[];
  heading_font: string;
  body_font: string;
  heading_scale: number;
  body_scale: number;
  section_spacing: number;
  content_width: number;
  corner_radius: number;
  border_width: number;
  shadow: string;
}
export interface WebsiteThemeControls {
  scheme_roles: WebsiteSchemeRole[];
  min_schemes: number;
  max_schemes: number;
  contrast_min: number;
  fonts: string[];
  shadows: string[];
  tokens: WebsiteNumberControl[];
  looks: WebsiteLook[];
}
// WebsitePagePreset — a named "Add page" starter (About/Contact/policies): a ready Page
// (handle/title/kind/nav) + its section list. The editor clones it into config.pages.
// Mirrors internal/website PagePreset.
export interface WebsitePagePreset {
  id: string;
  name: string; // label in the "Add page" chooser
  handle: string;
  title: string;
  kind: "page" | "policy";
  nav: PageNav;
  sections: WebsiteSection[];
}
// WebsiteProductTemplateControls describes the product-page template panel: the built-in
// defaults + the CLOSED trust-badge vocabulary the toggle set renders from (one source).
export interface WebsiteProductTemplateControls {
  defaults: WebsiteProductTemplate;
  trust_badges: string[];
}
export interface WebsiteRegistry {
  sections: WebsiteSectionDef[];
  setting_kinds: WebsiteSettingKind[];
  theme: WebsiteThemeControls;
  // S9 multi-page (additive): the "Add page" presets + the product-page template panel.
  page_presets?: WebsitePagePreset[];
  product_template?: WebsiteProductTemplateControls;
}

// ── "Ask SmartSeller" assist (WEBSITE_V4 S8) — chat-to-edit ───────────────────
// The assistant is a BOUNDED editor: the owner types an instruction, the server turns
// it into TYPED ops, applies each to the config, then re-runs the SAME Config.Validate
// the manual editor passes — so it can only produce what the editor can (no raw HTML/
// URLs/colours/prices; product ids filtered to the real catalogue; ≤12 sections; …).
// State travels IN the config (not a chat log) → bounded tokens + coherent multi-turn.
// 0-token render is preserved (typed ops only). See WEBSITE_V4_S8_ASSISTANT_SPEC.md §8.
export interface AssistScope { section_index: number }
export interface AssistRequest {
  instruction: string; // ≤500 runes (server also caps)
  scope?: AssistScope; // present when a section is selected (scoped rewrite/regenerate)
  config: WebsiteConfig; // the current DRAFT — the durable state carrier
  prev_question?: string; // the last clarify question, for a coherent multi-turn answer
}
export type AssistStatus = "applied" | "clarify" | "refused" | "suggest";
export interface AssistSuggestion { type: string; reason: string }
export interface AssistChanged { section_indexes?: number[]; theme?: boolean }
// One response envelope; the populated fields depend on `status`. ONLY `applied` carries
// a config to apply — clarify/refused/suggest never mutate the draft.
export interface AssistResponse {
  status: AssistStatus;
  config?: WebsiteConfig; // applied: the server-validated next config
  summary?: string[]; // applied: plain-language bullets of what changed
  changed?: AssistChanged; // applied: which section indexes / theme changed (pulse target)
  question?: string; // clarify: a real question (beats hallucinating an answer)
  options?: string[]; // clarify: tappable option chips
  message?: string; // refused: the honest boundary
  suggestions?: AssistSuggestion[]; // suggest: proposed add-sections (owner taps Add)
}
// Reviews & ratings (Tier 2).
export interface Review {
  id: string;
  product_id: number;
  author: string;
  rating: number; // 1–5
  body?: string;
  created_at: string;
}
export interface ProductRating {
  avg: number;
  count: number;
}
// PublicSite is what the storefront SSR route fetches (no auth).
export interface PublicSite {
  slug: string;
  template: string;
  config: WebsiteConfig;
  products: Product[];
  ratings?: Record<string, ProductRating>; // product_id (string key) → aggregate
  categories?: string[]; // ordered category names (owner's display order)
  testimonials?: ReputationResponse[]; // approved Google reviews (when "show on website" is on)
  // S4 renderer flags (additive). reviewsSummary = the HONEST avg★ + count over the
  // approved reviews actually shown (null when none) — the google-reviews summary
  // never claims a Google total the visitor can't see. razorpaySecure = whether the
  // store is Razorpay-connected, so the trust-strip "razorpay_secure" badge renders
  // only when the claim is true.
  reviewsSummary?: { avg: number; count: number } | null;
  razorpaySecure?: boolean;
  // S9 multi-page (additive). productHandles = every ACTIVE product's /p/<handle>
  // (sitemap + prefetch); productTemplate = the RESOLVED product-page template
  // (defaults applied when the owner set none) — render /p/<handle> from this.
  productHandles?: string[];
  productTemplate?: WebsiteProductTemplate;
}

// PublicProductPage is what GET /public/site/{slug}/product/{handle} returns (S9): the
// live product (+ its canonical handle), same-category-first related products, the
// aggregate rating, and the review list. Price/stock come from the LIVE catalogue.
export interface PublicProductPage {
  slug: string;
  product: Product; // carries `handle` (canonical)
  canonicalHandle: string; // 301 target when the request handle's slug prefix drifted
  related: Product[]; // each carries `handle`
  rating: ProductRating;
  reviews: Review[];
}

// ── Orders & payments (Phase G1.5) ────────────────────────────────────────────
export interface OrderItem {
  product_id: number;
  name: string;
  variant?: string; // selected option label, when the product has variants
  price: string;
  amount_each: number; // paise
  qty: number;
  kind: "product" | "service";
}
export type OrderStatus =
  | "pending" | "confirmed" | "packed" | "shipped" | "out_for_delivery" | "delivered" | "cancelled" | "returned";
export interface Order {
  id: string;
  workspace_id: string;
  // What created the order: web = storefront checkout, whatsapp = the bot (staff-created
  // orders are also stamped whatsapp), brain = the Assistant's growth loop, recovery =
  // win-back, counter = a pet-shop counter bill (POST /api/pet/bills). The courier only
  // advances status — it never creates an order.
  source: "web" | "whatsapp" | "brain" | "recovery" | "counter";
  kind: "order" | "booking";
  customer_name: string;
  customer_phone: string;
  customer_addr: string;
  note?: string;
  items: OrderItem[];
  subtotal?: number; // paise breakdown (Tier 2)
  discount?: number;
  delivery_fee?: number;
  tax?: number;
  tax_label?: string;
  coupon_code?: string;
  amount: number; // grand total, paise
  currency: string;
  status: OrderStatus;
  payment_status: "unpaid" | "paid" | "failed" | "refunded";
  payment_provider: string;
  payment_ref: string;
  // Delivery (B1) — set once a courier shipment is created. Absent on orders with no
  // shipment. The specific courier NAME is NOT persisted here — it comes back only on
  // the ship response (see api.shipOrder / ShipResult).
  delivery_provider?: string;
  shipment_id?: string;
  awb?: string;
  tracking_url?: string;
  created_at: string;
  updated_at: string;
  // Set only when this order was staff-converted from a chat lead (E4-lighter);
  // absent for the common case of a direct storefront/WhatsApp purchase.
  source_bot_id?: string;
  source_wa_id?: string;
}
// PaymentAccount is the owner-facing view of a workspace's gateway connection
// (no secrets — they're write-only).
export interface PaymentAccount {
  provider: string;
  key_id: string;
  enabled: boolean;
  connected: boolean;
}
// PayIntent is what the storefront pay screen renders.
export interface PayIntent {
  provider: string;
  ref: string;
  amount: number;
  currency: string;
  params?: Record<string, unknown>;
}

// ── Delivery (B1) — courier connection (Shiprocket) ───────────────────────────
export interface DeliveryPickup {
  pickup_location: string; // the pickup-address nickname registered in Shiprocket
  length?: number;  // optional default package dimensions (cm)
  breadth?: number;
  height?: number;
  weight?: number;  // optional default package weight (kg)
}
// DeliveryAccount is the owner-facing view of a workspace's courier connection.
// No secrets — the Shiprocket API-user password is write-only. webhook_url/token are
// present only when connected.
export interface DeliveryAccount {
  provider: string; // "shiprocket"
  enabled: boolean;
  connected: boolean;
  pickup: DeliveryPickup;
  webhook_url?: string;
  webhook_token?: string;
}
// ── Connections — connect an external store (v1: WooCommerce) ────────────────
// A StoreConnection is the owner-facing view of a workspace's external-store link.
// No secrets — the WooCommerce consumer_secret is write-only (never returned).
// imported_count / last_import_at are server-derived, read-only in the UI.
export interface StoreConnection {
  platform: string; // "woocommerce"
  connected: boolean;
  site_url: string;
  status: string; // "connected" | "disconnected"
  last_validated_at?: string;
  last_import_at?: string;
  imported_count: number;
}
// ShipResult is the POST /api/orders/{id}/ship response — a freshly created courier
// shipment. `courier` is the specific carrier Shiprocket assigned and is returned
// HERE only (it is not persisted on the Order).
export interface ShipResult {
  order_id: string;
  awb: string;
  courier: string;
  shipment_id: string;
  tracking_url: string;
  status: string;
}

// formatINR renders paise as ₹ with Indian digit grouping. Paise are shown only
// when non-zero (₹249, ₹249.50) — matching the backend's FormatINR so a preview
// never disagrees with the stored value.
export function formatINR(paise: number): string {
  const neg = paise < 0;
  const abs = Math.abs(Math.trunc(paise));
  const rupees = Math.trunc(abs / 100).toLocaleString("en-IN");
  const sub = abs % 100;
  const body = sub ? `${rupees}.${String(sub).padStart(2, "0")}` : rupees;
  return (neg ? "-₹" : "₹") + body;
}

// storeUrl returns a published storefront's public URL: the real subdomain
// <slug>.smartseller.in in production, or a path-based fallback in dev/preview
// (where the wildcard subdomain doesn't resolve).
export function storeUrl(slug: string): string {
  if (typeof window !== "undefined") {
    const host = window.location.hostname;
    if (host.endsWith(ROOT_DOMAIN)) return storefrontUrl(slug);
    return `${window.location.origin}/storefront/${slug}`;
  }
  return storefrontUrl(slug);
}

// ── Customer 360 — unified customer view (aggregated by phone) ────────────────
export type CustomerSummary = {
  phone: string;
  name: string;
  opt_in_status?: string;
  tags?: string[];
  channels: string[];
  orders: number;
  total_spent: number; // paise: paid orders + every counter bill not cancelled (paid or due)
  /** paise: the part of total_spent still owed (due counter bills not yet paid). */
  total_due?: number;
  conversations: number;
  needs_attention: boolean;
  last_activity: string;
};
// One entry in the customer's key-events timeline (mirrors the Go CustomerEvent — Go is
// the authority). The timeline is KEY EVENTS ONLY, newest first (no per-message dump).
export type CustomerEventKind = "order" | "enquiry" | "review" | "feedback" | "first_contact";
export type CustomerEvent = {
  at: string; // RFC3339
  kind: CustomerEventKind;
  text: string;
  // `meta` is a plain string (matches the backend): for kind="order" it's the order id
  // (links back to `orders`); for kind="enquiry" it's the buying intent
  // ("none"|"low"|"medium"|"high"|""); empty for the other kinds.
  meta?: string;
};
export type CustomerProfile = {
  phone: string;
  bot_id?: string; // owning WhatsApp bot for the in-app chat deep link; "" for web/IG-only contacts
  name: string;
  email?: string;
  opt_in_status?: string;
  tags?: string[];
  channels: string[];
  orders: Order[];
  total_spent: number;
  /** paise: the part of total_spent still owed (due counter bills not yet paid). */
  total_due?: number;
  message_count: number; // persisted messages on this profile (replaces the dropped `messages` array)
  first_seen?: string; // RFC3339, first message exchanged (channel first-contact)
  last_message?: StoredMessage | null; // most-recent message preview (one row, not the thread)
  reputation?: { id: string; rating: number; route: string; review_text?: string; feedback?: string; contact?: string; created_at: string }[];
  timeline: CustomerEvent[];
};

// ── The Brain (Growth Intelligence Engine) ──────────────────────────────────
export type IntelAgent = {
  slug: string;
  name: string;
  description: string;
  skill_prompt: string;
  model_tier: string; // fast | smart
  data_scope: string; // all|customers|orders|marketing|website|ads
  enabled: boolean;
  position: number;
  goal?: string; // per-business override only
};

export type Capability = { id: string; title: string; description: string };

export type Recommendation = {
  id: string;
  agent_slug: string;
  capability_id: string;
  title: string;
  rationale: string;
  target?: string;
  impact_score: number;
  urgency: "do_now" | "today" | "this_week"; // S1 tier — ranks + colours the brief (§4)
  status: string; // suggested|approved|dismissed|executed
  created_at: string;
};

// ── Recommendation execution (BRAIN_V2 S3 — the "send flow") ─────────────────
// RecLane mirrors intel.Lane() (Go is the authority) so the brief knows a rec's lane
// BEFORE any network call: inbox = a per-person one-tap navigate; campaign = the
// prepared-draft → review → send panel; none = informational (acknowledged, never sent).
export type RecLane = "inbox" | "campaign" | "none" | "billing";
const REC_LANE: Record<string, RecLane> = {
  reply_enquiry: "inbox",
  address_complaint: "inbox",
  winback_whatsapp: "campaign",
  abandoned_cart_nudge: "campaign",
  launch_campaign: "campaign",
  recommend_upsell: "campaign",
  request_review: "campaign",
  restock_alert: "none",
  teach_bot_answer: "inbox", // → /bots/{id}/teach
  // Cross-sell (S5): the owner-facing "billing" lane — deep-links /billing, never sends.
  crosssell_website: "billing",
  crosssell_whatsapp: "billing",
  crosssell_reviews: "billing",
};
export function recLane(capabilityId: string): RecLane {
  return REC_LANE[capabilityId] ?? "none";
}

// SendResult is the POST /api/recommendations/{id}/send response (intel_exec.go is the
// authority). Discriminated on `lane`:
//   • "inbox"    — navigate to a conversation / feedback tab + the drafted reply; the rec
//                  is marked executed. bot_id may be "" ⇒ resolve via listBots.
//   • "campaign" — a prepared draft: built (campaign_id) OR needs a template (handoff)
//                  OR already linked (already_linked). `connected` gates the Send button.
//   • ""         — intel.LaneNone: informational, acknowledged (restock_alert).
export interface SendInboxResult {
  lane: "inbox";
  nav: "conversations" | "reviews_feedback" | "teach_bot";
  message: string;
  bot_id: string; // "" ⇒ resolve via listBots (first non-disabled bot)
  status: string;
}
export interface SendCampaignResult {
  lane: "campaign";
  handoff?: "template_needed"; // present ⇒ no approved template yet (no campaign_id)
  campaign_id?: string; // draft-built + already_linked
  already_linked?: boolean; // idempotent re-send
  message?: string; // absent on already_linked
  audience_count?: number;
  matched?: number;
  opted_in_count: number;
  connected: boolean; // a WhatsApp number is linked ⇒ Send is live
  audience_sample?: string[]; // NAMES only; may be SHORTER than audience_count (nameless omitted)
}
export interface SendNoneResult {
  lane: ""; // intel.LaneNone
  status: string;
}
// billing (S5 cross-sell) — targets the OWNER: marks the rec executed + hands back where to
// go (/billing?product=<sku>). No audience, no PII, never a send. Re-send ⇒ 409.
export interface SendBillingResult {
  lane: "billing";
  product: string; // website | whatsapp | reviews
  url: string; // /billing?product=<sku>
  status: string;
}
export type SendResult = SendInboxResult | SendCampaignResult | SendNoneResult | SendBillingResult;

// ── Brain campaign loop — "Draft it for me" (draft-template) ──────────────────
// POST /api/recommendations/{id}/draft-template does ONE LLM call: it writes a WhatsApp
// message, saves it as a template (which needs a one-time WhatsApp approval), and wires a
// draft campaign to a smart-audience segment. mode "template_drafted" = a fresh template
// awaits approval — open builder_url to review/submit; "ready" = an approved template
// already exists and the campaign is prepared. audience_sample is NAMES only (≤5, never
// phones). builder_url is always "/broadcasts/templates?open=<template_id>".
export interface DraftTemplateResult {
  mode: "template_drafted" | "ready";
  template_id: string;
  campaign_id: string;
  audience_count: number;
  opted_in_count: number;
  audience_sample: string[];
  segment: { id: string; title: string };
  builder_url: string;
}

// ── Snapshot v2 compact lines (mirror internal/intel types.go — Go is the authority) ──
export type ProductBrief = { name: string; qty: number; revenue_paise: number };
export type StockBrief = { name: string; stock: string; sold_30d: number };
export type Festival = { name: string; date: string; days_away: number };
export type CampaignBrief = { name: string; sent: number; delivered: number; read: number; sent_at: string };

// BriefSnapshot mirrors internal/intel BusinessSnapshot. S2 renders almost none of it
// (the snapshot's job is smarter recs, not chrome); the fields are kept honest + complete
// so the type never lies about the payload. Money is integer paise (render with formatINR).
export type BriefSnapshot = {
  identity?: string;
  growth_goals?: string;
  // headline trend numbers
  revenue_7d_paise: number;
  revenue_prev7d_paise: number;
  revenue_30d_paise: number;
  orders_7d: number;
  orders_prev7d: number;
  orders_total: number;
  orders_paid: number;
  customers_total: number;
  // action counters
  winback_count: number;
  dormant_count: number;
  abandoned_count: number;
  needs_reply_count: number;
  complaints_count: number; // unhappy customers to respond to (was missing from the type)
  opted_in_audience: number;
  // product intelligence
  top_products_7d?: ProductBrief[];
  top_products_30d?: ProductBrief[];
  declining_products?: ProductBrief[];
  restock_alerts?: StockBrief[];
  never_sold?: string[];
  abandoned_value_paise: number;
  abandoned_products?: string[];
  // aggregates + pulses
  aov_30d_paise: number;
  repeat_rate_pct: number;
  new_customers_7d: number;
  enquiries_7d: number;
  reviews_avg_30d: number;
  reviews_count_30d: number;
  last_campaign?: CampaignBrief;
  upcoming_festivals?: Festival[];
};

export type Brief = {
  enabled?: boolean; // false when the engine is unavailable
  workspace_id?: string;
  snapshot?: BriefSnapshot;
  summary?: string;
  recommendations?: Recommendation[];
  // proof is the S3-fed "this week you shipped N actions" receipt; optional + hidden
  // until real data exists (rendered only when actions_7d > 0).
  proof?: { actions_7d: number; customers_returned: number; revenue_paise: number };
  generated_at?: string;
};

// ── Product import — "bring your store with you" (WEBSITE_V4 S1) ──────────────
// Mirrors internal/importer (the Go single source of truth). Money is integer
// paise everywhere (render ₹ with formatINR). The preview is only populated by
// the backend while status === "preview_ready".
export type ImportPlatform = "shopify" | "csv" | "scan" | "";
export type ImportStatus =
  | "pending" | "fetching" | "preview_ready" | "importing" | "done" | "failed";

// ImportWarning is one human-readable issue (job-level or per-row). `value`
// carries context (e.g. the detected currency code on a "currency" warning).
export interface ImportWarning {
  code: string; // currency | variants | truncated | product_cap | images | price | row_failed | row_status | unkeyed_row | image_budget | scan_file
  message: string;
  value?: string;
  count?: number;
}
export interface ImportVariantOption {
  label: string;
  price_paise?: number;
  stock?: string;
}
export interface ImportVariantGroup {
  name?: string;
  options?: ImportVariantOption[];
}
// ImportPreviewRow is one normalized product awaiting the owner's confirmation.
// Keyed by source_id (used for select/deselect + category overrides on confirm).
export interface ImportPreviewRow {
  name: string;
  price_paise: number;
  mrp_paise?: number;
  description?: string;
  category?: string;
  image_urls?: string[];
  stock?: string; // "" untracked | "0" sold out | "N" count
  variants?: ImportVariantGroup;
  kind?: string; // product | service
  currency?: string; // detected ISO code; "" = undetected
  source_id: string;
  source_url?: string;
  warnings?: ImportWarning[];
}
// ScanCandidate is ONE extracted row from a catalogue scan (photo/PDF price
// list), awaiting the owner's review. Price is a display STRING exactly as
// printed — "" when the price was unreadable (price_unreadable flags it; the
// owner fills it in; the backend NEVER guesses a price). Commit the owner's
// final edited rows with addScannedProducts.
export interface ScanCandidate {
  id: string; // job-unique row key ("scan-1", …) for select/edit state
  name: string;
  price: string; // as printed; "" when missing/unreadable
  section: string; // menu/list heading as printed; "" if none
  description: string;
  kind: string; // "product" | "service"
  price_unreadable: boolean;
  low_confidence: boolean; // double-check this row (no readable price / fragment name)
  duplicate: boolean; // name matches the catalogue or an earlier row (case-insensitive)
}

export interface ImportJob {
  id: string;
  source: ImportPlatform;
  source_url?: string;
  status: ImportStatus;
  total: number;
  imported: number;
  failed: number;
  skipped: number; // rows left alone on purpose (they belong to the other mode)
  warnings: ImportWarning[];
  preview?: ImportPreviewRow[]; // present ONLY while status === "preview_ready"
  candidates?: ScanCandidate[]; // scan jobs only; present ONLY at "preview_ready"
  error?: string;
  created_at?: string;
  updated_at?: string;
}
// FoundProducts — the setup wizard's catalogue handoff: /api/bots/generate parks
// any products it finds as a normal import job (status preview_ready, fetchable
// via getImport) and returns this summary. names = the first 5 product names.
export interface FoundProducts {
  job_id: string;
  count: number;
  names: string[];
}
// ImportConfirm is the owner's preview decision. Omit selected_ids to import all;
// category_overrides maps source_id → category. currency_decision must be "keep"
// when the job carries a "currency" warning (numerals import as-is in ₹).
export interface ImportConfirm {
  selected_ids?: string[];
  category_overrides?: Record<string, string>;
  bulk_category?: string;
  currency_decision?: "keep";
}

// hasImportWarning reports whether a job carries a warning with the given code
// (the currency gate keys off code === "currency").
export function hasImportWarning(job: ImportJob | null, code: string): boolean {
  return !!job?.warnings?.some((w) => w.code === code);
}

// A chat's API path. Each id is percent-encoded so a "/", "?" or "#" can never
// reach another route; ":" stays literal because chi matches the raw path and
// does not decode params, and every web/Instagram chat id carries one.
const convoPath = (botId: string, waId: string) =>
  `/api/bots/${encodeURIComponent(botId)}/conversations/${encodeURIComponent(waId).replace(/%3A/gi, ":")}`;

export const api = {
  listBots: () => req<BotConfig[]>("/api/bots"),
  getBot: (id: string) => req<BotConfig>(`/api/bots/${id}`),
  createBot: (cfg: BotConfig) =>
    req<BotConfig>("/api/bots", { method: "POST", body: JSON.stringify(cfg) }),
  updateBot: (id: string, cfg: BotConfig) =>
    req<BotConfig>(`/api/bots/${id}`, {
      method: "PUT",
      body: JSON.stringify(cfg),
    }),
  deleteBot: (id: string) =>
    req<void>(`/api/bots/${id}`, { method: "DELETE" }),
  // Draft/publish (#7). Autosave edits to the DRAFT (the live bot keeps running the
  // published prompt/templates); publish promotes draft→live; discard drops it.
  // keepalive lets a tab-close / page-unload autosave still land (the editor sets it on
  // its visibilitychange/pagehide flush, where an awaited fetch would be cancelled).
  saveBotDraft: (id: string, systemPrompt: string, templates: Template[], keepalive = false) =>
    req<{ has_draft: boolean }>(`/api/bots/${id}/draft`, {
      method: "PUT",
      body: JSON.stringify({ system_prompt: systemPrompt, templates }),
      ...(keepalive ? { keepalive: true } : {}),
    }),
  publishBotDraft: (id: string) =>
    req<BotConfig>(`/api/bots/${id}/publish`, { method: "POST" }),
  discardBotDraft: (id: string) =>
    req<void>(`/api/bots/${id}/discard`, { method: "POST" }),
  listConversations: (botId: string) =>
    req<ConversationSummary[]>(`/api/bots/${encodeURIComponent(botId)}/conversations`),
  conversationMessages: (botId: string, waId: string) =>
    req<ConversationThread>(convoPath(botId, waId)),
  replyConversation: (botId: string, waId: string, text: string) =>
    req<void>(`${convoPath(botId, waId)}/reply`, {
      method: "POST",
      body: JSON.stringify({ text }),
    }),
  /** Clear this chat's needs-reply without sending anything or pausing the AI (any channel). 204. */
  markConversationHandled: (botId: string, waId: string) =>
    req<void>(`${convoPath(botId, waId)}/handled`, { method: "POST" }),
  conversationTemplates: (botId: string, waId: string) =>
    req<ConversationTemplates>(`${convoPath(botId, waId)}/templates`),
  /** Send an approved template into a chat (works outside the 24-hour window). 200 = the
   *  stored outbound message; refusals carry `code` (params_invalid, opted_out, …). */
  sendConversationTemplate: (botId: string, waId: string, templateId: string, params: string[]) =>
    req<StoredMessage>(`${convoPath(botId, waId)}/template`, {
      method: "POST",
      body: JSON.stringify({ template_id: templateId, params }),
    }),
  // Upload + send a file (image/document) in one call. Returns a StoredMessage for the
  // optimistic bubble. On failure throws a MediaSendError carrying `.status` (HTTP) and
  // `.code` (server error code, when present) so the caller maps a friendly message.
  replyConversationMedia: async (
    botId: string,
    waId: string,
    file: File,
    kind: "image" | "document",
    caption?: string,
  ): Promise<StoredMessage> => {
    const fd = new FormData();
    fd.append("file", file);
    fd.append("kind", kind);
    if (caption) fd.append("caption", caption);
    const { data } = await supabase.auth.getSession();
    const token = data.session?.access_token;
    const res = await fetch(`${API_BASE}${convoPath(botId, waId)}/media`, {
      method: "POST",
      headers: token ? { Authorization: `Bearer ${token}` } : {},
      body: fd,
    });
    if (!res.ok) {
      let code: string | undefined;
      let message = `HTTP ${res.status}`;
      try {
        const b = await res.json();
        if (b?.code) code = b.code;
        if (b?.message) message = b.message;
        else if (b?.error) message = b.error;
      } catch {
        /* non-JSON error body */
      }
      const err: MediaSendError = new Error(message);
      err.status = res.status;
      err.code = code;
      throw err;
    }
    return res.json() as Promise<StoredMessage>;
  },
  // Pause / resume the AI for a SINGLE conversation (wa-golive item 2). resume_minutes
  // is accepted but not yet wired server-side — the auto-resume is a fixed 12h.
  setConversationPause: (botId: string, waId: string, paused: boolean, resumeMinutes?: number) =>
    req<PauseState>(`${convoPath(botId, waId)}/pause`, {
      method: "PUT",
      body: JSON.stringify({ paused, ...(resumeMinutes ? { resume_minutes: resumeMinutes } : {}) }),
    }),
  // Shared catalogue (Phase F.5): products are workspace-owned and power every
  // channel (WhatsApp, Website, …). These hit the top-level /api/products routes
  // which are scoped to the caller's workspace by the backend.
  listCatalogue: () => req<Product[]>(`/api/products`),
  saveCatalogueProduct: (p: Product) =>
    p.id
      ? req<Product>(`/api/products/${p.id}`, { method: "PUT", body: JSON.stringify(p) })
      : req<Product>(`/api/products`, { method: "POST", body: JSON.stringify(p) }),
  deleteCatalogueProduct: (pid: number) =>
    req<void>(`/api/products/${pid}`, { method: "DELETE" }),

  // ── Product import ("bring your store with you", WEBSITE_V4 S1) ─────────────
  // Start from a store URL (JSON) → 202 async job (poll getImport). Errors:
  // 400 bad url, 422 unsupported platform (message suggests CSV), 409 already
  // running, 429 rate limited.
  startImport: (url: string) =>
    req<ImportJob>("/api/import", { method: "POST", body: JSON.stringify({ url }) }),
  // Start from an uploaded export CSV (Shopify product export, ≤5MB). Multipart,
  // so it uses multipartReq (req() forces JSON). Lands directly in preview_ready.
  startImportCSV: (file: File): Promise<ImportJob> => {
    const fd = new FormData();
    fd.append("file", file);
    return multipartReq<ImportJob>("/api/import", fd);
  },
  // Poll job status/progress. The preview array is present only at preview_ready.
  getImport: (id: string) => req<ImportJob>(`/api/import/${id}`),
  // Apply the preview decision and start the import phase → 202 job (poll again).
  confirmImport: (id: string, body: ImportConfirm) =>
    req<ImportJob>(`/api/import/${id}/confirm`, { method: "POST", body: JSON.stringify(body) }),

  // ── Catalogue scan (photo/PDF price-list extract, wa-launch #4) ─────────────
  // Upload ≤5 files (JPG/PNG/WEBP ≤5MB each, PDF ≤10MB, ≤15MB total) → 202 job.
  // Poll getImport(id); at preview_ready the job carries `candidates` for the
  // review step. Errors: 400 bad upload, 409 already running, 429 rate limited,
  // 501 scanning unavailable, 503 busy (retry). Multipart, via multipartReq.
  startImportScan: (files: File[]): Promise<ImportJob> => {
    const fd = new FormData();
    for (const f of files) fd.append("files", f);
    return multipartReq<ImportJob>("/api/import/scan", fd);
  },
  // Commit the owner's FINAL edited rows from the scan review (≤200/batch).
  // Writes through the same path as a manual add — price stays the owner's
  // string. All-or-nothing: a 400 carries `rows: [{index, error}]` for the
  // invalid entries and nothing is written.
  addScannedProducts: (products: Product[]) =>
    req<{ products: Product[]; count: number }>("/api/products/bulk", {
      method: "POST",
      body: JSON.stringify({ products }),
    }),

  // Payments — per-merchant gateway connection (Razorpay).
  getPaymentAccount: () => req<PaymentAccount>(`/api/payments`),
  savePaymentAccount: (body: { provider?: string; key_id: string; key_secret?: string; webhook_secret?: string; enabled: boolean }) =>
    req<PaymentAccount>(`/api/payments`, { method: "PUT", body: JSON.stringify(body) }),
  testPaymentAccount: () => req<{ ok: boolean; message?: string }>(`/api/payments/test`, { method: "POST" }),
  deletePaymentAccount: () => req<void>(`/api/payments`, { method: "DELETE" }),

  // Delivery — per-workspace courier connection (Shiprocket). Admin-gated server-side.
  // saveDelivery connects + enables the account; email/password are write-only.
  getDelivery: () => req<DeliveryAccount>(`/api/delivery`),
  saveDelivery: (body: { email: string; password: string; pickup: DeliveryPickup }) =>
    req<DeliveryAccount>(`/api/delivery`, { method: "PUT", body: JSON.stringify(body) }),
  deleteDelivery: () => req<void>(`/api/delivery`, { method: "DELETE" }),
  regenerateDeliveryWebhook: () =>
    req<{ webhook_url: string; webhook_token: string }>(`/api/delivery/regenerate-webhook`, { method: "POST" }),

  // Connections — connect an external store so it feeds the shared catalogue.
  // consumer_secret is write-only; never returned by the API. Errors carry an
  // HTTP status (400/502/429/409) the UI maps to a friendly message.
  listConnections: () => req<{ connections: StoreConnection[] }>(`/api/connections`),
  connectWoocommerce: (body: { site_url: string; consumer_key: string; consumer_secret: string }) =>
    req<StoreConnection>(`/api/connections/woocommerce/connect`, { method: "POST", body: JSON.stringify(body) }),
  importWoocommerce: () =>
    req<{ imported: number }>(`/api/connections/woocommerce/import`, { method: "POST" }),
  syncWoocommerceOrders: () =>
    req<{ synced: number; more?: boolean }>(`/api/connections/woocommerce/sync-orders`, { method: "POST" }),
  disconnectWoocommerce: () => req<void>(`/api/connections/woocommerce`, { method: "DELETE" }),

  // Reviews pillar — Google reputation collection via QR. API resource is
  // "reputation" (the CRM label stays "Reviews"); /api/reviews is product reviews.
  getReputation: () => req<ReputationConfigResp>(`/api/reputation/config`),
  saveReputation: (body: ReputationInput) =>
    req<ReputationConfigResp>(`/api/reputation/config`, { method: "PUT", body: JSON.stringify(body) }),
  listReputation: (route?: string) =>
    req<{ stats: ReputationStats; responses: ReputationResponse[] }>(
      `/api/reputation${route ? `?route=${route}` : ""}`,
    ),
  approveReview: (id: string, value: boolean) =>
    req<void>(`/api/reputation/${id}/approve`, { method: "PUT", body: JSON.stringify({ value }) }),
  handleFeedback: (id: string, value: boolean) =>
    req<void>(`/api/reputation/${id}/handled`, { method: "PUT", body: JSON.stringify({ value }) }),
  // Validate + fetch business details from a Google Place ID (or writereview URL).
  fetchPlace: (body: { place_id?: string; review_url?: string }) =>
    req<{ found: boolean; name?: string; category?: string; place_id?: string; error?: string }>(
      `/api/reputation/fetch-place`, { method: "POST", body: JSON.stringify(body) }),
  // Admin override — customise any client's reputation config.
  adminGetReputation: (wsID: string) => req<ReputationConfigResp>(`/api/admin/reputation/${wsID}`),
  adminSaveReputation: (wsID: string, body: ReputationInput) =>
    req<ReputationConfigResp>(`/api/admin/reputation/${wsID}`, { method: "PUT", body: JSON.stringify(body) }),

  // Categories — the optional, ordered top layer for products.
  listCategories: () => req<Category[]>(`/api/categories`),
  createCategory: (name: string) => req<Category>(`/api/categories`, { method: "POST", body: JSON.stringify({ name }) }),
  renameCategory: (id: string, name: string) => req<void>(`/api/categories/${id}`, { method: "PUT", body: JSON.stringify({ name }) }),
  deleteCategory: (id: string) => req<void>(`/api/categories/${id}`, { method: "DELETE" }),
  reorderCategories: (ids: string[]) => req<void>(`/api/categories/reorder`, { method: "PUT", body: JSON.stringify({ ids }) }),
  botStats: (botId: string) => req<BotStats>(`/api/bots/${botId}/stats`),
  dashboardStats: () => req<DashboardStats>("/api/stats"),
  // In-app test chat: runs the bot engine, no WhatsApp send, nothing persisted.
  // interactive=true mirrors a customer tapping a button/list option.
  // use_draft (#7): omit/true → test the draft when one exists, false → test the
  // published/live behaviour. Omitted from the body when undefined (default).
  testMessage: (
    botId: string,
    text: string,
    history: TestTurn[],
    interactive = false,
    useDraft?: boolean,
  ) =>
    req<{ messages: TestMessage[] }>(`/api/bots/${botId}/message`, {
      method: "POST",
      body: JSON.stringify({
        text,
        history,
        interactive,
        ...(useDraft === undefined ? {} : { use_draft: useDraft }),
      }),
    }),
  listEvents: (botId: string) => req<BotEvent[]>(`/api/bots/${botId}/events`),
  // --- Teach your bot (facts apply to the live bot immediately — no Publish step) ---
  getKnowledge: (botId: string) => req<KnowledgeView>(`/api/bots/${botId}/knowledge`),
  addFact: (botId: string, f: { question: string; answer: string; topic_key?: string }) =>
    req<KnowledgeFact>(`/api/bots/${botId}/knowledge/facts`, { method: "POST", body: JSON.stringify(f) }),
  updateFact: (botId: string, id: number, f: { question: string; answer: string; topic_key?: string }) =>
    req<KnowledgeFact>(`/api/bots/${botId}/knowledge/facts/${id}`, { method: "PUT", body: JSON.stringify(f) }),
  deleteFact: (botId: string, id: number) =>
    req<void>(`/api/bots/${botId}/knowledge/facts/${id}`, { method: "DELETE" }),
  answerQuestion: (botId: string, qid: number, answer: string, question?: string) =>
    req<KnowledgeFact>(`/api/bots/${botId}/knowledge/questions/${qid}/answer`, {
      method: "POST",
      body: JSON.stringify({ answer, ...(question ? { question } : {}) }),
    }),
  dismissQuestion: (botId: string, qid: number) =>
    req<void>(`/api/bots/${botId}/knowledge/questions/${qid}/dismiss`, { method: "POST" }),
  setBusinessType: (botId: string, businessType: string) =>
    req<void>(`/api/bots/${botId}/knowledge/business-type`, {
      method: "PUT",
      body: JSON.stringify({ business_type: businessType }),
    }),
  handleEvent: (botId: string, eventId: number) =>
    req<void>(`/api/bots/${botId}/events/${eventId}/handle`, { method: "POST" }),
  // --- public (UNAUTHENTICATED) chat: shareable link + widget ---
  publicBotInfo: (botId: string) =>
    fetch(`${API_BASE}/public/bots/${botId}`).then((r) =>
      r.ok ? (r.json() as Promise<{ name: string }>) : null,
    ),
  publicChat: (botId: string, text: string, session: string) =>
    fetch(`${API_BASE}/public/chat/${botId}`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ text, session }),
    }).then(async (r) => {
      if (!r.ok) throw new Error((await r.json().catch(() => ({}))).error || `HTTP ${r.status}`);
      return r.json() as Promise<{ session: string; messages: TestMessage[] }>;
    }),
  // --- public (UNAUTHENTICATED) review landing page (id = workspace id) ---
  publicReviewLanding: (id: string) =>
    fetch(`${API_BASE}/public/review/${id}`).then((r) =>
      r.ok
        ? (r.json() as Promise<{ business_name: string; category: string; review_url: string; enabled: boolean }>)
        : null,
    ),
  publicReviewSuggest: (id: string, rating: number) =>
    fetch(`${API_BASE}/public/review/${id}/suggest`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ rating }),
    }).then(async (r) => {
      if (!r.ok) throw new Error((await r.json().catch(() => ({}))).error || `HTTP ${r.status}`);
      return r.json() as Promise<{ suggestions: string[] }>;
    }),
  publicReviewSubmit: (id: string, body: { rating: number; intent: "google" | "feedback"; text?: string; feedback?: string; contact?: string }) =>
    fetch(`${API_BASE}/public/review/${id}/submit`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    }).then(async (r) => {
      if (!r.ok) throw new Error((await r.json().catch(() => ({}))).error || `HTTP ${r.status}`);
      return r.json() as Promise<{ route: string; review_url?: string }>;
    }),

  // Scrape a URL and draft a bot config with AI (not saved). Products are never
  // seeded from here any more (products-singleton): when the scrape finds a
  // catalogue the server parks it as a normal import job (preview_ready) and
  // returns found_products so the wizard can offer the SAME import review flow.
  generateBot: (url: string) =>
    req<BotConfig & { found_products?: FoundProducts }>("/api/bots/generate", {
      method: "POST",
      body: JSON.stringify({ url }),
    }),

  // Improve / reframe a bot's system prompt with AI (writes nothing). Two modes,
  // branched on change_request:
  //   - change_request empty   → setup reframe: draft_prompt is the owner's raw
  //     words; suggested_templates is populated.
  //   - change_request present → config edit: draft_prompt is the CURRENT prompt;
  //     suggested_templates is always [] (the config surface is prompt-only).
  improvePrompt: (body: { business_name?: string; draft_prompt: string; change_request?: string }) =>
    req<{ improved_prompt: string; suggested_templates: Template[]; summary: string[] }>(
      "/api/bots/improve-prompt",
      { method: "POST", body: JSON.stringify(body) },
    ),

  // ── Workspace ─────────────────────────────────────────────────────────────
  // Returns the current user's workspace (auto-created on first call).
  getWorkspace: () => req<Workspace>("/api/workspace"),
  // Updates workspace fields. PUT semantics: omitted fields stay unchanged —
  // send only what the user edited.
  updateWorkspace: (patch: { name?: string; pause_resume_minutes?: number }) =>
    req<Workspace>("/api/workspace", { method: "PUT", body: JSON.stringify(patch) }),

  // ── Platform admin ────────────────────────────────────────────────────────
  // Returns the caller's email + whether they are a platform admin.
  adminMe: () => req<{ email: string; is_admin: boolean }>("/api/admin/me"),
  // AI provider health (credits/auth/outage) — drives the admin red banner.
  adminAIHealth: () => req<AIHealth>("/api/admin/ai-health"),

  // Lists all Supabase users (platform admin only).
  adminListUsers: () =>
    req<{ users: AdminUser[]; total: number }>("/api/admin/users"),

  // Updates a user's plan and notes (platform admin only).
  adminUpdatePlan: (uid: string, plan: string, notes: string) =>
    req<void>(`/api/admin/users/${uid}/plan`, {
      method: "PUT",
      body: JSON.stringify({ plan, notes }),
    }),

  // Lists all bots on the platform (platform admin only).
  adminListBots: () => req<BotConfig[]>("/api/admin/bots"),

  // Lists all workspaces with owner + bots + channel statuses (platform admin only).
  adminListWorkspaces: () =>
    req<{ workspaces: AdminWorkspaceDetail[]; total: number; plan_enforced?: boolean }>("/api/admin/workspaces"),

  // ── Per-product packaging (PRODUCTS_PLAN.md) ───────────────────────────────
  // The live price book (admin-editable). NOTE: /api/plans, not /api/products —
  // /api/products is the shared product catalogue (different data).
  listProductPrices: () =>
    req<{ products: ProductPrice[] }>("/api/plans"),
  // The caller's per-product entitlement states.
  myProducts: () =>
    req<{ entitlements: Entitlement[] }>("/api/workspace/products"),
  // Add products to the caller's workspace in test mode (idempotent).
  seedMyProducts: (skus: string[]) =>
    req<void>("/api/workspace/products", { method: "POST", body: JSON.stringify({ skus }) }),
  // Go-live billing. Monthly = a Razorpay subscription (autopay, mode "subscription");
  // yearly = a one-time order (mode "order"). Then verify the signature.
  billingCheckout: (sku: string, period: string) =>
    req<{
      mode: "subscription" | "order";
      ref: string;
      amount: number;
      currency: string;
      key_id: string;
      razorpay_order_id?: string;
      razorpay_subscription_id?: string;
    }>("/api/billing/checkout", { method: "POST", body: JSON.stringify({ sku, period }) }),
  billingVerify: (body: {
    sku: string;
    period: string;
    razorpay_order_id?: string;
    razorpay_subscription_id?: string;
    razorpay_payment_id: string;
    razorpay_signature: string;
  }) =>
    req<{ ok: boolean; sku: string; state: string }>("/api/billing/verify", {
      method: "POST",
      body: JSON.stringify(body),
    }),
  // Meera inside the CRM — read-only helper; answers + deep-link buttons.
  assistantChat: (message: string, history: { role: string; text: string }[], page: string) =>
    req<{ text: string; links?: AssistantLink[] }>("/api/assistant/chat", {
      method: "POST",
      body: JSON.stringify({ message, history, page }),
    }),
  // WhatsApp message allowance: this month's usage, and buying 1,000-message packs
  // (₹100 each) — checkout creates a Razorpay order, verify credits it.
  getWhatsAppUsage: () => req<WhatsAppUsage>("/api/usage/whatsapp"),
  billingOverview: () => req<BillingOverview>("/api/billing/overview"),
  messagePackCheckout: (packs: number) =>
    req<{ mode: "order"; amount: number; currency: string; packs: number; key_id: string; razorpay_order_id: string }>(
      "/api/billing/messages/checkout",
      { method: "POST", body: JSON.stringify({ packs }) },
    ),
  messagePackVerify: (body: { razorpay_order_id: string; razorpay_payment_id: string; razorpay_signature: string }) =>
    req<{ ok: boolean; added: number; usage: WhatsAppUsage }>("/api/billing/messages/verify", {
      method: "POST",
      body: JSON.stringify(body),
    }),
  adminWorkspaceUsage: (wsID: string) => req<WhatsAppUsage>(`/api/admin/workspaces/${wsID}/usage`),
  adminAddMessages: (wsID: string, messages: number) =>
    req<WhatsAppUsage>(`/api/admin/workspaces/${wsID}/message-packs`, {
      method: "POST",
      body: JSON.stringify({ messages }),
    }),
  // Cancel a monthly autopay plan at the end of the current paid cycle.
  billingCancel: (sku: string) =>
    req<{ ok: boolean; sku: string; cancel_at_period_end: boolean }>("/api/billing/cancel", {
      method: "POST",
      body: JSON.stringify({ sku }),
    }),
  // Admin: read + edit the price book.
  // ── The Brain (Growth Intelligence Engine) ─────────────────────────────────
  getBrief: () => req<Brief>("/api/brief"),
  refreshBrief: () => req<Brief>("/api/brief/refresh", { method: "POST" }),
  getIntelAgents: () => req<IntelAgent[]>("/api/intel/agents"),
  updateIntelAgent: (slug: string, body: { skill_prompt: string | null; enabled: boolean | null; goal: string }) =>
    req<void>(`/api/intel/agents/${slug}`, { method: "PUT", body: JSON.stringify(body) }),
  updateIntelGoals: (goals: string) =>
    req<void>("/api/intel/goals", { method: "PUT", body: JSON.stringify({ goals }) }),
  updateRecommendation: (id: string, status: string) =>
    req<void>(`/api/recommendations/${id}`, { method: "PUT", body: JSON.stringify({ status }) }),
  // Prepare an approved recommendation for execution (BRAIN_V2 S3). Body {message?} is the
  // owner-edited draft (backend falls back to the stored draft, then a fresh one for the
  // campaign lane). Branches by lane — see SendResult. This PREPARES only; the actual
  // broadcast is the separate sendCampaign(campaign_id). 409 if already dismissed/executed.
  sendRecommendation: (id: string, message?: string) =>
    req<SendResult>(`/api/recommendations/${id}/send`, {
      method: "POST",
      body: JSON.stringify(message !== undefined ? { message } : {}),
    }),
  // Brain campaign loop: draft a WhatsApp message + template + a segment-wired draft
  // campaign from a recommendation (ONE LLM call — a second or two). 402 = entitlement
  // (req() fires the paywall event); other errors throw. See DraftTemplateResult.
  draftTemplateFromRec: (recId: string) =>
    req<DraftTemplateResult>(`/api/recommendations/${recId}/draft-template`, { method: "POST" }),
  // Admin: the global agent roster (default skills) + reference + per-business tuning.
  adminListAgents: () => req<IntelAgent[]>("/api/admin/agents"),
  adminUpdateAgent: (slug: string, body: IntelAgent) =>
    req<void>(`/api/admin/agents/${slug}`, { method: "PUT", body: JSON.stringify(body) }),
  adminCapabilities: () =>
    req<{ capabilities: Capability[]; data_scopes: string[] }>("/api/admin/capabilities"),
  adminWorkspaceAgents: (wsID: string) =>
    req<IntelAgent[]>(`/api/admin/workspaces/${wsID}/agents`),
  adminSetWorkspaceAgent: (wsID: string, slug: string, body: { skill_prompt: string | null; enabled: boolean | null; goal: string }) =>
    req<void>(`/api/admin/workspaces/${wsID}/agents/${slug}`, { method: "PUT", body: JSON.stringify(body) }),
  adminSetWorkspaceGoals: (wsID: string, goals: string) =>
    req<void>(`/api/admin/workspaces/${wsID}/goals`, { method: "PUT", body: JSON.stringify({ goals }) }),

  adminGetPricing: () =>
    req<{ products: ProductPrice[] }>("/api/admin/pricing"),
  adminSetPrice: (sku: string, body: Omit<ProductPrice, "sku">) =>
    req<void>(`/api/admin/pricing/${sku}`, { method: "PUT", body: JSON.stringify(body) }),
  // Admin: read + grant/revoke a workspace's products.
  adminWorkspaceProducts: (wsID: string) =>
    req<{ entitlements: Entitlement[] }>(`/api/admin/workspaces/${wsID}/products`),
  adminSetWorkspaceProduct: (
    wsID: string,
    sku: string,
    body: { state: string; period?: string; current_period_end?: string },
  ) =>
    req<void>(`/api/admin/workspaces/${wsID}/products/${sku}`, {
      method: "PUT",
      body: JSON.stringify(body),
    }),
  // Admin: switch a workspace's vertical ("pet_shop" = pet mode, "" = standard CRM).
  adminSetWorkspaceVertical: (wsID: string, vertical: string) =>
    req<void>(`/api/admin/workspaces/${encodeURIComponent(wsID)}/vertical`, {
      method: "PUT",
      body: JSON.stringify({ vertical }),
    }),
  // Admin: a pet-shop pilot's receipt readiness + last 7 days.
  adminWorkspacePet: (wsID: string) =>
    req<AdminWorkspacePet>(`/api/admin/workspaces/${encodeURIComponent(wsID)}/pet`),
  // Admin: SmartSeller Pets free trial (PET_API "Free trial"). Start also moves the end of
  // a running trial — `days` (1–90) always counts from today. 409 `paid_plan` /
  // `vertical_conflict`.
  adminTrialRequests: () =>
    req<{ requests: AdminTrialRequest[]; open_count: number }>("/api/admin/trial-requests?status=open"),
  adminStartPetTrial: (wsID: string, days: number) =>
    req<AdminPetTrialResult>(`/api/admin/workspaces/${encodeURIComponent(wsID)}/pet/trial`, {
      method: "POST",
      body: JSON.stringify({ days, pet_mode: true }),
    }),
  adminEndPetTrial: (wsID: string) =>
    req<void>(`/api/admin/workspaces/${encodeURIComponent(wsID)}/pet/trial`, { method: "DELETE" }),
  adminDeclineTrialRequest: (id: string) =>
    req<void>(`/api/admin/trial-requests/${encodeURIComponent(id)}/decline`, { method: "POST" }),
  adminWorkspaceBilling: (wsID: string) =>
    req<{ events: BillingRecord[] }>(`/api/admin/workspaces/${wsID}/billing`),
  // ADMIN_UX_AUDIT §4: B2 the attention queue, B3 pause/resume any bot (409 = refused, e.g. Meera).
  adminAttention: () => req<AdminAttention>("/api/admin/attention"),
  adminSetBotDisabled: (botID: string, disabled: boolean) =>
    req<{ bot: BotConfig }>(`/api/admin/bots/${encodeURIComponent(botID)}/disabled`, {
      method: "PUT",
      body: JSON.stringify({ disabled }),
    }),
  // Admin: the owner's push notifications (MOBILE_APP_PLAN S5). GET 503 = not available yet.
  adminWorkspaceNotifications: (wsID: string) =>
    req<AdminNotifications>(`/api/admin/workspaces/${encodeURIComponent(wsID)}/notifications`),
  adminRemoveNotificationDevices: (wsID: string) =>
    req<{ removed: number }>(`/api/admin/workspaces/${encodeURIComponent(wsID)}/notifications/devices`, { method: "DELETE" }),
  /** 200 {sent} | 422 no working device | 429 | 503 switched off. */
  adminSendTestNotification: (wsID: string) =>
    req<{ sent: number }>(`/api/admin/workspaces/${encodeURIComponent(wsID)}/notifications/test`, { method: "POST" }),
  // Wipe a workspace's content (bots/products/website/orders/…) — keeps the
  // workspace, subscription entitlements, and billing history. Platform admin only.
  adminResetWorkspace: (wsID: string) =>
    req<void>(`/api/admin/workspaces/${wsID}/reset`, { method: "POST" }),

  // Delete workspaces whose owner was removed from auth.users (orphans → "—" bot
  // rows). Cascades to their bots + content. Platform admin only.
  adminCleanupOrphanWorkspaces: () =>
    req<{ workspaces: number; bots: string[] }>("/api/admin/workspaces/cleanup-orphans", {
      method: "POST",
    }),

  // ── Admin task board (ADMIN_TASKS_LOGGING_PLAN.md Part A) ───────────────────
  adminListTasks: () =>
    req<{ tasks: AdminTask[]; total: number }>("/api/admin/tasks"),
  adminCreateTask: (body: AdminTaskInput) =>
    req<AdminTask>("/api/admin/tasks", { method: "POST", body: JSON.stringify(body) }),
  adminUpdateTask: (id: string, body: AdminTaskInput) =>
    req<void>(`/api/admin/tasks/${id}`, { method: "PUT", body: JSON.stringify(body) }),
  adminDeleteTask: (id: string) =>
    req<void>(`/api/admin/tasks/${id}`, { method: "DELETE" }),

  // ── Dev-flow / agent-ticketing (DEV-001) — READ-ONLY ────────────────────────
  // Writes happen via the cmd/ticket CLI (monitor-not-editor); the UI only reads.
  listDevelopments: () =>
    req<{ developments: Development[]; total: number }>("/api/admin/developments"),
  getDevelopment: (id: string) =>
    req<Development>(`/api/admin/developments/${id}`),

  // ── Logs & Analytics (ADMIN_TASKS_LOGGING_PLAN.md Part B) ───────────────────
  adminLogStats: (hours: number) =>
    req<LogStats>(`/api/admin/logs/stats?hours=${hours}`),
  adminLogRequests: (p: { kind?: string; status?: string; q?: string; page?: number; pageSize?: number } = {}) =>
    req<{ rows: RequestLogRow[]; total: number }>(
      `/api/admin/logs/requests?${new URLSearchParams({
        ...(p.kind ? { kind: p.kind } : {}),
        ...(p.status ? { status: p.status } : {}),
        ...(p.q ? { q: p.q } : {}),
        ...(p.page ? { page: String(p.page) } : {}),
        ...(p.pageSize ? { page_size: String(p.pageSize) } : {}),
      })}`),
  adminLogOutbound: (p: { provider?: string; status?: string; page?: number; pageSize?: number } = {}) =>
    req<{ rows: OutboundLogRow[]; total: number }>(
      `/api/admin/logs/outbound?${new URLSearchParams({
        ...(p.provider ? { provider: p.provider } : {}),
        ...(p.status ? { status: p.status } : {}),
        ...(p.page ? { page: String(p.page) } : {}),
        ...(p.pageSize ? { page_size: String(p.pageSize) } : {}),
      })}`),
  adminLogAI: (p: { success?: string; page?: number; pageSize?: number } = {}) =>
    req<{ rows: AICallLogRow[]; total: number }>(
      `/api/admin/logs/ai?${new URLSearchParams({
        ...(p.success ? { success: p.success } : {}),
        ...(p.page ? { page: String(p.page) } : {}),
        ...(p.pageSize ? { page_size: String(p.pageSize) } : {}),
      })}`),
  // Ask-AI over the logs: NL question → answer (+ the SQL used and a result table).
  // history carries prior turns so follow-ups ("list these") resolve in context.
  adminLogsAsk: (question: string, history: { question: string; sql: string; answer: string }[] = []) =>
    req<LogAskResult>("/api/admin/logs/ask", { method: "POST", body: JSON.stringify({ question, history }) }),

  // ── Website builder (Phase G1 + v4 draft/publish) ───────────────────────────
  // The editor's working site (draft ?? published) + draft/publish status.
  getWebsite: () => req<EditableSite>("/api/website"),
  // ── Activation ladder (onboarding funnel + one-time celebrations, S7 §2.3) ──
  // Read the milestone ladder + the fired-but-unacked celebration list; ack a
  // celebration after firing its confetti so it never replays.
  getActivation: () => req<ActivationLadder>("/api/activation"),
  ackActivation: (event: ActivationEvent) =>
    req<void>("/api/activation/ack", { method: "POST", body: JSON.stringify({ event }) }),
  // The section + theme registry — the editor builds its panels from this (0 tokens).
  getWebsiteRegistry: () => req<WebsiteRegistry>("/api/website/registry"),
  websiteTemplates: () =>
    req<{ templates: WebsiteTemplate[]; themes: ThemePreset[] }>("/api/website/templates"),
  // ONE AI generation → a draft config (not saved). Long timeout. Website AI v2
  // (AI-1): template ""/omitted = the AI recommends the template; theme omitted/zero
  // = the AI chooses a curated look. A non-empty explicit pick always wins server-side.
  // kind (omitted/"" = store; "landing" = a no-commerce landing page) selects the
  // generation recipe server-side; a store import always implies a store (kind "").
  generateWebsite: (body: { business_name: string; template?: string; theme?: WebsiteTheme; description: string; url?: string; kind?: "" | "landing" }) =>
    req<WebsiteConfig>("/api/website/generate", { method: "POST", body: JSON.stringify(body) }),
  // Save the working config into the DRAFT (v4 S2) — a 0-token write; NOT live until publish.
  saveWebsite: (template: string, config: WebsiteConfig) =>
    req<EditableSite>("/api/website", { method: "PUT", body: JSON.stringify({ template, config }) }),
  // Autosave the draft AND append a rolling autosave snapshot to version history.
  autosaveWebsite: (template: string, config: WebsiteConfig) =>
    req<EditableSite>("/api/website/autosave", { method: "POST", body: JSON.stringify({ template, config }) }),
  // Version history (newest first, metadata only) + restore-to-DRAFT (never live).
  listWebsiteVersions: () => req<{ versions: WebsiteVersion[] }>("/api/website/versions"),
  restoreWebsiteVersion: (versionId: string) =>
    req<EditableSite>("/api/website/restore", { method: "POST", body: JSON.stringify({ version_id: versionId }) }),
  // ── "Ask SmartSeller" (WEBSITE_V4 S8) — one synchronous chat-to-edit turn ────
  // The instruction is INPUT only; the response is typed ops already applied + re-
  // validated server-side. applied → apply the returned config as ONE undo step;
  // clarify/refused/suggest → NO mutation. `signal` lets the panel Cancel an in-flight
  // turn (AbortController). A network/HTTP error throws → the panel shows Retry.
  assistWebsite: (body: AssistRequest, signal?: AbortSignal) =>
    req<AssistResponse>("/api/website/assist", { method: "POST", body: JSON.stringify(body), signal }),
  // Upload an image (product photo / section image) to Supabase Storage → returns
  // a public URL. Multipart, so it can't go through req() (which forces JSON).
  uploadImage: async (file: File): Promise<string> => {
    const { data } = await supabase.auth.getSession();
    const token = data.session?.access_token;
    const fd = new FormData();
    fd.append("file", file);
    const res = await fetch(`${API_BASE}/api/uploads`, {
      method: "POST",
      headers: token ? { Authorization: `Bearer ${token}` } : {},
      body: fd,
    });
    if (!res.ok) {
      let msg = `HTTP ${res.status}`;
      try { const b = await res.json(); if (b?.error) msg = b.error; } catch {}
      throw new Error(msg);
    }
    const out = (await res.json()) as { url: string };
    return out.url;
  },
  // ── Marketing — contacts (M0) ───────────────────────────────────────────────
  // Merges into an existing phone: an omitted key or "" keeps the stored value; name null
  // clears it; an attribute set to null deletes that detail; tags [] clears them.
  // Consent is never lowered by a save.
  saveContact: (c: {
    phone: string;
    name?: string | null;
    opt_in_status?: OptInStatus;
    tags?: string[];
    attributes?: Record<string, string | null>;
  }) => req<MarketingContact>("/api/marketing/contacts", { method: "POST", body: JSON.stringify(c) }),

  // ── Marketing — connection (WABA id) ────────────────────────────────────────
  getMarketingConnection: () => req<MarketingConnection>("/api/marketing/connection"),
  setMarketingConnection: (waba_id: string) =>
    req<MarketingConnection>("/api/marketing/connection", { method: "PUT", body: JSON.stringify({ waba_id }) }),

  // ── Marketing — templates (M1) ──────────────────────────────────────────────
  listTemplates: () => req<MarketingTemplate[]>("/api/marketing/templates"),
  saveTemplate: (t: Partial<MarketingTemplate>) =>
    req<MarketingTemplate>("/api/marketing/templates", { method: "POST", body: JSON.stringify(t) }),
  registerExistingTemplate: (t: Partial<MarketingTemplate>) =>
    req<MarketingTemplate>("/api/marketing/templates/existing", { method: "POST", body: JSON.stringify(t) }),
  deleteTemplate: (id: string) => req<void>(`/api/marketing/templates/${id}`, { method: "DELETE" }),
  submitTemplate: (id: string) =>
    req<MarketingTemplate>(`/api/marketing/templates/${id}/submit`, { method: "POST" }),
  syncTemplates: () => req<MarketingTemplate[]>("/api/marketing/templates/sync", { method: "POST" }),

  // ── Marketing — campaigns (M2) ──────────────────────────────────────────────
  listCampaigns: () => req<Campaign[]>("/api/marketing/campaigns"),
  getCampaign: (id: string) =>
    req<{ campaign: Campaign; sends: CampaignSend[] }>(`/api/marketing/campaigns/${id}`),
  campaignAnalytics: (id: string) =>
    req<CampaignAnalytics>(`/api/marketing/campaigns/${id}/analytics`),
  createCampaign: (body: {
    name: string; template_id: string; tags?: string[]; segment?: string;
    variables: VariableBinding[]; header_variables?: VariableBinding[]; url_variables?: VariableBinding[];
  }) => req<Campaign>("/api/marketing/campaigns", { method: "POST", body: JSON.stringify(body) }),
  // The mode's contacts; the New campaign form reads their field names.
  listMarketingContacts: () => req<MarketingContact[]>("/api/marketing/contacts"),
  // The mode's contact for one phone, or null. Matched again here on exact digits, so a
  // backend that ignores ?phone= and returns the whole list still yields the right row.
  getMarketingContact: async (phone: string): Promise<MarketingContact | null> => {
    const digits = (s: string) => s.replace(/\D/g, "");
    const want = digits(phone);
    const list = await req<MarketingContact[] | null>(`/api/marketing/contacts?phone=${encodeURIComponent(phone)}`);
    return (want && (list ?? []).find((c) => digits(c.phone) === want)) || null;
  },
  // segment (a smart-audience id) replaces tags when set — the backend enforces "segment
  // wins", and an invalid segment → 400. Blank segment = the tag path (blank tags = all).
  previewAudience: (tags: string[], segment?: string) =>
    req<{ count: number }>("/api/marketing/campaigns/preview", { method: "POST", body: JSON.stringify(segment ? { segment } : { tags }) }),
  campaignSendPreview: (id: string, opts?: { examples?: boolean }) =>
    req<CampaignSendPreview>(`/api/marketing/campaigns/${id}/send-preview${opts?.examples ? "?examples=1" : ""}`),
  sendCampaign: (id: string) =>
    req<{ status: string; total: number }>(`/api/marketing/campaigns/${id}/send`, { method: "POST" }),
  // Restart a stopped ('partial'/'failed') broadcast, skipping contacts already reached.
  // 409 = not resumable (draft / already sending / already sent); 402 = entitlement
  // (req() fires the paywall event); 404 = gone. Errors surface via the thrown message.
  resumeCampaign: (id: string) =>
    req<ResumeCampaignResult>(`/api/marketing/campaigns/${id}/resume`, { method: "POST" }),

  // ── Marketing — automations (M3) ────────────────────────────────────────────
  listAutomations: () => req<Automation[]>("/api/marketing/automations"),
  saveAutomation: (
    event: string,
    body: { enabled: boolean; freeform_body: string; template_id?: string; variables?: VariableBinding[] },
  ) => req<Automation>(`/api/marketing/automations/${event}`, { method: "PUT", body: JSON.stringify(body) }),
  // Curated order-update draft library, keyed by lifecycle event (2–3 drafts each).
  listAutomationDrafts: () => req<Record<AutomationEvent, LifecycleDraft[]>>("/api/marketing/automations/drafts"),
  // Convert an (edited) draft to a UTILITY template, submit it to Meta for approval, and
  // link it to the event's automation in one step. Returns the pending template + the
  // updated automation. Errors throw an Error carrying `.status` + the server `.error`
  // message (mapped to friendly copy by the caller).
  createAutomationTemplate: (event: string, body: { name?: string; body: string; draft_id?: string }) =>
    req<{ automation: Automation; template: MarketingTemplate }>(
      `/api/marketing/automations/${event}/template`,
      { method: "POST", body: JSON.stringify(body) },
    ),
  // CSV import — multipart, so it bypasses req() (which forces JSON). `consent`
  // true means the seller attests these contacts opted in (→ imported opted_in).
  importContacts: async (file: File, consent: boolean): Promise<ContactImportResult> => {
    const { data } = await supabase.auth.getSession();
    const token = data.session?.access_token;
    const fd = new FormData();
    fd.append("file", file);
    fd.append("consent", consent ? "true" : "false");
    const res = await fetch(`${API_BASE}/api/marketing/contacts/import`, {
      method: "POST",
      headers: token ? { Authorization: `Bearer ${token}` } : {},
      body: fd,
    });
    if (!res.ok) {
      let msg = `HTTP ${res.status}`;
      try { const b = await res.json(); if (b?.error) msg = b.error; } catch {}
      throw new Error(msg);
    }
    return (await res.json()) as ContactImportResult;
  },

  // Atomically promote the draft to live (+ a publish snapshot) behind the go-live gate.
  publishWebsite: (slug?: string) =>
    req<EditableSite>("/api/website/publish", { method: "POST", body: JSON.stringify({ slug: slug ?? "" }) }),
  unpublishWebsite: () => req<void>("/api/website/unpublish", { method: "POST" }),
  // Delete the whole website so the owner can start over with another template.
  deleteWebsite: () => req<void>("/api/website", { method: "DELETE" }),
  // Public storefront (UNAUTHENTICATED) — used by the SSR route.
  publicSite: (slug: string) =>
    fetch(`${API_BASE}/public/site/${slug}`).then((r) =>
      r.ok ? (r.json() as Promise<PublicSite>) : null,
    ),
  // One product's detail for the SSR product page (S9). Returns null on 404 (inactive/
  // missing → the route renders notFound + noindex).
  publicProductPage: (slug: string, handle: string) =>
    fetch(`${API_BASE}/public/site/${encodeURIComponent(slug)}/product/${encodeURIComponent(handle)}`).then((r) =>
      r.ok ? (r.json() as Promise<PublicProductPage>) : null,
    ),
  // Reviews & ratings (UNAUTHENTICATED).
  listReviews: (slug: string, productId: number) =>
    fetch(`${API_BASE}/public/site/${slug}/reviews?product_id=${productId}`).then((r) =>
      r.ok ? (r.json() as Promise<{ reviews: Review[]; rating: ProductRating }>) : { reviews: [], rating: { avg: 0, count: 0 } },
    ),
  createReview: (slug: string, body: { product_id: number; author: string; rating: number; body: string }) =>
    fetch(`${API_BASE}/public/site/${slug}/reviews`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    }).then(async (r) => {
      if (!r.ok) throw new Error((await r.json().catch(() => ({}))).error || `HTTP ${r.status}`);
      return r.json() as Promise<Review>;
    }),

  // ── Orders inbox (authed, workspace-scoped) ─────────────────────────────────
  listOrders: () => req<Order[]>("/api/orders"),
  // Staff-created order (the enquiry → order conversion). The server recomputes
  // catalogue prices — client totals are display-only; amount_override (paise) is
  // sent only when the owner set a final amount different from the catalogue total.
  // Named createStaffOrder because `createOrder` is the PUBLIC storefront checkout
  // helper below (slug-scoped) — same POST /api/orders contract, different caller.
  createStaffOrder: (body: {
    customer_name: string;
    customer_phone: string;
    customer_addr: string;
    items: { product_id: number; qty: number; variant?: string }[];
    amount_override?: number; // paise
    payment_status: "paid" | "unpaid";
    note: string;
    enquiry_event_id?: number;
  }) => req<Order>("/api/orders", { method: "POST", body: JSON.stringify(body) }),
  // Preview-tab checkout: creates a REAL (tagged) order in the owner's workspace
  // so it shows in the Orders inbox — no published slug needed.
  previewOrder: (body: {
    items: { product_id: number; qty: number; variant?: string }[];
    customer: { name: string; phone: string; address: string };
    note?: string;
    coupon?: string;
  }) => req<{ ref: string; amount: number; currency: string }>("/api/orders/preview", { method: "POST", body: JSON.stringify(body) }),
  // Preview-tab live total (delivery/tax/coupon), computed server-side.
  previewQuote: (body: { items: { product_id: number; qty: number; variant?: string }[]; coupon?: string }) =>
    req<Breakdown>("/api/orders/preview/quote", { method: "POST", body: JSON.stringify(body) }),
  previewConfirm: (id: string, outcome: "success" | "fail") =>
    req<{ paid: boolean }>(`/api/orders/preview/${id}/confirm`, { method: "POST", body: JSON.stringify({ outcome }) }),
  getOrder: (id: string) => req<Order>(`/api/orders/${id}`),
  updateOrderStatus: (id: string, status: OrderStatus) =>
    req<Order>(`/api/orders/${id}/status`, { method: "PUT", body: JSON.stringify({ status }) }),
  // Create a courier shipment for a confirmed/packed order (B1). On failure the server
  // returns a human-readable message — surface it, never raw JSON.
  shipOrder: (id: string) => req<ShipResult>(`/api/orders/${id}/ship`, { method: "POST" }),

  // ── Customers ("Customer 360") — one customer, one timeline (authed) ─────────
  listCustomers: () => req<CustomerSummary[]>("/api/customers"),
  getCustomer: (phone: string) => req<CustomerProfile>(`/api/customers/${encodeURIComponent(phone)}`),
  // `reason` (optional) goes to the audit trail; the body is sent only when it is filled in.
  resubscribeCustomer: (phone: string, reason?: string) =>
    req<ResubscribeResult>(`/api/customers/${encodeURIComponent(phone)}/resubscribe`, {
      method: "POST",
      ...(reason?.trim() ? { body: JSON.stringify({ reason: reason.trim() }) } : {}),
    }),
  updateCustomer: (phone: string, body: { name: string; email: string }) =>
    req<unknown>(`/api/customers/${encodeURIComponent(phone)}`, { method: "PUT", body: JSON.stringify(body) }),
  mergeCustomer: (phone: string, mergePhone: string) =>
    req<unknown>(`/api/customers/${encodeURIComponent(phone)}/merge`, { method: "POST", body: JSON.stringify({ merge_phone: mergePhone }) }),

  // ── WhatsApp Embedded Signup (one-click connect) ────────────────────────────
  // entitled=false: the workspace's WhatsApp go-live isn't active, so connecting a number would be refused.
  embeddedSignupConfig: () => req<{ enabled: boolean; app_id: string; config_id: string; entitled?: boolean }>("/api/whatsapp/embedded-signup/config"),
  embeddedSignup: (body: { code: string; waba_id?: string; phone_number_id: string; bot_id?: string }) =>
    req<{ ok: boolean; phone_number_id: string; bot_id: string }>("/api/whatsapp/embedded-signup", { method: "POST", body: JSON.stringify(body) }),

  // ── Instagram pillar (DEV-002) ──────────────────────────────────────────────
  // Read-only status (never returns the token). enabled=false => the pillar isn't
  // configured on the server; connected=false => not yet linked. handle is the
  // @username; expires_at the long-lived token expiry (RFC3339).
  instagramStatus: () =>
    req<{ enabled: boolean; connected: boolean; handle?: string; expires_at?: string; status?: string }>("/api/instagram/status"),
  // Returns the IG authorize URL; the caller redirects the browser to it. After
  // the OAuth round-trip Meta lands the browser on /instagram?connected=1.
  instagramConnect: () => req<{ url: string }>("/api/instagram/connect"),
  instagramDisconnect: () => req<{ ok: boolean }>("/api/instagram/disconnect", { method: "POST" }),

  // Comment-to-DM funnels: when someone comments a keyword on a post, SmartSeller
  // auto-DMs the configured response. PINNED CONTRACT (H-7 backend). Degrades to an
  // empty list while the endpoints deploy (req surfaces 404 → caller catches → []).
  listInstagramFunnels: () =>
    req<{ funnels: InstagramFunnel[] }>("/api/instagram/funnels"),
  saveInstagramFunnel: (body: { id?: string; keyword: string; response: string; enabled: boolean }) =>
    req<{ id: string }>("/api/instagram/funnels", { method: "POST", body: JSON.stringify(body) }),
  deleteInstagramFunnel: (id: string) =>
    req<{ ok: boolean }>(`/api/instagram/funnels/${encodeURIComponent(id)}`, { method: "DELETE" }),

  // ── Storefront commerce (UNAUTHENTICATED) ───────────────────────────────────
  // Live total for a cart + optional coupon, computed server-side (the storefront
  // only displays it). Placing the order recomputes it — this is never trusted.
  quote: (slug: string, body: { items: { product_id: number; qty: number; variant?: string }[]; coupon?: string }) =>
    fetch(`${API_BASE}/public/site/${slug}/quote`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    }).then(async (r) => {
      if (!r.ok) throw new Error((await r.json().catch(() => ({}))).error || `HTTP ${r.status}`);
      return r.json() as Promise<Breakdown>;
    }),
  createOrder: (
    slug: string,
    body: {
      items: { product_id: number; qty: number; variant?: string }[];
      customer: { name: string; phone: string; address: string };
      note?: string;
      coupon?: string;
    },
    token?: string, // X-Customer-Token: links the order to the logged-in buyer
  ) =>
    fetch(`${API_BASE}/public/site/${slug}/order`, {
      method: "POST",
      headers: { "Content-Type": "application/json", ...(token ? { "X-Customer-Token": token } : {}) },
      body: JSON.stringify(body),
    }).then(async (r) => {
      if (!r.ok) throw new Error((await r.json().catch(() => ({}))).error || `HTTP ${r.status}`);
      return r.json() as Promise<{ ref: string; amount: number; currency: string }>;
    }),
  startPayment: (slug: string, ref: string) =>
    fetch(`${API_BASE}/public/site/${slug}/pay/${ref}`, { method: "POST" }).then(async (r) => {
      if (!r.ok) throw new Error(`HTTP ${r.status}`);
      return r.json() as Promise<PayIntent>;
    }),
  // confirmPayment posts the gateway result for server-side verification. The
  // dummy provider reads {outcome}; Razorpay reads the {razorpay_*} fields from
  // its Checkout success callback. Either way the server is authoritative.
  confirmPayment: (slug: string, ref: string, payload: Record<string, unknown>) =>
    fetch(`${API_BASE}/public/site/${slug}/pay/${ref}/confirm`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload),
    }).then(async (r) => {
      if (!r.ok) throw new Error(`HTTP ${r.status}`);
      return r.json() as Promise<{ paid: boolean; ref?: string; message?: string }>;
    }),

  // ── Storefront customer accounts (per-store, UNAUTHENTICATED + bearer token) ──
  storefrontSignup: (slug: string, body: { email: string; password: string; name: string; phone: string }) =>
    pubJSON<{ token: string; customer: StoreCustomer }>(`/public/site/${slug}/account/signup`, "POST", body),
  storefrontLogin: (slug: string, body: { email: string; password: string }) =>
    pubJSON<{ token: string; customer: StoreCustomer }>(`/public/site/${slug}/account/login`, "POST", body),
  storefrontAccount: (slug: string, token: string) =>
    pubJSON<{ customer: StoreCustomer; addresses: StoreAddress[]; orders: Order[] }>(`/public/site/${slug}/account`, "GET", undefined, token),
  storefrontUpdateProfile: (slug: string, token: string, body: { name: string; phone: string }) =>
    pubJSON<StoreCustomer>(`/public/site/${slug}/account/profile`, "PUT", body, token),
  storefrontAddAddress: (slug: string, token: string, body: { label: string; address: string }) =>
    pubJSON<StoreAddress>(`/public/site/${slug}/account/addresses`, "POST", body, token),
  storefrontDeleteAddress: (slug: string, token: string, id: string) =>
    pubJSON<void>(`/public/site/${slug}/account/addresses/${id}`, "DELETE", undefined, token),
};

export interface StoreCustomer { id: string; email: string; name: string; phone: string }
export interface StoreAddress { id: string; label: string; address: string; is_default: boolean }

// pubJSON calls a public storefront endpoint with optional customer bearer token.
async function pubJSON<T>(path: string, method: string, body?: unknown, token?: string): Promise<T> {
  const res = await fetch(`${API_BASE}${path}`, {
    method,
    headers: {
      ...(body !== undefined ? { "Content-Type": "application/json" } : {}),
      ...(token ? { "X-Customer-Token": token } : {}),
    },
    body: body !== undefined ? JSON.stringify(body) : undefined,
  });
  if (!res.ok) {
    let msg = `HTTP ${res.status}`;
    try { const b = await res.json(); if (b?.error) msg = b.error; } catch {}
    throw new Error(msg);
  }
  if (res.status === 204) return undefined as T;
  return (await res.json()) as T;
}

// ── Workspace ────────────────────────────────────────────────────────────────

export interface Workspace {
  id: string;
  owner_id: string;
  name: string;
  plan: string; // free_trial | starter | growth | pro
  // Minutes before the AI resumes on a chat after a manual staff reply (15..10080, default 720 = 12h).
  pause_resume_minutes?: number;
  created_at: string;
  updated_at: string;
}

// ── Reviews pillar (Google reputation via QR) ────────────────────────────────
export interface ReputationConfig {
  connector: string; // manual | google_oauth
  place_id: string;
  review_url: string;
  business_name: string;
  category: string;
  enabled: boolean;
  show_on_website: boolean;
  guidance: string; // owner's free-text description / desired review style (fed to the AI)
  language: string; // language the AI writes suggestions in (English, Hinglish, Hindi, …)
  scans: number;
  updated_at?: string;
}
export interface ReputationConfigResp {
  config: ReputationConfig;
  workspace_id: string;
  review_url: string; // computed Google deep link
  connected: boolean;
}
export interface ReputationResponse {
  id: string;
  rating: number;
  route: string; // google | feedback
  review_text?: string;
  feedback?: string;
  contact?: string;
  approved: boolean;
  handled: boolean;
  created_at: string;
}
export interface ReputationStats {
  scans: number;
  responses: number;
  google_routed: number;
  feedback: number;
  needs_reply: number;
  avg_rating: number;
  conversion: number;
}
export type ReputationInput = Omit<ReputationConfig, "scans" | "updated_at">;

// AdminWorkspaceDetail is the rich workspace view returned by GET /api/admin/workspaces.
// Includes owner identity, all bots, and computed channel connection statuses.
export interface AdminWorkspaceDetail {
  id: string;
  owner_id: string;
  owner_email: string;
  name: string;
  plan: string;
  created_at: string;
  bots: BotConfig[];
  bot_count: number;
  active_bot_count: number;
  // "active" | "inactive" | "not_connected"
  whatsapp_status: string;
  // always "coming_soon"
  website_status: string;
  // always "coming_soon"
  instagram_status: string;
  // always "premium"
  marketing_status: string;
  // Business vertical: "" (standard CRM) | "pet_shop" (pet mode).
  vertical: string;
  // B1 (ADMIN_UX_AUDIT §4, internal/bot/admin_access.go).
  entitlements: AdminWorkspaceEntitlement[];
  whatsapp_live: boolean; // real customer messages get replies right now
  usage: AdminWorkspaceUsageSummary;
  last_active_at: string | null; // RFC3339, latest of last inbound message and owner sign-in
  owner_last_sign_in_at: string | null;
  last_inbound_at: string | null;
  bound_numbers: AdminBoundNumber[];
  live_numbers: string[]; // digits, country code first: numbers that reply right now
}

/** A bot bound to a WhatsApp number, on GET /api/admin/workspaces (B1). */
export interface AdminBoundNumber {
  bot_id: string;
  bot_name: string;
  vertical: string;
  phone_number_id: string;
  whatsapp_number: string;
  disabled: boolean; // the owner's own on/off
  admin_paused: boolean; // SmartSeller paused it (PUT /api/admin/bots/{id}/disabled)
}

/** Who pays for an admin-listed entitlement: a payment, an admin grant, a free trial; "" = unknown. */
export type AdminEntitlementSource = "paid" | "admin" | "trial" | "";

/** One product row on GET /api/admin/workspaces (B1). */
export interface AdminWorkspaceEntitlement {
  sku: string;
  state: Entitlement["state"];
  period: string; // "" | monthly | quarterly | yearly | trial
  ends_at: string | null; // RFC3339; null = no end date
  cancel_at_period_end: boolean;
  source: AdminEntitlementSource;
}

/** This month's WhatsApp messages on the admin list (B1). */
export interface AdminWorkspaceUsageSummary {
  month: string; // YYYY-MM
  used: number;
  included: number;
  extra: number;
  limit: number;
  blocked: boolean;
}

/** Urgency group on the admin attention list: Now = danger, Soon = warn, FYI = muted. */
export type AdminAttentionSeverity = "now" | "soon" | "fyi";

/** The kinds GET /api/admin/attention returns (B2). */
export type AdminAttentionKind =
  | "trial_request"
  | "limit_reached"
  | "number_not_live"
  | "sends_failing"
  | "trial_ending"
  | "usage_high"
  | "renewal_due"
  | "bot_disabled"
  | "trial_ended"
  | "never_signed_in"
  | "not_set_up";

/** One row of GET /api/admin/attention (B2). Detail fields are present per kind. */
export interface AdminAttentionItem {
  kind: AdminAttentionKind | (string & {});
  severity: AdminAttentionSeverity;
  workspace_id?: string; // absent for an account that never signed in (no workspace yet)
  owner_id: string;
  owner_email?: string;
  business: string;
  vertical?: string;
  since?: string; // RFC3339
  // Set only for the kinds named (internal/bot/admin_attention.go AttentionItem).
  request_id?: string; // trial_request
  sku?: string; // trial_request, trial_ending, trial_ended, renewal_due
  shop_name?: string; // trial_request
  city?: string; // trial_request
  note?: string; // trial_request
  ends_at?: string; // trial_ending, trial_ended, renewal_due
  days_left?: number; // trial_ending (0 = ends today)
  used?: number; // limit_reached, usage_high
  limit?: number; // limit_reached, usage_high
  bot_id?: string; // number_not_live, bot_disabled
  bot_name?: string; // number_not_live, bot_disabled
  whatsapp_number?: string; // number_not_live, bot_disabled
  paused_by_admin?: boolean; // bot_disabled: true = SmartSeller paused it, false = the owner turned it off
  failed?: number; // sends_failing
  top_reason?: string; // sends_failing: the most common Meta error
  signup_vertical?: string; // never_signed_in, not_set_up
}

/** GET /api/admin/attention (B2): the queue, counts per group, and whether limits are enforced. */
export interface AdminAttention {
  items: AdminAttentionItem[];
  total?: number;
  counts?: Record<AdminAttentionSeverity, number>;
  plan_enforced?: boolean;
  generated_at?: string;
}

// ── Admin task board ──────────────────────────────────────────────────────────

export type TaskCategory = "development" | "integration" | "uiux" | "partnership" | "marketing" | "infra";
export type TaskStatus = "backlog" | "todo" | "in_progress" | "blocked" | "done";
export type TaskPriority = "p0" | "p1" | "p2" | "medium" | "low";

export interface AdminTask {
  id: string;
  parent_id?: string;
  title: string;
  detail: string;
  category: TaskCategory;
  status: TaskStatus;
  priority: TaskPriority;
  source_doc: string;
  sort_order: number;
  due_date?: string;
  created_at: string;
  updated_at: string;
}

// Fields accepted on create/update (server fills id/timestamps).
export interface AdminTaskInput {
  parent_id?: string;
  title: string;
  detail?: string;
  category: TaskCategory;
  status: TaskStatus;
  priority: TaskPriority;
  source_doc?: string;
  sort_order?: number;
  due_date?: string | null;
}

// ── Dev-flow / agent-ticketing (DEV-001) ──────────────────────────────────────
// Mirrors internal/devflow (the Go single source of truth). T3 builds the UI on these.

export type DevAgent =
  | "pm-tech-lead"
  | "product-designer"
  | "db-architect"
  | "backend-engineer"
  | "frontend-engineer"
  | "security-auditor"
  | "qa-blackbox";

export type DevTicketStatus = "open" | "in_progress" | "in_review" | "done" | "blocked";
export type DevStage = "scope" | "build" | "review";
export type DevelopmentStatus = "active" | "done" | "paused";

export interface Development {
  id: string;
  slug: string;
  title: string;
  description: string;
  status: DevelopmentStatus;
  created_at: string;
  updated_at: string;
  tickets?: Ticket[]; // present on the detail read; absent on the list read
}

export interface Ticket {
  id: string;
  development_id: string;
  from_agent: DevAgent;
  to_agent: DevAgent;
  title: string;
  detail: string;
  status: DevTicketStatus;
  stage: DevStage;
  sort_order: number;
  depends_on?: string;
  created_at: string;
  updated_at: string;
  comments?: Comment[]; // present on the development detail read
}

export interface Comment {
  id: string;
  ticket_id: string;
  from_agent: DevAgent;
  body: string;
  created_at: string;
}

// ── Logs & Analytics ──────────────────────────────────────────────────────────

export interface RequestLogRow {
  id: number;
  ts: string;
  request_id: string;
  kind: string; // api | webhook | public
  method: string;
  path: string;
  status: number;
  latency_ms: number;
  bytes_out: number;
  ip: string;
  user_agent: string;
  email: string;
  owner_id: string;
  workspace_id: string;
  source: string;
  error: string;
  body: string;
  response_body: string;
}

export interface OutboundLogRow {
  id: number;
  ts: string;
  request_id: string;
  provider: string;
  host: string;
  method: string;
  path: string;
  status: number;
  latency_ms: number;
  error: string;
  request_body: string;
  response_body: string;
}

export interface AICallLogRow {
  id: number;
  ts: string;
  request_id: string;
  provider: string;
  model: string;
  purpose: string;
  bot_id: string;
  workspace_id: string;
  prompt_tokens: number;
  output_tokens: number;
  total_tokens: number;
  cost_micros: number;
  latency_ms: number;
  success: boolean;
  error: string;
}

export interface TimeBucket { hour: string; value: number; value2: number }
export interface CountRow { label: string; count: number }

export interface LogAskResult {
  answer: string;
  sql: string;
  result?: { columns: string[]; rows: unknown[][] };
}

export interface LogStats {
  window_hours: number;
  requests: number;
  request_errors: number;
  webhooks: number;
  outbound: number;
  outbound_errors: number;
  whatsapp_errors: number; // WhatsApp sends that failed in the window
  ai_calls: number;
  ai_tokens: number;
  ai_cost_micros: number;
  request_series: TimeBucket[];
  ai_series: TimeBucket[];
  top_paths: CountRow[];
  by_provider: CountRow[];
  by_source: CountRow[];
  by_model: CountRow[];
}

// ── Admin types ─────────────────────────────────────────────────────────────

export interface AdminUser {
  id: string;
  email: string;
  created_at: string;
  last_sign_in_at?: string;
  plan: string;
  notes: string;
  workspace_id?: string; // set after migration 0006
  /** The workspace's vertical: "pet_shop" or "" (generic, or no workspace yet). */
  vertical?: string;
  /** The workspace's pet_shop entitlement state: "" | test | active | past_due | canceled. */
  pet_tools?: string;
  /** The vertical chosen at signup; set even before the first login creates a workspace. */
  signup_vertical?: string;
  /** End of the pet_shop free trial (running or ended), RFC 3339; "" when it isn't a trial. */
  pet_trial_ends_at?: string;
  /** When the workspace's open free-trial request was filed; "" when none is open. */
  pet_request_at?: string;
}

/** One row of GET /api/admin/trial-requests. */
export interface AdminTrialRequest extends TrialRequest {
  sku: string;
  workspace_id: string;
  owner_id: string;
  owner_email: string;
}

/** POST /api/admin/workspaces/{wsID}/pet/trial. `whatsapp`: the shop's own live plan, or
 *  live only because of this trial. */
export interface AdminPetTrialResult {
  pet_tools: string;
  period: string;
  ends_at: string;
  whatsapp: "own_plan" | "covered_by_trial";
  vertical: string;
}

/** The receipt template on the admin pet payload: a PetFeatureState that is never "not_available". */
export type AdminPetReceiptTemplate = Exclude<PetFeatureState, "not_available">;

export interface AdminPetCounts {
  customers: number;
  pets: number;
  consents_yes: number;
  consents_stopped: number;
}

/** GET /api/admin/workspaces/{wsID}/pet — pilot shop health (PET_API "Admin"). */
export interface AdminWorkspacePet {
  workspace_id: string;
  vertical: string;
  pet_tools: string;
  granted: boolean;
  live: boolean;
  /** "trial" for a free trial (running or ended), else "". */
  period: string;
  /** The trial's end (RFC 3339); "" unless `period` is "trial". */
  ends_at: string;
  open_request: TrialRequest | null;
  whatsapp_plan_live: boolean;
  whatsapp_connected: boolean;
  receipt_template: AdminPetReceiptTemplate;
  template_synced: boolean;
  shop_name_set: boolean;
  receipts_ready: boolean;
  /** Receipt reason codes, in fix order. */
  blockers: string[];
  last_7_days: AdminPetCounts & {
    since: string;
    bills: number;
    total_paise: number;
    total: string;
    receipts_sent: number;
    receipts_on_the_way: number;
    receipts_failed: number;
    receipts_failed_by_reason: Record<string, number>;
    receipts_not_needed: number;
  };
  totals: AdminPetCounts;
}

// ── Owner notifications: push devices, settings, the bell (MOBILE_APP_PLAN §3, S3) ────
// Mirrors internal/notify (Settings, Subscription, Notification) and
// internal/httpapi/notifications.go.

export type NotifyEvent = "waiting" | "hot_lead" | "order" | "complaint" | "bot_stopped" | "every_message";
export type NotifyPreview = "full" | "name_only";

export interface NotifySettings {
  waiting: boolean;
  hot_lead: boolean;
  order: boolean;
  complaint: boolean;
  bot_stopped: boolean;
  every_message: boolean;
  preview: NotifyPreview;
  quiet_enabled: boolean;
  /** Minutes from midnight IST, 0–1439. */
  quiet_start: number;
  quiet_end: number;
  updated_at: string;
}

export interface NotifyDevice {
  id: string;
  channel: string;
  device_label: string;
  created_at: string;
  last_success_at: string | null;
  fail_count: number;
  disabled_at: string | null;
}

/** GET /api/notifications/settings. `enabled` false = switched off platform-wide. */
export interface NotifySettingsView {
  enabled: boolean;
  vapid_public_key: string;
  settings: NotifySettings;
  devices: NotifyDevice[];
}

export type NotifySettingsPatch = Partial<Omit<NotifySettings, "updated_at">> | { reset: true };

/** One bell row. `event` is a NotifyEvent, "summary", "overflow" or "test" (the server leaves tests out of `unread`). */
export interface NotificationRow {
  id: string;
  event: string;
  bot_id?: string;
  wa_id?: string;
  title: string;
  body: string;
  url: string;
  created_at: string;
  pushed_at: string | null;
  suppressed_reason?: string;
  read_at: string | null;
}

export const notifyApi = {
  settings: () => req<NotifySettingsView>("/api/notifications/settings"),
  saveSettings: (patch: NotifySettingsPatch) =>
    req<NotifySettings>("/api/notifications/settings", { method: "PUT", body: JSON.stringify(patch) }),
  /** Body = PushSubscription.toJSON(). 201 device | 400 unsupported | 409 another account's phone. */
  addDevice: (sub: PushSubscriptionJSON) =>
    req<NotifyDevice>("/api/notifications/devices", { method: "POST", body: JSON.stringify(sub) }),
  removeDevice: (id: string) =>
    req<void>(`/api/notifications/devices/${encodeURIComponent(id)}`, { method: "DELETE" }),
  /** Every device of the signed-in owner in this workspace (password reset). 200 {removed}. */
  removeAllDevices: () => req<{ removed: number }>("/api/notifications/devices", { method: "DELETE" }),
  /** 200 {sent} | 422 no live device | 429 | 503 switched off. */
  sendTest: () => req<{ sent: number }>("/api/notifications/test", { method: "POST" }),
  list: (limit: number) =>
    req<{ notifications: NotificationRow[]; unread: number }>(`/api/notifications?limit=${limit}`),
  /** No ids = mark every row read; ids (max 100) = only those (servers before that change answer 400). */
  markRead: (ids?: string[]) =>
    req<{ marked: number }>("/api/notifications/read", { method: "POST", body: ids ? JSON.stringify({ ids }) : undefined }),
};

/** One of the owner's notifications as the admin sees it: no title, text, chat or link. */
export interface AdminNotificationRow {
  event: string;
  created_at: string;
  pushed_at: string | null;
  suppressed_reason?: string;
  read_at: string | null;
}

/** GET /api/admin/workspaces/{wsID}/notifications (internal/httpapi/notifications_admin.go). */
export interface AdminNotifications {
  /** false = switched off platform-wide (NOTIFY_ENABLED off or VAPID keys missing). */
  enabled: boolean;
  settings: NotifySettings;
  devices: NotifyDevice[];
  /** The last 20, newest first. */
  recent: AdminNotificationRow[];
  /** Per event, over `recent`. */
  recent_counts: Record<string, number>;
  unread: number;
}
