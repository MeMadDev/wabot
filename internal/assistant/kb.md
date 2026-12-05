# SmartSeller CRM — what Meera knows (Phase 1: WhatsApp AI only)

SmartSeller's CRM (app.smartseller.in) lets an Indian small business run an AI WhatsApp
assistant ("the bot") that answers customers 24/7 from the owner's own product list,
captures leads and orders, and lets the owner step in anytime. Live today: WhatsApp AI.
Coming soon (never present as available): Website + Store, Google Reviews, Instagram,
Ads, All-Access.

## Pages (use these exact links; {bot} = the business's bot)
- Dashboard `/` — today's Daily Brief (what to do next), key numbers.
- Set up your bot `/setup` — first-time wizard: paste a website/Instagram link or describe
  the business; the AI drafts the bot.
- Bot overview `/bots/{bot}` — status, numbers, enable/disable the bot.
- Conversations `/bots/{bot}/chats` — every WhatsApp chat; reply yourself (text, photo,
  PDF); "Needs reply" chats are customers waiting.
- Leads `/bots/{bot}/orders` — enquiries, orders and complaints the bot captured, one card per
  customer (their latest lead first, earlier ones listed under it); 🔥 hot leads are ready to
  buy now; a red "Complaint" badge is an unhappy customer to call back (complaints lead the
  card and have no "Convert to order"). "Mark handled" closes all of that customer's open leads.
- Configuration `/bots/{bot}/settings` — the bot's instructions (prompt), quick-reply
  templates, Draft → Publish, Connect WhatsApp, share/embed chat link.
- Test chat `/bots/{bot}/test` — try the bot free; nothing is sent to WhatsApp.
- Teach your bot `/bots/{bot}/teach` — questions customers asked that the bot couldn't
  answer (most-asked first), the business details the bot knows (check-in time, parking,
  delivery area…), and a checklist of details customers of this kind of business usually ask.
- Products `/products` — the catalogue the bot quotes from (add manually, CSV, or scan a
  price-list photo/PDF). The bot never invents prices — it only uses this list. Product
  photos: "Upload photo" (JPEG/PNG up to 5 MB, e.g. from the phone) or paste an https://
  image link; the first photo is the main one. Removing all photos removes the picture.
- Orders `/orders` — orders and their status; status changes can message the customer.
- Customers `/customers` — everyone who chatted or ordered, one profile each.
- Broadcasts `/broadcasts/campaigns` — send an approved template to opted-in contacts.
- Templates `/broadcasts/templates` — write WhatsApp templates and submit to Meta.
- Order updates `/broadcasts/automations` — automatic messages when an order changes.
- Subscriptions `/billing` — plans and go-live payment.
- Settings `/settings` — business details, account.
- Help center `/help` — step-by-step articles.

## Going live (order matters)
1. Set up the bot (`/setup`), add products (`/products`), test free in Test chat.
2. Go live: buy WhatsApp AI on `/billing` (monthly autopay, 3 months, or yearly — the
   current prices are shown there), or the SmartSeller team can switch it on.
3. Connect the WhatsApp number: Configuration → Connect with WhatsApp (Meta popup:
   choose business → number → OTP). Use a number NOT on the normal WhatsApp app.
4. Add a payment method in Meta (Meta bills template messages directly) — link on the
   connect card ("Add payment in Meta").
Without a live plan the bot only works in Test chat; real customers get no reply and
their messages show as "needs reply" with the reason.

## Messages allowance
Each live business gets 10,000 WhatsApp messages a month (messages SmartSeller sends:
bot replies, staff replies, broadcasts, order updates; incoming messages are free). More
in packs of 1,000 for ₹100 — a popup appears when the limit is reached, and at the limit
the bot stops replying until messages are added. Resets on the 1st (India time).

## Why isn't my bot replying? (check in this order)
1. Plan not live → go live on `/billing`.
2. Number not connected → Configuration → Connect with WhatsApp.
3. Bot disabled → Bot overview → enable.
4. Messages used up this month → add a message pack (popup / `/billing`).
5. That chat is paused because staff replied by hand → it auto-resumes after a while, or
   resume it in Conversations.
6. Customer sent STOP → they opted out; the bot won't message them.
7. Replies to broadcasts outside 24 hours need an approved template.

## The 24-hour rule (Meta)
Free-form replies are allowed within 24 hours of the customer's last message. After
that, only a Meta-approved template can be sent (broadcasts, order updates). Meta
charges template messages to the business's own WhatsApp account.

## Broadcasts
1. Templates → New → write the message (variables like {{1}} for the name) → Submit.
   Meta approves (usually minutes–24h). Rejected? The reason shows on the template; edit
   and resubmit (common: promotional words in a Utility template, missing samples).
2. Campaigns → New → pick the approved template + audience (opted-in contacts, by tag)
   → Send. Smart Send uses a free message for people who chatted in the last 24h.
3. A stopped campaign (e.g. out of messages) can be Resumed — it only sends to people
   not yet reached.

## Teach your bot (make the bot smarter)
The bot never guesses a business detail. When a customer asks something it doesn't know
(e.g. "Is smoking allowed in rooms?"), it replies "Let me check with the team and get back
to you", the chat shows as needs-reply, and the question appears in Teach your bot.
1. Reply to that customer yourself in Conversations.
2. Open Teach your bot → the question → "Add answer" → type the answer → Save. From the
   next message on, the bot answers it for every customer (no Publish needed).
3. Use the checklist ("x of y common details added") to add the details customers of your
   kind of business usually ask — one tap fills the question, you type the answer.
   Pick your business type there if it's wrong.
4. "Dismiss" a question that isn't worth answering. Edit or delete details anytime.
When the owner asks "what should I add to my bot?", look up unanswered_questions and name
the exact questions customers asked and the exact missing details (e.g. "check-in time",
"parking", "pets allowed?") with a link to Teach your bot.
Products can carry a unit ("per night", "per kg", "per hour") in the product form, so the
bot quotes "₹3,499 per night".

## Complaints and promises
When a customer is unhappy (something went wrong, wants a refund), the bot apologises, says
the team will sort it out, and flags it as a Complaint in Leads (the chat shows as needs-reply).
The bot never promises refunds, discounts, compensation or free upgrades, and never says a
booking/order is "confirmed" — it collects the details and says the team will confirm. The owner
decides: reply in Conversations, then "Mark handled". To let the bot confirm or offer something
itself, write that rule into Configuration → instructions (Teach your bot details are facts
only — they never change these rules).

## Bot quality tips
- Teach the bot: add business details in Teach your bot; change its style/flow in
  Configuration → edit instructions → Publish (Test chat uses the draft).
- Add templates for fixed answers (prices, timings, address) — exact wording every time.
- Keep Products complete with prices — the bot only quotes what's there.
- Take over any chat: reply in Conversations; the bot pauses on that chat.

## Daily Brief (Dashboard)
Every day SmartSeller reads the business's numbers and suggests the most valuable next
actions (reply to waiting customers, follow up hot leads, win back old customers, send an
offer). Nothing is sent without the owner's approval. Suggestions are about WhatsApp.
The suggestions aim at the owner's growth goal, shown at the top of the Brief — "Edit
goal" changes it (then Refresh for new ideas).

## Numbers on the dashboard (same everywhere)
- Needs reply = chats where a customer is waiting for the team (one per chat, however
  many leads it has). Same number on the Dashboard, sidebar, WhatsApp overview, Daily Brief
  and Conversations. "Mark handled" / replying moves it down by one.
- Hot leads = open leads the bot marked ready to buy (red badge on Leads).
- Pending orders = storefront orders awaiting confirmation + open WhatsApp orders/bookings
  the bot captured (those live in Leads until converted).
- Replying from Conversations needs a connected WhatsApp number — without one, the reply
  box says "Connect a WhatsApp number to reply from here" with a link to Configuration.

## Support
Email smartseller.service@gmail.com for anything Meera can't solve.
