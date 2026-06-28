# PAYMENTS_DELIVERY_PLAN.md — payments (Cashfree + Razorpay) + delivery (Shiprocket + NimbusPost)

**Status**: 🟢 ACTIVE — Razorpay payments shipped; provider abstraction + delivery in progress. The
**single** plan for both pillars (no per-feature MD sprawl). Decisions in §D.
**Date**: 2026-06-16 (revamped post owner-research). **Prereqs**: [PILLARS_PLAN.md](PILLARS_PLAN.md) · [CLAUDE.md](../../CLAUDE.md) · [HANDOFF.md](../../HANDOFF.md) · [TEAM.md](../reference/TEAM.md).
**Author**: cross-functional team (PM · Architect · Backend · DB · Frontend · UI/UX · Security · QA · Senior Reviewer).

> SmartSeller is becoming a Shopify-lite + CRM + Payments + Logistics platform for Indian sellers:
> store on `seller.smartseller.in` → customer orders → **payment to the seller's bank** → order in the
> CRM → **shipping label/AWB auto-generated** → courier picks up & delivers → seller **tracks everything**.
> This needs **platform/marketplace-grade** payment + logistics integrations, provider-abstracted, with
> **two providers each** for V1 and an **admin-only** initial rollout (partner approvals are the critical path).

---

## PART A — PAYMENTS: two providers (Cashfree + Razorpay), provider-abstracted

> **Owner research (2026-06-16):** V1 integrates **Cashfree** (best for platforms/marketplaces) **and
> Razorpay** (best brand). Both behind one `payment.Provider` abstraction; the seller picks one and
> connects. PayU is V2.

### A0. Provider research → which two for V1
| Provider | Why | V1? |
|---|---|---|
| **Cashfree** | Built for **platforms/marketplaces**: merchant-onboarding APIs, **embedded KYC inside our app**, easy sub-merchant creation, strong payouts. Best for our "seller activates inside SmartSeller" vision. | ✅ Primary |
| **Razorpay** | Most-trusted brand, best Checkout UX, UPI/cards/netbanking/wallets; supports sub-merchant onboarding via **Partner APIs**. | ✅ Secondary |
| **PayU** | RBI-approved, enterprise, good success rates; weaker DX + marketplace tooling. | ⏳ V2 backup |

### A0b. Two connection MODELS (build A now, B after partner approval)
| Model | How | When |
|---|---|---|
| **A. Per-merchant keys** | Seller creates their own gateway account, pastes **API keys** into our setup; we store them encrypted per workspace and transact on their account. **No partner approval needed.** | ✅ **Ships now** (Razorpay built; Cashfree adapter next). |
| **B. Platform onboarding** ("create merchant" / embedded KYC) | We're the **partner**; sellers are onboarded as **sub-merchants** via the gateway's onboarding API (Cashfree embedded KYC, Razorpay Partner) — no key pasting, KYC inside SmartSeller. | ⏳ **After partner approval** — develop the integration now, flip on when approved. Cashfree is the lead here. |

### A1. The flow we build (Model A, Standard Checkout — server-authoritative)
1. **Owner setup** (CRM → Payments): a guided page (how to make a Razorpay account + get test keys) + inputs for **Key ID**, **Key Secret**, **Webhook Secret**; **"Test connection"** validates the keys against Razorpay; toggle **Enable**.
2. **Customer checkout** (storefront): server creates a Razorpay **Order** (`POST /v1/orders`, amount in paise — already our unit) with the **workspace's** keys → returns `order_id`. Storefront opens **Razorpay Checkout.js** with `{key: key_id, order_id}` (key_id is public; secret never leaves the server).
3. **Confirm** (two server-side guards, never trust the client):
   - On the client success callback we post `razorpay_payment_id|order_id|signature` → server verifies **HMAC-SHA256(order_id|payment_id, key_secret)**.
   - **Webhook** `payment.captured`/`order.paid` → verify **webhook signature** (HMAC of the raw body with the webhook secret) → mark paid **idempotently** (our `MarkOrderPaid` already is). Webhook is the authoritative confirmation.
4. **Fallback:** a workspace with **no** Razorpay config keeps the existing **sandbox** `DummyProvider`, so nothing breaks and demos still work.

### A2. Architecture (fits the existing seam — `payment.Provider`)
- **Storage:** new `payment_accounts(workspace_id PK, provider, key_id, key_secret_enc, webhook_secret_enc, enabled, updated_at)`. Secrets **AES-256-GCM encrypted** with the existing `ENCRYPTION_KEY` (same as per-bot WhatsApp tokens) — **write-only over the API**, never returned (UI shows "connected").
- **Per-workspace provider:** today `httpapi` holds one global `s.payments`. Add a **resolver** `paymentFor(workspaceID)` that loads the workspace config and returns a configured provider (Razorpay if enabled, else dummy). The public order/pay/confirm handlers already have the workspace (via slug) → swap `s.payments` for `paymentFor(ws)`.
- **New adapter** `internal/payment/razorpay.go` implementing `Provider` (CreateIntent → Razorpay order; Verify → signature check). Stdlib HTTP (no SDK), per our conventions.
- **Config/secrets** via `internal/config` (R1). Keys are **per-workspace data**, not env.

### A3. Security (non-negotiable, TEAM §5)
- Secret + webhook secret **encrypted at rest, write-only**, never logged, never sent to the frontend.
- Amount computed **server-side** (already), payment **server-verified** (signature + webhook), confirm **idempotent**. Webhook endpoint is **per-workspace** and **signature-gated**.

### A4. Owner action (external, start now)
Create a **razorpay.com** account → **Test Mode** → **Settings → API Keys → Generate Test Key** (`rzp_test_…` + secret) → share with us. KYC + live keys whenever ready. (Full steps already given.)

---

## PART B — DELIVERY: 3rd-party delivery-provider integration (per-merchant)

> **Owner-confirmed model (2026-06-16):** NOT in-house staff. We **partner with delivery providers**
> (aggregators/couriers). The **seller connects their own provider account** (via our CRM, guided like
> Razorpay); a placed order, once the **seller approves** it, is **pushed to the provider's API**,
> scheduled for pickup/delivery, and the **provider's tracking updates** flow back to us → the order
> status + the customer's WhatsApp. Same shape as per-merchant payments.

### B0. Provider research → which two for V1 (aggregators, NOT direct couriers)
> **Do NOT** integrate Delhivery/BlueDart/DTDC/Xpressbees directly (months of carrier management).
> Integrate **aggregators** — one API ⇒ many couriers. V1 = **Shiprocket + NimbusPost**.

| Provider | Why | V1? |
|---|---|---|
| **Shiprocket** | Leading aggregator — **many couriers** (Delhivery, BlueDart, DTDC, Xpressbees, Ecom, Shadowfax), AWB, pickup scheduling, COD, **tracking APIs/webhooks**, seller onboarding. | ✅ Primary |
| **NimbusPost** | Often **cheaper**, strong COD performance + API; popular with D2C. | ✅ Secondary |
| **Pickrr / Delhivery-direct / Porter (hyperlocal)** | Multi-carrier or single-courier / same-day. | ⏳ V2/V3 |

**Design once, plug many:** a `delivery.Provider` interface (mirrors `payment.Provider`) — Shiprocket +
NimbusPost ship behind it; the seller picks one and connects (per-merchant credentials).

### B1. The flow we build (Shiprocket first, provider-abstracted)
1. **Owner setup** (CRM → Delivery): a **guide** to create/connect their provider account + inputs for
   the provider **credentials/API token** (encrypted per workspace) + **pickup address**; **"Test
   connection"**; **Enable**.
2. **Order placed → seller approves** (Orders inbox): an **"Approve & ship"** action appears on a paid/
   confirmed order.
3. **Create shipment**: server calls the provider API with the order (items, weight/dimensions if set,
   delivery address, COD/prepaid) → gets a **shipment id + AWB + tracking URL**; we **schedule pickup**.
4. **Tracking → status → customer**: the provider's **webhook** (or polling) updates flow in; we **map**
   them to our **extended order status** (`out_for_delivery`, `returned` added — OWNER-CONFIRMED) and the
   existing **order-status → WhatsApp** notifier auto-updates the **customer** with the tracking link.

### B2. Architecture (mirrors per-merchant payments + order-status — proven seams)
- **Storage:** `delivery_accounts(workspace_id PK, provider, credentials_enc, pickup_json, enabled,
  updated_at)` — secrets **AES-256-GCM encrypted**, write-only over the API. On `orders` (additive):
  `delivery_provider`, `shipment_id`, `awb`, `tracking_url`.
- **Status model (OWNER-CONFIRMED): extend the existing order status** with `out_for_delivery` +
  `returned` — one status the customer already sees, one source of truth (`OrderStatuses`).
- **Provider abstraction:** `internal/delivery` pkg — `Provider` interface (CreateShipment, CancelShipment,
  MapWebhookStatus, …) + `internal/delivery/shiprocket.go` (stdlib HTTP, no SDK). Per-workspace resolver
  like payments.
- **Endpoints:** admin `GET/PUT/DELETE /api/delivery/account` (connect/test/disable) + `POST
  /api/orders/{id}/ship` (approve & create shipment); provider **webhook** `POST
  /public/delivery/{provider}/webhook` (signature/secret-verified, idempotent → status + notify).
- **Frontend:** CRM **Delivery** setup page (guide + credentials + test) + order-detail **Ship** action +
  **tracking link/AWB** display.

### B3. Security
- Provider credentials **encrypted at rest, write-only**, never logged/sent to the frontend. Webhook
  endpoint **secret/signature-verified** + **idempotent**. Shipment creation is an **authed seller
  action** (no auto-ship without approval). Customer PII limited to the delivery need.

---

## B3a-0. TARGET = embedded onboarding (seller never leaves SmartSeller) — owner-confirmed
The end state: a seller **configures payments + delivery from our CRM** — no separate login to Razorpay/
Cashfree/Shiprocket, no copy-pasting keys. They fill business + bank + KYC details in our UI; we call the
provider's **onboarding API** to create them as a **sub-merchant/seller** under our **partner** umbrella;
money/shipments are attributed to them. This is **Model B** (§A0b) and it is the product requirement.

**What embedded onboarding REQUIRES (the real "accounts" to open now — these are the long lead):**
| Provider | Apply for (partner/onboarding program) | Embedded onboarding maturity |
|---|---|---|
| **Cashfree** | **Cashfree Partner / Easy-Onboarding API** (create sub-merchants + embedded KYC). | ✅ Strong — built for this; our lead provider. |
| **Razorpay** | **Razorpay Partners** (aggregator) or **Route Linked Accounts** (create accounts + KYC via API). | ✅ Good (partner approval needed). |
| **Shiprocket** | **Shiprocket channel/partner / seller-onboarding API**. | ⚠️ Less standardised — confirm embedded multi-seller onboarding is available; else fall back to seller-connect. |
| **NimbusPost** | **NimbusPost reseller/partner API**. | ⚠️ Confirm embedded onboarding scope. |

**How we get there without being blocked (two-step):**
1. **Build the PLUMBING now (Model A, your TEST merchant accounts).** Create your own test merchant on each
   provider, give me the **test keys**, and I build + verify the actual pay/ship flow (create order, checkout,
   webhook / create shipment, AWB, tracking). The transaction code is the **same** under embedded onboarding.
2. **Layer EMBEDDED onboarding (Model B) after partner approval.** Once each partner program is approved, we
   swap "paste keys" for "our CRM onboarding form → provider onboarding API → sub-merchant created + KYC", and
   the verified plumbing keeps working. So the test keys below are **not throwaway** — they de-risk Model B.

## B3a. Partner account setup — how to get TEST credentials (do these one by one)
> Step 1 above. Use **TEST / sandbox** keys (no KYC). Paste each set into the matching CRM setup page (or to
> me) and I wire + verify. Also **apply to each partner program in parallel** (the table above) — that's the
> gate for the embedded experience. Exact menu labels may differ slightly as dashboards change.

**1) Razorpay (payments) — integration already built, do this first.**
1. Sign up at **razorpay.com** (business email). Dashboard opens in **Test Mode**.
2. **Settings → API Keys → Generate Test Key** → copy **Key ID** (`rzp_test_…`) + **Key Secret** (shown once).
3. **Settings → Webhooks → Add New Webhook** → URL = the one on our Payments page
   (`…/public/site/<slug>/razorpay/webhook`) → set a **Secret** → tick events `order.paid` + `payment.captured`.
4. Give me: **Key ID, Key Secret, Webhook Secret.** Test card: `4111 1111 1111 1111`, any future expiry/CVV.

**2) Cashfree (payments).**
1. Sign up at **cashfree.com** → Merchant Dashboard → switch the environment toggle to **Test / Sandbox**.
2. **Developers → API Keys** (Payment Gateway) → copy **App ID** (`x-client-id`) + **Secret Key** (`x-client-secret`).
3. **Developers → Webhooks** → add our webhook URL → note the signing secret.
4. Give me: **App ID + Secret Key (sandbox).** Flow: server creates a PG Order → `payment_session_id` →
   storefront opens **Cashfree JS SDK** → verify via order status / webhook. Sandbox base `sandbox.cashfree.com/pg`.

**3) Shiprocket (delivery aggregator).**
1. Sign up at **shiprocket.in** (free). Add a **Pickup Address**: **Settings → Pickup Addresses** — note the
   **pickup nickname** (used when creating shipments).
2. Create an **API user**: **Settings → API → Create an API User** (a dedicated email + password). Shiprocket
   has **no static API key** — we call `POST /v1/external/auth/login` with that email+password → a **Bearer
   token** (auto-refreshed by us).
3. Give me: **API-user email + password** + **pickup nickname.** Flow: auth → create order → assign courier
   (AWB) → schedule pickup → track (webhook/API). *Note: real pickups need wallet recharge + seller KYC; API
   + cancellable test orders work without it.*

**4) NimbusPost (delivery aggregator).**
1. Sign up at **nimbuspost.com** (seller account).
2. **Settings → API / Integrations** → get the **API key** (or email+password we exchange for a token via
   `POST /api/v1/users/login`).
3. Give me: **API key (or email + password).** Flow mirrors Shiprocket (create shipment → AWB → track).
   *Same KYC/wallet caveat for live pickups.*

**Reality check (be honest):** payment gateways have clean sandboxes (no money moves). Logistics aggregators
usually test against the **live** API with **cancellable test orders** and may gate real label generation
behind **KYC + wallet** — so we build + verify the API flow now, and real AWBs switch on after the seller's
account is fully set up.

## B4. Rollout gating — admin-only in the initial phase (owner-confirmed)
Payments + Delivery setup are **shown only to admin users** at first (not normal sellers), because they
depend on **partner approvals** (Cashfree/Razorpay partner, Shiprocket/NimbusPost accounts) and the
platform-onboarding (Model B) isn't approved yet.
- **Gate (both layers):** frontend hides the nav + page for non-admins (`api.adminMe().is_admin`); backend
  `/api/payments*` + `/api/delivery*` return 403 for non-admins (`isAdminFromCtx`). One `adminGate`
  middleware so it's a **single toggle to unlock** for everyone later.
- **Per-merchant keys (Model A) work today** for the admin's own stores; nothing customer-facing breaks
  for normal sellers (their checkout stays sandbox until we unlock + they connect).
- **Approval-gated go-live:** we **build + test** all adapters now (sandbox/test keys); real money + real
  shipments switch on per provider as each approval/account lands.

## C. Build order (small, reviewable slices)
**Payments (✅ A-1…A-4 shipped for Razorpay; provider-abstracted):**
- **A-1** ✅ `payment_accounts` storage + encryption + admin API. (migration 0022)
- **A-2** ✅ `internal/payment/razorpay.go` + per-workspace resolver.
- **A-3** ✅ Storefront Checkout + per-merchant webhook (signature-verified, idempotent).
- **A-4** ✅ CRM Payments setup page.
- **A-5** **Admin-gate** the Payments nav/page/routes (initial phase).
- **A-6** **Cashfree** adapter (`internal/payment/cashfree.go`) + provider field on the setup page (seller
  picks Cashfree or Razorpay). Model A (per-merchant keys) now; **Cashfree Model B onboarding** after partner approval.

**Delivery (Shiprocket + NimbusPost, provider-abstracted; admin-gated):**
- **B-1** `delivery_accounts` storage (encrypted, `provider` field) + `orders` shipment columns + extend
  `OrderStatuses` (`out_for_delivery`/`returned`) + admin connect/test/disable API.
- **B-2** `internal/delivery` pkg + `Provider` interface + `shiprocket.go` **and** `nimbuspost.go` adapters
  + per-workspace resolver + `POST /api/orders/{id}/ship` (approve & create shipment, schedule pickup).
- **B-3** Provider **webhook** (verified, idempotent) → status mapping → customer WhatsApp; CRM Delivery
  setup page (provider picker + guide + creds + test) + order-detail Ship action + AWB/tracking display.

Each slice: additive/idempotent migration mirrored once (R1), `go build/vet/test` + `npm run build` green, live-bot + storefront safe, senior-reviewed.

---

## D. Decisions taken (updated 2026-06-16, post-research)
1. **Payments = two providers: Cashfree + Razorpay**, behind one `payment.Provider` abstraction; seller
   picks one + connects. **Model A (per-merchant keys) ships now** (Razorpay done, Cashfree next);
   **Model B (Cashfree platform onboarding / embedded KYC) after partner approval.** PayU = V2. ✔
2. **Delivery = two aggregators: Shiprocket + NimbusPost** (NOT direct couriers), per-merchant, behind
   one `delivery.Provider` abstraction; approved orders pushed to the provider → tracking → customer. ✔
3. **Status model = extend the existing order status** (`out_for_delivery` + `returned`). ✔
4. **Initial-phase rollout = admin-only** (nav + page + routes), one `adminGate` toggle to unlock later. ✔
5. **Approval-gated go-live:** build + test all adapters now (sandbox/test); switch on per provider as
   partner approvals / accounts land. ✔
6. **One plan doc** for both pillars (this file) — no per-feature MD sprawl. ✔

*Owner external actions in parallel: Cashfree + Razorpay partner/accounts (+ test keys); Shiprocket +
NimbusPost accounts (+ API credentials). Next build slices: A-5 admin-gate, A-6 Cashfree, then B-1…B-3.*
