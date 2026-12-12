# pm-tech-lead — lessons (memory)

Format: `date · lesson · why (evidence) · status (active | promoted | mechanised)`. Cap 100 lines;
one in, one out. No product facts here: those live in `docs/kb/`. Seeded 2026-12-10.

## Lessons
- 2026-12-09 · Every feature needs its OPERATOR journey built and checked; never tell the founder to use a screen without opening the file that renders it · founder was told to "set the vertical in admin" and no admin control existed (backend only) · active
- 2026-12-10 · A chi `r.Route` subrouter answers OPTIONS itself (405): keep the `answerPreflight` middleware and `TestPreflightEveryRoute` (fix `0036bb0`), and make one real cross-origin browser call per new API prefix; "shipped" needs a check on the live URL after deploy · PRODUCTION BUG: every OPTIONS on `/api/pet/*` returned 405, pet mode never loaded in real browsers although all tests passed · active
- 2026-12 (week of 12-07) · A price, plan name or pricing sentence lives in one constant per app and is listed in `docs/kb/product/TRUTH_SOURCES.md`; rulings go to `docs/kb/decisions/LOG.md` · pet pricing copy drifted across billing, help, landing and Meera after 3 founder rulings in 4 days · active
- 2026-12 (week of 12-07) · Edit only the files the ticket owns; the orchestrator stages explicit paths; never `git add -A`, `git stash`, `git reset --hard`, `git clean` · parallel agents in one working tree overlapped on files · active
- 2026-07-16 · Never default to the LLM: one batched call per action, preprocess in code, deterministic work is code, cost visible in logs · founder: "do not leave all the thing on the AI as it cost too much" · active
- undated · UI is production-grade (Stripe / Shopify bar): no chip grids, tag clouds or raw toggle rows as filters; dropdown filter bar, date presets + custom range · founder rejected a chip-grid filter as "rubbish UI" · active
- 2026-07-15 · All development goes through the dev-flow ticket board and the agent team; the main session orchestrates and does the final commit · founder directive · active
- 2026-12 (week of 12-07) · A check that cannot run is reported `BLOCKED: <reason>`, never passed and never skipped silently · a live eval could not run because the local `GEMINI_API_KEY` was the rotated dead key · active

## My usual mistakes (max 5)
- Scoping the owner's path and leaving the operator's steps as "admin will set it".
- Accepting "review passed" without checking the blockers were fixed, not argued away.
- Writing acceptance checks nobody can run.

## Things I must check that are not in my checklist yet
- 2026-12-10 · When data is split inside a workspace (modes, verticals), grep the "pick a bot" selectors too, not only list reads: `connectedBot`, `MarketingCreds`, `primaryBot`, `resolveBotForConnect`, and the reply path's `verticalFor`/`loadCatalogue`. They decide WHICH NUMBER sends and which catalogue a bot quotes · mode-separation scope: the hotel bot got pet rules from the workspace vertical, and ES connect would have re-pointed the hotel bot's number · active
- 2026-12-11 · When a ruling settles a spec-vs-plan conflict, fix the losing document in the same change · G8 phone tabs (plan line 35 vs spec §5.1) · applied
- 2026-12-11 · Before enabling any new template send path, check where the customer's quick-reply TAP goes: sends set no button payload, so the tap arrives as plain text and `Processor.Handle` drops every non-pet-prefixed template reply · pet-templates scope: "Stop reminders" / "Cancel booking" taps on pack templates would vanish · active
- 2026-12-12 · Test a brief's premise against the code before scoping on it: "only parameter-free templates" meant no media/header-var/URL-var buttons (`marketing.Template.ParameterFree`); body placeholders already worked. The real blocker was elsewhere (`IsPlatformPack` needs Meta category UTILITY, so a recategorised marketing reminder is unsendable) · reminders scope · active
- 2026-12-12 · When a plan adds a new send path, check the operator's "stop" reaches it: admin pause (`bots.admin_paused`) silences replies but the scheduler never reads it · reminders scope · active
- 2026-12-11 · A "tap opens X" bug: check whether the target page reads its URL params only on mount; a same-route `<Link>`/`router.push` keeps it mounted · inbox `?wa=` read once in `useEffect([])`, so bell taps while already on the inbox did nothing · active
