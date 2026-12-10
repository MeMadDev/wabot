# SURFACES — every screen, who uses it, what it controls

verified: 2026-12-10, built from `web/app/**/page.tsx`, `site/app/**/page.tsx` and the route
registrations in `internal/httpapi/*.go` (not from memory).

**Rule: a state, flag, grant or setting with no row here has no screen.** Then it is not something
you can tell the founder or an owner to use: the feature is incomplete (skill `operator-journey`).
Before citing a row to anyone, open the file: rows marked *in flight* are uncommitted and moving.
Update this file in the same change that adds, moves or removes a screen or control.

File paths are under `web/app/` unless they start with `web/`, `site/` or `internal/`. API paths
are registered in `internal/httpapi/admin.go` (workspace), `platform_admin.go` (admin),
`petshop.go` (pet), `marketing.go`, `knowledge.go`, `website.go`, `public.go`, `webhook.go`.

## 1. Owner CRM (`app.smartseller.in`, signed in, workspace-scoped)

Menu: `web/lib/nav.ts` (`STANDARD` for products mode, `PET_SHOP` for pet mode), drawn by
`web/components/Sidebar.tsx`. Shell: `web/components/Chrome.tsx` (also mounts Meera, the renew
banner and the message-limit popup).

| Route | File | What it controls | Backing endpoints |
|---|---|---|---|
| `/` | `page.tsx` | Dashboard: stats, Daily Brief, channel cards, business name. In pet mode redirects to `/pet` | `GET /api/stats`, `/api/workspace`, `/api/bots`, `/api/brief` |
| `/setup` | `setup/page.tsx` | Create the mode's bot (one bot per mode; by hand or generated from a link). In pet mode titled "Set up your shop's WhatsApp assistant" / "Your shop's WhatsApp assistant is set up" (`web/lib/pets.ts`). With a bot already made and no number connected it shows **Connect WhatsApp** → `/bots/{id}/settings#connect` (every "Connect WhatsApp" link resolves through `web/lib/connectWhatsApp.ts`) | `POST /api/bots`, `POST /api/bots/generate`, `GET /api/bots` |
| `/bots/[id]` | `bots/[id]/page.tsx` | WhatsApp overview: plan badge, stats, enable an already-disabled bot. A bot of the other mode or an unknown id shows `web/components/BotNotInMode.tsx` on every `/bots/[id]/*` page (404 `bot_in_other_mode`: "This bot belongs to your Products/Pets mode", chats kept; plain 404: "We couldn't find this bot"), linking to this mode's bot or `/setup`. In pet mode the bot's pages are tabs under the header (`web/components/pets/PetBotTabs.tsx`: Conversations · Leads · Overview · Teach your bot · WhatsApp settings · Test chat) and the sidebar has one "WhatsApp inbox" item; Broadcasts is a card here; no templates/prompt details card | `GET /api/bots/{id}`, `GET /api/bots/{id}/stats`, `PUT /api/bots/{id}` |
| `/bots/[id]/chats` | `bots/[id]/chats/page.tsx` | Conversations inbox: reply, send media, pause the AI per chat | `/api/bots/{id}/conversations…` (`reply`, `media`, `pause`) |
| `/bots/[id]/orders` | `bots/[id]/orders/page.tsx` | "Leads": orders, enquiries, complaints from chats; mark handled; convert to an order | `GET /api/bots/{id}/events`, `POST …/events/{eventId}/handle` |
| `/bots/[id]/teach` | `bots/[id]/teach/page.tsx` | Teach your bot: facts, unanswered questions, business type | `/api/bots/{id}/knowledge…` |
| `/bots/[id]/settings` | `bots/[id]/settings/page.tsx` | "Configuration" ("WhatsApp settings" in pet mode, where the prompt and templates are hidden behind a Teach your bot card): prompt and templates (draft → publish), **Connect WhatsApp** (`web/components/EmbeddedSignup.tsx`) | `PUT /api/bots/{id}/draft`, `POST …/publish`, `POST …/discard`, `POST /api/whatsapp/embedded-signup` |
| `/bots/[id]/test` | `bots/[id]/test/page.tsx` | Test chat (free, never sends on WhatsApp) | `POST /api/bots/{id}/message` |
| `/bots/[id]/products` | `bots/[id]/products/page.tsx` | Pointer to `/products` only | — |
| `/broadcasts` | `broadcasts/page.tsx` | Redirects to `/broadcasts/campaigns` | — |
| `/broadcasts/campaigns` | `broadcasts/campaigns/page.tsx` | Create, preview, send, resume a campaign; analytics. Lists and sends the active mode's campaigns only; another mode's campaign answers 404 and shows "This campaign isn't in this mode" (`web/lib/api.ts`) | `/api/marketing/campaigns…` |
| `/broadcasts/templates` | `broadcasts/templates/page.tsx` | WhatsApp message templates: draft, submit to Meta, sync status | `/api/marketing/templates…`, `/api/marketing/connection` |
| `/broadcasts/automations` | `broadcasts/automations/page.tsx` | Order-update messages per order event (Products mode only: in pet mode 409 `automations_not_in_mode`, page shows "Order updates (automations) are available in Products mode.") | `/api/marketing/automations…` |
| `/products` | `products/page.tsx` | The ONLY place the catalogue is written: products, categories, photo, import, scan | `/api/products…`, `/api/categories…`, `/api/import…`, `POST /api/uploads` |
| `/orders` | `orders/page.tsx` | Orders list, status changes (send WhatsApp updates), ship. A counter bill opens with its payment line and **Record payment** for a due bill (`web/components/pets/PaymentPanel.tsx`, Cash/UPI + date) | `/api/orders…`, `POST /api/orders/{id}/ship`, `GET /api/pet/bills/{id}`, `POST /api/pet/bills/{id}/payment` |
| `/customers`, `/customers/[phone]` | `customers/page.tsx`, `customers/[phone]/page.tsx` | Customer list and profile of the active mode; edit and merge only customers of that mode (404 `customer_not_in_mode`). Spent shows "· ₹X due" when a counter bill is unpaid (`total_due`). **Re-subscribe** (`web/components/ResubscribeButton.tsx`, shown only while opted out, optional "Why?" reason) turns WhatsApp messages back on for this mode only | `/api/customers…`, `POST /api/customers/{phone}/resubscribe` |
| `/billing` | `billing/page.tsx` | "Subscriptions": my plan, usage, buy / cancel a plan, message packs. Plan cards: `web/components/billing/ProductCard.tsx` (admin-granted plans show "Free (admin-granted)", no price or renewal). In pet mode: a SmartSeller Pets row by trial stage (`web/components/pets/PetToolsPlanRow.tsx`, incl. "Ask for more time"); WhatsApp AI shows **Included** while Pets is on; message packs only once WhatsApp is live | `GET /api/billing/overview`, `GET /api/plans`, `POST /api/billing/checkout|verify|cancel`, `/api/billing/messages/*`, `GET /api/usage/whatsapp` |
| `/settings` | `settings/page.tsx` | Business name, appearance (light/dark), AI takeover pause, account, your products; in pet mode the receipts card (`web/components/pets/PetSettingsCard.tsx`) | `GET/PUT /api/workspace`, `/api/pet/settings/send-window`, `/api/pet/templates…` |
| `/help`, `/help/[slug]` | `help/page.tsx`, `help/[slug]/page.tsx` | Documentation Center (content: `web/lib/help/`) | none (static) |
| `/connector` | `connector/page.tsx` behind `connector/layout.tsx` | Locked "coming soon" in Phase 1 (WooCommerce, Shiprocket) via `web/components/ComingSoonLock.tsx` | `/api/connections…`, `/api/delivery` |
| `/website`, `/website/new`, `/website/editor`, `/website/preview`, `/website/discounts` | `website/**/page.tsx` | Website builder (not sold in Phase 1) | `/api/website…` |
| `/reviews`, `/reviews/feedback`, `/reviews/settings` | `reviews/**/page.tsx` | Reviews (not sold in Phase 1) | `/api/reputation…` |
| `/instagram` | `instagram/page.tsx` behind `instagram/layout.tsx` | Locked "coming soon" in Phase 1 (`web/components/ComingSoonLock.tsx`); connect + funnels stay built behind it (review not submitted) | `/api/instagram…` |
| `/marketing` | `marketing/page.tsx` | Ads teaser (locked) | — |
| `/payments` | `payments/page.tsx` | The store's own Razorpay keys; visible to platform admins only (`adminGate`) | `GET/PUT/DELETE /api/payments`, `POST /api/payments/test` |
| Meera panel (every CRM page) | `web/components/MeeraAssistant.tsx` | Read-only helper chat; floats bottom-right above any page dock (`web/lib/floating.ts`) | `POST /api/assistant/chat` |
| Setup guide pill (every CRM page) | `web/components/onboarding/SetupGuide.tsx`, steps in `web/lib/onboarding/videos.ts` | Getting-started checklist. In pet mode a pet-shop checklist ticked only from real data (trial, WhatsApp number, products, receipt templates submitted, first bill, one customer asked about reminders) | `GET /api/bots`, `/api/products`, `/api/pet/trial-request`, `/api/pet/templates`, `/api/pet/bills`, `/api/pet/customers` |
| Any unknown URL | `not-found.tsx` (`web/components/NoticePage.tsx`) | Styled 404 with a way back; on a store host a plain notice with no CRM links | none |

## 2. Pet mode (same CRM; workspace `vertical = 'pet_shop'`)

Shown when `GET /api/pet/status` reports the vertical (`web/components/VerticalProvider.tsx`).
Self-serve switch to pet mode (`POST /api/pet/activate`, from `web/app/login/page.tsx` and
`web/components/VerticalBootstrap.tsx`) works only on a workspace with no Products bot, product or
order; otherwise 409 `admin_switch_required` and only the admin **Turn on** (Pet shop card, §3) switches it.
Tool screens need an admin `pet_shop` grant; without it they show the Early access card
(`web/components/pets/EarlyAccess.tsx`). Pet API routes: `internal/httpapi/petshop.go`.

| Route | File | What it controls | Backing endpoints |
|---|---|---|---|
| `/pet` | `pet/page.tsx` | Today: WhatsApp card, setup banners, today's bills and receipts | `GET /api/pet/status`, `GET /api/pet/today` |
| `/pet/bill` | `pet/bill/page.tsx` (`web/components/pets/bill/CounterBill.tsx`) | Counter bill: customer, items, send receipt on WhatsApp, undo | `POST /api/pet/bills`, `DELETE /api/pet/bills/{bid}`, `GET /api/pet/customers/lookup` |
| `/pet/customers`, `/pet/customers/[id]` | `pet/customers/page.tsx`, `pet/customers/[id]/page.tsx` | Customers & pets: pet profiles, reminder consent (ask / record; Ask needs a connected number; reminders marked coming soon; **Re-subscribe** in `web/components/pets/customers/ConsentCard.tsx` while opted out, same endpoint as `/customers/[phone]`), bills with **Record payment** on a due bill | `/api/pet/customers…`, `/api/pet/pets…`, `…/consent`, `…/consent/ask`, `GET /api/pet/bills/{id}`, `POST /api/pet/bills/{id}/payment` |
| `/pet/reminders` | `pet/reminders/page.tsx` | Who gets reminders, who stopped them | `GET /api/pet/customers` |
| Receipts card on `/settings` | `web/components/pets/PetSettingsCard.tsx` | Send window; submit the receipt templates to Meta | `GET/PUT /api/pet/settings/send-window`, `GET /api/pet/templates`, `POST /api/pet/templates/submit` |
| Request free trial / Ask for more time | `web/components/pets/TrialRequestForm.tsx`, stage copy in `web/lib/pets/trial.ts` (`TRIAL_STAGE`) | Owner asks for the free trial, or for more time after it ends; a revoked shop sees "Your pet tools are paused" | `GET/POST /api/pet/trial-request` |

## 3. Admin panel (`/admin/*`, platform admins only)

Gate: `admin/layout.tsx` (reads `GET /api/admin/me`; a non-admin sees only an "Admin access only" card with a link back, `AdminOnly` in `web/components/AdminShell.tsx`); server side `requirePlatformAdmin` in
`internal/httpapi/platform_admin.go`. Menu: `web/components/AdminShell.tsx`.

| Route | File | What the operator controls | Backing endpoints |
|---|---|---|---|
| `/admin` | `admin/page.tsx` | Platform snapshot | `GET /api/admin/users`, `/bots`, `/workspaces` |
| `/admin/users` | `admin/users/page.tsx` | All accounts; filters: plan, WhatsApp, pet shop (*in flight*: "Pet shops", "Waiting for approval") | `GET /api/admin/users`, `GET /api/admin/workspaces` |
| `/admin/users/[userId]` | `admin/users/[userId]/page.tsx` | **Everything per customer:** plan label; **Grant / Revoke each product**; the **Pet shop card**; bot rows show a Products/Pets mode badge and 'live on +91…'; WhatsApp usage + add messages; payments ledger (plan names, not skus); reset workspace (type-to-confirm) | `PUT /api/admin/users/{uid}/plan`, `PUT /api/admin/workspaces/{wsID}/products/{sku}`, `GET …/billing`, `GET …/usage`, `POST …/message-packs`, `POST …/reset` |
| ↳ Pet shop card | `web/components/admin/PetShopAdminCard.tsx` | **On `main`:** Pet mode **Turn on / Turn off** (sets the vertical; both ask to confirm, saying data is kept and which live number keeps replying); pet tools **Grant trial** (state `test` = setup only, nothing sends) · **Make active** · **Revoke** (keeps the row as `canceled`, so the owner sees "paused", not "Try free"). **Extend…** prefills the days left, refuses over 90 and warns when the new end date is earlier. ***In flight:*** request box with **Start 15-day / 1-month trial · Custom… · Decline**, then **Extend… · End trial now**; "Grant trial" renamed **Setup only (nothing sends)**; pilot health (`web/components/admin/PetPilotHealth.tsx`) | `PUT /api/admin/workspaces/{wsID}/vertical`, `PUT …/products/pet_shop`, `GET …/pet`; in flight: `POST`/`DELETE …/pet/trial`, `GET /api/admin/trial-requests`, `POST /api/admin/trial-requests/{id}/decline` |
| `/admin/workspaces` | `admin/workspaces/page.tsx` | Tenants and channel status; links to the user page | `GET /api/admin/workspaces` |
| `/admin/bots` | `admin/bots/page.tsx` | Every bot; clean up orphan workspaces | `GET /api/admin/bots`, `POST /api/admin/workspaces/cleanup-orphans` |
| `/admin/pricing` | `admin/pricing/page.tsx` | **The price book** (plan totals, status live / coming soon) | `GET /api/admin/pricing`, `PUT /api/admin/pricing/{sku}` |
| `/admin/agents` | `admin/agents/page.tsx` | The Brain's default skills; per-workspace overrides and goals | `/api/admin/agents…`, `/api/admin/workspaces/{wsID}/agents…`, `…/goals` |
| `/admin/reviews` | `admin/reviews/page.tsx` | Per-client reputation settings | `GET/PUT /api/admin/reputation/{wsID}` |
| `/admin/tasks` | `admin/tasks/page.tsx` | Admin to-do board | `/api/admin/tasks…` |
| `/admin/dev-flow`, `/admin/dev-flow/[id]` | `admin/dev-flow/page.tsx`, `admin/dev-flow/[id]/page.tsx` | Read-only ticket board (writes: `cmd/ticket` CLI) | `GET /api/admin/developments`, `…/{id}` |
| `/admin/logs` | `admin/logs/page.tsx` | Requests, outbound, AI logs; ask-the-logs | `GET /api/admin/logs/*`, `POST /api/admin/logs/ask` |
| AI health banner | `web/components/AIHealthBanner.tsx` | Red banner when the reply model is failing | `GET /api/admin/ai-health` |

**No screen exists for:** editing a bot's `phone_number_id` by hand; changing `WHATSAPP_ENFORCE_PLAN`
(Render env); setting a clinic vertical (only `pet_shop` is allowed); switching one user between
two products (a later idea, not built).

## 4. Sign-in pages (no shell)
`/login` `login/page.tsx` · `/signup` `signup/page.tsx` (`?vertical=pet_shop` gives the pets look,
*in flight*) · `/forgot-password` `forgot-password/page.tsx` · `/reset-password`
`reset-password/page.tsx`. Shared frame: `web/components/AuthShell.tsx`. Auth is Supabase.

## 5. Public pages served by `web/` (no sign-in)
| Route | File | What it is | Backing endpoints |
|---|---|---|---|
| `<slug>.smartseller.in` → `/storefront/[slug]` (+ `/about`, `/contact`, `/p/[handle]`, `/policies/[handle]`) | `storefront/[slug]/**/page.tsx`, routed by `web/middleware.ts` | A merchant's published store | `/public/site/{slug}…` |
| `/chat/[botId]` | `chat/[botId]/page.tsx` | Public web chat with a bot (off by default per bot) | `GET /public/bots/{id}`, `POST /public/chat/{id}` |
| `/review/[id]` | `review/[id]/page.tsx` | Review landing page from a QR code | `/public/review/{id}…` |

## 6. Marketing site (`site/`, static)
| Route | File | What it is |
|---|---|---|
| `smartseller.in/` | `site/app/(main)/page.tsx` | Landing page; pricing reads `GET /public/plans` (`site/lib/products.ts`) |
| `/privacy`, `/terms`, `/refund`, `/data-deletion` | `site/app/(main)/*/page.tsx` | Legal pages |
| `pets.smartseller.in` → `/pets` | `site/app/(pets)/pets/page.tsx`, routed by `site/proxy.ts` | SmartSeller Pets landing (copy: `site/lib/pets.ts`) |

## 7. Endpoints with no screen of ours (called by others)
`GET /healthz` · `GET/POST /webhook` (Meta WhatsApp) · `GET/POST /webhook/instagram` ·
`GET /instagram/callback` · `POST /webhook/shiprocket` · `POST /public/billing/webhook`
(platform Razorpay) · `POST /public/site/{slug}/razorpay/webhook` (a store's own Razorpay) ·
`GET /public/plans`. All registered in `internal/httpapi/webhook.go` and `internal/httpapi/public.go`.
