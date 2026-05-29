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

Saving lands you in the bot's **workspace** at `/bots/<id>` (the Overview tab).

## 3. Connect your WhatsApp number

Each bot answers exactly **one** WhatsApp number, matched by its **phone number ID**. Set
this on the **Settings** tab → *WhatsApp phone number ID*.

To get the ID and wire up delivery (done once, in Meta):

1. In the [Meta for Developers](https://developers.facebook.com/) console, open your app's
   **WhatsApp** product. Copy the **Phone number ID** into the bot's Settings.
2. Set the **webhook callback URL** to `https://wabot-2v0w.onrender.com/webhook` and the
   verify token your admin configured, and **subscribe to `messages`**.
3. Put the Meta app in **Live** mode — in test mode only ~5 whitelisted numbers can message
   the test bot, and real inbound messages aren't delivered.

A bot whose number still reads `REPLACE_…` shows a **needs number** badge on the dashboard
and Overview.

> One number = one bot. To demo a different bot on the same number, move the phone number ID
> to that bot (and clear it from the old one).

## 4. Manage products & services

Open the **Products** tab. This catalogue is the *source of truth* for what the bot quotes —
the AI shows these exact items (as a tappable list or product cards) and **never invents
prices**.

- **+ Add** to create an item: name, price, category, image URL, buy/product URL, and a short
  description.
- **Edit / Delete** any item inline. Generating a bot from a link auto-fills this list.

## 5. Edit the prompt & templates

Open the **Settings** tab.

- **Behaviour prompt** — how the bot talks and what it should/shouldn't do. Keep it specific
  (tone, hours, booking rules, "never quote a price that isn't in the catalogue").
- **Templates** — canned replies the bot can send verbatim. Each has a short **description**;
  the AI picks the best-matching template by that description and the server substitutes the
  exact content, so prices and wording stay correct. Templates can be plain text, an image,
  tappable **buttons**, or a **list**.

Click **Save changes**. Saved edits go live immediately — no restart.

## 6. Conversations & replying

Open the **Conversations** tab to see every chat. Pick a contact to read the thread.

- Outbound messages show WhatsApp-style ticks: ✓ sent, ✓✓ delivered, blue ✓✓ read, ⚠ failed.
- A chat the bot flagged for a human shows a **● needs reply** badge with a note (e.g. an
  order summary), and sorts to the top.
- Type in the reply box and **Send** to reply as the business. This sends a real WhatsApp
  message and clears the flag. (WhatsApp only allows free-form replies within **24 hours** of
  the customer's last message.)

## 7. Orders & enquiries inbox

Open the **Orders** tab. When the bot completes an order or detects an enquiry it files an
event here, newest first, with the customer's number and a summary.

- **Open chat** jumps to that conversation.
- **Mark handled** clears the *new* flag once you've actioned it.

## 8. Overview & stats

The **Overview** tab is the bot's home: live counters for **Chats, Orders, Enquiries, Needs
reply, and Tokens** (LLM usage), plus the number ID, templates, and prompt at a glance. From
here you can **Enable/Disable** the bot (a disabled bot ignores all incoming messages) or
**Delete** it.

---

## Quick troubleshooting

- **No replies coming through?** Check the bot is **Active** (Overview), the **phone number ID**
  matches Meta, the Meta app is in **Live** mode, and the webhook is subscribed to `messages`.
- **First message after idle is slow.** The backend sleeps when idle and cold-starts in
  ~30–60s; Meta retries, so the reply still arrives (no duplicates).
- **Wrong/old answers.** Refine the **prompt** and **templates** on Settings, then Save.
