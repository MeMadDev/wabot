# Mode separation: one active mode per workspace, data kept per mode

Dev-flow `mode-separation`, scope ticket ca615111 (pm-tech-lead, 2026-12-10). Schema detail:
`docs/plans/MODE_SEPARATION_SCHEMA.md` (db-architect, written in parallel; where the two differ on a
column name or index, the schema doc wins; where they differ on behaviour, this plan wins).

## 0. Founder decision (2026-12-10, final) and the bug that triggered it
A workspace has **one active mode** at a time: `''` = Products mode, `pet_shop` = Pets, later
`clinic`. It is stored in `workspaces.vertical` and set by the admin (Pet shop card) or by the pets
signup. **Each mode keeps its own bot, products, chats and leads.** Pets mode shows only pet data;
Products mode only its own. Switching mode changes what is shown; **nothing is deleted**. Later the
owner gets a toggle to swap between modes they own; this design must not need rework for that.

Trigger: the test account (`memadmax0309`, workspace "Paw Shop") was switched to Pets and its
Products-mode hotel bot, hotel rooms and hotel chats/leads all showed in the Pets CRM. Root cause:
every read is `where workspace_id = $1` (e.g. `internal/bot/postgres.go:203`, `:1135`,
`:516-593`) and the reply path even gave the hotel bot the pet safety rules, because
`verticalFor` reads the **workspace** vertical, not the bot's (`internal/bot/vertical_rules.go:43`,
used at `internal/bot/processor.go:861`, `:936`).

## 1. Data-model assumption (align with MODE_SEPARATION_SCHEMA.md)
1. **Mode-owned "root" rows carry their mode** in a column with the same closed value set as
   `workspaces.vertical` (`''`, `pet_shop`; mirror `bot.IsKnownVertical`). Working name:
   `vertical text not null default ''`. Adding it with a default backfills every existing row to
   Products mode with no row rewrite (prod: 7 general workspaces, 7 bots; 1 pet workspace, 1 bot,
   0 bound: safe).
2. **Children inherit through their parent, no column:** everything keyed by `bot_id` (messages,
   events = leads/complaints, conversation_state, bot_usage, bot_knowledge, unanswered_questions,
   public_usage) belongs to its bot's mode.
3. **Pet-only tables need no column:** subjects, contact_consents, scheduled_messages,
   workspace_send_windows, trial_requests are reachable only through `/api/pet/*`, which already
   requires `vertical = pet_shop` (`requirePetShop`, `internal/httpapi/petshop.go`). Clinic will
   reuse `subjects`/`contact_consents` by `kind`/`category`; that is the clinic slice's problem.
4. **The person stays one row per workspace** (`customer_profiles`, unique per phone,
   `migrations/0010_customer_profiles.sql:33`). A person can belong to more than one mode; mode
   membership is recorded on the profile (working name `modes text[]`, stamped where
   `ResolveProfile` already stamps `channels`, `internal/bot/profiles.go:126`). Lists show a person
   in a mode only if they have activity in that mode.
5. **Active mode is resolved on the server, once per request**, in `requireWorkspace`
   (`internal/httpapi/auth.go:168-177`: it already loads the workspace, so the vertical costs no
   query) and put in the request context next to the workspace id. Never read from the client.
   The owner toggle later only changes what that resolver returns (section 9).
6. Applied by db-architect as **migration 0062** (0061 = order_paid_at; next free; 0052/0055 stay reserved). Reserve
   0062 on the ticket and in `docs/kb/STATE.md` before writing the file.

## 2. What is per mode, what stays per workspace

| Data | Scope | Why / how |
|---|---|---|
| Bots (and via `bot_id`: chats, leads/complaints, pause state, knowledge, unanswered questions, token usage) | **per mode** | `bots.vertical`. A bot is created in the active mode (server-stamped in `saveBot`, `internal/httpapi/admin.go:1126`). |
| Bot slug in URLs (`/bots/{id}/…`) | global, unchanged | ids are already globally unique (`uniqueBotID`, `admin.go:1153`). A URL to the other mode's bot answers 404 (section 4). |
| Products + categories | **per mode** | `products.vertical`, `categories.vertical`; the category-name unique index becomes per (workspace, mode, name) (`migrations/0001_init.sql:253`) so Pets and Products can both have "Food". |
| Orders | **per mode** | `orders.vertical`, stamped from origin: counter bill → `pet_shop`; storefront / WooCommerce → `''`; bot-originated (lead → order, preview order) → the bot's mode; staff manual order → active mode. |
| Broadcast templates, campaigns, automations | **per mode** | Meta templates belong to a WABA, and each mode's number may sit in its own WABA. Pet receipt templates are `marketing_templates` rows today (`internal/httpapi/petshop_templates.go:110`). |
| Broadcast audience (marketing_contacts) | rows per workspace, **audience per mode** | A campaign in mode M targets only contacts whose profile has M membership. Pets must never broadcast to hotel guests. |
| WhatsApp opt-out (STOP) | **per workspace** (recommended, Q2) | One business; the safest reading of STOP is "stop messaging me". `SetMarketingOptOut` is already per workspace (`internal/bot/processor.go:607`). |
| Pet subjects, reminder consents, scheduled messages | Pets only | already pet-gated (section 1.3). |
| Customer profiles | one per person per workspace, **membership per mode** | section 1.4. Pet "Customers & pets" is already pet-scoped (`internal/bot/pet_parents_store.go:30-43`); the Products `/customers` list must exclude pet-only people. |
| Dashboard stats + sidebar badges (`GET /api/stats`) | **per mode** | `AggregateStatsByWorkspace` (`postgres.go:516`) feeds the dashboard, Sidebar badges and the pet WhatsApp card. |
| Brain snapshot + Daily Brief | **Products mode only** (Phase 1) | Brain advises on WhatsApp only and lives on `/`, which redirects to `/pet` in Pets. Its snapshot must read only `''` rows (`internal/bot/intel_snapshot.go:67`, `:120`, `:200`). A Pets Brain is deferred. |
| Meera tools | **per mode** | each tool reads with the active mode (section 4). Plan and quota answers stay per workspace. |
| Onboarding checklist | follows the API | `useOnboarding` reads `listBots` + catalogue (`web/lib/onboarding/useOnboarding.ts:94`, `:141`): mode-correct once the API is. `activation_events` stay per workspace (deferred, low value). |
| Website, storefront, Reviews, Instagram, Connector | **Products mode only** | Not sold in Phase 1. The storefront reads only `''` products/categories, so every published store stays byte-identical (`internal/httpapi/website.go:600`, `:691`, `:867`; `reviews.go:31`; `reputation.go:322`). |
| Entitlements, billing, payments ledger | **per workspace** | one customer, one bill. A live `pet_shop` row already counts as WhatsApp live (`products.Satisfies`, PET_TRIAL_PLAN §8). |
| Message quota (10,000/month + packs) | **per workspace** | `whatsapp_usage`, `message_packs` keyed by workspace (`internal/bot/quota_store.go:22-50`); the send gate is per workspace (`processor.go:158`). Two live numbers share one allowance; splitting would need a pricing decision nobody asked for. |
| Workspace settings (name, AI pause window, send window) | per workspace | unchanged. |

## 3. Numbers, routing and the inactive mode's bot
- **One number = one bot** (`bots_phone_number_id_uniq`, `0001_init.sql:48`), so when both modes are
  live there are two numbers, one per mode's bot. Inbound routing by `phone_number_id` through the
  Registry is unchanged.
- **A live number of the inactive mode keeps replying** (recommended; Q1). Confirmed against the
  code: the send gate checks only the workspace's allowance (`CheckWhatsAppSend`,
  `processor.go:158-164`) and the plan rows (`quota_store.go:22-28`); neither knows the mode. So a
  mode switch never silences a number, and no quota or go-live code changes.
- **Reply behaviour follows the bot's own mode**, not the workspace's: catalogue
  (`loadCatalogue`, `processor.go:814-824`, reads `ListProductsByWorkspace(ws)` today → must read
  the bot's mode) and the vertical reply rules (`verticalFor`, `vertical_rules.go:43` → use
  `bot.Vertical`; the per-workspace cache can go).
- **Every "which number sends this?" selector picks the bot of the data's mode**, never "the first
  / most recent bound bot":
  - `MarketingCreds(wsID)` = most recently updated bound bot (`internal/bot/marketing_store.go:28-42`),
    used by: scheduler reminders (`internal/scheduler/sender.go:55`), order lifecycle
    (`internal/httpapi/order_lifecycle.go:134`, `:218`), broadcasts (`internal/httpapi/marketing.go:238`,
    `:432`, `:474`, `:763`, `:889`, `:953`), pet receipts/templates (`petshop_receipts.go:74`,
    `petshop_templates.go:215`), admin pet card (`admin_pet.go:114`), automations
    (`automation_drafts.go:89`). Becomes `MarketingCreds(wsID, mode)`; `SetMarketingWABA`
    (`marketing_store.go:45`) stamps only that mode's bot.
  - `connectedBot(wsID)` = first bound bot (`internal/httpapi/orders.go:670-681`), used by order
    notifications (`orders.go:656`) and the pet consent ask (`petshop_customers.go:266`). Becomes
    mode-aware (pet sends → pet bot; order → the order's mode).
  - No bot of that mode connected = "not connected" (existing error codes). **Never fall back to
    the other mode's number** (a pet receipt must not arrive from the hotel number).
  - Scheduled pet messages always send as `pet_shop`, whatever the active mode is when the worker
    runs.

## 4. Read paths that must filter by mode (grep, 2026-12-10, shared tree)
Rule: a store function that lists workspace data takes the mode; the handler passes the mode from
context. A bot-keyed read (conversations, events, knowledge) is safe once the bot itself is resolved
in-mode.

**Store (internal/bot)**
- Bots: `ListByWorkspace` `postgres.go:203`, `GetInWorkspace` `:224` (other mode → not found),
  `SaveInWorkspace` `:240` (stamps mode on insert; never changes it on update), `GetBotWithDraft`
  `draft_store.go:97`.
- Stats: `AggregateStatsByWorkspace` `postgres.go:516-593` (bots, conversations, events, needs reply,
  open WhatsApp orders, commerce orders, tokens, products, recent activity); hot-lead / needs-reply SQL
  `metrics.go:24`.
- Products: `ListProductsByWorkspace` `postgres.go:1135`, `SaveProductInWorkspace` `:1148`
  (+ bulk, import confirm `import_store.go`), `ListCategories` `categories.go:39`.
- Orders: `ListOrdersByWorkspace` `orders.go:262`, `GetOrderInWorkspace` `:281`, counter-bill insert
  (`counter_bill_store.go`, source `counter`), external orders, lead→order (`event_order.go`).
- Customers: `ListCustomersByWorkspace` `customers_spine.go:26`, `ResolveProfile` `profiles.go:126`
  (stamp membership), backfill (`backfill.go:36`).
- Marketing: `ListMarketingContacts` `marketing_store.go:80`, `ListMarketingTemplates` `:326`,
  `ListMarketingCampaigns` `marketing_campaign_store.go:46`, `ListOptedInContacts` `:122`,
  `CountBroadcastsSent` `:314`, `ListMarketingAutomations` `marketing_automation_store.go:34`,
  segments `marketing_segment_store.go:23`.
- Brain: snapshot `intel_snapshot.go` (Products mode only), `ResolveAudience` `intel_store.go:328`.
- Admin: `ListAdminWorkspaces` `postgres.go:389` returns every bot with its mode (unfiltered).
- Unchanged on purpose: `List()` `postgres.go:100` (Registry, all bots), `Get()` `:120`, quota store.

**Handlers (internal/httpapi)**
- `requireWorkspace` `auth.go:150-180`: put the mode in context at `:177`.
- `requireBotInWorkspace` `admin.go:242-256`: other-mode bot → 404 (covers every `/bots/{id}/*`
  route, `admin.go:70-92`, and `knowledge.go:53-59`).
- `listBots` `admin.go:1076`; `saveBot` `:1126`; `generateBot` / `improvePrompt` (`admin.go:68-69`:
  pass the active mode as a business-type hint, section 5); product handlers `admin.go:290`, `:349`;
  dashboard stats `:408`.
- `listOrders` `orders.go:569`, staff/preview order create (`orders.go:120`), `notifyCustomer` `:651`.
- `listCategories` `categories.go:25`; `listCustomers` `customers_360.go:36`.
- Marketing `marketing.go:105`, `:296`, `:488`, `:506`, `:627`, `:748`, `:795`, `:894`, `:958`.
- Pet: counter bill catalogue `petshop_bills.go:161` (pet products), receipts/templates
  `petshop_receipts.go:101`, `petshop_templates.go:110`, `:145`, `:234`.
- Embedded Signup `resolveBotForConnect` `embedded_signup.go:157-170`: today it attaches a new
  number to `bots[0]` of the workspace. In Pets with only the hotel bot this would **re-point the
  hotel bot's number**. Must resolve inside the active mode and, if that mode has no bot, create one
  stamped with the mode. A number already bound to the other mode's bot gets a clear 409
  ("This number is used by your Products-mode bot").
- Brain/intel: `intel_exec.go:125` `firstActiveBotID` (Products mode).
- Meera: `primaryBot` `assistant.go:124`, tools `:149-167`, `:177`, `:263`, `:334`, `:347`, `:379`,
  `:394`; `todays_brief` in Pets answers "not available in Pets yet".
- Instagram `instagram_webhook.go:250`: Products mode.

**Web: pages that assume "the first bot"** all go through `api.listBots()` + `primaryBot`
(`web/lib/api.ts:154`): `Sidebar.tsx:72-77`, `app/page.tsx:307`, `:345`, `setup/page.tsx:95`,
`orders/page.tsx:240`, `billing/page.tsx:610`, `broadcasts/templates/page.tsx:114`,
`broadcasts/automations/page.tsx:86`, `DailyBrief.tsx:131`, `:200`, `pets/EarlyAccess.tsx:30`,
`pets/WhatsAppCard.tsx:22`, `pets/customers/CustomerDetail.tsx:73`, `instagram/page.tsx:41`,
`website/new/page.tsx:100`, `lib/onboarding/useOnboarding.ts:94`. **Filtering `GET /api/bots` on the
server makes all of them mode-correct with no edit.** Web changes left:
1. `Sidebar.tsx:72-77` never clears `bot` (`if (b) setBot(b)`): on `vertical:updated` (and when the
   list is empty) reset it, or a stale hotel bot link survives a switch.
2. `/bots/[id]/*` for the other mode's bot (old bookmark): a 404 state that says "This bot belongs to
   your Products mode. Its chats are kept." + a link to the current mode's WhatsApp home or `/setup`.
3. `/setup` in Pets: pet wording ("Set up your shop's WhatsApp assistant"), and the "one bot per
   workspace" comment/logic (`setup/page.tsx:89-98`) becomes "one bot per mode".

## 5. Pets mode with no pet bot yet
- The owner sees the pet menu (`web/lib/nav.ts:67-83`). WhatsApp section shows only
  **Set up your bot** → `/setup` (`Sidebar.tsx:278-280`); the pet Today card (`WhatsAppCard`) shows its
  set-up CTA; Products/Orders show the empty Pets catalogue/orders with their normal empty states.
- **Creating the pet bot:** `/setup` as today (link or describe). The server stamps the bot
  `pet_shop` from the active mode and passes "pet shop" as the business type to generation and to
  improve-prompt, so the existing pet playbook line (`internal/bot/generate_config.go:136-141`) is
  used: no extra LLM call. The bot then gets the pet reply rules through `bot.Vertical`
  (`reply_rules.go:87-103`). Products found by the scrape go through the import review and land in
  Pets.
- **Connecting a number:** Configuration → Connect WhatsApp (`web/components/EmbeddedSignup.tsx`,
  `/bots/[id]/settings`) on the pet bot; the backend attaches it to the active mode's bot
  (section 4). Go-live rule unchanged (a live `pet_shop` or WhatsApp row).
- Pets signup: `VerticalBootstrap` → `POST /api/pet/activate` sets the mode before the owner reaches
  `/setup`; a bot created before activation lands in Products (risk, section 11).

## 6. Admin
- **Pet shop card** (`web/components/admin/PetShopAdminCard.tsx`):
  - Turn on (`:410-417`, today no confirm) gets a confirm: "Switch this workspace to Pets? The owner
    will see only Pets data. Their Products-mode bot, products, chats and leads are kept and come back
    if you switch back." Plus, when a Products-mode bot is bound: "+91 … keeps replying to customers
    while Pets is on; its chats are hidden from the owner until you switch back."
  - Turn off confirm (`:421-427`) becomes: "Switch back to Products mode? The owner sees their
    Products bot, products, chats and leads again. Pets data (bills, customers, pets, the Pets bot)
    is kept and comes back if you switch to Pets." Same live-number line for a bound Pets bot.
  - Start trial with `pet_mode:true` (PET_TRIAL_PLAN §3/§8) is the same switch: its success line adds
    "Products-mode data is kept."
- **Users detail** `/admin/users/[userId]` (`web/app/admin/users/[userId]/page.tsx:537-590`): each bot
  row shows a mode badge (Products / Pets) and "live on +91…" when bound; heading "Bots in workspace
  (n)" stays. `GET /api/admin/workspaces` returns `vertical` per bot (`ListAdminWorkspaces`,
  `postgres.go:389`). Users list: bot count unchanged; optional "2 modes" chip (deferred if tight).
- Admin endpoints stay unfiltered by mode (they are the operator's view of everything).

## 7. Slices (smallest safe order; each ships alone)

| # | Owner | Owns (no overlap with a parallel slice) | What | Acceptance checks (runnable) | Evidence |
|---|---|---|---|---|---|
| S1 | db-architect | `migrations/0062_*.sql`, `internal/bot/mode_migration_test.go` (new), `docs/kb/STATE.md` migrations block | Columns + defaults on bots, products, categories (+ per-mode name index), orders, marketing_templates, marketing_campaigns, marketing_automations, import_jobs; profile membership. Data backfill: `orders.source='counter'` → `pet_shop`; membership: `''` for every profile with a general bot message / non-counter order / marketing contact, `pet_shop` for subjects or counter bills. No read changes. | (a) clean boot on a fresh DB in `ss-testpg`; (b) migration re-run = no-op (hash); (c) after migrate on a seeded fixture: every non-counter row `vertical=''`, counter orders `pet_shop`; (d) `go test ./...` unchanged | command + last lines of output for a–d |
| S2a | backend-engineer | `internal/httpapi/auth.go`, `admin.go`, `embedded_signup.go`, `orders.go`, `categories.go`, `petshop_bills.go`, `petshop_customers.go`; `internal/bot/postgres.go`, `processor.go`, `vertical_rules.go`, `categories.go`, `orders.go`, `counter_bill_store.go`, `event_order.go`, `import_store.go`, `metrics.go`, `marketing_store.go` (creds only), `registry*.go`, `store.go` (FileStore = mode ''); `internal/scheduler/sender.go`; `internal/httpapi/order_lifecycle.go`; their tests | Mode in context; bots, stats, products, categories, orders filtered + stamped; `requireBotInWorkspace` mode-strict; reply path by bot mode; every send selector by mode; ES connect in mode. **This slice fixes the founder's bug.** | (1) `TestModeGeneralByteIdentical`: golden JSON of `/api/bots`, `/api/stats`, `/api/products`, `/api/categories`, `/api/orders`, `/api/bots/{id}/conversations`, `/events` for a general workspace, captured on current `main` and checked into testdata, equal after; (2) `TestModePetNeverReturnsGeneral`: a workspace with rows in both modes, active `pet_shop`: every listed endpoint returns zero `''` rows, and the reverse; switch back → original rows identical (nothing deleted); (3) hotel bot in a Pets workspace: catalogue = hotel products, prompt has no pet block; pet bot: pet products + pet block; (4) send selectors: pet consent ask / receipt / reminder use the pet bot's number; with only a Products number bound → `not_connected`, nothing sent; (5) ES connect in Pets with only a bound hotel bot → new pet bot, hotel `phone_number_id` unchanged; (6) quota: replies from both numbers count in one workspace allowance; (7) `webhook_e2e_test.go`, `TestPreflightEveryRoute`, full DB-gated suite green | commands + output; diff of golden files = none |
| S2b | backend-engineer (after S2a) | `internal/httpapi/marketing.go`, `automation_drafts.go`, `petshop_receipts.go`, `petshop_templates.go`, `customers_360.go`, `intel_exec.go`, `assistant.go`, `admin_pet.go`; `internal/bot/marketing_*store.go`, `customers_spine.go`, `profiles.go`, `backfill.go`, `intel_snapshot.go`, `intel_store.go` | Broadcast templates/campaigns/automations per mode; audience per mode membership; Products `/customers` excludes pet-only people; Brain reads `''` only; Meera tools per mode | (1) broadcast in Pets to an audience never includes a contact with only `''` membership (and reverse); (2) Pets receipt templates not listed on Products `/broadcasts/templates`; (3) Brain snapshot of a dual-mode workspace = snapshot of its `''` rows only; (4) Meera `setup_status` in Pets with no pet bot says "none yet"; (5) golden byte-identical test extended to `/api/marketing/*`, `/api/customers`, `/api/brief` | commands + output |
| S3 | frontend-engineer (parallel to S2b, after S2a deployed to local) | `web/components/Sidebar.tsx`, `web/app/bots/[id]/layout.tsx`, `web/app/setup/page.tsx`, `web/lib/pets.ts` (copy), `web/lib/help/pet-shop.tsx` (one paragraph) | Section 4 web items 1–3 | 375 px + desktop, light theme (Pets is light-only): switch the test workspace mode locally and see menu, sidebar WhatsApp links, Products, Orders, Leads change with no reload artefacts; old hotel bot URL shows the kept-data 404; `npm run build` green | routes opened, widths, screenshots described |
| S4 | frontend-engineer + backend-engineer (one after the other) | `web/components/admin/PetShopAdminCard.tsx`, `web/app/admin/users/[userId]/page.tsx`; `internal/bot/postgres.go` `ListAdminWorkspaces` only (after S2a merged) | Section 6 | Admin: Turn on / Turn off confirm copy exactly as section 6; live-number line appears only when the other mode's bot is bound; bot rows show mode badge; normal user gets 403 on the admin API | admin + non-admin walk |
| S5 | backend-engineer | `internal/assistant/kb.md`, `kb_pets.md` | Meera knows "Pets and Products are kept apart; switching is done by SmartSeller" | `TestLiveMeera` (BLOCKED until the new `GEMINI_API_KEY` is local) | output or BLOCKED line |

Hand-off order: S1 → S2a → (S2b ‖ S3) → S4 → S5. S2a is the load-bearing and riskiest slice (reply
hot path + which number sends); it ships alone first and is checked on the live test account.

## 8. Operator journey table

| Question | Answer (route + file) |
|---|---|
| Who uses it? | Operator (admin), owner, customer (on either number) |
| Active mode — who sets it | Admin: `/admin/users/[userId]` → Pet shop card **Turn on / Turn off** (`web/components/admin/PetShopAdminCard.tsx:400-427`, `PUT /api/admin/workspaces/{wsID}/vertical`) or **Start trial** with pet mode (`POST …/pet/trial`, *in flight*). Owner: pets signup (`web/components/VerticalBootstrap.tsx` → `POST /api/pet/activate`, `''`→`pet_shop` only). Owner toggle: later (section 9). |
| — who sees it | Owner: the menu (`web/lib/nav.ts`) and every list. Admin: the card's On/Off badge (`PetShopAdminCard.tsx:396`) + per-bot mode badges (S4). |
| — who undoes it | Admin, same card (Turn off). Owner cannot (by design, until the toggle). |
| Bot mode — set / see / undo | Set by the server at creation from the active mode (`/setup`, `web/app/setup/page.tsx` → `POST /api/bots`). Seen: admin bot rows (S4). Undo: not offered (moving a bot between modes is deferred; deleting it is not a Phase 1 owner control). |
| How the operator knows it worked | Card badge flips; success line "Pet mode on. Products-mode data is kept."; bot rows show their modes. Failure: the card's existing error line (`vertical_conflict`, network). |
| Admin switches a workspace to Pets | Confirm copy (section 6) → owner's next load shows Pets menu, empty Pets lists or Pets data, "Set up your bot" if no Pets bot. Products bot keeps replying on its number (warned in the confirm). |
| Admin switches back | Products data reappears exactly as before (gate test S2a-2). Pets data kept. |
| Owner signs in (Pets, no Pets bot) | `/pet` Today with WhatsApp set-up card → `/setup` → Pets bot → `/bots/[id]/settings` Connect WhatsApp. |
| Owner signs in (Products) | Unchanged CRM; pet-only customers and Pets bot not visible. |
| Customer messages the Products number | Routed by `phone_number_id` to the Products bot; Products catalogue and rules; counts in the workspace quota; visible only in Products mode. |
| Customer messages the Pets number | Routed to the Pets bot; Pets catalogue, no-medical-advice rules; visible only in Pets mode; receipts/reminders go out from this number only. |
| Customer sends STOP to either number | Workspace-wide opt-out (Q2): broadcasts and reminders from both numbers stop. |
| What we tell the founder after deploy | "On `/admin/users/<test account>` → Pet shop card, Turn off, confirm; open the CRM as the test account: hotel bot, rooms, chats are back. Turn on, confirm: Pets is empty of hotel data." Each control above is opened by QA. |

NO SCREEN (accepted, deferred): moving a bot or a number from one mode to the other; the owner's
own mode toggle.

## 9. The later owner toggle (no rework)
- Mode lives only on rows + `workspaces.vertical`; the active mode is resolved once per request on
  the server. The toggle = an owner endpoint that sets `workspaces.vertical` to another mode the
  workspace **owns** (owned = has a bot or an entitlement in that mode), plus a switcher at the top
  of the sidebar. No query, column or page changes.
- Nothing per user: staff on the same workspace see the same mode (same as today).
- `localStorage["ss-vertical"]` stays an anti-flash cache only, never the source.

## 10. Reviewers
- **db-architect:** S1 (schema, backfill, index change on `categories`). Required.
- **security-auditor:** S2a + S2b. Mode is a data boundary inside a tenant, and S2a changes which
  number a customer message is sent from (PII going to the wrong business number) and the
  Embedded Signup attach path. Required.
- **code-reviewer + qa-blackbox:** every slice. QA walks section 8 on the real screens; verdict line
  "Operator journey: walked".
- **product-designer:** S3 + S4 copy (confirm texts, kept-data 404, `/setup` Pets wording). Light.
- Skipped: none.

## 11. Risks
- **Reply hot path** (S2a): catalogue and rules move from workspace to bot mode. `webhook_e2e_test.go`
  + the byte-identical golden test are the guard; check the two bound live bots on prod after deploy
  (no unsolicited sends; read their next real reply in the inbox).
- **Wrong-number sends** if any `MarketingCreds` / `connectedBot` caller is missed: grep both names
  after S2a and S2b; each caller must pass a mode. Today prod has 0 workspaces with two bound
  numbers, so the risk is future, not current.
- **Test-account backfill:** its products all become Products mode (we cannot tell which were added
  in Pets). Pets catalogue starts empty there; QA re-adds pet items. Disposable test data.
- **Hidden live chats:** the inactive mode's number keeps replying while its inbox is hidden; a
  needs-reply chat there waits unseen until a switch back. Admin confirm warns; the owner toggle is
  the real fix.
- **Bot created before `/api/pet/activate`** lands in Products: QA the pets-signup path once.
- **Clinic:** the closed value set is enforced in several CHECK constraints after S1; adding clinic
  touches each (db-architect may prefer one lookup table).
- **Shared tree:** `internal/httpapi/{cors,admin,public}.go` in the shared tree are pre-fix copies
  (STATE.md): S2a owns `admin.go` and must build on the `0036bb0` version.

## 12. Open questions for the founder (each changes the build)
1. **Should a live number of the inactive mode keep replying?** Recommend **yes**: switching mode
   only changes what the CRM shows; silencing a live number would drop real customers. Alternative
   (pause it) needs a pause flag + admin control.
2. **STOP on one number: stop both, or only that number's mode?** Recommend **both** (one business,
   one opt-out, already how the code works). Per-mode opt-out needs a mode on the opt-out record.
3. **A person who is a customer in both modes: one shared profile (name/phone edits show in both)
   or two separate ones?** Recommend **one profile with per-mode membership**: no duplicate identity,
   merge stays simple. Two profiles would change the per-workspace phone unique key and every FK.

## 13. KB updates in the same change
- `docs/kb/features/pet-mode.md`: gates section gets "mode = which data is shown; each mode keeps
  its own bot, products, orders, chats"; invariant "switching mode deletes nothing".
- `docs/kb/product/SURFACES.md`: Pet shop card confirm copy, bot mode badges, `/bots/[id]` other-mode
  state, `/setup` per mode.
- `docs/kb/STATE.md`: migration 0062 reserved/used; in-flight line.
- `docs/kb/decisions/LOG.md`: the founder decision line (hand-back).
- `docs/kb/product/GLOSSARY.md`: "Mode (Products mode / Pets)".

## 14. Founder answers (2026-12-10) — these win over §12 recommendations
1. Inactive mode's live number **keeps replying** (as recommended).
2. STOP on one number stops **only that number / that mode** (NOT both, overrides the recommendation): opt-out becomes per mode. S2b must make the STOP opt-out, broadcast audience and consent checks per (workspace, mode) — the schema spec's "STOP/opt-out workspace-wide" (MODE_SEPARATION_SCHEMA A3) is superseded for opt-out.
3. One customer record per phone, **tagged by mode** (as recommended).
4. Re-subscribe after a per-mode STOP (2026-12-10): **both** — the customer replies START (or similar) to that mode's number, which removes their `contact_opt_outs` row for that mode; AND staff can turn them back on for the active mode in the CRM (contact / pet-customer screen). In S2b scope. Open detail for S2b scoping: what START does to a legacy all-mode opt-out (pre-0062 STOPs in marketing_contacts), keeping the safe side by default.
Orchestrator ruling on backfill (schema spec A2 vs this plan): use THIS plan's rule — every existing row `''` except counter-bill orders → `pet_shop`. The test account's hotel bot belongs to Products mode (founder intent), so A2 ("take the workspace's current vertical") is rejected.
