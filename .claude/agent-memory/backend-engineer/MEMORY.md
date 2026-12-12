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

- 2026-12-10 · When an interface method's signature changes, add `var _ Iface = (*fake)(nil)` to every test fake reached through a runtime type assertion (`s.store.(marketing.OptOutStore)`): a stale fake compiles, the assertion quietly fails, and the guarded check (an opt-out) is skipped · S2b fix round: `lifecycleFake.ClearModeOptOut` kept 4 args, so the order-lifecycle opt-out test sent to an opted-out phone; vet stayed green · active

- 2026-12-11 · Name your test DB distinctly (`t_<epoch>_be<pid>`) and re-check it exists before a re-run; run `./...` in package order, not a hand-picked order: `TestWorkerTickEndToEnd` (bot) picks up due receipts left by httpapi tests in the same DB · my DB vanished mid-run (another agent's cleanup); running httpapi before bot made the worker test fail · active

- 2026-12-11 · The session scratchpad is SHARED by parallel agents: work in your own subfolder (`scratchpad/<ticket>/`), never reuse names like `dbname`/`server`, never `pkill -f scratchpad/...` (kills others' servers); stop only the PIDs you saved · seeddemo: my `dbname` file was overwritten by another agent and a broad pkill may have hit another agent's server · active

- 2026-12-11 · Before refusing to boot on an unset env var, prove prod has it (a header or behaviour on the live URL); and in a shared tree run Go with a private `GOCACHE` in the scratchpad · prod CORS preflight answered `Access-Control-Allow-Origin: *` (ADMIN_CORS_ORIGIN unset), so a refusal would have bricked the deploy; another agent's `go clean -cache` broke two full-suite runs with "package math is not in std" · active

- 2026-12-11 · A ConvoLog decorator must embed the concrete store (`*bot.PostgresStore`), not wrap the interface: the processor type-asserts optional interfaces on its ConvoLog (`CampaignAttributor`), so an interface-only wrapper silently drops campaign attribution; pin with `var _ bot.CampaignAttributor = decorator{}` · S2b notify hook · active

- 2026-12-11 · `safego.Group.Go` starts tasks in no fixed order: a test that needs "device queued past the deadline" must make it certain by count (more hung devices than slots), not by slice order, and assert the path ran (a `late` counter) · push permanent-errors: my first hung-fan-out test failed 10/10 runs and read as killing unrelated mutants · active

- 2026-12-11 · Check a ticket's premise against the code before "fixing" a status: the 401→400 "verify" change named the Razorpay WEBHOOKS (server-to-server, never called by the CRM); the CRM's verify endpoints already answered 400. Stop and ask instead of doing it: the orchestrator had the change reverted as needless · ticket 506b149f · active

- 2026-12-12 · A staff send meters the workspace the REQUEST resolved (`bot.SendFrom` from the loaded BotConfig), never the in-memory registry: a bot absent from the registry failed closed (500) or, listed under another workspace, metered the wrong plan; and type a test DB name from the saved file, never retype it (I ran a suite against a non-existent name) · ticket 9bc0b0a4, probe P12 reply 204 → 402 · active
- 2026-12-12 · chi v5.1.0 does NOT decode URL params: `encodeURIComponent("web:abc")` arrives as `web%3Aabc`, because Go sets RawPath and chi routes on it. Encode client path segments but keep `:` literal, or the server must PathUnescape · reviewer nit asked for plain encodeURIComponent on waId; a scratch chi probe showed it would break every web/IG chat route · active

- 2026-12-12 · When the fix lives in a file another agent holds (processor.go), verify it in a scratch tree from `git archive HEAD` plus my owned files plus the patch, not an rsync of the shared tree: the rsync copy carried another agent's half-done reply-path change, and unrelated e2e tests failed in it · ticket 968fc5c5, template quick-reply taps · active
- 2026-12-12 · A deny-list on an enum stored as free JSON (`b.Type == "quick_reply"`) misses Meta's spelling (`QUICK_REPLY`) and future types: allow-list what the send path supports · QA listed and sent a QR template the deny-list "refused" · active
- 2026-12-12 · Never run `go clean -cache` to remove a private cache: it cleans whatever GOCACHE the shell has (the shared default when not exported); delete the private folder with `rm -rf` only. And a paid one-time term is extended from the time already paid (`products.ExtendPaidTerm`), never restarted from now · ticket b5629f44: I wiped the shared default cache by mistake; QA found a quarter absorbed by a yearly payment · active

- 2026-12-12 · Adding keys to a struct covered by a byte-exact golden: a custom MarshalJSON that embeds a method-less alias keeps the old key order and appends new `omitempty` keys after the last field (an outer field with the same name as an embedded one MOVES that key to the end); and to store new data in a JSON column you cannot migrate, tag entries inside the existing array (`slot`) and split them on read · c8862268 header/link bindings, mode_golden held · active

- 2026-12-12 · "Paid ahead" must be read from a state only the owner's own action creates (`cancel_at_period_end`), never from an absence (no subscription id): a cancel-now path leaves the same shape after the refund is logged, so the cycle was credited twice; and in a shell `$(cd X && cmd $PWD/...)` expands `$PWD` after the cd: keep a saved absolute var for overlay paths · b5629f44 round 2: security P1; my first mutation loop reported every mutant as a survivor · active

- 2026-12-12 · An endpoint frozen by a byte-exact golden (`testdata/mode_golden/*.json`, never regenerated to pass) cannot gain an always-on field: gate the new field behind a query flag (`?examples=1`, pointer + omitempty) and tell the frontend; and a preview must call the send's own resolver, so mutants on the resolver fail the preview test too · c8862268 send-preview examples; `mkt_send_preview` golden held · active

- 2026-12-12 · Any byte cap on text bound for Postgres or an LLM cuts on a rune boundary (`utf8.RuneStart`/`FullRune`), and a pgx `SendBatch` outside a tx is ONE implicit transaction: one bad row (invalid UTF-8, NUL) rolls back every row in it, good ones before it included · obs.CapBody cut ₹ at 8 KB and dropped whole outbound_logs batches; probed 0 of 3 rows persisted · active

- 2026-12-12 · An upsert on a shared row is a MERGE, not a replace: distinguish absent from empty (nil vs non-nil slice survives JSON decode; keep it through cleaning), merge jsonb with `||`, treat "unknown" consent as "not stated" so a form default never lowers opted_in · ticket 0eaa0072: Add contact / CSV import wiped tags and dropped contacts out of campaign audiences · active

## Topic files
- [Price guard lessons](lessons_price_guard.md) — naming, scope widening, caps, prod replay, density (7 lessons)
- [Mutation testing lessons](lessons_mutation_testing.md) — fixtures that kill mutants, overlays, build-fail mutants (9)
- [SQL and security lessons](lessons_sql_security.md) — scope in ON CONFLICT, LLM SQL roles, indexes, URL splicing (10)

## My usual mistakes (max 5)
- Shipping an endpoint for an operator step with no screen ticket behind it.
- Adding routes without running `TestPreflightEveryRoute`, or swapping `answerPreflight` for `r.Options`.
- Reporting "tests pass" when DB-gated tests were skipped (no `DATABASE_URL`).
- Adding a store to `internal/bot` because it is the nearest big package.

## Things I must check that are not in my checklist yet
- (empty: add a line here when a review or the founder catches something new)
- 2026-12-12 · A two-sided reading fix (text before AND after an amount) needs a fixture where ONLY the second side is wrong, else the second-side mutant survives · price guard round 11, withFirm mutant survived until the ₹799-twice row · open
