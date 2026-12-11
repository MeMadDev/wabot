# Pet templates, 24-hour window and needs-reply — plan

Dev-flow `pet-templates-calm`, scope ticket 9a2059ee (pm-tech-lead, 2026-12-11). Design spec:
`docs/plans/PET_CALM_UI_SPEC.md`. Founder ask (2026-12-11): (a) needs-reply chats open in the chat
and clear once handled; (b) past the 24-hour window, show sendable approved templates in the chat,
or a "create one" option; (c) a templates section in the pet CRM with sample drafts to review and
submit; (d) reminders out of the window must use templates.

## What exists today (read in code)
- **Templates machinery (products mode):** `web/app/broadcasts/templates/page.tsx` (drafts, Submit,
  Sync, Delete, builder with `?prefill=`/`?open=`); API `internal/httpapi/marketing.go:53-59`. Rows
  are mode-scoped. `/broadcasts/*` renders in pet mode, but the pet sidebar (`web/lib/nav.ts`
  `PET_SHOP`) has no link to it — the only way in is the bot Overview "Broadcasts" card.
- **Order templates** (`automation_drafts.go`, `LifecycleDrafts`): products mode only (409 in Pets).
- **Pet template pack** (`internal/petshop/templates.go`, `ss_pet_*`, EN + Hinglish, UTILITY): only
  `receipt` is submittable; the rest show `not_available`. Submit/list via `/api/pet/templates`,
  screen = Receipts card in `web/components/pets/PetSettingsCard.tsx`. **Gap:** pack rows also show
  on `/broadcasts/templates` with Delete, and `deleteTemplate` ignores `source` — deleting
  `ss_pet_receipt` stops receipts.
- **Reminders:** the scheduler sends approved, parameter-free templates only
  (`internal/scheduler/sender.go`), never free text. **No reminder producer exists yet** — only
  counter-bill receipts enqueue (`petshop_receipts.go`). Refill / grooming / care reminders are
  PETSHOP_PLAN slices 3–4 (migrations 0052/0055 reserved), "coming soon" on screen.
- **Quick-reply taps are dropped:** `whatsapp.SendTemplate` sets no button payloads and
  `Processor.Handle` (`processor.go:364`) drops template button taps without the pet prefix. Fix
  before any template with buttons is sent from a chat or a reminder.
- **Needs reply** = chats with an open `events.status='new'` (`internal/bot/metrics.go`), cleared by
  `SetHandled` on a manual reply or "Mark handled". Sidebar, bottom tab and Today read
  `GET /api/stats` (all bots of the mode); the inbox shows one bot.
- **Closed window in chat:** composer stays enabled; no server-side window check before
  `ManualReply`; relies on Meta's error. If Meta reports 131047 only in the status webhook, the chat
  is marked handled and quota counted although nothing was delivered (unverified).

## (a) Defects
1. A tap doesn't open the chat when the owner is already on the inbox: `chats/page.tsx:236-247`
   reads `?wa=`/`?needs=` once on mount; bell rows and push taps are same-route soft navigations.
2. Needs-reply badge goes stale: `Sidebar.tsx:102-105` fetches `/api/stats` once per shell mount.
3. Today card "Open inbox" (`WhatsAppCard.tsx:105`) lacks `?needs=1`.
4. Known, not fixed here: badge counts every bot of the mode (waits on one-bot-per-mode decision).

## Slices (no migration; zero LLM)
**S2 backend (parallel with S1)**
- Window guard: `replyConversation` / `replyConversationMedia` → 409 `{"code":"window_closed"}` when
  the last inbound on this bot's number is ≥ 24 h old (`InWindowPhones`), checked before upload,
  send, quota and `SetHandled`.
- `GET /api/bots/{id}/conversations/{waId}/templates` →
  `{in_window, opted_out, connected, templates:[{id,name,category,language,body,footer,buttons,variables:[{index,label,sample}]}], pending, rejected}`;
  approved, this mode, parameter-free per the builder rules, no QUICK_REPLY buttons, no receipt keys.
  Web/Instagram chats → 409 `channel_not_replyable`.
- `POST /api/bots/{id}/conversations/{waId}/template` `{template_id, params}` → 200 StoredMessage
  (text = `marketing.FreeformMirror`). Refusals in order: `channel_not_replyable`,
  `whatsapp_not_connected`, `opted_out` (no Meta call), `template_not_sendable`, 400
  `params_invalid`, the send gate, 409 `marketing_limit` (131049), else 502. On success: quota,
  outbound record, `SetHandled`, AI pause — same as `ManualReply`. Logic in new `bot.ManualTemplate`.
- `GET /api/pet/templates/samples` (static, `internal/petshop/samples.go`; each passes
  `ValidateOwnerTemplate`, enforced by a test).
- `deleteTemplate` refuses `source='pet_pack'` rows (409 `template_managed`).

**S1 frontend (parallel with S2)** — chats page re-reads `wa`/`needs` on every URL change and opens
the thread (phone history correct); new `web/lib/inboxEvents.ts` fires `inbox:updated` after reply /
media / template send / Mark handled; `Sidebar.tsx` refetches stats on that event, on route change
into `/bots/*` or `/pet`, on `visibilitychange` and on the service worker push message;
`WhatsAppCard` adds `?needs=1`.

**S3 frontend (after S1 + S2)** — closed window: composer becomes a bar "This chat is past
WhatsApp's 24-hour window. Send an approved template." + **Send a template** → new
`web/components/chats/TemplateSendSheet.tsx` (list, preview, variable fields with sample hints,
Send → bubble). Empty → "No approved templates yet" + **Create a template**; pending-only →
"Waiting for WhatsApp approval"; opted out → server text; fee line via `MetaBillingNote`, no ₹.
Inside the window nothing changes.

**S4 frontend (after S1; parallel with S3)** — `PET_SHOP` nav gets "Message templates" →
`/broadcasts/templates` (products nav unchanged). In pet mode the page shows: **Pet shop samples**
(`PetTemplateSamples.tsx`, 5 cards, EN/Hinglish, Review → prefilled builder → Save/Submit; builder
`prefill` gains `category` + `samples`); **Automatic messages** (`PetAutoMessages.tsx`: receipt
status + Submit, reminders "Coming soon"); **Your templates** (pack rows filtered out).
`PetSettingsCard` submit becomes a status line + "Message templates →"; checklist deep link
(`web/lib/onboarding/videos.ts:128`) moves to `/broadcasts/templates#pet-auto`; help updated.

**S5 KB (orchestrator)** — SURFACES rows, STATE, feature brief, decisions LOG.

## Sample drafts (owner templates, no buttons, editable)
| Name | Category | English body | Variables |
|---|---|---|---|
| `pet_order_ready` | utility | Hi {{1}}, your order is ready at {{2}}. You can collect it today, or reply here to arrange delivery. | customer · shop |
| `pet_appointment_confirmed` | utility | Hi {{1}}, {{2}}'s {{3}} at {{4}} is confirmed for {{5}}. Reply here if you need to change the time. | customer · pet · service · shop · day+time |
| `pet_grooming_reminder` | utility | Hi {{1}}, a reminder that {{2}}'s grooming at {{3}} is on {{4}}. Reply here if you need to change the time. | customer · pet · shop · day+time |
| `pet_vaccination_due` | utility | Hi {{1}}, a reminder from {{2}}: {{3}}'s {{4}} is due on {{5}}. Please check with your vet if unsure. | customer · shop · pet · care item · date |
| `pet_refill_reminder` | marketing (Meta rule for "buy again") | Hi {{1}}, {{2}}'s {{3}} bought on {{4}} may be running low soon. Reply here if you'd like us to keep some ready at {{5}}. | customer · pet · product · date · shop |
Each also has a Hinglish body with the same variables (needs a native-speaker check).

## Journeys
| Who | Path |
|---|---|
| Customer | Gets an approved template from the shop's number after 24 h; replying reopens the window; opted out (STOP to that mode's number) → never sent. |
| Owner | (a) bell / badge / Today → that chat opens, badge drops after a reply. (b) chat > 24 h → Send a template → pick, fill, Send. (c) Sidebar → Message templates → samples → Review → Submit → Sync. Receipts → Automatic messages → Submit. |
| Operator | Template sends in `/admin/logs` Outbound; failed sends on `/admin` Today; receipt readiness in `PetPilotHealth`. Gap (deferred): no admin view of a workspace's template list. |

## File ownership
- S2: new `internal/bot/manual_template.go`(+test), new `internal/httpapi/conversation_templates.go`(+test), `internal/httpapi/admin.go` (routes + window guard only), `marketing.go` (`deleteTemplate` only), new `internal/petshop/samples.go`(+test), `petshop.go` (one route), `petshop_templates.go` (samples handler).
- S1: `web/app/bots/[id]/chats/page.tsx`, `web/components/Sidebar.tsx`, `web/components/pets/WhatsAppCard.tsx`, new `web/lib/inboxEvents.ts`.
- S3: `chats/page.tsx`, new `web/components/chats/TemplateSendSheet.tsx`, `web/lib/api.ts`.
- S4: `web/lib/nav.ts`, `Sidebar.tsx`, `web/app/broadcasts/templates/page.tsx`, new `PetTemplateSamples.tsx`, new `PetAutoMessages.tsx`, `PetSettingsCard.tsx`, `web/lib/petApi.ts`, `web/lib/onboarding/videos.ts`, `web/lib/help/pet-shop.tsx`.
- Must not touch: `processor.go` `Handle`, webhook path, `internal/scheduler/*`, existing bodies in `internal/petshop/templates.go`, migrations, storefront renderer.

## Acceptance (summary; full list on the tickets)
S2: build/vet/tests green; window guard 25 h → 409 with zero sends/quota, 23 h → sent; every refusal
tested (zero Meta calls on opted_out / not_sendable); Products template refused in a Pets chat;
pack delete → 409; samples pass validation; preflight + webhook e2e green. S1: tap opens chat when
already on the inbox (375/1280); badge drops after reply without reload; Today → filtered inbox.
S3: closed window shows the bar, no free text; empty/pending/opted-out states; bubble after send;
light/dark 375/768/1280. S4: pet sidebar item, products nav unchanged; 5 samples prefilled; receipt
Submit; reminders "Coming soon"; pack rows no Delete, not listed twice; deep links land.
Reviewers: code-reviewer + qa-blackbox every slice; security-auditor on S2; product-designer on S3/S4.

## Deferred
Reminder producers + submitting the reminder pack (PETSHOP_PLAN slices 3–4; needs button-payload
routing first) · templates with quick-reply buttons in chat · prefilling customer/pet names ·
admin template view · products-mode samples.

## Founder decisions (confirmed 2026-12-11, logged in docs/kb/decisions/LOG.md)
1. Outside 24 h the inbox sends approved templates only; free text is refused before any send.
2. Sending a template from a chat marks it handled and pauses the AI on that chat.
3. Pet reminder templates are submitted only when reminders ship.
4. Refill sample is MARKETING (Meta's rule); the other four are UTILITY.
