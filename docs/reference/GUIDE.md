# SmartSeller — User Guide

A step-by-step walkthrough of the CRM dashboard for business owners. For architecture and
developer notes see [CLAUDE.md](../../CLAUDE.md); this guide is task-oriented and assumes no
knowledge of the code.

The CRM lives at **https://wabot-sooty.vercel.app**.

---

## 1. Sign in

Open the CRM and sign in with your email on the **Login** page. The session is handled by
Supabase Auth; every request to the backend carries your token so you only see and edit
your own data.

---

## 2. The Dashboard

After login you land on the **Dashboard**. At a glance:

- **Conversations** — total WhatsApp chats across all time.
- **Orders & Enquiries** — orders and enquiries the bot captured.
- **Needs Reply** — chats waiting for a human response (highlighted in orange).
- **Your Bot Chat Link** — copy and share this with customers. They can chat with your AI
  bot directly from any browser, no WhatsApp required.
- **Quick Actions** — one-tap shortcuts: View Conversations, Manage Products, Edit AI Prompt,
  Test Your Bot.
- **Your Channels** — live status of WhatsApp AI (active/disabled), Website, Instagram, and
  Marketing. Locked channels show what's coming.

---

## 3. The Sidebar — navigating the CRM

The left sidebar is your main navigation:

| Sidebar item | What it is |
|---|---|
| **Dashboard** | The overview above |
| **Website** | Your store URL + products. More coming (SEO, templates). |
| **WhatsApp ▼** | Expands to 6 sub-sections (see §4 below) |
| **Instagram** | Coming soon — DM auto-replies, comment funnels |
| **Marketing** | Coming soon — Google Ads, Meta Ads, broadcasts |
| **Settings** | Account, subscription, WhatsApp connection |
| **Help** | This guide + quick troubleshooting |

Your email and a sign-out button are at the very bottom of the sidebar.

---

## 4. WhatsApp workspace

Click **WhatsApp** in the sidebar to expand 6 sub-sections:

### Overview
Bot status (Active / Disabled), key stats (Chats, Orders, Enquiries, Needs Reply, Tokens),
quick manage cards, and the full bot prompt + templates summary.
Enable, Disable, or Delete the bot from here.

### Conversations
Every WhatsApp chat your customers have sent. Pick a contact to read the thread. The chat
panel uses WhatsApp's own dark color scheme so it feels familiar.

- Outbound ticks: ✓ sent · ✓✓ delivered · blue ✓✓ read · ⚠ failed (hover for reason).
- **● needs reply** badge = the bot flagged this chat for a human. It sorts to the top.
- Type in the reply box and **Send** to reply as the business.
- **⚡ Quick replies** button — insert a canned template text in one tap.
- **🛍 Products** button — insert a product name + price + link in one tap.

### Orders & Enquiries
When the bot completes an order or detects an enquiry it files an event here.
- **Open chat** — jumps to that conversation.
- **Mark handled** — clears the "new" flag once actioned.

### AI Prompt & Templates
- **Bot name** and **Active / Disabled** toggle.
- **Connect WhatsApp** — Phone Number ID + encrypted access token (write-only).
- **Share & embed** — enable the public chat link and iframe snippet.
- **Behaviour prompt** — how the AI talks and what it does.
- **Templates** — canned replies matched before the AI runs (greetings, menus, pricing).
  Each has a description the AI uses to pick the right one.

Click **Save changes** — edits go live immediately, no restart needed.

### Test Chat
Try your bot here before going live. It runs the **real AI engine** — templates, product
recommendations, everything. Nothing is sent to WhatsApp and nothing is saved.
Tap tappable button/list options exactly like a customer would on WhatsApp.

### Products
Your full catalogue. The bot shows these **exact** items (tappable list or product cards)
and **never invents prices or image URLs**.
- **+ Add** — name, price, category, image URL, product URL, description (AI uses this to
  recommend the best fit).
- **Edit / Delete** inline.
- Generating a bot from a URL auto-fills this list.

---

## 5. Create a bot

Click **+ New bot** (shown when no bot exists yet) or go to **/setup** directly.
Two ways to build:

- **Generate with AI from a link (recommended)** — paste your website/shop URL. The bot
  scrapes it and drafts a name, behaviour prompt, templates, and product catalogue. Review
  and tweak before saving. Works for shops and service businesses.
- **Manual** — fill in the bot name and write the prompt + templates yourself.

You **don't need a WhatsApp number to create a bot** — leave it blank and save. You'll
land straight in Test Chat to try the bot immediately.

---

## 6. Connect WhatsApp (when you're ready)

Each bot answers exactly **one** WhatsApp number. In **WhatsApp → AI Prompt & Templates**
→ **Connect WhatsApp**:

1. Paste the **Phone Number ID** (from Meta for Developers → your app → WhatsApp → API Setup).
2. Paste the **access token** (stored encrypted, write-only — shows "Token connected ✓").
3. In Meta: set the webhook URL to `https://wabot-2v0w.onrender.com/webhook`, subscribe to
   `messages`, and put the app in **Live** mode.

Until connected the bot shows a "WhatsApp not connected" badge — use Test Chat freely.

> One number = one bot. To move a number, set it on the new bot (and clear the old one).

---

## 7. Website workspace

Click **Website** in the sidebar to see:
- **Your Store URL** — your public chat link. Copy and share it anywhere.
- **Products & Services** — same catalogue as the WhatsApp workspace (data is shared).
- SEO & Analytics and Site Templates (coming soon).

---

## 8. Reviews — get more Google reviews

Turn happy customers into Google reviews with a QR code. Click **Reviews** in the sidebar:

- **Connect Google** — paste your Google **review link** (from your Business Profile → "Get more
  reviews") *or* your **Place ID**. Set your **business name**, **category**, and the **star threshold**
  (default: 4★ and up go to Google). Toggle **Live** to activate, and optionally **Show approved reviews
  on my website** to display them as testimonials on your storefront.
- **Overview** — your **QR code** (download as PNG or copy the link). Print it for your counter,
  receipts, or table cards. See your scans, responses, average rating, and conversion.
- **Feedback** — customers who rate you *below* your threshold land here **privately** (they never
  reach Google), so you can make it right. Approve great reviews to show on your website.

How it works for the customer: they scan → tap a star rating → if it's high, they get AI-suggested
review text to copy and post on Google in one tap; if it's low, they leave private feedback for you.

> Tip: never offer discounts in exchange for reviews — it's against Google's policy.

---

## 9. Instagram & Marketing

These workspaces show what's coming:

- **Instagram** (coming soon) — comment-to-DM funnels, auto-reply to DMs,
  Instagram → WhatsApp purchase flow.
- **Marketing** (coming soon) — Google Ads, Meta Ads, WhatsApp broadcasts. Contact
  smartseller.service@gmail.com to get started.

> **How products are sold:** each pillar is its own product — **try it free** in the CRM, then **pay only
> to go live** (₹99/mo or ₹1,200/yr per product, or the **All-Access** bundle). See your products and
> renewals in **Settings → Billing**.

---

## Quick troubleshooting

- **No replies on WhatsApp?** Check: bot is **Active**, phone number ID matches Meta, a valid
  token is connected (or the global one is set), Meta app is in **Live** mode, webhook subscribed.
- **Image didn't deliver?** Hover ⚠ for the reason. The bot only sends real catalogue images;
  if a shop image can't be fetched it sends a text card instead.
- **First message after idle is slow.** Backend sleeps when idle and cold-starts in ~30–60s;
  Meta retries so the reply still arrives (no duplicates).
- **Wrong/old answers?** Refine the **prompt** and **templates** in AI Prompt & Templates,
  Save, then test in **Test Chat**.
