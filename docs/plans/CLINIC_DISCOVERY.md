# CLINIC_DISCOVERY — personalised systems for specific businesses, clinic first

**Status:** discovery only — for the founder to review, challenge, and choose what to build. No build
starts until the Phase 1 WhatsApp launch meets its exit criteria ([PHASE1_LAUNCH.md](PHASE1_LAUNCH.md)).
**Written:** 2026-12-06 · dev-flow `vertical-clinic-discovery` (pm-tech-lead ticket `2421adc6`,
product-designer ticket `529cbe60`).
**Labels:** **[V: source]** verified · **[A]** assumption · **[NI]** needs interviews with real businesses.

---

## Summary (one screen)

- **First customer:** a **single-doctor, walk-in-heavy OPD clinic** (GP / family physician; paediatric,
  ENT, derm as close variants) in a tier-2/3 Indian city. **Dental is the #1 alternative** if interviews
  show GP clinics won't pay.
- **First product = "Clinic Front Desk" on WhatsApp:** tokens, live queue, "your turn is near" alert,
  doctor-delay notice, follow-up reminder + rebook, safe clinic reply rules, staff logins.
  **No prescriptions/reports in v1** — they need private storage, roles, audit log, AWS Mumbai and
  legal review first (Stage C).
- **Never:** diagnosis, triage, dosage, medicine names, medicine/refill reminders, symptom intake.
  Emergencies get a **fixed, code-written** reply (112 / 108), the chat is flagged red, the bot stops.
- **Shared foundation first** (benefits every business, incl. today's WhatsApp customers): staff
  accounts + roles, `workspaces.vertical`, a scheduler for timed messages, an audit log, per-vertical
  reply-rule packs. Then the clinic module on top.
- **Vertical order:** clinic → **gym** → pet clinic/shop. Honest counter-argument: gym is safer and
  faster; if clinic willingness-to-pay is weak in interviews, **start with gym**.
- **Website now:** "Personalised systems for businesses that work differently." WhatsApp = **Live**;
  everything else = **Planned**; demos labelled "Concept demo — sample data"; no clinical promises.

---

## 0. What the codebase already has (and lacks)

| Area | Today | Gap for a clinic |
|---|---|---|
| Accounts | One owner per workspace — `owner_id` unique (`migrations/0001_init.sql:22`) **[V: repo]** | No staff logins / roles |
| Business type | Only `bots.business_type` (`0045_teach_your_bot.sql:48`) **[V]** | Needs `workspaces.vertical` |
| Customer records | `customer_profiles` keyed by (workspace, phone), name/email/opt-in/totals (`0010`) **[V]** | No dependents (child/parent/pet), no DOB/year |
| Bookings | `orders.kind='booking'` + `scheduled_at` only (`0023`) **[V]** | No sessions, slots, queue, tokens |
| Timed messages | Only 2 jobs via `safego.Every` (log prune, lapses) (`cmd/server/main.go:108,183`) **[V]** | No scheduler for reminders |
| Documents | `outbound.TypeDocument`, document-header templates (`internal/whatsapp/templates.go`) **[V]** | **Storage bucket is public-read** (`internal/storage/storage.go:94`) — any report would be world-readable by URL. Blocks documents. |
| Audit | None (only request logs) **[V]** | Who viewed/changed a patient record |
| Industry knowledge | `internal/knowledge/checklist.go` already has `clinic` (timings, fees, doctors, emergency, reports) **[V]** | Reusable as-is |
| Opt-out | STOP pipeline (`marketing.IsStopKeyword`, processor) **[V]** | Reusable; add per-category opt-in |
| Gating | Per-SKU entitlements + Sidebar `locked()` **[V]** | New `clinic` SKU + nav section |

---

## 1. Recommendation — the first business type

**Single-doctor OPD, walk-in heavy, tier-2/3 city (GP / family physician).**

- **Visible daily pain.** Crowded waiting rooms with no idea of position; reception answers "how long?"
  all day. **[A → NI]** A token queue is the founder's own seed idea and pays off on day one.
- **Regulatorily light if v1 touches no clinical content.** Tokens, timings, fees and visit reminders are
  ordinary personal data. Prescriptions/reports pull in health-data sensitivity, NMC duties and WhatsApp's
  health-information clause — defer them. **[V: WhatsApp Business Policy; IMC Regs 2002 cl. 1.3]**
- **Clear position vs incumbents.** Eka Care bundles queue + WhatsApp follow-ups + Rx sharing inside an
  EMR at ₹16,999/yr + GST, messages charged per credit **[V: eka.care pricing]**. We should **not** be an
  EMR: *"Your WhatsApp front desk — tokens, queue, reminders, answers. Works beside whatever you write
  prescriptions in."* Price sensitivity at ₹999/mo **[NI]**.
- **Why not dental first:** appointment-led rather than queue-led; its value is treatment-plan rebooking.
  Strong fit — keep as **#1 alternative**. **[NI]**
- **Why not vet first:** lower data risk but fewer clinics, metro-skewed **[A]**. Cheap to add later as a
  configuration of the clinic system.
- **Why not paediatric as the lead:** DPDP exempts clinical establishments from verifiable parental
  consent only for providing health services to the child **[V: DPDP Rules Sch. IV Part A]** — workable,
  but raises the stakes for a first vertical. Add as a variant later.

---

## 2. Users and workflow map

### Roles
| Role | Wants | Uses the system for |
|---|---|---|
| **Receptionist** (primary daily user; sometimes a family member) **[A]** | Fewer calls, an orderly queue | Today screen: walk-ins, call next, arrived / no-show / done, delay push |
| **Owner-doctor** (decision-maker + payer) | Fewer interruptions, fewer no-shows, more follow-ups returning | Compact queue, mark done, set hours/holidays, set follow-up dates, (Stage C) approve documents |
| Nurse / assistant | Call the next patient | Same as reception (optional role) |
| **Patient** | Know the wait; not sit in a crowded room | WhatsApp only |
| **Caregiver** | Book for a child / elderly parent from one phone | WhatsApp ("Token for: Myself / Family member") |

**Current tools [NI for the share of each]:** paper register + printed token slips, token display machine,
WhatsApp Business app on the reception phone, Practo / Eka Care for booking or EMR, DocOn, Clinicea.

### Journey — what the system does vs the human

| Step | System | Human |
|---|---|---|
| **Request** | Patient messages the clinic or scans a **reception QR** ("Get your token on WhatsApp"). Bot answers timings/fees from facts and issues a token for today's session (or another day). The patient's message opens the free 24h window and is the consent moment. | — |
| **Staff review / availability** | Session cap; when full, bot offers the next session. Optional "approve tokens" mode. | Reception approves / rejects / sets cap |
| **Arrival / check-in** | Patient taps "I've arrived" or reception marks Arrived. Walk-ins without a phone get a manual token and still count in queue maths. | Reception |
| **Queue position** | Live board on reception screen; "You're #4, about 25 min" on request; **turn-near alert** at N before (default 3, configurable 2–5). | Reception taps **Call next** |
| **Consultation** | Nothing — the system never sees clinical content in v1. | Doctor |
| **Rx / report sharing** | **Out of v1.** Stage C: doctor-approved document via expiring secure link (§6). | Doctor approves every document |
| **Payment** | Optional UPI link or "paid at desk" toggle. Most clinics take cash/UPI at the desk **[A]**. | Reception |
| **Follow-up** | Doctor/reception sets "follow-up in X days" in one tap → utility-template reminder with **Book a token / Another day / Not needed**. | Doctor decides whether a follow-up is needed |

### Exceptions (deterministic — no AI judgement)
- **Walk-in, no smartphone:** manual token on the board; reception chooses append vs interleave
  (default interleave 1:1).
- **Cancellation:** patient taps Cancel or types "cancel" → token released, queue recomputed.
- **No-show:** token auto-flags "Late?" after the doctor calls 2 tokens past it; **reception confirms**
  (never silent). Late arrival → Re-add to the back (with Undo). No outbound "you missed it" message in
  v1 (quality-rating risk).
- **Doctor running late:** reception taps +10/20/30/45/60 min → preview "Send to 11 waiting patients?"
  → confirm. A second delay within 30 min replaces the first (no double pings).
- **Changed hours / closure / holiday:** bot reads hours from data ("Closed today (holiday). Next OPD:
  Mon 10 am" + Book Monday / Another day). Adding a holiday prompts "12 patients booked that day — notify
  and offer another day?"
- **Wrong number:** bot offers I'm a patient / Wrong number / Talk to clinic; "Wrong number" opts the
  number out. Messages only ever go to the number that requested the token.
- **Urgent / emergency:** a **code keyword list, before any LLM call** (chest pain, can't breathe,
  unconscious, bleeding, poison, accident, emergency, "saans nahi", "behosh", "khoon", "seene mein dard",
  …) → fixed reply *"If this is an emergency, call 112 / 108 or go to the nearest hospital now. This chat
  can't give medical advice. We've alerted the clinic team."* (+ Hinglish) → AI paused for that chat →
  red **Urgent** badge (reuse the `complaint` notify pattern) + staff alert. The bot **never** asks
  symptom questions, triages or says "you can wait". False positives are acceptable; a missed emergency
  is not.
- **Any clinical question** ("Can I take X?", "Are my reports normal?") → "The doctor will answer this"
  → routed to staff via the existing `unanswered` path.

---

## 3. MVP — "Clinic Front Desk" v1

| # | Feature | Customer value | Ops complexity | Depends on |
|---|---|---|---|---|
| 1 | **Staff accounts** (owner + receptionist roles) | Reception stops using the owner's login | Med | new `workspace_members`, role checks |
| 2 | **Sessions + token queue** (morning/evening OPD, cap, approve toggle, Today board, Call next / Arrived / No-show / Done, 8-s Undo) | Core wedge | Med | new tables + Today screen |
| 3 | **WhatsApp token issue + "where am I"** | Ends "how long?" calls | Low–Med | `HandleInbound` + deterministic intent (0 tokens) |
| 4 | **Turn-near alert + doctor-delay notice** | Patients wait outside, not in the room | Low | queue events; in-window sends (template fallback) |
| 5 | **Reception QR** | Opt-in + free window + zero typing | Low | existing QR pattern (Reviews) |
| 6 | **Follow-up reminder + rebook** (doctor-set date) | Repeat visits = revenue | Med | **scheduler** (new) + approved utility templates |
| 7 | **Clinic reply-rule pack** (no diagnosis/advice/medicine names; code emergency reply) | Safety + trust | Low | `reply_rules.go` per-vertical pack |
| 8 | **Minimum dashboard** — today's queue (waiting / arrived / done / no-show), avg wait, follow-ups due this week, follow-ups returned (30 d) | Owner sees the value | Low | above |
| 9 | **Audit log** (who viewed / changed which patient record) | Accountability; DPDP-ready | Low–Med | new append-only table |

**Patient record (data minimisation):** name, phone (contact), relation-to-contact (self / child / parent
/ other), optional year of birth, visit dates, token status, follow-up date, consent flags
(`reminders_opt_in` + timestamp + source). **Never store in v1:** diagnosis, symptoms, medicines,
Aadhaar/ABHA, free-text clinical notes.

**Consent:** one-line notice at QR / first message — *"We'll send token updates and visit reminders for
{clinic}. Reply STOP anytime."* + link to the clinic's privacy notice. Separate opt-in for reminders vs
token updates; STOP honoured per category (existing pipeline). **[A: adequate for DPDP "clear affirmative
action" — verify with counsel]**

**Manual fallback:** every bot action has a staff button; queue state is server-side, so if WhatsApp or
the AI is down the board and paper tokens keep working; printable token list. Errors show "Couldn't save —
retrying" and the row keeps its last confirmed state.

**Explicitly OUT of v1:** prescriptions & reports (Stage C) · EMR / clinical notes · e-prescribing ·
**any medicine or refill reminders** · telemedicine / video · symptom checker / triage · ABDM/ABHA ·
insurance/TPA · multi-doctor / multi-room grids · pharmacy / inventory · lab integrations · marketing
broadcasts to patients · consult payments in-chat · automated no-show messages · any LLM-written outbound
clinic message (templates only — predictable, 0 tokens).

### Patient messages (designer drafts; ≤3 buttons, titles ≤20 chars)
"T" = pre-approved **utility template** (may land outside the 24h window). Footer on templates:
"Reply STOP to stop updates". No diagnosis, test, medicine or symptom ever appears in a message.

| Moment | English | Hinglish | Buttons | Window |
|---|---|---|---|---|
| Hi | Namaste 🙏 Welcome to {Clinic}. Dr. {Name} sees patients today 10 am–1 pm and 5–8 pm. | {Clinic} mein swagat hai. Dr. {Name} aaj 10–1 aur 5–8 baje OPD mein hain. | Get today's token · Book another day · Clinic timings | in |
| Who / why | List: Myself / Family member → New visit / Follow-up / Show reports | Khud ke liye / Parivaar ke liye … | list | in |
| Confirmed | ✅ Token #14 for {Patient}, today's evening OPD (from 5 pm). About 9 patients are ahead of you. We'll message you when your turn is near. | ✅ {Patient} ka token #14, aaj shaam OPD (5 baje se). Aapse pehle lagbhag 9 log hain. Number paas aane par hum message karenge. | Cancel token · Change day · Clinic location | in |
| Turn near | {1}, your token #{2} at {3} is coming up — about {4} ahead. Please reach in the next {5} minutes. | {1}, {3} mein aapka token #{2} paas hai, {4} log aage hain. Agle {5} minute mein pahunch jaaiye. | On my way · Running late · Cancel token | in (T fallback) |
| Doctor delay | Update from {1}: Dr. {2} is running about {3} minutes late today. Your token #{4} is safe — no need to come early. | {1} se update: Dr. {2} aaj lagbhag {3} minute late hain. Aapka token #{4} safe hai. | OK, thanks · Cancel token | in (T fallback) |
| Day-before reminder | Reminder: your token at {1} is for {2}, {3} OPD. | Yaad dilana: {1} mein aapka token {2}, {3} OPD ka hai. | I'll come · Change day · Cancel token | **T** |
| Follow-up due | {1}, Dr. {2} asked to see you again around {3}. Would you like a token? | {1}, Dr. {2} ne {3} ke aas-paas dobara bulaya hai. Token chahiye? | Book a token · Another day · Not needed | **T** |
| STOP | Done — you won't get reminders from {Clinic} on WhatsApp anymore. Reply START anytime. For anything urgent, call {phone}. | Theek hai, ab reminders nahi aayenge. Wapas chalu karne ke liye START likhiye. | — | in |
| *(Stage C)* Document ready | {1}, a document from your visit on {2} at {3} is ready. Open it securely below. | … | CTA-URL "View document" | **T** |

"Running late" does **not** move the token — it flags it for reception.

### Minimum dashboard (designer wireframe)
```
MOBILE 360                         LAPTOP 1280+
┌──────────────────────────┐       ┌────────┬───────────────────────────────────────┬──────────────────┐
│≡ Dr Sharma Clinic   ●Live│       │SIDEBAR │ Today · Evening OPD  5–8pm  [Delayed ▾]│ NOW IN ROOM      │
│Evening OPD · 5–8pm       │       │Clinic ▾│ Waiting 9 · Done 6 · No-show 1         │ #13 Ramesh K.    │
│[ +20 min delay ▾ ]       │       │ Today  │───────────────────────────────────────│ [ Mark done ]    │
│┌────────────────────────┐│       │ Appts  │ #  Name         Type     Status  Act. │──────────────────│
││ IN ROOM  #13 Ramesh K. ││       │ Hours  │ 14 Sunita D.    Follow-up Arrived [▶]│ NEEDS YOU        │
││        [ Mark done ]   ││       │WhatsApp│ 15 Walk-in Aman New     Arrived [▶]  │ ⚠ Urgent msg 1   │
│└────────────────────────┘│       │ Convos │ 16 Priya M.     New      Booked  [✓]  │ 2 chats waiting  │
│[   Call next (#14)   ]   │       │Patients│ 17 Raj (no ph)  New      Booked  [✓]  │                  │
│ Waiting 9 · Done 6       │       │Broadcst│ [ + Add walk-in ]     [ Call next #14 ]│                  │
│ #14 Sunita D.   Arrived ⋯│       │Settings│                                       │                  │
│[+ Walk-in] sticky bottom │       └────────┴───────────────────────────────────────┴──────────────────┘
└──────────────────────────┘
```
Status chips carry text + colour (Booked → Arrived → In room → Done; No-show / Cancelled). ≥44 px tap
targets; `N` = Call next on laptop; existing theme tokens; orange only for primary actions.

---

## 4. Shared platform vs vertical-specific

| Capability | Shared platform | Clinic | Pet clinic / shop | Gym |
|---|---|---|---|---|
| Vertical identity | **`workspaces.vertical`** (move off `bots.business_type`) | clinic | pet_clinic / pet_shop | gym |
| Staff & roles | **`workspace_members(role)`** + per-route role checks | owner / reception / doctor | owner / staff / vet | owner / trainer / front desk |
| Contact vs subject | contact = `customer_profiles` (phone) + **`subjects`** (dependents linked to a contact) | patient (often caregiver's phone) | **pet** linked to owner | member = self |
| Scheduler | **`scheduled_messages`** + one worker (`FOR UPDATE SKIP LOCKED`, idempotent, opt-out re-checked at send) | follow-ups, day-before | vaccination / deworming due | renewals, missed-visit nudges |
| Queue / check-in | **`queue_sessions` + `queue_entries`** | tokens | tokens | QR check-in = entry without order |
| Documents | **private bucket + signed URLs + access audit** | Rx / reports (Stage C) | vaccination card | workout / diet plans |
| Payments | existing `orders` + Razorpay | consult fee (optional) | shop = existing catalogue | memberships (+ renewals) |
| Reply rules | `reply_rules.go` **per-vertical rule pack** | no clinical advice | no vet advice | no medical / weight-loss claims |
| Knowledge | `checklist.go` | ✓ exists | add pet | add gym |
| Audit log | **shared** append-only | patient record access | pet record | member record |
| Conversations, Customers, Broadcasts, Billing, Settings, Help | **shared screens** | label "Patients" | "Pet parents" | "Members" |
| Gating | per-vertical SKU + Sidebar section | `clinic` | `pet` | `gym` |

### Structure rules (so we never build one bloated generic screen)
1. **Shared primitives know nothing about verticals** — `internal/members`, `internal/scheduler`,
   `internal/queue`, `internal/docs`, `internal/audit`.
2. **Verb rule:** a vertical gets its own screen only for a core object no other vertical has (clinic
   queue, pet vaccination record, gym membership/check-in) — its own route module and nav section
   (`/clinic/*`, `/gym/*`), shown when `workspace.vertical` + entitlement match.
3. **Noun rule:** things every business has (people, conversations, broadcasts, billing, settings) stay
   **shared screens**; a vertical customises them only through **slots** — a label map ("Customers" →
   "Patients"), an extra column, a side panel. Never fork them.
4. **Home belongs to the vertical:** `/` resolves to the vertical's daily-work screen (clinic → Today);
   the generic dashboard stays home for workspaces without a vertical.
5. **No unions, no custom-fields engine:** never add a field to a shared screen "in case a gym needs it".
   A new vertical = copy + rule pack + checklist + maybe one extension table (`gym_memberships`) +
   composing existing primitives.
6. **Keep `orders` for money.** Don't overload `orders.kind='booking'` with queue tokens; a later ADR can
   decide whether salon-style bookings move onto `queue_entries`.

**Build order (load-bearing):** `workspace_members` → `workspaces.vertical` → scheduler → audit log →
queue → (Stage C) private storage + signed URLs.

---

## 5. Integrations and dependencies

- **WhatsApp Cloud API.** Service (free-form) messages inside the 24h window are free; utility templates
  in India ≈ ₹0.115–0.145 each **[secondary: WATI/AiSensy — confirm on Meta's rate card]**; a reported
  change makes in-window utility templates chargeable from 1 Oct 2026 **[secondary: AiSensy]**. The
  clinic pays Meta directly (existing `MetaBillingNote`). **Design implication:** the QR / first-message
  flow keeps the visit-day queue inside the free window; only follow-ups and day-before reminders cost.
- **Meta: WABAs must be migrated to INR billing by 31 Dec 2026** **[V: Meta pricing page — re-check]**.
  ⚠️ **This affects Phase 1 for every business we onboard — verify now.**
- **WhatsApp Business Policy.** Health information is restricted *where regulations prohibit it*; drugs
  and "medical and healthcare products" are restricted commerce categories **[V: whatsappbusiness.com/
  policy]**. WhatsApp's FAQ allows healthcare services to message and licensed practitioners to share
  prescriptions, but not to promote or sell drugs **[V: faq.whatsapp.com]**. ⇒ no medicine catalogue,
  no drug promotion, ever.
- **Payments:** existing platform Razorpay / UPI; optional in v1.
- **ABDM / ABHA:** **voluntary for a private clinic** — DHIS is incentive-based **[V: ABDM DHIS policy]**;
  no mandate found. Defer; revisit only if clinics ask (needs HFR registration + certified software).
- **Existing clinic software (Practo, Eka, DocOn, Clinicea, paper):** v1 sits beside it, no
  integration. Stage C optional: "upload the PDF your EMR produced".

---

## 6. Privacy, security, consent — facts and decisions

### Verified facts
- **DPDP Rules 2025 notified 14 Nov 2025** **[V: PIB]**. Phasing as reported: Rules 1, 2, 17–21 immediate;
  consent-manager registration ≈ Nov 2026; core obligations (notice, security, breach, children, rights)
  ≈ **13 May 2027** **[secondary: Legal500 / BDO / Taxmann — confirm against the Gazette]**.
- **Breach:** inform affected people without delay **[V: PIB]**; detailed report to the Board within
  **72 h** **[secondary: DSCI / KPMG]**. Data-principal requests answered within **90 days** **[V: PIB]**.
  Penalties up to ₹250 cr (security failure), ₹200 cr (breach notice / children) **[V: PIB]**.
- **Children:** verifiable parental consent, **except** clinical establishments/professionals providing
  health services to the child **[V: PIB; Sch. IV]**.
- **Roles:** the clinic is the **Data Fiduciary**; SmartSeller is its **Data Processor** **[A — counsel]**
  ⇒ a processor agreement / DPA in clinic T&Cs.
- **IT Act §43A + SPDI Rules 2011** (medical records = sensitive personal data) **apply today** until
  omitted ≈ 13 May 2027 **[secondary: Taxmann / KSK]** ⇒ written consent for sensitive data, published
  privacy policy, reasonable security practices.
- **IMC Regulations 2002 (as amended):** cl. 1.3.1 indoor-patient records kept 3 years; cl. 1.3.2 records
  given within 72 h of request; cl. 1.4.2 registration number on prescriptions **[V: NMC]**. NMC 2023
  conduct regulations reportedly in abeyance **[unverified]**.
- **Telemedicine Practice Guidelines 2020:** registered practitioners may send a signed/e-prescription via
  messaging platforms; excludes narcotic/psychotropic/Schedule X **[V: MoHFW]**. **We are not a
  telemedicine platform — keep it that way.**
- **Drugs & Magic Remedies Act 1954 / Drugs Rules:** advertising Schedule H/H1/X drugs restricted;
  Schedule J disease claims barred **[V: India Code; CMS]** ⇒ medicine reminders are risky.
- **Vets:** Indian Veterinary Council Act 1984 + VCI conduct regulations **[V: DAHD]**; pet health data is
  not human health data, but the owner's data is personal data under DPDP.

### Decisions needed (with recommendation)
1. **How documents are shared (Stage C).** Raw WhatsApp attachment = irrevocable, forwardable, a wrong
   number is a permanent leak. **Recommend:** signed link by default — single document, expires (72 h
   recommended; designer proposed 7 days — decide), opened with a date-of-birth / OTP check, every open
   logged, staff can revoke; attachment only if the clinic explicitly chooses it and the patient asks.
   Doctor role must approve every document in code. **Private bucket required — today's is public.**
2. **Medicine / refill reminders: OUT.** If ever: doctor-authored, drug-name-free ("your doctor asked you
   to check in about your ongoing treatment"), utility category, explicit opt-in, after counsel.
3. **Retention:** clinic chat transcripts 12 months (DPDP processing logs ≥ 1 year **[secondary]**);
   documents per clinic setting, minimum 3 years (IMC); erasure requests go to the clinic as fiduciary.
4. **Consent capture on WhatsApp:** notice + privacy link at first contact; opt-in timestamp; separate
   opt-ins (token updates vs reminders); STOP per category. Verify adequacy with counsel.
5. **Data residency:** DPDP has no blanket localisation (government negative list only). Confirm and
   disclose Supabase / Render regions **[A]**. AWS Mumbai (ap-south-1) is the natural home ⇒ the planned
   AWS move becomes a **prerequisite for Stage C**.
6. **Access control:** receptionist = queue + contact only; doctor = documents; owner = all + audit log;
   admin access to a clinic workspace is logged.
7. **AI boundary:** clinic rule pack forbids diagnosis, dosage, medicine names, reassurance, triage;
   emergency reply is code, not LLM; minimise patient data sent to Brain / Meera prompts.

---

## 7. Staged rollout (entry → exit; no dates)

| Stage | Entry | Work | Exit |
|---|---|---|---|
| **0 · Discovery** (now, beside Phase 1) | Phase 1 launch under way | 10–15 clinic interviews, 2 reception shadowing sessions, competitor teardown (Eka free vs paid, Practo Ray, DocOn); in parallel 5 gym interviews as the fallback | ≥ 6 clinics say they'd pay ≥ ₹999/mo for front desk alone — **or** pivot to dental / gym. Founder decisions below made. |
| **A · Platform foundations** (no clinic UI) | Phase 1 exit criteria met | `workspace_members` + roles, `workspaces.vertical`, scheduler, audit log, per-vertical rule packs | Existing WhatsApp businesses unchanged (live-bot gate); security review PASS; scheduler idempotency + STOP re-check tested |
| **B · Clinic Front Desk v1** (§3) | Stage A done; ≥ 3 design-partner clinics signed | Queue, tokens, alerts, follow-ups, dashboard, QR, clinic rule pack | 3 clinics live ≥ 4 weeks; ≥ 70 % of daily patients take a WhatsApp token **[A target]**; zero clinical-advice incidents in transcript review; reception uses it unaided |
| **C · Documents** | AWS Mumbai (or confirmed region), private bucket + signed URLs, counsel sign-off on DPA/consent, doctor role | Doctor-approved document sharing | security-auditor PASS on document access; wrong-recipient + expiry tests; doctor approval enforced in code |
| **D · Next vertical** | Stage B exit met | **Gym** (renewals, QR check-in, missed-visit nudges, plans as documents) → **pet clinic / shop** (`subjects` = pets, vaccination reminders) | per-vertical design partners + same pattern |

**Why gym before pet:** no health records (lowest regulatory load), large tier-2 market **[A]**, renewals
map straight to revenue, reuses scheduler + check-in. Pet clinic is ~80 % the clinic system but a smaller,
metro-skewed market **[A]**; pet shop is mostly today's catalogue.

---

## 8. Website wording (planned; ships as its own dev-flow change)

**Positioning:** *Personalised systems for businesses that work differently.*
⚠️ Replaces the MANIFESTO tagline "Grow your business. We'll handle the rest." — founder decision;
update MANIFESTO.md §2.1 first.

- **Kicker:** ● WhatsApp AI — live now
- **H1:** Personalised systems for businesses that work differently.
- **Sub:** SmartSeller runs your WhatsApp today — answering customers in Hindi, Hinglish or English,
  quoting your exact prices, and handing the chat to you whenever you want. Next, we're building systems
  shaped around how clinics, gyms and pet businesses actually run.
- **CTAs:** Try free · See a sample chat
- **Proof strip:** Free to set up & test · ₹999/month to go live · Step in anytime

**Live today / On the roadmap**
- **Live** — WhatsApp AI: answers enquiries 24/7, shares your catalogue and prices, captures leads, takes
  orders and bookings, lets you take over any chat, sends broadcasts.
- **Planned** (no dates) — Website & store · Google reviews · Instagram replies · Clinic front desk ·
  Doctor-approved report sharing · Gym check-ins & renewals · Pet clinic & pet shop · Team logins.
  Caption: *"Planned means in development, not available yet. Join the early list and we'll tell you first."*

**Clinic teaser card (Planned):** *For clinics — coming soon. Patients get their token on WhatsApp and
know when their turn is near, so your waiting room stays calm and your front desk stops answering "how
long?". Follow-up reminders bring patients back when the doctor asks. Concept preview — not yet
available.* [Join the early list]
**Gym (Planned):** *Membership renewals, class bookings and attendance nudges, handled on WhatsApp.*
**Pet care (Planned):** *Grooming and vet visit bookings, vaccination reminders, pet profiles.*

**Demos:** fixed pill "Concept demo — sample data" on every demo frame; replace the real shop name in
`site/components/demo/scenarios.ts` with a fictional one or drop the invented metrics; remove or label the
Instagram / Reviews / campaign tabs "Planned — concept".

**Footer disclaimer:** *WhatsApp AI is live today; features marked Planned are in development and not yet
available. Demos use sample data. SmartSeller handles scheduling and communication only — it does not
give medical advice, diagnose or prescribe; all clinical decisions are made by your doctor.*

**Copy rule:** talk about waits, calls and follow-ups — never health outcomes.

### Current overclaims on `site/` (designer audit, to fix in that change)
| File:line | Claim | Why wrong |
|---|---|---|
| `components/Deliverables.tsx:60-61` | "Website, WhatsApp and Reviews live today" | Only WhatsApp is live |
| `Deliverables.tsx:106` | "Add a product once — it powers all five channels" | 3 of 5 not live |
| `Hero.tsx:441-443` | "…on WhatsApp and your website" | Website not in Phase 1 |
| `Hero.tsx:114-116` | "₹6,240 Revenue today" mock | Unlabelled sample data |
| `Hero.tsx:498` | "5 min to go live" | Unverified (Meta onboarding + payment) |
| `TrustBand.tsx:11-14` | online store, order updates, Google reviews | Not live |
| `Showcase.tsx:180` | "This is a live demo" | Scripted animation |
| `demo/scenarios.ts:97-160` | Founder's real shop + invented orders/revenue | Reads as real results |
| `scenarios.ts:194-307` | Salon/boutique/café metrics; IG/Reviews/campaign tabs | Unlabelled; unshipped features |
| `MindSection.tsx:45-47,71,81` | one view across every channel; five channels | Brain = WhatsApp only in Phase 1 |
| `GrowthLifecycle.tsx:23,51,63,75,99` | SEO storefront, auto-orders, review asks, "handles every stage" | Overclaims |
| `CtaBanner.tsx:6-10,36,42-43` | Website/Reviews chips live; "every order confirmed" | Not live; absolute promises |
| `lib/faqs.ts:8,12,24` | website/reviews live; SEO ranking | Not live |
| `lib/faqs.ts:28` | "Low ratings come to you privately" | **Review-gating — Google policy** (fixed by `reviews-degating`) |
| `lib/faqs.ts:32` | "Nothing is charged automatically" | Contradicts ₹999/month autopay |
| `site/lib/products.ts:54` | JSON-LD price range ₹399–₹1,999 | Real prices ₹999 / ₹2,499 / ₹8,999 |

---

## Interview questions (clinics)
1. Walk me through your busiest session — how do patients get a token today, and who manages it?
2. Patients per session; share of walk-ins vs pre-booked?
3. How many calls/WhatsApps a day ask "how long?", timings or fees? Who answers?
4. When the doctor is late or the clinic closes unexpectedly, how do you tell patients?
5. What software do you use (Practo, Eka, DocOn, paper)? What do you pay; what annoys you?
6. Do you send prescriptions/reports on WhatsApp today? From whose phone? Ever a wrong-number send?
7. How do you remind patients about follow-ups? What share come back?
8. Who would use this daily — do they share the owner's phone or login?
9. Approve each WhatsApp token, or auto-issue up to a cap?
10. Do patients message about emergencies or symptoms? What should happen then?
11. Would you put a QR at reception? Would older patients use it, or caregivers?
12. What would make you pay ₹999/month for this? What would make you stop?
13. How long do you keep patient records, and in what form?
14. Do you take consultation fees by UPI? Would a payment link help or annoy?
15. (Gym/pet fallback) How do you track renewals, missed visits or vaccination due dates today?

## Founder decisions
1. **First vertical:** GP/family OPD front desk (recommended) vs dental vs gym-first — decide after Stage 0
   willingness-to-pay evidence.
2. **Sequencing:** confirm no build until Phase 1 exit criteria; interviews only for now.
3. **Staff logins as a platform investment** — changes the one-owner workspace model; benefits every
   business, not only clinics.
4. **Documents:** accept "signed link by default, private bucket, AWS Mumbai first" — or keep documents
   out entirely.
5. **Medicine reminders:** permanently out, or drug-name-free + doctor-authored after counsel.
6. **Packaging:** clinic as a ₹999 WhatsApp add-on vs a separate vertical SKU; position against Eka's
   ₹16,999/yr bundle.
7. **Positioning:** adopt "Personalised systems for businesses that work differently" (replaces the
   MANIFESTO tagline) and approve the website rewrite.
8. **Legal:** counsel for DPA / processor terms, clinic privacy-notice template, DPDP May-2027 readiness.
9. **Urgent, Phase 1:** verify Meta's WABA INR-billing migration deadline (31 Dec 2026) for every
   onboarded business.

## Sources
- PIB — DPDP Rules 2025 notified: https://static.pib.gov.in/WriteReadData/specificdocs/documents/2025/nov/doc20251117695301.pdf
- Legal500 — DPDP Rules 2025: https://www.legal500.com/intelligence/india/privacy/a-closer-look-at-the-dpdp-rules-2025
- BDO — DPDP Rules timeline: https://www.bdo.in/en-gb/news/2025/digital-personal-data-protection-rules-2025-%E2%80%94-check-provisions,-implementation-plan,-penalties
- DSCI — Insight brief: https://www.dsci.in/files/content/knowledge-centre/2025/Insight-Brief-on-DPDP-Rules.pdf
- KPMG — DPDP in healthcare: https://assets.kpmg.com/content/dam/kpmgsites/in/pdf/2025/12/the-privacy-prescription-impact-of-dpdp-act-and-rules-in-healthcare-and-life-sciences-sector.pdf.coredownload.pdf
- DPDP Rules Fourth Schedule: https://www.dpdpa.com/schedule/schedule4.html
- Taxmann — SPDI vs DPDP: https://www.taxmann.com/post/blog/spdi-rules-vs-dpdp-act
- KSK — SPDI after DPDP: https://ksandk.com/data-protection-and-data-privacy/what-happens-spdi-rules-after-dpdp-enforcement/
- WhatsApp Business Messaging Policy: https://whatsappbusiness.com/policy/
- WhatsApp FAQ — policy compliance: https://faq.whatsapp.com/933578044281252/
- Meta — WhatsApp policy enforcement: https://developers.facebook.com/docs/whatsapp/overview/policy-enforcement/violations
- Meta — WhatsApp pricing: https://developers.facebook.com/docs/whatsapp/pricing
- AiSensy — Oct 2026 pricing update: https://m.aisensy.com/blog/whatsapp-pricing-update-october-2026/
- WATI — pricing guide: https://www.wati.io/blog/whatsapp-api-pricing-guide
- NMC — Code of Medical Ethics Regulations 2002: https://www.nmc.org.in/rules-regulations/code-of-medical-ethics-regulations-2002/
- MoHFW — Telemedicine Practice Guidelines 2020: https://covid19dashboard.mohfw.gov.in/pdf/Telemedicine.pdf
- ABDM — DHIS incentive policy: https://abdm.gov.in:8081/uploads/Financial_Incentive_Policy_DHIS_e96a62fd28.pdf
- Drugs and Magic Remedies Act 1954: https://www.indiacode.nic.in/handle/123456789/1412
- CMS — advertising medicines in India: https://cms.law/en/int/expert-guides/cms-expert-guide-to-advertising-of-medicines-and-medical-devices/india
- Indian Veterinary Council Act 1984: https://dahd.gov.in/sites/default/files/2024-04/indian-veterinary-council-act-1984.pdf
- Eka Care pricing: https://www.eka.care/practice-management/plan-pricing
