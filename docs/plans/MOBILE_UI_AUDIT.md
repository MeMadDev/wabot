# Mobile UI audit — CRM on a phone (before the mobile app)

Ticket b5a2490d (dev `demo-data-mobile-qa`) · product-designer · 2026-12-11 · status: audit, no code changed.

**Why:** the next step is a mobile app built from the CRM. Every screen an owner uses must
work on a phone first. This file lists what is broken, why, and the fix, grouped so that 2–3
frontend engineers can work in parallel without touching the same files.

## 0. How this was measured

- `web` dev server on :3011. Headless Chromium (playwright-core), `isMobile` + touch, at **360,
  390 and 414 px** wide (780 px tall). Products mode in **light and dark**; pet mode light only
  (it is light-only by design). Fake Supabase session; every `/api/*` answered by a mock of the
  real response shape (`web/lib/api.ts`, `web/lib/petApi.ts`), filled with deliberately messy
  data: 33-character customer names, a 70-character product name, a missing product image, a
  long URL in chat, a long template name, a failed receipt, a 75-character shop name.
- Per route and width the script recorded: `documentElement.scrollWidth` against the viewport,
  elements past the right edge that no scroller clips, every control under 44 px tall, inputs
  under 16 px (the iOS zoom trigger), fixed and sticky elements, and ellipsis-truncated text.
  Then a full-page screenshot.
- Interactions at 360 px: open the drawer, open Meera, open a chat thread, focus the composer
  with the viewport cut to 450 px (a stand-in for the keyboard), open Add product, Order detail,
  New campaign, and type into the counter bill.
- 43 routes × widths × themes = 210 renders + 22 interaction renders. Screenshots and raw JSON:
  `/private/tmp/claude-501/s/422719751593/scratchpad/mobile-audit/` (`shots/`, `results.json`,
  `interact.json`, harness `audit.mjs` + `interact.mjs`). That folder is temporary and may be
  cleared.

Severity: **P0** broken (cannot finish the task, or the page scrolls sideways) · **P1** hard to
use · **P2** polish.

### What already works (keep it)
- **No iOS input zoom anywhere.** The rule in `web/app/globals.css` (lines 227–240, inputs and
  selects at 16 px under 640 px) works: 0 inputs under 16 px on all 210 renders.
- **No sideways scroll in products mode**: on all 27 products-mode routes, at all 3 widths and
  both themes, `scrollWidth = viewport`. Orders, Leads and Customers are card lists, not tables,
  and filters are wrapping dropdowns (Stripe-style). No owner screen renders a `<table>`.
- The counter bill (`/pet/bill`) is the best mobile screen: a sticky send bar with
  `env(safe-area-inset-bottom)`, everything at 44 px, and no floating buttons in the way.
- Pet mode moves Meera into the top bar on phones (`web/components/Chrome.tsx` MobileTopBar),
  so pet pages have no floating buttons over the content. Products mode should copy this (§1.2).
- `SheetFrame` in `web/components/pets/ui.tsx` (a bottom sheet under 640 px with a sticky
  header, a 44 px close button, a scrolling body and a safe-area footer) is the right pattern
  for every modal (§1.3).

---

## 1. Shared-component fixes first (one fix, many screens)

### 1.1 Grid blowout: a `grid` with no base column count (P0 on 2 screens, latent on 18 more)
**Cause.** `className="grid gap-6 lg:grid-cols-12"` has no column template under `lg`, so the
single implicit column is sized `auto`. A child with `truncate` / `whitespace-nowrap` then pushes
the column to its full one-line width, and the whole page grows past the screen.

**Seen:**
- `/pet` (Today): the page is **430 px wide at 360, 390 and 414** (the "1 receipt didn't go
  out" card and Recent bills run 70 px off-screen). With Meera open, its panel is 414 px wide
  on a 360 px screen. Files: `web/app/pet/page.tsx` lines 41 and 122.
- `/pet/customers/[id]`: the pet cards spill out of the Pets card. **The "More for {pet}"
  button (mark in memory / archive) is off-screen at 360 px (x = 367–411)** and half-visible at
  390. Owners cannot reach it. File: `web/components/pets/customers/PetsSection.tsx` lines 139
  and 158 (`grid gap-3 @lg:grid-cols-2`), plus the `truncate` h3 inside `flex flex-wrap`
  (line 48).

**Fix spec.** Every responsive grid gets a base `grid-cols-1` (Tailwind's `minmax(0,1fr)`),
e.g. `grid grid-cols-1 gap-6 lg:grid-cols-12`. In `PetsSection` also put `min-w-0` on the h3's
flex parent. The full list of grids with this pattern (owner screens; admin, website builder and
storefront excluded):

| File | Lines |
|---|---|
| `web/app/pet/page.tsx` | 41, 122 **(P0)** |
| `web/components/pets/customers/PetsSection.tsx` | 139, 158 **(P0)** |
| `web/components/pets/customers/CustomerDetail.tsx` | 95 |
| `web/components/pets/TrialRequestForm.tsx`, `web/components/pets/StatusPill.tsx`, `web/components/pets/PetSettingsCard.tsx` | 1 each |
| `web/app/pet/reminders/page.tsx` | 1 |
| `web/app/page.tsx`, `web/app/help/page.tsx`, `web/app/help/[slug]/page.tsx` (2), `web/app/signup/page.tsx` (2), `web/app/reviews/page.tsx` | |
| `web/app/customers/[phone]/page.tsx`, `web/app/bots/[id]/page.tsx` | 1 each |
| `web/components/scan/ScanReviewPane.tsx`, `web/components/AgentEditor.tsx` | 1 each |

To list them again: `grep -rnoE 'className="[^"]*\bgrid\b[^"]*"' web/app web/components --include='*.tsx' | grep -E '(sm|md|lg|xl|@lg|@md|@sm):grid-cols' | grep -vE '[" ]grid-cols-'`.
A check that stays: add this grep to `web/scripts/` as a lint step (frontend's call).

### 1.2 Floating buttons (Ask Meera + Setup guide pill) cover content in products mode (P1, P0 in chat)
**Seen on every products-mode page at 360–414:** the two buttons sit at the bottom right
(y = 720–764 on a 780 px screen) over cards: product Edit/Delete, the campaign progress bar,
template rows, the customer Orders header, the Leads date, the automations preview. They slide
away only while scrolling down. In the chat thread with the keyboard up (§2, `/bots/[id]/chats`)
**they sit on top of the composer and the Send button (P0).**

Files: `web/components/MeeraAssistant.tsx` (lines 95–110), `web/components/onboarding/SetupGuide.tsx`
(line 71), `web/lib/floating.ts`, `web/components/Chrome.tsx` (MobileTopBar).

**Fix spec (under `lg`, products mode; pet mode already does the first half):**
1. Meera moves into the top bar, the same 44 px "M" button pet mode uses (Chrome.tsx
   MobileTopBar, `aria-label="Ask Meera for help"`). No floating Meera under `lg`.
2. The Setup guide becomes a top-bar chip next to it: a 44 px tall pill showing "5/7" with a
   progress ring, `aria-label="Setup guide, 5 of 7 done"`. It opens the same panel. Hidden
   once all steps are done (as today).
3. With both in the top bar, `<main>` loses the `pb-20 / pb-32` padding under `lg`.
4. Contract for full-screen views: if any element with `data-float-hide` is in the DOM,
   floating UI is hidden under `lg` (`body:has([data-float-hide])` in `globals.css`). The chat
   thread and test chat set it (§2). Keep `useFloatDock` for the counter bill.
5. Top bar at 360 px: hamburger 44 · logo mark · (wordmark only from 390 px) · spacer · Setup
   chip · Meera 44. Pet: hamburger · PetMark · (wordmark from 390 px, today it truncates to
   "SmartSe…" at 360) · Meera · New bill.

### 1.3 Modal → phone sheet (P1)
`web/components/Modal.tsx` centres a card with `p-4` around it and scrolls the whole panel.
Callers draw their own header and footer, so on a phone:
- **Add / Edit product** (`web/app/products/page.tsx` line 347): no close button in view, the
  Save button is below the fold inside the scroll, and placeholders stand in for labels and get
  cut off ("Price unit (optional), e.g. per ni").
- **Order detail** (`web/app/orders/page.tsx` ~line 510): the title wraps ("Order / #ORD_8F"),
  and **"Message on WhatsApp" sits on top of a long customer name** (lines 543–549: the name
  div is `min-w-0` with no wrap rule, the link is `shrink-0`).
- **New campaign** (`web/app/broadcasts/campaigns/page.tsx` ~line 300): footer wraps to 2 + 1
  (Cancel · Save draft / Send now on its own line).

**Fix spec.** Lift `SheetFrame` out of `web/components/pets/ui.tsx` into a shared
`web/components/ModalSheet.tsx` (`title`, `onClose`, `footer`, `size: "md" | "lg"`), re-export it
from pets/ui so pet code is unchanged, and use it for every CRM modal:
- under 640 px: a bottom sheet, `max-h-[92dvh]`, rounded top 24 px; a sticky header with the
  title (one line, truncates) and a 44 × 44 close; the body scrolls; a sticky footer with
  `padding-bottom: max(1rem, env(safe-area-inset-bottom))`.
- Footer under 640 px: actions stack full-width, **primary first** (Send now, then Save draft,
  then Cancel as a text button). From 640 px: a right-aligned row.
- Forms in a sheet use visible labels above inputs (placeholders only for examples).
- Light and dark: header and footer use `--bg-card` and a `--border-soft` divider (both tokens
  exist).
- Callers to move (shell group adds the component, the owning groups adopt it): products (2
  modals), orders, campaigns, templates, bot settings, `components/broadcasts/SendReviewModal.tsx`,
  `components/broadcasts/OrderTemplateModal.tsx`, `components/orders/ConvertOrderModal.tsx`,
  `components/contacts/ContactModals.tsx`, `components/import/ImportModal.tsx`,
  `components/scan/ScanModal.tsx`, `components/onboarding/SetupGuide.tsx` (list modal),
  `components/onboarding/VideoModal.tsx` (keep centred, video is landscape).

### 1.4 Tap targets under 44 px (P1)
There is no shared Button component: every page writes its own class string, which is why
heights drift between 26 and 42 px. Measured under 44 px (height × width):

| Control | Where | Size |
|---|---|---|
| Toggle switch `h-5 w-9` | `/broadcasts/automations` | 20 × 36 |
| Checkboxes `h-4 w-4` with no 44 px label | `/bots/[id]/settings` (Active, Share & embed) | 16 × 16 |
| "?" help tooltips `h-4 w-4` | `/bots/[id]/teach` (3) | 16 × 16 |
| Text buttons | Billing "Cancel plan" 16 tall; Dashboard "Set a goal" 16; Setup "Set up another bot anyway" 16; Settings "Manage in Subscriptions →" 16; Customer "Open in WhatsApp app" 17, "← Customers" 20 | |
| Small pills | Customer "Open full chat →" 28; Templates "Delete" 28; Campaigns "Resume" 28; Automations "Edit" 30; Bot settings template "Remove" 26 | |
| Breadcrumb links | "BROADCASTS" on all 3 broadcast pages | 15 |
| Page-header buttons | "New campaign" 36, "Add contact" 36, "Import CSV" 38, "Sync status" / "Create template" 38, "Save name" 40, "Send password reset email" 40, Products header buttons 40–42, Teach "Add answer" / "Dismiss" / "+ Add" 40, "Connect with WhatsApp" 40, Customer Edit 42 / Message 40, Help "Contact support" 36–38 | |
| Teach "Business type" select | `/bots/[id]/teach` | 36 |
| Chat list search, test chat textarea | `/bots/[id]/chats`, `/bots/[id]/test` | 41 |

**Fix spec.**
1. Add tokens in `web/app/globals.css` (shell group): `.btn` (min-height 44 px under 640 px,
   40 px from 640 px up), `.btn-primary` / `.btn-secondary` / `.btn-ghost` / `.btn-danger`
   on the existing `--brand`, `--bg-hover`, `--border`, `--danger` tokens, with hover, focus
   ring (`--brand`), disabled and loading states. Also `.hit-44`: an invisible `::before` that
   grows the hit area to 44 × 44 without changing the visual size (for toggles, "?" icons,
   inline text actions).
2. Owning groups swap the ad-hoc class strings for these classes on the controls above.
   Toggles keep the 20 × 36 look inside `.hit-44`. Checkboxes: wrap the checkbox and its text in
   a `<label>` that is at least 44 px tall.

### 1.5 Navigation drawer (P1)
`web/components/Sidebar.tsx` line 351: the drawer is `h-screen` (100vh). On iOS Safari 100vh is
taller than the visible area, so the bottom block (theme toggle, account, sign out) can end up
behind the browser toolbar. With the WhatsApp section expanded (7 sub-items), Subscriptions,
Settings and Help are below the fold at 780 px tall.
**Fix:** `h-dvh` (keep `h-screen` as a fallback), `padding-bottom: env(safe-area-inset-bottom)`
on the footer block, `padding-top: env(safe-area-inset-top)` on the top bar and drawer header.
On phones, the WhatsApp section starts collapsed unless the current route is inside it. The
app-shell bottom tab bar (§4) removes most drawer trips.

---

## 2. Per-screen findings

Routes are under `web/app/`. "Clean" = no overflow and no defect beyond the shared items in §1.

### Products mode (light and dark, 360/390/414)

| Route | File(s) | Defects | Fix |
|---|---|---|---|
| `/` Dashboard | `page.tsx` | P2: the "Pending orders" footnote truncates ("2 from WhatsApp to c…"). P1: §1.2 floating buttons cover the Brief card. Grid at the line in §1.1 is latent. | Let the stat footnote wrap to 2 lines (`line-clamp-2` instead of `truncate`). |
| `/setup` | `setup/page.tsx` | P1: "Set up another bot anyway" is a 16 px tap target. | `.btn-ghost` (44 px). |
| `/products` | `products/page.tsx` | P1: Add/Edit item modal (§1.3). P2: **a broken product image shows its alt text** ("Cotton kurta" spills out of the 64 px tile, line 281). The 4 header buttons wrap 2 × 2 at 40–42 px. | `onError` swaps to the existing "No photo" placeholder. Under 640 px, show "+ Add product" as the full-width primary, and put Import / Scan / Categories in a "More" menu (one 44 px button). |
| `/orders` | `orders/page.tsx` | Cards clean. P1: Order detail modal overlap (§1.3, lines 543–549). | Under 640 px, stack: name (wraps, `break-words`) → phone → full-width "Message on WhatsApp" (44 px). Title: "Order #ORD_8F" on one line, badges on a second row. |
| `/customers` | `customers/page.tsx` | P1: Import CSV 38 / Add contact 36 px. | §1.4. |
| `/customers/[phone]` | `customers/[phone]/page.tsx` | **P1: money truncated: "₹12,5…" in the Spent stat** at 360 and 390 (line 290, 3-up grid, `truncate`). Small links (§1.4). | Under 640 px: Spent takes the full row (`col-span-3`), Orders + Messages share the row below; no `truncate` on amounts, ever (rule: a money figure is never cut off). |
| `/bots/[id]` | `bots/[id]/page.tsx` | Clean. | — |
| `/bots/[id]/chats` | `bots/[id]/chats/page.tsx` | **P0: with the keyboard up, Meera + Setup pill cover the composer and Send** (450 px tall viewport). **P1:** the thread is a 70dvh card inside a scrolling page (two scroll areas; the page header and the "Replies send via WhatsApp…" note use 250 px); the header packs back, avatar, name, pause, refresh and full-screen into 328 px, so **the name truncates to "Priy…"** and the number to "+91 9…"; the composer textarea is 41 px, and its placeholder wraps ("Type a / message"). Failed-media copy and the long URL wrap correctly. | Under `lg`, an open thread renders full-screen (`fixed inset-0`, `100dvh`, the same layout as the existing full-screen mode at lines 840–850) with `data-float-hide`. Header: back 44 · avatar 36 · name (1 line, takes the free space) + number under it · pause 44 · "⋮" 44 (refresh, open full screen, customer profile). Composer pinned to the bottom with `env(safe-area-inset-bottom)`: attach 44 · textarea (min 44, grows to 5 lines, placeholder "Message") · send 44. Use `visualViewport` resize to keep the composer above the keyboard. The 24 h note moves under the header as one muted line when the window is closed. Back = `history.back()` so the hardware back button works. |
| `/bots/[id]/orders` (Leads) | `bots/[id]/orders/page.tsx` | P2: dates print with `toLocaleString()` (line 679) → "12/11/2026, 3:45:00 PM", month-first, with seconds. | Use the CRM's short IST format: "11 Dec, 3:45 pm" (the one Orders uses). |
| `/bots/[id]/teach` | `bots/[id]/teach/page.tsx` | **P1: an unanswered question is squeezed to one word per line** ("Gurgao / n or") because `flex-wrap` + `flex-1 min-w-0` (basis 0) never wraps the buttons (lines 266–277). "?" tooltips 16 px; select 36. | Question block `basis-full sm:basis-0 sm:flex-1`; buttons on their own row under 640 px (Add answer primary, Dismiss ghost, 44 px). Tooltips → `.hit-44`, or tap to open a sheet with the text. |
| `/bots/[id]/settings` | `bots/[id]/settings/page.tsx` | 4,367 px tall at 360. P1: 16 px checkboxes; Remove 26 px; Connect 40 px. The "Your WhatsApp link" input is 154–208 px with Copy + Test beside it. | §1.4. Under 640 px the link field takes the full row; Copy and Test go below, side by side, 44 px. Add a sticky "Publish changes" bar at the bottom when there is a draft (with `useFloatDock`), so the owner does not scroll 4,000 px to publish. |
| `/bots/[id]/test` | `bots/[id]/test/page.tsx` | P1: same two-scroll layout as chats; floating buttons beside the composer. | Same full-screen treatment as the chat thread under `lg`. |
| `/broadcasts/campaigns` | `broadcasts/campaigns/page.tsx` | P2: the 3-tab switch wraps "Order / updates" to 2 lines; **the Meta fee note (6 lines) comes before the page title and pushes "New campaign" below the fold**. P1: Resume 28, New campaign 36; New campaign modal footer (§1.3). | Tabs: one line each (labels "Campaigns · Templates · Order updates" at 13 px, or let the tabs scroll sideways with a fade). Fee note under 640 px: one line "Meta charges template messages to your account. Details" that opens the full text in a sheet; title and primary action come first. |
| `/broadcasts/templates` | `broadcasts/templates/page.tsx` | **P1: a long template name runs under the "Delete" button** (line 192, mono, no break). Buttons 28/38. | `break-all` on the template name; under 640 px, Delete goes into a "⋮" menu (44 px). |
| `/broadcasts/automations` | `broadcasts/automations/page.tsx` | P1: toggles 20 × 36, Edit 30. P2: the timeline rail takes 70 px of 360, so the message preview truncates after ~25 characters. | Hide the rail under 640 px (the icon goes inline beside the title); preview `line-clamp-2`; toggle in `.hit-44`. |
| `/billing` | `billing/page.tsx`, `components/billing/*` | No overflow; the daily usage chart fits at 360. P1: "Cancel plan" is 16 px tall. P2: **5,900 px tall at 360**: six full plan cards, each with a 5–6 line "What you get" list. | Under 640 px: "What you get" collapses (first 3 lines + "See all"); Coming-soon products become one compact list card ("Coming soon: Website, Reviews, Instagram, Marketing") instead of four tall cards. |
| `/settings` | `settings/page.tsx` | P1: buttons 40 px; "Manage in Subscriptions →" 16 px. P2: product taglines truncate on one line. | §1.4; taglines `line-clamp-2`. |
| `/help`, `/help/[slug]` | `help/page.tsx`, `help/[slug]/page.tsx` | P2: topic descriptions truncate on one line; "Contact support" 36–38; breadcrumb 16. Grids in §1.1. | `line-clamp-2`; §1.4. |
| `/connector`, `/instagram`, `/marketing`, `/website`, `/reviews` | locked / not sold | Clean (Reviews: two full-width 40–42 px buttons). | §1.4 only. |
| `/login`, `/signup` | `login/page.tsx`, `signup/page.tsx` | Clean (labels are not tap targets). Signup grids in §1.1 (latent). | — |
| 404 | `not-found.tsx` | Clean. | — |

### Pet mode (light, 360/390/414)

| Route | File(s) | Defects | Fix |
|---|---|---|---|
| `/pet` Today | `pet/page.tsx` | **P0: the page is 430 px wide at every phone width** (§1.1). The receipt-problem card and Recent bills are cut off on the right. | §1.1 (lines 41, 122). |
| `/pet/bill` | `pet/bill/page.tsx`, `components/pets/bill/*` | Clean: sticky send bar with safe area, typing does not move it. P2: the "Customer's WhatsApp number" label is not tappable (14 px; the field is). | — |
| `/pet/customers` | `pet/customers/page.tsx`, `components/pets/customers/CustomerList.tsx` | P2: the reminder filter is a row of pills that scrolls sideways with no hint ("Not asked" cut off at 360). Pet chip truncates to "Bruno …". | Under 640 px make the filter one 44 px dropdown ("Reminders: All ▾") like the Orders filter bar, or keep the pills with a right-edge fade. The pet chip shows the first name, up to 12 characters. |
| `/pet/customers/[id]` | `components/pets/customers/CustomerDetail.tsx`, `PetsSection.tsx` | **P0: the "More for {pet}" button is off-screen at 360** (§1.1). | §1.1. |
| `/pet/reminders` | `pet/reminders/page.tsx` | Clean (latent grid §1.1). | — |
| `/bots/[id]` and tabs (Conversations, Leads, Overview, Teach, WhatsApp settings, Test chat) | `components/pets/PetBotTabs.tsx` + the bot pages | P2: the tab bar scrolls sideways (688 px of content in 360) with no hint ("Teach y" cut off). P2: on WhatsApp settings and Test chat the page title is "Your Bot", on the other tabs it is the shop name. P2: Overview shows "WhatsApp settings" twice (button + card). Chat, test and teach defects as in products mode. | Fade the right edge of the tab bar and scroll the active tab into view. One title everywhere (the shop name). Remove the duplicate button. |
| `/products`, `/orders`, `/billing`, `/settings`, `/setup` (pet look) | shared pages | Same as products mode. The Settings receipts card (`PetSettingsCard.tsx`) is clean. | — |
| Top bar | `components/Chrome.tsx` | P2: "SmartSe…" truncates at 360 (Meera + New bill take the room). | Wordmark only from 390 px (§1.2). |

### Shared shell

| Piece | Result |
|---|---|
| Top bar `Chrome.tsx` | Sticky, 53–61 px, 44 px hamburger. P1: no `safe-area-inset-top` (it sits under the notch in a standalone or app webview). |
| Drawer `Sidebar.tsx` | Opens, backdrop closes it, 44 px rows. P1: `h-screen` and reachability (§1.5). In pet mode, opening it over `/pet` shows the 430 px page under the backdrop (fixed by §1.1). |
| Meera panel `MeeraAssistant.tsx` | Docks at the bottom (`inset-x-2`, `max-h-80dvh`), 16 px input, suggestions 44 px. OK. P2: under 640 px make it a full-height sheet (it is 357 px tall over the page, and the page behind still scrolls). |
| Modals `Modal.tsx` | §1.3. |
| Toasts | Not triggered in this run (Not verified). |
| Tables | None on owner screens. `components/import/ImportPreviewTable.tsx` is `min-w-[860px]` inside a scroller (intended; not opened). |
| Charts | Billing daily bars fit at 360; no others on owner screens. |

---

## 3. Fix list for 3 engineers (file groups do not overlap)

Order inside each group = priority. **FE-1 merges its §1.2/§1.3/§1.4 tokens first**; FE-2 and
FE-3 can start on everything that does not need them (all P0s, overlap and wrapping fixes) on
day one, and adopt `ModalSheet`, `.btn` and `data-float-hide` once FE-1 lands.

### FE-1 — shell and shared parts
Owns: `web/components/Chrome.tsx`, `web/components/Sidebar.tsx`, `web/components/SidebarContext.tsx`,
`web/components/MeeraAssistant.tsx`, `web/components/onboarding/SetupGuide.tsx`,
`web/components/onboarding/VideoModal.tsx`, `web/lib/floating.ts`, `web/components/Modal.tsx`,
new `web/components/ModalSheet.tsx`, `web/app/globals.css`, `web/app/layout.tsx`, new
`web/app/manifest.ts`, `web/components/pets/ui.tsx` (re-export only).
1. P0 support: `data-float-hide` hides floating UI under `lg` (§1.2.4).
2. P1: Meera + Setup guide move into the top bar under `lg` (§1.2), drop `<main>` bottom padding.
3. P1: `ModalSheet` (§1.3) + `Modal` keeps working for old callers.
4. P1: `.btn*` and `.hit-44` tokens (§1.4), light and dark.
5. P1: drawer `h-dvh` + safe areas on the top bar and drawer (§1.5); WhatsApp section collapsed on phones.
6. App-shell basics in §4 (viewport export, theme colour, manifest).

### FE-2 — WhatsApp, broadcasts, catalogue and orders
Owns: `web/app/bots/**`, `web/app/broadcasts/**`, `web/components/broadcasts/**`,
`web/components/pets/PetBotTabs.tsx`, `web/app/products/page.tsx`, `web/components/products/**`,
`web/components/import/**`, `web/components/scan/**`, `web/app/orders/page.tsx`,
`web/components/orders/**`, `web/app/customers/**`, `web/components/contacts/**`,
`web/components/ResubscribeButton.tsx`.
1. P0: chat thread full-screen under `lg` with `data-float-hide` + keyboard-safe composer (§2 chats). Same for test chat.
2. P1: Teach question row (lines 266–277).
3. P1: Customer profile Spent stat (line 290) + the grid in §1.1.
4. P1: Order detail customer row (lines 543–549) and title.
5. P1: Template name `break-all` + Delete into a menu.
6. P1: adopt `ModalSheet` in products (2), orders, campaigns, templates, bot settings, SendReview, OrderTemplate, ConvertOrder, Contact, Import, Scan modals.
7. P1: tap targets on these pages (§1.4 table); automations toggles; bot-settings checkboxes; sticky Publish bar.
8. P2: broadcasts tabs + Meta fee note order; automations rail; Leads date format; product image `onError`; products header "More" menu; pet bot tabs fade + one title + duplicate button; `ScanReviewPane.tsx` grid (§1.1).

### FE-3 — pet screens, dashboard, billing, settings, help, sign-up
Owns: `web/app/pet/**`, `web/components/pets/**` except `ui.tsx` and `PetBotTabs.tsx`,
`web/app/page.tsx`, `web/components/DailyBrief.tsx`, `web/app/billing/page.tsx`,
`web/components/billing/**`, `web/app/settings/page.tsx`, `web/app/help/**`, `web/app/signup/page.tsx`,
`web/app/setup/page.tsx`, `web/app/reviews/**`, `web/components/AgentEditor.tsx`.
1. P0: `/pet` Today grids (lines 41, 122).
2. P0: `PetsSection.tsx` grids (139, 158) + h3 `min-w-0`.
3. P1: the other §1.1 grids in these files (CustomerDetail, TrialRequestForm, StatusPill, PetSettingsCard, reminders, dashboard, help ×3, signup ×2, reviews, AgentEditor).
4. P1: tap targets here (Billing "Cancel plan", Dashboard "Set a goal", Setup link, Settings buttons and link, Help buttons).
5. P2: pet customers filter → dropdown under 640 px; pet chip length; dashboard footnote wrap; billing "What you get" collapse + compact Coming-soon list; help/settings `line-clamp-2`.

**Acceptance for every group (rerun the harness):** at 360, 390 and 414, both themes where
the page has them: `scrollWidth == clientWidth`; 0 elements past the right edge; 0 controls under
44 px except inline links inside running text; 0 inputs under 16 px; no money figure cut off;
with the viewport cut to 450 px tall and the composer focused, Send is visible and not covered.

---

## 4. Mobile-app readiness (what the CRM needs for an app shell)

Today: Next's default `<meta name="viewport" content="width=device-width, initial-scale=1">`,
an `apple-icon.png` and `icon.png` in `web/app/`. **There is no web manifest, no theme colour, no
`viewport-fit=cover`, no safe-area padding outside the counter bill and pet sheets, no
offline or connection-lost state, and no service worker.** There are no touch gestures (no
swipe, no pull-to-refresh).

1. **Viewport and safe areas.** `export const viewport` in `web/app/layout.tsx`:
   `width=device-width, initial-scale=1, viewport-fit=cover`, `themeColor` by scheme (the
   `--bg-sidebar` value for the top bar; light and dark). Then `env(safe-area-inset-*)` on the
   top bar, the drawer, every bottom-pinned bar (chat composer, sheets, Publish bar) and the
   bottom tab bar. Replace `h-screen` / `100vh` with `dvh` (15 uses on owner screens).
2. **Manifest** (`web/app/manifest.ts`): name "SmartSeller", short_name "SmartSeller" (pets:
   a second manifest served on the pets host, "SmartSeller Pets"), `display: standalone`,
   `start_url: "/"` (pet mode redirects to `/pet` already), background and theme colours from
   the tokens, 192/512 and maskable icons from `img&doc/` brand assets. This also makes
   "Add to Home screen" a stop-gap app before the store build.
3. **Bottom tab bar under `lg`** (the biggest app-feel win). Products: Home · Chats (badge =
   needs reply) · Orders · Customers · More (opens the drawer). Pets: Today · New bill (centre,
   primary) · Customers · Chats · More. 56 px plus the safe area, labels always visible, active
   = `--brand`. The data lives in `web/lib/nav.ts` as a new `MOBILE_TABS` list next to
   `STANDARD` / `PET_SHOP`, so the menu stays one source.
4. **Touch.** Pull-to-refresh on the lists that poll (chats list, Leads, Orders, pet Today);
   swipe from the left edge opens the drawer; in a thread, swipe right = back. Native momentum
   scroll only; no custom scroll libraries. Press states (`active:` scale or background) on
   cards, because hover does not exist on a phone.
5. **Offline and slow network.** A thin banner under the top bar "You're offline. Changes will
   not save until you're back online." (`navigator.onLine` + `online`/`offline` events), and
   disabled Send / Save while offline. The chat composer keeps the typed text if a send fails
   ("Not sent · Tap to retry", the same style failed media already uses). Skeletons exist on
   most lists; check each list has one, with the next step in its empty state.
6. **Keyboard.** Every bottom-pinned input uses `visualViewport` so the keyboard never covers
   it; `enterkeyhint="send"` on composers; `inputmode="tel"` on phone fields (the counter bill
   already has it), `inputmode="decimal"` on prices.
7. **Deep links and back button.** `?wa=` chat links already exist; every sheet and full-screen
   view pushes history, so Android back closes it instead of leaving the app.
8. **Notifications (app phase).** "Customer needs a reply" and "Hot lead" are the two pushes
   worth having; they need a server-side trigger that does not exist yet. Out of scope here,
   listed so the app plan includes it.

## 5. Kept out, and why
- **Admin panel (`/admin/*`)** was not audited: the ticket asks for owner screens, and admin is
  a desktop operator tool opened in its own tab. If operators need it on a phone, that is a
  separate ticket (the users page and the Pet shop card are the two that matter).
- **Website editor / preview / new** (full-screen builder, not sold in Phase 1) and the public
  storefront: not part of the owner app's first release.
- No new visual language: every fix uses tokens that already exist in `globals.css`.
