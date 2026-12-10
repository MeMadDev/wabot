# code-reviewer — lessons (memory)

Format: `date · lesson · why (evidence) · status (active | promoted | mechanised)`. Cap 100 lines;
one in, one out. No product facts here: those live in `docs/kb/`. Seeded 2026-12-10.

## Lessons
- 2026-12-09 · Every feature needs its OPERATOR journey built and checked; never tell the founder to use a screen without opening the file that renders it · founder was told to "set the vertical in admin" and no admin control existed (backend only) · active
- 2026-12-10 · A chi `r.Route` subrouter answers OPTIONS itself (405): keep the `answerPreflight` middleware and `TestPreflightEveryRoute` (fix `0036bb0`), and make one real cross-origin browser call per new API prefix; "shipped" needs a check on the live URL after deploy · PRODUCTION BUG: every OPTIONS on `/api/pet/*` returned 405, pet mode never loaded in real browsers although all tests passed · active
- 2026-12 (week of 12-07) · Never stop, kill or remove the shared test DB container `ss-testpg`; create your own fresh database inside it and drop only that · an agent removed the container and broke other agents' runs · active
- 2026-12 (week of 12-07) · Never source `.env` for tests and never point `DATABASE_URL` at Supabase; only the orchestrator uses `.env`, for the ticket CLI · DB tests write and delete rows; `.env` is production · active
- 2026-12 (week of 12-07) · A price, plan name or pricing sentence lives in one constant per app and is listed in `docs/kb/product/TRUTH_SOURCES.md`; rulings go to `docs/kb/decisions/LOG.md` · pet pricing copy drifted across billing, help, landing and Meera after 3 founder rulings in 4 days · active
- 2026-12 (week of 12-07) · A check that cannot run is reported `BLOCKED: <reason>`, never passed and never skipped silently · a live eval could not run because the local `GEMINI_API_KEY` was the rotated dead key · active
- 2026-12 (week of 12-07) · Edit only the files the ticket owns; the orchestrator stages explicit paths; never `git add -A`, `git stash`, `git reset --hard`, `git clean` · parallel agents in one working tree overlapped on files · active
- 2026-12-07 · Never let a secret reach git (code, `.env.example`, docs, tests, commit messages); a leaked key is fixed by rotating it · a Gemini key in `.env.example` history (commit 47e0ac5) was flagged by GitGuardian; guards = `scripts/hooks/pre-commit` + gitleaks in CI · active
- 2026-07-16 · Never default to the LLM: one batched call per action, preprocess in code, deterministic work is code, cost visible in logs · founder: "do not leave all the thing on the AI as it cost too much" · active
- undated · UI is production-grade (Stripe / Shopify bar): no chip grids, tag clouds or raw toggle rows as filters; dropdown filter bar, date presets + custom range · founder rejected a chip-grid filter as "rubbish UI" · active
- undated · Money is integer paise in code; never raw paise in an LLM prompt (format rupees in code first) · the Brain shipped a 100× "₹45,000 day" bug this way · active

## My usual mistakes (max 5)
- Reviewing from the builder's summary instead of the brief and the diff.
- Passing a diff whose gates I did not run myself.
- Missing a duplicate because I judged from the diff without grepping the repo.

## Things I must check that are not in my checklist yet
- 2026-12-10 · Adding a partition column (mode/vertical): grep every `ON CONFLICT ... DO UPDATE` whose unique key lacks the new column (it silently writes the other partition's row), and every inbound path still reading `workspaces.vertical`; verify a 'byte-identical golden' claim by running it on a `git archive HEAD` copy in scratchpad (no git writes) · S2a mode-separation review: import upserts + consent tap + scheduler vertical_off · active
- 2026-12-10 · A test comparing a DB `now()` value with the host clock needs tolerance on BOTH sides; run the DB-gated suite and re-run a failure in isolation before calling it flaky or real · TestAdminPetTrial `time.Since(ended) < 0` failed 1 of 8 runs (docker clock vs host) · active
- 2026-12-10 · When a helper gains a "vertical default" (e.g. BuildChecklistWithDefault), grep every caller of the old one: Meera's tool kept the old call and diverged from the Teach page · active
- 2026-12-10 · Web: a root `metadata.title.template` in web/app/layout.tsx also brands merchant storefront titles (/storefront/* lives in the same app); and any module-level client cache (e.g. connectWhatsApp `once`) must reset on SPA sign-out (Sidebar signs out with router.replace, no reload) · both found in the pet S4–S6 + polish review · active
- 2026-12-10 · Webhook handlers: an error on a lookup must return 5xx (provider retries), never fall through to the 200 ack · billing halted/cancelled ownership check `err != nil || !owns { break }` dropped events · active
- 2026-12-10 · Expand migrations on live tables: prove lock_timeout failure is atomic (hold `lock table X in access share mode` in a 2nd psql, apply the file as one `psql -c`), grep old Go SQL for unqualified uses of the new column name in joins and for `select *` scans; per-mode opt-out must be checked by the SENDING number's mode, not only the data's mode · 0062 mode-separation review · active
- 2026-12-10 · Per-mode scoping: grep every workspace-wide COUNT feeding a bot- or mode-scoped screen (e.g. CountBroadcastsSent in botStats), every interface method left mode-unaware after its last caller moved (CancelScheduledByCustomer), and the web for any removed error code string; with "no row = default mode" membership, every write that adds a row must keep the implicit default · S2b review · active
- 2026-12-11 · UI copy that says a number "keeps replying"/"is live" must use isWhatsAppConnected AND exclude `disabled` bots (HandleInbound drops disabled bots, processor.go:419); and a web type that mirrors a Go struct gains the new JSON field in lib/api.ts, not a local Pick+extra type · S4 admin mode-badge review · active
