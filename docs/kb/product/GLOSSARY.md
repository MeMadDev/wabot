# GLOSSARY — one line per term, with the file that defines it

verified: 2026-12-10

| Term | Meaning | Defined in |
|---|---|---|
| **Workspace** | One business's tenant. Every bot, product, order and customer belongs to one. | `internal/bot/workspace.go`, table `workspaces` |
| **Mode / vertical** | Which CRM a workspace opens: products (`''`), pets (`'pet_shop'`), later clinic. One at a time. | `workspaces.vertical` (`migrations/0050_workspace_vertical.sql`), `web/lib/vertical.ts` |
| **Pet mode** | The pets look and menu on the shared CRM. | `web/lib/nav.ts` (`PET_SHOP`), `docs/kb/features/pet-mode.md` |
| **Bot** | One AI assistant: prompt, templates, optional WhatsApp number. | `internal/bot/bot.go`, table `bots` |
| **Live bot / bound bot** | A bot with a `phone_number_id`: it answers real customers. | `docs/kb/STATE.md` |
| **Meera** | (1) `smartseller-assistant`, our own sales bot on WhatsApp and the site widget. (2) The read-only helper inside the CRM. | (2) `internal/assistant/assistant.go` |
| **Product (SKU)** | Something we sell: `whatsapp`, `website`, `reviews`, `instagram`, `marketing`, `all_access`, `pet_shop`. Not the same as a catalogue product. | `internal/products/products.go` |
| **Catalogue product** | An item a business sells to its customers. Written only on `/products`. | `internal/bot/products.go`, `/api/products` |
| **Price book** | The admin-edited table of SmartSeller's own plan prices and status. | table `product_pricing`, `/admin/pricing`, `GET /api/plans` |
| **Entitlement** | A workspace's state for a product: `test`, `active`, `past_due`, `canceled` (or no row). | table `workspace_products`, `internal/products/products.go` |
| **Live (entitlement)** | `active`, or `past_due` inside the grace window. Only live unlocks real sends. | `products.Live` |
| **Satisfies** | The one rule for "which entitlements make this product live" (All-Access for a pillar; Pets for WhatsApp). | `products.Satisfies` |
| **Grant** | An admin setting a product's state for a workspace, without payment. | `/admin/users/[userId]`, `PUT /api/admin/workspaces/{wsID}/products/{sku}` |
| **Setup mode** | Pet tools in state `test`: bills save, nothing sends. Was labelled "Grant trial" on the admin card. | `docs/plans/PET_TRIAL_PLAN.md` |
| **Free trial (Pets)** | A timed, admin-granted `pet_shop` row: `active`, period `trial`, with an end date. In flight. | `products.PeriodTrial`, `internal/trial/` |
| **Go-live gate** | The check that a workspace is live before any real WhatsApp send. | `Processor.CheckWhatsAppSend` (`internal/bot/processor.go`) |
| **Quota / allowance** | Messages included per month, plus bought packs. | `internal/bot/quota.go` |
| **Pack** | A purchasable block of extra messages. | `internal/bot/quota.go`, `web/lib/messagePacks.ts` |
| **Test chat** | The free in-app chat with a bot; never touches WhatsApp. | `/bots/[id]/test`, `POST /api/bots/{id}/message` |
| **Template (bot)** | A fixed reply the AI may pick by name; the server substitutes the exact content. | `bots.templates`, `internal/bot/match.go` |
| **Template (WhatsApp / Meta)** | A message format approved by Meta, needed outside the 24-hour window. | `internal/whatsapp/templates.go`, `/broadcasts/templates` |
| **Notify kind** | A hidden message the AI emits for staff: `order`, `enquiry`, `complaint`, `unanswered`. | `internal/outbound/message.go` |
| **Lead** | An order or enquiry event shown on the Leads screen; a complaint is never a hot lead. | table `events`, `/bots/[id]/orders` |
| **Spine** | The unified customer profile (phone-first) across channels. Not `internal/customer`, which is storefront buyer accounts. | table `customer_profiles` (`migrations/0010_customer_profiles.sql`), `internal/bot/customers_spine.go` |
| **Subject** | The thing a customer's record is about in a vertical (a pet). | `migrations/0051_subjects.sql`, `internal/subjects/` |
| **Counter bill** | A bill made at the shop counter in pet mode; sends a WhatsApp receipt. | `internal/petshop/bill.go`, `/pet/bill` |
| **Consent** | A contact's yes/no for reminders. | `migrations/0054_contact_consents.sql`, `internal/consent/` |
| **Send window** | Hours in which automated messages may go out. | `migrations/0056_workspace_send_windows.sql` |
| **Price token** | `{{price.<sku>.<field>}}` in bot or Meera copy, filled from the price book on every reply. | `internal/bot/price_tokens.go` |
| **Business facts** | Owner-taught facts injected into every reply prompt. | table `bot_knowledge`, `internal/knowledge/` |
| **The Brain / Daily Brief** | The recommendation engine and its morning list. | `internal/intel/` |
| **Embedded Signup** | Meta's one-click flow to connect a business's WhatsApp number. | `internal/whatsapp/onboarding.go` |
| **Tech Provider** | Our Meta status: the business pays Meta directly; we do not resell messages. | `docs/kb/product/DOMAIN.md` |
| **Development (dev)** | One "build the X" effort on the ticket board, with a slug. | `internal/devflow/devflow.go` |
| **Ticket** | A unit of agent work in a development: stage `scope`/`build`/`review`, a status, comments. | `cmd/ticket`, `/admin/dev-flow` |
| **Slice** | An independently shippable part of a development (S0, S1, …). | the plan in `docs/plans/` |
| **Live gate** | A check that can only be done against production (for example a real second number). | `docs/plans/PHASE1_LAUNCH.md` |
| **Operator** | Us, acting in the admin panel for a customer. | `docs/kb/features/admin-panel.md` |
| **Orchestrator** | The main Claude session: opens tickets, runs agents, commits. Does not code features. | `CLAUDE.md` |
| **Reviewer account** | `smartseller.service@gmail.com`: holds Meera; never seed test data there. | `docs/kb/STATE.md` |
| **Storefront freeze** | Published stores must render byte-identically; redesigns go behind `Theme.TemplateVersion`. | `.claude/rules/web.md` |
