# Reminders with placeholders, template suggestions, grow/manage ideas: plan

Status: **scoped 2026-12-12 by pm-tech-lead, for founder review. Nothing is built until the founder
approves the decisions in §0.** Program: SmartSeller Pets pilot (`docs/kb/STATE.md`), PETSHOP_PLAN
slices 3–5. Founder ask (overnight): "see how reminder template and placeholder works, template
suggestion, what more helps the owner manage or grow the business".

North Star: refill reminders move **repeat purchase** and **customer lifetime value** (the pet-shop
money story, PETSHOP_PLAN §1); dues and suggestions move **revenue** and **operational efficiency**.
Every item below is zero LLM tokens.

---

## 0. Founder decisions (yes/no)

| # | Question | Recommendation |
|---|---|---|
| D1 | File the **refill** and **grooming-due** pack templates with Meta as **MARKETING** from the start (and let the sender accept a MARKETING pack row only for those two purposes), instead of filing them as UTILITY and hoping Meta does not recategorise them? | **Yes.** Today a recategorised pack row becomes unsendable (§1.2 blocker B2), and you already ruled the refill sample MARKETING (LOG 2026-12-11). Budget ≈ ₹0.86 per refill nudge, paid by the shop to Meta. |
| D2 | During the pilot, **hold reminders for the owner's approval**: each morning the Reminders screen shows "Ready to send (N)", and one tap sends them all (with Skip per row)? A setting "Send automatically from now on" turns approval off. | **Yes**, approval on by default for pilot shops. Owners stay in control; it is also our safety net while copy and cycles are new. |
| D3 | Cap reminders at **2 per customer per 7 days** (all reminder types together; the excess waits for next week)? | **Yes** (PETSHOP_PLAN §5 default). |
| D4 | **Grooming-due reuses the refill machinery**: a *service* product such as "Full grooming" gets "Remind again after N days"; a bill line for it schedules the grooming-due reminder. Booking confirmation and day-before reminders wait for a grooming booking flow (later)? | **Yes.** No new table, ships with refill. |
| D5 | When the bill line has no pet and the customer has several pets, use **"your pet" / "aapke pet"** in the message instead of skipping the reminder? | **Yes.** With exactly one active pet we use its name. |
| D6 | "Remind later" = **remind again in 7 days**, one time only, with a fixed acknowledgement (no follow-up question with 3 choices)? | **Yes.** Fewer messages, no in-window list to build. |
| D7 | Refill lead days default **3** (the designer's number) rather than 5? | **Yes, 3**, editable per shop. |
| D8 | After **2 ignored refill reminders** for the same product, stop that product's refill for that customer until their next bill? | **Yes** (PETSHOP_PLAN §2 exceptions). |
| D9 | When the admin pauses a business (`bots.admin_paused`), **hold its reminders and receipts too**? Today the scheduler ignores admin pause (`internal/bot/scheduler_worker_store.go` has no `admin_paused` check). | **Yes.** An operator "stop" should stop every send. |
| D10 | Allow a **payment-due nudge** (idea G2): the owner sends a UTILITY "₹X is pending for bill #Y" template to customers whose counter bill is marked due? | **Yes**, owner-initiated only, never automatic. |
| D11 | Keep **pet birthday messages out** (PETSHOP_PLAN "OUT of v1")? | **Yes, keep out** until refill results are in. |
| D12 | Before the reminder pack is submitted, a native Hindi/Hinglish speaker checks the Hinglish bodies (they are frozen once Meta approves them)? Who? | **Yes**; founder names the person. |

---

## 1. Reminders end to end today

### 1.1 What exists (on `main`)
| Piece | Where |
|---|---|
| Generic queue `scheduled_messages` (status pending/sending/sent/failed/deferred/cancelled, dedupe per customer) | `migrations/0053_scheduled_messages.sql:36-67`, `internal/scheduler/scheduler.go:40-104` |
| Worker: claim → send-time re-checks (entitlement, voided, consent, phone, STOP, pet active, dedupe 1 h, send window, quota) → send → one outcome per row; 131049 retried once after 24 h | `internal/scheduler/worker.go:237-441` |
| Reminders consent is strict (explicit grant needed); receipts are implied | `worker.go:125-128`, `worker.go:339-341` |
| Send window 10:00–20:00 IST + closed weekday | `migrations/0056_workspace_send_windows.sql`, `/settings` → `PetSettingsCard.tsx` |
| Template sender **with body placeholders** | `internal/scheduler/sender.go:55-82` |
| Pet pack: receipt + refill / grooming ×3 / care templates, EN + Hinglish, all filed UTILITY; only receipt is submittable | `internal/petshop/templates.go:30-32`, `:84-126`, `:137` |
| Consent buttons `pet:remind:yes/no/stop` on the in-window "Want reminders?" question, recorded only when the tap replies to our message (incl. a scheduled row's wamid) | `internal/petshop/petshop.go:97-101`, `internal/bot/pet_consent_tap.go:35-110` |
| Pets (`subjects`, with `birthday`, status active/in_memory/archived) | `migrations/0051_subjects.sql:31-48` |
| Producer: **only the counter-bill receipt**, enqueued in the bill's transaction | `internal/bot/counter_bill_store.go:166-174` |
| Owner screen: `/pet/reminders` shows consent buckets + "Not asked yet"; the three reminder types are "Coming soon" cards | `web/app/pet/reminders/page.tsx:23-27` |
| Operator: receipts readiness + 7-day outcomes on the admin business page | `web/components/admin/PetPilotHealth.tsx`, `internal/bot/pet_pilot_store.go:31` |
| Owner sample templates (5, incl. refill and vaccination) and chat template send past 24 h | `internal/petshop/samples.go:68-89`, `internal/httpapi/conversation_templates.go:172,233`, `web/components/chats/TemplateSendSheet.tsx` |

### 1.2 Correction: placeholders already work; these are the real blockers
"Parameter-free" in `marketing.Template.ParameterFree` (`internal/marketing/templates.go:169-187`)
means **no media header, no header `{{1}}`, no dynamic-URL or copy-code button**. Body placeholders
are supported: the sender takes `{"body_params":[…]}` and checks the count against the body
(`sender.go:66-77`); the live receipt sends 5 of them (`counter_bill_store_test.go:30-31`). So
customer / pet / product / date / shop placeholders need no sender change. What blocks reminders:

| # | Blocker | Evidence |
|---|---|---|
| B1 | **No producer.** Nothing enqueues refill, grooming or care rows. | only `counter_bill_store.go:166-174` enqueues |
| B2 | **A recategorised pack row is unsendable.** A reserved `ss_` key resolves only to a pack row that is UTILITY by us **and** by Meta. Meta will likely file refill and grooming-due as MARKETING ("buy again"), and then the worker fails every row with `template_unavailable`. | `marketing/templates.go:136-139`, `sender.go:92-95` |
| B3 | **Quick-reply taps on reminders are lost.** `whatsapp.TemplateMessage` has no quick-reply payloads (`internal/whatsapp/templates.go:160-170`; only URL and copy-code button components, `:200-206`). Meta then echoes the button **text** ("Stop reminders") as the payload, and `Processor.Handle` drops every template tap whose id lacks the `pet:` prefix (`internal/bot/processor.go:399-403`, working-tree numbering; another session has uncommitted edits in this file). So "Stop reminders" on a reminder would do nothing: a consent bug, not only a UX gap. | as cited |
| B4 | **Only three tap meanings exist** (`pet:remind:yes/no/stop`); "Remind later", "Got it" have no handler. | `petshop/petshop.go:97-101` |
| B5 | **No source data**: no refill cycle on products (0052 reserved, unwritten), no care items (0055 reserved, unwritten), no grooming bookings in pet mode. | `grep reorder_days|care_items` finds only migration comments |
| B6 | **No frequency cap.** The only dedupe is the same key within 1 h. | `worker.go:32`, `:365-373` |
| B7 | **No owner approval step**: the worker sends whatever is due. | `worker.go:237-266`; status check in `0053:47-48` |
| B8 | **Admin pause does not hold scheduled sends** (D9). | no `admin_paused` read in `scheduler_worker_store.go` |
| B9 | Pack submission allow-list is receipt only. | `petshop/templates.go:30-32` |

### 1.3 Where each placeholder value comes from, and what happens when it is missing
Values are resolved by code when the row is queued and frozen in `payload.body_params` (the receipt
model). The held-for-approval screen shows the final text, so a stale value is visible before it goes.

| Placeholder | Source | Missing value |
|---|---|---|
| Customer name | `customer_profiles.name` (bill name, else WhatsApp push name, `processor.go` `resolveCustomerName`) | "there" (EN) / "ji" (Hinglish): "Hi there," / "Namaste ji," |
| Pet name | bill line `SubjectID` (`counter_bill_store.go:36,247`); else the customer's only active pet; care: the pet the item belongs to | "your pet" / "aapke pet" (D5) |
| Product | bill line name (snapshot at bill time) | never missing (a line always has a name) |
| Date (care) | `care_items.due_on`, formatted "15 Dec" in code | never missing (required field) |
| Weeks (grooming-due) | product's repeat days ÷ 7, rounded | never missing |
| Shop | workspace business name | **do not queue**; Today and the admin card show "Add your shop name" (same rule receipts already enforce in `PetPilotHealth.tsx:70`) |

Every value passes `marketing.CheckTemplateParams` rules (`internal/marketing/inbox.go:62-105`: no
newline, tab, hidden character, `{{…}}`, > 4 spaces) before it is queued; a product name that fails
is cleaned (newlines → spaces), never sent raw.

### 1.4 Owner control
- **Approve before send (D2):** new rows land as `held` when the shop's "Review reminders before
  they go" is on. `/pet/reminders` → "Ready to send (N)" → **Send all** or **Skip** per row. A held
  row not approved within 3 days of its due date is cancelled (`not_approved`). Turning approval
  off releases nothing retroactively: held rows still need a tap.
- **Frequency cap (D3):** enforced in the worker at send time (count of `reminders` rows sent to this
  customer in the last 7 days); over the cap = deferred to the day the oldest one ages out.
- **Rebill replaces:** dedupe key `refill:<product_id>` per customer; a new bill upserts the open
  row (`scheduler.go:67-69`).
- **STOP:** typed STOP = full opt-out (existing `handleStopKeyword`, cancels everything); "Stop
  reminders" button = reminders-only revoke (existing `RecordPetConsentTap` → `SetConsent`, which
  cancels open reminder rows). Both re-checked at send time (`worker.go:350`, `:414`).
- **Pet in memory** cancels that pet's rows (`CancelScheduledBySubject`, existing; subject check
  `worker.go:354-362`).
- **Settings** (on `/settings` → pet card): approval on/off, lead days (D7), max per week, which
  reminder types are on.

### 1.5 Meta categories and cost (paid by the shop to Meta, plus one message of our monthly quota each)
| Template | Category | Approx. India rate |
|---|---|---|
| Refill due, grooming due | **MARKETING** (D1) | ≈ ₹0.86, per-user marketing limits apply (131049, handled: retry once after 24 h) |
| Care due | UTILITY | ≈ ₹0.115–0.145 (sources disagree; confirm on Meta's INR rate card) |
| Acknowledgements after a tap ("Okay, we'll remind you next week") | free-form, in the window the tap opens | no template charge |

Rough shop cost at PETSHOP_PLAN volumes (150 refill + 50 care a month): ≈ ₹130 + ₹7 ≈ **₹140/month**
to Meta [estimate from secondary rate sources]. Copy never shows a ₹ figure for this; the existing
`MetaBillingNote` line explains that Meta bills the shop.

### 1.6 Operator view
`PetPilotHealth` (admin business page `/admin/users/[userId]`, `web/components/admin/PetPilotHealth.tsx`)
gains a **Reminders** block: per purpose the template status (approved / waiting / rejected /
recategorised), last 7 days sent / failed / held / cancelled with reason counts (`meta_131049`,
`template_unavailable`, `no_consent`, `not_approved`), and readiness lines ("Shop name missing",
"Refill template waiting for Meta"). Undo for the operator = the existing admin pause, which after
D9 also holds reminders; and End trial (worker cancels with `not_entitled`, `worker.go:326-328`).

### 1.7 Migrations (db-architect owns; numbers from `docs/kb/STATE.md`)
| File | Change |
|---|---|
| `0052_product_reorder.sql` (reserved slot) | `products.reorder_days int null check (> 0 and ≤ 365)`, `products.reorder_lead_days int null check (0–30)` |
| `0055_care_items.sql` (reserved slot) | `care_items(id, workspace_id, customer_profile_id, subject_id, label check in closed list, due_on date, repeat_days int null, done_at, created_at, updated_at)`, triple FK to `subjects` like 0053 |
| `0070_scheduled_messages_held.sql` | status check adds `held`; the open-dedupe unique index includes `held` (drop + create under a new name, idempotent); `scheduled_messages.ignored_streak` is NOT needed (D8 is computed from history) |
| `0071_workspace_reminder_settings.sql` | `workspace_reminder_settings(workspace_id pk, review_before_send bool default true, lead_days int default 3, max_per_week int default 2, refill_on, grooming_on, care_on bool)`; no row = defaults |

Reserve 0070 and 0071 in STATE.md before writing. Lower numbers 0052 / 0055 apply after 0069 on an
existing DB, the same way 0063 did; db-architect confirms clean boot on a fresh database.

### 1.8 Slices (each in the team-protocol brief format)

**Hand-off order:** R0 (db) → R1 (backend plumbing) → R2 (refill: backend → frontend) → R3 (care:
db already done → backend → frontend) → R4 (operator + KB). R1 is the load-bearing and riskiest
part (payloads + category + held + cap all touch the live send path), so it goes first and alone.

#### R0 · Schema (db-architect)
- Objective: 0052, 0055, 0070, 0071 as §1.7.
- Acceptance: clean boot on a fresh DB in `ss-testpg` applies all four after 0069; re-running is a
  no-op; a `held` row cannot coexist with an open row of the same dedupe key (DB test); a care item
  cannot point at another customer's pet (FK test).
- Journeys: none customer-visible. Owner/operator: n/a.
- Files you own: `migrations/0052_product_reorder.sql`, `migrations/0055_care_items.sql`,
  `migrations/0070_scheduled_messages_held.sql`, `migrations/0071_workspace_reminder_settings.sql`.
- Must not touch: any existing migration, `0043`, `0044`.
- Evidence: clean-boot output; DB test output. Reviewer: db-architect is the builder; code-reviewer reviews.

#### R1 · Send plumbing (backend-engineer)
- Objective: B2, B3, B4, B6, B7, B8.
  1. `whatsapp.TemplateMessage.QuickReplyPayloads []string` → one `{"type":"button","sub_type":"quick_reply","index":"<i>","parameters":[{"type":"payload","payload":…}]}` per button (format per Meta's interactive-template docs; verify in a sandbox send).
  2. Pack buttons carry fixed `pet:` payloads (`pet:remind:later`, `pet:remind:stop`, `pet:remind:ack`); the scheduler sender fills them from the pack definition. The row is found from the tap's `context.id` = `scheduled_messages.wa_message_id` (same lookup `RecordPetConsentTap` already uses, `pet_consent_tap.go:84-89`), so payloads carry no ids.
  3. `ParseConsentTap` learns `later` (re-queue the row's content +7 days, once; ack text) and `ack` (record, short thanks); both in-window free-form replies.
  4. Sender: a pack key resolves to a MARKETING pack row only when the purpose is marked marketing in the pack (refill, grooming-due); everything else keeps the UTILITY-only rule.
  5. Worker: `held` rows are never claimed; frequency cap check (category `reminders`, 7 days); admin-paused workspace → defer (D9).
- Acceptance: unit test: built JSON contains one quick_reply component per pack button with the `pet:` payload; webhook e2e: a tap with payload `pet:remind:stop` replying to a scheduled row's wamid revokes reminders consent and cancels open rows; a tap with payload "Stop reminders" (old behaviour) is still dropped; worker tests: held never sent, 3rd reminder in 7 days deferred, admin-paused deferred, refill row with a MARKETING-approved pack template sends, a care row with a MARKETING-recategorised template fails `template_unavailable`; `TestPreflightEveryRoute` and `webhook_e2e_test.go` green; receipts unchanged (existing tests green).
- Journeys: customer taps Stop reminders / Remind later / Got it and gets the ack; owner sees the consent change on the customer page (`ConsentCard.tsx`); operator sees outcomes in R4.
- Files you own: `internal/whatsapp/templates.go` (TemplateMessage + SendTemplate only), `internal/scheduler/sender.go`, `internal/scheduler/worker.go`, `internal/petshop/petshop.go` (tap ids + parse + replies), `internal/petshop/templates.go` (button payloads, purpose categories; refill + grooming-due `Category` → MARKETING per D1; receipt untouched), `internal/bot/pet_consent_tap.go`, `internal/bot/scheduler_worker_store.go`, their `_test.go` files.
- Must not touch: `internal/bot/processor.go` (the existing `pet:` prefix gate already routes the fixed taps; **orchestrator: `processor.go` and `pet_consent_tap.go` have uncommitted edits from another session; land those first or run R1 in a worktree**), receipt bodies, migrations, `web/`.
- Evidence: `go build ./... && go vet ./...`, full DB-gated suite on own DB; one real sandbox send of a pack template with payloads to the test number is BLOCKED until the founder allows a real send (say so).
- Reviewers: code-reviewer, security-auditor (consent and opt-out path), qa-blackbox.

#### R2 · Refill + grooming-due reminders (backend-engineer → frontend-engineer)
- Objective: products get "Remind again after N days"; a counter bill queues one row per line whose product has it (refill purpose for products, grooming-due purpose for services), in the bill's transaction, due = bill date + days × qty − lead days, status `held` or `pending` per setting, placeholders per §1.3; rebill replaces; D8 dormancy; the reminder pack's refill + grooming-due purposes become submittable; `/pet/reminders` shows **Ready to send** (held, Send all / Skip), **Coming up** (next 14 days), **Sent** (last 30 days, delivered / failed reason in words); settings on the pet card.
- Acceptance: DB test: bill with a cycled product queues one row with the right due date and 4 body params; a customer without reminders consent still gets a queued row and the worker cancels it `no_consent` at send time (so a yes given before the due date still counts; test both cases); "Ready to send" lists only customers whose reminders consent is granted, the rest appear under Coming up as "Sends only if they say yes"; rebill within the cycle replaces the open row; shop name blank → no row + Today banner; Undo of the bill cancels the row (existing `Voided`); UI: `/pet/reminders` at 375 / 768 / 1280 light, Send all moves held → pending, Skip cancels; Products form field saves and shows only in pet mode; `cd web && npm run build` green.
- Journeys: customer gets "Hi Asha, Bruno's Royal Canin Maxi 10 kg may be running low soon…" inside the send window; owner sets the cycle on `/products`, approves on `/pet/reminders`; operator sees counts in R4.
- Files you own (backend): new `internal/petshop/reminders.go` (+test: due-date and placeholder rules), new `internal/bot/reminder_producer_store.go` (+test), `internal/bot/counter_bill_store.go` (one call inside the bill tx), new `internal/httpapi/petshop_reminders.go` (+test; list / approve / skip / settings), `internal/httpapi/petshop.go` (routes only), product store fields for `reorder_days` (backend names the file on the ticket). Frontend: `web/app/pet/reminders/page.tsx`, new `web/components/pets/reminders/*.tsx`, `web/app/products/page.tsx` (one field, pet mode only), `web/components/pets/PetSettingsCard.tsx`, `web/lib/petApi.ts`, `web/lib/help/pet-shop.tsx`.
- Must not touch: `internal/scheduler/*` (R1 owns), `processor.go`, migrations.
- Evidence: as above plus screenshots described by route, width, theme. Reviewers: code-reviewer, qa-blackbox (walks all three journeys), product-designer on the Reminders screen.

#### R3 · Care reminders (backend-engineer → frontend-engineer)
- Objective: on the customer page's pet card, "Add care date" (closed list: Vaccination · Deworming · Tick & flea · Vet check-up · Other care; date; repeat optional); queues a care-due row due − 3 days (UTILITY pack template); Done marks it and queues the next if repeating; in-memory cancels.
- Acceptance: DB tests for queue / done / repeat / in-memory; copy has no medicine name or advice (fixed template body, test asserts the label list); UI at 375 / 1280; build green.
- Files you own: new `internal/bot/care_items_store.go` (+test), new `internal/httpapi/petshop_care.go` (+test), `internal/httpapi/petshop.go` (routes only), `internal/petshop/templates.go` (care purpose submittable, one line; after R1 merged), `web/components/pets/customers/PetsSection.tsx`, new `web/components/pets/customers/CareItems.tsx`, `web/lib/petApi.ts`.
- Reviewers: code-reviewer, qa-blackbox.

#### R4 · Operator view + KB (backend-engineer, frontend-engineer, orchestrator)
- Objective: §1.6 block in `PetPilotHealth`; KB rows.
- Files you own: `internal/bot/pet_pilot_store.go`, its admin handler, `web/components/admin/PetPilotHealth.tsx`; orchestrator: `docs/kb/product/SURFACES.md`, `docs/kb/features/pet-mode.md`, `docs/kb/STATE.md`, `docs/kb/decisions/LOG.md`.
- Acceptance: QA opens `/admin/users/<test owner>` and sees the Reminders block with real counts from a seeded DB; "Operator journey: walked".

**Deferred:** grooming booking flow (confirm, day-before, change/cancel buttons), "Book grooming"
button, birthday messages, reminder → repurchase attribution on Today (G4 below), a one-tap Reorder.

---

## 2. Template suggestions (zero LLM)

**Rule engine in code, not a model.** A suggestion = (signal from data we already store) → (a
template purpose) → (owner's approved template for that purpose) → (values prefilled from data).

| Signal (deterministic query) | Suggest | Where |
|---|---|---|
| Chat past 24 h **and** the customer has a counter bill marked due (`orders.payment_status`, `paid_at` null, `migrations/0061`) | payment due (G2) | `TemplateSendSheet` top card |
| Chat past 24 h and an order in status ready / packed | order ready (`pet_order_ready` sample) | same |
| Pet with a care item due in ≤ 7 days and no care row queued | vaccination due | same, and the customer page |
| Product bought with a cycle, due in ≤ 7 days, customer not on reminders consent | refill reminder (one-to-one send is allowed without reminders consent: LOG 2026-12-11 "template from a chat") | customer page, Today "Needs you" |
| Needs-reply chat older than 24 h | the owner's most-used approved utility template for this mode | inbox list row hint |

**The one real gap:** owner templates store no variable meaning (`conversation_templates.go:107`
"Label is {{n}}: owner templates store no variable names"), so nothing can be prefilled. Fix without
a migration: when the owner creates a template from a sample, stamp the existing
`marketing_templates.origin_capability` column (migration 0031) with `pet_sample:<purpose>`; the
sample's variable list then tells us which value is which. If the owner changed the number of
variables, fall back to empty fields with the sample hints (today's behaviour).

Slice **T1** (after R2; backend → frontend): `GET /api/bots/{id}/conversations/{waId}/templates`
gains `suggested: {template_id, reason, params}`; `TemplateSendSheet` shows it first with a
one-line reason ("Bill #A1B2 has ₹1,250 due"). Files: `internal/httpapi/conversation_templates.go`,
new `internal/bot/template_suggest.go` (+test), builder save path for `origin_capability`
(`internal/httpapi/marketing.go`, create only), `web/components/chats/TemplateSendSheet.tsx`,
`web/app/broadcasts/templates/page.tsx` (pass the sample purpose). Acceptance: each signal row above
has a DB test; a template whose variable count was edited gets no prefill; zero LLM calls (no
`llm.Provider` import in the new files). Token cost: 0.

---

## 3. Grow / manage ideas (ranked; all on data we already have; all 0 tokens)

| Rank | Idea | Owner value | Effort | Depends on | Risk | Founder? |
|---|---|---|---|---|---|---|
| G1 | **Refill + care reminders** (§1) | Repeat purchases that leak to Supertails/Amazon come back; the pilot's core promise | L (R0–R4) | D1–D9 | Marketing rate + 131049; wrong-pet message | yes (§0) |
| G2 | **Dues list + payment-due nudge**: Today shows "₹X due from N customers", tap a row → chat with the payment-due template prefilled | Cash collected without awkward calls; khata culture | S–M | counter bills `payment_status` due + **Record payment** (exist, `PaymentPanel.tsx`); one UTILITY sample template | Tone; must stay factual (utility) | D10 |
| G3 | **Template suggestions + prefill** (§2) | Past-24 h chats get answered in two taps instead of re-typing | M | R2 for the refill signal; others independent | Suggesting a wrong template: owner still reviews and sends | no |
| G4 | **"Reminders brought back ₹X" on Today**: bills within 10 days of a sent refill reminder, plus repeat rate (90 days) | The owner sees the product pay for itself; our retention proof | S | R2 live for 2+ weeks; orders + scheduled rows | Attribution over-claims: label "bills after a reminder", never "caused by" | no |
| G5 | **Lapsed regulars list**: customers with ≥ 2 bills whose time since the last bill is > 1.5× their usual gap; Today card → chat → template | Win back quietly lost customers | S–M | orders only | Marketing cost per send; owner chooses who | no |
| G6 | **Hot leads not converted** (products mode too): enquiries with intent high/medium (migration 0026) and no order in 48 h → "Follow up" list | More conversions for every Phase 1 business, not only pets | S | `events` intent, orders | Overlaps the Brain's cards: build inside the Brain's WhatsApp lane, not a second screen (R3) | no |
| G7 | **Best-sellers and slow movers this month** on Today (top 5 by units and ₹ from counter bills) | Know what to stock and what to push | S | counter bill items | None significant | no |
| G8 | **Pet birthday greeting** (subjects.birthday exists) | Delight, light repeat | S | birthday captured; marketing template | Marketing cost, feels promotional; out of v1 by decision | D11 |

Recommended order: G1 → G2 → G3 → G4, then G5–G7 as pilots ask. G6 belongs to Phase 1 (WhatsApp AI)
and could run in parallel since it touches no pet files.

---

## 4. Journeys (refill reminder, the load-bearing one)

| Who | Path | Sets / sees / undoes |
|---|---|---|
| Customer | Bills at the counter → says yes to reminders (tap on the in-window question) → ~cycle later gets the refill template inside 10:00–20:00 → taps **Remind later** (again in 7 days) or **Stop reminders** (reminders off, bills continue) or types STOP (all off) or replies "keep 2 ready" (lands in the inbox as a normal chat) | undo: START restores reminders consent (LOG 2026-12-11) |
| Owner | `/products` → product → "Remind again after N days" (sets) · `/pet/reminders` → Ready to send → **Send all** / Skip (approves) · Coming up / Sent lists (sees) · `/settings` pet card → approval, lead days, max per week, types on/off (sets, undoes) · customer page `ConsentCard.tsx` (sees consent) | all new screens are in R2 scope |
| Operator | `/admin/users/[userId]` → `PetPilotHealth` Reminders block (sees status, failures, template state) · admin pause holds sends (undo, D9) · End trial cancels (`not_entitled`) | R4 scope; admin pause hold in R1 |

## 5. Required reviewers
security-auditor on R1 (consent, opt-out, a new tap path on the webhook) and R2 (new pet routes);
db-architect builds R0; code-reviewer + qa-blackbox on every slice; product-designer on R2/R3
screens and T1. Skipped: none.

## 6. Live-bot and storefront safety
Every slice is Pets-only: rows are created only by counter bills and care items (pet mode); the
worker only sends rows whose `vertical` it serves (`worker.go:314-316`). Products-mode bots, the
`sahil-garments` number and Meera are untouched; storefront files are out of scope. Gate per slice:
`webhook_e2e_test.go` green and a products-mode reply on the test account after deploy. No real
WhatsApp send without the founder's go-ahead.

## Sources
- Meta, pricing: https://developers.facebook.com/docs/whatsapp/pricing
- Meta, interactive message templates (quick-reply payload on send): https://developers.facebook.com/docs/whatsapp/api/messages/message-templates/interactive-message-templates
- India rate figures (secondary, conflicting; confirm on Meta's INR rate card): https://myoperator.com/blog/whatsapp-business-api-pricing-india-2026 , https://m.aisensy.com/blog/whatsapp-api-new-pricing/
- PETSHOP_PLAN §3 sources for categorisation and per-user limits.
