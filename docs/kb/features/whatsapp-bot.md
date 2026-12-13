# WhatsApp bot (webhook → reply)

verified: 2026-12-13 (reply-language: files and functions checked in the code; flow run by QA against a local server with a fake model)

## What it does, for whom
An AI assistant answers a business's customers on the business's own WhatsApp number: prices
from the owner's list, orders, enquiries, bookings, 24/7. Staff watch and take over in the inbox.
Status: **live, the Phase 1 product.** Real sends need a live WhatsApp plan
(`docs/kb/features/billing-quota.md`); the test chat is free.

## Journeys
**Customer**
1. Messages the business's WhatsApp number → Meta calls `POST /webhook`
   (`internal/httpapi/webhook.go`; signature verified, deduplicated, processed off the request).
2. `Processor.Handle` → `Processor.HandleInbound` (`internal/bot/processor.go`), in this order:
   dedup → STOP opt-out → pet reminder-consent button → plan and quota gate (not live or out of
   messages: no reply, the chat is flagged needs-reply for the owner) → paused-chat check →
   media → the reply (template pick or one LLM call, validated).
3. Gets a text, buttons, list, product card or catalogue. Sends STOP → opted out of promotions.

**Owner**
1. Create a bot: `/setup` (`web/app/setup/page.tsx`), by hand or generated from a link.
2. Try it free: `/bots/[id]/test` (`web/app/bots/[id]/test/page.tsx`).
3. Edit prompt and templates as a draft, then publish: `/bots/[id]/settings` ("Configuration").
4. Connect the real number: **Connect WhatsApp** on `/bots/[id]/settings`
   (`web/components/EmbeddedSignup.tsx` → `POST /api/whatsapp/embedded-signup`).
5. Go live: pay on `/billing` (or be granted by an admin).
6. Daily use: `/bots/[id]/chats` (reply, send media, pause the AI for a chat), `/bots/[id]/orders`
   ("Leads": orders, enquiries, complaints), `/broadcasts/*`, `/orders`.
7. Teach it: `/bots/[id]/teach` (`docs/kb/features/teach-your-bot.md`).
8. At the message limit: popup `web/components/MessageLimitModal.tsx` → buy a pack.

**Operator** (`docs/kb/features/admin-panel.md`)
1. See the customer and their bots: `/admin/users`, `/admin/bots`.
2. Make a workspace live without payment, or revoke: `/admin/users/[userId]` → product row
   **Grant / Revoke** (`PUT /api/admin/workspaces/{wsID}/products/{sku}`).
3. See usage and add messages: WhatsApp usage card on the same page
   (`web/components/admin/WhatsAppUsageCard.tsx`).
4. Know when replies are failing: AI health banner (`web/components/AIHealthBanner.tsx`), `/admin/logs`.
5. NO SCREEN: moving a number between bots, or editing `phone_number_id` by hand.

## Data and endpoints
Tables `bots`, `messages`, `events`, `products` (`migrations/0001_init.sql` and later files).
Routes in `internal/httpapi/admin.go` (`/api/bots…`). Send client `internal/whatsapp/client.go`.
Message types and limits `internal/outbound/message.go`. Reply rules `internal/bot/reply_rules.go`.
Price tokens `internal/bot/price_tokens.go`. Inbox metrics `internal/bot/metrics.go`.

## Truth sources
WhatsApp limits (§6), message allowance (§2), plan prices (§1) in `docs/kb/product/TRUTH_SOURCES.md`.

## Invariants
- No real send unless `Processor.CheckWhatsAppSend` passes (kill switch `WHATSAPP_ENFORCE_PLAN=off`).
- The model never types a price, a product detail or an image URL; the server substitutes them.
- An unknown business detail is never guessed (notify kind `unanswered`).
- A complaint is never a hot lead. A fallback reply flags the chat for staff.
- One number = one bot. Inbound messages are deduplicated (Meta retries).
- Background work goes through `internal/safego`; a panic must not kill the process.
- Tenants never see each other's chats.
- Every message to a customer is in their language (`docs/kb/product/DOMAIN.md`): fixed lines
  live in `langdetect.Copy` tables (`internal/bot/reply_copy.go`, `catalogue.go`,
  `processor_optout.go`, `internal/marketing/lifecycle.go`); the conversation language is
  `langdetect.ForConversation` over `customerTurns` (taps on our own options never count).
- Automatic sends (order paid, order updates) go through `Processor.SystemReply`
  (`internal/bot/system_send.go`): it never pauses the AI, and it refuses a customer who sent
  STOP in that mode (fails closed). Staff replies (`ManualReply`) pause the AI and are not blocked.

## Tests and evals
- Offline end to end: `go test ./internal/httpapi/ -run TestWebhook` → `internal/httpapi/webhook_e2e_test.go`
- Reply rules and matching: `go test ./internal/bot/` (DB-gated tests need your own test database).
- Live evals (need a working `GEMINI_API_KEY`): `TestLiveHotelEval`, `TestLiveGemini`,
  `TestLiveLanguageEval` (13 languages × 3 runs, pass rate logged) in `internal/bot/`.
- Reply language: `go test ./internal/bot/ -run 'Copy|Language|CustomerTurns|SystemReply'`,
  `go test ./internal/httpapi/ -run 'Language|NotifyCustomer'` (DB test `TestOrderMessagesLanguageDB`).

## Known gaps
- A real second business number has never been onboarded end to end (`docs/plans/PHASE1_LAUNCH.md` §5).
- The Render free tier cold start delays the first reply after idle.
