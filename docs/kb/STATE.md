# STATE — what is live, in flight, blocked

verified: 2026-12-12 · Rewritten, never appended (skill `kb-update`). History: `docs/archive/HANDOFF_HISTORY.md`.

## Current program
**Phase 1: launch WhatsApp AI only, to the first 100 businesses, on Render + Supabase free plans**
(AWS + RDS afterwards). Checklist: `docs/plans/PHASE1_LAUNCH.md`. Alongside it, the **pet-shop
pilot (SmartSeller Pets)**, dev-flow `petshop-v1`: `docs/plans/PET_TRIAL_PLAN.md` (§8 wins) and
`docs/plans/PET_MODE_PLAN.md`. Next vertical: clinic (`docs/plans/CLINIC_DISCOVERY.md`), not started.

## Live on `main` (last commit 3abcce8, deployed 2026-12-12)
- WhatsApp AI: bot replies, inbox with take-over, leads, broadcasts, order updates, one-click
  Embedded Signup (Meta App Review approved 2026-07-15, Tech Provider).
- Go-live gate + quota + billing (platform Razorpay live-tested 2026-12-06); Teach your bot (business
  type locked for Pets bots); Meera in the CRM.
- Pet mode (Counter bill, Today, Customers & pets, Reminders, receipts), pets signup look, S6 trial
  request + timed free trial (admin Start / Extend / End / Decline), mode separation (per-mode
  STOP/START; a customer's START restores reminders their STOP turned off).
- Reworked admin panel (Today "Needs you", business page tabs, admin pause `bots.admin_paused`,
  per-business Notifications card); admin gate never blank.
- Mobile app (dev-flow `mobile-app`, S0–S5): installable CRM (manifest, service worker), phone
  bottom tabs + top bar, bell + notification list, Settings → Notifications, owner push server
  side (dormant until VAPID keys are set, see Blocked). S6 = real-phone live gate, not run.
- Demo data seeder (`cmd/seeddemo`) on the test account.
- 2026-12-12 (dev `products-qa-fixes`): reply **price guard** (`internal/bot/price_*.go`; a reply may
  quote only the named item's catalogue price or the owner's own figure, otherwise one corrected
  retry then a hold line + owner flag on the Leads page) · STOP/opt-out understood in Hindi and on
  buttons (`internal/langdetect`, `processor_optout*.go`; bare "nahi chahiye" opts out only within
  72 h of a campaign send in the same mode) · campaigns: every blank filled from the contact with a
  fallback, Review & send shows who gets what, skipped recipients counted apart from failed
  (0070) · contacts: save/import merge tags and details (cap 30, `null` deletes a detail, consent
  never lowered or lifted by a save) · billing: paid term extends from the paid end (24-month cap) ·
  logs: bodies cut on a character boundary.

## Built but not sold in Phase 1 ("Coming soon", never hidden)
Website builder + storefronts · Reviews · Instagram (App Review not submitted) · Connector
(`/connector` locked) · Marketing/Ads · the Brain (advises on WhatsApp only) · Rank on Google
(unmerged branch `rank-on-google`).

## In flight — uncommitted in the shared tree
- Nothing from the mobile / pets / admin work. Other sessions may hold uncommitted files: check
  `git status` before citing anything not on `main`.

## Fixed production bug (2026-12-10)
Every OPTIONS on `/api/pet/*` returned 405 (chi subrouter). Fixed in `0036bb0`: preflight is router
middleware (`answerPreflight`) plus `TestPreflightEveryRoute`.

## Blocked on the founder
- Render/Vercel settings (runbook §4.5, §4.6): `ADMIN_CORS_ORIGIN`, the Supabase `logs_reader`
  login + `LOGS_DATABASE_URL` (admin Ask-the-logs), the VAPID push keys (push stays off until set).
- Mobile S6 live gate: a real push on a real Android phone and a real iPhone; not announced on
  smartseller.in until it passes (decisions LOG 2026-12-11).
- Open product question: staff can note a counter "yes" while a never-asked customer is stopped
  (sends stay blocked). (START not re-creating cancelled reminders: confirmed, LOG 2026-12-11.)
- Local `GEMINI_API_KEY` is the rotated dead key: the local live-eval suites are BLOCKED until a new
  key is in `.env` (the price guard was checked on the live Test chat with the real model instead).
- Decisions to confirm (2026-12-12): an attested contact import raises "unknown" to opted-in;
  bare "nahi chahiye" opts out only after a recent campaign; "not interested" and typed Cancel do
  not opt out; pet billing hides the WhatsApp card unless held.
- Pets price (not published). Instagram App Review · Vercel primary domain → `smartseller.in`.
- Live gate never run: a real second WhatsApp number end to end (PHASE1_LAUNCH §5).
- Hooks: `.claude/hooks/guard-bash.sh` is committed, not wired in settings.

## Open follow-ups (max 15; older ones go to the ticket board)
1. Brain: WhatsApp-lane complaint card; no-freebie draft goal.
2. Customer 360 timeline: include complaints.
3. Promo audiences exclude open complainers.
4. Meera: workspace-wide counts in tools; enforce the time budget and max tools in code.
5. 409 on converting a complaint to an order; validate image URLs on bulk/import; rate-limit `POST /api/uploads`.
6. Re-run the hotel QA on the live test account after the next deploy.
7. Site audit 2026-11-21: stale JSON-LD price, `#` footer links, 4-URL sitemap, slow API responses.
8. Message-limit numbers are typed in five copy files (`product/TRUTH_SOURCES.md` §2): needs a ticket.
9. Five shipped plans stay in `docs/plans/` because code comments cite them; `DOCS_INDEX.md` and
   others link to plans now in `docs/archive/` (list: `docs/archive/README.md`).
10. Team system Phase 2: `team-steward`, `code-reviewer` on the ticket roster, `scripts/kb-check.sh`, hook wiring.
11. Mobile: counter bill in phone landscape leaves ~135 px of bill (spec-compliant, cramped).
12. Admin: one-bot-per-mode index (founder decision); ADMIN_UX D1–D10.
13. Price guard: accept a correct multi-item total without per-item parts (1baf87bc); residuals + live eval (89118d2a).
14. Contacts: "remove detail" control in the CRM (fef2a4e4); clear a name + consent-import audit row (c76556c3); deterministic 30-column cut (7ac7a96e).
15. Campaigns: Meera's recent_campaigns lacks skipped; paused template status (42f852f6).

## Migrations
- Latest: **0070** (`migrations/0070_campaign_skipped_count.sql`: `marketing_campaigns.skipped_count`, recipients a campaign refused before calling Meta, kept by the send path; ticket d2507ad1). Before it: **0069** (`migrations/0069_billing_intent_applied.sql`: `billing_intents.applied_at` + `outcome` (applied | discarded) + backfill of checkouts settled before it (linked = applied, cancel-only = discarded): a plan checkout applies exactly once, only an applied one supersedes an older one; ticket a60d4a06). Before it: **0068** (`migrations/0068_messages_admin_indexes.sql`: partial indexes on `messages`: `(bot_id, created_at)` for inbound rows, `(created_at)` for failed rows, admin activity / "Needs you" queries, dev `demo-data-mobile-qa`). Before it: **0064** (`migrations/0064_contact_optout_events.sql`: append-only opt-out / re-subscribe audit, dev `mode-separation` S2b). **0063** (`0063_mode_separation_contract.sql`: mode-separation contract step, `docs/plans/MODE_SEPARATION_SCHEMA.md` §6 steps 1, 3, 4, 5 + pet_pack re-stamp; step 2 (one bot per mode) deferred to a founder decision; step 6 (drop the `vertical` defaults) deferred, needs its own file) fills its reserved slot: on an existing DB it applies after 0064. On `main`: **0065** (`0065_notifications.sql`, mobile-app push: `push_subscriptions`, `notification_settings`, `notifications`), **0066** (`0066_logs_reader_role.sql`, read-only `logs_reader` role for admin Ask-AI), **0067** (`0067_bots_admin_paused.sql`, `bots.admin_paused` so an admin pause survives owner saves and reconnects). **Next free: 0071.**
- Reserved: **0052** (product_reorder), **0055** (care_items) for later pet slices.
  `rank-on-google` (unmerged) owns **0040/0041**; its 0041 duplicates 0049 — drop it when merging.
- 0021 is unused. Two files share 0006 (both apply; leave them). Never edit 0043 / 0044.

## Live bindings and accounts
- `smartseller-assistant` (**Meera**, our own sales bot; also the site widget) lives in the
  reviewer account `smartseller.service@gmail.com`. Its `phone_number_id` rotates: read it from
  the DB. Never run `cmd/syncbots` on it. Never seed test data into that account.
- `sahil-garments` is bound to a real number. Any bot with a `phone_number_id` is live: no
  unsolicited sends without the founder's go-ahead. One number = one bot.
- Test account: `memadmax0309@gmail.com`; live screens 2026-12-11 show the pet workspace "Paw Shop"
  (bots `hotel-royal-orbit`, `seeddemo-pets-c4b0deb6`), filled by `cmd/seeddemo`.
- Only the admin account is a real user; other data is disposable test data. Backend `https://wabot-2v0w.onrender.com` (sleeps when idle; pinged every 10 min) · CRM
  `https://app.smartseller.in` · site `https://smartseller.in` · pets landing `https://pets.smartseller.in`.
