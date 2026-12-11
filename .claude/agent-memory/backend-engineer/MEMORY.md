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

- 2026-12-11 · Name your test DB distinctly (`t_<epoch>_be<pid>`) and re-check it exists before a re-run; run `./...` in package order, not a hand-picked order: `TestWorkerTickEndToEnd` (bot) picks up due receipts left by httpapi tests in the same DB · my DB vanished mid-run (another agent's cleanup); running httpapi before bot made the worker test fail · active

- 2026-12-11 · A globally unique client-supplied key (push endpoint) re-registered by another account: move it only when the caller proves possession (same p256dh+auth) or is the same user, else a typed error; and RFC test vectors are fetchable (`curl rfc-editor.org/rfc/rfcNNNN.txt`), never typed from memory · S2a `internal/notify` SaveSubscription + RFC 8291 vector test · active

- 2026-12-11 · The session scratchpad is SHARED by parallel agents: work in your own subfolder (`scratchpad/<ticket>/`), never reuse names like `dbname`/`server`, never `pkill -f scratchpad/...` (kills others' servers); stop only the PIDs you saved · seeddemo: my `dbname` file was overwritten by another agent and a broad pkill may have hit another agent's server · active

- 2026-12-11 · Before refusing to boot on an unset env var, prove prod has it (a header or behaviour on the live URL); and in a shared tree run Go with a private `GOCACHE` in the scratchpad · prod CORS preflight answered `Access-Control-Allow-Origin: *` (ADMIN_CORS_ORIGIN unset), so a refusal would have bricked the deploy; another agent's `go clean -cache` broke two full-suite runs with "package math is not in std" · active

- 2026-12-11 · A DB test's fixture must set the very values the check looks for: migrated `product_pricing` already has `website` hidden at ₹0, so a "hidden price not published" test passed with the filter removed. Mutation-check every new filter test · admin-qa D6 · active

- 2026-12-11 · For LLM-generated SQL, allow-list functions and cast types (never deny-list), and a `SET LOCAL ROLE` is no backstop: `set_config('role','none',true)` inside `ts_rewrite`'s SQL string resets to the session user; only a separate LOGIN role is · security re-check B-B1 of Ask-AI; my deny-list validator accepted it · active

- 2026-12-11 · To prove a SET ROLE escape is closed, assert on a ONE-statement escape (`select set_config('role','none',true), query_to_xml('select … from bots',…)`): a plain `select from bots` is denied under SET ROLE too, so it passes with the fix disabled · Ask-AI login pool: first test survived the mutation · active

- 2026-12-11 · A mutation check must count build failures too: a mutant that leaves a var or import unused does not compile and shows "0 failing tests" like a survivor; mutate so it still compiles (`&& false`), and give overlapping guards a test only that guard catches · Ask-AI round 3: guards A/B/J first read as survivors (2 compile errors, 1 real overlap) · active

- 2026-12-11 · A ConvoLog decorator must embed the concrete store (`*bot.PostgresStore`), not wrap the interface: the processor type-asserts optional interfaces on its ConvoLog (`CampaignAttributor`), so an interface-only wrapper silently drops campaign attribution; pin with `var _ bot.CampaignAttributor = decorator{}` · S2b notify hook · active

- 2026-12-11 · A test whose expectation calls the function under test (`want := !noBodyCapturePath(p)`) survives every mutation of that function: hard-code the expected paths/values; and when validation moves into the store, fixtures with dummy keys must be written by raw SQL, not weakened validation · S2b fix round: new key check broke 4 fixtures; old requestlog test could not catch a missing no-capture path · active

- 2026-12-11 · To undo "only what X turned off" on a latest-state table, make X write only on a real flip and append a proof event in the SAME tx (shared `now()`, then `event.created_at >= row.captured_at`); and a scope mutant (drop `workspace_id=$1`) can survive on fixture ORDER alone: make the other workspace's write the older one · START restores pets reminders: M5 survived until I swapped STOP order · active
- 2026-12-11 · `safego.Group.Go` starts tasks in no fixed order: a test that needs "device queued past the deadline" must make it certain by count (more hung devices than slots), not by slice order, and assert the path ran (a `late` counter) · push permanent-errors: my first hung-fan-out test failed 10/10 runs and read as killing unrelated mutants · active

- 2026-12-11 · A scope-isolation fixture must differ from the caller on ONE key at a time (same user + other workspace, then other user + same workspace); a row that differs on both survives dropping either filter · notifications MarkRead: dropping `workspace_id=$2` survived until a same-user other-workspace row was added · active

- 2026-12-11 · Check a ticket's premise against the code before "fixing" a status: the 401→400 "verify" change named the Razorpay WEBHOOKS (server-to-server, never called by the CRM); the CRM's verify endpoints already answered 400. Stop and ask instead of doing it: the orchestrator had the change reverted as needless · ticket 506b149f · active

- 2026-12-11 · A new index is proven only by EXPLAIN ANALYZE on seeded rows: a `(bot_id, created_at) where direction='in'` index was ignored by a join + `group by workspace max()`; a per-bot `cross join lateral (select max(...))` made it a backward index-only scan (57 ms -> 2 ms), checked equal with EXCEPT · ticket cd87d867 migration 0068 · active

- 2026-12-11 · To sanitise errors in a free helper (writeErr), key on the error's TYPE (a fixed `errorString`), checked by direct assertion, not `errors.As`: a wrapped fixed message carries raw text in its outer wrapper; and a fake that embeds a nil `*bot.PostgresStore` gives every store interface offline, as long as each method the test reaches is overridden (an unseen one panics: `paymentFor` → `GetPaymentCredentials`) · ticket 6d772323, 124 5xx sites · active

- 2026-12-11 · A backstop guard behind an exactly-once mark is unreachable for new rows, so its mutant survives every new-flow test: test it on the state it exists for (rows written before the mark column, e.g. `applied_at` null) · billing fix round: `PlanSuperseded`'s ledger-cancel check survived until a pre-0069 fixture · active

- 2026-12-11 · A transaction that calls a helper store method must bind that method to the tx (`s.inTx(tx)` store with a NIL pool, so a missed method panics instead of taking a 2nd connection); prove it with N workspaces > pool size in parallel, not N calls of one workspace (a per-workspace gate hides the wedge). And `if err := f(); err != nil && false` still RUNS f: a mutant must remove the call · billing round 5: M1 wedged 30 s as intended; my first advisory-lock mutant survived for that reason · active

## My usual mistakes (max 5)
- Shipping an endpoint for an operator step with no screen ticket behind it.
- Adding routes without running `TestPreflightEveryRoute`, or swapping `answerPreflight` for `r.Options`.
- Reporting "tests pass" when DB-gated tests were skipped (no `DATABASE_URL`).
- Adding a store to `internal/bot` because it is the nearest big package.

## Things I must check that are not in my checklist yet
- (empty: add a line here when a review or the founder catches something new)
