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

- 2026-12-11 · To test real JWT auth locally, run a stdlib-only ES256 JWKS server in the scratchpad (`SUPABASE_URL=http://127.0.0.1:<port>`) and mint owner/admin/tampered tokens; launch the server with `env -i` (zsh does not word-split `$extra`, pass each var literally) · admin audit: 43 routes x 10 identities matrix proved authz without any Supabase access · active
- 2026-12-11 · A regex SQL allow-list is never a guard: test comma joins (`FROM log, other`), quoted identifiers (`"auth"."users"`), and SQL-in-a-string functions (`query_to_xml`); a READ ONLY tx stops writes, not reads · Ask-AI logs validator accepted reads of auth.users and delivery webhook tokens · active

- 2026-12-11 · When code names a DB constraint/index to map an error (e.g. `bots_one_per_mode_uq`), grep migrations for it: a guard keyed on a constraint that was deferred is dead code and the invariant is unenforced · mode-sep contract audit: ErrBotModeTaken unreachable, POST /api/bots made a 2nd bot in one mode · active
- 2026-12-11 · The shared tree can fail to build mid-audit (another agent's edit): wait-and-retry `go build` in a loop before the overlay probe, do not report FAIL for someone else's half-edit · workspace.go briefly missing AttentionItem · active

- 2026-12-11 · Any "N failures disables the device/row" counter: check which errors count. Payload-side errors (too large, bad input) driven by attacker-controlled fields (public widget `session` is unbounded) must not count against the target · notify S2a: 3 public-chat requests with a 2000-char session disabled the owner's push device (overlay probe) · active

- 2026-12-11 · Seed/import tools: `INSERT ... ON CONFLICT (id) DO NOTHING` on a GLOBAL key (bot ids are name slugs any user can pick) silently adopts another tenant's row, and every child row then lands in that tenant; demand an in-tx ownership assert after the upsert · seeddemo: a victim bot named `seeddemo-pets-<ws8>` received 132 demo messages + 28 events, and A's purge could not remove them (overlay probe) · active
- 2026-12-11 · `SET LOCAL ROLE x` is no sandbox while session_user is the app owner: any string-executing function (`ts_rewrite(tsquery, text)`, `query_to_xml`, `ts_stat`) can run `set_config('role','none',true)` and read as the owner; real isolation = a separate LOGIN role/pool. Also test self-named and forward-referenced CTEs and `FROM (a JOIN b)` against tokenizing validators · Ask-AI 0066 audit: ts_rewrite read a secret through validator + role (psql probe) · active
- 2026-12-11 · Number-change guards: check EVERY branch that skips the Meta proof (e.g. "bot already has a stored token"), the stored token proved the OLD number only · PUT /api/bots/{id} rebound to an arbitrary unbound phone_number_id with zero Graph calls (overlay probe) · active

- 2026-12-11 · An operator flag stored on a row the owner can delete (admin_paused on bots) is bypassed by delete + recreate + reconnect; also check every reader returns the flag (GetBotWithDraft did not) and that unfiltered authed routes (/api/plans, {{price.*}} tokens) do not undo a public-route filter · admin-ux audit, overlay probe · active

- 2026-12-11 · A SQL function allow-list keyed on `ident (` misses Postgres attribute notation: `(expr).fn` and `alias.fn` call fn(expr); `(('select ...')::text).ts_stat` ran SQL, reset the role and read a non-log table. Also test `cast(x as T)` / `T 'lit'` against a cast allow-list · Ask-AI re-check (overlay + e2e on SET ROLE fallback) · active
- 2026-12-11 · An admin pause on a bot is also bypassed by clearing the number (PUT phone_number_id "") and connecting it to a fresh bot; a per-row flag must lock the number too · admin-ux re-check, overlay probe · active

## My usual mistakes (max 5)
- Auditing the diff only and missing a route registered elsewhere.
- Not trying an admin screen or endpoint as a normal user.
- Printing a secret value into a report while proving a leak.

## Things I must check that are not in my checklist yet
- Admin entitlement writes vs Razorpay linkage: does an admin grant keep an old subscription id, so the old sub's cancel/halted webhook revokes the grant? (found 2026-12-10, M1 in the pre-push audit)
