# SmartSeller Pets — separate product, request-a-trial, admin timed free trial (S6)

Dev-flow `petshop-v1`, scope ticket 543e0fdf (pm-tech-lead, 2026-12-10). Supersedes the 12-09 "one plan = WhatsApp price" ruling in PET_MODE_PLAN.md.

## 0. Founder decisions (2026-12-10)
- SmartSeller Pets is a **separate product with its own price**. **One price: the Pets price includes WhatsApp AI** (a pet shop never pays WhatsApp AI + Pets). Price not published yet: no ₹ amounts on any screen, never ₹0.
- **Free trial:** the owner **requests** it in the CRM; the **admin grants** it from the admin panel and **picks the length** (15 days / 1 month / custom). The trial **includes every feature** — receipts really send.
- Admin decides which CRM a user opens (vertical) and what access they have.

## 1. Decisions
- **A1 Representation:** trial = `workspace_products` row `state='active'`, `period='trial'`, `current_period_end=X`. No new state; every send gate already keys on active/past_due, so no gate changes.
- **A2 Expiry:** existing hourly `ProcessLapses` sweeper, one change: trial rows go **straight to `canceled`** at the end date (never `past_due`, no RenewBanner). Row keeps `period='trial'` + end date so "Trial ended on <date>" is derivable. Non-trial lapses unchanged.
- **A3 WhatsApp during trial:** "Start free trial" also writes a `whatsapp` trial row for the same window **only when** the workspace has no `whatsapp`/`all_access` row in active/past_due, or its `whatsapp` row is itself `period='trial'` (extend). A paid or admin-lifetime row is never touched. Consequence: when the trial ends, a shop on trial WhatsApp has its bot stop replying — hence the days-left banner.
- **A4 `test` state:** stays in the backend (existing pilots). On the admin card it becomes a secondary "Setup only (nothing sends)"; owner-facing name "Setup mode". "Trial" means one thing: the timed free trial.
- **B1 Requests:** new table `trial_requests` (generic, clinic reuses it), not the Tasks board.
- **B2 Admin grant:** one atomic server endpoint (grant + WhatsApp rule + pet mode + request approved + ledger).
- **C1 Billing:** revert the WhatsApp plan rename ("SmartSeller Pets plan" → stays "WhatsApp AI"); `PetToolsPlanRow` is the Pets product row. Checkout keeps refusing `pet_shop` until the "Pets payable" slice.

## 2. Data model — migration `0060_trial_requests.sql` (db-architect)
```
trial_requests(
  id uuid pk default gen_random_uuid(),
  workspace_id uuid not null references workspaces(id) on delete cascade,
  sku text not null default 'pet_shop',
  shop_name text not null, city text not null, whatsapp_phone text not null, note text not null default '',
  requested_by text not null default '',
  status text not null default 'open' check (status in ('open','approved','declined')),
  trial_days int, resolved_by text not null default '', resolved_at timestamptz,
  created_at timestamptz not null default now())
unique index trial_requests_one_open on (workspace_id, sku) where status='open'
index on (status, created_at desc)
```
Additive + idempotent. Every grant/extend/end writes a `billing_events` row `kind='adjustment'`, `period='trial'`.

## 3. API
Errors `{"error","code"}`; bodies via `decodePet` (64 KB cap).

**Owner** (inside `requireWorkspace`, outside `requirePetShop`):
- `GET /api/pet/status` adds `period` ("" | "trial") and `ends_at` (RFC3339 | "") — no extra query.
- `GET /api/pet/trial-request` → `{"request": null | {id,status,shop_name,city,whatsapp_phone,note,created_at}}` (latest).
- `POST /api/pet/trial-request` `{shop_name, city, whatsapp_phone, note?}` → 201 `{"request":{…}}`. Does not change the vertical. Errors: 400 `invalid`, 409 `request_open` (carries the request), 409 `already_on`, 429 `rate_limited`, 413 `request_too_large`.
  Limits: shop_name 1–80, city 1–60, note ≤500, whole tags dropped, control chars removed, whitespace collapsed; phone normalised + Indian-mobile check (`petshop.ReceiptPhoneOK`); limiter 3/hour/workspace + 10/hour/IP; one OPEN request per workspace+sku (once an admin answers it or ends the trial the owner may ask again at once); 403 `not_pet_shop` unless workspaces.vertical = pet_shop (2026-12-10).

**Admin** (platform-admin group):
- `GET /api/admin/trial-requests?status=open` → `{"requests":[{id,workspace_id,owner_id,owner_email,shop_name,city,whatsapp_phone,note,status,created_at}],"open_count":n}`
- `POST /api/admin/workspaces/{wsID}/pet/trial` `{"days":1..90,"pet_mode":true}` — start or extend, one transaction: pet_shop → active/trial/end (23:59:59 IST on today+days; repeat call replaces the end); whatsapp per A3; if pet_mode and vertical '' → pet_shop; open request → approved (+trial_days); ledger rows. Response `{"pet_tools":"active","period":"trial","ends_at":"…","whatsapp":"trial_granted|already_live|trial_extended","vertical":"pet_shop"}`. Errors 400 `invalid`, 404 `not_found`, 409 `vertical_conflict`, 409 `paid_plan`.
- `DELETE /api/admin/workspaces/{wsID}/pet/trial` — end now (pet_shop canceled, end=now; whatsapp canceled only if its period='trial'). 204.
- `POST /api/admin/trial-requests/{id}/decline` → 204.
- `GET /api/admin/users` rows add `pet_trial_ends_at`, `pet_request_at`.
- `GET /api/admin/workspaces/{wsID}/pet` adds `period`, `ends_at`, `open_request`.

## 4. UI copy (no ₹ amounts; never ₹0)
**Owner — Early access card (replaces the mailto):**
- No request: eyebrow "FREE TRIAL"; H1 "Try SmartSeller Pets free"; body "Counter bills on WhatsApp, pet profiles and reminders. Tell us about your shop and we'll switch on a free trial with every feature. No payment needed." Form: Shop name · City · WhatsApp number · Anything we should know? (optional). Button "Request free trial".
- Request open: "REQUEST SENT" / "We've got your request" / "Request sent on {date}. We'll switch on your free trial soon. Your WhatsApp setup works meanwhile." Buttons Set up WhatsApp / Open WhatsApp.
- Trial ended (canceled + period trial): "TRIAL ENDED" / "Your free trial ended on {date}" / "Your bills are in Orders and your customers are saved. Pet tools are switched off for now. Talk to us to keep going." Buttons "Ask for more time" (reopens the form) · "Talk to us".
- Canceled, not a trial: keep "Your pilot has ended".
- Form errors: invalid → "Check the WhatsApp number — 10 digits starting with 6–9."; rate_limited → "You've already asked today. We'll get back to you soon."; network → "Couldn't send your request. Check your internet and try again."

**Owner — banner (active + period trial):** >5 days: "Free trial — every feature is on until {date}." · ≤5 days (warning): "Your free trial ends on {date} ({n} days left). After that, receipts stop. Talk to us to keep going." · `test`: title "Setup mode", "Bills save and customers are added. Receipts start when your free trial begins."

**Owner — Billing `PetToolsPlanRow`** (title "SmartSeller Pets"): none → pill "Free trial available", "A separate product. Try every feature free first." → Request free trial · open → "Request sent", "Request sent on {date}. We'll switch on your trial soon." · trial → "Free trial", "Every feature is on until {date}. Receipts go out on WhatsApp." · test → "Setup mode" · ended → "Trial ended", "Your free trial ended on {date}. Your bills and customers are saved." → Talk to us.
Pricing note (one constant): "SmartSeller Pets is a separate product with one price that includes WhatsApp replies. We'll share the price before your free trial ends. Nothing is charged without your say-so."
`MySubscription`: hide the `pet_shop` card; a WhatsApp row with period 'trial' shows badge "Free trial", "Free trial · ends {date}", button "Pick a plan" (never "Renew").

**Other surfaces:** landing pricing (site/lib/pets.ts ~604-624): keep WhatsApp AI plan cards; remove the pet-tools "includes" bullet; note under cards "SmartSeller Pets (counter bills, pet profiles, reminders) is a separate product with one price that includes WhatsApp replies. Ask for a free trial inside the app. We share its price before you pay anything." Help (web/lib/help/pet-shop.tsx) and Meera (internal/assistant/kb_pets.md) use the same story: separate product, request free trial, every feature incl. receipts, end date on /billing, "Setup mode" = bills save but receipts don't go, price not announced — never quote an amount.

**Admin — PetShopAdminCard:** header note "Separate product · free trial by admin". Request box when open: "Trial requested {date} — {shop}, {city} · {phone} · "{note}"" + Start 15-day trial · Start 1-month trial · Custom… (1–90) · Decline. Without a request the same Start buttons replace "Grant trial". Success: "Free trial on until {date}. Pet mode on. WhatsApp: {included in the trial | already live — not changed}." On trial: badge "Free trial · ends {date} ({n} days left)"; Extend… · End trial now (confirm: "End the trial now? Pet tools lock and, if WhatsApp was part of the trial, the bot stops replying. Data is kept."). Ended: "Trial ended {date}". Secondary: "Setup only (nothing sends)" (test); "Make active" stays. Helper: "Free trial: every feature, receipts send. WhatsApp AI is included for the trial if the shop has no live WhatsApp plan. A paid plan is never changed. Meta's message fees are billed to the shop's own WhatsApp account."
**Admin — users list + nav:** waiting = open request OR pet-mode without tools; chips "Pet · requested trial", "Pet · trial till {date}", "Pet · trial ended"; count badge on "Users" from `open_count`.

## 5. Acceptance criteria
- Trial grant on a `test`-WhatsApp workspace → receipts not blocked (given number + template). Paid WhatsApp row stays byte-identical (period, end, Razorpay ids).
- After end date + one sweep: both trial rows canceled, pet routes 404, no `past_due` ever. Non-trial lapse behaviour unchanged.
- Purchase during the trial yields a normal paid row. Second request → 409; 4th in an hour → 429. Non-admin on admin routes → 403.
- Non-pet workspace Billing + nav pixel-identical. No "₹0", raw "pet_shop" or "Renew" for a trial. "Request sent on <date>" survives reload. One-click 15-day trial updates the badge without reload.

## 6. Deferred — "Pets payable" slice
Founder sets the `pet_shop` price + flips it live; remove the checkout refusal; `pet_shop` entitlement satisfies the WhatsApp live-plan checks (one price); price cards; trial→paid CTA; autopay cancel path; trial-ending notice to the owner; migration path for a shop already paying WhatsApp AI.

## 7. Risks
- Bot stops at trial end for shops on trial WhatsApp (banner + admin Extend are the only v1 warnings).
- Trial clock burns during Meta setup (number connect, template approval) — default to 1 month, or start after `receipts_ready`.
- Razorpay webhook matches by workspace+sku, not subscription id — a late event from an old subscription could flip a trial WhatsApp row; harden (ignore events whose subscription id differs from the row's).
- `/public/plans` serves the placeholder `pet_shop` price — not rendered, but readable.

## 8. ADDENDUM (2026-12-10, after the "one price" ruling) — THIS SECTION WINS over §1 A3, §3 trial endpoints and §4 pricing copy
**A live `pet_shop` row counts as a live WhatsApp plan.** The trial is ONE row (`pet_shop`, active, period 'trial', end date); no `whatsapp` trial row is ever written, and a paid/admin `whatsapp` row is never touched.
- Go: one source `products.Satisfies(sku) []SKU` — `whatsapp → [whatsapp, all_access, pet_shop]` — used at `entitledTo` (internal/bot/entitlements_store.go ~181), `whatsAppAllowanceAt` and `UnlivenedConnectedBots` (internal/bot/quota_store.go ~22, ~258), and Meera's plan lookup (internal/httpapi/assistant.go ~224). Quota stays per workspace (10,000/month + packs). All-Access still does NOT grant `pet_shop`.
- `POST /api/admin/workspaces/{wsID}/pet/trial` writes only `pet_shop` (+ pet mode, request approved, ledger); response `whatsapp` is informational: `"own_plan"` (a live whatsapp/all_access row exists) or `"covered_by_trial"`. `DELETE` cancels only `pet_shop`.
- Behaviour: "Make active" on `pet_shop` also makes WhatsApp live (no separate WhatsApp grant needed).
- Extra acceptance: a workspace with only a `pet_shop` trial row passes `CheckWhatsAppSend`, the bot replies and receipts queue; a workspace with no `pet_shop` row behaves byte-identically; after the trial sweep with no `whatsapp` row, sends return `ErrWhatsAppNotLive`.
- Web: "WhatsApp live" = whatsapp | all_access | pet_shop live (grep for direct `ents.whatsapp` reads: billing page, Sidebar, configStatus).

**Pet-mode Billing page (price not published):** My subscription shows a "SmartSeller Pets" row (trial: badge "Free trial", "Every feature, WhatsApp replies included · ends {date}", no Renew; ended: "Trial ended", "Ended on {date}"). Plans header: "SmartSeller Pets starts with a free trial. Its price isn't out yet." Card 1 SmartSeller Pets (sub-line "Counter bills on WhatsApp, pet profiles, reminders and WhatsApp replies. One price for everything."): none → "Free trial available" / "Try every feature free. No payment needed." / Request free trial · open → "Request sent" · trial → "Free trial" / "Everything is on until {date}, including WhatsApp replies and receipts." / New bill · test → "Setup mode" / "Bills save. Receipts start when your free trial begins." / Open Counter bill · ended → "Trial ended" / Talk to us. Footnote (the one pricing constant): "SmartSeller Pets will have one price that includes WhatsApp replies. The price isn't published yet. We'll tell you before your trial ends, and nothing is charged without your say-so." Card 2 WhatsApp AI (real price, name "WhatsApp AI", line "WhatsApp replies only, without the pet-shop tools."; during a Pets trial status "Included in your free trial until {date}", buy button secondary).

**Copy:** Early access (no request): "Counter bills on WhatsApp, pet profiles, reminders and WhatsApp replies. Tell us about your shop and we'll switch on a free trial with every feature. No payment needed." Banner >5 days: "Free trial — everything is on until {date}, including WhatsApp replies." ≤5 days: "Your free trial ends on {date} ({n} days left). After that, pet tools and WhatsApp replies stop. Talk to us to keep going." (drop "and WhatsApp replies" if the shop has its own live WhatsApp plan). Landing: title "SmartSeller Pets: one price, WhatsApp replies included."; sub "The Pets price isn't published yet, so you start with a free trial. Want WhatsApp replies only? Those plans are below."; note "SmartSeller Pets (counter bills, pet profiles, reminders, plus WhatsApp replies) is one product with one price. Ask for a free trial inside the app. We share the price before you pay anything." Help: "SmartSeller Pets is its own product: counter bills, WhatsApp receipts, pet profiles, reminders and WhatsApp replies, for one price. The price isn't published yet. Tap **Request free trial** and we switch on a free trial with every feature." Meera kb: "**Free trial:** SmartSeller Pets is its own product. One price covers the pet tools and WhatsApp replies. The owner taps "Request free trial" on a pet screen or on `/billing`; SmartSeller switches on a free trial with every feature, including WhatsApp replies and receipts, until the date shown on `/billing`. "Setup mode" = bills save but receipts don't go yet. **Price:** not published yet. Never quote an amount for Pets and never say it is free forever; say the team shares the price before the trial ends. WhatsApp AI on its own (replies only) is on `/billing`." Admin helper: "Free trial: every feature, including WhatsApp replies and receipts, until the end date. The shop's own WhatsApp plan, if any, is never changed. Meta's message fees are billed to the shop's own WhatsApp account."

**Later ("Pets payable"):** at Pets purchase a monthly WhatsApp autopay is scheduled to cancel at cycle end; one-time WhatsApp terms run out naturally (credit rule = founder decision, not promised in copy); no refunds, no deletion of `whatsapp` rows. Before shipping the gate change: read prod `workspace_products where sku='pet_shop'` — every active row gains WhatsApp-live on deploy.
