# WA-BOT — Product Requirements (PRD/SRS)

> ⚠️ **Positioning superseded by [MANIFESTO.md](../../MANIFESTO.md) (2026-06-26):** SmartSeller is the
> *Business Growth OS* (*"Grow your business. We'll handle the rest."*). The requirements below remain
> the verified spec of the *engine*; for the new product direction + reprioritised roadmap read
> [MANIFESTO_ALIGNMENT.md](../../MANIFESTO_ALIGNMENT.md).

> Status legend (current implementation, code-verified 2026-06-03):
> ✅ Done · 🟡 Partial · ⬜ Missing. Effort: S (<½d) · M (~1d) · L (2–3d) · XL (week+).
> See [CLAUDE.md](../../CLAUDE.md) for architecture, [HANDOFF.md](../../HANDOFF.md) for live state.
> This PRD was produced from a code-verified audit and a cross-functional team review
> (PM, Architect, Backend, Frontend, QA/Security). Decisions in §0 are locked.

## 0. Locked decisions (2026-06-03)

1. **v1 wedge = WhatsApp-connect first.** After the in-app test chat, the next phase is
   per-bot WhatsApp credentials + "Connect WhatsApp." The public shareable link & website
   widget are **deferred** (Phase E).
2. **Accounts are admin-provisioned.** You approve/authenticate users in Supabase. The
   single **Admin sees all bots** model stays valid. Ownership/tenant scoping is deferred.
   Email-OTP self-serve verification comes later — and ships **atomically with** scoping.
3. **Everything stays behind Supabase auth in v1.** No public/unauthenticated endpoints
   yet. The in-app test chat is login-only. Public exposure (link/widget) is Phase E and
   **must** ship with abuse guardrails (rate-limit, daily token cap, per-bot kill switch,
   separate CORS) + Gemini key rotation.
4. **Engineering invariants (non-negotiable):**
   - The `phone_number_id` migration is **additive**: make the column nullable + swap the
     `UNIQUE` constraint for a **partial unique index** (`WHERE phone_number_id IS NOT NULL`).
     Never drop/recreate the live `looks-salon` row.
   - `buildRegistry` must **skip** empty-`phone_number_id` bots (route them by `bot.ID`),
     not error — today it hard-errors, which would break the live bot on the next save.
   - Per-bot WhatsApp `access_token` is **encrypted at rest** and **write-only** over the
     API (`json:"-"`, return a masked "connected" state, never the secret); fall back to
     the global token so `looks-salon` keeps working.
   - Every deploy touching the bots schema/registry has a **"verify looks-salon still
     answers"** acceptance gate.

## 1. Vision

A platform where a business creates an AI WhatsApp bot from its website (or by hand),
**tries it immediately in an in-app chat panel** (no WhatsApp needed), and — once happy —
**connects WhatsApp** to go live. Later, the same bot can also be exposed via a shareable
link and an embeddable website widget, with one inbox for every channel.

## 2. Corrected core flow

The original flow forced WhatsApp registration up front. It should not. WhatsApp is an
*optional channel attached after the user is convinced*, not a prerequisite.

```
  Log in (admin-provisioned)
        │
        ▼
  Create bot ──► AI-from-URL  OR  manual (name + prompt + templates + products)
        │            (NO WhatsApp number required)
        ▼
  ┌─────────────────────────────────────────────┐
  │  Try it now — in-app test chat (authed)       │  ◄── runs the real engine, no send;
  │  reuses the real reply() engine, no WhatsApp  │      validates replies & product recs
  └───────────────────────┬───────────────────────┘
                          │ happy?
                          ▼
  Connect WhatsApp  ── ask for access token (JWT) + phone_number_id (per-bot, encrypted)
                          ▼
                  Bot live on WhatsApp · staff manage replies in the inbox

  [Deferred / Phase E]  Shareable link + website widget (public, guardrailed) → unified inbox
```

## 3. Roles

- **Admin (only role in v1):** sees & manages **all** bots; accounts are provisioned in
  Supabase. 🟡 *Login works; no signup yet; no per-owner scoping (acceptable while
  admin-provisioned — see §0.2 and §7).*

## 4. Functional requirements & current status

### 4.1 Authentication
| # | Requirement | Status | Effort | Notes |
|---|---|---|---|---|
| 1a | Email **login** | ✅ | — | Supabase Auth; JWT verified via JWKS (ES256) in `internal/httpapi/auth.go`. |
| 1b | Email **signup** (self-serve, OTP) | ⬜ | — | Deferred. Ships **with** ownership scoping (§7), not before. |

### 4.2 Bot creation & configuration
| # | Requirement | Status | Effort | Notes |
|---|---|---|---|---|
| 2 | Generate prompt from website URL | ✅ | — | `internal/scrape` + `bot.GenerateBotConfig`; business-type playbooks; auto-fills products. |
| 3 | Manual prompt / templates / products | ✅ | — | Setup wizard + `/bots/[id]/settings` + `TemplateEditor`. |
| 3a | Template **description** field in the editor UI | 🟡 | S | Backend uses `description` for AI-judged selection; `TemplateEditor` doesn't expose it. |
| 5 | "Bot flow" as a first-class structure | 🟡 | (defer) | Flows are prose inside the system prompt (works well). Structured flow engine = future. |

### 4.3 Products & recommendations
| # | Requirement | Status | Effort | Notes |
|---|---|---|---|---|
| 4a | Every product has a description | ✅ | — | Field exists in struct, DB, API, UI. |
| 4b | Bot recommends using descriptions | 🟡 | S | `productInstructions()` omits the description from LLM context. **~1-line fix, ship first.** |
| 6a | View all products in the panel | ✅ | — | `/bots/[id]/products` CRUD. |
| 6b | See product details **during a conversation** | 🟡 | M | Staff chat panel renders text only; no inline card/catalogue sidebar. |

### 4.4 Chat management
| # | Requirement | Status | Effort | Notes |
|---|---|---|---|---|
| 5a | View all chats | ✅ | — | `/bots/[id]/chats` + `Conversations()`. |
| 5b | Send messages manually | ✅ | — | Staff reply → WhatsApp send + record + clears flag. |
| 5c | Predefined **quick replies** for staff | ⬜ | M | Insert canned template text into the reply box. |
| 7a | Show ⚠ on failed message | ✅ | — | `StatusTick` renders ⚠ for `status='failed'`. |
| 7b | Show **why** it failed | ⬜ | **S–M** | Re-rated down by Backend: parse Meta status `error{code,title,message}` → `messages.error_code/reason` columns → API field → ⚠ tooltip. |

### 4.5 Channels (the pivot)
| # | Requirement | Status | Effort | Notes |
|---|---|---|---|---|
| 8a | Create/use a bot **without** WhatsApp | ⬜ | M | Nullable `phone_number_id` + partial unique index; `buildRegistry` skip-empty; `Registry.ByID`. |
| 8b | In-app **test chat** (authed, no send) | ⬜ | M | Extract shared `Reply()` core; `POST /api/bots/{id}/message` returns the typed reply. Ephemeral v1. |
| 8c | Connect WhatsApp **later** (per-bot token + number) | ⬜ | M+ | Encrypted, write-only creds; per-bot `whatsapp.Client` with global fallback. Security-reviewed. |
| 8d | Shareable test link (public) | ⬜ | M | **Deferred (Phase E)** — needs abuse guardrails. |
| 8e | Website chat widget (embed) | ⬜ | XL | **Deferred (Phase E)** — iframe first (S), native `widget.js` later. Mostly infra/security. |
| 8f | Unified inbox, channel-tagged | ⬜ | M | `messages.channel`; group by `(channel, contact)`; web ids prefixed `web:`. Lands with Phase E. |

### 4.6 Navigation & dashboard
| # | Requirement | Status | Effort | Notes |
|---|---|---|---|---|
| N1 | Top-level nav (Dashboard, Bot Mgmt, Products, Chats, Settings) | 🟡 | M | Cheap half only: add nav links + keep per-bot tabs. **Cut** a global cross-bot Products view (we consolidated into tabs in Phase 4). |
| N2 | Dashboard totals (chats, products, active bots, recent convos) | 🟡 | M | New aggregate `GET /api/stats`; reuse stat-card component. |
| N3 | Per-bot tabbed workspace | ✅ | — | Shipped in Phase 4. |

### 4.7 Credentials, testing & media
| # | Requirement | Status | Effort | Notes |
|---|---|---|---|---|
| C1 | Bot credentials / "Share & embed" panel | ⬜ | M | Bot ID + (Phase E) public link + iframe snippet. Lands with the channel it documents. |
| C2 | Bot **testing** environment | ✅(=8b) | — | **Not a separate item** — the in-app test chat (8b) *is* the test environment. |
| C3 | Media: **documents** | ⬜ | M | Add `TypeDocument` through `outbound` (const, struct, `Validate`, `BuildPayload`, `schema`, `FormatInstructions`). Mechanical, isolated. |
| C4 | Media: text/image/product cards/buttons/list | ✅ | — | Supported & validated. |

### 4.8 Analytics (future scope)
Total conversations, delivery status, engagement, popular products, conversion — ⬜ later.

## 5. Architecture impact

`reply()` (`processor.go:119`) already returns `[]outbound.Message` **without sending** —
the engine is channel-agnostic; the only coupling is the `sender.Send` loop in `Handle`.
The pivot therefore needs:

1. **Nullable `phone_number_id`** — nullable column + **partial** unique index
   (`WHERE NOT NULL`); store `NULL` (not `''`) for no-number bots. Touches: `schemaSQL`
   (`postgres.go`), `migrations/0001_init.sql`, `validateConfig` (`store.go`), `buildRegistry`
   (`bot.go`), FileStore uniqueness loop, the `23505` duplicate mapping.
2. **`buildRegistry` skip-empty + `Registry.ByID`** — add a `byBotID` map (built every pass);
   keep `byPhoneID` only for non-empty numbers; keep `Lookup(phoneNumberID)` for the webhook.
   *(High-severity fix: today it errors on empty → would break the live bot.)*
3. **Extract `Reply(ctx, bot, channel, peerID, body) []outbound.Message`** from `Handle`;
   `Handle` = lookup + dedup + send wrapper. Test endpoint & (later) public endpoint reuse it.
4. **Per-bot WhatsApp creds** — `bots.access_token` (encrypted, AES-256-GCM, key from env
   `ENCRYPTION_KEY`), `json:"-"`/masked; processor builds a per-bot `whatsapp.Client`, else
   the global token. (Phase B.)
5. **`messages.channel`** (`'whatsapp'`|`'web'`, default `'whatsapp'`, backfilled) + web
   `peer_id` (`'web:'+uuid`); group conversations by `(channel, contact)`. **Lands with
   Phase E** (public channels) — not needed while the test chat is ephemeral.

## 6. Roadmap (converged, decision-baked)

- ✅ **Phase 0 — done:** `4b` product descriptions → LLM context (`productInstructions`),
  with a rune-safe trim. Higher-quality first test conversation. Also shipped the
  token-manager work: history window 20→12, catalogue capped in the prompt, and per-bot
  **Tokens + estimated Cost** in the dashboard (`LLM_COST_PER_MTOK`) — see [TOKENS.md](TOKENS.md).

- ✅ **Phase A — done:** Foundation + in-app test chat. `phone_number_id` nullable + partial
  unique index (migration `0002` + `schemaSQL`); `buildRegistry` skips number-less bots and adds
  `Registry.ByID` (live-bot routing protected, regression-tested); channel-agnostic
  `Processor.Reply()` + `TestReply()`; authed `POST /api/bots/{id}/message`; `/bots/[id]/test`
  tab; setup wizard number optional → create lands in the test chat. Passed senior review.

- **Phase A (original spec, for reference).** `8a` (nullable
  `phone_number_id` + partial unique + `buildRegistry` skip-empty + `Registry.ByID`) →
  extract shared `Reply()` core → authed `POST /api/bots/{id}/message` (`8b`) → extract a
  reusable `<ChatThread>` component + a "Try it" panel on Overview → drop the required-number
  step from the setup wizard (guard all `phone_number_id.startsWith('REPLACE_')` usages).
  Test chat is **ephemeral** ("test session, not saved"). **Demo:** paste URL → bot drafted
  with products → land in test chat → ask a product question → correct, description-aware
  answer. *Zero WhatsApp onboarding.* Acceptance gate: live `looks-salon` still routes.

- ✅ **Phase B — Connect WhatsApp** (done). Encrypted per-bot `access_token` + `phone_number_id`;
  per-bot `whatsapp.Client` w/ global fallback; "Connect WhatsApp" Settings card (masked,
  write-only token). Token never serialized to the frontend. Passed senior review.

- ✅ **Phase C — Inbox quality** (done). `7b` failure reason on ⚠ (hover tooltip + inline note);
  `5c` quick replies + `6b` in-chat product chips (behind an insert-menu button); `3a` template
  description field. Plus **product-image reliability** (no hallucinated URLs; upload-by-id with
  text fallback). `C3` documents **deferred**.

- ✅ **Phase D — Dashboard totals** (done). Aggregate `GET /api/stats` (bots/active, conversations,
  products, orders/enquiries, needs-reply, tokens + ₹ cost) shown as a totals row on the dashboard.
  (Kept per-bot tabs; no global Products view, per §6 original.)

- ✅ **Phase E — Public reach** (done, security-reviewed). Per-bot `public_enabled` (default OFF)
  → `/public` router (separate permissive CORS): `GET /public/bots/{id}` (name only) +
  `POST /public/chat/{id}`. Guardrails: per-IP + per-bot rate limits, **atomic reserve-then-act**
  daily cap (`public_usage`), input cap, `notify` stripped from public replies. `messages.channel`
  ('whatsapp'|'web'), web visitors `web:<uuid>`; public `/chat/[botId]` page (no chrome) + Settings
  "Share & embed" (link + iframe). Native Shadow-DOM `widget.js` is a later fast-follow (iframe
  ships now). **Rotate the Gemini key before heavy public traffic.**

- ✅ **CRM sidebar shell** (done, 2026-06-06). Dark left-sidebar CRM deployed to Vercel (commit
  `ef0038f`). Color palette matches marketing site: `#080E1C` navy + `#f97316` orange. `Sidebar.tsx`
  + `Chrome.tsx` rewritten. Dashboard: 3 stat cards (conversations, orders, needs-reply — no cost
  card), bot link + copy, quick actions, 4-pillar channel status cards. All bot sub-pages dark.
  WhatsApp chat uses WA dark colors (`#0B141A`/`#005C4B`/`#202C33`). New pages: /website,
  /instagram (locked teaser), /marketing (premium CTA). Branded dark login. 15 routes, zero
  build errors. See [CRM_PLAN.md](../archive/CRM_PLAN.md) for the team design document.

- **Phase F — Accounts & scoping (remaining, atomic).** `1b` signup (Supabase, email-OTP) shipped
  **together with** ownership scoping: extract JWT `sub` in `requireAuth` → `owner_id` on
  bots (backfill to current admin) → filter every store query + sub-resource by owner →
  authz test (user B gets 403/404 on user A's bot). Until this lands, accounts stay
  admin-provisioned (§0.2). Also: 5-step onboarding tour (`react-joyride`), Settings page,
  "Start Free Trial" on `site/` → `/signup`.

## 7. Deferred / out of scope (v1)

- **Self-serve signup & multi-tenant ownership** — coupled (Phase F). Until then, accounts
  are admin-provisioned and the single Admin sees all bots (acceptable per §0.2). The known
  invariant: do **not** open signup before owner-scoped queries exist.
- **Public/unauthenticated channels** (link, widget) — Phase E, gated on abuse controls.
- **Structured bot-flow engine** — flows stay as prompt prose.
- **Analytics dashboards** (§4.8).

## 8. Open questions parked for their phase (not blocking)

- Web visitor identity: `'web:'+uuid` in the contact column (recommended) vs a sessions
  table — decide at Phase E.
- Web reply delivery to the widget: short-poll (recommended for Render free tier) vs SSE/WS.
- `ENCRYPTION_KEY` rotation story — single env key for MVP; KMS later (Phase B note).
- Whether the test chat ever persists into the inbox — currently ephemeral (Phase A).
