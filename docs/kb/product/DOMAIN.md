# DOMAIN — how WhatsApp, Meta and Indian small businesses actually work

verified: 2026-12-10 against this repo's code and docs. Meta's rules and fees change: for anything
about Meta pricing or policy, check Meta's current documentation before you build on it. Lines
marked (general) are common platform knowledge, not checked against Meta on this date.

## WhatsApp rules that shape features
- **Official Cloud API only.** We are a Meta **Tech Provider** (App Review approved 2026-07-15).
  A business connects its own number through **Embedded Signup**
  (`internal/whatsapp/onboarding.go`, `web/components/EmbeddedSignup.tsx`).
- **One number = one bot.** `phone_number_id` is unique; a bot with a number is live.
- **Who sends:** all sends use one permanent admin System-User token (env `WHATSAPP_GRAPH_TOKEN`);
  Embedded Signup tokens are used only for the onboarding handshake.
- **The 24-hour window (general):** after a customer messages, the business may reply free-form
  for 24 hours. Outside it, only a pre-approved **template** may be sent.
- **Templates** are submitted to Meta and approved per category (general: marketing, utility,
  authentication). Marketing templates are always charged by Meta; free-form replies inside the
  window are free (verified 2026-07 for the campaign work; re-check before quoting).
- **Who pays Meta:** the business, on its own WhatsApp account. We never mark it up
  (`web/components/MetaBillingNote.tsx`).
- **Opt-out:** a customer who sends STOP is opted out of broadcasts and reminders; handled before
  anything else on an inbound message (`Processor.HandleInbound`, `internal/bot/processor.go`).
- **Webhooks:** Meta retries; inbound messages are deduplicated; every webhook is
  signature-verified (`internal/whatsapp/webhook.go`); delivery and read ticks arrive as status events.
- **Message limits** (button count, title length, list rows) are constants in
  `internal/outbound/message.go`. Limits count characters, so Hindi works.
- **The Meta app must be in Live mode** or real inbound messages are not delivered.
- **Staff take-over:** staff reply from the inbox; the AI can be paused per conversation.

## How the bot stays honest
- The model returns typed JSON; code validates it and retries once (generate → validate → self-correct).
- Prices, catalogue and product cards are substituted by the server from the owner's data: the
  model names a template or product, it never types a price.
- Unknown business detail → notify kind `unanswered`, "I'll check with the team", chat flagged.
- Reply rules on every reply (`internal/bot/reply_rules.go`): no refund or confirmation promises
  unless the owner allows; exact policies; prices first; language mirroring.
- Hidden notify kinds tell staff what happened: `order`, `enquiry`, `complaint`, `unanswered`.

## Indian small-business reality
- **Language:** owners and customers write Hindi, English and Hinglish, often in one message.
  The bot replies in the customer's language: the AI's own text follows the latest message (13
  scripts detected in code, `internal/langdetect`); fixed lines (acks, labels, fallback, default
  order updates) come in English, Hinglish or Hindi, Marathi reads Hindi, other languages read
  English, and they keep the conversation's language after a short English word or a tap. Owner
  text is never translated. Decision: `docs/kb/decisions/LOG.md` 2026-12-13.
- **Phone first:** most owners use the CRM on a phone at the counter. 360–390 px is the main width.
- **Price lists** live on paper, photos and PDFs; that is why "scan a price list" exists.
- **Payments:** UPI and cash at the counter; online payments go through Razorpay. Money is
  stored as integer paise.
- **Counter billing:** a pet shop or kirana bills at the counter and wants the receipt on the
  customer's WhatsApp, not a printer.
- **Trust:** an owner will not accept a bot that invents a price or promises a refund. One wrong
  price costs the account.
- **Cost sensitivity:** owners compare everything with "free". Meta's per-message fees must be
  explained plainly and early.
- **Festivals and seasons** drive demand (Diwali, wedding season); broadcasts cluster around them (general).

## Vertical notes
- **Pet shop:** repeat purchases (food refills), grooming visits, vaccination dates; reminders
  need the pet's details and the owner's consent; the counter bill is the daily habit.
  **No medical advice** from the bot: it refers health questions to a vet.
- **Clinic (next, discovery only):** appointments and reports; no live queue.
- **Hotel / salon / boutique:** the general products mode; bookings and price questions dominate.

## Legal lines (not legal advice)
- **Consent for reminders:** recorded per contact (`migrations/0054_contact_consents.sql`,
  `internal/consent/`); no consent = no reminder. A send window limits when automated messages
  go out (`migrations/0056_workspace_send_windows.sql`).
- **No review gating:** every customer may reach Google, whatever stars they tap
  (`migrations/0049_review_degating.sql`). No paid or swapped reviews.
- **Personal data:** customer phone, name and address belong to the workspace that collected
  them; never cross workspaces; never in logs; never sent to an outside service.
- **Secrets:** per-bot tokens and per-merchant Razorpay keys are encrypted at rest and write-only.
- **Health:** no medical advice for pets or people, in the bot or in any copy.
