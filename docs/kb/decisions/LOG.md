# Decision log — founder decisions, one line each

Append-only. Format: `date · decision · who · supersedes · link`. The newest line on a topic is
the current one. Plans link here instead of carrying "this section wins" notes. Seeded 2026-12-10
from `CLAUDE.md`, `HANDOFF.md`, the plans and the founder's feedback notes; dates are as recorded
there ("undated" where the source has none).

## Product and pricing
- 2026-06-26 · SmartSeller is the Business Growth OS: SmartSeller does the work, the owner stays in control, AI is not the pitch · founder · supersedes the "WhatsApp bot" framing · `MANIFESTO.md`
- 2026-07-11 · Custom domains are deferred; when built they are included in the paid Website plan · founder · — · `docs/plans/WEBSITE_DOMAINS_LANDING_PLAN.md`
- 2026-07-15 (ship date) · Monthly plan = Razorpay autopay; longer terms are one-time payments; cancel takes effect at cycle end · founder · — · `docs/kb/features/billing-quota.md`
- 2026-07 (day not recorded) · New connectors need the founder's pick first: present the menu, build only what is chosen · founder · — · `docs/plans/WHATSAPP_PILLAR_BACKLOG.md`
- 2026-11-21 · Phase 1 = launch WhatsApp AI only, to the first 100 businesses, on Render + Supabase free plans; AWS + RDS afterwards; other products "Coming soon", never hidden · founder · supersedes the five-pillar launch · `docs/plans/PHASE1_LAUNCH.md`
- 2026-11-21 · Real WhatsApp messages only for a live workspace (paid, or admin-granted free); test chat is free · founder · — · `docs/plans/PHASE1_LAUNCH.md` §4.2
- 2026-11-21 · 10,000 messages a month included; extra packs of 1,000 for ₹100; at the limit the bot stops replying · founder · — · `docs/kb/product/TRUTH_SOURCES.md` §2
- by 2026-12-06 · WhatsApp AI price: ₹999 a month (autopay) · ₹2,499 for 3 months · ₹8,999 for a year; the price book stores plan totals · founder · supersedes the ₹99-per-product and All-Access pricing · `docs/kb/product/TRUTH_SOURCES.md` §1
- 2026-12-06 · New direction: personalised vertical systems on a shared foundation; pet shop first, clinic second (appointments + reports, no live queue) · founder · — · `docs/plans/PETSHOP_PLAN.md`, `docs/plans/CLINIC_DISCOVERY.md`
- 2026-12-06 · Pet shop is its own SKU (`pet_shop`) with its own price and entitlement; All-Access does not grant it · founder · — · `docs/plans/PETSHOP_PLAN.md`
- 2026-12-09 · Pets: one CRM; pet mode = `workspaces.vertical`; signup from the pets site sets the look only; tools unlock on an admin grant; "one plan = the WhatsApp AI price" · founder · supersedes 2026-12-06 (separate price) · `docs/plans/PET_MODE_PLAN.md`
- 2026-12-10 · SmartSeller Pets is a separate product with ONE price that includes WhatsApp replies; the price is not published (no ₹ for Pets, never ₹0); a live `pet_shop` entitlement counts as a live WhatsApp plan · founder · supersedes 2026-12-09 ("one plan = WhatsApp AI price") · `docs/plans/PET_TRIAL_PLAN.md` §8
- 2026-12-10 · Pets free trial: the owner requests it in the CRM; the admin grants it and picks the length (15 days / 1 month / custom); every feature included · founder · supersedes the mailto pilot request · `docs/plans/PET_TRIAL_PLAN.md`
- 2026-12-10 · A workspace runs exactly one mode at a time (products, pets, later clinic); the admin sets it; a per-user switch between two products is a later idea, not built · founder · — · `docs/kb/product/PRODUCT.md`

- 2026-12-11 · Mobile app v1 = installable PWA of the CRM on app.smartseller.in with Web Push; no Play/App Store app in Phase 1 (Play first, organisation account, when 20+ live businesses ask; Apple only if iPhone owners are a real share) · founder ("go with your recommended defaults") · — · `docs/plans/MOBILE_APP_PLAN.md` §0 D1/D7
- 2026-12-11 · Push defaults: ON = customer waiting (bot couldn't answer, photo/voice note, paused chat written to), new order from chat, hot lead, complaint, bot stopped (max once a day); OFF = every message (owner can turn on). Lock screen = customer name + first line (owner can switch to name only). Quiet hours 22:00–08:00 IST on by default with an 08:00 summary; orders wait for the summary too · founder · — · `docs/plans/MOBILE_APP_PLAN.md` §0 D2–D4
- 2026-12-11 · A customer's START to the Pets number after a STOP also turns their reminders consent back on, but only when that STOP turned it off (a never-asked customer stays "not asked"; their own "Stop reminders" tap stays off); staff re-subscribe in the CRM still leaves reminders consent alone · founder · extends 2026-12-10 (START lifts the WhatsApp opt-out only) · `internal/bot/scheduler_worker_store.go` (restoreRemindersOnStartTx)
- 2026-12-11 · START does NOT re-create reminders that were cancelled when the customer sent STOP; it only turns reminders consent back on (new reminders follow from then on) · founder · confirms 2026-12-11 START line above · `internal/bot/scheduler_worker_store.go`
- 2026-12-11 · Mobile app and notifications are included in every plan and the Pets trial; no new SKU or price. Home-screen name "SmartSeller", one icon for both modes. Not announced on smartseller.in until checked live on a real Android phone and a real iPhone · founder · — · `docs/plans/MOBILE_APP_PLAN.md` §0 D5/D6/D8
- 2026-12-11 · Phone tabs, products mode = Home · Inbox · Leads · Customers · More; Orders is the first item in More. Pet phone top bar drops the New bill pill (Bill tab replaces it) · pm-tech-lead (spec G8, within founder D1 scope) · supersedes MOBILE_APP_PLAN §1 item 3 tab list · `docs/plans/MOBILE_APP_UI_SPEC.md` §5.1

## How we build
- 2026-07-05 · The CRM is light theme by default, with a dark toggle · founder · supersedes the dark-only shell · `.claude/rules/web.md`
- 2026-07-15 · All development goes through the dev-flow ticket board and the agent team; the main session orchestrates and does the final commit · founder · — · `CLAUDE.md`
- 2026-07-16 · Token-frugal design: never default to the LLM; deterministic work is code · founder · — · `docs/reference/TOKENS.md`
- undated · Commit messages carry no co-author or AI footer · founder · — · `CLAUDE.md`
- undated · UI must be production-grade (Stripe / Shopify bar); chip grids and raw toggles are rejected · founder · — · `.claude/rules/web.md`
- 2026-12-07 · Never let a secret reach git; scan before every commit and push; rotate a leaked key · founder · — · `docs/kb/code/GOTCHAS.md`
- 2026-12-09 · Never tell the founder to use a control without checking it exists; a missing control means the feature is incomplete: build it · founder · — · `.claude/skills/operator-journey/SKILL.md`
- 2026-12-10 · Team system approved ("do it"): slim `CLAUDE.md`, `HANDOFF.md` becomes a pointer, content moved not deleted (Q1 yes); file ownership per ticket by default, a worktree only on overlap (Q4); growth team not now; Bash guard script written, wired by the orchestrator after review · founder · — · `docs/plans/TEAM_SYSTEM_PLAN.md`

## Platform facts (events, not decisions)
- 2026-07-15 · Meta App Review approved (WhatsApp Tech Provider); the nav/route "Meta-review freeze" is over.
- 2026-12-06 · Platform Razorpay keys set on Render and a live payment tested.
- 2026-12-09 · The leaked Gemini key was rotated; the old key is dead.
- 2026-12-10 · A workspace has one active mode at a time ('' Products, pet_shop Pets, later clinic) in workspaces.vertical; each mode keeps its own bots (chats, leads, knowledge), products, categories, orders, broadcast templates/campaigns; switching mode only changes what the CRM shows and deletes nothing; billing, entitlements and the message quota stay per workspace; the inactive mode's live number keeps replying; STOP opt-out is per mode (per number); a customer opts back in by replying START to that number or by staff in the CRM; only the admin switches a workspace between modes, except that a brand-new signup from the Pets landing with no Products data yet opens straight in Pets; one customer record per phone, tagged by mode · founder · supersedes PET_MODE_PLAN "pet mode = look + menu over shared data"
- 2026-12-11 · Message templates in the inbox: past WhatsApp's 24-hour window a chat sends approved templates only, and free text is refused before any send; sending a template from a chat marks it handled and pauses the AI on that chat; pet reminder templates are submitted to Meta only when reminders ship; the refill-reminder sample is filed as MARKETING (Meta's "buy again" rule) and the other pet samples as UTILITY · founder
- 2026-12-11 · A message template sent from a chat (utility or marketing) may go to any customer who has messaged that bot's number before and has not sent STOP; no separate marketing opt-in is required for these one-to-one sends (campaigns still go only to opted-in contacts) · founder
- 2026-12-12 · Opening a chat does not change "Needs reply"; each chat gets a **Mark handled** button that clears it (and the count) without sending anything or pausing the AI · founder
- 2026-12-12 · A paid one-time term (3 months, a year) bought while the same product is already paid extends from the paid end, never from today; paid-ahead time is capped at 24 months beyond today (`products.PaidAheadMonths`); a cancelled monthly cycle counts as paid time only when the owner cancelled it at cycle end (a cycle cancelled now and refunded does not) · founder (confirmed 2026-12-13) · supersedes "a new term starts at payment"
- 2026-12-13 · A contact import where the owner ticks "they agreed to messages" raises contacts at "unknown" to opted-in; it never lowers anyone, and a contact who sent STOP is never turned back on by a save or an import · founder
- 2026-12-13 · "Not interested" and a typed "Cancel" do not unsubscribe a customer; STOP words (English, Hindi, buttons) do, and a bare "nahi chahiye" unsubscribes only within 72 h of a campaign send in the same mode · founder
