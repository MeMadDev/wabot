# db-architect — lessons (memory)

Format: `date · lesson · why (evidence) · status (active | promoted | mechanised)`. Cap 100 lines;
one in, one out. No product facts here: those live in `docs/kb/`. Seeded 2026-12-10.

## Lessons
- 2026-12 (week of 12-07) · Never stop, kill or remove the shared test DB container `ss-testpg`; create your own fresh database inside it and drop only that · an agent removed the container and broke other agents' runs · active
- 2026-12 (week of 12-07) · Never source `.env` for tests and never point `DATABASE_URL` at Supabase; only the orchestrator uses `.env`, for the ticket CLI · DB tests write and delete rows; `.env` is production · active
- 2026-12 (week of 12-07) · Edit only the files the ticket owns; the orchestrator stages explicit paths; never `git add -A`, `git stash`, `git reset --hard`, `git clean` · parallel agents in one working tree overlapped on files · active
- 2026-12-07 · Never let a secret reach git (code, `.env.example`, docs, tests, commit messages); a leaked key is fixed by rotating it · a Gemini key in `.env.example` history (commit 47e0ac5) was flagged by GitGuardian; guards = `scripts/hooks/pre-commit` + gitleaks in CI · active
- undated · Commit messages carry no co-author or AI footer · founder rejected a commit for it · active
- 2026-12 (week of 12-07) · A check that cannot run is reported `BLOCKED: <reason>`, never passed and never skipped silently · a live eval could not run because the local `GEMINI_API_KEY` was the rotated dead key · active
- 2026-12-09 · Every feature needs its OPERATOR journey built and checked; never tell the founder to use a screen without opening the file that renders it · founder was told to "set the vertical in admin" and no admin control existed (backend only) · active

- 2026-12-10 · An expand migration shipped before its code slice has a deploy gap of DAYS, not minutes: cover old-code inserts with the right default or a narrow trigger, and test a first-apply backfill in a scratch DB the test creates (the shared test DB has already run Migrate) · 0062 mode separation: old counter bills would have landed in Products · active
- 2026-12-11 · Before adding a unique index, grep test fixtures AND in-flight code for inserts that seed 2+ rows of the new key, not just prod data · 0063 bots_one_per_mode_uq broke 4 DB tests + a parallel builder's "create 2nd bot in Pets" test · active
- 2026-12-11 · A new "done/applied" marker column on a live table needs a backfill from existing proof (a row still linking the id, a ledger row), else null reads "never happened" and old retries re-run · 0069 billing_intents.applied_at review · active

- 2026-12-11 · A partial index (`where col = 'x'`) is invisible to a query that binds the value as `$n`: pgx caches statements, and the generic plan can't prove the predicate, so it seq-scans. Inline the literal; EXPLAIN with `plan_cache_mode=force_generic_plan` · 0069 PlanSuperseded `b.outcome = $4` · active
- 2026-12-11 · A backfill that sets a semantic label (applied vs discarded) must tell the proofs apart: "we cancelled its subscription" is true for both an applied-then-replaced and a discarded duplicate · 0069 adjustment-only matches stamped 'applied' · active

## My usual mistakes (max 5)
- Taking a migration number without checking uncommitted files and `docs/kb/STATE.md`.
- Editing an applied migration instead of adding a new file.
- Saying "migrates cleanly" without pasting a clean-boot run.

## Things I must check that are not in my checklist yet
- (empty: add a line here when a review or the founder catches something new)
