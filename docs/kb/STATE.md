# STATE — what is live, in flight, blocked

verified: 2026-12-10 · Rewritten, never appended (skill `kb-update`). History: `docs/archive/HANDOFF_HISTORY.md`.

## Current program
**Phase 1: launch WhatsApp AI only, to the first 100 businesses, on Render + Supabase free plans**
(AWS + RDS afterwards). Checklist: `docs/plans/PHASE1_LAUNCH.md`. Alongside it, the **pet-shop
pilot (SmartSeller Pets)**, dev-flow `petshop-v1`: `docs/plans/PET_TRIAL_PLAN.md` (§8 wins) and
`docs/plans/PET_MODE_PLAN.md`. Next vertical: clinic (`docs/plans/CLINIC_DISCOVERY.md`), not started.

## Live on `main` (last commit 45d8478)
- WhatsApp AI: bot replies, inbox with take-over, leads, broadcasts, order updates, one-click
  Embedded Signup (Meta App Review approved 2026-07-15, Tech Provider).
- Go-live gate + quota + billing (platform Razorpay live-tested 2026-12-06); Teach your bot; Meera in the CRM.
- Pet mode S0–S3 (pet look and menu, Counter bill, Today, Customers & pets, Reminders, receipt
  settings); admin Pet shop card (pet mode on/off, pet tools grant/active/revoke); pets landing
  with the founder's vet-clinic hero video.

## Built but not sold in Phase 1 ("Coming soon", never hidden)
Website builder + storefronts · Reviews · Instagram (App Review not submitted) · Connector
(`/connector` locked) · Marketing/Ads · the Brain (advises on WhatsApp only) · Rank on Google
(unmerged branch `rank-on-google`).

## In flight — uncommitted in the shared tree (NOT shipped; check the code before citing)
- Pets signup/login look, `web/components/VerticalBootstrap.tsx`, Billing "SmartSeller Pets" row
  (`web/components/pets/PetToolsPlanRow.tsx`), pet help (`web/lib/help/pet-shop.tsx`).
- Meera pet knowledge (`internal/assistant/kb_pets.md`).
- Admin users pet filter + pilot health (`web/components/admin/PetPilotHealth.tsx`).
- Receipt-only template submit; pet bot no-medical-advice rule (`internal/bot/reply_rules.go`, `internal/bot/vertical_rules.go`).
- S6 trial request + timed free trial: migration `0060_trial_requests.sql`,
  `internal/httpapi/pet_trial.go`, `internal/trial/`, the owner form
  `web/components/pets/TrialRequestForm.tsx` and the admin card's Start / Extend / End trial /
  Decline buttons. Being edited on 2026-12-10; on `main` the card only has Turn on/off, Grant
  trial (setup state `test`), Make active, Revoke (`product/SURFACES.md` §3).
- Admin hardening: the server refuses to start without `SUPABASE_URL` unless `AUTH_DISABLED=dev`.
- Team system Phase 0 + 1 (this KB, skills, rules, agent memory): `docs/plans/TEAM_SYSTEM_PLAN.md`.

## Fixed production bug, and a trap in the shared tree (2026-12-10)
Every OPTIONS on `/api/pet/*` returned 405 (chi subrouter). Fixed on `main` in `0036bb0`: preflight
is router middleware (`answerPreflight`) plus `TestPreflightEveryRoute`; live check 2026-12-10 = 204.
**The shared working tree still holds the pre-fix `internal/httpapi/{cors,admin,public}.go` and
shows `cors_preflight_test.go` as deleted: staging those paths as they are would undo the fix.**

## Blocked on the founder
- Local `GEMINI_API_KEY` is the rotated dead key (reported 2026-12-10): live evals are BLOCKED
  until the new key is in the local `.env`.
- Pets price (not published; needed for the "Pets payable" slice, PET_TRIAL_PLAN §6).
- Instagram App Review · Vercel primary domain → `smartseller.in` · `docs/plans/COPY_RECOMMENDATIONS.md` picks.
- Live gate never run: a real second WhatsApp number end to end (PHASE1_LAUNCH §5).
- Hooks: `.claude/hooks/guard-bash.sh` is written, not wired (orchestrator reviews it first).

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

## Migrations
- Latest: **0064** (`migrations/0064_contact_optout_events.sql`: append-only opt-out / re-subscribe audit, dev `mode-separation` S2b). **0063** (`0063_mode_separation_contract.sql`, uncommitted: mode-separation contract step, `docs/plans/MODE_SEPARATION_SCHEMA.md` §6 steps 1, 3, 4, 5 + pet_pack re-stamp; step 2 (one bot per mode) deferred to a founder decision; step 6 (drop the `vertical` defaults) deferred, needs its own file) fills its reserved slot: on an existing DB it applies after 0064. Reserved and written (uncommitted, 2026-12-11): **0065** (`0065_notifications.sql`, mobile-app push: `push_subscriptions`, `notification_settings`, `notifications`), **0066** (`0066_logs_reader_role.sql`, read-only `logs_reader` role for admin Ask-AI), **0067** (`0067_bots_admin_paused.sql`, `bots.admin_paused` so an admin pause survives owner saves and reconnects). **Next free: 0068.**
- Reserved: **0052** (product_reorder), **0055** (care_items) for later pet slices.
  `rank-on-google` (unmerged) owns **0040/0041**; its 0041 duplicates 0049 — drop it when merging.
- 0021 is unused. Two files share 0006 (both apply; leave them). Never edit 0043 / 0044.

## Live bindings and accounts
- `smartseller-assistant` (**Meera**, our own sales bot; also the site widget) lives in the
  reviewer account `smartseller.service@gmail.com`. Its `phone_number_id` rotates: read it from
  the DB. Never run `cmd/syncbots` on it. Never seed test data into that account.
- `sahil-garments` is bound to a real number. Any bot with a `phone_number_id` is live: no
  unsolicited sends without the founder's go-ahead. One number = one bot.
- Test account: `memadmax0309@gmail.com` (recorded as the "Noida Selon" workspace; the 2026-12-06
  QA data sits in a "Hotel Royal Orbit" workspace on the same account — which name is current is unverified).
- Only the admin account is a real user; other data is disposable test data. Backend `https://wabot-2v0w.onrender.com` (sleeps when idle; pinged every 10 min) · CRM
  `https://app.smartseller.in` · site `https://smartseller.in` · pets landing `https://pets.smartseller.in`.
