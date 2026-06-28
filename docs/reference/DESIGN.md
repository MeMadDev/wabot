# SmartSeller — System Design

> **Positioning is owned by [MANIFESTO.md](../../MANIFESTO.md):** SmartSeller is the **Business Growth OS**
> (*"Grow your business. We'll handle the rest."*). This doc is the *technical* design of the engine
> beneath it. The "platform / pillars" language below is the engineering surface; customer-facing it is
> reframed as *what SmartSeller does for you* + the Growth Lifecycle (see
> [MANIFESTO_ALIGNMENT.md](../../MANIFESTO_ALIGNMENT.md)).

**SmartSeller** is a multi-tenant SaaS platform for Indian small businesses — architecturally, the
foundation for the Business Growth OS. The engine gives a salon, boutique, clinic, or small brand a
website, WhatsApp AI automation, reviews, and marketing — managed from one CRM dashboard, evolving
toward one unified system that handles the work while the owner stays in control.

The **WhatsApp AI engine** is the core and is fully built: a business connects its WhatsApp
number, configures a bot with (a) a behaviour **prompt** and (b) canned reply **templates**,
and the bot answers inbound messages — using a matching template when one fits, otherwise an
LLM reply that follows the prompt. Prices come from the **products table** (never hallucinated).

The **marketing website** (`site/`) is live in the repo — a full SmartSeller landing page.
The **CRM admin panel** (`web/`) is now a full dark left-sidebar CRM (commit `ef0038f`, 2026-06-06):
Dashboard · Website · WhatsApp (6 sub-tabs) · Instagram (locked) · Marketing (locked) · Settings · Help.
Color palette matches the marketing site exactly: `#080E1C` navy + `#f97316` orange-500 accent.

> Status: **WhatsApp AI live in production** — backend on Render, CRM panel on Vercel, data in
> Supabase Postgres. Marketing site pushed to GitHub (deploy as a second Vercel project, root=`site/`).
> See [CLAUDE.md](../../CLAUDE.md) for orientation and [RUNBOOK.md](RUNBOOK.md) for procedures.

---

## 1. Decisions (locked)

| Area | Choice |
|---|---|
| Backend | **Go** (`chi` router, stdlib HTTP clients) |
| LLM | **Gemini** (free tier, default `gemini-2.5-flash`) behind a `llm.Provider` interface; OpenAI is a drop-in alternative |
| Backend hosting | **Render** (deployed; `render.yaml` + Docker). Fly config also kept. Free tier sleeps when idle |
| Auth | **Supabase Auth**; backend verifies the JWT via JWKS (ES256) on `/api/*` when `SUPABASE_URL` set |
| DB | **Supabase** Postgres (also gives auth + storage later) |
| Frontend | **Next.js** console in `web/` (dashboard + setup wizard); deploys on Vercel |
| Storage (now) | **file-backed** (`bot.FileStore` over `bots/<id>/`) behind a store surface; swaps to Supabase in Phase 1 |
| Queue | **River** (Postgres-backed job queue) — added in Phase 1 |
| WhatsApp | **Official Meta Cloud API** (test number now, verified number later) |

Domain plan: `api.<domain>` → Fly.io, `dashboard.<domain>` → Vercel.

Everything is **containers + Postgres**, so a later lift to AWS (ECS/Fargate + RDS) is
mechanical — no rewrite. That is the scalability story: stateless API + workers scale
horizontally, the queue absorbs spikes, Postgres scales up then out.

---

## 2. Entity model

```
auth.users (Supabase)                   ← one per signup
    │ 1:1 (1:many for teams — Phase H)
    ▼
Workspace (id, owner_id, name, plan)    ← tenant boundary; owns everything below
    │
    ├─ Bot (system prompt, model, disabled, workspace_id FK)
    │    ├─ Templates (canned replies, trigger-based)
    │    ├─ Products (catalogue source — never hallucinated)
    │    ├─ Conversations → Messages (whatsapp | web channel)
    │    ├─ Events (orders + enquiries for staff inbox)
    │    ├─ bot_usage (token + call counters)
    │    └─ public_usage (daily cap for unauthenticated widget)
    │
    ├─ (future Phase G) website_config
    ├─ (future Phase H) instagram_config
    └─ (future Phase I) marketing_config
```

Key scoping rules:
- **User routes** (`/api/*`) filter by `workspace_id` (set in context by `requireWorkspace` middleware).
- **Admin routes** (`/api/admin/*`) bypass the filter — admin sees all workspaces.
- Only `bots` carries `workspace_id` directly; every other table joins through `bot_id → bots.workspace_id`.

---

## 3. Three WhatsApp rules that shape the design

1. **"Template" is overloaded.**
   - *Our* templates = canned replies we control freely (reactive, in-window). ✅
   - *Meta's* "Message Templates" (HSM) = pre-approved messages **required** to message a
     user **outside the 24h window**. Needed only for proactive/outbound (Phase 3).
2. **24-hour customer service window.** Within 24h of the user's last message we can send
   any free-form reply (covers the "Hello → reply" flow). Outside 24h, only approved
   templates.
3. **Business verification** is required to go live on a real number. The **test number**
   works instantly for dev but only messages ~5 whitelisted recipients.

---

## 4. Architecture

```
                 ┌─────────────────────────────────────────┐
   WhatsApp ───► │  Webhook Receiver (Go)                   │  verify HMAC, ACK 200 fast
   Cloud API     │  - validate X-Hub-Signature-256          │
        ▲        │  - hand off to processor, return 200      │
        │        └──────────────────┬──────────────────────┘
        │                           │  (Phase 0: goroutine; Phase 1: enqueue → River)
        │                  ┌────────▼─────────┐
        │  send reply      │  Processor/Worker │
        └──────────────────┤  1. find bot      │
                           │  2. match template│──► matched? send canned reply
                           │  3. else LLM call │──► system prompt + history → OpenAI
                           │  4. persist msgs  │
                           └────────┬──────────┘
                                    │
   ┌────────────────┐      ┌────────▼─────────┐      ┌──────────────────┐
   │ Dashboard      │◄────►│  Management API  │◄────►│  Postgres        │
   │ Next.js/Vercel │      │  (Go, chi)       │      │  Supabase        │
   └────────────────┘      └──────────────────┘      └──────────────────┘
```

**Why a queue (Phase 1+):** Meta requires a fast `200` or it retries and disables the
endpoint. LLM calls take seconds → receive, ACK, process async. Free retries + a clean
scaling knob (more workers). In Phase 0 we ACK then process in a goroutine to keep infra
to zero; the processing code is written to move behind River unchanged.

---

## 5. Inbound message flow ("Hello" example)

1. User sends "Hello" → Meta POSTs `api.<domain>/webhook`.
2. Handler verifies `X-Hub-Signature-256` (HMAC-SHA256 of the raw body with the app
   secret), hands the message to the processor, returns `200`.
3. Processor loads the Bot bound to that `phone_number_id`.
4. **Template match (tiered):** `exact` → `keyword` → `regex` → (later) intent/embeddings.
   On match, send the canned reply. Cheap, instant, predictable, $0.
5. **No match → LLM:** build context = `system_prompt` + last N turns + (optionally) the
   template library as on-brand guidance → OpenAI → send reply.
6. Persist inbound + outbound; update `contacts.last_message_at`.

Hybrid recommendation: deterministic match first, **and** pass the template list into the
LLM context so free-form answers stay on-brand and reuse canned phrasing.

### 5b. Strictly-typed outbound messages

The Cloud API uses a **different JSON payload per message type** (text / image /
interactive buttons / interactive list), each with hard limits. We model this in
`internal/outbound`:

- One `Message` type with a `Type` enum; unknown types are rejected.
- `Validate()` enforces WhatsApp's limits **before** any network call — e.g. max 3
  buttons (title ≤ 20), list ≤ 10 rows (title ≤ 24, desc ≤ 72), image link must be
  `https`, text ≤ 4096. A message that fails validation is never sent (the API would
  reject it anyway), so we fail fast and log precisely.
- `BuildPayload(to)` produces the exact Cloud API body per type.
- Static template types are validated **at boot**, so config errors surface on startup.

This keeps sends **fast** (validation is local, replies go out the moment they're
built) and **correctly formatted**.

### 5c. Two-layer generation: Generator → Validator → self-correct

The LLM reply path uses the **Generator–Validator** pattern with a **self-correction
loop** (a.k.a. guardrails / reflection):

```
                 ┌──────────────────────────────────────────────┐
  user msg ─────►│ Layer 1 — Generator (LLM, JSON mode)          │
                 │   returns {"messages":[ typed message, ... ]} │
                 └───────────────────┬──────────────────────────┘
                                     ▼
                 ┌──────────────────────────────────────────────┐
                 │ Layer 2 — Validator (deterministic, in code)  │
                 │   parse JSON + outbound.Validate each message │
                 └───────────────────┬──────────────────────────┘
                       valid?         │ no  → feed exact error back to Layer 1
                        │ yes         └───── retry (bounded: 2 attempts) ⟲
                        ▼                     exhausted → safe fallback reply
                     send to WhatsApp
```

- **Layer 1** returns a JSON batch of typed messages (Gemini/OpenAI JSON mode). The
  format contract is appended to the bot's prompt (`outbound.FormatInstructions`) so it
  usually gets it right first try — fewer round-trips = faster.
- **Layer 2** is **deterministic code** (`outbound.ParseMessages` + `Message.Validate`),
  not a second LLM — it's instant, free, and 100% reliable for format/schema. On failure
  the precise error is fed back and the generator is asked to fix its output, bounded to
  2 attempts; if it still fails, a safe fallback message is sent so the user is never
  left hanging.
- A future **Layer 2b** (LLM-as-judge) can add *semantic* checks (on-brand, no
  hallucinated prices, booking consistency) per-bot — deliberately out of scope for now
  to keep replies fast and cheap.

Implemented in `internal/bot/generate.go`; see `generate_test.go` for the
bad-output → auto-correct → valid path.

### 5d. Bot generation from a URL

Onboarding is slow if every business writes a prompt + templates by hand. Instead:
`internal/scrape` fetches the URL (+ a few same-host pages like shop/about/contact) and
extracts readable text + image URLs; `bot.GenerateBotConfig` feeds that to the LLM with a
**meta-prompt** that encodes our schema and conventions (prices only in templates,
AI-judged `description`s, interactive types, WhatsApp limits, anti-hallucination prompt).
The result is a draft `BotConfig` (validated; bad templates dropped) returned by
`POST /api/bots/generate` for the user to review and save. Generation runs with Gemini
"thinking" off + a longer client timeout (it's a larger one-shot than a chat reply).

### 5e. Staff inbox & human reply

The bot can emit a `{"type":"notify","note":"…"}` message — never sent to the customer.
The processor routes it to `ConvoLog.Flag`, which sets a row in `conversation_state`
(`needs_attention` + note). The dashboard conversation list orders flagged chats first and
shows the note (e.g. an order summary). Staff reply via
`POST /api/bots/{id}/conversations/{waId}/reply`, which sends a WhatsApp text (valid inside
the 24h customer-service window), records it, and clears the flag. This is the human-handoff
seam; a future per-conversation "agent mode" can pause the bot while a human handles it.

---

## 6. Data model (Postgres — Phase 1)

- `tenants` / `users` — accounts + auth
- `whatsapp_numbers` — `phone_number_id`, `waba_id`, `access_token` (**encrypted at rest**), `tenant_id`
- `bots` — `tenant_id`, `number_id`, `system_prompt`, `model`, `settings` (JSONB)
- `templates` — `bot_id`, `trigger_type` (exact|keyword|regex), `pattern`, `response`, `priority`
- `contacts` — `wa_id`, `name`, `last_message_at`, `tenant_id`
- `messages` — `conversation_id`, `direction`, `body`, `status`, `wa_message_id`, timestamps
- (later) `usage` / `billing`

Multi-tenancy: `tenant_id` on every row, enforced in queries (or Supabase RLS).

**Storage is pluggable** behind the `bot.Store` interface (`List/Get/Save/Delete`):
- **FileStore** — a folder per bot (`bot.yaml`, `prompt.txt`, `templates.yaml`); zero-infra
  default that mirrors the "a text file for the prompt + sample templates" idea.
- **PostgresStore** (Phase 1, Supabase, via `pgx`) — used when `DATABASE_URL` is set. A
  `bots` table with templates as JSONB and a UNIQUE `phone_number_id` (the webhook routing
  key). Schema in `migrations/0001_init.sql`; on first connect the server migrates and
  seeds from the file bots if the DB is empty.

The `Registry` (the phone_number_id → bot map the webhook uses) is built from whichever
store is active, so the management API and webhook behave identically on either backend.
The richer multi-table model above (tenants, whatsapp_numbers, contacts, messages) lands
as Phase 1/2 progresses; the current `bots` table maps 1:1 to `BotConfig`.

---

## 7. Repo layout

```
cmd/server/main.go         entrypoint: load config + bots, wire router, serve
internal/config/           env loading + LLM provider selection
internal/whatsapp/         Cloud API client (typed send) + webhook types + signature verify
internal/llm/              Provider interface + Gemini + OpenAI implementations
internal/outbound/         strictly-typed outbound messages: per-type payloads + validation
internal/bot/              config load, template match, processor, generate-validate loop,
                           Registry (thread-safe hot-reload) + FileStore (CRUD)
internal/httpapi/          webhook routes + /api management routes (admin.go) + CORS
internal/store/            in-memory conversation history (Phase 0) → Postgres (Phase 1)
bots/demo/                 sample bot: bot.yaml + prompt.txt + templates.yaml
bots/barber/               "BarberShow AI" sample with typed list/buttons/image templates
web/                       Next.js console: dashboard, /setup wizard, /bots/[id] editor
```

---

## 8. Phased roadmap

- **Phase 0 — prove the loop (DONE):** webhook → processor → template/LLM → reply, typed
  outbound + validation, management API + Next.js console.
- **Phase 1 — persistence & deploy (DONE):** Supabase Postgres store (bot config +
  `messages`), inbound dedup, **deployed** (backend → Render, web → Vercel). River queue
  still pending (inline `go processor.Handle` for now).
- **Phase 1.5 — done:** Supabase Auth (JWKS/ES256) + login; AI-judged template selection
  (server-substituted, exact); anti-hallucination (temp 0.4, thinking off + guardrails);
  delivery/read status (✓✓) + conversation viewer; **bot generation from a URL** (scrape →
  structured-prompt meta-prompt + business-type playbook → BotConfig).
- **Dashboard Phase 1 — done:** `events` table (orders/enquiries from `notify` with `kind`),
  Overview stats (`/stats`), Orders/Enquiries page, staff reply from the panel.
- **Dashboard Phase 2 — done:** `products` table is the catalogue source; AI emits
  `{"type":"catalogue"}` / `{"type":"product"}` → server substitutes exact list/cards;
  products CRUD page; generation auto-fills products.
- **Dashboard Phase 3 (done):** token usage — provider returns usageMetadata → `bot_usage`
  per call → Tokens stat.
- **Dashboard Phase 4 (done):** /chats /orders /products + overview consolidated into a
  tabbed `/bots/[id]` workspace (client `layout.tsx` tab bar; editor → `settings/`; new
  Overview page; `BotModal` removed). End-user walkthrough in [GUIDE.md](GUIDE.md) + `/help`.
- **The pivot (done) — bot decoupled from WhatsApp:** create a bot with no number, try it in an
  in-app **Test chat** (`Processor.Reply`/`TestReply`, `Registry.ByID`, nullable `phone_number_id`),
  then **Connect WhatsApp** later with a per-bot **encrypted** token (`SendAs` + global fallback).
  Inbox quality: failure reason on ⚠, quick replies + product chips, robust product images
  (no hallucinated URLs; media **upload-by-id**). Dashboard totals via `GET /api/stats`. Token/cost
  + latency strategy in [TOKENS.md](TOKENS.md); roles + SOP in [TEAM.md](TEAM.md); plan in [PRD.md](PRD.md).
- **✅ Marketing site** (`site/`): SmartSeller landing page — live in repo.
- **✅ CRM sidebar shell (done):** dark left-sidebar CRM — Dashboard, WhatsApp (6 sub-tabs),
  Website, Instagram (locked), Marketing (locked), branded login. See [CRM_PLAN.md](../archive/CRM_PLAN.md).
- **Phase F (remaining):** self-serve signup + owner scoping (atomic) + onboarding tour (5-step
  `react-joyride`) + Settings page + "Start Free Trial" on `site/`. See [HANDOFF.md](../../HANDOFF.md).
- **Platform later:** billing (Razorpay), custom domain, website builder, Instagram automation,
  multi-tenancy (`tenant_id`/`owner_id` on all tables), River queue, LLM-as-judge.
- **Phase 3 — scale/go-live:** business verification, Meta Message Templates + opt-in,
  human handoff, observability, billing/usage metering.
- **Phase 4 (if needed):** migrate to AWS (ECS/Fargate + RDS) — containers already
  portable.

---

## 9. Security notes

- Verify every webhook with the `X-Hub-Signature-256` HMAC; reject mismatches.
- Store WhatsApp access tokens and LLM API keys as secrets (Fly secrets / env), never in
  the repo. Encrypt tokens at rest in the DB (Phase 1).
- Per-tenant data isolation enforced server-side.
- Rate-limit inbound and respect Cloud API send limits.
