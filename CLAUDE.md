# CLAUDE.md — project reference for AI agents

Read this first. It orients you fast so you don't re-derive the project from scratch.
For the full design rationale see [DESIGN.md](DESIGN.md); for step-by-step setup and
migration procedures see [RUNBOOK.md](RUNBOOK.md).

## What this is

A multi-tenant **WhatsApp AI bot platform**. A business connects a WhatsApp number and
configures a bot with (a) a behaviour **prompt** and (b) canned reply **templates**.
Inbound messages are answered with a matching template if one fits, otherwise an LLM
reply that follows the prompt. There's a **Next.js console** to configure bots.

## Stack & decisions (locked)

| Area | Choice | Notes |
|---|---|---|
| Backend | Go (`chi`) | webhook receiver + processor + management API |
| LLM | **Gemini** (`gemini-2.5-flash`, free tier) default; OpenAI swappable | behind `llm.Provider`; `LLM_PROVIDER` env |
| Outbound | strict typed messages: text/image/buttons/list | validated vs WhatsApp limits before send |
| Generation | **Generator → Validator → self-correct** loop | LLM returns JSON; code validates; retries on failure |
| Frontend | Next.js 16 (App Router, Tailwind v4) in `web/` | dashboard + setup wizard |
| Storage | pluggable `bot.Store` interface: **Postgres** (`PostgresStore`, Supabase) when `DATABASE_URL` set, else **file** (`FileStore`, `bots/<id>/`) | `Registry` builds from the store; same interface, no handler changes |
| DB (Phase 1) | Supabase Postgres via `pgx` | store wired; `migrations/0001_init.sql`; on empty DB the server seeds from file bots |
| Hosting | Fly.io (API) + Vercel (web) | `fly.toml` present; not deployed yet (still laptop + ngrok) |
| WhatsApp | official Meta Cloud API, test number for dev | works end-to-end (text + interactive button/list) |

## Repo map

```
cmd/server/main.go      entrypoint: config, registry, provider, HTTP server
internal/config/        env loading + provider selection
internal/whatsapp/      Cloud API typed Send, webhook parse, signature verify
internal/llm/           Provider interface + Gemini + OpenAI (both have JSON mode)
internal/outbound/      typed messages, per-type payloads, Validate(), JSON schema/parse
internal/bot/           config load, template match, processor, generate-validate loop,
                        Registry (thread-safe, hot-reload, built from a Store),
                        Store interface + FileStore + PostgresStore (postgres.go)
internal/httpapi/       webhook routes + /api management routes (admin.go) + CORS
internal/store/         in-memory conversation history (→ Postgres later)
migrations/             0001_init.sql (bots table; mirrored in postgres.go schemaSQL)
bots/<id>/              a bot = bot.yaml + prompt.txt + templates.yaml
web/                    Next.js console (dashboard, /setup wizard, /bots/[id] editor)
```

## How to run / verify

Go (toolchain installed via Homebrew; prefix `export PATH="/opt/homebrew/bin:$PATH"`):
```bash
go build ./... && go vet ./... && go test ./...      # all pass, offline
set -a; source .env; set +a && go run ./cmd/server   # serves :8080
# live LLM test (hits the real API, needs key):
GEMINI_API_KEY=... go test -run TestLiveGemini ./internal/bot/ -v
```
Web:
```bash
cd web && npm run dev        # :3000, talks to API at NEXT_PUBLIC_API_BASE (:8080)
npm run build                # typecheck + prod build
```
Storage: set `DATABASE_URL` (Supabase Postgres session-pooler URI) in `.env` to use
Postgres; unset it for file mode. On Postgres start the server migrates + seeds from the
file bots if the DB is empty. WhatsApp dev: `ngrok http 8080` (URL changes each restart —
re-paste in Meta). App must be in **Live** mode in Meta or real messages aren't delivered.

## Conventions

- Go: stdlib HTTP clients (no vendor SDKs) to keep deps minimal; `slog` JSON logging.
- The **processor is decoupled from HTTP** so it can move behind a queue (River) in
  Phase 1 without changes.
- WhatsApp limits live as constants in `internal/outbound/message.go` — the single
  source of truth for `Validate()` and the LLM `FormatInstructions()`.
- After any bot config write, the management API calls `Registry.Reload()` so the live
  webhook picks up changes without a restart (verified).
- Templates with non-text types are validated at boot AND on save.

## Status

Phase 0 ✅ complete and verified **live**:
- webhook verify/receive + signature + async processing
- Gemini two-layer loop (verified against real API)
- typed outbound + validation; template matching
- WhatsApp end-to-end on the test number: inbound text **and** interactive button/list
  taps → reply (real send works). App is in Live mode; number `909170012289535`.
- enable/disable per bot (disabled bots ignore messages — verified)
- management API CRUD + live reload (verified)
- Next.js console: dashboard, setup wizard, editor, with prompt/template guidance

Phase 1 🚧 in progress:
- `bot.Store` interface; `PostgresStore` (pgx) + `FileStore`; Registry builds from store
- `migrations/0001_init.sql`; server migrates + seeds on empty DB
- ⚠️ **blocked**: Supabase DB password was rejected (`28P01`) — waiting on a corrected
  `DATABASE_URL` in `.env` to verify live. Server falls back / runs in file mode meanwhile.

## Next

- Finish Supabase cutover (fix password → connect → verify CRUD + reload on DB).
- **Deploy to Fly.io** — the real fix for 24/7 availability (laptop+ngrok is flaky; ngrok
  died once and dropped messages). Stable URL set once in Meta.
- Later: River queue; auth + multi-tenancy; conversation viewer; LLM-as-judge layer.

## Gotchas

- `web/` is Next.js **16** — `params` is a Promise; client components use `useParams()`.
  See `web/AGENTS.md`.
- Don't commit secrets. Real keys go in `.env` (gitignored), never `.env.example`.
- Two sample bots ship with placeholder `phone_number_id`s (`REPLACE_...`); replace
  before connecting WhatsApp.
