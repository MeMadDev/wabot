# Reviews — Google Reputation Collection via QR (5th pillar)

**Status**: ✅ **BUILT 2026-06-18** (R1–R5 complete; OAuth phase deferred). Migration `0023` applied to
Supabase + verified; Go build/vet/test + web build green; live smoke-tested (landing, Gemini
suggestions, both routes, storefront testimonials). See [HANDOFF.md](../../HANDOFF.md) for the shipped summary.
This doc is retained as the design rationale.
**Author**: Cross-functional team (PM · Architect · Backend · DB · Frontend · Security · AI/Token · Docs)
**Date**: 2026-06-18
**Prerequisite reading**: [CLAUDE.md](../../CLAUDE.md) · [HANDOFF.md](../../HANDOFF.md) · [DESIGN.md](../../DESIGN.md) ·
[INTEGRATIONS_PLAN.md](../../INTEGRATIONS_PLAN.md) · [TEAM.md](../../TEAM.md)

---

## 0. Decisions (locked with the owner — 2026-06-18)

| # | Decision | Choice |
|---|---|---|
| D1 | **Google connection** | **Both** — manual Place-ID / review-link entry now, behind a pluggable connector so Google OAuth slots in later with no rework (mirrors `payment` dummy→Razorpay). |
| D2 | **Landing-page location** | **App domain path** `app.smartseller.in/review/{id}` — a standalone, no-chrome public page (like `/chat/[botId]`). **Independent of whether a website exists.** |
| D3 | **Surface on the storefront** | A **toggle**: collected high-star reviews can optionally appear as testimonials on the merchant's website. Off by default. |
| D4 | **Plan gating** | **All plans**, free trial included — unlocked 5th pillar, drives activation. |
| D5 | **AI suggestions** | **Gemini** via the existing `llm.Provider` (NOT Claude/Node — that part of the PRD is for a different stack). `gemini-2.5-flash`, temp 0.4. |
| D6 | **QR generation** | **Client-side** in the CRM with `qrcode.react` — no backend dependency, downloadable PNG. |

> The PRD you handed over assumes a Node/Express + Claude + Passport.js stack. **We ignore that stack
> section** and re-map every requirement onto what we already run: **Go (`chi`) + Gemini + Next.js 16 +
> Supabase Postgres**. Every capability the PRD needs already has a pattern in this repo (below).

---

## 1. What this is (one line)

A 5th pillar that turns happy walk-in customers into Google reviews: the merchant prints a **QR**, the
customer scans → lands on a branded SmartSeller page → taps a star rating → **4–5★ are routed to Google
(AI-drafted text, one tap)**, **1–3★ are intercepted into private feedback** that never reaches Google and
notifies the merchant in the CRM. All review activity is tracked on a dashboard widget.

## 2. ⚠️ Naming — this is NOT the existing product-review feature

We **already** have a `reviews` feature: **storefront product star-ratings** (migration `0019`, `reviews`
table, `bot.ReviewStore`, `/public/site/{slug}/reviews`) — customers rate *products* and the stars show on
product cards. **This new pillar is different**: it collects *Google business reputation* and is product-
agnostic. To avoid clobbering the existing feature:

- New Go package: **`internal/reputation`** (not `reviews`).
- New tables: **`reputation_config`** + **`reputation_responses`** (the existing `reviews` table is untouched).
- New public routes under **`/public/review/{id}`** (the existing product reviews stay on `/public/site/{slug}/reviews`).
- CRM sidebar label: **"Reviews"** (the customer-facing name) — internally "reputation". The two never share code.

## 3. How it maps onto our stack (every PRD need already has a pattern here)

| PRD asks for | We already have | New work |
|---|---|---|
| Pluggable Google connection (OAuth later) | `payment.Provider` + per-workspace resolver `paymentFor()` + `payment_accounts` table | `reputation.Connector` (manual now) + `reputation_config` |
| Public, unauthenticated landing/API | `/public/*` chi router with own CORS + per-IP/per-resource rate limiters | `/public/review/{id}` routes |
| No-chrome customer web page | `web/app/chat/[botId]/page.tsx` (Chrome-bypassed) | `web/app/review/[id]/page.tsx` |
| AI text generation | `llm.Provider` (Gemini), `GenerateJSON`, generate→validate loop | a small `reputation.Suggest()` call |
| Per-workspace settings page | `/payments` setup page, `payment_accounts` write-only API | `/reviews` connect + settings |
| Dashboard metrics | `GET /api/stats` (`AggregateStats`) | reputation aggregates |
| QR | — (no QR dep today) | add `qrcode.react` to `web/` |

## 4. Data model (migration `0023`, additive + idempotent, mirrored in `schemaSQL`)

Latest applied migration is `0022_payment_accounts.sql`, so this is **`0023_reputation.sql`**.

```sql
-- Per-workspace reputation/Google-review configuration (one row per workspace).
CREATE TABLE IF NOT EXISTS reputation_config (
    workspace_id        UUID        PRIMARY KEY REFERENCES workspaces(id) ON DELETE CASCADE,
    connector           TEXT        NOT NULL DEFAULT 'manual',  -- manual | google_oauth (future)
    place_id            TEXT        NOT NULL DEFAULT '',        -- Google Place ID (not secret)
    review_url          TEXT        NOT NULL DEFAULT '',        -- pasted review link OR derived from place_id
    business_name       TEXT        NOT NULL DEFAULT '',        -- shown on the landing page (defaults to workspace name)
    category            TEXT        NOT NULL DEFAULT '',        -- e.g. "salon" — feeds the AI prompt
    intercept_threshold INT         NOT NULL DEFAULT 4 CHECK (intercept_threshold BETWEEN 1 AND 5),
    enabled             BOOLEAN     NOT NULL DEFAULT false,     -- page live / QR active
    show_on_website     BOOLEAN     NOT NULL DEFAULT false,     -- D3 storefront toggle
    -- OAuth columns reserved for D1 phase 2 (nullable now, never read in MVP):
    oauth_token_enc     TEXT        NOT NULL DEFAULT '',        -- AES-256-GCM (reuse ENCRYPTION_KEY)
    oauth_refresh_enc   TEXT        NOT NULL DEFAULT '',
    scans               BIGINT      NOT NULL DEFAULT 0,         -- QR/page open counter (cheap metric)
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Every rating submission (both routes). Powers metrics AND private feedback inbox.
CREATE TABLE IF NOT EXISTS reputation_responses (
    id            UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id  UUID        NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    rating        INT         NOT NULL CHECK (rating BETWEEN 1 AND 5),
    route         TEXT        NOT NULL,                          -- google | feedback
    review_text   TEXT        NOT NULL DEFAULT '',               -- high-star text (for D3 website testimonials)
    feedback      TEXT        NOT NULL DEFAULT '',               -- low-star private message
    contact       TEXT        NOT NULL DEFAULT '',               -- optional phone/email left by customer
    approved      BOOLEAN     NOT NULL DEFAULT false,            -- owner-approved to show on website (D3)
    handled       BOOLEAN     NOT NULL DEFAULT false,            -- low-star feedback actioned by staff
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS reputation_responses_ws_idx
    ON reputation_responses (workspace_id, created_at DESC);
```

One `reputation_responses` table covers **both** the PRD's `reviews` and `feedback` tables (distinguished
by `route`) **and** the metrics — simpler than three tables and matches how we use `orders`/`events`.

## 5. Pluggable Google connection (`internal/reputation`)

Mirrors `payment.Provider` exactly so OAuth is a drop-in later:

```go
// Connection is the stored per-workspace config.
type Connection struct {
    Connector   string // "manual" | "google_oauth"
    PlaceID     string
    ReviewURL   string
}

// Connector turns a Connection into the customer-facing Google "write a review" deep link.
type Connector interface {
    Name() string
    // WriteReviewURL returns the deep link the customer is sent to (4–5★ route).
    WriteReviewURL(c Connection) (string, error)
}

// Manual: owner pastes a Place ID or a review link. Pasted link wins; else derive from place_id.
//   https://search.google.com/local/writereview?placeid={PLACE_ID}
// Future: GoogleOAuth fetches place_id via Business Profile API → same interface, no caller change.
func NewConnector(name string) Connector { /* default → Manual{} */ }
```

**Risk mitigation (PRD §9):** the deep-link format lives in **one constant** so a Google format change is a
one-line fix.

**Finding the Place ID (manual MVP):** the Settings page gives the owner two equally-valid inputs —
(a) paste your **Google review link** (from Google Business Profile → "Get more reviews", or a `g.page/.../review`
short link), or (b) paste your **Place ID** (with a "How do I find this?" helper linking to Google's Place
ID finder). Either yields a working deep link; no OAuth, no approval gate. OAuth (D1 phase 2) auto-fills
both and is coordinated with [INTEGRATIONS_PLAN.md](../../INTEGRATIONS_PLAN.md) (Google verification is a weeks-long
platform gate — kept off the MVP critical path).

## 6. Backend APIs

**Authed (`/api/reviews/*`, workspace-scoped via `requireWorkspace`):**

| Method | Path | Purpose |
|---|---|---|
| GET | `/api/reviews/config` | current config + the public landing URL + computed deep link |
| PUT | `/api/reviews/config` | save place_id/review_url/business_name/category/threshold/enabled/show_on_website |
| GET | `/api/reviews` | aggregate stats + paginated responses (feedback inbox + approvable testimonials) |
| PUT | `/api/reviews/{id}/approve` | toggle a high-star review's `approved` (for the website) |
| PUT | `/api/reviews/{id}/handled` | mark a low-star feedback actioned |

**Public (`/public/review/{id}`, own CORS, rate-limited — `{id}` = workspace id):**

| Method | Path | Purpose |
|---|---|---|
| GET | `/public/review/{id}` | landing data: business name, category, threshold, enabled (no secrets). Increments `scans`. |
| POST | `/public/review/{id}/suggest` | body `{rating}` → `{suggestions:[3 strings]}` via Gemini. Rate-limited hard (LLM cost). |
| POST | `/public/review/{id}/submit` | body `{rating, text?, feedback?, contact?}` → records a response; returns `{route, review_url?}` |

Guardrails reuse `internal/httpapi/ratelimit.go`: per-IP + per-workspace limiters; `suggest` gets a tighter
cap than `submit` (it costs tokens); input length caps; disabled workspaces 404. Server decides the
`route` from `rating` vs `intercept_threshold` (never trust the client).

## 7. AI suggestions (Gemini, token-aware — see [TOKENS.md](../../TOKENS.md))

`reputation.Suggest(ctx, provider, businessName, category, rating) → []string` builds a tiny prompt
("3 short, natural, first-person reviews for a {category} called {name}, {rating}-star tone; ≤220 chars
each; no emojis-overload; JSON array") and calls `provider.GenerateJSON`. **Only fires on the 4–5★ path,
rate-limited per IP.** ~250–400 tokens/call. We log usage to `bot_usage` like other LLM calls so it shows
in cost. Fallback: if the LLM fails, return 3 sensible static templates so the customer is never blocked.

**ToS guardrail (PRD §9):** suggestions are *drafts the customer edits and posts themselves* — Google never
auto-posted. Landing copy never offers incentives/discounts for reviews (against Google ToS).

## 8. QR generation (client-side, CRM)

Add `qrcode.react` to `web/package.json`. The `/reviews` page renders `<QRCodeCanvas value={landingURL} />`
where `landingURL = https://app.smartseller.in/review/{workspaceId}`, with a **Download PNG** button
(canvas → blob) and a **Copy link**. No backend QR endpoint, no `qrcode` server dep. (If we later want a
printable PDF card, that's a small follow-up.)

## 9. Frontend

- **Sidebar** (`web/components/Sidebar.tsx`): new top-level **Reviews** pillar (unlocked, D4) with a star
  icon. Sub-nav: **Overview** (QR + stats) · **Feedback** (private low-star inbox) · **Settings**
  (connect Google + toggles). Sits alongside Products / Orders / Website.
- **`/reviews` (Overview):** connection status, the QR (download/print/copy), the live landing link, and a
  metrics row (scans, responses, avg rating, Google-routed count, conversion %).
- **`/reviews/feedback`:** the private 1–3★ inbox (message + optional contact + handled toggle) + the
  high-star testimonials list with an **"approve → show on website"** toggle (D3).
- **`/reviews/settings`:** Google connect card (paste review link **or** Place ID, "how to find it"
  helper), business name/category, intercept threshold (default 4), **enabled** switch, **show_on_website**
  switch. Write-only style consistent with the Payments setup page.
- **`web/app/review/[id]/page.tsx`** (public, Chrome-bypassed like `/chat`): mobile-first. Branded header →
  5 tappable stars → branch:
  - **≥ threshold:** fetch 3 AI suggestions → customer picks/edits → **Copy to clipboard** (clear "text
    copied — just paste it" UX, PRD §9) → **"Open Google review"** button (deep link) → submit recorded.
  - **< threshold:** private feedback form (message + optional contact) → POST → "thanks" screen; never
    sent to Google; merchant notified in CRM.
- **Storefront (D3):** when `show_on_website` is on, the public site payload (`Config.PublicView`) includes
  `approved` high-star reviews; `SiteRenderer` shows a **Testimonials** section. 0 extra tokens (pure data).
- **Dashboard:** add a small **Reviews** stat to the existing totals row + a channel card (4 pillars → 5).

## 10. Flows (adapted from PRD §5)

**Owner (one-time):** Reviews → Settings → paste Google review link/Place ID → toggle **Enabled** →
Overview → download/print QR → place at counter/receipt/table. (OAuth one-click arrives in D1 phase 2.)

**Customer (every visit):** scan QR → branded page → tap stars → 4–5★: pick an AI line, copy, open Google,
paste & submit · 1–3★: private feedback → straight to the CRM, owner notified.

## 11. Security & guardrails

- Public routes: per-IP + per-workspace rate limits; `suggest` capped tighter (token cost); input length
  caps; disabled/unknown workspace → 404; `route` decided server-side from the stored threshold.
- No secrets in MVP (Place ID is public). OAuth tokens (phase 2) reuse **AES-256-GCM `ENCRYPTION_KEY`**,
  write-only over the API, never returned — exactly like `payment_accounts` / per-bot tokens.
- ToS: never incentivize reviews; never auto-post; low-star intercept is a private feedback channel, not
  review gating that hides from Google deceptively (we record the rating either way for honest metrics).
- Rotate the Gemini key before heavy public traffic (existing standing note).

## 12. Success metrics (PRD §10, on the Overview widget)

QR scans/week (`scans`) · responses · conversion (Google-routed ÷ scans) · avg star rating · private
feedback count (low-star intercept working). All derivable from `reputation_config.scans` +
`reputation_responses` — no extra tables.

## 13. Build order (sprints, adapted to our stack)

| Sprint | Deliverable | Mirrors |
|---|---|---|
| **R1** | Migration `0023` + `schemaSQL` mirror; `internal/reputation` (Connection, manual Connector, Store: config CRUD + response create/list/aggregate + atomic scan increment) | `payment_accounts` + `bot.ReviewStore` |
| **R2** | Authed `/api/reviews/*` (config GET/PUT, list, approve/handled); CRM **Settings** + **Overview** pages + `qrcode.react` QR | Payments setup page |
| **R3** | Public `/public/review/{id}` GET/submit + landing page `web/app/review/[id]` (stars + feedback form, no AI yet) | `/public/site` + `/chat/[botId]` |
| **R4** | `/suggest` (Gemini) + the 4–5★ AI-suggestion UX + clipboard + deep link; usage→`bot_usage` | generate loop / TOKENS.md |
| **R5** | D3 storefront testimonials toggle + `SiteRenderer` section; feedback inbox; dashboard widget; QA, edge cases, live-bot gate | storefront reviews |
| **(later)** | D1 phase 2: Google OAuth connector (coordinated with INTEGRATIONS_PLAN.md verification gate) | `payment` Razorpay swap |

Each sprint ships independently. Every schema change is additive/idempotent, mirrored in `schemaSQL`, and
gated on the live bot (`indian-blocks-print`) still answering after deploy.

## 14. Open questions

- **OQ-1** Landing-page slug: use the raw workspace UUID (`/review/{uuid}`) or add a short human slug?
  (UUID is simplest + safe; slug is prettier on a printed QR — but the QR hides the URL anyway → lean UUID.)
- **OQ-2** Capture the customer's contact on the high-star path too (for a thank-you), or only on low-star?
  (Lean: optional on both, never required.)
- **OQ-3** Should low-star feedback also raise an `events` row so it shows in the existing needs-reply
  count + (optionally) pings the owner on WhatsApp? (Lean: yes — reuse the `events`/notify path.)
- **OQ-4** Multi-location (one workspace, several Place IDs / QRs) — explicitly **out of scope** for MVP
  (PRD §6 agrees); single location per workspace now.

## 15. Definition of done

Go `build/vet/test` green · `web` `npm run build` green · migration `0023` applied to Supabase + verified +
mirrored in `schemaSQL` · live-bot gate passed · landing page works on a phone (scan→rate→route both ways)
· AI suggestions live-verified with token cost logged · docs updated (CLAUDE.md pillar count 4→5, HANDOFF
entry, GUIDE section).
