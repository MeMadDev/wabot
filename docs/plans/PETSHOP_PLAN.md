# PETSHOP_PLAN — Pet shop on WhatsApp (vertical #1)

**Status:** scoped 2026-12-06 — for founder review. Dev-flow `petshop-v1` (pm-tech-lead `e52c6897`,
product-designer `45d489c7`). Follows the shared-platform rules in [CLINIC_DISCOVERY.md](CLINIC_DISCOVERY.md) §4.
**Labels:** [Verified: source] · [Assumption] · [Needs pilot]

**Founder decisions (2026-12-06):** pet shop is the first vertical (clinic second — appointments +
report sharing, no live queue). v1 = **counter bill on WhatsApp** (captures purchase history) ·
**refill reminders from an owner-set cycle per product** ("10 kg bag = 45 days") · **grooming bookings**
(customer requests → owner confirms) · **vaccination/care reminders** (no medical advice). Pet profile:
name, type (dog/cat/other), breed + birthday optional; one owner, many pets.

---

## 1. Problem, users, money

- **Problem.** A neighbourhood pet shop sells the same 10 kg bag to the same family every 4–8 weeks but
  never knows when it runs out, so the repeat order leaks to Supertails / HUFT / Amazon Subscribe & Save,
  which remind on time [Assumption]. Grooming and vaccination dates live in a diary.
- **Users.** Owner/staff at a busy counter (phone or laptop; shared login in v1) · pet parent on WhatsApp
  only (no app).
- **Money story.** One retained food customer ≈ ₹2,000–4,500 every 30–60 days [Needs pilot]. If ~40
  customers stay one extra cycle, that alone pays for the pet shop service (sold as its own product,
  separate from the ₹999 WhatsApp AI plan; price TBD after the pilot). The counter bill is the hook — it is
  how history gets captured, with no POS hardware.
- **Pilot success metrics (4 weeks/shop):** ≥ 60 % of counter sales get a WhatsApp bill · ≥ 50 % of
  billed customers opt into reminders · refill reminder → purchase within 10 days ≥ 25 % · bill ≤ 30 s ·
  opt-out < 5 % · zero wrong-pet or after-death reminders.

## 2. Journeys

**A. Counter bill (core) — target < 20 s, 4 taps.** Owner opens **New bill** → taps products from
Recent/Favourites (qty ±; price editable per line, catalogue untouched) → types the phone (returning
customer auto-fills name + pet chips; "+ Pet" quick-add) → picks payment (cash / UPI / due) → reminder
consent (see §3) → **Send bill**. Screen resets for the next customer; 8-s Undo. The sale is always
saved even if WhatsApp fails. Refill reminders are scheduled at bill time for products with a cycle.
"+ Quick item" (name + price) saves to Products so the first bill never waits on catalogue setup.

**B. Refill reminder.** Due = bill date + cycle × qty − lead days. Sent only in allowed hours, never on
the closed day. **v1 is a nudge only — no Reorder button and no order created** (founder, 2026-12-06).
Buttons: **Remind later · Stop reminders**. If the customer replies ("send one", "keep 2 ready"), it lands
in the normal WhatsApp inbox and the owner handles it like any chat. Success = the next counter bill for
that customer within 10 days of the nudge. A one-tap Reorder flow is a v2 idea if pilots ask for it.

**C. Grooming.** Customer asks on WhatsApp (next 7 days → Morning / Afternoon / Evening) or the owner
books at the counter. Reuses existing bookings (`orders.kind='booking'` + `scheduled_at`,
`migrations/0023`). Request → owner Confirm → confirmation + day-before reminder. Marking Done schedules
"grooming due" after N weeks (per pet, default 6).

**D. Care reminders.** Owner enters a due date from a **closed list** (Vaccination · Deworming · Tick &
flea · Vet check-up · Other care). Fires due − 3 days. Fixed copy: *"{pet}'s {care item} is due around
{date}, as noted by {shop}. Please check with your vet if unsure."* Never a medicine name, dose or
advice; health questions go to staff via the existing `unanswered` path (pet reply-rule pack).

### Exceptions
| Case | Behaviour |
|---|---|
| Not on WhatsApp / wrong number | Detected only after the send (async Meta error) → "Couldn't reach on WhatsApp": Retry · Edit number · Keep as paid. Bill still saved. Number read back before send ("Send to 98xxx-xx210?"). |
| Refuses reminders | Bill only; nothing scheduled. |
| STOP / "band karo" (typed) | Existing pipeline (`marketing.IsStopKeyword`) = a **full WhatsApp opt-out**: cancels everything queued and blocks future reminders **and receipts** (product-wide behaviour, decided 2026-12-07). The **"Stop reminders" button** is the reminders-only path: revokes reminders consent, bills keep sending. Counter shows "Opted out of WhatsApp" vs "Opted out of reminders". |
| Ignores reminders | One reminder per cycle; after 2 ignored cycles that product's refill goes dormant until the next bill [Needs pilot]. |
| Buys again early | New bill **replaces** the pending reminder (dedupe key). Same-day reminders for one customer are combined into one message. |
| Pet passed away | Owner taps "In memory" on the pet, **or** the customer writes it (deterministic keywords: passed away, died, nahi raha/rahi, guzar, RIP) → kind fixed reply, all that pet's reminders cancelled, birthday/marketing blocked 90 days, chat flagged "no sales follow-up". Other pets unaffected; history kept. |
| Product discontinued | Pending refills skip at send time; shown as "suggest an alternative" on Reminders. |
| Price changed | Receipts frozen at bill time (`OrderItem` snapshot, `internal/bot/orders.go`); reminders never quote a stale price. |
| Shop closed day | Per-workspace closed weekday + quiet hours → next open slot. |
| Customer types "cancel" | ⚠ "cancel" is a STOP word (`internal/marketing/optout.go:14`) — grooming flows use **buttons only**. |

## 3. WhatsApp mechanics — cost, consent, templates

- **Counter bill = business-initiated → approved UTILITY template** (receipt, no offer/upsell, no "shop
  again" line) [Verified: Meta template categorisation guidelines]. ≈ ₹0.115 each in India [secondary —
  confirm on Meta's INR rate card]. In-window utility templates are charged since 1 Oct 2026 [Verified:
  Meta pricing].
- **Refill and grooming-due reminders are most likely MARKETING** — Meta treats "buy/renew again"
  prompts as marketing "even if requested by users" [Verified: Meta guidelines]. ≈ ₹0.86 each, and
  subject to **per-user marketing limits** (error **131049** → retry once after ≥ 24 h, then "Not
  delivered — call them") [Verified: Meta per-user-limits doc]. Plan: write them as neutral notices,
  submit as utility, accept recategorisation, **budget at the marketing rate**.
- **Care-due, booking confirmation, day-before reminder → utility** [Assumption — no promo, user's own
  record].
- **Rough cost to a shop:** 300 bills × ₹0.115 + 150 reminders × ₹0.86 ≈ **₹165/month**, paid to Meta
  directly (existing `MetaBillingNote`). Every send also counts against our 10k/month quota via
  `Processor.CheckWhatsAppSend` — the worker must call it.
- **Consent** (per category, stored with who/when/source): *receipt* = handing over the number for the
  bill · *reminders* = explicit opt-in · *offers* = not in v1. STOP honoured per category and
  **re-checked at send time**. **Decided (§7):** the customer taps "Yes, remind me" themselves. Send it as a
  separate in-window question after the receipt (the bill opens no window, so: ask at the counter and
  record source='counter_verbal' until the customer replies once, then the button) — keep the receipt
  template free of buttons so it stays utility.
- **Template pack.** Templates are per WhatsApp account and today are only submitted when the owner acts
  (`internal/httpapi/automation_drafts.go` → `whatsapp.CreateTemplate`). Plan: a curated **pet template
  pack** (receipt, refill, grooming confirmed, grooming reminder, grooming due, care due), zero LLM,
  submitted in one tap from Pet settings; status synced via `ListTemplates`; each feature stays off with
  "Waiting for WhatsApp approval" until its template is approved.
- ⚠ **All Indian WhatsApp accounts must move to INR billing by 31 Dec 2026** — from 1 Jan 2027 Meta stops
  delivering from non-INR accounts [Verified: Meta pricing page]. **Affects every Phase 1 business now.**

### Customer messages (designer drafts; ≤ 3 buttons, titles ≤ 20 chars; footer "Reply STOP to stop reminders")
| Moment | English | Hinglish | Buttons | Type |
|---|---|---|---|---|
| Bill | Thanks for shopping at {1}! Bill #{2}, {3}: {4}. Total ₹{5}. | {1} se kharidari ke liye shukriya! Bill #{2}, {3}: {4}. Total ₹{5}. | Stop reminders (only if opted in) | utility |
| Refill due | Hi {1}, {2}'s {3} may be running low soon. Drop by {shop} or reply here if you need some. | Namaste {1}, {2} ka {3} jaldi khatam ho sakta hai. Zaroorat ho to {shop} aayein ya yahin reply karein. | Remind later · Stop reminders | marketing (likely) |
| Remind later | Sure — when should we remind you? | Kab yaad dilayein? | In 3 days · In a week · Don't remind | in-window |
| Grooming confirmed | ✅ {pet}'s grooming is booked for {day} at {time} at {shop}. | ✅ {pet} ki grooming {day}, {time} baje pakki. | Change time · Cancel booking | utility |
| Day before | Reminder: {pet}'s grooming is tomorrow at {time}, {shop}. | Yaad dilana: kal {time} baje {pet} ki grooming hai. | I'll come · Change time · Cancel booking | utility |
| Grooming due | It's been {n} weeks since {pet}'s last grooming at {shop}. Book a slot? | {pet} ki grooming ko {n} hafte ho gaye. Slot book karein? | Book grooming · Remind later · Stop reminders | marketing (likely) |
| Care due | {1}, {pet}'s {care item} is due around {date}, as noted by {shop}. Please check with your vet if unsure. | {pet} ka {care item} {date} ke aas-paas due hai… | Got it · Remind later · Stop reminders | utility |
| STOP | Choose what to stop: | Kya band karein? | Stop for {pet} · Stop all · Pause 1 month | in-window |
| Pet passed away | We're so sorry about {pet}. We've stopped all of {pet}'s reminders. Take care. | {pet} ke baare mein sunke bahut dukh hua. Saare reminders band kar diye hain. | — | in-window |

Template variables can't contain newlines: items join with " · ", "+N more" after 5 (≤ 600 chars).

## 4. Data model (additive; next free migration 0050)

| Migration | Change | Reuse | Shared later? |
|---|---|---|---|
| 0050_workspace_vertical | `workspaces.vertical text not null default ''` | moves identity off `bots.business_type`; empty = today's behaviour | yes |
| 0051_subjects | `subjects(id, workspace_id, customer_profile_id, kind 'pet', name, species, breed, birthday, status active/in_memory/archived, attrs jsonb, …)` | contact stays `customer_profiles` (phone) | yes (patients, members) |
| 0052_product_reorder | `products.reorder_days`, `products.reorder_lead_days` (nullable) | shared catalogue; pack sizes = separate products in v1 | generic |
| — | purchase = existing `orders` (`source='counter'`, `status='delivered'`, items jsonb, optional `subject_id` per item) | no new orders table; reminders scheduled at bill time | yes |
| 0053_scheduled_messages | generic queue: kind, category, template_key, payload, due_at, status, dedupe_key, attempts, last_error, wa_message_id; partial unique `(workspace_id, dedupe_key) where pending` | new `internal/scheduler`, no vertical knowledge | yes |
| 0054_contact_consents | `(workspace_id, customer_profile_id, category) → status, source, captured_by, captured_at` | worker checks this **and** existing STOP state | yes |
| 0055_care_items | `care_items(subject_id, label enum, due_on, repeat_days, done_at)` | pet extension | pet-only |

**Worker:** one `safego.Every` job each minute → claim due rows (`FOR UPDATE SKIP LOCKED LIMIT 50`) →
re-check consent, STOP, pet active, product active, entitlement, quota, quiet hours, closed day → send
approved template → record sent / failed / deferred (131049 → retry once after 24 h). Catches up after
Render free-tier sleep. Never calls the LLM.

**Counter bills must NOT fire order-lifecycle stages.** Creating a normal order would trigger the
"confirmed/delivered" messages in `internal/httpapi/order_lifecycle.go`; the receipt goes through a new
`order_receipt` event on the existing delivery pipeline (ledger + opt-out + window routing), and the
order is created without the other stages.

## 5. Screens

- **Pet shop nav section** (shown when `vertical='pet_shop'` + entitlement; Sidebar `locked()` pattern):
  **Today · New bill · Reminders · Grooming · Pet parents**, then shared Products, Orders, WhatsApp,
  Settings. Sticky "+ New bill" (56 px) on every `/pet/*` screen on mobile.
- **Today (vertical home at `/`):** bills today + ₹, repeat rate (90 d), nudges → repeat bills within
  10 d (30 d), Needs you (customer replies to nudges, grooming requests, couldn't-reach), grooming today, reminders today /
  this week, recent bills with delivery status.
- **Shared screens via slots only:** Customers → "Pet parents" + Pets column + Pets side panel (pet
  cards, care timeline, next dues, consent, In memory) · Products → "Refill every N days" (category
  presets Food 30 / Litter 20 / Treats 21 / Supplements 30) · Orders → Counter + pet chips ·
  Conversations → pet panel · Settings → pet settings + template-pack status.
- **Pet settings:** reminder types (refill ✓ grooming ✓ care ✓ birthday ✗), send time, quiet hours,
  refill lead days, default grooming interval, default cycles by category, max reminders per customer
  per week (2).
- **Onboarding (first bill in 2 minutes):** add 5 best-sellers or scan a price list (existing vision
  extract) → accept suggested refill cycles in one tap → send a test bill to yourself.
- Laptop keyboard flow for the counter (`/` search, Enter add, Ctrl+Enter send, U undo). Existing theme
  tokens, ≥ 44 px targets, text + colour status chips.

## 5b. Hosting — the pet shop CRM on `pets.smartseller.in` (founder, 2026-12-07)

> **Superseded 2026-12-08 (founder):** `pets.smartseller.in` is now a **landing page** on the `site/`
> Vercel project (spec: [PETS_LANDING_SPEC.md](PETS_LANDING_SPEC.md)); its Log in / Start free go to
> `app.smartseller.in`, where the CRM stays. Items 2–4 below (CORS allow-list, Supabase redirect, CRM
> Vercel domain) are therefore **not needed now**; item 1 (reserve `pets`/`clinic`) still applies. Pet CRM
> screens, when built, live on app.smartseller.in gated by vertical and match the landing's coral theme.
> Counter-bill receipts always go as an approved `ss_` UTILITY template via the scheduler queue
> (not an in-window free-form `order_receipt`) — see [PET_API.md](../reference/PET_API.md).

**One CRM codebase, host-aware — not a fork.** `pets.smartseller.in` is a second domain on the same
`web/` Vercel project as `app.smartseller.in`. On the pets host the CRM shows the pet shop shell (pet nav
section, Today home, pet branding on login/signup; signup there creates a `vertical='pet_shop'`
workspace). Everything shared keeps working unchanged on both hosts: WhatsApp bot + inbox, Brain / Daily
Brief, broadcasts, products, orders, billing, Meera. `app.smartseller.in` behaves exactly as today.

What must change (and why) — each is backward-compatible:
1. **Reserve the subdomain.** Today every `<x>.smartseller.in` is a storefront (`web/middleware.ts` +
   `web/lib/host.ts` RESERVED). Add `pets` (and `clinic` for vertical #2) to the CRM's reserved set **and**
   to `internal/website/templates.go` `reservedSlug`, so no store can claim it. ⚠ Founder check: no
   existing store already uses the slug `pets`/`clinic` (prod read needed).
2. **Backend CORS allow-list.** `Server.cors` sends ONE origin (`ADMIN_CORS_ORIGIN`). Make it a
   comma-separated allow-list that echoes the request's origin only if listed (+ `Vary: Origin`); a single
   value behaves exactly as today. Render env becomes `https://app.smartseller.in,https://pets.smartseller.in`.
3. **Supabase Auth:** add `https://pets.smartseller.in/**` to Redirect URLs (signup confirm, reset
   password). Sessions are per-domain: a user logs in on the domain they use.
4. **Vercel:** add `pets.smartseller.in` to the CRM project (an explicit domain wins over the wildcard).
5. **Links the backend sends** (`APP_BASE_URL`) — pet workspaces should get `pets.` links (later slice).

Rule: nothing pet-specific renders unless host = pets **or** `workspaces.vertical='pet_shop'`; a live-bot
regression check on `app.` is part of every slice's review.

## 6. Build order

| Slice | What | Owners | Exit |
|---|---|---|---|
| **0 · Concierge pilot** (now, no code) | 2–3 founder pet shops: log food buyers + cycles in a sheet; founder sends refill/vaccination reminders by hand; measure reply + repurchase, real cycles per bag size, consent wording, grooming cadence | founder | 4 weeks, ≥ 30 customers/shop, Hinglish copy validated |
| **1 · Foundations** | 0050, 0051, 0053, 0054; `internal/scheduler` with send-time re-checks; pet reply-rule pack; pet checklist | db → backend | live-bot gate for workspaces with no vertical; DB tests: concurrent claim, STOP at send, quiet hours, in-memory cancels all; security PASS |
| **2 · Counter bill + template pack** | pack submit/status; counter API (no lifecycle stages; `order_receipt`); New bill screen; pet quick-add; Pet parents slot | backend → frontend | pilot shop bills 20 real customers in a day; ≤ 30 s/bill; undelivered surfaced; each bill once in Orders |
| **3 · Refill reminders** | 0052; product field slot; schedule at bill time; replace on rebill; buttons; Reminders screen; 131049 | db → backend → frontend | reminder → repurchase measured on Today; zero sends to opted-out / wrong pet |
| **4 · Grooming** | confirm flow on bookings; day-before; grooming-due; Grooming screen; buttons only | backend → frontend | 2 shops run grooming from the screen for 2 weeks |
| **5 · Care reminders + Today** | 0055; care items on pet; fixed no-advice copy; vertical home | db → backend → frontend | no medical advice in transcript review; owners use Today daily |

Review gate on every slice: code-reviewer + qa-blackbox; security-auditor on slices 1–2.

**OUT of v1:** inventory/stock · pet storefront · delivery logistics · loyalty points · vet/medical
records · multi-branch · staff logins (shared `workspace_members` slice later) · POS hardware / printers /
barcode · payment links on the bill · offers/broadcasts to pet parents · per-variant cycles · birthday
offers · AI-written outbound messages.

**GST:** v1 sends a simple receipt labelled "Receipt — not a tax invoice". A GST tax invoice needs GSTIN,
HSN codes, sequential numbering per financial year and the tax split; composition dealers issue a bill of
supply; many small shops are below the threshold [Verified: CBIC CGST Rule 46]. Registered shops keep
their existing GST bill. GST invoices in v2 if pilots ask [Needs pilot].

## 7. Risks and open founder questions

**Risks:** reminders billed at the marketing rate + per-user limits (budgeted, 131049 handled) · a wrong
number sends one receipt to a stranger (number read-back; v1.1 "scan QR to get your bill" verifies the
number and opens the free window) · "cancel" is a STOP word · bills must not fire lifecycle messages ·
Render cold start delays sends by minutes (worker catches up) · DPDP consent wording needs counsel ·
building beside Phase 1 touches the live bot path (live-bot gate on every slice).

**Founder decisions (2026-12-06)**
1. **Timing:** founder said "keep developing" — build **now**, alongside Phase 1, but **dark**: every
   pet feature is behind `workspaces.vertical='pet_shop'` + the pet shop entitlement, so the live
   WhatsApp product is untouched (live-bot gate on every slice). It goes live for pilot shops only after
   the concierge pilot (Slice 0, no code) runs in parallel.
2. **Consent:** the customer's own "Yes, remind me" tap (founder "ok" — confirm once more before Slice 1).
3. **Packaging:** a **separate service / product** with its own price and entitlement (own SKU in the
   price book, "Coming soon" on the site until it ships) — not part of the ₹999 WhatsApp AI plan.
4. **Login:** a shared owner login at the counter is fine for v1.
5. **Reorder:** none in v1 — refill reminders are a **nudge only** (see Journey B).
6. **Website:** the marketing site shows **how the pet shop system will work** (the bill → nudge →
   grooming → care flow) as a clearly labelled **"Coming soon" concept** — never as live, no invented
   results or testimonials, no medical claims.

**Still open:** defaults — refill lead days 5 (designer suggested 3)? Quiet hours 10:00–20:00? Price
of the pet shop service (set after the pilot).

## Sources
- Meta — WhatsApp pricing: https://developers.facebook.com/docs/whatsapp/pricing
- Meta — template categorisation: https://developers.facebook.com/docs/whatsapp/updates-to-pricing/new-template-guidelines
- Meta — per-user marketing limits: https://developers.facebook.com/documentation/business-messaging/whatsapp/templates/marketing-templates/per-user-limits/
- WATI — error 131049: https://www.wati.io/en/blog/whatsapp-error-131049/
- whautomate — India rates: https://whautomate.com/whatsapp-business-api-pricing-india
- montymobile — INR migration: https://montymobile.com/blogs/whatsapp-business-api-pricing-in-india-inr-rates-gst-and-the-2026-currency-migration-deadline
- CBIC — CGST Rule 46: https://taxinformation.cbic.gov.in/content/html/tax_repository/gst/rules/cgst_rules/active/chapter6/rule46_v1.00.html
