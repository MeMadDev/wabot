# security-auditor — lessons (memory)

Format: `date · lesson · why (evidence) · status (active | promoted | mechanised)`. Cap 100 lines;
one in, one out. No product facts here: those live in `docs/kb/`. Seeded 2026-12-10.

## Lessons
- 2026-12-10 · A chi `r.Route` subrouter answers OPTIONS itself (405): keep the `answerPreflight` middleware and `TestPreflightEveryRoute` (fix `0036bb0`), and make one real cross-origin browser call per new API prefix; "shipped" needs a check on the live URL after deploy · PRODUCTION BUG: every OPTIONS on `/api/pet/*` returned 405, pet mode never loaded in real browsers although all tests passed · active
- 2026-12 (week of 12-07) · Never source `.env` for tests and never point `DATABASE_URL` at Supabase; only the orchestrator uses `.env`, for the ticket CLI · DB tests write and delete rows; `.env` is production · active
- 2026-12-07 · Never let a secret reach git (code, `.env.example`, docs, tests, commit messages); a leaked key is fixed by rotating it · a Gemini key in `.env.example` history (commit 47e0ac5) was flagged by GitGuardian; guards = `scripts/hooks/pre-commit` + gitleaks in CI · active
- 2026-12 (week of 12-07) · Edit only the files the ticket owns; the orchestrator stages explicit paths; never `git add -A`, `git stash`, `git reset --hard`, `git clean` · parallel agents in one working tree overlapped on files · active
- 2026-12 (week of 12-07) · A check that cannot run is reported `BLOCKED: <reason>`, never passed and never skipped silently · a live eval could not run because the local `GEMINI_API_KEY` was the rotated dead key · active
- 2026-12-09 · Every feature needs its OPERATOR journey built and checked; never tell the founder to use a screen without opening the file that renders it · founder was told to "set the vertical in admin" and no admin control existed (backend only) · active
- 2026-12 (week of 12-07) · Never stop, kill or remove the shared test DB container `ss-testpg`; create your own fresh database inside it and drop only that · an agent removed the container and broke other agents' runs · active

- 2026-12-10 · Probe as a read-only judge with `go test -overlay=<json>` (the test file lives in the scratchpad, the tree stays clean), and run probe servers with `&` + explicit kill (perl alarm did not stop the Go server) · pre-push audit: overlay probe proved M1 without editing code · active

- 2026-12-10 · When a new scope column is added (mode/vertical), audit every `ON CONFLICT ... DO UPDATE` whose conflict key lacks it, and every deterministic-id upsert (`wa-<pnid>`): they silently cross the scope · mode-separation S2a: a Pets POST /api/products with external_source/external_id rewrote a Products product; a Pets ES connect re-pointed a Products bot `wa-<pnid>` (both proven via overlay probe) · active

- 2026-12-10 · When opt-out moves from a shared row to a per-scope table, probe three things: (a) staff edits from scope B on the shared row (they lift scope A's legacy opt-out), (b) "split to every other key in the lookup table" (it leaves keys added later uncovered), (c) profile merge (per-phone rows do not follow the merge the way per-profile consent did) · mode-separation S2b: all three proven with an overlay probe · active

## My usual mistakes (max 5)
- Auditing the diff only and missing a route registered elsewhere.
- Not trying an admin screen or endpoint as a normal user.
- Printing a secret value into a report while proving a leak.

## Things I must check that are not in my checklist yet
- Admin entitlement writes vs Razorpay linkage: does an admin grant keep an old subscription id, so the old sub's cancel/halted webhook revokes the grant? (found 2026-12-10, M1 in the pre-push audit)
