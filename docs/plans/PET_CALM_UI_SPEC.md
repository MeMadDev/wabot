# Pet mode: calmer palette + Templates UX (design spec)

Dev-flow `pet-templates-calm`, scope ticket `06c114aa`. Author: product-designer, 2026-12-11.
Founder, 2026-12-11: *"colors in pet crm are too bright; as it is a daily-use thing it should be
minimal and user-friendly."*
Data side (endpoints, tables, statuses, Meta calls) belongs to `docs/plans/PET_TEMPLATES_PLAN.md`
(pm-tech-lead). This file covers UX only; where a screen needs a field, §5 lists it as a question,
not a decision.

Evidence for "before": the current UI was rendered on 2026-12-11 (local `next dev` on :3011,
mocked API, pet mode, light) at 360, 390 and 1280 px: `/pet`, `/pet/bill`, `/pet/customers`,
`/pet/customers/pc1`, `/bots/b1`, `/bots/b1/chats` (list + `?wa=` thread), `/settings`, `/billing`,
`/broadcasts/templates` (pet and products).

---

## 0. Decisions in one screen

1. **Neutral surfaces.** Cream `#FAF7F2` and the warm beige borders go. Surfaces become a near-neutral
   stone (`#F7F6F3` app, white cards, `#E4E2DD` borders). Cards keep the 24 px radius.
2. **One accent: "Clay" `#A8482A`.** The same family as the SmartSeller Pets coral, so the brand still
   holds, with about half the saturation. Use it **only** for the primary button on a screen and for
   selection: the active tab, the selected row bar, the checked control, the focus ring.
   Links, eyebrows, icons and badges stop using it.
3. **Muted status colours.** Pale washes with dark text, every chip with an icon and a word.
   The yellow fill (`#FFF5D6` with a `#FFE18D` border) and the mint green go.
4. **Ink sidebar stays, calmer.** The active item turns from a cream pill with a coral icon into a
   dark-grey pill with white text. The coral count badge turns grey.
5. **Calmer labels.** The mono, letter-spaced, uppercase eyebrows ("B I L L S") become 12 px
   sentence-case labels (`.pet-mono` in `globals.css`, CSS only).
6. **The logo keeps its coral.** The paw tile and gold dot are the brand mark, so the coral stays
   there and nowhere else (`--pet-mark-bg`, new).
7. **Products mode does not change at all.** Every new token is defined in `:root` with a value that
   equals what products mode computes today, and is overridden only in `[data-vertical="pet_shop"]`.
8. **Pet mode stays light-only.** This is the standing rule in `docs/kb/features/pet-mode.md`
   ("Light-only") and `isLightOnly` in `web/lib/vertical.ts`. "Dark still works" here means the
   products dark theme stays exactly as it is, because no `:root` or `[data-theme="dark"]` value
   changes. A pet dark theme is out of scope (§6).

---

## 1. Calm palette

### 1.1 What reads as too bright today (seen, not guessed)

At `/pet` 1280 px the **coral `#C93812` shows up 9 times above the fold**:
- the paw logo tile;
- the active nav icon;
- the coral count badge on "WhatsApp inbox";
- "New bill" in the header;
- "New bill" again at the bottom of the sidebar;
- 3 underlined coral links ("See status", "Check status", "See who said yes");
- the coral **Ask Meera** pill floating over the Reminders card.

The other problems:
- Up to **three tinted banners** stack on Today (beige "Free trial", beige "approving", plus a
  warning).
- The "didn't go out" card is a **bright yellow block** (`--warn-soft #FFF5D6`, `--warn-border #FFE18D`).
- The page itself is cream (`#FAF7F2`), so every white card sits on a warm tint, with beige borders.
- In the shared inbox at 1280 px:
  - the "All" segment is a **solid coral fill**;
  - the selected conversation is peach with a **coral name**;
  - the "WA" chips are WhatsApp green on a green wash.
- On `/broadcasts/templates` in pet mode, the fee note is a pink-peach panel and the active sub-tab is
  a solid coral fill.
- On the phone:
  - the top-bar Meera "M" is a coral disc;
  - the active bottom tab is a peach pill with a coral icon and label;
  - the Inbox badge is coral.
- Everywhere: mono uppercase eyebrows ("TODAY · FRI 11 DEC", "BILLS", "CUSTOMER'S WHATSAPP NUMBER")
  read as technical noise on a till screen.

### 1.2 Rules for the new palette

- Per screen, at most **one** filled accent element: the primary action (New bill / Send bill /
  Send message / Submit for approval). When a screen has a page header action and a sidebar CTA at
  1280 px, the sidebar's "New bill" becomes a secondary (outline-on-ink) button (§1.6, S-4).
- Selection is shown with the accent as a **line or ring**, never as a fill: a 2 px bottom bar on
  tabs, a 3 px inset bar on the selected row, the checked box, the focus ring.
- Status is pale wash + dark text + icon + word. Colour never carries meaning alone.
- Links are ink (`--text-primary`), underlined, weight 600.
- Text contrast is at least 4.5:1, and borders on inputs and controls are at least 3:1.

### 1.3 Token table, `[data-vertical="pet_shop"], .auth-pets` block in `web/app/globals.css`

Before = today's value (globals.css lines 370–437 and 634–639). After = the new value.
Contrast was computed with the WCAG formula (script run 2026-12-11; numbers in §1.4).

| Token | Before | After | Role / note |
|---|---|---|---|
| `--bg-app` | `#FAF7F2` (cream) | `#F7F6F3` | page; near-neutral stone |
| `--bg-card` | `#FFFFFF` | `#FFFFFF` | unchanged |
| `--bg-card-alt` | `#FAF7F2` | `#FAFAF8` | |
| `--bg-hover` | `#F3EEE6` | `#F1F0ED` | hover, skeleton base, seg track |
| `--border` | `#E6DFD3` (beige) | `#E4E2DD` | |
| `--border-soft` | `#EFECE6` | `#EEEDE9` | row dividers |
| `--text-primary` | `#16141A` | `#1C1B1F` | 15.9:1 on app |
| `--text-secondary` | `#5C5866` | `#57555C` | 6.8:1 on app |
| `--text-muted` | `#6B6575` | `#6B6970` | 5.0:1 on app, 4.75:1 on hover |
| `--input-border` | `#8F8778` (brown) | `#8C8A90` | 3.2:1 on app, 3.4:1 on white (non-text ≥ 3) |
| `--input-bg` | `#FFFFFF` | `#FFFFFF` | unchanged |
| `--brand` | `#C93812` | `#A8482A` (Clay) | primary button fill, selection line, focus ring. White on it 5.8:1 |
| `--brand-hover` | `#B8320F` | `#8F3B22` | white on it 7.5:1 |
| `--brand-2` | `#FF5B2E` | `#C27A5E` | decorative only (no text) |
| `--brand-soft` | `#FFF0EC` (peach) | `#F5EFEC` | selected-row wash; ink text 15.0:1 |
| `--brand-glow` | `rgba(216,62,22,.18)` | `rgba(168,72,42,.12)` | |
| `--brand-gradient` | ink gradient | unchanged | |
| `--brand-text` | `#C93812` | `#A8482A` | 5.4:1 on app (selection text only, e.g. active bottom tab) |
| `--slate` | `#16141A` | `#1C1B1F` | toast pill |
| `--warn` | `#9E5B00` | `#8A5A12` | 5.4:1 on its soft |
| `--warn-soft` | `#FFF5D6` (bright yellow) | `#FAF4E6` | |
| `--warn-border` | `#FFE18D` | `#EADFC6` | |
| `--success` | `#0B7A43` | `#2F6B4F` | 5.6:1 on its soft |
| `--success-soft` | `#E8FAF0` (mint) | `#EEF4F0` | |
| `--success-border` | `#A7EBC7` | `#D3E3D9` | |
| `--info` | `#4A4852` | `#4A4850` | 7.9:1 on its soft |
| `--info-soft` | `#F3EEE6` (beige) | `#F1F0ED` | |
| `--info-border` | `#E6DFD3` | `#E4E2DD` | |
| `--danger` | `#C01F2F` | `#B1263B` (cooler crimson, so it reads apart from Clay) | 5.8:1 on its soft, 6.5:1 on white |
| `--danger-soft` | `#FDF0F1` | `#FCEFF1` | |
| `--danger-border` | `rgba(192,31,47,.22)` | `rgba(177,38,59,.20)` | |
| `--live-green` / `--emerald` | `#12B76A` | `#2F8F5F` | dots only, always beside a word |
| `--bg-sidebar` | `#16141A` | `#16141A` | unchanged (ink sidebar and phone top bar stay) |
| `--nav-fg` | `#B8B2C0` | `#B8B2C0` | unchanged, 8.4:1 |
| `--nav-fg-active` | `#16141A` | `#FFFFFF` | |
| `--nav-bg-active` | `#FAF7F2` (cream pill) | `#2A2830` | white on it 14.5:1 |
| `--nav-icon-active` | `#C93812` | `#E8B8A6` (Clay tint on ink) | 8.2:1 on `#2A2830` |
| `--nav-coral-on-ink` | `#FF7A52` | `#E8B8A6` | "Pets" in the wordmark, focus outline on ink |
| `--nav-sub-fg` | `#9A93A3` | `#9A96A3` | 6.0:1 on ink |
| `--nav-locked-fg` | `#8A8494` | `#8A8494` | unchanged |
| `--nav-badge-bg` | `#C93812` | `#3A3741` | count badge; white on it 11.7:1 |
| `--nav-badge-fg` | `#FFFFFF` | `#FFFFFF` | |
| `--nav-chip-bg` | `#312D38` | `#2A2830` | |
| `--badge-brand` | `#C93812` | `#1C1B1F` | bottom-tab needs-reply count: ink, not coral |
| `--badge-danger` | `#C01F2F` | `#B1263B` | hot-lead count |
| `--tabbar-pill` (pet override, new) | `var(--brand-soft)` peach | `#F1F0ED` | active bottom tab pill becomes neutral; icon + label stay `--brand-text` |
| `--pet-gold` | `#FFD447` | `#FFD447` | logo dot only, unchanged |
| `--pet-shadow-card` | 2-layer | `0 1px 2px rgba(28,27,31,.04)` | flatter; the border does the work |
| `--color-orange-50…900` | coral ramp | `#FAF6F4 #F5EFEC #EAD9D1 #D9B5A6 #C27A5E #A8482A #8F3B22 #7A321D #652918 #512113` | keeps any `orange-*` utility on-palette |

**New tokens** (also in `globals.css`). Each gets a `:root` default equal to what products mode
computes today, so products stays byte-identical, and a pet override:

| New token | `:root` default (products) | Pet value | Consumed by (call site to switch) |
|---|---|---|---|
| `--pet-mark-bg` | — (pet only) | `#C93812` | `PetMark.tsx:23` (logo keeps the brand coral) |
| `--link` | `var(--brand)` | `var(--text-primary)` | every link listed in §1.6 |
| `--seg-on-bg` | `var(--brand)` | `var(--bg-card)` | chats source segment `chats/page.tsx:779`, broadcasts sub-tabs `broadcasts/layout.tsx:41` |
| `--seg-on-fg` | `#fff` | `var(--text-primary)` | same |
| `--seg-on-shadow` | `0 1px 2px rgba(0,0,0,.15)` | `0 1px 2px rgba(28,27,31,.10), inset 0 0 0 1px var(--border)` | same |
| `--fab-bg` / `--fab-fg` / `--fab-border` | `var(--brand)` / `#fff` / `transparent` | `var(--bg-card)` / `var(--text-primary)` / `var(--border)` | Ask Meera pill `MeeraAssistant.tsx:106`, Meera disc in the phone top bar `Chrome.tsx:173` (pet: `#3A3741` disc on ink) |
| `--row-selected-fg` | `var(--brand)` | `var(--text-primary)` | selected conversation name `chats/page.tsx:825` |
| `--needs-reply` | `var(--wa-green)` | `var(--text-primary)` | needs-reply dot and time in the conversation list, `chats/page.tsx:829, 848` |

`.pet-mono` (globals.css 465–471) becomes: `font-family: var(--font-pet-body); font-size: 12px;
font-weight: 600; text-transform: none; letter-spacing: 0; font-variant-numeric: tabular-nums;`.
Every caller already passes sentence-case text ("Bills", "Today · Fri 11 Dec", "Customer's WhatsApp
number"), so the change is CSS only. Bill times ("11:45 AM") stay aligned through `tabular-nums`.

### 1.4 Contrast evidence (WCAG ratio, computed 2026-12-11)

| Pair | Ratio | Pair | Ratio |
|---|---|---|---|
| white on Clay `#A8482A` | 5.79 | Clay on `#F7F6F3` | 5.36 |
| white on `#8F3B22` (hover) | 7.46 | ink `#1C1B1F` on `#F5EFEC` | 15.04 |
| `#57555C` on `#F7F6F3` | 6.80 | `#6B6970` on `#F7F6F3` / `#F1F0ED` / white | 5.01 / 4.75 / 5.41 |
| `#8C8A90` input border on white / app | 3.41 / 3.16 | `#2F6B4F` on `#EEF4F0` | 5.64 |
| `#8A5A12` on `#FAF4E6` | 5.39 | `#B1263B` on `#FCEFF1` | 5.84 |
| `#4A4850` on `#F1F0ED` | 7.90 | white on `#2A2830` (nav active) | 14.54 |
| `#E8B8A6` on `#2A2830` | 8.19 | `#9A96A3` on ink `#1B1A1F` | 5.98 |
| white on `#3A3741` (nav badge) | 11.65 | white on `#B1263B` (danger badge) | 6.54 |

The old `--brand` `#C93812` on cream measured 4.84:1, so the change is also a small contrast gain.

### 1.5 Hard-coded colours in pet code that bypass tokens

`web/components/pets/*` and `web/app/pet/*` are almost fully tokenised. The full grep found 5 hits:

| File:line | What | Fix |
|---|---|---|
| `web/components/pets/PetSettingsCard.tsx:231` | `text-white` + inline `var(--brand)` + `hover:opacity-90` (ad-hoc primary button) | use `pet-btn-primary` (owns hover, disabled, white text) |
| `web/components/pets/PetSettingsCard.tsx:345` | same ("Save hours") | same; "Save hours" is secondary on a settings card → `pet-btn-secondary` |
| `web/components/pets/PetMark.tsx:22–23` | `text-white` on `var(--brand)` tile | tile → `var(--pet-mark-bg)` (the logo keeps the coral) |
| `web/components/pets/PetMark.tsx:37` | `text-white` wordmark on ink | fine (on ink); no change |
| `web/components/pets/bill/ItemPicker.tsx:159–160` | `text-white` qty badge on `var(--brand)` | stays: it is a selection count (accent allowed); white on Clay 5.79 |

**Shared screens that pet mode shows, with hard-coded colours** (the builder must tokenise them
without changing products' computed values):

| File:line | Hard-coded | Pet effect | Fix |
|---|---|---|---|
| `web/app/bots/[id]/chats/page.tsx:593–596` | `#ec4899`, `#3b82f6`, `#25D366` + rgba washes (IG / WEB / WA chips) | green "WA" chip on every row | pet: hide the channel chip when the shop has only WhatsApp chats; otherwise neutral chip (`--bg-hover` / `--text-secondary`). Products: unchanged |
| `chats/page.tsx:779` | `var(--brand)` + `#fff` + `rgba(0,0,0,.15)` active segment | solid coral "All" | → `--seg-on-*` tokens |
| `chats/page.tsx:799` | `#fff` on `var(--warn)` needs-reply count | | → `--seg-on-fg` / badge tokens; replaced in pet by §2.6 |
| `chats/page.tsx:126` | `rgba(35,180,134,.14)` paused/live pill | | → `--success-soft` |
| `chats/page.tsx:1051` | `text-red-400` "Not delivered" | | → `var(--danger)` |
| `chats/page.tsx:1185` | `text-emerald-500` product price | bright green price | → `var(--text-secondary)` |
| `chats/page.tsx:41`, `715, 912, 948, 962, 976, 1230, 1255, 1271, 1300, 1394, 1401` | `#ffffff` avatar glyph, `hover:bg-black/10`, `bg-black/85` lightbox | WhatsApp chrome, intentional | keep (the WhatsApp look is a product decision, `--wa-chat-*`) |
| `web/components/MeeraAssistant.tsx:99, 106, 108` | `text-white`, `bg-white/20`, `var(--brand)` fill | coral floating pill | → `--fab-*` tokens |
| `web/components/Chrome.tsx:173` | `var(--brand)` disc for the "M" in the phone top bar | coral disc | → `--fab-bg` on ink (pet `#3A3741`) |
| `web/components/Chrome.tsx:149`, `Sidebar.tsx:372, 424, 478` | `rgba(255,255,255,.06)` dividers on ink | fine on ink | keep |
| `web/components/Sidebar.tsx:346, 348, 400, 412, 485, 505, 511` | `text-slate-*`, `hover:bg-white/5`, `hover:text-red-400` | fine on ink | keep (ink sidebar stays) |
| `web/components/nav/NavItems.tsx:58, 64, 133, 225` | `hover:text-white`, `group-hover:text-slate-300`, `hover:text-slate-200` | fine on ink | keep |
| `web/components/mobile/BottomTabs.tsx:121` | `text-white` badge on `badge.tone` | | keep; tone tokens change (`--badge-brand` → ink) |
| `web/app/broadcasts/layout.tsx:41` | `var(--brand)` + `#fff` active sub-tab | solid coral "Templates" | → `--seg-on-*` |
| `web/app/broadcasts/templates/page.tsx:168, 207, 221, 254` | `text-white` + `var(--brand)` | | → `.btn .btn-primary` |
| `web/app/broadcasts/templates/page.tsx:445–446` | `#0B141A` preview pane + `rgba(255,255,255,.4)` | dark WhatsApp preview in a light screen | → `var(--wa-chat-wall)` + `.wa-wall` (follows the theme like the inbox) |
| `web/components/onboarding/SetupGuide.tsx:75, 80, 93, 214, 237` | `text-white` on `var(--brand)` | coral pill on lg | in pet mode → `--fab-*` (same family as Meera) |

### 1.6 Token misuse in pet code (uses `--brand` for something that is not a primary action or selection)

These are tokens, not hard-coded colours, but they are why Clay would still show up 9 times. Each
switches to `var(--link)` (links), `var(--text-muted)` (eyebrows/icons) or the button classes:

| File:line | Today | Change to |
|---|---|---|
| `components/pets/EarlyAccess.tsx:82` | coral eyebrow | `--text-muted` |
| `components/pets/PetSettingsCard.tsx:242` | coral link | `--link` |
| `components/pets/WhatsAppCard.tsx:63` | coral "Try again" | `--link` |
| `components/pets/ui.tsx:100, 107` (`ReasonAction`) | coral fix links | `--link` |
| `components/pets/customers/PetsSection.tsx:43` | peach avatar + coral glyph | `--bg-hover` + `--text-secondary` |
| `components/pets/customers/PetsSection.tsx:129` | coral "Add pet" | `--link` |
| `components/pets/customers/CustomerDetail.tsx:108, 231` | coral links | `--link` |
| `components/pets/bill/Zones.tsx:48` | coral label | `--link` |
| `components/pets/bill/BillToast.tsx:191` | coral "Undo" | `--text-primary` (outline stays) |
| `components/pets/bill/TicketLines.tsx:73` | coral pet tag | `--text-secondary` |
| `components/pets/bill/ItemPicker.tsx:184` | coral "+" icon | `--text-secondary` |
| `components/pets/bill/CustomerZone.tsx:89` | coral spinner arc | `--text-muted` |
| `components/pets/bill/CustomerZone.tsx:167` | coral "+ Add new" dashed | `--text-primary` |
| `app/pet/page.tsx:311`, `app/pet/reminders/page.tsx:149` | coral links | `--link` |
| `components/Alert.tsx:127, 131` (shared) | coral action link in every banner | `--link` (products: `--link` = `--brand`, unchanged) |
| **S-4** `components/Sidebar.tsx:442–455` | second filled "New bill" in the sidebar | pet + lg: outline-on-ink (`border: 1px solid #3A3741`, white text); stays filled at phone width in the drawer |

These stay on `--brand` because they are selection or the primary action: `CustomerList.tsx:67`,
`BillSheets.tsx:145`, `CustomerZone.tsx:152, 158, 192`, `ItemPicker.tsx:160, 200`,
`PetBotTabs.tsx:45`, and every `pet-btn-primary`.

### 1.7 How it should look after (per surface)

- **1280 px, `/pet`:**
  - Ink sidebar; the active "Today" is a `#2A2830` pill with white text and a soft-clay icon; the
    inbox count is a grey `#3A3741` badge.
  - Stone page. The header has the only filled Clay button ("New bill"). Ask Meera is a white pill
    with a border.
  - At most one banner (§1.8). The "didn't go out" group is a pale `#FAF4E6` block with dark text.
- **390 / 360 px, `/pet`:**
  - Ink top bar with a grey Meera disc.
  - Bottom tabs: white bar; the active tab is a neutral `#F1F0ED` pill with a Clay icon and label;
    the Inbox count is an ink badge, the hot-lead count crimson.
  - Tiles: sentence-case labels, no mono.
  - The Bill tab is the primary route, so no filled button repeats on Today at phone width (unchanged).
- **`/pet/bill`:**
  - Send bill (filled Clay) is the single accent.
  - "Set price" warnings become `#8A5A12` text with no wash.
  - The Cash/UPI/Due segment already uses `.pet-seg` (white on grey): keep it.
- **Inbox (`/bots/{id}/chats`):**
  - the source segment is white-on-grey;
  - the selected row is a `#F5EFEC` wash + 3 px Clay inset bar + ink name;
  - in a WhatsApp-only shop there is no WA chip;
  - the thread keeps the WhatsApp look (`--wa-chat-*`, unchanged).
- **Never coloured:** whole cards, tiles, sheet headers, list rows in their resting state.

### 1.8 Small layout calm-downs (call-site, same slice, pet only)

- **Today banner budget = 1.** `PetSetupBanners.tsx` shows the trial line plus up to 2 banners today.
  - Move the trial line into the page header's sub line: "Free trial until 23 Dec" (`--text-secondary`).
  - Show only the single most urgent setup banner, in this order: connect WhatsApp > template
    rejected > submit > approving > shop name.
  - The "approving" state is `info` (neutral), never `warning`.
- `NotOutCard` on Today (`app/pet/page.tsx:212`): a pale warn wash only on the reason block. The bill
  chips inside stay white.

### 1.9 Products mode guard (acceptance)

Products mode must stay **byte-identical in computed style**.
- **Harness:** render `/`, `/bots/b1/chats`, `/broadcasts/templates`, `/customers` and `/billing` in
  products mode at 390 and 1280, light and dark, on `main` and on the branch.
- **Check:** for every visible element, diff `getComputedStyle` (`color`, `background-color`,
  `border-color`, `box-shadow`, `font-family`).
- **Pass:** 0 differences.

---

## 2. Templates UX (pet mode)

Terms on screen: **"Message templates"**, shortened to "Templates". Statuses in owner words:

| Meta / data status | Chip (icon + word) | Tone | One-line explanation under the name |
|---|---|---|---|
| sample (never saved) | ✎ **Sample** | neutral | "A ready-made message. Review it and send it to WhatsApp for approval." |
| draft | ✎ **Draft** | neutral | "Only you can see this. Send it to WhatsApp when it's ready." |
| pending | ◷ **Waiting for WhatsApp** | warn | "WhatsApp is checking it. This usually takes a few minutes, sometimes up to a day." |
| approved | ✓ **Ready to use** | success | "You can send this to any customer, even after 24 hours." |
| rejected | ! **Not approved** | danger | WhatsApp's reason in plain words (§2.4) + "Edit and send again" |
| paused | ‖ **Paused by WhatsApp** | warn | "Customers reported or ignored this message. WhatsApp paused it for a while. Try another template." |
| disabled | ✕ **Turned off by WhatsApp** | danger | "WhatsApp turned this template off. Make a new one with different wording." |
| no number connected | — | — | page-level state (§2.2 states) |

"Paused" and "disabled" need the data side to report them (§5 Q3); until then they are not shown.

### 2.1 Where it lives

- **Route:** `/pet/templates`, a pet tool page wrapped in `web/components/pets/PetToolPage.tsx` (Early
  access card without a grant, like the other pet tools). The route is final once pm-tech-lead
  confirms the data owner (§5 Q1).
- **Ways in:**
  1. Sidebar, WHATSAPP section: "WhatsApp inbox", then **"Message templates"**, the new item in
     `PET_SHOP` in `web/lib/nav.ts`.
  2. Phone: More drawer (same nav list). There is no 6th bottom tab.
  3. The in-chat panel: "Create a template" and "See all templates" (§2.5).
  4. Settings → receipts card (`PetSettingsCard.tsx`): "Manage templates".
  5. `/bots/{id}` Overview → the Broadcasts card stays as it is.
- **`/broadcasts/templates` in pet mode** redirects to `/pet/templates`, so pets never see the
  products page with its "Order updates" tab.
- **Operator:** §2.7.

### 2.2 Templates screen `/pet/templates`

**Reuse:**
- `PageHeader` (pet scale).
- `PetCard`.
- `ToneChip` (`components/pets/ui.tsx`) for status.
- `OverflowMenu` (`components/OverflowMenu.tsx`) for row actions.
- `ModalSheet` via `SheetFrame` for the editor.
- **Extract** from `app/broadcasts/templates/page.tsx`, unchanged, into `web/lib/templates/validate.ts`:
  `variableIndices`, `bodyError`, `LIMITS`. Products and pet then share one validator mirror. The
  products page then imports it, with no visual change.

**Header:**
- Eyebrow "WhatsApp". Title "Message templates".
- Sub line: "WhatsApp needs an approved message to reach a customer after 24 hours, or to message
  first."
- Actions: **Create template** (primary, the only filled button) · **Refresh status** (secondary;
  spinner while busy; disabled while busy).

**Fee note** (one line, under the header, `--text-secondary`, no coloured panel):
"WhatsApp (Meta) charges a small fee for each template message. It's paid from your WhatsApp
account, not to SmartSeller." Link: "How it works" → `/help/…` (help article to add). No amount.

**Filter bar** (dropdowns, not chips):
- **Status** select: All · Ready to use · Waiting for WhatsApp · Needs your attention (Not approved,
  Paused, Turned off) · Drafts & samples.
- **Search** input "Search templates".
- At 360/390 the search is full width and Status sits below it (full width). At 1280 they sit on one
  row, search 320 px.
- Hidden when there are fewer than 6 templates in total.

**List** (sections, in this order; an empty section is not shown):
1. **Needs your attention** (rejected / paused / disabled).
2. **Ready to use**.
3. **Waiting for WhatsApp**.
4. **Drafts**.
5. **Samples to start with.** Shown while fewer than 4 of the samples have been saved; a used sample
   disappears from here.
6. **Receipts and reminders (set up by SmartSeller).** The system pack from `/api/pet/templates`
   (`PetTemplate[]`): read-only rows, status chip, and **Send for approval** when not yet submitted,
   which calls the existing submit. Note: "SmartSeller writes these so receipts and reminders work.
   You can't edit them."

**Row anatomy** (`PetCard`, divided list, row min-height 72 px, the whole row is a button that opens
the review sheet):
- Line 1: friendly title (≤ 40 chars, truncates with an ellipsis, full title in `title`) · status chip.
  The kind shows as a muted word: "Update" (utility) or "Offer" (marketing).
- Line 2: body preview, variables rendered as grey inline tokens `[Customer name]`; 2 lines max,
  clamped.
- Line 3 (only when relevant), `--text-muted` 13 px: "Sent to WhatsApp 11 Dec, 2:10 pm" /
  "Approved 11 Dec" / the rejection reason (danger text, 2 lines max).
- Right: a primary row action as a text button, then `OverflowMenu` (`⋯`, 44×44).

| Status | Row action | Overflow items |
|---|---|---|
| sample | **Review** | — |
| draft | **Send for approval** | Edit · Duplicate · Delete (danger) |
| pending | — | Duplicate |
| approved | **Use in a chat** (opens the inbox) | Duplicate · Delete (danger, confirm) |
| rejected | **Edit and send again** | Duplicate · Delete (danger) |
| paused / disabled | — | Duplicate · Delete (danger) |

Deleting an approved template asks to confirm (`ModalSheet`): "Delete '{title}'? You can't send it
again, and WhatsApp keeps the name blocked for a while, so a new one needs a different name."
Buttons: "Keep it" (secondary) and "Delete" (`.btn-danger`).

**Breakpoints:**
- **360 / 390:**
  - Single column, 16 px gutters.
  - The header actions wrap below the title: Create template full width, Refresh status as an icon
    button (44×44, `aria-label="Refresh status"`) beside the title.
  - Row action moves to line 4, left-aligned (min-height 44). The overflow stays at top right.
  - No horizontal scroll: the title and body use `min-w-0` + truncate/clamp, the grid has a base
    `grid-cols-1`.
- **768:** same as phone with 24 px gutters; header actions on one row.
- **1280:** content column max 880 px, left-aligned with the other pet pages. The row action and
  overflow sit right-aligned on line 1.

**States:**
- **Loading:** header renders; 4 skeleton rows (`skeleton-line h-[72px]`), `aria-busy`.
- **Error:** `Alert` error: "Couldn't load your templates. Check your internet and try again."
  [Try again]. The header stays usable.
- **No number connected:** `Alert` info: "Connect your WhatsApp number first. Templates are sent to
  WhatsApp from your number." [Connect WhatsApp] (`useConnectWhatsAppHref`). Samples still show and
  can be reviewed and saved as drafts. "Send for approval" is disabled, with the hint "Connect
  WhatsApp first".
- **Not live** (trial in setup mode, `test`): sending for approval is allowed (Meta review needs no
  live plan). Using a template in a chat follows the go-live gate (§2.5).
- **Empty** (no templates, all samples already removed; rare): "No templates yet. Start with a
  ready-made one or write your own." [Create template].
- **Refresh status:** success toast `PetToast` "Status updated" (or "2 templates were approved"
  when something changed). Failure: inline `Alert` error "Couldn't reach WhatsApp. Try again in a
  minute."
- **Sent for approval:**
  - row chip → Waiting for WhatsApp; toast "Sent to WhatsApp for approval".
  - Failure:
    - Meta's validation error, in plain words, inside the sheet;
    - 409 not connected → the Connect state;
    - network → "Couldn't send. Check your internet and try again." Nothing is lost.

### 2.3 Review / edit sheet

`SheetFrame` (bottom sheet under 640 px, centred dialog from 640). `size="lg"` from 1024, with a
two-column body: form left, live WhatsApp preview right (`.wa-wall`, `.wa-bubble .wa-in`, follows the
theme). Below 1024 the preview sits above the form, collapsed to the first 4 lines with "Show full
preview".

| Field | Control | Limit (mirrors the Go validator; final numbers from PET_TEMPLATES_PLAN) | Error copy |
|---|---|---|---|
| Name | text, "e.g. Order ready for pickup" | 1–40 chars; the server derives the Meta name (`a-z0-9_`, ≤ 512); never shown as snake_case | "Give it a short name." / "Use 40 characters or fewer." / "You already have a template with this name." |
| Kind | 2-option `.pet-seg`: **Update** (about a purchase, booking or visit) · **Offer** (sales, new stock, festivals) | required | — |
| Language | select: English · Hinglish (written in English letters) · Hindi | required | — |
| Message | textarea 6 rows + **Insert detail ▾** (dropdown: Customer name, Pet name, Shop name, Date, Time, Amount, Other…) | ≤ 1024 chars; details `{{n}}` in order, not first, not last, never two side by side (`bodyError`) | the existing `bodyError` messages, reworded: "A detail can't be the very first word. Add something before it." etc. Counter "212 / 1024" turns danger past the limit |
| Example for each detail | one input per detail, labelled by its name ("Customer name, e.g. Riya") | required, 1–60 chars, no new lines | "WhatsApp needs an example for every detail." |
| Footer | hidden; "Add a footer" disclosure | ≤ 60 chars, no details | — |

The owner never sees `{{1}}`. Details show as grey pill tokens in the preview and as `[Customer name]`
in plain text fields. Storage maps the pills to `{{n}}`.

- **Buttons:**
  - sample / draft: **Send for approval** (primary) · **Save draft** (secondary) · Cancel (ghost);
  - rejected: same, labelled "Send again";
  - pending / approved: read-only view with **Duplicate**, then **Close**.
- **Confirm before sending:** a single inline line above the buttons, not a second modal: "WhatsApp
  will check this message. You can't edit it after you send it." The send button shows "Sending…",
  is `aria-busy`, and repeat clicks are ignored.
- **Unsaved changes on close:** "Discard changes?" with Keep editing / Discard.

**Samples** (owner copy; details in brackets; final wording reviewed with pm-tech-lead for Meta
category fit):
1. **Reply to an older chat** (Update): "Hi [Customer name], sorry we couldn't reply in time. We're
   here now. Reply to this message and we'll help you right away. – [Shop name]"
2. **Order ready for pickup** (Update): "Hi [Customer name], your order is ready at [Shop name].
   You can pick it up any time today."
3. **Grooming booked** (Update): "Hi [Customer name], [Pet name]'s grooming is booked for [Date] at
   [Time]. Reply here if you need to change it."
4. **Back in stock** (Offer): "Hi [Customer name], [Product] is back in stock at [Shop name]. Reply
   YES and we'll keep one aside for you."

### 2.4 Rejection reasons in owner words

Map Meta's reason codes. Unknown codes read "WhatsApp didn't approve this message. Try simpler
wording, and don't add links or phone numbers in the details." Never a raw code.

| Meta reason (data side) | Owner copy |
|---|---|
| `INVALID_FORMAT` | "Something in the format isn't allowed. Check the details are in the middle of a sentence." |
| `PROMOTIONAL` (sent as Update) | "WhatsApp thinks this is an offer. Change the kind to Offer and send again." |
| `ABUSIVE_CONTENT` / `SCAM` | "WhatsApp flagged the wording. Rewrite it plainly and send again." |
| `TAG_CONTENT_MISMATCH` | "The kind doesn't match the message. Pick Update or Offer to match what it says." |

### 2.5 In-chat panel: 24-hour window closed

**When:** the open thread is a WhatsApp chat (`canReply`) and the customer's last inbound message is
more than 24 h old (`inWindow === false`, `chats/page.tsx` ~634). This also covers a chat started
by the shop with no inbound message yet. The server still enforces the rule.

**Where:**
- The composer bar (text field, attach, send) is **replaced** by a docked bar in the same place,
  same height (min 64 px), `--wa-chat-panel` background.
- Text, `--wa-chat-text` 14 px: "**More than 24 hours since {first name} last wrote.** WhatsApp only
  lets you send an approved message now."
- Button **Send a template** (primary, Clay, `h-11`).
- Link "Why?" → help article.
- On phones (full-screen thread, `data-float-hide`):
  - the text shortens to "24-hour window closed";
  - the button stays full-label;
  - the bar sits above the home-indicator inset (`env(safe-area-inset-bottom)`);
  - the phone-only "Reply window closed" note at `chats/page.tsx:994–999` is removed, because the
    bar says it.

**Sheet** (`ModalSheet` via the chat's existing modal pattern, `size="md"`; bottom sheet under 640):

*Step 1, pick:*
- Title "Send a template to {name}".
- A search input when there are more than 5 approved templates.
- List of **Ready to use** templates only: title, kind word, 2-line preview. Single-select radio
  rows, min-height 56. Most recently used first; "Reply to an older chat" pinned first when it is
  approved.
- Footer: Cancel · **Next** (disabled until one is picked).

*Step 2, fill:*
- One field per detail. Prefilled where known:
  - Customer name = the contact's saved name (else empty);
  - Shop name = the workspace name;
  - Pet name = a select of this customer's pets when there are any.
- Live preview bubble (`.wa-bubble .wa-out`).
- Limits per value: 1–60 chars, no new lines, no more than 4 spaces in a row (Meta rule).
- Footer: Back · **Send message** (primary; "Sending…"; `aria-busy`).
- Fee hint: "WhatsApp may charge a small fee for this message."

**States:**
- **Loading templates:** 3 skeleton rows.
- **Error:** "Couldn't load your templates." [Try again].
- **None approved, some waiting:**
  - "Your templates are waiting for WhatsApp's approval. This usually takes a few minutes."
  - Show each pending one greyed with its chip.
  - Button **See all templates** → `/pet/templates`.
- **None at all:**
  - "You don't have an approved template yet. Create one now. It takes about a minute, and
    WhatsApp usually approves it within a few minutes."
  - Primary **Create a template** → `/pet/templates?new=1&from=chat&wa={id}`. The new-template sheet
    opens pre-picked on sample 1; after a save it returns to the chat.
- **Number not connected:** the bar reads "Connect your WhatsApp number to message customers."
  [Connect WhatsApp].
- **Not live (go-live gate):**
  - bar text "Messages can't go out yet. Your pet tools are in setup mode.";
  - button "See Billing" → `/billing` (same wording family as `TRIAL_COPY.whatsappPaused`);
  - the sheet does not open.
- **Message limit reached:** server 402/429 → in-sheet `Alert` error with the server's plain text +
  "See Billing". The sheet stays open, fields kept.
- **Sent:**
  - the sheet closes;
  - an outbound bubble appears at once with a small "Template" caption above the text and the
    normal ticks;
  - toast "Sent". The bar stays, because the window only reopens when the customer replies.
- **Send failed:** the bubble shows the existing failed style with the reason in plain words + "Tap
  to retry" (existing pattern, `chats/page.tsx:1051`, now `--danger`).
- **Customer replies:** on the next poll `inWindow` turns true and the normal composer comes back
  without a reload.
- **Customer opted out (STOP):** the bar reads "{name} asked not to get WhatsApp messages from you."
  No button. A Re-subscribe link goes to their profile (existing `ResubscribeButton`).

### 2.6 Needs-reply state in the inbox (pet mode)

Today: a separate full-width "Needs reply" pill under the 3-way segment, with a yellow active state
and a green dot + green time on rows.

**Pet:**
- **Filter:** one 2-option segment replaces both controls: **All** · **Needs reply (n)**.
  - Uses `--seg-on-*`; the count sits in the label in `--text-secondary`.
  - Web and IG filters stay hidden in pet mode unless a non-WhatsApp chat exists; then a **Channel**
    dropdown appears beside the search, not more chips.
  - The selection persists in the URL `?f=needs` so a Today → "Open inbox" link can land filtered
    (the Today WhatsApp card links with `?f=needs` when n > 0).
- **Row in needs-reply state:**
  - name weight 600 in `--text-primary`;
  - time in `--text-primary` (others `--text-muted`);
  - an 8 px **ink** dot (`--needs-reply`) at the right, `aria-label="Needs reply"`;
  - under the preview, when the window is closed: a muted 12 px line "24-hour window closed", with
    no colour.
- **Empty "Needs reply":** "All caught up. No chats are waiting for you." with the line "New
  messages show here as soon as they come in."
- **Thread header** while the chat needs a reply: the existing subline gains "· Waiting for you
  since 2:10 pm" in `--text-secondary`.
- **Counts agree:** the sidebar badge, bottom-tab badge, Today card and segment count all read the
  same `needs_reply` source. The builder must cite the field.
- **Breakpoints:**
  - 360/390: the segment is full width, 44 px tall;
  - 1280: the segment sits inside the 380 px list column, under the search.

### 2.7 Operator journey (admin)

Owners will ask "my template is stuck" or "why was it rejected". The operator needs to see it and
re-check it; the operator never edits an owner's message.

**Where:** `/admin/users/[userId]#whatsapp` → new card **Message templates** after the Notifications
card. File `web/components/admin/business/TemplatesCard.tsx`, styled like the other business cards.
Pet shops also get one line in `PetPilotHealth.tsx`: "Templates: 3 ready · 1 waiting · 1 not
approved" linking to the card.

**Card content:**
- Summary line: "{n} ready · {n} waiting · {n} not approved · last checked {IST time}".
- Table (stacked cards under 768): Name · Kind · Language · Status chip · Sent to WhatsApp (date) ·
  Reason (plain words + the raw Meta code in `--text-muted` mono, for the operator only).
  Newest first, 20 per page, Show more.
- Action **Check status with WhatsApp** (secondary). It re-syncs this business's templates from Meta.
- No create, edit or delete.

**Results:**
- Success: inline line "Checked just now. 1 template changed: 'Order ready for pickup' is now Ready
  to use." or "Checked just now. Nothing changed."
- Failure: "Couldn't reach WhatsApp for this business: {server reason}. Nothing changed." [Try again]
- No number: "This business hasn't connected a WhatsApp number. There are no templates to show."
- 429: "Checked a moment ago. Try again in a minute."

**Admin "Needs you" (`/admin`):** an FYI row "Template not approved · {business}" for a rejection
in the last 7 days. This needs a B-side attention rule (§5 Q6). It opens `#whatsapp`.

`SURFACES.md` rows to add when built: `/pet/templates`, the in-chat template panel, the admin
Templates card.

### 2.8 Copy deck (exact strings)

| Key | String |
|---|---|
| nav | Message templates |
| page.title / sub | Message templates / WhatsApp needs an approved message to reach a customer after 24 hours, or to message first. |
| fee | WhatsApp (Meta) charges a small fee for each template message. It's paid from your WhatsApp account, not to SmartSeller. |
| create / refresh | Create template / Refresh status |
| sections | Needs your attention · Ready to use · Waiting for WhatsApp · Drafts · Samples to start with · Receipts and reminders (set up by SmartSeller) |
| toast.sent | Sent to WhatsApp for approval |
| toast.refreshed | Status updated |
| chat.bar | More than 24 hours since {first name} last wrote. WhatsApp only lets you send an approved message now. |
| chat.bar.phone | 24-hour window closed |
| chat.button | Send a template |
| chat.sheet.title | Send a template to {name} |
| chat.none | You don't have an approved template yet. Create one now. It takes about a minute, and WhatsApp usually approves it within a few minutes. |
| chat.pending | Your templates are waiting for WhatsApp's approval. This usually takes a few minutes. |
| chat.notlive | Messages can't go out yet. Your pet tools are in setup mode. |
| chat.sent | Sent |
| inbox.needs | Needs reply |
| inbox.empty | All caught up. No chats are waiting for you. |
| inbox.closed | 24-hour window closed |

No ₹ amount anywhere. Pets shows no price.

---

## 3. Acceptance checks for the design review

1. **Products byte-identical:** the §1.9 computed-style diff, 0 differences (products, light and dark,
   390 and 1280).
2. **Coral count:** pet `/pet` at 1280 has exactly 1 filled `--brand` element above the fold (New
   bill in the header), plus the logo tile (`--pet-mark-bg`). At 390: 0 filled Clay elements on
   Today (the Bill tab is the route).
3. **Contrast:** axe-core (or a computed-ratio harness) on `/pet`, `/pet/bill`, `/pet/customers`,
   `/bots/{id}/chats`, `/pet/templates`: 0 text failures under 4.5:1, 0 input borders under 3:1.
4. **No yellow / mint fills** remain: grep `globals.css` pet block for `#FFF5D6|#FFE18D|#E8FAF0|#A7EBC7|#FAF7F2|#FFF0EC`: 0 hits.
5. **Every §1.5/§1.6 line** is fixed or answered "won't fix" with a reason.
6. **Responsive:** 360, 390, 768, 1280. `scrollWidth == clientWidth`, no control under 44 px at
   < 640, bottom tabs and the in-chat bar never overlap (bar hidden on a full-screen thread, chat bar
   above the safe area).
7. **Templates:** each state in §2.2, §2.5 and §2.6 rendered with mocked data, including a
   40-character name, a 1024-character body, 10 details, 0 templates, 1 pending, 1 rejected with an
   unknown code, and an opted-out customer.
8. **Operator:** the admin card renders success, failure, no-number and 429, and Check status changes
   a row.

## 4. What I kept out, and why

- **A light sidebar for pets.** Calmer still, but it needs edits across `Sidebar.tsx`,
  `NavItems.tsx` and `Chrome.tsx` (white-on-ink utilities listed in §1.5) and a re-check of the
  bottom-tab and top-bar contrast. Revisit only if the founder still finds it heavy after this slice.
- **A pet dark theme.** Pet mode is light-only by rule; changing that is a founder decision.
- **Changing the WhatsApp-look thread** (`--wa-chat-*`). It is a deliberate product choice
  (WHATSAPP_UX_PLAN); the owner recognises WhatsApp.
- **Broadcast campaigns for pets.** Reminders cover outbound in pets; campaigns are not in this
  ticket.
- **Media/button headers in pet templates.** Text-only keeps the editor simple for a shop owner;
  products keeps its full builder.

## 5. Questions for pm-tech-lead (data side, `PET_TEMPLATES_PLAN.md`)

1. Do pet owner templates live in the products `marketing_templates` table (mode-scoped) or a
   pet-owned one? This decides whether `/broadcasts/templates` redirects or is shared.
2. Per conversation: `last_inbound_at` (or `window_open: bool`) on the list endpoint, so rows can
   show "24-hour window closed" without opening the thread.
3. Statuses: will `PAUSED` and `DISABLED` be stored? Is there a rejection reason code plus text?
4. The send-template endpoint: request (template id + values), errors (not live, limit, opted out,
   not approved, Meta failure), and the outbound message shape ("Template" caption).
5. Samples: are they seeded rows (status `sample`) or client-side constants? The UX works either way;
   "used samples disappear" needs a link from a draft to its sample key.
6. The admin attention rule for "template not approved" (B-side, `GET /api/admin/attention`), and the
   admin re-sync endpoint + rate limit.
7. The Go validator limits to mirror: name length, value length (I assumed 60), detail count.

## 6. Files a builder will likely own (for non-overlapping tickets)

- **Palette slice:**
  - `web/app/globals.css`;
  - `web/components/pets/{PetMark,PetSettingsCard,EarlyAccess,WhatsAppCard,ui,PetSetupBanners}.tsx`;
  - `web/components/pets/customers/{PetsSection,CustomerDetail}.tsx`;
  - `web/components/pets/bill/{Zones,BillToast,TicketLines,ItemPicker,CustomerZone}.tsx`;
  - `web/app/pet/page.tsx`, `web/app/pet/reminders/page.tsx`;
  - `web/components/{Alert,MeeraAssistant,Chrome,Sidebar}.tsx`, `web/components/onboarding/SetupGuide.tsx`;
  - `web/app/broadcasts/layout.tsx`;
  - the token-only lines of `web/app/bots/[id]/chats/page.tsx`.
- **Templates slice:**
  - `web/app/pet/templates/page.tsx` (new), `web/components/pets/templates/*` (new);
  - `web/lib/templates/validate.ts` (new, extracted), `web/app/broadcasts/templates/page.tsx`
    (import only + pet redirect);
  - `web/lib/nav.ts`, `web/lib/petApi.ts`;
  - `web/app/bots/[id]/chats/page.tsx` (composer swap + needs-reply segment).
  - `chats/page.tsx` overlaps the palette slice, so run the two one after the other on that file.
- **Operator slice:**
  - `web/components/admin/business/TemplatesCard.tsx` (new);
  - `web/components/admin/PetPilotHealth.tsx`;
  - the business page tab wiring.
