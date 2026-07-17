# WhatsApp UX Improvement Plan

> **Status: Items 1 + 2 BUILT (2026-07-17).** The UI freeze lifted in practice (nav/route
> restructures shipped to main); the founder green-lit these two items. Item 3 remains open.
> This is a **living doc** — the founder dumps ideas here; we refine and sequence them.
>
> Created 2026-07-09. Owner: founder. Related: [CRM_IA.md](CRM_IA.md) (nav restructure).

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

**Plan (✅ BUILT 2026-07-17):**
- [x] **Thread header** — avatar (WhatsApp default-contact silhouette), display name, channel +
      24-hour-window subline, in-thread refresh, full-screen toggle, mobile back.
- [x] **WhatsApp wallpaper** — base colour + faint doodle SVG pattern, theme-aware (`.wa-wall`,
      `--wa-chat-*` vars in globals.css; dark = WhatsApp Web dark palette, light = light palette).
- [x] **Message bubbles** — tails on the first bubble of each sender group (border-wedge, colour
      inherits the bubble), grouped spacing, **date separator chips** (Today/Yesterday/date),
      WhatsApp-compact in-bubble times; ✓/✓✓/read ticks kept.
- [x] **Full-screen mode** — expand toggle in the thread header → `fixed inset-0` edge-to-edge
      thread (100dvh), Esc or the compress button exits, body scroll locked behind it.
- [x] **Composer** — WhatsApp bar: "+" insert button (rotates to ×; opens a tabbed Quick replies /
      Products picker), pill input ("Type a message"), round green send button.
- [x] Bonus: Enquiries "Open chat" now deep-links to the exact conversation (`?wa=<contact>`);
      conversation list rows restyled WhatsApp-like (avatar · name + time · preview · green
      needs-reply dot).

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

### 2a. Proper enquiry summaries — ✅ BUILT 2026-07-17
- [x] `FormatInstructions` + the generation meta-prompt now REQUIRE the notify note to be a full
      readable sentence (what/quantity/where/deadline; "never a bare number, product code or
      fragment").
- [x] **Weak-note fallback** (`staffNote` in [processor.go](../../internal/bot/processor.go)): a
      thin/bare-number note (the "223" bug) is replaced with `Customer said: "<their message>"` —
      always meaningful, never invented. Unit-tested.
- [ ] Show the **customer's friendly name** (spine profile) on the enquiry row — deferred; rows
      show the number today, same as WhatsApp does for unsaved contacts.

### 2b. Intent classification (none / low / medium / high) — ✅ BUILT 2026-07-17
- [x] **Model:** notify now carries `intent` (`none|low|medium|high`) — same message, **0 extra LLM
      calls**. Parsed + normalised at the boundary (junk degrades to unclassified, never fails the
      reply); `Validate` guards manual construction. Both WhatsApp + web channels persist it.
- [x] **Schema:** migration `0026_event_intent.sql` — `events.intent text not null default ''`
      ('' = unclassified; no backfill). Applies on deploy boot.
- [x] **API ordering:** `Events` ranks open events hot-first (new → intent rank → recency), so
      high-intent leads surface at the top by default.
- [x] **UI:** intent badge on each event (🔥 High red / Medium amber / Low blue / No-signal grey;
      unclassified shows nothing) + an **Intent filter dropdown** with per-tier counts.
- [ ] **Dashboard/Brain tie-in:** feed high-intent enquiries into the Daily Brief ("3 hot leads
      waiting") — next slice (see [BRAIN_V2_PLAN.md](BRAIN_V2_PLAN.md)).

**Decision taken:** 4 tiers (none/low/medium/high); "none" = no buying signal (support/complaint/FYI).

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
