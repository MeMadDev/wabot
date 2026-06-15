# PAYMENTS_DELIVERY_PLAN.md — per-merchant Razorpay + in-house delivery

**Status**: 🟡 DRAFT for sign-off (plan-first per [TEAM.md](TEAM.md) — build starts after §6 decisions).
**Date**: 2026-06-16. **Prereqs**: [PILLARS_PLAN.md](PILLARS_PLAN.md) · [CLAUDE.md](CLAUDE.md) · [HANDOFF.md](HANDOFF.md) · [TEAM.md](TEAM.md).
**Author**: cross-functional team (PM · Architect · Backend · DB · Frontend · UI/UX · Security · QA · Senior Reviewer).

> Brief: (1) a **"Set up your payment channel"** flow where each shop connects **their own Razorpay**
> (guide + API keys) so customers pay the shop directly; (2) a **delivery** module with **multiple
> delivery agents** — assign an order to an agent, who delivers to the address and updates the status.

---

## PART A — PAYMENTS: per-merchant Razorpay

### A0. Research — the three ways to do Razorpay in a multi-tenant SaaS
| Model | How | Verdict |
|---|---|---|
| **A. Per-merchant API keys** (Standard Checkout) | Each owner creates their **own** Razorpay account, generates a **Key ID + Secret**, pastes them into our "Payments" setup. We store them **encrypted per workspace** and create orders on **their** account. Money lands in **their** bank. | ✅ **Chosen.** No platform KYC, no Razorpay partnership, owner owns the funds + relationship. Matches the brief ("take API key"). |
| **B. Razorpay Route (marketplace)** | Platform collects centrally, **splits** to linked sub-accounts. | ❌ Overkill now — needs platform KYC + Route + we touch other people's money (liability). |
| **C. Partner OAuth** ("Connect with Razorpay") | Owner clicks → OAuth → no key pasting. | ⏳ Nicer UX but needs **Razorpay Partner** approval (lead time). Revisit later; keys-first ships now. |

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

### B0. Research — which delivery provider(s) for Indian SMBs
| Provider | What it is | Fit |
|---|---|---|
| **Shiprocket** | The leading **aggregator** — one API, **many couriers** (Delhivery, Bluedart, Ekart…), COD, label, pickup scheduling, **tracking webhooks**. Sellers self-onboard. | ✅ **First adapter.** One integration ⇒ many couriers; exactly our SMB segment; per-merchant account fits. |
| **Delhivery / Bluedart (direct)** | A single courier's API. | ⏳ Add later for sellers who use them directly (the interface allows it). |
| **Porter / Dunzo / Shadowfax (hyperlocal)** | Same-city, on-demand. | ⏳ Later, for local same-day stores. |

**Design once, plug many:** a `delivery.Provider` interface (mirrors `payment.Provider`) so Shiprocket
ships now and Delhivery/Porter slot in without touching the order flow.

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

## C. Build order (small, reviewable slices)
**Payments first** (clearest, unblocks real money, owner can start the Razorpay account now):
- **A-1** `payment_accounts` storage + encryption + admin API (connect/test/disable). Migration additive.
- **A-2** `internal/payment/razorpay.go` adapter + per-workspace resolver in `httpapi`.
- **A-3** Storefront Razorpay Checkout.js + confirm; **webhook** endpoint (signature-verified, idempotent).
- **A-4** CRM **Payments** setup page (guide + keys + test) — production-grade UI.

**Then delivery (3rd-party, Shiprocket first):**
- **B-1** `delivery_accounts` storage (encrypted) + `orders` shipment columns + admin connect/test/disable API + extend `OrderStatuses` (`out_for_delivery`/`returned`).
- **B-2** `internal/delivery` pkg + `shiprocket.go` adapter + per-workspace resolver + `POST /api/orders/{id}/ship` (approve & create shipment, schedule pickup).
- **B-3** Provider **webhook** (signature-verified, idempotent) → status mapping → customer WhatsApp; CRM Delivery setup page + order-detail Ship action + tracking display. (Later: Delhivery/Porter adapters.)

Each slice: additive/idempotent migration mirrored once (R1), `go build/vet/test` + `npm run build` green, live-bot + storefront safe, senior-reviewed.

---

## D. Decisions taken (2026-06-16)
1. **Payments = per-merchant Razorpay keys** (each shop's money → their own Razorpay). ✔
2. **Delivery = 3rd-party provider integration, per-merchant** (seller connects their own provider
   account; approved orders pushed to the provider API; provider tracking → status → customer).
   **Shiprocket** is the first adapter (aggregator = many couriers), provider-abstracted for
   Delhivery/Porter later. ✔
3. **Status model = extend the existing order status** (`out_for_delivery` + `returned`). ✔
4. **Build order:** Payments (A-1…A-4) → Delivery (B-1…B-3). ✔

*Owner external actions in parallel: (a) Razorpay account + test keys; (b) Shiprocket account + API
credentials. Building starts at A-1.*
