# WhatsApp Pillar — Improvement Backlog

> **Living doc.** Founder-driven analysis of everything to improve in the WhatsApp pillar.
> We work through these **one by one, by priority**, each via the dev-flow ticket board
> (`cmd/ticket` + `/admin/dev-flow`) and the sub-agent team. Created 2026-07-22.
>
> Related: [WHATSAPP_UX_PLAN.md](WHATSAPP_UX_PLAN.md) (items 1–3 shipped),
> [CRM_IA.md](CRM_IA.md) (nav restructure). Live-bot safety: the Meta reviewer + real
> connected numbers ride bot `1226521677202641` — never `syncbots` the live bot; use the
> targeted `psql` update procedure.

**Status legend:** ⬜ not started · 🟡 in progress · ✅ done

---

## A. Catalogue & products — ✅ SHIPPED 2026-07-22 (commit 61a4bf4)

- ✅ **A1 — Catalogue "show more" / pagination.** Stateless "See more" cursor row
  (`catmore_<offset>_<b64url(category)>`) rebuilt deterministically in a processor gate — zero
  LLM tokens. Large catalogues with 2+ categories steer to the category menu first; paging applies
  within a category. Hostile/stale taps are safe. (Deferred: test-chat/web-widget paging.)
- ✅ **A2 — Split product description into public vs AI-internal.** New `ai_notes` column
  (migration 0033), fed to the AI alongside the public description (labelled PRIVATE, anti-extraction),
  never in the WhatsApp card, stripped from the public storefront JSON, backstopped by a deterministic
  outbound scrub. "🔒 AI knowledge" private field in the Products editor.
- **D3 (Meera's stored prompt) still pending** — a separate live-bot `psql` rewrite to make Meera
  aware the catalogue self-pages; do WITH the founder (never `syncbots` the live bot).
- **Follow-ups on the board (`wa-catalogue`):** category-menu orphans (browse reachability);
  >96-byte category name breaks paging-within-category; category page 2+ body copy.

## B. Orders & delivery lifecycle — ✅ SHIPPED 2026-07-25 (commit 8773726)

- ✅ **B2 — Order lifecycle automated messages.** One `sendOrderLifecycleMessage` engine
  (migration 0035): fixes a live double-send bug + out-of-window silent failure; idempotent,
  24h-window-routed (in-window free-form / out-of-window approved template), zero-token. Five
  editable stages (confirmed/shipped/out_for_delivery/delivered+review/**cancelled**) in a new
  "Order updates" screen under Broadcasts.
- ✅ **B1 — Shiprocket courier integration** (migration 0034; built, admin-gated, **inert until a
  Shiprocket account is connected**). `internal/delivery` package + "Approve & ship" +
  token-verified `/webhook/shiprocket` → maps status → reuses B2 send. Order source badges +
  shipment card + courier-aware stepper. Reviews: security PASS, code-review + qa fixed & green.
- **Before connecting a REAL Shiprocket account:** structured buyer address (city/state) —
  filed follow-up. Other fast-follows on the board: courier-name persistence, rate-limit re-key,
  shared copy/Switch primitives, retire duplicate /bots/[id]/orders screen.
- **Product decision:** STOP = blanket opt-out (silences order updates too) — founder's call, kept.

## C. Revenue integrity

- ⬜ **C1 — Message metering / wallet.** The pricing card promises 10k messages + ₹100/1,000
  overage + ₹1/template broadcast, but nothing counts or charges it. Build the usage ledger +
  wallet + overage. **Parked pending the founder's dedicated pricing discussion.**
- ⬜ **C2 — Lead-capture leak fix.** The bot sometimes answers a clear buying signal without
  creating an enquiry, so the lead is lost. Sharpen when the bot must emit an enquiry.
  *(Was in build as `enquiry-capture`.)*

## D. Bot intelligence / inbound quality

- ⬜ **D1 — Understand inbound media.** Voice notes, photos, and documents get a generic ack
  today. Add voice transcription + image vision so the bot can actually respond to them.
- ⬜ **D2 — Generation quality.** Content sites still produce fabricated `buy_url`s;
  captioned-media captions get dropped on product calls. Tighten both.
- ✅ **D3 — Update Meera's prompt** (SHIPPED 2026-08-02, commit 87e9c28). Meera is the SmartSeller
  *sales* assistant (A1/A2 didn't apply). Refreshed prompt + templates: broadcasts now live inside
  WhatsApp AI, "Marketing" → "Ads coming soon", richer WhatsApp story (orders/delivery/media/broadcasts),
  and the WhatsApp message allowance (10k/mo, ₹100/1,000, ₹1/template). Applied via a validated targeted
  UPDATE (safety cols proven unchanged), never `syncbots`. See [[project_meera_assistant]].

## E. Owner CRM experience

- ✅ **E1 — Friendly customer names on Leads rows** (SHIPPED 2026-08-02, commit 5ddc27e). The
  WhatsApp push name is now folded into `customer_profiles` on inbound (best-effort, never
  overwrites an existing name) and joined into Conversations/Events; Conversations, thread header,
  and Leads rows show the name (or a channel-labeled/formatted-phone fallback — never a raw digit
  blob, and never a fabricated-looking phone number for Instagram/web-widget contacts) via a shared
  `contactPrimaryLabel` helper (`web/lib/customerDisplay.ts`).
- ✅ **E2 — Sidebar hot-lead count badge** (SHIPPED 2026-08-02, commit 5ddc27e). `intent='high' AND
  status='new'` count, danger-toned, on the Leads sub-nav item + collapsed-rail dot; the Leads
  page's own "🔥 Hot leads" pill uses the identical predicate so the two numbers always agree.
- ✅ **E3 — List-level pause badge** (SHIPPED 2026-08-02, commit 5ddc27e). Icon-only pill on
  conversation list rows when the bot is paused, reusing the thread header's `PausePill` tint/glyph.
- 🟡 **E4 — Unify top-level Orders with bot Leads** into one inbox (IA cleanup). Hard merge
  **scoped, deferred**: orders (`orders` table, real commerce) and leads (`events` table, bot-flagged
  pre-sale signals) are genuinely different lifecycle data, already cross-linked; a full merge risks
  destabilizing the large two-pane inbox (E5-E8) and is blocked by the nav/routes freeze. **Lighter
  version SHIPPED 2026-08-02 (commit eea78af, migration 0037):** reverse link from an Order back to
  its originating lead/chat — `GET /api/orders/{id}` now optionally returns `source_bot_id`/
  `source_wa_id` (no new migration needed, `events.order_id` from migration 0032 was already
  bidirectionally queryable, just needed an index), surfaced as a "View original conversation" link
  in the order detail modal. Still open: a "N leads waiting" pill on the Orders screen, and the
  structural merge itself once the nav freeze lifts.
- Also fixed along the way: `Sidebar.tsx` had hardcoded orange Tailwind classes clashing with the
  actual indigo `--brand` token used everywhere else — swapped to the token.
- ✅ **E5 — Full-screen = two-pane WhatsApp Web layout** (SHIPPED 2026-07-29, commit 3b1ac79).
  Contacts left, thread right; single-pane on mobile. Layout refactor only.
- ✅ **E6 — Staff can send media from the panel.** Images (JPG/PNG ≤5MB) + PDFs (≤16MB); new
  TypeDocument outbound + send-by-link + PDF upload path (magic-byte sniff, forced application/pdf,
  sanitised filename); media reply endpoint; migration 0036 (media columns) so bubbles survive
  reload; generic MediaBubble + lightbox (D1-ready). ⚠️ **Fast-follow: staff-media files sit at a
  permanent public URL — harden with signed URLs / Meta upload before heavy real-customer use.**
- ✅ **E7 — "Message" button opens the in-app conversation panel** (via `/bots/{botId}/chats?wa=`);
  disabled when no WhatsApp bot; secondary "Open in WhatsApp app" link kept.
- ✅ **E8 — Lighter customer Activity timeline.** No more 500-message pull; message count + key-events
  (orders, enquiries [new], reviews, first contact, last-message) + "Open full chat". No migration.
- **Reviews:** security PASS, code-review + qa fix-then-ship (all fixed). Fast-follows: **upload
  rate-limit SHIPPED 2026-08-02 (commit eea78af)** — 20/workspace/min on the media-reply endpoint,
  matching `importScanRL`/`bulkProductsRL`. Still open: **PII-URL retention** (staff-media files sit
  at a permanent public URL — harden with signed URLs / Meta upload before heavy real-customer use;
  its own reviewed backend+security slice, not started), **orphan GC** (bundle with G2, not started).
  Text-reply friendly errors done.

## F. Campaign loop follow-ups

- ⬜ **F1 — `campaigns.sent_at` field** (created_at is shown as the send date today).
- ⬜ **F2 — Resume counter double-count fix** (broadcast resume-after-restart miscounts).
- ⬜ **F3 — Shared Dropdown / CampaignDetailModal extraction** (5 diverged dropdown copies).

## G. Hardening / abuse / tech-debt

- ✅ **G1 — `generateBot` rate limit** — 8/hour per workspace (branch `phase1-launch`, 2026-11-21).
- ⬜ **G2 — botgen preview-job TTL reaper** (preview_ready jobs never expire).
- ⬜ **G3 — FK-race NULL-stamp retry** in `RecordInbound` (campaign attribution).
- ⬜ **G4 — `bots.workspace_id` schema drift** (migration 0001 nullable vs prod NOT NULL).
- ✅ **G6 — `messages.customer_profile_id` never stamped live** — FIXED on `phase1-launch` (2026-11-21): the inbound path links the conversation after resolving the profile; outbound rows stamp themselves at insert; real-Postgres regression test. *Original finding:* Only the one-time `BackfillProfiles`
  job ever sets it; `RecordInbound`/`RecordOutbound` don't touch it, so every message sent since that
  backfill is silently unlinked from the customer spine — degrading `/customers` conversation counts
  and `needs_attention`, and likely the Brain snapshot too. Found while scoping E1 (2026-08-02); E1's
  own joins deliberately avoid this column and go via `phone_normalized` instead.
- ⬜ **G5 — processor.go refactor** (541 lines — split for maintainability).

## H. Error handling & messaging (CRM-wide)

- ⬜ **H1 — Human-readable errors everywhere.** Never show raw API / JSON / status-code errors to
  users (e.g. `(#133010) Account not registered … OAuthException … fbtrace_id`). Two parts:
  1. **Audit** — find every spot across the CRM (frontend toasts/alerts + backend error strings
     passed through) where a raw error leaks.
  2. **Friendly error mapping** — a shared layer mapping known errors (Meta codes like 133010,
     auth failures, network/timeouts, validation) to clear, actionable text, with a safe generic
     fallback for anything unmapped. Never expose `fbtrace_id` / stack / JSON.

## I. Platform connections (Shopify, Shiprocket, WooCommerce, …)

- ✅ **I1 — Research pass per platform** (DONE 2026-08-02). Verdict: **WooCommerce first** (merchant
  self-generates a Consumer Key/Secret in their own WP admin → zero platform review, exact shape of
  the Shiprocket credential flow; full bidirectional product/order/stock REST APIs). **Shopify =
  v1.5 fast-follow** (higher payoff but its public-app OAuth path needs Shopify's own app review,
  ~1-2 wk, same class as the Meta reviews). **Wix** deprioritized (OAuth-only, ~15-day review, lower
  SMB prevalence). **Etsy excluded** (marketplace not storefront — Etsy owns checkout, no push-back;
  niche craft audience). **Magento / Amazon / Flipkart** excluded (enterprise / separate
  "sell on marketplaces" initiative). **Shiprocket confirmed courier-only** — it's a fulfillment
  layer, not a storefront; the one narrow future add is COD-remittance + NDR action APIs (logistics,
  not catalogue/order sync). Full report on dev-flow ticket `fbcb71a1` (`wa-platform-connections`).
- 🟡 **I2/I3 — Connections tab + connector architecture — SLICE 1 SHIPPED 2026-08-04 (commit 3ed9257,
  migration 0038).** New `internal/connections` leaf package (`Connector` interface mirroring
  `reputation.Connector`/`payment.Provider`), a WooCommerce adapter, workspace-scoped
  `platform_connections` table with AES-256-GCM-encrypted credentials (reused the Phase-B
  `encryptSecret`), and a new **Connections sub-tab under WhatsApp** (`/connections`) where a merchant
  pastes their store URL + keys → live-validate → one-time catalogue **import** into the shared
  `products` table (tagged `external_source='woocommerce'`, idempotent re-import upsert). Security:
  a shared `internal/safehttp` SSRF guard (dial-time resolved-IP re-check defeats DNS rebind, blocks
  private/loopback/link-local/metadata/CGNAT, https-only, redirect-guarded) protects both the
  connector's fetch AND — fixed here — the pre-existing `UploadMediaFromURL` sink the bulk import
  feeds. Reviews: code-review + qa-blackbox + security-auditor all SHIP-with-fixes; fixes applied +
  SSRF fix security-re-verified PASS. **Renamed "Connections" → "Connector"** (label + `/connector`
  route) 2026-08-04 (commit b239cb8).
- ✅ **I2/I3 SLICE 2 — order sync + customer enrichment — SHIPPED 2026-08-04 (commit ab8b29c,
  migration 0039).** The connector's real purpose per the founder: not just product import but
  **orders**. "Sync orders now" polls WooCommerce for orders modified since the last sync (through the
  same `safehttp` SSRF-guarded client, **no webhook = no new public surface**) → upserts them into the
  existing `orders` table (tagged `external_source`/`external_id`, migration 0039, idempotent) → they
  show in the Orders inbox with Woo status mapped onto SmartSeller's vocabulary → each buyer enriches
  the unified customer spine via `ResolveProfile` (now carrying email). **Critical safety property
  (verified two ways + against the live DB): syncing historical orders NEVER sends WhatsApp lifecycle
  messages** — `CreateExternalOrder` never calls the send engine AND pre-seeds the `order_notifications`
  ledger for every stage; it also skips `DecrementStockForOrder` (Woo owns stock) and
  `activation.FirstOrder`; draft/abandoned-checkout orders are filtered out. Reviews: code + qa +
  security-auditor (light) all SHIP; nits fixed. **Slice 2b DEFERRED** (dev-flow `f24e88eb`): the bot
  **"where's my order" auto-answer** (deterministic phone→profile→orders lookup, token-frugal — the
  rest of the founder's "tell about the order details"); bidirectional status push (SmartSeller→Woo);
  a real-time HMAC-signed order **webhook** (security-auditor mandatory then).
- ✅ **Shiprocket in the Connector hub — SHIPPED 2026-08-04 (commit 97f9a35).** Founder: "Shiprocket
  we have to add in this." The existing Shiprocket delivery integration (courier connect + ship +
  webhook, previously a separate **admin-only** `/delivery` page) is now a **self-serve** card inside
  the Connector page: routes flipped `adminGate` → `requireWorkspace`, a per-workspace rate-limit + an
  in-process per-order single-flight guard added to the real-money "Approve & ship" action, the
  standalone `/delivery` page retired, and the **Connections nav item promoted to a top-level ungated
  item** (it feeds WhatsApp + Website + delivery, so it must not be locked behind any one pillar's
  plan). Reviews: security-auditor **PASS** (tenancy holds, creds encrypted/write-only, ship
  rate-limited+idempotent, payments still admin-gated), code + qa SHIP-with-fixes. **This resolves the
  earlier open "connector self-serve vs admin-gated" decision → self-serve** (storefronts + delivery).
- **Connector roadmap (founder-directed, 2026-08-04):**
  - **Wix — BUILT & SHELVED** on branch `wa-connector-wix` (backend generalization: field-map
    credentials + `/api/connections/{platform}/...` routes + a connector registry/catalog; a Wix
    products+orders adapter to the live dev.wix.com API). Founder did **not** approve shipping it yet;
    ready to merge when approved (one known fix: the generic connect handler must merge stored creds on
    a blank-secret edit).
  - **Review-gated — "list, do later"** (each needs the platform's own multi-week review before it can
    ship): **Shopify** (Partner OAuth review), **Amazon SP-API** (AWS/IAM + PII approval), **Flipkart
    Seller** (Seller-Hub approval), **Google Business Profile** (Google sensitive-scope verification).
  - **Different-shape, queued (not approved):** **Zoho Books** (GST invoicing + contacts — top Indian
    accounting need, own interface not products/orders), **Calendly / Google Calendar** (bookings).
  - **Deferred / low value:** **Dukaan** (highest India payoff but only an unofficial Postman-collection
    API — needs a real store + spec to build reliably), **BigCommerce** (trivial once the generalization
    lands, low India payoff). **Excluded (no usable merchant API):** Vyapar/Tally/Khatabook/myBillBook,
    Meesho/Myntra/Fresha/MioSalon/Zenoti/Bikayi, Squarespace, Instamojo.

---

**2026-11-21 — Phase 1 (WhatsApp-only launch) hardening landed on `phase1-launch`:** see
[PHASE1_LAUNCH.md](PHASE1_LAUNCH.md) §2 (panic-safety, concurrency cap, graceful shutdown, LLM retry,
G1, G6, Embedded-Signup entitlement gate, CI). Phase 1 blockers still open here: **C1** only if pricing
advertises message allowances; **E6 PII-URL retention** before heavy use.

**Total: 28 items across 9 themes.** Next step: pick the first item by priority and run it
through the dev-flow board (scope → build → review).
