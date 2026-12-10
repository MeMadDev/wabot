# backend-engineer — lessons (memory)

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
- undated · Commit messages carry no co-author or AI footer · founder rejected a commit for it · active
- 2026-07-16 · Never default to the LLM: one batched call per action, preprocess in code, deterministic work is code, cost visible in logs · founder: "do not leave all the thing on the AI as it cost too much" · active
- undated · Money is integer paise in code; never raw paise in an LLM prompt (format rupees in code first) · the Brain shipped a 100× "₹45,000 day" bug this way · active
- 2026-12-10 · Never compare a DB `now()` timestamp with the app clock without skew (or stamp with the DB clock); and a lookup ERROR in a webhook returns 500 (Razorpay retries), only "not ours" acks 200 · flaky TestAdminPetTrial + TestSettleCounterBillConcurrent; halted/cancelled events were silently acked on DB errors · active
- undated · One handler per path: two handlers on `GET /api/products` built green while `/billing` read the wrong data; boot the server and curl the real endpoint · `docs/reference/TEST.md` · active
- 2026-12-10 · For a cross-cutting filter (mode separation), capture a golden JSON test on the UNCHANGED code first, then mutation-check the new tests (disable the filter, watch them fail) · S2a: goldens held byte-identical; disabling the bot mode gate failed 12 asserts, widening MarketingCreds failed the receipt check · active
- 2026-12-10 · Before blaming the DB pool for slow requests, compare client time with server-side `request_logs.latency_ms` and Supavisor `pg_stat_activity.backend_start`: if the handler time is small and every app connection is new, the process cold-booted (Render free spin-down), not the pool · 12–17 s stalls had handler ≤271 ms; all conns started 12:20:07 with no deploy · active
- 2026-12-10 · An `ON CONFLICT … DO UPDATE` on a key wider than the scope you mean (global bot id, per-workspace external key) needs a `DO UPDATE … WHERE <same scope>` plus a no-row check (RowsAffected / ErrNoRows → explicit error); without it a write lands on, or silently skips, another mode's or workspace's row and still returns 200 · S2a security review F1/F2/F5 · active

- 2026-12-10 · A SQL-fragment helper that takes a column (`profileInModeSQL`) must get a table-qualified column: a bare name inside its `exists (select … from t2 where t2.col = col)` binds to the subquery's own column and matches every row · S2b: Pets contacts leaked into the Products contacts list; build, vet and goldens were green, and only a dual-mode test that read the other mode caught it · active

- 2026-12-10 · When an interface method's signature changes, add `var _ Iface = (*fake)(nil)` to every test fake reached through a runtime type assertion (`s.store.(marketing.OptOutStore)`): a stale fake compiles, the assertion quietly fails, and the guarded check (an opt-out) is skipped · S2b fix round: `lifecycleFake.ClearModeOptOut` kept 4 args, so the order-lifecycle opt-out test sent to an opted-out phone; vet stayed green · active

## My usual mistakes (max 5)
- Shipping an endpoint for an operator step with no screen ticket behind it.
- Adding routes without running `TestPreflightEveryRoute`, or swapping `answerPreflight` for `r.Options`.
- Reporting "tests pass" when DB-gated tests were skipped (no `DATABASE_URL`).
- Adding a store to `internal/bot` because it is the nearest big package.

## Things I must check that are not in my checklist yet
- (empty: add a line here when a review or the founder catches something new)
