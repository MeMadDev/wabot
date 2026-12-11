# GOTCHAS — traps that have bitten

verified: 2026-12-10 · One line each, dated when the date is known. A line is removed once a test
or hook covers it (skill `retro`). Standing rules are not repeated here: they live in
`.claude/rules/*.md` (Go, web, migrations, copy) and `.claude/skills/team-protocol/SKILL.md`.

## Backend
- **2026-12-10 · CORS preflight on subrouters.** A chi `r.Route("/x", …)` subrouter answers
  OPTIONS itself (405) before the parent's `r.Options("/*")`. Every `/api/pet/*` preflight failed
  in production while all tests passed. Fixed in `0036bb0`: preflight is router middleware
  (`answerPreflight`, `internal/httpapi/cors.go` on `main`), guarded by `TestPreflightEveryRoute`.
  A new router (not subrouter) must mount it; QA still makes one real cross-origin browser call.
- **undated · Two handlers on one path.** chi silently keeps the last one: `GET /api/products`
  was registered twice, the build was green, `/billing` read the wrong data. CI runs a
  duplicate-route scan; still boot and curl (`docs/reference/TEST.md` §0).
- **undated · `/api/products` is the catalogue; `/api/plans` is the price book.**
- **2026-11-22 · Provider errors.** Only "prepayment / credits depleted" and `insufficient_quota`
  mean billing; normal 429s still retry; the breaker fails fast for 30 s on hard errors.
- **undated · Gemini thinking** is off for flash and on for pro (pro rejects budget 0).
- **2026-12-10 · Auth off is local only.** Without `SUPABASE_URL` the server refuses to start
  unless `AUTH_DISABLED=dev`, which is refused on Render (in flight).

## Database and migrations
- **undated · An edited migration re-runs on the next boot** (`schema_migrations` stores name +
  hash). Add a new file. Never edit 0043 / 0044.
- **undated · Two files share 0006** (both apply; leave them); 0021 is unused; parallel sessions
  take the same number unless you check uncommitted files and `docs/kb/STATE.md`.
- **undated · `DATABASE_URL` password** must be alphanumeric or URL-encoded (a raw `&` breaks the
  shell and the URI → `28P01`).
- **2026-12 · The shared test container `ss-testpg` was removed by an agent**, breaking others.
  Never stop or remove it; own database inside it (`docs/kb/code/RUN.md`).
- **undated · Boot against production migrates production.** A live test that calls `Migrate()`
  with `.env` sourced applies new migrations to the live DB early.

## Bots and live data
- **Bot config lives in Postgres.** Editing `bots/<id>/` changes nothing live. `cmd/syncbots`
  (`-workspace <uuid> -bots <id>[,<id>] [-vertical] [-dry-run]`) only seeds or refreshes an UNBOUND
  bot of one named workspace; it refuses `smartseller-assistant` (Meera), self-serve bots and bound bots.
- **Meera's `phone_number_id` rotates**: read it from the DB. **Any bot with a number is live.**
- **The Meta app must be in Live mode** or real inbound messages are not delivered.
- **Render free tier sleeps** after ~15 min idle; first request takes 30–60 s. A cron pings
  `/healthz` every 10 min. A redeploy still causes a cold window.

## Frontend
- **2026-07-05 · Light theme is the default**; a screen checked only in dark is not checked.
- **undated · Two Next apps, two copies:** `web/lib/products.ts` and `site/lib/products.ts`
  mirror each other by hand; change both.
- **2026-12-11 · `sticky` inside `<main>` never pins.** The CRM `<main>` is `overflow-y-auto` while
  the document scrolls, so a `sticky bottom-0` bar sits at the page end. Pin with `fixed` (bottom
  `--tabbar-h`, lg sidebar offset) and pad the page by the bar's height (`bots/[id]/settings`).

## Secrets and git
- **2026-12-07 · A Gemini key leaked** through `.env.example` history (commit 47e0ac5); rotated
  2026-12-09, the old key is dead. Guards: `git config core.hooksPath scripts/hooks` (once per
  clone) + the gitleaks `secrets` job in CI. A leaked key is fixed by rotating it.
- **2026-12-10 · A dead local key looks like a skipped test.** Live evals `t.Skip` without a
  working `GEMINI_API_KEY`: report BLOCKED.
- **Shared working tree.** Other sessions have uncommitted work here. Stage explicit paths; never
  `git add -A`, `git stash`, `git reset --hard`, `git clean`.

## Process
- **2026-12-09 · "Set it in admin" with no admin control.** Check the screen exists before
  telling anyone to use it (`docs/kb/product/SURFACES.md`).
- **2026-12 · Pricing copy drift** after three rulings in four days (`docs/kb/product/TRUTH_SOURCES.md`).
