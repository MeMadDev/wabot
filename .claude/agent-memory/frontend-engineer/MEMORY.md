# frontend-engineer — lessons (memory)

Format: `date · lesson · why (evidence) · status (active | promoted | mechanised)`. Cap 100 lines;
one in, one out. No product facts here: those live in `docs/kb/`. Seeded 2026-12-10.

## Lessons
- 2026-12-09 · Every feature needs its OPERATOR journey built and checked; never tell the founder to use a screen without opening the file that renders it · founder was told to "set the vertical in admin" and no admin control existed (backend only) · active
- 2026-12-10 · A chi `r.Route` subrouter answers OPTIONS itself (405): keep the `answerPreflight` middleware and `TestPreflightEveryRoute` (fix `0036bb0`), and make one real cross-origin browser call per new API prefix; "shipped" needs a check on the live URL after deploy · PRODUCTION BUG: every OPTIONS on `/api/pet/*` returned 405, pet mode never loaded in real browsers although all tests passed · active
- undated · UI is production-grade (Stripe / Shopify bar): no chip grids, tag clouds or raw toggle rows as filters; dropdown filter bar, date presets + custom range · founder rejected a chip-grid filter as "rubbish UI" · active
- 2026-12 (week of 12-07) · A price, plan name or pricing sentence lives in one constant per app and is listed in `docs/kb/product/TRUTH_SOURCES.md`; rulings go to `docs/kb/decisions/LOG.md` · pet pricing copy drifted across billing, help, landing and Meera after 3 founder rulings in 4 days · active
- 2026-12 (week of 12-07) · Edit only the files the ticket owns; the orchestrator stages explicit paths; never `git add -A`, `git stash`, `git reset --hard`, `git clean` · parallel agents in one working tree overlapped on files · active
- 2026-12-07 · Never let a secret reach git (code, `.env.example`, docs, tests, commit messages); a leaked key is fixed by rotating it · a Gemini key in `.env.example` history (commit 47e0ac5) was flagged by GitGuardian; guards = `scripts/hooks/pre-commit` + gitleaks in CI · active
- undated · Commit messages carry no co-author or AI footer · founder rejected a commit for it · active
- 2026-12 (week of 12-07) · A check that cannot run is reported `BLOCKED: <reason>`, never passed and never skipped silently · a live eval could not run because the local `GEMINI_API_KEY` was the rotated dead key · active

- 2026-12-11 · Desktop-unchanged claims: build a baseline in the same private copy (`git show HEAD:web/<f>` over the owned files), screenshot the same routes, pixel-diff with PIL; only live clocks may differ · S4 tabs: 12/15 identical, 3 diffs were the inbox "You're replying · 13h 21m" countdown · active

- 2026-12-11 · A new `:root` token block must sit BEFORE the `[data-vertical="pet_shop"]` block in globals.css: `:root` and `[data-vertical]` on <html> have equal specificity, so a later `:root` default silently beats the pet value. Prove "products unchanged" with a per-element getComputedStyle dump diffed against a HEAD build plus a second HEAD run (separates noise: the chat photo shimmer differs run to run) · pet-calm S1: 24/24 products screens 0 style diffs · active

## My usual mistakes (max 5)
- Building against an endpoint without one real browser call to the real backend.
- Typing a price or a pricing sentence into a component instead of importing the constant.
- Checking one theme or one width, then writing "works".
- Adding a screen and not adding its row to `docs/kb/product/SURFACES.md`.

## Things I must check that are not in my checklist yet
- A grid with no `grid-cols-*` sizes its implicit track to content: a `truncate` child then overflows at 375 px. Use `grid-cols-1` + `min-w-0` (2026-12-10, /products cards were 6 px too wide; found by measuring, not by eye).
- Tailwind v4 only generates class names written out whole in source: `lg:${x}` template strings silently produce no CSS. Keep full literals in a constant (2026-12-10, pet floating buttons).
- Before writing Meera chips or help copy, grep `internal/assistant/kb*.md` for what she actually knows (kb_pets.md is appended for pet workspaces) (2026-12-10, nearly shipped generic chips).
- A sidebar group that auto-opens can never fit 1440×800 with a pinned footer button: measure item bottoms vs `innerHeight`, and move sub-pages into in-page tabs when needed (2026-12-10, pet WhatsApp group).
- Admin "revoke" that deletes a row makes the owner look brand-new ("Try free"); check the owner's screen for every admin action (2026-12-10).
- Browser-checking `next dev` without real auth: open it on `localhost` (127.0.0.1 never hydrates: Next 16 dev-origin block, page stuck on "Loading…"); seed a fake `sb-<ref>-auth-token` in localStorage and FULFIL (not abort) Supabase calls, or the dev overlay covers the page (2026-12-10, S3 mode-separation).
- A status chip must not claim more than the data proves: without the backend's `whatsapp_live` a connected, unpaused bot is "Number connected", not "Replying" (2026-12-11, FE-4: an ended Pets trial still read "Replying"). Feature-detect a not-yet-shipped endpoint by 404/405 (`endpointMissing`) and keep the page working without it.
- Parallel builders on one feature: reuse the other group's exported helpers (FE-3 `doNowRows`/`attentionRows`) instead of a local copy, and re-run `tsc` after each contract message; feed synthetic B2 items through their builders so copy stays single-source (2026-12-11, admin FE-2: local copies went stale within an hour).
- Disk is tight on this machine: a private `next dev` copy fills it (ENOSPC stops every Bash call); delete the copy's `.next` after each build (2026-12-11).
- Admin screens without a real admin login: `npm i playwright-core` in the scratchpad, launch the cached `~/Library/Caches/ms-playwright/chromium_headless_shell-*` binary via `executablePath`, fulfil every API call with typed shapes (a `{}` for `/usage` crashes WhatsAppUsageCard) (2026-12-11, S4 admin confirms).
- Typing an endpoint the backend is still building: read the Go struct's json tags (grep the new file) before naming fields, even when told to mark them optional. Guessed names (`number`, `count`) were copied by two parallel builders and broke the build when the real contract (`whatsapp_number`, `failed`) landed (2026-12-11, admin FE-0).
- Phone back button for an in-page view (chat thread): `window.history.pushState({...}, "", url)` is safe in Next 16 (it patches pushState and copies `__NA`); a raw state without `__NA` makes Next RELOAD on popstate. Listen to `popstate` yourself (2026-12-11, FE-2 chat thread).
- Playwright `innerText` returns CSS-transformed text (an `uppercase` table header reads "MESSAGES"): match text case-insensitively, and target buttons by row (`locator("tr",{hasText})`) not `.first()` when the list is sorted (2026-12-11, admin CR fixes: three false FAILs).
- A gate that waits on a promise (auth, is_admin) must render a visible loading state AND time out to an error with Try again; `req()` awaits `supabase.auth.getSession()` first, which can stall behind another tab's auth lock. Fault-inject the hard load (hang / 500 / lock held) with Playwright route mocks, never only the happy path (2026-12-11, live /admin was blank: AdminOnly returned an empty div with no timeout, and a 500 read as "Admin access only").
- A private build copy: a symlinked `node_modules` breaks Turbopack ("points out of the filesystem root"); use `cp -Rc` (APFS clone, near-zero disk) and delete it with `.next` after (2026-12-11).
- Web push locally: `AUTH_DISABLED=dev` leaves no owner id (owner-scoped routes answer 401); run the server with `SUPABASE_URL` at the scratchpad JWKS stub (`scratchpad/jwks/jwksrv <tokens.json>`, :8094) and seed `sb-127-auth-token`. Chrome for Testing subscribes at `jmt17.google.com` (not `fcm.googleapis.com`) and never shows a real FCM push: prove the worker with CDP `ServiceWorker.deliverPushMessage` + a synthetic `NotificationEvent`, where `client.focus()` throws without a real tap, so never let focus gate navigation (2026-12-11, mobile S3).
- A same-origin path guard must reject every char <= 0x20 and every backslash before `new URL()`: URL parsing strips tab/newline, so `"/\t/evil.com"` became `//evil.com` past a `startsWith("//")` check. One helper (`web/lib/appPath.ts`) + its `sw.js` twin, proven by a vector script (2026-12-11, S3 security FIX-FIRST).
- A long list (20 rows) rendered as stacked label/value mini-cards at 390 px is a wall: use one line per row (title over time, badge right) and keep mini-cards for short lists; and an equal-width `table-fixed` wraps status pills into two lines, use auto layout (2026-12-11, S5 admin notifications card, seen only in screenshots).
