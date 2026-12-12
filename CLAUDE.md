# CLAUDE.md — project reference for AI agents

**Start here: [docs/kb/INDEX.md](docs/kb/INDEX.md)** — the knowledge base. It tells you which
file to read for the task in front of you. Current state (live, in flight, blocked, migration
numbers, live bots): **[docs/kb/STATE.md](docs/kb/STATE.md)**. This file holds only what every
session and every sub-agent must know: what this is, the mandatory workflow, how to run and
verify, and the hard guardrails. Everything else moved to `docs/kb/` on 2026-12-10; the old text
is kept verbatim in [docs/archive/HANDOFF_HISTORY.md](docs/archive/HANDOFF_HISTORY.md).

## What this is

**SmartSeller — the Business Growth OS** for Indian small businesses (salons, boutiques, clinics,
home chefs, pet shops). Tagline: *Grow your business. We'll handle the rest.* SmartSeller does
the work, the owner stays in control; AI is the quiet engine, never the pitch. Vision and
positioning are owned by [MANIFESTO.md](MANIFESTO.md).

Stack in one line: Go (`chi`) backend on Render · Next.js 16 CRM (`web/`) and marketing site
(`site/`) on Vercel · Postgres on Supabase · Gemini behind `llm.Provider` · Meta WhatsApp Cloud
API. Detail: [docs/kb/code/MAP.md](docs/kb/code/MAP.md).

## Current state (summary — the truth is `docs/kb/STATE.md`)

- **Phase 1 = launch WhatsApp AI only, to the first 100 businesses**, on Render + Supabase free
  plans. Checklist: [docs/plans/PHASE1_LAUNCH.md](docs/plans/PHASE1_LAUNCH.md). Every other
  product is built or planned and shown as "Coming soon".
- **Go-live rule:** test chat is free; real WhatsApp messages flow only for a live workspace
  (paid on `/billing`, admin-granted, or on a live SmartSeller Pets entitlement). Each business
  pays Meta directly.
- **SmartSeller Pets** (pet-shop pilot): a separate product, one price that includes WhatsApp
  replies, price not published, free trial requested by the owner and granted by the admin. A
  workspace runs one mode at a time (products or pets); the admin sets it.
- **Latest migration 0070** (`0070_campaign_skipped_count`, `marketing_campaigns.skipped_count`); 0069 (`0069_billing_intent_applied`); 0068 (`0068_messages_admin_indexes`); 0063 (`0063_mode_separation_contract`) fills its slot; 0065–0067 on main (notifications, logs_reader role, bots.admin_paused); **next free is 0071**; 0052 and 0055
  are reserved; `rank-on-google` (unmerged) owns 0040/0041.
- Prices, plan names and message limits are never typed: see
  [docs/kb/product/TRUTH_SOURCES.md](docs/kb/product/TRUTH_SOURCES.md).

## Development workflow — MANDATORY

**Every change goes through the dev-flow ticket board and the sub-agent team. The main session
ORCHESTRATES — it does not code features inline.** When any development lands (a feature, fix, or
customer-visible change), run it through this flow:

1. **Open a development + tickets** (write path = `cmd/ticket` CLI; the HTTP board is read-only):
   ```bash
   set -a; source .env; set +a                                   # DATABASE_URL → PROD board
   go run ./cmd/ticket dev new --slug <slug> --title <title>     # prints dev id + /admin/dev-flow URL
   go run ./cmd/ticket new --dev <slug> --from <agent> --to <agent> \
     --stage scope|build|review --title <title> --detail <text>  # prints ticket id
   ```
   Every ticket's detail carries the brief from `.claude/skills/team-protocol/SKILL.md` §1:
   Objective · Acceptance checks · Journeys (customer / owner / operator) · Files you own ·
   Files you must not touch · Read first · Out of scope · Evidence required.
2. **Run the agents in the flow** (spawn via the Agent tool): **scope** (`pm-tech-lead` +
   `product-designer`, parallel, read-only) → **build** (`frontend-engineer` / `backend-engineer` /
   `db-architect`) → **review** (`code-reviewer` + `qa-blackbox`, parallel; `security-auditor`
   is required when auth/secrets/payments/PII/new public routes are touched). Skip agents with no
   surface — orchestrator's call; say who you skipped and why. Parallel builders get file lists
   that do not overlap (file ownership per ticket is the default; a worktree only on overlap).
3. **Check each report** (team-protocol §7): four headings present, changed files match "Did",
   re-run one evidence command yourself, every "Not verified" item becomes a ticket comment.
4. **Record + move:** capture each agent's outcome as a ticket `comment --from <agent>`; advance
   status with `move --id <t> --status open|in_progress|in_review|done|blocked`.
5. **The main session does the final commit + push** itself — stage explicit paths (shared-tree
   discipline), never a co-author footer. Then run the `release-check` skill (pre-push gates,
   post-deploy check on the live URL) and the `retro` skill.

Valid **ticket** agents (`internal/devflow` roster): `pm-tech-lead`, `product-designer`,
`db-architect`, `backend-engineer`, `frontend-engineer`, `security-auditor`, `qa-blackbox`.
`code-reviewer` runs as a review **agent** (Agent tool) but is **not** a ticket `--from/--to`.
Stages: scope | build | review. Statuses: open | in_progress | in_review | done | blocked.
`ticket list --dev <slug>` to inspect; `comment` / `move` / `reassign` to update. (Trivial
one-line doc/config edits the user asks for directly don't need a ticket — this flow is for
actual development.) Team layout: [.claude/agents/README.md](.claude/agents/README.md).

## How to run / verify

Go (toolchain installed via Homebrew; prefix `export PATH="/opt/homebrew/bin:$PATH"`):
```bash
go build ./... && go vet ./... && go test ./...      # all pass, offline (DB tests skip = NOT RUN)
# full suite incl. DB-gated tests — what CI runs. Shared container, YOUR OWN database:
docker start ss-testpg 2>/dev/null || docker run -d --name ss-testpg -e POSTGRES_PASSWORD=testpw -e POSTGRES_DB=sstest -p 127.0.0.1:55432:5432 postgres:16-alpine
DB="t_$(date +%s)_$$"; docker exec ss-testpg psql -U postgres -c "create database $DB"
DATABASE_URL="postgres://postgres:testpw@127.0.0.1:55432/$DB?sslmode=disable" go test -race -count=1 -p 1 ./...
docker exec ss-testpg psql -U postgres -c "drop database $DB"   # drop ONLY your database
# live LLM checks (real API, need a working key; no key = BLOCKED, not passed):
GEMINI_API_KEY=... go test -run TestLiveHotelEval -v ./internal/bot/
GEMINI_API_KEY=... go test -run TestLiveMeera -v ./internal/assistant/
```
Web (CRM) and marketing site:
```bash
cd web && npm run dev        # :3000, talks to API at NEXT_PUBLIC_API_BASE (:8080)
cd web && npm run build      # typecheck + prod build
cd site && npm run dev       # :3001, static — no backend needed
cd site && npm run build
```
Local server, accounts, env var names, preflight: [docs/kb/code/RUN.md](docs/kb/code/RUN.md).
Pre-push checklist: [docs/reference/TEST.md](docs/reference/TEST.md). WhatsApp dev needs
`ngrok http 8080` and the Meta app in **Live** mode ([docs/reference/RUNBOOK.md](docs/reference/RUNBOOK.md)).

## Hard guardrails (no exceptions)

- **Secrets:** never commit a secret. Real keys live in `.env` (gitignored), never in
  `.env.example`, docs, tests or commit messages. A Gemini key leaked through `.env.example`
  history (commit 47e0ac5); it was rotated 2026-12-09 and the old key is dead. Guards:
  `git config core.hooksPath scripts/hooks` (run once per clone) + the gitleaks `secrets` job in CI.
  Never print `.env` values.
- **`.env` is production.** Never source it for tests; never point `DATABASE_URL` at Supabase
  for a test run. Only the orchestrator sources `.env`, for the ticket CLI.
- **Shared test database container `ss-testpg`:** never stop, kill, remove or recreate it. Each
  run creates its own database inside it and drops only that.
- **Shared working tree:** other sessions have uncommitted work here. Edit only the files your
  ticket owns; stage explicit paths; never `git add -A` / `git add .`, `git stash`,
  `git reset --hard`, `git clean`. Commits carry no co-author or AI footer.
- **Migrations:** additive + idempotent, a new numbered file each time (an edited file re-runs on
  the next boot). **Never edit 0043 or 0044** (one-time data migrations). Two files share 0006:
  leave them. Take the number from `docs/kb/STATE.md` and reserve it there.
- **Meera (`smartseller-assistant`)** lives in the reviewer account
  `smartseller.service@gmail.com`; its `phone_number_id` rotates (read it from the DB).
  **Never run `cmd/syncbots` on it.** Never seed test data into that account.
- **Bound bots are live.** `sahil-garments` is bound to a real number; any bot with a
  `phone_number_id` answers real customers. No unsolicited sends without the founder's go-ahead.
  One WhatsApp number = one bot.
- **Test account rule:** only the admin account is a real user. Test with
  `memadmax0309@gmail.com`. Never the reviewer account.
- **Bot config lives in Postgres.** Editing `bots/<id>/` files does not change a running bot.
- **Never tell the founder to use a screen, button or setting without opening the file that
  renders it** ([docs/kb/product/SURFACES.md](docs/kb/product/SURFACES.md)). A missing control
  means the feature is incomplete.
- **"Shipped" means checked on the live URL after deploy**, not merged. A check that cannot run
  is BLOCKED, never passed.
- **Token-frugal:** never default to the LLM; deterministic work is code
  ([docs/reference/TOKENS.md](docs/reference/TOKENS.md)).
- **`web/` is Next.js 16:** `params` is a Promise; `NEXT_PUBLIC_*` bakes in at build. More traps:
  [docs/kb/code/GOTCHAS.md](docs/kb/code/GOTCHAS.md).

## Where things are

| Need | File |
|---|---|
| Which doc to read for a task | [docs/kb/INDEX.md](docs/kb/INDEX.md) |
| Every screen and admin control | [docs/kb/product/SURFACES.md](docs/kb/product/SURFACES.md) |
| What we sell, modes, go-live rule | [docs/kb/product/PRODUCT.md](docs/kb/product/PRODUCT.md) |
| Repo map, where a new thing goes | [docs/kb/code/MAP.md](docs/kb/code/MAP.md) |
| Founder decisions and what they replaced | [docs/kb/decisions/LOG.md](docs/kb/decisions/LOG.md) |
| Engineering standards R1–R8 | [docs/reference/TEAM.md](docs/reference/TEAM.md) |
| Team rules, hand-back format | `.claude/skills/team-protocol/SKILL.md` |
| Rules per file type | `.claude/rules/` (`go.md`, `web.md`, `migrations.md`, `site-copy.md`) |
| Live plans | `docs/plans/` (shipped plans: `docs/archive/`) |
| End-user guide | in-app Documentation Center, `app.smartseller.in/help` (source `web/lib/help/`) |
| Design rationale, product spec (historical) | [docs/reference/DESIGN.md](docs/reference/DESIGN.md), [docs/reference/PRD.md](docs/reference/PRD.md) |
