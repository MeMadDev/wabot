# WhatsApp UX Improvement Plan

> **Status: PARKED — execute AFTER Meta App Review clears.**
> The WhatsApp App Review is in flight and the reviewer's recorded CRM walkthrough must keep
> matching the live app. **Do NOT touch any CRM UI (routes, nav, conversation panel, enquiries)
> until the review is approved.** This doc captures everything we want to improve so we can move
> fast the moment the freeze lifts. It is a **living doc** — the founder dumps ideas here; we
> refine and sequence them.
>
> Created 2026-07-09. Owner: founder. Related: [CRM_IA.md](CRM_IA.md) (nav restructure, also parked
> until review clears).

---

## The goal (founder, 2026-07-09)

Make the WhatsApp pillar's **owner experience** feel first-class before/at the WhatsApp-first launch:
1. The **conversation panel should look like real WhatsApp/Meta**, with a **full-screen mode** so an
   owner can read and reply comfortably on mobile.
2. **Enquiries should be readable and classified by intent** (no / low / medium / high) so the owner
   works the hot leads first — not a cryptic one-liner like "223".
3. Rethink the **WhatsApp tab structure** — capture ideas, decide later.

---

## Item 1 — Conversation panel: make it look like WhatsApp + full-screen mode

**Where:** [web/app/bots/[id]/chats/page.tsx](../../web/app/bots/[id]/chats/page.tsx)

**Today:** it already uses WhatsApp-ish colors (`#0B141A` bg, `#005C4B` outbound, `#202C33` inbound)
in a master/detail layout with a mobile back button. But it reads as "a chat-colored card inside the
CRM," not as WhatsApp. Gaps:
- No chat **header** with contact avatar + name + channel + presence line.
- No **wallpaper** (WhatsApp's doodle/texture backdrop).
- Bubbles have no **tails**, no **date separators** ("Today" / "Yesterday"), timestamps use
  `toLocaleString()` (full date on every message) instead of WhatsApp's compact time.
- No **full-screen mode** — the thread lives inside the padded CRM page; cramped on mobile.

**Plan:**
- [ ] Add a proper **thread header** (avatar circle w/ initial, display name, channel chip [WA/Web/IG],
      "last seen"/"replies within 24h" helper line).
- [ ] Add a subtle **WhatsApp-style wallpaper** behind messages (CSS pattern, theme-aware; keep it
      light so text stays legible in both themes).
- [ ] **Message bubbles**: add tails, group consecutive messages from the same sender, insert
      **date separators**, switch to WhatsApp-compact timestamps (time only within a day; date chip
      at the day boundary). Keep the existing ✓/✓✓/read tick logic ([StatusTick](../../web/app/bots/[id]/chats/page.tsx#L7)).
- [ ] **Full-screen mode**: a "⤢ Full screen" toggle that renders the thread edge-to-edge (escape the
      CRM padding/sidebar), ideal on mobile — a true WhatsApp-Web feel. Exit via a back/close button.
      Consider making the whole conversations route a full-height, edge-to-edge layout on mobile by
      default (list → tap → full-screen thread).
- [ ] Polish the composer: attachment/quick-reply affordances aligned like WhatsApp; keep the existing
      quick-replies + product picker ([picker](../../web/app/bots/[id]/chats/page.tsx#L406)).

**Design note:** design-QA at 375px / tablet / laptop before ship (product-designer agent). The bar:
it should feel like WhatsApp Web, not "a CRM that borrowed WhatsApp's colors."

---

## Item 2 — Enquiries: readable summaries + intent classification

**Where:** enquiries render in [web/app/bots/[id]/orders/page.tsx](../../web/app/bots/[id]/orders/page.tsx)
(the "Enquiries" tab); data is the `events` table.

**Today:** an enquiry shows `e.summary` — which is just whatever the LLM put in the `notify` note
([generate_config.go:98](../../internal/bot/generate_config.go#L98)) → stored in `events.summary`
([postgres.go:629](../../internal/bot/postgres.go#L629)). When the model emits a weak note you get a
cryptic line ("223"). **There is no intent signal anywhere today.**

### 2a. Proper enquiry summaries
- [ ] Strengthen the `notify`/enquiry meta-prompt so the note is always a **human-readable one-liner**
      describing what the customer wants (e.g. "Asking bulk pricing for 200 wedding cards, wants
      delivery to Noida"). Add a fallback: if the note is empty/too short, derive a summary from the
      last inbound customer message rather than showing a raw fragment.
- [ ] Show the **customer's friendly name / number** on the enquiry row (not just `wa_id`).

### 2b. Intent classification (no / low / medium / high)
- [ ] **Model:** the bot already reasons about the conversation when it flags an enquiry, so have the
      `notify` message **also carry an `intent`** (`none|low|medium|high`) — **0 extra LLM calls**
      (token-frugal rule honoured). Add `intent` to the `outbound` notify type
      ([outbound/message.go](../../internal/outbound/message.go), [outbound/schema.go](../../internal/outbound/schema.go))
      + `Validate`.
- [ ] **Schema:** additive migration `events.intent text` (nullable; default null = "unclassified"),
      mirrored per repo convention; backfill left null.
- [ ] **UI:** intent **badge** on each enquiry (grey=none, blue=low, amber=medium, red/green=high),
      plus a **filter + sort by intent** so the owner opens **high-intent first**. Add a "hot leads"
      count to the tab.
- [ ] **Dashboard/Brain tie-in:** high-intent enquiries are exactly what the Daily Brief should push
      ("3 hot leads waiting") — wire into the Brain once shipped (see [BRAIN_V2_PLAN.md](BRAIN_V2_PLAN.md)).

**Decision to confirm with founder before build:** intent tiers = **4** (none/low/medium/high) or
**3** (low/medium/high)? Default assumption: 4, where "none" = pure FYI/no buying signal.

---

## Item 3 — WhatsApp tab structure (revisit later)

**Today** the WhatsApp nav section = **Conversations** + **Enquiries** (sidebar
[Sidebar.tsx:495](../../web/components/Sidebar.tsx#L495)); the bot workspace also has Overview /
Products / Settings / Test.

**Founder:** rethink this — but **not now**. Placeholder for ideas:
- [ ] Should "Enquiries" and "Orders" be one unified inbox, or stay split?
- [ ] Where does intent-filtered "Hot leads" live — a view inside Enquiries, or its own entry?
- [ ] Naming/grouping to revisit alongside [CRM_IA.md](CRM_IA.md) (the parked nav restructure).

---

## Item 4 — Idea dump (founder adds here)

Freeform backlog for anything the founder thinks of. We refine + slot into the items above.

- _(empty — add ideas here)_

---

## Sequencing (when the freeze lifts)

1. **Item 2** (enquiry summaries + intent) — highest leverage, mostly backend + small UI; directly
   improves "which customer do I reply to?" (the MANIFESTO promise).
2. **Item 1** (conversation panel + full-screen) — visible quality lift for the launch.
3. **Item 3** (tab restructure) — bundle with the CRM_IA nav work post-review.

Every change stays additive + freeze-safe patterns (mirrored migrations, opt-in), and each ships in
its own small, QA'd slice.
