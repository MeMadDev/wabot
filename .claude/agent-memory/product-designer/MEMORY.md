# product-designer — lessons (memory)

Format: `date · lesson · why (evidence) · status (active | promoted | mechanised)`. Cap 100 lines;
one in, one out. No product facts here: those live in `docs/kb/`. Seeded 2026-12-10.

## Lessons
- 2026-12-09 · Every feature needs its OPERATOR journey built and checked; never tell the founder to use a screen without opening the file that renders it · founder was told to "set the vertical in admin" and no admin control existed (backend only) · active
- undated · UI is production-grade (Stripe / Shopify bar): no chip grids, tag clouds or raw toggle rows as filters; dropdown filter bar, date presets + custom range · founder rejected a chip-grid filter as "rubbish UI" · active
- 2026-12 (week of 12-07) · A price, plan name or pricing sentence lives in one constant per app and is listed in `docs/kb/product/TRUTH_SOURCES.md`; rulings go to `docs/kb/decisions/LOG.md` · pet pricing copy drifted across billing, help, landing and Meera after 3 founder rulings in 4 days · active
- 2026-12 (week of 12-07) · Edit only the files the ticket owns; the orchestrator stages explicit paths; never `git add -A`, `git stash`, `git reset --hard`, `git clean` · parallel agents in one working tree overlapped on files · active
- 2026-12 (week of 12-07) · A check that cannot run is reported `BLOCKED: <reason>`, never passed and never skipped silently · a live eval could not run because the local `GEMINI_API_KEY` was the rotated dead key · active

- 2026-12-11 · Admin "Open →" links to CRM routes (`/bots/{id}`, `/api/stats`) hit workspace-scoped handlers, so they show the ADMIN's own workspace or 404; check every admin link/number against the handler's scope · admin audit F1/F9 · active
- 2026-12-11 · `next dev` refuses a 2nd server in the same `web/` dir; reuse the running one read-only and mock the API with Playwright `ctx.route` on `/api/*` · admin audit render · active

- 2026-12-11 · When an accent token is recoloured to a neutral, check every place it sits ON INK or as a dot (rail unread dot #3A3741 on ink = 1.6:1, invisible) and every shared card that passes `var(--brand)` as a per-card accent prop (bot Overview ManageCard) · pet-calm review · active
- 2026-12-11 · Hover readings from a Playwright `isMobile` context miss Tailwind v4 `hover:` (wrapped in `@media (hover:hover)`); use a desktop context for hover checks · pet-calm review · active

- 2026-12-12 · When the client names a thing in plain words ("Blank 2 in the message"), grep the Go error that refuses the same thing: the server 400 said "the header {{1}}" under a form that said "Greeting at the top"; also check the form shows the template body with the SAME numbering as the rows · campaign blanks review · active

- 2026-12-12 · A deep-link CTA's verb must be the FILLED primary where it lands (paywall "Request free trial" landed on a Pets row where that button was outlined and a buyable ₹999 "Go live" was the only filled one); also grep server error strings for a trailing "Contact support." before adding a link with the same words · pet paywall review b9be6d89 · active

## My usual mistakes (max 5)
- Specifying only the customer-visible screens and skipping the admin ones (request → grant → expiry).
- Putting an example ₹ amount for a SmartSeller plan into a spec.
- Specifying one theme or one width.

## Things I must check that are not in my checklist yet
- 2026-12-10 · A colour leak in a vertical look is usually a TOKEN, not a call site: grep the `[data-vertical=…]` block in `globals.css` (pet `--info` was lavender) and hard-coded rgba pills · pet-ux-polish review · active
- 2026-12-10 · Walk every shared card (Billing, Settings "Your products", Today) through the whole state matrix none → requested → trial → ending → ended → re-requested → active; copy written for one state leaks into the next · "We'll switch on your trial soon" showed after the trial ended; "Go live ₹999" showed to an Active Pets shop · active
- 2026-12-11 · Phone overflow is usually a responsive `grid` with no base `grid-cols-1` plus a `truncate` child (implicit `auto` track); grep for it, and measure with a harness (scrollWidth, sub-44 controls, fixed elements, viewport cut to 450px for the keyboard), not by eye · mobile audit: /pet 430px wide, pet "More" button off-screen, FABs over chat composer · active
- 2026-12-11 · Before placing a shell element ("in the header", "bottom bar"), open `Chrome.tsx`/`Sidebar.tsx` and check which widths even have that region, and list every other fixed-bottom thing (floating stack `lib/floating.ts`, pet bill dock); then check that the files a ticket owns cover every element you place · mobile-app spec: the CRM has no header at lg+, and the plan's S3/S4 file lists missed Sidebar.tsx, floating.ts, CounterLayout.tsx · active
- 2026-12-11 · Pixel-check brand icon PNGs before specifying them for a home screen or manifest (corner pixel alpha); an opaque frame around a pre-rounded square breaks on iOS · `web/app/apple-icon.png` has an off-white frame · active
- 2026-12-11 · "Too bright" is mostly a token ROLE problem, not a hex problem: count accent uses per screen at 1280 (pet /pet had 9 coral items: links, badges, FAB, duplicate CTA); to re-skin a shared screen for one vertical without touching products, add a new `:root` token whose default equals today's products value and override it only in the vertical block · pet calm spec · active
- 2026-12-11 · Read the API's label fields before judging copy: server `label:"{{n}}"` surfaced as "Value for {{1}}" in the send sheet; builder screenshots can catch a mid-transition state (Send looked disabled), so re-run the one interaction yourself · pet-templates-calm review · active
- 2026-12-11 · A shared page reused for a vertical inherits shared action labels ("Refresh Subscriptions" on a page titled Billing); grep every label that names a page against `navLabel` · pet billing review · active
- 2026-12-12 · In a full audit, run every list screen with the API forced to 500 and to empty, not only the happy mock: the error states were the weakest layer (raw "internal error", no retry, dashboard calm "all caught up" over failed data); also feed a missing price-book row (Billing fell open to a buyable "₹0/mo" All-Access) · full CRM UI audit · active
- 2026-12-12 · Audit harness hygiene: full-page PNGs at DPR 2 for ~220 jobs filled a near-full disk mid-run (ENOSPC); use JPEG q45, a TAG per pass (a re-run overwrote results.json), and mock `/api/notifications/settings` (a `[]` fallback crashed /settings to "This page couldn't load") · full CRM UI audit · active
- 2026-12-12 · Tablet tap targets: the codebase's `min-h-11 sm:min-h-0` / `h-11 sm:h-9` pattern drops controls to 29–36 px from 640 to 1023 px; measure at 768 separately from 375 · full CRM UI audit · active
- 2026-12-10 · Header type scale: compare the h1 class on vertical-owned pages vs shared pages side by side · pet pages 32px display + mono eyebrow, shared pages 24px · active
- 2026-12-12 · Builder harnesses count "filled primary" only in the scenario they wrote (owner with an active plan); re-run the TEST-state and Phase-1 price book (All-Access coming_soon) yourself: /billing had See plans + Go live both filled, and desktop still showed 4 tall coming-soon cards whose footer named the hidden All-Access · ui-audit fixes review · active
