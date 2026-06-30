# One-Click Channel Integrations (OAuth) — SmartSeller

**Status**: 🟢 PARTIALLY SHIPPED. **P2 (WhatsApp Embedded Signup) is BUILT & LIVE** and Meta **App Review
was submitted 2026-06-28** (`whatsapp_business_messaging` + `whatsapp_business_management` + `public_profile`;
Business Verification approved) — see the `project_whatsapp_embedded_signup` memory + [HANDOFF.md](../../HANDOFF.md).
The in-app "Connect with WhatsApp" popup, code→token exchange, subscribe_apps, register, and encrypted
storage (incl. waba_id) are done; it stores on the bot row (the `connections` table in §2 is deferred).
**P3 Instagram v1 is BUILT** (2026-07-01, DEV-002): DM auto-reply + comment-to-DM on the unified spine
(`internal/instagram`, migration 0015); **pending its own Instagram App Review + Render IG env** — detail
in [HANDOFF.md](../../HANDOFF.md) (2026-07-01). P4+ (Google) remains plan-first.
**Author**: Cross-functional team (PM · Architect · Backend · DB · Frontend · Security · AI/Token · Docs)
**Date**: 2026-06-13
**Prerequisite reading**: [CLAUDE.md](../../CLAUDE.md) · [HANDOFF.md](../../HANDOFF.md) · [DESIGN.md](../reference/DESIGN.md) ·
[BUSINESS_IDEA.md](../reference/BUSINESS_IDEA.md) · [TEAM.md](../reference/TEAM.md) · [RESTRUCTURE_PLAN.md](RESTRUCTURE_PLAN.md)

---

## 0. The goal (in one line)

The seller signs in once and **clicks "Connect"** for WhatsApp, Instagram, Facebook, and Google — no
Meta dashboard work, no token pasting, no Phone-Number-ID hunting, no Developer console. Every channel
self-onboards via OAuth. Our product's whole promise — *"make the seller's life easy"* — lives or dies
on this onboarding being effortless.

Today connecting WhatsApp means the user **manually pastes a Phone Number ID + an access token** in
Settings ([GUIDE.md](../reference/GUIDE.md) §6). That is the exact friction we are removing.

## 0.1 The most important finding (read this first)

**The OAuth code is the easy 20%. The platform approvals are the hard 80% and they are the timeline.**

Every integration below is gated by reviews we do **not** control and that take **weeks**, run in
**parallel**, and **must be started before we write feature code**. The engineering (OAuth flow, token
storage, webhooks) is well-understood and reuses patterns we already have. What will actually decide our
launch date:

| Gate | For | Owner | Realistic time | Can we start now? |
|---|---|---|---|---|
| **Meta Business Verification** (company) | WhatsApp + IG + FB | one-time | days → weeks | ✅ **start immediately** |
| **Meta App Review** — WhatsApp perms (Tech Provider) | WhatsApp Embedded Signup | one-time | ~2–5 biz days after verification | after verification |
| **Meta App Review** — IG messaging/comments (Advanced Access) | Instagram automation | one-time | ~10 days, **iterative, strict in 2025-26** | after verification |
| **Google OAuth verification** (sensitive scopes, publish to Production) | Ads + Analytics | one-time | ~up to 10 days | ✅ **start immediately** |
| **Google Ads developer token → Standard Access** | Ads management | one-time | **weeks** (backlogged as of Feb 2026) | ✅ **start immediately** |

> **PM call:** treat §1 (approvals) as a project that runs from day one, **in parallel** with the
> engineering in §3–§8. If we build the code first and start approvals later, we ship nothing for weeks.

---

## 1. Platform prerequisites — start these on day one (the critical path)

These are **company/compliance** tasks, mostly one-time, not code. They block everything.

### 1.1 Meta (covers WhatsApp + Instagram + Facebook)
- **Register as a Meta *Tech Provider*** (a setting on our Meta app). We do **NOT** need to be a
  BSP / Solution Partner — Tech Provider is the correct, lighter path for self-serve SaaS, and crucially
  **the customer pays Meta directly** for messaging (we hold no credit line; we bill only for our SaaS).
- **Meta Business Verification** of our company (gov-registry-matching docs). Slowest item; start first.
  A rejected app must **wait 30 days** to retry — get the details right.
- Enable **2FA** on the Meta Business account; set Privacy Policy URL; app category = Messaging; app in
  **Live** mode (sandbox cannot onboard real businesses).
- **App Review + Advanced Access** for the permission sets:
  - WhatsApp: `whatsapp_business_management`, `whatsapp_business_messaging`, `business_management`
  - Instagram: `instagram_business_basic`, `instagram_business_manage_messages`,
    `instagram_business_manage_comments`
  - (Optional, FB Page) `pages_messaging`, `pages_manage_metadata`, `pages_read_engagement`
  - Review needs **screen recordings** of each capability + ≥1 live API call. Multi-tenant SaaS =
    Advanced Access = App Review is **mandatory** (serving "many businesses," not just our own).
- Build a **Facebook Login for Business configuration** (a `config_id`) with the *WhatsApp Embedded
  Signup* variation for WhatsApp, and the IG/FB permission sets for the others.
- ⚠️ **Gotcha:** if Advanced Access isn't requested, the permissions silently don't appear for customers
  and the signup popup "breaks." This is the #1 reported failure.

### 1.2 Google (covers Ads + Analytics)
- **Cloud project** + enable: Google Ads API, Analytics Data API, Analytics Admin API.
- **OAuth consent screen** with accurate branding + a privacy policy **on the same domain as the home
  page** (both public). We have `smartseller.in` — fine.
- **Publish the OAuth app to Production + pass sensitive-scope verification** (brand verification + scope
  justification + an unlisted YouTube demo video). Our scopes (`adwords`, `analytics.readonly`,
  `analytics.edit`) are **sensitive, NOT restricted** → **no CASA paid security audit, no annual
  reassessment** (a big cost/time saving). ~up to 10 days.
  - ⚠️ **The 7-day trap:** while the app is in *Testing* mode, Google **revokes refresh tokens after 7
    days**. A "connect once" flow is impossible until we publish to Production. This alone forces
    verification early.
- **Google Ads developer token** via a **Manager account (MCC)** → climb Test → (Explorer) → Basic →
  **Standard Access** (needs a demo + "Required Minimum Functionality"). Standard is the real target for
  managing many clients and is **the longest pole** — currently backlogged. Start the application now.
  - New **Explorer Access** tier (Oct 2025) gives limited production access (2,880 ops/day, no account
    creation) often without a full application — good enough for a **pilot**, not for scale.

**Sequencing:** kick off Meta Business Verification, Google OAuth verification, and the Google Ads
developer-token application **on day one, in parallel.** They are slow and independent.

---

## 2. Architecture — one foundation for every provider

All five integrations share the same shape, so we build the plumbing **once** and add providers as thin
adapters (mirrors our existing `llm.Provider` / `payment.Provider` pattern).

### 2.1 New `connections` table (per workspace, per provider)
Credentials belong to the **workspace** (the tenant boundary), not to a bot. One Meta login can grant
WABA + IG + Page together; Google Ads is workspace-level. Reusing the per-bot `bots.access_token` column
does not scale to 5 providers with refresh tokens, scopes, expiry, and multiple external IDs.

`migrations/0015_connections.sql` (additive, idempotent, mirrored in `schemaSQL` — and we fix the
existing `schemaSQL` drift while here, per RESTRUCTURE_PLAN D-B2). Shape:

```
connections(
  id, workspace_id FK, provider, status,            -- provider: meta_whatsapp|meta_instagram|meta_facebook|google_ads|google_analytics
  external_account_id,                              -- canonical id (WABA / IG user / FB page / Google customer)
  waba_id, phone_number_id, ig_account_id, fb_page_id, google_customer_id,  -- indexed hot-path IDs
  display_name,                                     -- human label for the CRM ("@myshop", "+91…")
  access_token_enc, refresh_token_enc,              -- AES-256-GCM, write-only, never returned
  scopes[], token_type, expires_at, last_refreshed_at, last_error,
  meta jsonb,                                       -- provider-specific long tail (no future migrations)
  created_at, updated_at
)
-- unique (workspace_id, provider, external_account_id); indexes on phone_number_id, expiry scan.
```
`expires_at NULL` = a non-expiring Meta system-user token; a set value = a refreshable Google token.

### 2.2 Encryption — reuse what we have
Extract the existing AES-256-GCM logic (`internal/bot/crypto.go`, `ENCRYPTION_KEY`) into a shared
`internal/crypto` package (already planned in RESTRUCTURE_PLAN R1) so every provider uses **one** scheme.
`bot`'s existing helpers become thin wrappers — same key, same format → **existing `bots.access_token`
ciphertext still decrypts, live bot untouched.** Leave room for a `key_version` column later (rotation).

### 2.3 OAuth callback flow (redirect URI → **Go backend**, never Next.js)
The code→token exchange needs the client secret, so it must be back-channel.

```
1. /api/connections/{provider}/start   (authed: Supabase JWT → requireWorkspace)
     → backend mints a signed, short-TTL state = {workspace_id, provider, nonce, exp}  (CSRF defense)
     → returns the provider authorize URL (client_id, exact redirect_uri, scope, state, PKCE where supported)
2. user consents on Meta/Google
3. GET /oauth/{provider}/callback?code&state   (PUBLIC — no Bearer on a browser redirect)
     → verify state signature + exp (this is the ONLY thing tying the callback to the authed workspace)
     → exchange code for tokens (+ client secret / PKCE) over the back-channel
     → fetch account metadata (WABA id, phone numbers, IG/Page ids, Google customer id)
     → encrypt tokens, upsert a connections row
4. 302 → app.smartseller.in/settings/connections?connected={provider}
     → frontend re-fetches GET /api/connections (status only, NEVER tokens)
```
Register **exact** redirect URIs per provider (e.g. `https://wabot-2v0w.onrender.com/oauth/{provider}/callback`).
The signed `state` is the security pivot because the callback is unauthenticated.

### 2.4 Provider interface (new `internal/integrations` package)
```go
type Provider interface {
    ID() ProviderID
    AuthorizeURL(state, codeChallenge string) string
    Exchange(ctx, code, codeVerifier string) (TokenSet, error)
    FetchAccounts(ctx, ts TokenSet) ([]AccountInfo, error)
    Refresh(ctx, refreshToken string) (TokenSet, error)   // ErrNotRefreshable for non-expiring tokens
}
func New(id ProviderID, cfg ProviderConfig) (Provider, error)  // unknown id → error (fail loud)
```
Per-provider client id/secret live in `internal/config` (`*_CLIENT_ID`/`*_CLIENT_SECRET`,
`OAUTH_REDIRECT_BASE`), **optional** so a missing config just greys out that "Connect" button.

### 2.5 Token refresh / expiry (two tiers)
- **Lazy-on-use:** `Manager.TokenFor(ctx, workspaceID, provider)` refreshes inline if within a skew
  window before `expires_at`; re-encrypts; correct even with no scheduler.
- **Proactive background refresher:** goroutine (later a River job) scans the expiry index, refreshes
  rows expiring within ~24h, marks `status=error`/`last_error` on failure → CRM shows a "Reconnect"
  prompt. **Meta system-user tokens** are non-expiring (skipped). **Google** refresh tokens die if unused
  6 months (or after 7 days in Testing — see §1.2).

### 2.6 Back-compat (never break the live WhatsApp bot)
1. **Coexist:** `Processor.botToken` prefers a `connections` row (workspace + `meta_whatsapp`, matched on
   `phone_number_id`), then falls back to `bots.access_token`, then the global env token. `SendAs` /
   `UploadMediaFromURL` unchanged (their `token==""` fallback is preserved).
2. **Backfill:** one-time job re-inserts each bot's `bots.access_token` as a `connections` row.
3. **Retire:** after the live-bot gate (`indian-blocks-print` answers + lists catalogue), stop reading
   `bots.access_token`. Leave the column (dropping it is a one-way door).

---

## 3. WhatsApp — Embedded Signup (replaces manual token paste)

**Value:** the single biggest onboarding win — the user clicks "Connect WhatsApp," a Meta popup handles
business + number + OTP + 2-step PIN, and they're live. No IDs, no tokens.

**End-user experience:** click → Meta popup (Facebook Login for Business) → pick/create business + WABA →
enter display name/category + phone number → **SMS/voice OTP** → set 6-digit PIN → done (minutes).

**What we build:**
- Frontend: load FB SDK; `FB.login` with our `config_id`, `response_type:'code'`,
  `override_default_response_type:true`, `extras.setup`. Listen for the `window` `message` event
  `WA_EMBEDDED_SIGNUP` → capture `waba_id` + `phone_number_id`; the `FB.login` callback gives the `code`.
- Backend: exchange `code` → **Business Integration System User token** (per-tenant, scoped to their
  WABA, **non-expiring** under the right config); `POST /<waba_id>/subscribed_apps` (attach our webhook);
  `POST /<phone_number_id>/register` with the PIN. ⚠️ **Register within 14 days** or the flow expires.
- Store as a `connections` row (`provider=meta_whatsapp`, `expires_at NULL`). Webhook routing per WABA.

**Billing reality (Tech Provider model):** during signup the business adds **its own** payment method;
**Meta bills the customer directly** at published rates (per-message pricing since July 2025 — service
messages free, templates priced by category + country). We charge only for SmartSeller. No credit line.

**Phone numbers:** use a number the business owns (verified by OTP; must not be live on the consumer
WhatsApp app). Migrating an existing API number is supported. Embedded Signup does not hand out new PSTN
numbers.

**Reuses:** our entire existing WhatsApp send/receive engine, webhook, dedup, processor — only the
*onboarding + token source* changes.

---

## 4. Instagram — connect + automation (the Instagram pillar, Phase H) — ✅ v1 BUILT (2026-07-01)

> **Status:** v1 BUILT & code-complete (Connect + DM auto-reply + comment-to-DM); pending Instagram App
> Review + Render env. See [HANDOFF.md](../../HANDOFF.md) (2026-07-01) for the go-live gate + fast-follows.
> The design below is the spec it was built to.

**Use the "Instagram API with Instagram Login" path** (newer), **not** Facebook Login. Reason: Indian
SMBs have Instagram but often **no Facebook Page**; Instagram Login lets a business/creator log in
directly with Instagram credentials, **no Page required** — removing a major onboarding blocker. (Use the
FB-Login path only later if we need richer insights, product tagging, or FB Page DM automation.)

**Account requirement:** the merchant's IG must be a **Professional account** (Business or Creator).

**OAuth flow:** redirect to `instagram.com/oauth/authorize` (scopes
`instagram_business_basic,instagram_business_manage_messages,instagram_business_manage_comments`, `state`)
→ code → short-lived token (server-side, app secret) → exchange to **60-day long-lived token** → **refresh
before day 60** (token must be ≥24h old; miss the window = user must re-authorize). Store per workspace.

**Automation we can build:**
- **Auto-reply to DMs** — customer-initiated only (no cold DMs); **24h window** to reply freely, reset by
  each inbound message; **Human Agent tag → 7 days** for a *human* (bots prohibited from using it).
- **Comment-to-DM funnels** — webhook on a new comment → **one** private reply via the message API using
  `comment_id` as recipient (within 7 days of the comment; one per comment; follow-ups need a user reply
  → 24h window). This is the headline "comment PRICE → auto-DM" feature.
- **Webhooks:** `messages`, `comments`, `mentions` (verify-token + signature, mirroring our WhatsApp
  webhook).
- **Rate/anti-spam:** plan ~100 msg/sec technical, but a practical **~200 automated DMs/hour/account**
  ceiling; always offer an easy path to a human.

**⚠️ Reality check — IG→WhatsApp handoff is OUR feature, not Meta's.** There is **no native API** that
forwards an IG/Messenger DM into WhatsApp. The three channels are separate. We implement the funnel as
internal CRM routing: reply on IG with a `wa.me/<number>` CTA, and/or surface the IG conversation in the
same **unified inbox** beside WhatsApp. Do **not** promise automatic cross-channel message bridging.

**Reuses:** the AI reply engine (`Processor.Reply` is channel-agnostic), `messages.channel` tagging
(already exists for `web`), the unified-inbox UI direction.

---

## 5. Facebook Page DMs (optional, defer)

Messenger Platform / Send API (`pages_messaging`, `pages_manage_metadata`, `pages_read_engagement`,
Page access token). Same 24h / 7-day rules. Requires the **Facebook Login** path (so the merchant must
have a Page) — counter to our IG-first audience. **Defer** unless merchants demand it. Note a 2026
deprecation of several message tags (effective Apr 27, 2026).

---

## 6. Google Analytics (GA4) — connect + reporting

**Lower barrier than Ads — ship this first on the Google side.** OAuth with `analytics.readonly`
(sensitive scope, no CASA). User signs in → grants access → we list their GA4 properties (Admin API
`properties.list`) and pull reports (Data API `runReport` / `runRealtimeReport`). Surface traffic /
conversions in the Marketing dashboard. Per-tenant refresh token (encrypted), refreshed lazily.

(Service-account model is an alternative but adds a manual "add this email as Viewer in GA4" step —
worse UX; prefer OAuth for self-serve.)

---

## 7. Google Ads — management/reporting (gated, last)

OAuth `adwords` scope + **developer token** (from our MCC) + client account specified via
`login-customer-id` (our MCC) + `customer-id`. Best practice: **link client accounts under our MCC**.
**Blocked on Standard Access** (the longest, backlogged approval). Plan: pilot on **Explorer/Basic**,
ship full management only after **Standard**. Realistically the **last** integration to go live.

---

## 8. Frontend — the "Connections" experience

- A single **Settings → Connections** (or per-pillar) screen: a card per channel with state
  (Not connected / Connected as `@handle` / Needs reconnect / Pending review) and one **Connect** button
  that hits `/api/connections/{provider}/start`.
- WhatsApp card launches the Embedded Signup popup; IG/Google cards do a full-page OAuth redirect.
- Replace the manual "Phone Number ID + token" card in WhatsApp Settings with the one-click flow (keep
  manual entry as a hidden fallback during transition).
- `GET /api/connections` returns **status only** — never tokens (same write-only idiom as today).
- Production-grade UI per [feedback_ui_quality] (no chip-grid placeholders); centralise provider
  metadata (names, scopes, icons) in one config module (TEAM.md R1).

---

## 9. Recommended sequencing

```
Day 0  (parallel, no code):  Meta Business Verification · Google OAuth verification (publish to Prod)
                             · Google Ads developer-token application (MCC). These gate everything.

P1  Foundation (behaviour-preserving): internal/crypto extract · connections table (0015, fix schemaSQL
    drift) · provider interface · OAuth start/callback infra + signed state · GET /api/connections ·
    Connections UI shell. Live-bot gate.

P2  WhatsApp Embedded Signup: config_id + FB SDK launch + code exchange + subscribe + register; wire
    botToken to prefer connections; backfill existing token. ← biggest onboarding win, reuses send engine.

P3  Instagram (Phase H): Instagram-Login OAuth + 60-day refresh; IG webhook; DM auto-reply (24h-aware) +
    comment-to-DM; unified inbox + wa.me handoff CTA.

P4  Google Analytics (GA4): OAuth + property list + runReport → Marketing dashboard.

P5  Google Ads: after Standard Access — MCC linking + reporting/management.

P6  (optional) Facebook Page DMs.
```

This slots cleanly behind the RESTRUCTURE_PLAN foundation (it *depends on* the `internal/crypto` extract
and the schema-source-of-truth fix) and ahead of/within the existing **Phase H (Instagram)** and
Marketing pillars in the roadmap. Each phase ships independently, green builds, live-bot + storefront
gates per TEAM.md.

---

## 10. Risks & realities

| Risk | Mitigation |
|---|---|
| **Approvals are the timeline, not the code** | Start all three reviews day 0, in parallel; build foundation while waiting |
| Meta app rejected → 30-day lockout | Get business details exact; rehearse App Review screencasts; one careful submission |
| IG App Review strict/iterative in 2025-26 | Budget weeks + ≥1 rejection round; test on our own IG pro account under Standard Access meanwhile |
| Google Ads Standard Access backlogged | Pilot on Explorer/Basic; ship GA4 first; gate Ads management explicitly |
| Google 7-day refresh-token expiry (Testing) | Publish to Production + verify before relying on "connect once" |
| Token leakage | Encrypted at rest (AES-256-GCM), write-only API, never logged, callback on back-channel |
| Promising a native IG→WhatsApp bridge | It doesn't exist — build it as CRM routing/CTA; set expectations |
| Meta token expiry surprises | Prefer non-expiring system-user tokens (WhatsApp); proactive refresher + "Reconnect" UI |
| Breaking the live bot | `bots.access_token` path preserved; crypto refactor is delegating/identical; live-bot gate each phase |

---

## 11. Open decisions for sign-off

| # | Decision | Options | Lean |
|---|---|---|---|
| D-I1 | Meta program | (a) Tech Provider. (b) BSP/Solution Partner. | **(a) Tech Provider** (customer pays Meta; lighter) |
| D-I2 | Instagram path | (a) Instagram Login (no FB Page). (b) Facebook Login. | **(a) Instagram Login** |
| D-I3 | Credential model | (a) new `connections` table. (b) extend per-bot column. | **(a) connections table** |
| D-I4 | OAuth callback host | (a) Go backend. (b) Next.js. | **(a) Go backend** (client secret on back-channel) |
| D-I5 | Google order | (a) GA4 first, Ads after Standard. (b) both together. | **(a) GA4 first** |
| D-I6 | FB Page DMs | (a) defer. (b) build with IG. | **(a) defer** |
| D-I7 | Start approvals now? | (a) yes, day 0, parallel. (b) after foundation code. | **(a) yes, now** |
| D-I8 | Sequencing vs RESTRUCTURE_PLAN | (a) do crypto-extract + schema-fix as the shared P1. (b) duplicate locally. | **(a) fold into restructure foundation** |

---

## 12. What we must BUILD vs what the PLATFORMS require of us

**We build (engineering, weeks):** the `connections` foundation (table, crypto extract, provider
interface, signed-state OAuth start/callback, refresh manager); WhatsApp Embedded Signup launch +
exchange + subscribe + register; IG OAuth + webhook + automation engine + unified inbox + wa.me handoff;
GA4 + Ads API clients; the Connections UI. Most of it reuses existing patterns (encryption, webhook,
channel-agnostic processor, provider-interface precedent).

**Platforms require of us (compliance, mostly one-time, the real clock):** Meta Tech-Provider
registration + Business Verification + App Review (WhatsApp & IG permissions, with demo recordings) + Live
mode; Google Cloud project + APIs enabled + OAuth consent screen + **publish to Production + sensitive-
scope verification** + **Ads developer token → Standard Access** (the longest pole). Plus public privacy
policy, brand verification, and ongoing policy compliance (messaging windows, anti-spam, human-handoff).

---

*Once signed off, P1 (foundation) can begin immediately alongside the day-0 approval applications. Every
phase is small, reviewable, green-building, and gated by the live-bot + storefront smoke tests — the live
site is never at risk (RESTRUCTURE_PLAN Principle #1).*

> **Execution status:** PLAN ONLY — no code written yet. We proceed to P1 code **after sign-off** of the
> §11 decisions. Meanwhile the §13 checklist (console/approval work) can start **today, in parallel** —
> it is the critical path and needs no code from us.

---

## 13. YOUR checklist — the console & approval work (only you can do this)

This is the human/account work that unblocks everything. **None of it is code.** Start the ⏱️-flagged
items **today, in parallel** — they are slow, externally reviewed, and gate the whole integration. At the
end of each platform you'll have a few **secrets to hand to the dev** (they go in env vars; never in git).

### A. Meta — one app covers WhatsApp + Instagram + Facebook
- [ ] Create / confirm a **Meta Business Portfolio** at business.facebook.com (your company).
- [ ] ⏱️ **Submit Meta Business Verification** (gov-registry-matching docs). *Slowest item — do first; a
      rejected app waits 30 days to retry.*
- [ ] Enable **2-factor auth** on the business account.
- [ ] Create a **Meta app** (developers.facebook.com → type **Business**). Set app icon, **Privacy
      Policy URL** (`smartseller.in/privacy`), Terms URL, category = Messaging.
- [ ] Add products to the app: **WhatsApp**, **Instagram**, (optional **Messenger** for FB Pages).
- [ ] **Register the app as a Tech Provider** (app settings). *Do NOT apply for BSP/Solution Partner.*
- [ ] Create a **Facebook Login for Business configuration** with the **WhatsApp Embedded Signup**
      variation → note the **`config_id`**. Add a second config (or permissions) for Instagram.
- [ ] In **Facebook Login settings**: add our **OAuth redirect URIs** + **allowed domains** (HTTPS only —
      the exact URLs the dev will give you, e.g. `https://wabot-2v0w.onrender.com/oauth/...`).
- [ ] ⏱️ **Request Advanced Access + App Review** for the permissions (record the demo screencasts):
      - WhatsApp: `whatsapp_business_management`, `whatsapp_business_messaging`, `business_management`
      - Instagram: `instagram_business_basic`, `instagram_business_manage_messages`,
        `instagram_business_manage_comments`
- [ ] Switch the app to **Live** mode.
- [ ] **Hand to dev:** `META_APP_ID`, `META_APP_SECRET`, `META_CONFIG_ID` (+ IG config id if separate).

### B. Google — one Cloud project covers Ads + Analytics
- [ ] Create a **Google Cloud project**.
- [ ] **Enable APIs:** Google Ads API, Analytics Data API, Analytics Admin API.
- [ ] Configure the **OAuth consent screen** (External): app name, support email, logo, home page
      `smartseller.in`, **Privacy Policy URL on the same domain**, and the scopes
      (`adwords`, `analytics.readonly`).
- [ ] Create **OAuth client credentials** (type **Web application**) → note **Client ID + Client Secret**;
      add the dev's **redirect URIs**.
- [ ] ⏱️ **Publish the app to Production + submit sensitive-scope verification** (brand verification + an
      unlisted demo video). *Do early — in "Testing" mode Google kills refresh tokens after 7 days, so
      "connect once" is impossible until verified. No paid CASA audit needed for our scopes.*
- [ ] ⏱️ Create a **Google Ads Manager account (MCC)** and **apply for a developer token** in the API
      Center → climb Basic → **Standard Access** (needs a demo + minimum-functionality review). *Longest
      pole, currently backlogged — start now; Ads ships last.*
- [ ] **Hand to dev:** `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`, `GOOGLE_ADS_DEVELOPER_TOKEN`,
      `GOOGLE_ADS_MCC_ID`.

### C. Shared / supporting (you + dev)
- [ ] Publish a **Privacy Policy** page on `smartseller.in` that describes the data we access per
      integration (required by both Meta App Review and Google verification).
- [ ] Provide reviewers a **working demo login** to the CRM (a test workspace) when submitting reviews.
- [ ] Decide & state in onboarding copy: **the customer pays Meta directly** for WhatsApp messaging
      (Tech Provider model) — we bill only for SmartSeller.
- [ ] Sign off the **§11 decisions (D-I1…D-I8)** so the dev can start the P1 foundation code.

### What the dev needs from you to start each phase
| Phase | Blocked until you provide |
|---|---|
| P1 foundation | nothing — only §11 sign-off (can build immediately) |
| P2 WhatsApp Embedded Signup | `META_APP_ID` + `META_APP_SECRET` + `META_CONFIG_ID` (app can be in dev mode to test with your own number; **Live + App Review** to onboard real customers) |
| P3 Instagram | same Meta app + IG **Advanced Access** approved |
| P4 Google Analytics | `GOOGLE_CLIENT_ID` + `GOOGLE_CLIENT_SECRET` + app published/verified |
| P5 Google Ads | + `GOOGLE_ADS_DEVELOPER_TOKEN` + MCC + **Standard Access** |

---

## 14. The foolproof master plan — exactly what to do, in what order

Two tracks run **in parallel from day 0**: **Track A = approvals (you, console)** and **Track B =
engineering (dev, code)**. They only meet at the moments marked 🔗. The rule that makes this *foolproof*:
**every code phase is behaviour-preserving, gated-on-config (inert until its secrets exist), additive in
the DB, and verified by the live-bot + storefront gates before the next phase starts.** Nothing can break
the live site because nothing live changes until a phase is explicitly switched on.

### 14.1 The five guarantees (why this can't blow up)
1. **Gated-on-config:** an integration's "Connect" button only appears when its `*_CLIENT_ID`/`config_id`
   is set. No creds → feature is invisible → zero risk to live users.
2. **Live path untouched in P1:** the foundation adds a *new* `connections` table + routes; the existing
   WhatsApp send path (`bots.access_token` → `SendAs` → global fallback) is not modified until P2, and
   even then only as a *prefer-new-else-old* lookup with the live-bot gate.
3. **Additive, idempotent migrations** (one new table, `if not exists`), mirrored in `schemaSQL`.
4. **Each phase ships independently** and is reversible (feature-flag / unset the env var).
5. **Acceptance gate per phase:** `go build/vet/test` + `npm run build` green **and** the live bot
   (`indian-blocks-print`) still answers + lists its catalogue **and** a storefront still renders + takes
   a test order. If any gate fails, the phase doesn't merge.

### 14.2 Track A — approvals (you, starting today; see §13 for the click-by-click)
```
A1 ⏱️ Meta Business Verification ............ START FIRST (days–weeks; rejection = 30-day wait)
A2    Meta app + Tech Provider + config_id ... can do while A1 pending (app works in dev mode)
A3 ⏱️ Meta App Review — WhatsApp perms ....... after A1 (~2–5 biz days)         🔗 unblocks P2 go-live
A4 ⏱️ Meta App Review — Instagram perms ...... after A1 (~10 days, iterative)    🔗 unblocks P3 go-live
A5 ⏱️ Google Cloud + consent + Production verify (sensitive scopes) (~1–2 wks)  🔗 unblocks P4 go-live
A6 ⏱️ Google Ads MCC + developer token → Standard Access (weeks, backlogged)    🔗 unblocks P5 go-live
```

### 14.3 Track B — engineering (dev, after §11 sign-off)
```
P1  Foundation .............. NO approval needed; start immediately after sign-off.
      internal/crypto extract · connections table (0015 + schemaSQL drift fix) · provider interface
      · signed-state OAuth start/callback routes · GET /api/connections · Connections UI shell.
      Gate: builds green; live bot unchanged (it doesn't read connections yet).
P2  WhatsApp Embedded Signup . needs A2 creds to TEST (dev mode), A1+A3 to ONBOARD REAL users.
      FB SDK launch + code exchange + subscribe + register + write connection row; wire botToken to
      prefer connections (live-bot gate). Replaces manual token paste.
P3  Instagram ............... needs A4 approved. IG-Login OAuth + 60-day refresh + webhook + DM
      auto-reply (24h-aware) + comment-to-DM + unified inbox + wa.me handoff CTA.
P4  Google Analytics (GA4) .. needs A5. OAuth + property list + runReport → Marketing dashboard.
P5  Google Ads ............. needs A6. MCC linking + reporting/management (ships last).
P6  (optional) FB Page DMs .. only if merchants ask.
```

### 14.4 How the two tracks meet (the only coordination points)
- 🔗 **After A2:** you hand the dev `META_APP_ID/SECRET/CONFIG_ID` → dev finishes & tests P2 in dev mode.
- 🔗 **After A1+A3 go Live:** flip P2 on for real customers (self-serve WhatsApp).
- 🔗 **After A4:** flip P3 on.  🔗 **After A5:** flip P4 on.  🔗 **After A6:** flip P5 on.

### 14.5 Indicative timeline (estimates — approvals are external and variable)
```
Week 0      : A1 + A2 + A5-start + A6-start submitted (you).  §11 sign-off → P1 begins (dev).
Week 1–2    : P1 ships. A2 done → dev builds P2 in dev mode. A1 verification clears (varies).
Week 2–4    : A3 clears → P2 self-serve WhatsApp LIVE. A4 + A5 in review. P4 (GA4) built, waits on A5.
Week 4–6    : A4 clears → P3 Instagram LIVE. A5 clears → P4 GA4 LIVE.
Week 6+     : A6 (Ads Standard) clears (often later) → P5 Ads LIVE.
```
> The engineering is ~1 week per phase; **the calendar is set by approvals**, which is why §13 starts now.

### 14.6 Definition of done (the whole programme)
- [ ] All §11 decisions signed off + recorded as ADRs.
- [ ] P1 foundation merged; live bot + storefront gates green.
- [ ] Each provider self-onboards in clicks; tokens encrypted, write-only, never logged.
- [ ] `GET /api/connections` shows live status; "Reconnect" surfaces on expiry/error.
- [ ] Manual WhatsApp token paste retired (kept as hidden fallback) once P2 is live.
- [ ] Docs updated (CLAUDE/HANDOFF point here); §13 checklist fully ticked.

---

## 15. Go-live NOW — onboard real sellers this week (no approvals required)

**You do not have to wait weeks to get paying users.** Everything below is **already built and live** on
`smartseller.in`. The only piece that needs approvals is *self-serve* WhatsApp connect — and we bridge
that with a **concierge** step for the first cohort. This is exactly BUSINESS_IDEA.md's GTM Phase 1
("get 5 beta users, go deep, build case studies").

### 15.1 What a seller can use TODAY (zero new code)
- ✅ **Sign up** (self-serve) → isolated workspace.
- ✅ **AI website + storefront** on `<slug>.smartseller.in` — cart, checkout, SEO, OG share card.
- ✅ **Shared product catalogue** — add once, powers website + WhatsApp.
- ✅ **WhatsApp AI bot** — generate from their URL; full order/booking/price-list flow.
- ✅ **Web chat widget + shareable link** — an AI bot they can put anywhere, no WhatsApp needed.
- ✅ **CRM** — conversations, orders/enquiries inbox, staff reply, stats.
- ⚠️ **Payments are sandbox** (DummyProvider) — for real online payment you need Razorpay (G2). Until
  then, sell via **WhatsApp + UPI/COD** (the order is captured; payment is offline) — totally viable for
  Indian SMBs.
- ⚠️ **WhatsApp connect is manual today** (paste Phone Number ID + token) → handle via concierge (below).

### 15.2 The interim onboarding flow (operator-assisted "concierge")
For the first ~10–50 sellers, **you** do the 10-minute WhatsApp setup so the seller does nothing technical:
1. Seller signs up + you (or they) generate the bot from their website/Instagram link.
2. They review the AI-drafted prompt + products + build their storefront (self-serve, easy).
3. **You connect their WhatsApp** in one of two ways:
   - **(a) Their own number, your hands:** in your Meta Business Manager, add their WhatsApp number to a
     WABA, generate the access token + Phone Number ID, paste them into their bot's Settings (encrypted,
     write-only). Works **today**, even before Embedded Signup. *(Test numbers can message ~5 recipients;
     a verified number messages everyone — so for real launch the seller's number should be on a verified
     WABA.)*
   - **(b) Demo-first:** let them trial the bot on your **test number** / the **web chat link** to feel
     the value before committing to WhatsApp.
4. Set the Meta webhook once (already pointed at our Render URL) → their bot is live.
5. They manage everything else self-serve in the CRM.

> This is the classic "do things that don't scale" concierge MVP. It gets revenue + case studies now and
> costs you ~10 min/seller — which Embedded Signup (P2) later automates to **zero**.

### 15.3 One small, safe code sweetener (optional, when we resume — NOT an approval)
A **guided WhatsApp setup wizard** in Settings (numbered steps + screenshots of where to find the Phone
Number ID + token in Meta) to make even the manual path self-serve for semi-technical sellers. Small,
low-risk, behaviour-preserving frontend work — a good first thing to build alongside P1 if you want a
self-serve interim before Embedded Signup lands. *(Flagged as optional; still "plan only" for now.)*

### 15.4 The pilot plan (recommended)
- **Target:** 5–20 beta sellers (salons/boutiques — the primary segment), 60 days free or discounted.
- **Channel mix per seller:** website + storefront + WhatsApp (concierge) + web chat. Defer IG/Ads.
- **Goal:** 3 case studies with real numbers (bookings/orders gained, hours saved) → fuel for GTM.
- **Instrument:** watch conversations, orders, needs-reply, tokens/cost in the CRM dashboard.

### 15.5 The upgrade path (no rework, no disruption)
When P2 (Embedded Signup) ships, concierge-onboarded sellers migrate seamlessly: the one-time backfill
job (§2.6) copies each bot's existing `bots.access_token` into a `connections` row, and future sellers
self-connect in clicks. **No seller is stranded and nothing is thrown away** — the concierge work is the
same data the automated flow produces.

### 15.6 Go-live-now checklist (this week)
- [ ] Confirm the live product surface works end-to-end for a fresh signup (signup → website → storefront
      → web chat → order in CRM). *(QA pass on prod — no code.)*
- [ ] Prepare a **concierge runbook** for connecting a seller's WhatsApp (the §15.2a steps, screenshotted).
- [ ] Decide interim payment posture: **WhatsApp + UPI/COD now**, Razorpay (G2) as a fast-follow.
- [ ] Line up **5–20 pilot sellers**; offer 60 days free.
- [ ] (Parallel) start the §13 approval checklist so self-serve WhatsApp replaces concierge in a few weeks.
- [ ] (Optional, when code resumes) build the §15.3 guided WhatsApp setup wizard.
