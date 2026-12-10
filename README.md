# WhatsApp AI Bot Platform

A multi-tenant platform to run business WhatsApp bots. Each bot has a **behavior
prompt** and a set of **canned reply templates**. Inbound messages are answered
with a matching template when one fits, otherwise an AI reply (Gemini by default)
that follows the prompt. A **Next.js console** configures bots.

Docs: **[DESIGN.md](docs/reference/DESIGN.md)** (system design & roadmap) ·
**[RUNBOOK.md](docs/reference/RUNBOOK.md)** (setup & migration steps) ·
**[CLAUDE.md](CLAUDE.md)** (fast orientation for agents).

- **Backend:** Go (`chi`) — webhook + processor + management API → **deployed on Render**
- **LLM:** **Gemini** (free tier, default) — OpenAI available, behind a swappable `llm.Provider`
- **Frontend:** Next.js console in [web/](web/) — dashboard, setup wizard, editor, conversation viewer, **Supabase-Auth login** → **deployed on Vercel**
- **Storage:** **Supabase Postgres** (`DATABASE_URL`) — bot config + `messages` (history, dedup, delivery status); file-backed fallback
- **Auth:** Supabase Auth; the API verifies the JWT (JWKS/ES256) when `SUPABASE_URL` is set

> **Status:** Live in production (Render + Vercel + Supabase) on a WhatsApp test number.
> Features: **generate a bot from a URL** (AI scrapes → prompt + templates + products) for any
> business type (shop/restaurant/salon/clinic/agency…); **products table** as the catalogue
> source (AI sends exact catalogue/cards); AI flow with AI-judged templates; interactive
> buttons/lists; inbound dedup; delivery/read ✓✓; **orders & enquiries inbox** + staff reply;
> per-bot **stats**; Supabase-Auth login. Next: token usage (Phase 3), tabbed dashboard (Phase 4).

## Project layout

```
cmd/server/         entrypoint
internal/config/    env loading + LLM provider selection
internal/whatsapp/  Cloud API client (typed Send) + webhook parsing + signature verify
internal/llm/       Provider interface + Gemini + OpenAI impls (both have JSON mode)
internal/outbound/  STRICT typed outbound messages: per-type payloads + validation
internal/bot/       config load, template match, processor, generate-validate loop,
                    Registry (hot-reload, built from a Store),
                    Store interface + FileStore + PostgresStore
internal/httpapi/   webhook routes + /api management routes (admin.go) + CORS
internal/store/     in-memory conversation history
migrations/         0001_init.sql (bots table)
bots/demo/, bots/barber/   sample bots (barber = typed list/buttons/image templates)
web/                Next.js console: dashboard, /setup wizard, /bots/[id] editor
```

A bot is just a folder under `bots/` (created/edited by the UI or by hand):
- `bot.yaml` — name + the WhatsApp `phone_number_id` it's bound to (+ optional `model`)
- `prompt.txt` — the behavior prompt (your "AI prompt" text file)
- `templates.yaml` — canned replies with `exact` / `keyword` / `regex` triggers and a `type`

### Message types (strict)

Every reply is a typed [`outbound.Message`](internal/outbound/message.go) — `text`,
`image`, `buttons`, or `list`. Each builds a different Cloud API payload and is
**validated against WhatsApp's hard limits before sending** (e.g. max 3 buttons,
title ≤ 20 chars; list ≤ 10 rows; image link must be `https`; text ≤ 4096). A
message that fails validation is never sent. Static template types are validated
at boot, so config mistakes fail fast.

- **Templates** declare their type in `templates.yaml` (see `bots/barber/`).
- **LLM replies** use a two-layer **Generator → Validator → self-correct** loop
  (below) and can emit any of the typed messages directly.

### Two-layer AI (generate → validate → correct)

The LLM path uses the **Generator–Validator** pattern with a self-correction loop:

1. **Generator** (LLM, JSON mode) returns `{"messages":[ ...typed messages... ]}`.
2. **Validator** (deterministic code — `outbound.Validate`) parses + checks every
   message against WhatsApp's limits.
3. If invalid, the exact error is fed back and the generator is asked to fix it
   (bounded to 2 attempts); if it still fails, a safe **fallback** reply is sent.

The validator is code, not a second LLM — instant, free, and reliable for format
checks. A semantic *LLM-as-judge* layer can be added later per-bot. See
[generate.go](internal/bot/generate.go) and [generate_test.go](internal/bot/generate_test.go).

## Run locally

Prereqs: Go 1.23+ and Node 18+. Full step-by-step (incl. WhatsApp + migrations) is in
**[RUNBOOK.md](docs/reference/RUNBOOK.md)**.

**Backend** (`:8080`):
```bash
cp .env.example .env        # fill in GEMINI_API_KEY (free) + WHATSAPP_* values,
                            # and SUPABASE_URL (or AUTH_DISABLED=dev for an open local API)
go mod tidy                 # resolves deps, generates go.sum
set -a; source .env; set +a
go run ./cmd/server
```
Get a free Gemini key at https://aistudio.google.com/apikey. To use OpenAI instead,
set `LLM_PROVIDER=openai` and `OPENAI_API_KEY`.

**Storage:** set `DATABASE_URL` (Supabase Postgres session-pooler URI) to use Postgres —
the server runs `migrations/0001_init.sql` and seeds from the file bots on an empty DB.
Leave it unset for file mode. Use an **alphanumeric** DB password (or URL-encode special
chars). See [RUNBOOK.md](docs/reference/RUNBOOK.md) §5.1.

**Web console** (`:3000`):
```bash
cd web && npm install && npm run dev
```
Open http://localhost:3000 → dashboard; **+ New bot** runs the setup wizard.

**Tests / loop without WhatsApp** (server must be running):
```bash
go test ./...                                   # offline unit tests
GEMINI_API_KEY=... go test -run TestLiveGemini ./internal/bot/ -v   # live LLM
PHONE_NUMBER_ID=<id from bots/barber/bot.yaml> ./scripts/test-webhook.sh "Hello"
```

### Management API

The console talks to a small REST API on the Go server (CORS-enabled). After any write
it hot-reloads the running registry, so changes take effect without a restart.

| Method | Path | Purpose |
|---|---|---|
| GET | `/api/bots` | list bots |
| POST | `/api/bots` | create a bot |
| POST | `/api/bots/generate` | scrape a URL + AI-draft a bot config (not saved) |
| GET | `/api/bots/{id}` | get one bot |
| PUT | `/api/bots/{id}` | update a bot |
| DELETE | `/api/bots/{id}` | delete a bot |
| GET | `/api/bots/{id}/conversations` | list contact threads (flagged first) |
| GET | `/api/bots/{id}/conversations/{waId}` | one thread (with delivery status) |
| POST | `/api/bots/{id}/conversations/{waId}/reply` | staff reply (sends via WhatsApp) |
| GET | `/api/bots/{id}/stats` | overview counters (conversations/orders/enquiries/needs-reply/tokens) |
| GET | `/api/bots/{id}/events` | orders & enquiries list |
| POST | `/api/bots/{id}/events/{eventId}/handle` | mark an order/enquiry handled |
| GET/POST/PUT/DELETE | `/api/bots/{id}/products[/{pid}]` | products CRUD (the catalogue source) |

All `/api/*` require a Supabase Auth JWT (`Authorization: Bearer`). The server refuses to
start without `SUPABASE_URL` unless `AUTH_DISABLED=dev` (local development only — API open).

## Connect the WhatsApp test number

1. Create a Meta app → add the **WhatsApp** product → note the **Phone number ID**
   and a temporary **access token**. Put the Phone number ID in
   `bots/demo/bot.yaml` and the token in `WHATSAPP_GRAPH_TOKEN`.
2. Add up to ~5 recipient numbers to the test number's allow-list.
3. Expose the server publicly (dev: `ngrok http 8080`) and set the webhook URL to
   `https://<public-host>/webhook` with your `WHATSAPP_VERIFY_TOKEN`. Subscribe to
   the **messages** field.
4. Message the test number "Hello" from a whitelisted phone → expect a reply.

## Deploy

Production runs on **Render** (backend, `render.yaml` + `Dockerfile`) + **Vercel** (`web/` CRM and
`site/` marketing) + **Supabase** (Postgres + Auth). Both Render and Vercel auto-deploy on push to
`main`. See **[RUNBOOK.md](docs/reference/RUNBOOK.md)** for the full setup/deploy/ops procedure (env vars, secrets,
the Meta webhook URL, the smartseller.in domain layout).

## AI-judged template selection

Templates carry a `description` ("when to use this"). The AI picks one by name
(`{"type":"template","name":...}`) and the **server substitutes the exact stored content** —
so fixed text like prices never drifts, and you don't write regex/priority rules. See
`bot.templateCatalog` / `bot.expandTemplates`.

## Generate a bot from a link

In the setup wizard, paste a website/shop/portfolio URL → the backend scrapes it
([internal/scrape](internal/scrape/)) and an AI meta-prompt
([bot.GenerateBotConfig](internal/bot/generate_config.go)) drafts a full config — name,
an anti-hallucination prompt, and templates with the real products/prices/images — which
pre-fills the wizard for review. Endpoint: `POST /api/bots/generate {url}`.

## Staff inbox (orders & enquiries)

When the bot completes an order or needs a human, it emits a hidden
`{"type":"notify","note":"…"}` message (never sent to the customer). The processor flags
that conversation in `conversation_state`; the dashboard conversation viewer lists flagged
chats first with a **"needs reply"** badge + the summary, and staff can **reply from the
panel** (sent via WhatsApp within the 24h window, which marks it handled). Outbound
messages also show delivery/read **✓✓** status.

## What's next

Custom domain (`api.` → Render, `app.` → Vercel), then a durable job queue (River) and
multi-tenancy. Deploy + migration steps are in [RUNBOOK.md](docs/reference/RUNBOOK.md); rationale in
[DESIGN.md](docs/reference/DESIGN.md).
