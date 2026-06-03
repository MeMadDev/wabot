# wabot — User Guide

A step-by-step walkthrough of the console for the people running a business bot. For the
architecture and developer notes see [CLAUDE.md](CLAUDE.md) and [DESIGN.md](DESIGN.md);
this guide is task-oriented and assumes no knowledge of the code.

The console lives at **https://wabot-sooty.vercel.app**. The same steps are available
in-app under **Help** in the top nav.

---

## 1. Sign in

Open the console and sign in with your email on the **Login** page. The session is handled
by Supabase Auth; every request to the backend carries your token, so you only see and edit
your own bots.

## 2. Create a bot

Click **+ New bot** (top-right) to open the setup wizard. Two ways to build one:

- **Generate with AI from a link (recommended).** Paste your website/shop URL. The bot
  scrapes a few pages (home, about, shop, contact), then drafts a complete bot for you:
  a name, a behaviour prompt, reply templates, and a product/service catalogue with real
  prices and photos. Review the draft and tweak anything before saving. Works for shops and
  service businesses (salons, clinics, etc.).
- **Manual.** Fill in the bot name and write the behaviour prompt + templates yourself.

You **don't need a WhatsApp number to create a bot** — leave it blank. Saving drops you
straight into the bot's **Test chat** so you can try it immediately.

## 3. Try it in the Test chat (no WhatsApp needed)

Open the **Test chat** tab and message your bot like a customer. It runs the *real* engine
(templates, AI, product recommendations) — nothing is sent to WhatsApp and nothing is saved.
Tap the bot's reply buttons/options to walk through flows. This is where you refine the
prompt/products until you're happy.

## 4. Connect WhatsApp (when you're ready)

Each bot answers exactly **one** WhatsApp number, matched by its **phone number ID**. On the
**Settings** tab → **Connect WhatsApp** card, paste the **Phone number ID** and the
**access token** (stored encrypted, write-only — shows "Token connected ✓"). Once, in Meta:

1. In the [Meta for Developers](https://developers.facebook.com/) console, open your app's
   **WhatsApp** product. Copy the **Phone number ID** and a (long-lived) **access token**.
2. Set the **webhook callback URL** to `https://wabot-2v0w.onrender.com/webhook` and the
   verify token your admin configured, and **subscribe to `messages`**.
3. Put the Meta app in **Live** mode — in test mode only ~5 whitelisted numbers can message
   the test bot, and real inbound messages aren't delivered.

Until a number is connected, the bot shows a **WhatsApp not connected** badge (that's fine —
use the Test chat). A bot without its own access token falls back to the platform's token.

> One number = one bot. To move a number to a different bot, set it there (and clear the old one).

## 5. Manage products & services

Open the **Products** tab. This catalogue is the *source of truth* for what the bot quotes —
the AI shows these exact items (as a tappable list or product cards) and **never invents
prices or image URLs**. Product photos come from the catalogue's **Image URL**; for WhatsApp,
the server uploads the image itself so even hotlink-protected shop CDNs deliver reliably (if an
image can't be fetched, the bot sends a clean text card instead).

- **+ Add** to create an item: name, price, category, image URL, buy/product URL, and a short
  **description** (the AI uses it to recommend the best-fit item).
- **Edit / Delete** any item inline. Generating a bot from a link auto-fills this list.

## 6. Edit the prompt & templates

Open the **Settings** tab.

- **Behaviour prompt** — how the bot talks and what it should/shouldn't do. Keep it specific
  (tone, hours, booking rules, "never quote a price that isn't in the catalogue").
- **Templates** — canned replies the bot can send verbatim. Each has a **description** ("When
  should the AI use this?"); the AI picks the best-matching template by that description and the
  server substitutes the exact content, so prices and wording stay correct. Templates can be
  plain text, an image, tappable **buttons**, or a **list**.

Click **Save changes**. Saved edits go live immediately — no restart.

## 7. Conversations & replying

Open the **Conversations** tab to see every chat. Pick a contact to read the thread (it scrolls
and jumps to the latest message).

- Outbound messages show WhatsApp-style ticks: ✓ sent, ✓✓ delivered, blue ✓✓ read, ⚠ failed.
  **Hover the ⚠** to see *why* a message failed (the reason from WhatsApp).
- A chat the bot flagged for a human shows a **● needs reply** badge with a note (e.g. an
  order summary), and sorts to the top.
- Type in the reply box and **Send** to reply as the business. Use the **⚡ Quick replies** and
  **🛍 Products** buttons to insert a canned reply or a product's name/price/link in one tap.
  (WhatsApp only allows free-form replies within **24 hours** of the customer's last message.)

## 8. Orders & enquiries inbox

Open the **Orders** tab. When the bot completes an order or detects an enquiry it files an
event here, newest first, with the customer's number and a summary.

- **Open chat** jumps to that conversation.
- **Mark handled** clears the *new* flag once you've actioned it.

## 9. Dashboard & per-bot Overview

The **Dashboard** (home) shows platform totals — active bots, chats, products, orders,
needs-reply, estimated **cost (₹)** — plus a **Recent conversations** list across all bots.
Each bot's **Overview** tab shows that bot's counters (Chats, Orders, Enquiries, Needs reply,
**Tokens**, **Cost**) plus its number, templates, and prompt. From Overview you can
**Enable/Disable** (a disabled bot ignores all messages) or **Delete** the bot.

---

## Quick troubleshooting

- **No replies coming through?** Check the bot is **Active**, the **phone number ID** matches
  Meta, a valid **access token** is connected (or the global one is set), the Meta app is in
  **Live** mode, and the webhook is subscribed to `messages`.
- **An image didn't deliver?** Hover the ⚠ for the reason. The bot only sends real catalogue
  images (it won't invent URLs); if a shop image can't be fetched it sends a text card instead.
- **First message after idle is slow.** The backend sleeps when idle and cold-starts in
  ~30–60s; Meta retries, so the reply still arrives (no duplicates). An uptime pinger on
  `/healthz` keeps it warm.
- **Wrong/old answers.** Refine the **prompt** and **templates** on Settings, then Save — and
  try them in the **Test chat** first.
