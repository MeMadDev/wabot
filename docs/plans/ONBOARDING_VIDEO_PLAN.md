# ONBOARDING_VIDEO_PLAN.md — video-guided user onboarding for the CRM

**Status: APPROVED & IN BUILD (2026-07-12)** — founder decisions: scripts in **professional
English**; build the frontend layer now (S1+S2+S4), videos to be produced against §3/§4.
Owner ask: users don't read text guides. Replace "read the docs" onboarding with **short
demo videos with audio at every step** — like Meesho Seller Hub and DhandaAI do for small
sellers. WhatsApp-first flow. **Zero UI/UX changes to existing screens — the video layer is
purely additive.**

---

## §0 Goal & principles

- A brand-new user should be able to go from **first login → WhatsApp assistant live** by
  *watching and copying*, never by reading.
- **Videos, not tooltips.** The Phase-F react-joyride tour is superseded by this plan.
- **Narration in professional English** (founder decision, 2026-07-12) — clear, warm,
  simple sentences; no jargon. **English captions** burned in (many users watch muted, and
  captions double as readable instructions).
- **No new routes, no nav changes** — compatible with the Meta-review nav/route freeze.
  Everything mounts as an overlay inside the existing shell.
- Short videos: **45–90 seconds each**, one job per video. Nobody watches a 10-minute tour.

## §1 Product design — four surfaces, all additive

### 1. Welcome video modal (first login only)
Auto-opens once, right after a user's first login lands on the dashboard. Plays the
**Dashboard tour** video (V1 below). Two buttons: **"Chalo, shuru karein →"** (deep-links to
the WhatsApp setup) and **"I'll explore first"** (dismiss). Never auto-opens again
(localStorage flag). Re-watchable any time from the Setup Guide panel.

> Guard: auto-open only for workspaces **created after this ships** — the Meta reviewer
> account (`smartseller.service@gmail.com`) and existing users never get a surprise modal.

### 2. "Setup Guide" floating launcher + checklist panel
A small pill button (bottom-right, Intercom-style, above the fold on mobile) labelled
**▶ Setup Guide**. Opens a slide-over panel listing the 7 steps, each with:
- a status tick (auto-derived from real data — see §2, the Shopify pattern),
- a **thumbnail + play button** → opens that step's video in the modal,
- a **"Take me there →"** deep link into the existing UI.

The pill shows progress ("3/7 done"). When all 7 complete, it collapses to a tiny "?" and
stops nagging. This panel **is** the onboarding home — no dashboard redesign needed.

### 3. Contextual "▶ Watch how" chips
A tiny icon-button placed *next to* existing headers (no layout change), opening the
matching video:
- Dashboard header → V1 (dashboard tour)
- `/setup` wizard, step headers → V2 (create assistant) / V3 (templates)
- `/products` header → V4 (products)
- bot **Test** tab → V5 (test chat)
- bot **Settings → Connect WhatsApp** card → V6 (connect)
- `/bots/[id]/chats` header → V7 (inbox)

### 4. Help Center embeds
Each video also embedded in the matching `/help` article (new `VideoBlock` primitive in
`web/lib/help/primitives.tsx`), so the Documentation Center becomes the permanent rewatch
library. Getting-started article gets the full playlist.

## §2 Step completion = derived from real state (no new storage)

The checklist never asks the user to tick boxes — it reads the truth from APIs the
dashboard already calls:

| Step | Video | "Done" signal (existing data) |
|---|---|---|
| 1. Know your dashboard | V1 | welcome modal watched (localStorage) |
| 2. Create your AI assistant | V2 | workspace has ≥1 bot |
| 3. Set up instant replies (templates) | V3 | bot has ≥1 template |
| 4. Add your products | V4 | workspace has ≥1 product |
| 5. Test your assistant | V5 | ≥1 message on the `test` channel |
| 6. Connect your WhatsApp | V6 | bot has `phone_number_id` set |
| 7. Master your inbox | V7 | video watched (localStorage) |

Only "video watched" flags live in localStorage (keyed by user id). **v1 ships with zero
backend/schema changes.** (v2 option: mirror progress into a `user_prefs` JSONB so it
follows across devices — deferred, not needed for launch.)

## §3 The 7 videos — professional English scripts (final draft)

Tone: warm, confident, plain English. Short sentences, no jargon. ~120–150 spoken words ≈ 60s.

**V1 — Welcome & dashboard tour (~75s)**
"Welcome to SmartSeller! This is your dashboard — the control room for your business. At
the top, three cards give you everything at a glance: how many customers messaged you, how
many new orders came in, and how many chats are waiting for your reply. Below that are your
channels — WhatsApp, Website, and Instagram. As you add products, they'll appear here; as
orders come in, you'll see them here. Your first step is simple: let's create your WhatsApp
AI assistant — it will talk to your customers around the clock. Click **WhatsApp** in the
left menu, then **Get Started**. Let's begin!"

**V2 — Create your AI assistant (~90s)**
"Let's create your AI assistant — it will chat with your customers on WhatsApp, twenty-four
hours a day. First, give it a name — your shop's name works best. Now the most important
part: tell it about your business. There are two ways. If you already have a website, just
paste the link here — the AI will read it and set everything up for you: your products,
prices, and details. No website? No problem — simply describe what you sell, your timings,
and how you deliver. The more detail you give, the smarter your assistant becomes. Think of
it as training a new staff member. Done? Click **Next**."

**V3 — Templates: instant fixed replies (~60s)**
"What are templates? They're fixed, ready-made replies that go out instantly — even before
the AI runs. If someone sends 'Hi', your greeting goes out. If someone asks for the price
list, they get your exact price list — word for word, exactly as you wrote it, with not a
single rupee out of place. Create templates for your greeting, menu, price list, and
timings. They're free, instant, and always identical. Click **Add template**, type the
trigger word, and write your message. That's it!"

**V4 — Add your products (~60s)**
"Now let's add your products. This list is your catalogue — your WhatsApp assistant shows
products from it, and so does your website. Update it in one place, and it changes
everywhere. Click **Add product**, then enter the name, price, a photo, and a short
description. The description matters — it's how the AI recommends the right product to the
right customer. If you offer services — like a salon or repairs — select 'service' so
customers can book appointments. Start with at least your top five products."

**V5 — Test your assistant (~45s)**
"Before connecting WhatsApp, try your assistant yourself. Open the **Test** tab — it's a
private chat that looks just like WhatsApp, but only you can see it. Ask about prices, ask
about timings, even place a test order. If you don't like an answer, go to Settings and
improve your business description — the assistant learns instantly. Once you're happy with
how it talks, you're ready for the next step: connecting your WhatsApp number."

**V6 — Connect your WhatsApp (~60s)**
"Time for the final step — connect your WhatsApp number so your assistant can talk to real
customers. In Settings, click **Connect WhatsApp**. A small Facebook window will open: log
in with your Facebook account, select your business, and verify your phone number. One
important note — this number should not be active on the regular WhatsApp app; a new or
separate number works best. The whole thing takes about two minutes. The moment you're
connected, your assistant goes live — twenty-four hours a day, seven days a week."

**V7 — Master your inbox (~60s)**
"Your assistant is now talking to customers — and every conversation appears here, in
**Conversations**. You can read any chat in full: what the customer asked, and how the AI
replied. At the top there's a filter called **Needs reply** — these are the chats where a
customer is waiting for your personal attention. You can jump into any conversation
yourself: type a message, hit send, and it goes straight to the customer's WhatsApp. Orders
and enquiries have their own tab. Check Needs-reply once a day — your assistant handles the
rest. Happy selling!"

## §4 Production pipeline

**Script → screen recording → AI voiceover → captions → compress → host → registry.**

1. **Demo account**: record against a polished seed workspace (the "Noida Salon" test
   account pattern) — real UI, believable Indian-SMB data, nothing confidential.
2. **Recording**: 1920×1080, light theme (now the default). Tool: **Screen Studio** (~$89
   one-time, auto-zoom + smooth cursor = the Meesho/DhandaAI polish) or free
   QuickTime/OBS/Cap for v1.
3. **Voiceover (TTS, no studio needed)**: **ElevenLabs** (free tier ≈ 10 min/mo covers all
   7 videos) — pick a warm, professional English voice with a neutral/Indian-English accent
   and keep the SAME voice across all videos — it becomes the product's voice. Record the
   narration first, then pace the screen actions to the audio.
4. **Captions**: English, burned-in (simplest, works in every player).
5. **Hosting — recommendation: YouTube unlisted** via `youtube-nocookie.com` embeds
   (`rel=0&modestbranding=1`): ₹0, and **adaptive bitrate matters** — our users are on 4G
   phones. Alternative: MP4s in Supabase Storage + plain `<video>` (chrome-free but single
   bitrate + egress limits). Revisit if YouTube branding grates.
6. **Registry**: one file `web/lib/onboarding/videos.ts` — step id → { title, videoId,
   duration, deepLink }. Swapping a video = edit one URL.

**Costs**: ₹0 mandatory (QuickTime + ElevenLabs free + YouTube). Optional: Screen Studio
~$89 one-time. TTS paid tier only if we iterate a lot (~$5/mo).

## §5 Engineering slices

**Status 2026-07-12: S1 + S2 + S4 BUILT (build green, 88 pages). S3 (recording) is the
remaining work — scripts in §3 are final-draft; to light everything up, fill the YouTube
IDs into `web/lib/onboarding/videos.ts`.** Shipped shape: `web/lib/onboarding/`
(videos.ts registry + useOnboarding hook), `web/components/onboarding/` (SetupGuide pill +
slide-over checklist + welcome modal + VideoModal + WatchHowChip + VideoGuideList), one-line
mount in Chrome.tsx, chips on dashboard / setup (header + templates step) / products / test /
settings-connect / chats, and the `/help/video-guides` article. Extras beyond spec: a
"Hide this guide" footer (existing users can dismiss the pill for good) and, until the
welcome video exists, step 1 counts as seen so no step is ever un-completable.

- **S1 — foundation** (frontend-engineer): `web/lib/onboarding/` (steps model, video
  registry, `useOnboarding()` hook — derives completion per §2 from data the dashboard
  already fetches + localStorage watched-flags); `VideoModal.tsx` (lazy iframe/video,
  keyboard-dismiss, mobile full-width); `SetupGuide.tsx` (floating pill + slide-over
  checklist); welcome auto-open logic. Mounts with **one line in `Chrome.tsx`'s Shell**
  next to `PaywallModal`/`RenewBanner` — the established pattern for global overlays.
- **S2 — contextual chips**: `WatchHowChip.tsx` (icon-button + label) dropped beside the 7
  headers listed in §1.3. Each is a one-line addition; no layout shifts. product-designer
  reviews placement at mobile width.
- **S3 — content**: scripts finalized from §3 → record → TTS → captions → upload → fill
  registry. (Founder or agent-run pipeline; scripts are ready above.)
- **S4 — help embeds + polish**: `VideoBlock` in help primitives; playlist in
  getting-started article; QA pass (qa-blackbox: fresh-signup persona walks login → live
  bot using only the videos).

S1+S2 ≈ 1–2 agent-days, shippable with placeholder videos. S3 is the long pole and is
**parallel** to S1/S2.

## §6 Constraints & guards

- **Zero existing-UI change**: overlay + chips only. No nav, no routes, no page redesign
  (freeze-safe). No schema change in v1.
- **Meta reviewer protection**: welcome modal gated to post-launch workspaces; chips and
  the pill are passive and harmless to the review flow.
- **Mobile-first**: modal full-screen on small widths; pill must not cover the chat input
  on `/bots/[id]/chats`.
- **Slow networks**: videos lazy-load on tap only (no autoloading iframes on the dashboard).
- Shared working tree: all new files, plus one-line mounts in `Chrome.tsx` — stage
  explicitly, never touch parallel sessions' files.

## §7 Decisions

1. **Language**: ✅ DECIDED (founder, 2026-07-12) — **professional English** narration +
   English captions. §3 scripts rewritten accordingly.
2. **Build**: ✅ DECIDED — go; the frontend layer (S1+S2+S4) is being built now. Ships
   safely with an empty video registry: play buttons and the welcome modal appear only once
   real YouTube IDs are filled into `web/lib/onboarding/videos.ts`.
3. **Hosting**: YouTube unlisted via youtube-nocookie (recommended default; swap later if
   the founder objects).
4. **Voice**: AI TTS (ElevenLabs professional English voice) — consistent + re-recordable.
5. **Recording tool**: founder's call — Screen Studio (~$89, big polish win) or free
   QuickTime/OBS for v1. Scripts in §3 are ready to record either way.
