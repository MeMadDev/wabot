# RUN — build, test, run, test database, accounts

verified: 2026-12-10 (gates and paths checked; the test-database commands in §2 were not executed
by the author — report it if one fails). Full pre-push checklist: `docs/reference/TEST.md`.

## 1. Gates (offline; DB-gated tests skip without `DATABASE_URL`)
```bash
export PATH="/opt/homebrew/bin:$PATH"
go build ./... && go vet ./... && go test ./...
cd web  && npm run build        # CRM: typecheck + production build
cd site && npm run build        # marketing site
```
A skipped DB-gated test is NOT RUN, not PASS. CI (`.github/workflows/ci.yml`) runs build, vet,
`go test -race -count=1 -p 1 ./...` against a throwaway Postgres 16, the duplicate-route scan,
the web builds and a gitleaks `secrets` job.

## 2. Test database — the shared container `ss-testpg`
**Rules (hard):** the container is shared and long-lived. Start it if it is absent. **Never
stop, kill, remove or recreate it.** Each run creates its **own fresh database** inside it and
drops **only that database**. **Never source `.env` for tests. Never point `DATABASE_URL` at Supabase**
(DB tests write and delete rows; `.env` is production).
```bash
# start only if absent (never recreate)
docker start ss-testpg 2>/dev/null || docker run -d --name ss-testpg \
  -e POSTGRES_PASSWORD=testpw -e POSTGRES_DB=sstest -p 127.0.0.1:55432:5432 postgres:16-alpine
DB="t_$(date +%s)_$$"                                   # your own database
docker exec ss-testpg psql -U postgres -c "create database $DB"
DATABASE_URL="postgres://postgres:testpw@127.0.0.1:55432/$DB?sslmode=disable" \
  go test -race -count=1 -p 1 ./...
docker exec ss-testpg psql -U postgres -c "drop database $DB"   # drop ONLY yours
```
`-p 1` matters: packages share the database. Migrations apply on first connect
(`PostgresStore.Migrate`), so a fresh database is also the clean-boot migration check.

## 3. Run locally
```bash
# Backend on :8080 against YOUR test database, auth off (local only; refused on Render):
AUTH_DISABLED=dev DATABASE_URL="postgres://postgres:testpw@127.0.0.1:55432/$DB?sslmode=disable" \
  GEMINI_API_KEY="$GEMINI_API_KEY" go run ./cmd/server
cd web  && npm run dev          # CRM on :3000, calls NEXT_PUBLIC_API_BASE (default :8080)
cd site && npm run dev          # marketing site on :3001, static
```
Without `SUPABASE_URL` the server refuses to start unless `AUTH_DISABLED=dev`
(`internal/config/config.go`; in flight, see `docs/kb/STATE.md`). With no `DATABASE_URL` it
runs in file mode from `bots/`. Whoever starts a server stops it and says so in the hand-back.
Admin "Ask AI about logs" answers 503 without `LOGS_DATABASE_URL` (the read-only `ask_logs`
login, RUNBOOK §4.5). To use it locally, add `LOGS_ROLE_FALLBACK=dev` to the command above: the
query then runs on the main pool as `SET LOCAL ROLE logs_reader`, which a query can undo, so it is
local only; the server refuses to boot with it on Render.
The orchestrator alone sources `.env`, for the ticket CLI (`CLAUDE.md`).

## 4. Preflight — what each check needs (names only, never values)
| Check | Needs |
|---|---|
| `go build / vet / test` (offline) | Go via Homebrew on PATH |
| DB-gated tests, clean-boot migration | Docker, `ss-testpg` reachable on 127.0.0.1:55432, your own database |
| `npm run build` in `web/` or `site/` | `node_modules` installed in that folder |
| Local CRM against local API | `NEXT_PUBLIC_API_BASE`, `NEXT_PUBLIC_SUPABASE_URL`, `NEXT_PUBLIC_SUPABASE_ANON_KEY` (or backend with `AUTH_DISABLED=dev`) |
| Admin Ask-AI locally | `GEMINI_API_KEY` and `LOGS_ROLE_FALLBACK=dev` (or `LOGS_DATABASE_URL`) on the backend |
| Live evals | a working `GEMINI_API_KEY` (the tests `t.Skip` without it — report BLOCKED, not PASS) |
| Real cross-origin browser call | a browser, the CRM origin, the backend URL; `ADMIN_CORS_ORIGIN` on the backend lists the origin |
| Ticket CLI (orchestrator only) | `DATABASE_URL` from `.env` (production board) |
Missing anything → `BLOCKED: <reason>` before work starts.

## 5. Live evals (real Gemini; not in CI)
```bash
GEMINI_API_KEY=… go test -run TestLiveHotelEval   -v ./internal/bot/        # reply rules
GEMINI_API_KEY=… go test -run TestLivePetShopEval -v ./internal/bot/        # pet shop (in flight)
GEMINI_API_KEY=… go test -run TestLiveGemini      -v ./internal/bot/
GEMINI_API_KEY=… go test -run TestLiveMeera       -v ./internal/assistant/  # CRM Meera
```
Run them when reply prompts, reply rules or Meera change.

## 6. Accounts and production
- Test account and the accounts you must never touch: `docs/kb/STATE.md` ("Live bindings and accounts").
- No production DB writes except the ticket CLI. No real WhatsApp sends.
- After deploy: skill `release-check` (health, preflight from the CRM origin, the changed screens).
- Bot config lives in Postgres: editing `bots/<id>/` files changes nothing live until
  `cmd/syncbots` runs — and never run that on `smartseller-assistant`.
