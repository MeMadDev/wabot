# Admin panel UX audit: can one operator run 100 businesses?

Owner: product-designer · Ticket `9d3e3514` (dev `demo-data-mobile-qa`) · Written 2026-12-11.
Status: **audit + spec, nothing built.** Builders take the groups in §5; founder questions are in §6.

How this was checked: code read (`web/app/admin/**`, `web/components/admin/**`,
`web/components/AdminShell.tsx`, `internal/httpapi/platform_admin.go`, `admin.go`, `auth.go`),
and the screens rendered in headless Chromium against **mocked** `/api/admin/*` answers
(7 users, 6 workspaces: a live garments shop at its message limit, a pet shop on a trial ending
in 2 days, a pet trial request, an ended pet trial, a paused bot, a signup that never logged in,
a 50-character email, a 46-character business name). Widths 1440 and 390, light; 1440 dark for
Overview, Users and one user page. The orchestrator's read-only walk of the **live** panel
(2026-12-11) is merged in as findings marked *(live)*, each checked against the code.

Severity: **S1** blocks the operator or risks a wrong action on a live customer ·
**S2** misleads or slows the operator · **S3** polish.

---

## 1. Current-state map

| Route | File | What the operator gets today | Verdict |
|---|---|---|---|
| `/admin` Overview | `web/app/admin/page.tsx` | 4 stat cards (users, workspaces, "WA active", "Conversations"), 3 link cards, a bots table (name, status, phone id, "Open →") | Snapshot only, nothing to act on; one wrong number |
| `/admin/users` | `web/app/admin/users/page.tsx` | Table / cards: email + pet chip, legacy plan, WhatsApp connection, bots, signed up, last seen. Filters: plan, WhatsApp, pet; email search | The real entry point; status columns mislead |
| `/admin/users/[userId]` | `web/app/admin/users/[userId]/page.tsx` | One long page: info grid, channel cards, Products & access (Grant/Revoke ×6), Pet shop card, receipts readiness + 7-day stats, message usage + top-up, payments, legacy plan + notes, bots, danger zone | Has almost every control; too long, state scattered, unconfirmed grants |
| ↳ Pet shop card | `web/components/admin/PetShopAdminCard.tsx`, `TrialRequestBox.tsx`, `PetPilotHealth.tsx`, `petAdminUi.tsx` | Pet mode on/off (confirmed), trial start/extend/end/decline, setup-only / make active / revoke (revoke confirmed) | Best-built part of the panel; the confirm pattern to copy |
| ↳ Message usage | `web/components/admin/WhatsAppUsageCard.tsx` | Used of limit, bar, "Limit reached" line, +1,000 / +5,000 / +10,000 / custom | One tap adds, no confirm, no way back |
| `/admin/workspaces` | `web/app/admin/workspaces/page.tsx` | One card per workspace: email, name, legacy plan, 4 channel pills, bot chips linking to `/bots/{id}` | Duplicates Users; shows legacy plan, not access or mode |
| `/admin/bots` | `web/app/admin/bots/page.tsx` | Every bot; search name / owner / phone id; clean up orphans | No mode column; "Open →" is a dead end (F1) |
| `/admin/pricing` | `web/app/admin/pricing/page.tsx` | Price book edit | Fine; one data warning (F17) |
| `/admin/logs` | `web/app/admin/logs/page.tsx` | Requests / outbound / AI tabs, ask-the-logs | Platform-wide; can't answer "which business is failing?" |
| `/admin/tasks`, `/admin/dev-flow`, `/admin/agents`, `/admin/reviews` | own pages | Internal boards and settings | Out of scope except F18 |
| Shell | `web/components/AdminShell.tsx` | Sidebar (10 items), trial-request count on Users; 390 px: horizontally scrolling tab strip | No search, no "needs you" entry |

### Against the five operator questions

| Question | Today | Gap |
|---|---|---|
| (a) Find a business by name / email / phone | Email only, on Users and Workspaces. Rendered: searching "Sahil" (the business name) and "98765" (a number) both return **"No users match your filters."** | Name and phone search missing; no search from other pages |
| (b) State at a glance | List shows legacy plan + "number connected". Mode, access (WhatsApp live / Pets trial), live number, usage vs limit, trial end, problems are only on the detail page, spread over 6 cards | Needs status chips in the list and a summary header |
| (c) Every go-live action | Grant/revoke product ✓, mode switch ✓, pet trial ✓, top-up ✓, reset ✓. **Pause a bot ✗** (no admin control; the "Open →" links 404) | Pause/resume bot needs a backend endpoint |
| (d) What needs attention today | Only a count of open trial requests on "Users". A bot that stopped replying at its limit is visible only inside that user's page; the list says "Active" | No attention queue anywhere |
| (e) Undo mistakes | Mode switch (confirmed, reversible) ✓; trial end → restart ✓; reset (type-to-confirm) ✓. Product grant/revoke: no confirm, revoke deletes the row; top-up: no confirm, no reversal; no record of who did what | No audit trail; two unconfirmed one-tap actions on live customers |

---

## 2. Findings

### S1
- **F1. Every "Open →" bot link from admin is a dead end.** `/admin` (bots table), `/admin/bots`,
  `/admin/workspaces` (bot chips) and the user page link to `/bots/{id}`. That page calls
  `GET /api/bots/{id}`, which is scoped to the **admin's own** workspace
  (`internal/httpapi/admin.go:1116` `getBot` → `workspaceFromCtx`), so a customer's bot answers
  404 and the operator sees "We couldn't find this bot". (Code reading; my mock could not prove
  the 404 path, so this is NOT RENDERED.) The operator cannot see or pause a customer's bot.
- **F2. No way to pause a customer's bot.** There is no admin route to set `disabled`. The only
  levers that stop replies are Revoke WhatsApp (changes what they paid for) or Reset workspace
  (destroys data). Needs **B3**.
- **F3. Grant / Revoke in "Products & access" fire on one tap.** No confirm and no result line
  (`users/[userId]/page.tsx:411-426`). Grant WhatsApp AI turns real sends on with no end date.
  Revoke sends `state: ""`, which **deletes** the entitlement, so a paying customer's row can
  vanish in one mis-tap 8 px from Grant (the buttons are 28 px tall). The Pet shop card already
  does this properly (`ConfirmRow`, success line); the generic list does not.
- **F4. Free message top-up is one tap and can't be taken back.** "+10,000" adds at once
  (`WhatsAppUsageCard.tsx:72-80`). No confirm, no subtract endpoint, no audit row beyond quota.
- **F5. Nothing tells the operator what needs them today.** Rendered: Sahil Garments (mock) is at
  10,000 of 10,000 and "the bot has stopped replying". The Users list shows it as WhatsApp
  "Active", and the Overview doesn't mention it. A pet trial ending in 2 days is only a small chip.
- **F6. No audit trail.** No admin action except billing is recorded (`docs/kb/features/admin-panel.md`
  "Known gaps"). With one operator and no record, "did I revoke them or did it lapse?" has no answer.

### S2
- **F7. Search is email-only** (`users/page.tsx:137`, `workspaces/page.tsx` filter).
  Owners are known by shop name and WhatsApp number, not login email.
- **F8. List columns show the wrong truth.**
  - "Plan" is the legacy `workspaces.plan` field. An admin-granted live WhatsApp shop and a shop
    on a Pets trial both read **"No paid plan"**. The "Paid plans" stat counts the same legacy field.
  - "WhatsApp: Active" means *number connected and bot enabled*, not *live*. Rendered: Furry
    Friends (Pets trial ended, so the bot is silent) shows **Active** on Users and Workspaces.
  - The business name is not on the Users list at all (rendered at 1440 and 390).
  - *(live)* `/admin/workspaces` shows only the legacy plan ("Free Trial") per workspace, not
    the access (WhatsApp AI live, Pets trial) and not the mode. "Paw Shop" runs in Pets mode
    and nothing on that page says so. Confirmed in code: the card reads `ws.plan`; `vertical` is
    in the payload but never drawn.
- **F9. The Overview "Conversations" number is the admin's own workspace, not the platform.**
  *(live: shows 0 while prod has 487 messages across 27 conversations.)* Source:
  `web/app/admin/page.tsx:108` reads `stats?.conversations` from `api.dashboardStats()` →
  `GET /api/stats` → `dashboardStats` (`internal/httpapi/admin.go:423`), which is registered
  inside `requireWorkspace` and scopes to the caller's workspace and mode. Remove it, or feed it
  from a platform-wide count in **B2**.
- **F10. No mode (Products / Pets) on the bot lists.** *(live)* The Overview bots table and
  `/admin/bots` have no mode column; only the user page shows the mode badge
  (`botModeLabel` exists in `web/lib/botMode.ts`; reuse it).
- **F11. The user page is too long, and its state is scattered.** Rendered height: 2,840–3,610 px
  at 1440 and 3,690–4,630 px at 390. *(live, same)* Trial end sits in card 4, usage in card 5,
  live numbers in card 9. The header badge says **"Free Trial"** (legacy field), while the
  Pet shop card says "Free trial · ends 13 Dec". These are two different things with the same
  words, and the list calls the same legacy value "No paid plan". The business name is a small
  mono label at the right edge of the channels card.
- **F12. "Plan & access (legacy)" contradicts "Products & access".** *(live)* The legacy card
  shows "Free Trial" while Products shows "WhatsApp AI · Active (live)". It is also a chip-button
  group (against the UI bar), and it holds **Admin notes**, the one useful field in it.
- **F13. The channel cards on the user page show stale states.** Instagram "Available" and
  Marketing "Premium" (`users/[userId]/page.tsx:338-349`, hard-coded). Phase 1 says both are
  "Coming soon", and `/admin/workspaces` already says "Coming soon" for Instagram.
- **F14. The Pet shop card shows in full on non-pet businesses.** Rendered: Sahil Garments gets
  about 400 px of pet-trial buttons. The start-trial confirm limits the risk, but it is noise on
  95 of 100 accounts.
- **F15. Errors look like empty data.** Every list fetch is `.catch(() => [])`
  (`users/[userId]/page.tsx:163-164`, `users/page.tsx:117-118`, `page.tsx:53-56`). When the API
  is down, the user page says **"User not found. They may not have signed up yet."**

### S3
- **F16. Layout and tap targets.** At 1440 on the user page, the 50-character email runs into the
  "Signed up" value (`InfoRow` has no `min-w-0` / `break-all`). Each user page has 33–34
  interactive elements under 44 px (ActionButton `py-1.5`, Grant/Revoke, the +messages chips).
  The Users table's "Manage →" wraps to two lines at 1440. Pilot health prints the raw code
  `not_on_whatsapp` under "Why receipts failed" (`PetPilotHealth.tsx`).
- **F17. Pricing warning.** *(live)* Digital Marketing shows "⚠ costs more than paying monthly".
  The code is right (`pricing/page.tsx:228-229`: a term total above monthly × months). The
  price-book data is the problem: the founder must correct the numbers (§6 D8). The emoji and the
  bare sentence should become a `StatusBadge tone="warn"` with "Longer term costs more than monthly. Check the price."
- **F18. Task board is stale.** *(live)* 41 tasks, 0 done; Meta Tech Provider / Embedded Signup
  still "Backlog" though approved 2026-07-15. A data clean-up, not a UI fix (§6 D9). Until then
  the operator cannot trust the board.
- **F19. Hex colours.** `PLAN_COLORS`, `WA_STATUS`, `STATE_BADGE` and `ChannelPill` use raw
  rgba/hex instead of `StatusBadge` tones. They read fine in dark (rendered), but they break the
  token rule (R5) and drift from the CRM's pills.

What I tried that held up: dark theme on Overview, Users and the user page (readable, no
contrast failure seen); no horizontal scroll on any admin route at 390 or 1440; the Pet shop
card's confirm and result pattern; the type-to-confirm reset; the trial-request box at 390.

---

## 3. The spec

### 3.1 Shared building blocks (used by every screen below)

**Access summary**: one derived status per workspace, one source: new `web/lib/adminStatus.ts`.
Inputs: entitlements (with period and ends_at), vertical, bots, usage. Output: `{ label, tone }`
drawn with `StatusBadge`. Order of precedence:

| Condition | Chip (tone) |
|---|---|
| Pets trial running | `Pets trial · ends 13 Dec` (info); ≤ 5 days → warn, with `(2 days left)` |
| Pets active, no end | `Pets · active` (success) |
| Pets trial ended / revoked | `Pets · trial ended` / `Pets · paused` (muted) |
| WhatsApp live, paid | `WhatsApp live · paid` (success) |
| WhatsApp live, admin grant | `WhatsApp live · free (admin)` (success) |
| WhatsApp past due | `Renewal due` (warn) |
| Nothing live | `Not live · test only` (muted) |

A second chip, **only when there is a problem** (danger or warn): `Limit reached`, `90% of messages used`,
`Number connected, not live` (the bot answers nobody), `Bot paused`. Never more than two chips
per row; the rest go in the detail page.

**Mode chip**: `Products` (muted) / `Pets` (info), from `workspaces.vertical`; reuse `botModeLabel`.

**Confirm pattern (every admin action a customer feels)**: reuse `ConfirmRow` + `ActionButton`
from `web/components/admin/petAdminUi.tsx`; do not add a modal system. Rules:
1. Tap the action → an inline confirm row under it states what the **owner** will notice, then
   `Cancel` and a confirm button that repeats the verb.
2. Tone `brand` when it is reversible and nothing is lost; `danger` when it stops replies,
   removes access or can't be undone.
3. After it runs, a `role="status"` line on the same card says what changed and how to reverse
   it. On failure: the server's reason in plain words, and nothing changed.
4. `ActionButton` grows to `min-h-11` (44 px) below `sm`, and stays 32 px at `sm`+ for density.

**Search matcher**: new `web/lib/adminSearch.ts`. `matchBusiness(q, {email, workspaceName,
botNames, numbers[], requestShop, requestPhone})`. Text is lower-cased and contains-matched.
Digits: strip non-digits, strip a leading `91` when the query has 10+ digits, then contains-match
against each number's last 10 digits. Search runs from 1 character (client-side; 100 rows is cheap).

### 3.2 Admin home: "Today" (replaces the Overview), `/admin`

Purpose: answer "what needs me today?" in one screen, with the action one tap away.

**1440**: header `Today` + date in IST + a sub-line `{n} businesses · {live} live · {trial} on a free trial`.
Two columns, 8/4.
- Left: **Needs you**, a list of rows grouped by urgency (`Now` = danger, `Soon` = warn, `FYI`
  = muted, each group header with a count). Row = business name (bold, 1 line, truncate with
  `title`), reason chip, one detail line, a time ("2 h ago"), then one primary action on the right
  and the whole row linking to the user page. Max 50 rows, then "Show all {n}".
- Right: **Health** card: AI replies (from `/api/admin/ai-health`: "Working" success / "Failing
  since 14:20" danger); "WhatsApp sends failed (24 h)" and "API errors (24 h)" from
  `/api/admin/logs/stats`, each linking to `/admin/logs` on the matching tab. Below it a
  **Platform** card: live businesses, on a trial, waiting on us, signed up this week (all
  computed from loaded data; no "Conversations" card until B2 gives a platform count, F9).
- The bots table moves off the home page (it lives on `/admin/bots`).

**390**: one column. If Health is red, it goes first as a full-width danger card; otherwise it
goes after the list. Rows stack: name + chip on line 1, detail on line 2, the action
as a full-width 44 px button.

**Rows (exact copy). "Do now" rows come from endpoints that exist today; "B2" rows need the attention endpoint:**

| Kind | Group | Row text | Action | Source |
|---|---|---|---|---|
| Trial request open | Now | `{shop}, {city} asked for a free trial` · `“{note}”` (1 line) | `Start 15-day trial` (confirm: mode switch text from `MODE_ON_CONFIRM`) · row → user page | `GET /api/admin/trial-requests` (do now) |
| Pets trial ends ≤ 5 days | Soon | `Free trial ends {date} ({n} days left)` | `Extend…` → user page `#pet-shop` | users list `pet_trial_ends_at` (do now) |
| Pets trial ended ≤ 7 days ago | FYI | `Free trial ended {date}. Pet tools and WhatsApp replies are off.` | `Open` | users list (do now) |
| Pet signup, no tools, no request | FYI | `Signed up from the pets page {n} days ago. Pet tools aren't on.` | `Open` | users list (do now) |
| Signed up, never logged in, > 2 days | FYI | `Signed up {n} days ago and hasn't logged in` | `Open` | users list (do now) |
| Number connected, bot paused | FYI | `{bot} is paused. Customers on {number} get no replies.` | `Open` | bots + workspaces (do now) |
| Message limit reached | Now | `Message limit reached. The bot stopped replying.` | `Add 1,000 messages` (confirm) | **B2** |
| ≥ 90 % of messages used | Soon | `{used} of {limit} messages used this month` | `Open` | **B2** |
| Number connected, not live | Now | `{number} is connected but WhatsApp isn't live, so customers get no replies.` | `Open` | **B2** |
| WhatsApp sends failing | Now | `{n} WhatsApp messages failed in the last 24 hours` + top reason | `Open` | **B2** |
| Renewal due | Soon | `Renewal due since {date}` | `Open` | **B2** |
| Customer questions waiting | FYI | `{n} customer questions the bot couldn't answer` | `Open` | **B2** |

States: loading = 4 skeleton rows + a skeleton Health card. Empty = `Nothing needs you right now.`
/ `New trial requests, trials ending and bots that stop replying show up here.` Error (any
source fails) = an inline card per source, e.g. `Couldn't load trial requests.` + `Try again`.
The rest of the page still renders.

### 3.3 Users list, `/admin/users` (becomes "Businesses")

- Title `Businesses`; sub-line `{n} businesses`. The nav item renames to "Businesses" (sidebar
  description "Find, check and manage a shop").
- Summary tiles become **filters that tell the truth**: `Live` · `On a free trial` ·
  `Needs attention` (B2 count; until then hidden) · `Trial requests`. Each is a button with
  `aria-pressed` (the pattern exists in `Stat`).
- Filter bar (dropdowns only): search `Search business, email or phone` (w-80 at 1440, full
  width at 390), **Status** (All · Live · On a free trial · Not live · Trial ended),
  **Mode** (All modes · Products · Pets), **Sort** (Newest · Recently active · Business A–Z).
  Remove the legacy plan filter (see D1). Keep the pet filter's "Requested a free trial" as a
  Status option.
- **1440 table** columns: **Business** (name bold, 1 line, truncate with `title`; email under it,
  muted 12 px, `break-all`; mode chip) · **Access** (the access chip + optional problem chip,
  §3.1) · **WhatsApp number** (`+91 98123 45678` or `No number`) · **Messages** (B1: `3,120 /
  11,000` + 4 px bar; danger at 100 %) · **Last active** (B1 last inbound/sign-in; until then,
  last sign-in) · a chevron. The whole row is the link (`<Link>` in the first cell, row
  `cursor-pointer`, `hover:bg-hover`, `focus-visible` ring on the link). Drop the "Bots" and
  "Signed up" columns (signed up moves to the detail header).
- **390 cards**: name (1 line) + chevron; email (muted, `break-all`); chips: access, problem, mode;
  a last line: number · `Seen 2h ago`. The card is one 44 px+ link.
- Business name fallback when the workspace name is empty: `Unnamed shop`, muted and italic,
  with the email as the main line.
- Empty: `No businesses match. Clear filters` (button). No data: `No businesses yet. They appear here after they sign up.`
  Error: `Couldn't load businesses.` + `Try again`, never "No users yet".

### 3.4 Business page, `/admin/users/[userId]`

**Summary header (always first, sticky at 1440 under the page top; not sticky at 390)**:
- Line 1: business name (h1, 20 px/700; fallback `Unnamed shop`); mode chip; access chip; problem chip.
- Line 2 (muted 13 px): email (`break-all`) · live number(s) `+91 98123 45678` · `Joined 1 Nov 2026` · `Last active 2h ago`.
- Line 3, a strip of 3 facts (grid 3 cols at 1440, 1 col at 390): **WhatsApp** (`Live · free
  (admin)` / `Not live`), **Messages this month** (`3,120 of 11,000` + bar), **Trial**
  (`Ends 13 Dec · 2 days left` / `—`).
- The legacy "Free Trial" header badge is removed. The `ID: u1` line moves into a `Copy ID`
  icon button with a tooltip.

**Needs attention for this shop**: the §3.2 rows filtered to this workspace, shown only when
there is at least one; each row keeps its action.

**Sections, then tabs.** At 1440 a tab bar under the header: `Overview` · `Access` · `WhatsApp` ·
`Pet shop` (only when pet-related, see below) · `Payments` · `Notes & history`. At 390 the same
tabs as a horizontally scrolling segmented bar, 44 px tall. The tab is kept in the URL hash
(`#access`) so Today rows can deep-link. Contents:
- **Overview**: the attention rows, the bots list (below), and the 7-day pilot numbers for a pet shop.
- **Access**: Products & access, reordered. **WhatsApp AI** first and full-width. The four
  not-sold products and All-Access go under a disclosure `Other products (not sold yet)`,
  collapsed by default. Each row: name, state chip (period + end date when there is one: `Active ·
  free (admin) · no end date`, `Active · paid · renews 3 Jan`), then **one** primary button:
  `Turn on free` when off, `Turn off` when on, never both side by side. Both go through
  the confirm pattern:
  - Turn on WhatsApp AI: `Turn on WhatsApp AI for {shop}, free, with no end date? Real customer messages start replying from {number or "their number once connected"}. Meta bills the shop for its own conversations.` → `Turn on free`.
  - Turn off WhatsApp AI (danger): `Turn off WhatsApp AI for {shop}? The bot stops replying to customers on {number} straight away. Their chats, products and settings are kept.` → `Turn off`. If the row is **paid** (B1 period ≠ admin), the button is disabled with the hint `Paid plan. The owner cancels it on Billing.` until founder decision D3.
  - Success: `WhatsApp AI is on for {shop}. Turn it off here at any time.` / `WhatsApp AI is off. Their data is kept.`
- **WhatsApp**: the usage card (top-up confirm: `Add {n} free messages to {shop} for {Month}? This can't be taken back.` → `Add {n} messages`; the custom field gets a label `Custom amount` and min 1, max 50,000, whole numbers, validated before the confirm), then the bots list.
- **Bots list** (in Overview and WhatsApp): name, mode chip, `live on +91…` or `No number`,
  state chip (`Replying` success / `Paused` muted / `Number connected, not live` danger). The
  "Open →" link is removed (F1). After **B3**: `Pause replies` (danger confirm: `Pause {bot}?
  Customers on {number} get no replies until you resume. Nothing is deleted.`) /
  `Resume replies` (brand, no confirm needed beyond the button).
- **Pet shop**: the existing `PetShopAdminCard` unchanged. The tab shows only when the workspace is in
  Pets mode, has a `pet_shop` row, an open request, or `signup_vertical = pet_shop`. Otherwise
  the Access tab ends with one row: `Pet shop: not set up` + `Set up as a pet shop…`, which
  reveals the card (F14).
- **Payments**: unchanged ledger.
- **Notes & history**: Admin notes moved out of the legacy card into its own textarea + `Save
  notes` (still `PUT /api/admin/users/{uid}/plan`, sending the current plan unchanged). Then
  **History** (B4) newest first: `11 Dec, 14:02 · You turned on WhatsApp AI (free)`; while B4
  is not built: `History of admin changes isn't recorded yet.` Then the legacy plan field
  inside a closed disclosure `Old plan field (not used for go-live)` as a `<select>`, not chips
  (see D1). Then the Danger zone, unchanged (type-to-confirm is right).
- Channel cards (F13) are deleted; the summary header replaces them.
- Errors: if the users/workspaces read fails, show `Couldn't load this business.` + `Try again`.
  "User not found" appears only on a successful read with no match.

### 3.5 Workspaces and Bots pages

- `/admin/workspaces`: until founder decision D2 (merge into Businesses), show the mode chip and the
  access chip in place of the legacy plan, use the §3.1 search, and change the bot chips to link to
  `/admin/users/{owner_id}#whatsapp`. Marketing pill → `Coming soon`.
- `/admin/bots`: add a **Mode** column (and a mode chip on the 390 cards), an **Owner** column
  linking to the business page, the state chip from §3.4, and the §3.1 search (name, owner,
  number). The "Open →" link becomes `Manage →` to `/admin/users/{owner}#whatsapp`.

### 3.6 Global search (shell)

- 1440: a search field at the top of the admin sidebar, `Find a business…` with a `⌘K` hint;
  `⌘K` / `Ctrl K` / `/` focus it from any admin page. Results drop down (max 8): business
  name, email, number, access chip. `↑↓` moves, `Enter` opens the business page, `Esc` closes.
  Footer: `See all results in Businesses` → `/admin/users?q=…`.
- 390: a search icon in the top bar opens a full-screen sheet with the same list (rows 56 px).
- Empty result: `No business matches "{q}".` Loading: 3 skeleton rows. Data: the same users +
  workspaces + trial-requests reads, cached for the session (refetch on focus after 60 s).
- `/admin/users` reads `?q=` on load.

### 3.7 Logs tie-in (small)

- Request rows already carry `workspace_id` (`internal/obs/obs.go:39`); outbound rows don't.
  On the Logs page, add a "Business" filter (search box) to the Requests tab only, now. The
  per-business failure count for the attention list comes from B2, which must decide its source
  (see B2).

---

## 4. Backend endpoints needed

| Id | Endpoint | What it returns / does | Files | Review |
|---|---|---|---|---|
| **B1** | Extend `GET /api/admin/workspaces` (each item) | `entitlements: [{sku, state, period, ends_at, source: "paid"\|"admin"\|"trial"}]`, `whatsapp_live: bool`, `usage: {used, limit, blocked}`, `last_active_at` (max of last inbound message and owner sign-in), `live_numbers: ["9198…"]`. One query per list; no N+1 | `internal/bot/workspace.go` (`AdminWorkspaceDetail`), `internal/bot/postgres.go` (`ListAdminWorkspaces`), test in `internal/bot/` | code-reviewer |
| **B2** | `GET /api/admin/attention` | Deterministic list `[{kind, severity, workspace_id, owner_id, business, detail_fields…, since}]` for every kind in §3.2 plus `platform: {conversations, messages_today}` for F9. 0 LLM tokens. Failed sends: backend picks the source that carries a workspace (message status webhooks / receipt rows) and documents it; outbound logs can't (no workspace id) | new `internal/httpapi/admin_attention.go` + store method in a new `internal/bot/admin_attention.go`; route line in `platform_admin.go` | code-reviewer; CORS preflight check (new route) |
| **B3** | `PUT /api/admin/bots/{id}/disabled` `{disabled: bool}` | Pause/resume any bot; registry reload; returns the bot. 404 unknown id | new `internal/httpapi/admin_bots.go`; route line in `platform_admin.go` | **security-auditor** (cross-tenant write) |
| **B4** | Admin action log: table `admin_actions(id, at, admin_email, workspace_id, action, detail jsonb)`; written by product set, vertical, trial start/extend/end/decline, top-up, reset, plan/notes, B3; `GET /api/admin/workspaces/{wsID}/actions` | Feeds "Notes & history" and answers "who did this?" | **migration: number from the orchestrator (STATE says next free 0065, already in demand); db-architect owns it**; handlers in `platform_admin.go`, `admin_pet.go` (**currently dirty in the shared tree: run after that work lands**) | db-architect + security-auditor |

`platform_admin.go` is touched by B2, B3 and B4 (one route line each). Run them one after the other,
or let one builder own all three route lines.

---

## 5. Build plan: disjoint file groups

### Do now (small, no founder decision)

Run order: **FE-0 first** (types), then FE-1…FE-4 in parallel, FE-5 after FE-1. BE-1 and BE-3
can run in parallel with the frontend; the B-dependent bits of FE-1/2/3 switch on when the field
is present (feature-detect `entitlements` / call the new method, fall back to today's copy).

| Group | Builder | Owns (only these) | Delivers | Acceptance checks |
|---|---|---|---|---|
| **FE-0** | frontend | `web/lib/api.ts` (admin types + `adminAttention`, `adminSetBotDisabled`, `adminWorkspaceActions` methods), new `web/lib/adminStatus.ts`, new `web/lib/adminSearch.ts` | §3.1 access/problem chip derivation + matcher; types for B1–B4 marked optional | `npm run build` green; a small unit check (or a `node -e` against the compiled helper) showing: Pets trial 2 days left → `Pets trial · ends … (2 days left)` warn; admin-granted WhatsApp → `WhatsApp live · free (admin)`; `matchBusiness("98123 45678")` and `("Sahil")` hit the Sahil Garments fixture |
| **FE-1** | frontend | `web/app/admin/users/page.tsx` | §3.3 (search, Business column, access chip, mode, number, truthful tiles, row link, error state, `?q=`) | At 1440 and 390, light + dark: "Sahil" and "98765" find their rows; the Furry Friends fixture reads `Pets · trial ended`, not "Active"; no "No paid plan" anywhere; API failure shows `Couldn't load businesses.`; no horizontal scroll; every row link ≥ 44 px at 390 |
| **FE-2** | frontend | `web/app/admin/users/[userId]/page.tsx`, `web/components/admin/WhatsAppUsageCard.tsx`, `web/components/admin/petAdminUi.tsx`, `web/components/admin/PetPilotHealth.tsx` | §3.4 summary header, tabs, Access reorder + single button + confirms, top-up confirm + validation, notes card, pet-card gating, channel cards removed, error state, 44 px buttons < `sm`, failure-reason labels | Grant/Revoke/top-up each show a confirm, then a `role=status` line; Esc/Cancel leaves the state unchanged; the 50-char email doesn't overlap at 1440; the Pet shop card is hidden behind `Set up as a pet shop…` for the garments fixture; page height at 1440 ≤ 1,400 px on the Overview tab; the pet card's existing flows still pass (`PetShopAdminCard.tsx` unchanged) |
| **FE-3** | frontend | `web/app/admin/page.tsx`, new `web/components/admin/AttentionList.tsx` | §3.2 Today home, the do-now rows; B2 rows when the endpoint answers; "Conversations" card removed | With the fixture: rows for the trial request, the ending trial, the ended trial, the never-logged-in signup and the paused bot appear in the right group; `Start 15-day trial` asks to confirm; empty/loading/error states as specified; 390 shows Health first when the AI is failing |
| **FE-4** | frontend | `web/app/admin/workspaces/page.tsx`, `web/app/admin/bots/page.tsx` | §3.5: mode + access chips, owner link, links to the business page instead of `/bots/{id}`, search, Marketing → Coming soon, tokens instead of hex | No `href="/bots/` left under `web/app/admin` (`grep -rn 'href={`/bots/' web/app/admin` empty); the Paw Shop fixture shows `Pets` on both pages |
| **FE-5** | frontend (after FE-1) | `web/components/AdminShell.tsx`, new `web/components/admin/AdminSearch.tsx` | §3.6 global search + rename "Users" → "Businesses" in the nav | `⌘K` from `/admin/logs` focuses the search; typing a number and pressing Enter opens that business; 390 sheet opens from the top bar; keyboard-only walk works with a visible focus ring |
| **BE-1** | backend | `internal/bot/workspace.go`, `internal/bot/postgres.go` (`ListAdminWorkspaces` only; **file is dirty in the shared tree, so coordinate**), test file | B1 | DB test: a workspace with an admin `whatsapp` row and one with a `pet_shop` trial return the right `source`, `period`, `ends_at`, `whatsapp_live`; query count stays constant as workspaces grow |
| **BE-3** | backend | new `internal/httpapi/admin_bots.go` + its test; one route line in `platform_admin.go` | B3 | Non-admin → 403; unknown id → 404; disable → the webhook path stops replying (processor test); `TestPreflightEveryRoute` passes |

**SURFACES.md / admin-panel.md**: every group that lands a screen change updates its row in
`docs/kb/product/SURFACES.md` §3 and `docs/kb/features/admin-panel.md` in the same change.
(The orchestrator assigns that doc file to one group to avoid overlap; I suggest FE-2.)

### Needs B2 / B4 (no founder decision, larger)
- **BE-2** (B2 attention endpoint) → then FE-3 enables the B2 rows and FE-1 shows the "Needs attention" tile.
- **BE-4 + db-architect** (B4 audit log, migration number from the orchestrator) → then FE-2 fills History.

---

## 6. Needs a founder decision

| # | Question | My recommendation |
|---|---|---|
| D1 | Retire the legacy `workspaces.plan` field (Free Trial / Starter / Growth / Pro) from the admin UI? It plays no part in go-live, but it is the only "plan" the lists show | Yes: hide it everywhere except the closed "Old plan field" disclosure; later drop the column |
| D2 | Merge `/admin/workspaces` into Businesses (one workspace per owner today)? | Yes, after FE-1 ships; keep a redirect |
| D3 | May the admin turn off a **paid** WhatsApp plan? With or without a refund? | No from this screen; the owner cancels at cycle end on `/billing`. The admin gets "Turn off now" only with a typed reason (needs B4) |
| D4 | Should a free WhatsApp grant support an end date (like the Pets trial: 15 days / 1 month / custom)? | Yes: a timed comp lapses on its own instead of being forgotten |
| D5 | Undo for a message top-up (negative adjustment)? | Yes, within the same month and only down to `used`; needs a backend change |
| D6 | "View as owner" (read-only impersonation) to see their inbox and bot? | Later; it is the real fix for F1 but needs a security review. B3 covers the urgent "stop the bot" need |
| D7 | A daily attention digest to the founder by email (not WhatsApp: no unsolicited sends)? | Yes, once B2 exists: same data, 0 tokens |
| D8 | Fix the Digital Marketing term prices in the price book that trip "costs more than paying monthly" (F17) | Founder edits `/admin/pricing`; the warning copy fix is FE-4-sized and can ride with it |
| D9 | Clean the task board (F18): close the shipped Meta/Embedded Signup tasks and archive the old roadmap? | Yes; one sweep by the founder or the orchestrator through the board |
| D10 | Should Grant buttons for products not sold in Phase 1 (Website, Reviews, Instagram, Marketing, All-Access) be usable at all? | Keep them, but collapsed under "Other products (not sold yet)" (spec §3.4); a grant there should not be a launch-time action |

---

## 7. Kept out, and why
- A full admin redesign of Tasks / Dev Flow / Agents / Reviews: internal tools, not on the go-live path.
- Editing a customer's bot prompt, facts or templates from admin: no endpoint exists, and it is
  "View as owner" territory (D6).
- Charts on the home page: the operator needs a queue to act on, not trends; Logs keeps the charts.
- Any ₹ amount: none is needed on these screens; usage is in messages.
