# EXECUTION_PLAN.md — wind up to a real, production-safe product by ~July 20

**Status**: 🗄️ HISTORICAL (the July sprint; Stages Q/A/B and most of D shipped, Razorpay LIVE did not). **Current program: [docs/plans/PHASE1_LAUNCH.md](docs/plans/PHASE1_LAUNCH.md)** (2026-11-21).
**Created**: 2026-06-28. **Owner**: founder + cross-functional team ([TEAM.md](docs/reference/TEAM.md)).
**Subordinate to** [MANIFESTO_ALIGNMENT.md](MANIFESTO_ALIGNMENT.md) (gap map) and [MANIFESTO.md](MANIFESTO.md) (vision).
This doc is the **sequencing + definition-of-done** for the next ~3 weeks. HANDOFF "NEXT" points here.

> **Founder decisions (2026-06-28), locked:**
> 1. **Unified customer spine = persisted central profile** (phone-first), not a half-measure. The real
>    "one customer, one timeline" the manifesto needs.
> 2. **"Do it for me" = approve-first, one-tap.** Background computation is automatic; anything that
>    *messages a customer* needs one human tap (owner stays in control). Per-action auto-pilot is a later toggle.
> 3. **July-20 must-have scope = Spine + actionable Daily Brief + Quality hardening + Razorpay LIVE.**
>    Instagram and Operations (invoices/delivery) are **stretch** — only if the core lands clean.
> 4. **Quality is a gate, not a phase.** No stage ships unless its DB/schema/logging/tests bar is met (§2).

---

## 0. Honest current state (verified in code, 2026-06-28)

We are at **~25%** of the manifesto vision. What's *real* vs *presentational*:

| Area | Real today | Gap |
|---|---|---|
| **WhatsApp AI** | ✅ live bot, catalogue, orders, templates, marketing M0–M3 | STOP→opt-out handler missing |
| **Website/Store** | ✅ AI builder, storefront, cart, checkout, sandbox pay, reviews | — |
| **Payments** | 🟡 sandbox `DummyProvider` + per-merchant Razorpay creds | **not live** (test keys) |
| **Customer identity** | 🔴 **read-only runtime aggregation by phone** (`internal/bot/customers.go`) | **no persisted profile**; email↔phone never bridged; can't merge |
| **Daily Brief** | 🟡 ~70% — yesterday's numbers, needs-reply, win-back nudge all real | every "do it for me" button is a **dead navigation link**; no action engine wired |
| **CRM UX** | 🟡 dark shell, Customer 360, dashboard | WhatsApp under leaky `/bots/[id]/*`; **no onboarding tour**; feels like a CRM |
| **Code/DB quality** | 🟡 sound isolation, paise money in orders, no IDOR | **P0/P1 debt open** (§2.1) — must close before real customers |

**The one sentence:** the *engine* works; the *spine* (one customer) and the *brain* (proactive actions)
don't exist yet, and there's production-blocking debt. This plan builds the spine + brain and closes the debt.

---

## 1. Locked architecture — the unified customer spine

**New table `customer_profiles` (phone-first), migration `0010_customer_profiles.sql`.** Every human in a
workspace is one row, keyed by normalized phone, optionally linked to a storefront account by email.

```sql
CREATE TABLE IF NOT EXISTS customer_profiles (
    id                     uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id           uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    phone_normalized       text NOT NULL,                 -- E.164 digits, e.g. "919876543210"
    email                  text,                          -- optional; many WhatsApp-only customers have none
    name                   text NOT NULL DEFAULT '',
    storefront_customer_id uuid REFERENCES customers(id) ON DELETE SET NULL,  -- link to login account
    opt_in_status          text NOT NULL DEFAULT 'unknown',   -- opted_in|opted_out|unknown
    total_spent_paise      bigint NOT NULL DEFAULT 0,
    orders_count           int    NOT NULL DEFAULT 0,
    conversations_count    int    NOT NULL DEFAULT 0,
    channels               text[] NOT NULL DEFAULT '{}',       -- whatsapp|website|marketing|reviews
    first_seen_at          timestamptz NOT NULL DEFAULT now(),
    last_activity_at       timestamptz,
    created_at             timestamptz NOT NULL DEFAULT now(),
    updated_at             timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS customer_profiles_ws_phone_uniq ON customer_profiles(workspace_id, phone_normalized);
CREATE INDEX IF NOT EXISTS customer_profiles_ws_email_idx ON customer_profiles(workspace_id, email) WHERE email IS NOT NULL;
CREATE INDEX IF NOT EXISTS customer_profiles_ws_activity_idx ON customer_profiles(workspace_id, last_activity_at DESC);
```

**Linkage FKs (nullable, populated at write-time + backfill):**
`orders.customer_profile_id`, `messages.customer_profile_id`, `marketing_contacts.customer_profile_id`,
`reputation_responses.customer_profile_id` — each `uuid REFERENCES customer_profiles(id) ON DELETE SET NULL`.

**Resolution rule (single source of truth, one Go function `ResolveProfile(wsID, phone, email, name)`):**
1. Normalize phone via the existing `marketing.NormalizePhone` (the **one** normalizer — fix the inconsistent call sites).
2. Upsert on `(workspace_id, phone_normalized)`; merge email/name if newly known; append channel; bump `last_activity_at`.
3. Return the profile id; callers stamp it on their row.

**Backfill migration logic** (idempotent, run once, verified):
- For every `marketing_contacts`, `orders` (by `customer_phone`), `messages.wa_id`, `reputation_responses.contact`
  → normalize phone → upsert a profile → set the linkage FK. Email bridged from `customers.phone`/`customers.email`
  where a phone matches. **Gate: `SELECT count(*) FROM orders WHERE customer_profile_id IS NULL AND customer_phone <> ''` = 0 after backfill.**

**Why phone-first:** WhatsApp-first business; phone is the only key present in every channel. Email is sparse
(many customers never create a storefront login). The current read-only aggregation already proves phone is the
working join key — we're just **persisting** it and bridging email.

**Customer 360 then reads ONE table + its FKs** (replaces the 4-table runtime scan in `GetCustomerByPhone`),
and becomes **writable** (merge two profiles, edit name/email) — the foundation for everything proactive.

---

## 2. The quality bar (gate on EVERY stage)

Founder's #1 process concern. **A stage is "done" only when all of these hold** (extends [TEAM.md](docs/reference/TEAM.md) DoD):

1. **Schema**: migration is additive + idempotent (`IF NOT EXISTS`), **and** `0001_init.sql` matches prod
   (no nullable-where-prod-is-NOT-NULL drift). New tenancy columns get the right FK + `ON DELETE`.
2. **Single source**: no duplicate migration numbers; a `schema_migrations` tracking table records what ran.
3. **Logging**: every error path in a touched handler uses `slog` with context — **no `_ =` swallowed errors**
   on writes/payments. Async goroutines (webhook) get panic-recovery + logging.
4. **Money**: paise (`int64`) end-to-end on any new path; no new TEXT money columns.
5. **Security**: new public routes are rate-limited; new go-live actions are entitlement-gated; no internal
   error/DB strings leaked to clients.
6. **Tests**: `go build ./... && go vet ./... && go test ./...` green; new logic has a unit test.
7. **Web**: `cd web && npm run build` + `cd site && npm run build` green.
8. **Live-safe**: live bot (`indian-blocks-print`) still answers + lists catalogue; a published storefront still loads.

### 2.1 P0/P1 debt to close (Stage Q — woven through, P0 first)

| # | Issue | File(s) | Sev |
|---|---|---|---|
| Q1 | Duplicate `0006_*` migration numbers; no migration-tracking table | `migrations/0006_*.sql`, `embed.go` | P0 |
| Q2 | `0001_init.sql` weaker than prod: `bots.workspace_id`/`products.workspace_id` nullable | `migrations/0001_init.sql:59,122` | P0 |
| Q3 | Silent failures in payment-confirm + order path (`_ =` drops, no log) | `internal/httpapi/orders.go:310,319` | P0 |
| Q4 | `publicOrderStatus` order-ref enumeration (per-IP only, no per-ref/auth) | `internal/httpapi/orders.go:348+` | P1 |
| Q5 | Reviews go-live (`PUT /api/reviews/config enabled=true`) ungated (paywall bypass) | `internal/httpapi/reputation.go` | P1 |
| Q6 | Sparse/zero logging: `delivery.go`, `customers.go`, `categories.go`, `payments.go` | `internal/httpapi/*` | P1 |
| Q7 | `PriceToPaise` silently returns 0 on parse failure (catalogue prices are TEXT) | `internal/bot/orders.go:172` | P1 |
| Q8 | Webhook async processor swallows errors/panics | `internal/httpapi/webhook.go:164` | P1 |
| Q9 | Dead `products.bot_id`, legacy `workspaces.plan` dual-authority | `migrations/0001_init.sql:18,109` | P2 (post-launch) |

---

## 3. Stage-wise plan (must-have core)

### Stage Q — Quality hardening (Week 1, P0 immediately; P1 woven through)
- Q1: add `schema_migrations` tracking table in `PostgresStore.Migrate`; renumber the duplicate `0006` deterministically.
- Q2: bring `0001_init.sql` to prod parity (`NOT NULL` on the two tenancy columns, guarded for existing data).
- Q3/Q8: wrap payment-confirm + webhook-goroutine errors with `slog` + recovery.
- Q4/Q5: rate-limit/auth `publicOrderStatus`; entitlement-gate Reviews go-live.
- Q6/Q7: logging pass on the silent handlers; `PriceToPaise` returns an error + logs on malformed input.
- **Gate**: §2 + a boot-against-DB smoke test.

### Stage A — Unified customer spine (Week 1)
- A1: migration `0010_customer_profiles.sql` (table + FKs) — additive, mirrored, applied to Supabase + verified.
- A2: `internal/customer` (or `internal/bot/profiles.go`) — `Profile` type + `Store` + `ResolveProfile` upsert
      (the single normalizer). Unit tests: new profile, merge email, phone-normalization edge cases, idempotent upsert.
- A3: **write-time stamping** — order create, inbound message persist, marketing import, reputation submit all call
      `ResolveProfile` and set their `customer_profile_id`. (Behavior-preserving; FK nullable so nothing breaks.)
- A4: **backfill** — one-time idempotent backfill in the migration path; verify the `customer_profile_id IS NULL` gate = 0.
- A5: rewrite `GetCustomerByPhone`/`ListCustomersByWorkspace` to read the profile table + FK joins (drop the 4-table scan).
- A6: **writable 360** — `POST /api/customers/{id}/merge`, `PUT /api/customers/{id}` (name/email); Customer 360 page gains
      edit + "merge duplicates". 
- **Gate**: §2 + live 360 shows the same data, now persisted; merge works; no orphan profiles.

### Stage B — Actionable Daily Brief (approve-first) (Week 2)
- B1: `internal/insights` (leaf pkg) — computes, per workspace, from the spine: **win-back** (1+ orders, stale 30d),
      **abandoned checkout** (order created, `payment_status != paid` after N hours), **needs-reply**, **today's revenue/orders**.
      Pure functions, unit-tested, **0 LLM tokens** for the numbers.
- B2: `GET /api/brief` — returns the morning brief (yesterday's numbers + ranked recommended actions w/ audience counts).
- B3: **approve-first action engine** — each recommendation carries a prebuilt action: audience + a **drafted message**
      (reuse the marketing campaign/template engine + `ResolveVariables`). LLM drafts the *copy only* (cheap, cached,
      ≤ a few hundred tokens per draft; never per-view). Owner taps **Review → Send** (or edits). Reuses `sendCampaign`
      under the hood → opted-in audience, throttled worker, delivery counters.
- B4: Dashboard Brief becomes live: real numbers + **working** action cards (the dead links die). Empty/zero states honest.
- **Gate**: §2 + a win-back action actually sends to a test profile via the approve flow; opt-out respected; tokens logged.

### Stage C — Razorpay LIVE payments (Week 1–2, small, parallel)
- C1: real `RazorpayProvider` behind the existing `payment.Provider` (order create + signature-verified webhook + idempotent).
- C2: env/config (`PAYMENT_PROVIDER=razorpay` + keys on Render), per-merchant creds already stored (migration 0022).
- C3: storefront checkout + WhatsApp pay-link use live provider; **server-confirmed only** (never trust client "paid").
- **Gate**: §2 + a real ₹1 test transaction end-to-end (sandbox→live keys), idempotent on replay, signature verified.

### Stage D — CRM "doesn't feel like a CRM" (woven, Week 2–3)
- D1: **rename the WhatsApp routes off `/bots/[id]/*`** to outcome-named paths (engineering leak → owner language); keep redirects.
- D2: **onboarding tour** (the long-deferred 5-step `react-joyride`): Dashboard → connect WhatsApp → add products →
      publish site → "your manager is running." Re-launchable from Help. (CRM_PLAN §3 content.)
- D3: sidebar + dashboard reframed to outcomes (MANIFESTO_ALIGNMENT §2.1 SmartSeller-as-doer copy); the Brief is the home.
- D4: Customer profile page becomes the relationship hub (timeline + one-tap "message"/"win back").
- **Gate**: §2 + a non-technical walkthrough reads as "do this next," not "configure this module."

---

## 4. Stretch (only if core lands clean before July 20)

- **Instagram pillar (Phase H)** — DM auto-reply + comment-to-DM, then submit its own Meta App Review
  (parallelizes approval). [INTEGRATIONS_PLAN.md](docs/plans/INTEGRATIONS_PLAN.md) P3.
- **Operations** — invoices + Shiprocket delivery booking. [PAYMENTS_DELIVERY_PLAN.md](docs/plans/PAYMENTS_DELIVERY_PLAN.md) B.
- **STOP→opt-out** inbound handler (compliance; small — pull forward into Stage Q if time).

---

## 5. Calendar (≈3 weeks: 2026-06-28 → 2026-07-20)

| Week | Primary | Parallel | Exit criteria |
|---|---|---|---|
| **W1 (Jun 28–Jul 4)** | Stage Q P0 + Stage A (spine: migration, resolve, write-stamp, backfill) | Stage C1–C2 (Razorpay adapter) | Spine live + backfilled, 0 orphans; P0 debt closed; Razorpay adapter passes test |
| **W2 (Jul 5–Jul 11)** | Stage B (insights + approve-first Brief actions) | Stage A6 (writable 360) + Stage C3 (live checkout) + Q-P1 | Brief sends a real approved win-back; payments live; 360 merge works |
| **W3 (Jul 12–Jul 20)** | Stage D (CRM reframe + onboarding tour) | Q-P1 finish + stretch Instagram *if green* | Non-technical onboarding works end-to-end; quality bar fully met; **ready for first real customers** |

**Definition of "70-80% / ready to onboard":** a real owner can sign up → connect WhatsApp → add products →
publish a store → take a **live** payment → every customer shows as **one profile with one timeline** → the
**Daily Brief tells them what to do and does it on one tap** → and the system is **production-safe** (P0/P1 closed,
logged, rate-limited, tested).

---

## 6. Risks & mitigations
- **3 weeks is aggressive.** Mitigation: core scope is fixed; Instagram/Operations are explicitly stretch, cut first.
- **Backfill on live data.** Mitigation: idempotent, gated on `IS NULL = 0`, test DB is disposable
  ([memory: test-data-freedom]); FK nullable so a partial backfill never breaks reads.
- **Phone normalization inconsistency** (orders raw text vs marketing E.164). Mitigation: one normalizer at every
  write site; backfill normalizes; add `phone_normalized` as the only key.
- **Approve-first must not become annoying.** Mitigation: one-tap, pre-drafted, batched in the Brief; auto-pilot toggle later.
- **Render free tier cold starts.** Already mitigated (cron-job.org keep-alive).

---

## 7. After July 20 (post-onboarding sequence)
Instagram → Operations (invoices/delivery) → Growth intelligence (segmentation, forecasting, Business Health) →
the full Business Growth OS convergence (MANIFESTO_ALIGNMENT §5 Phases 3–4). Each gated by §2.

## 8. Forward architecture — build the spine for what's coming (founder guidance 2026-06-28)

The customer spine is not just for today's CRM; it is the **hub every future pillar plugs into**. Design
current data decisions so these don't require a re-architecture:

**8.1 Instagram (the next pillar).** Instagram DMs/comments are just another engagement surface. They plug
into the spine exactly like WhatsApp: a new channel (`instagram`, already added to `knownChannels`) + stamp
`customer_profile_id` at the Instagram message write-site. The 360 timeline, win-back, and Brief work
unchanged. **Rule: never build a parallel "Instagram customer" — one person, one profile, many channels.**

**8.2 Marketing is ad-intelligence, not just WhatsApp blasts.** The real Marketing pillar ingests and
**analyzes Google Ads + Facebook/Meta Ads data** and turns it into guidance: *which ads/campaigns convert,
which customers came from which ad, what to spend next, which audience to target, which creative to run.*
This needs three things layered onto (not bolted beside) the spine:
- **Ad-platform data ingestion** — `ad_accounts` (per-workspace OAuth connection, encrypted, mirrors the
  per-merchant Razorpay/WhatsApp pattern) + raw metrics tables (`ad_campaigns`, `ad_insights` — spend,
  impressions, clicks, CPA per campaign/ad/day). Leaf packages (`internal/ads/google`, `internal/ads/meta`)
  behind one `ads.Provider` interface, same swappable-provider discipline as `llm`/`payment`.
- **Attribution / touchpoints** — a `customer_touchpoints` table keyed to `customer_profiles`
  (channel, campaign_id, ad_id, occurred_at, kind=impression|click|conversion). This is how we answer
  *"which ad converted this customer"* and *"what did this spend actually buy."* The spine's `channels[]`
  + `first_seen_at` are the seed; touchpoints are the depth. **Conversions already link** (orders →
  `customer_profile_id`); attribution joins touchpoints→conversions.
- **Intelligence layer** — reads attribution + ad metrics + the spine to recommend: *"₹X on campaign A
  produced Y customers at ₹Z CPA — scale it / pause it,"* *"these 12 customers came from this ad — make a
  lookalike,"* *"this creative converts; reuse the template."* This is the same engine that powers the Daily
  Brief (Stage B), pointed at ad data. **Reuse, don't duplicate.**

**8.3 The invariant that keeps us future-proof.** Every channel, order, ad touchpoint, and conversion
resolves to ONE `customer_profiles` row (the Engineering Philosophy: one customer, one timeline, one
analytics engine). New pillars **add a channel + a source table + stamp the FK** — they never fork identity.
Analytics always reads from the spine, so "where did this customer come from / what did we do / what did it
produce" is always answerable without re-deriving identity. Hold this line in every schema review.
