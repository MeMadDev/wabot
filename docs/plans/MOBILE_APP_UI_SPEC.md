# SmartSeller on the phone: UI spec (S3, S4, S5)

Status: **design spec, 2026-12-11** · Owner: product-designer · Dev-flow `mobile-app`, ticket
`e097adf4`. Builds on `docs/plans/MOBILE_APP_PLAN.md` (the plan wins on scope; this file wins on
look, states and copy). Founder rulings used: `docs/kb/decisions/LOG.md` 2026-12-11 (D1–D8 all
defaults). `docs/plans/MOBILE_UI_AUDIT.md` (ticket b5a2490d) landed while this was written; this
spec is aligned with it (one phone breakpoint `lg`, Meera and the Setup guide in the top bar,
`data-float-hide` for full-screen views). Its per-screen fixes sit alongside this spec: the audit
wins for existing screens, this spec wins for the new parts. Where the two disagree, §0a says which
and why.

Read with: `web/app/globals.css` (tokens), `web/components/Chrome.tsx` (shell, mobile top bar),
`web/components/Sidebar.tsx` (drawer), `web/lib/nav.ts` (menu), `web/lib/floating.ts` (floating
stack), `web/components/Modal.tsx` (`sheet` mode), `web/components/Alert.tsx`,
`web/components/StatusBadge.tsx`.

---

## 0. Things the plan's file lists miss (the orchestrator decides before S3/S4 start)

| # | Gap | Why it is needed | Add to |
|---|---|---|---|
| G1 | **The CRM has no header at lg+ (1024 px and up).** `MobileTopBar` in `Chrome.tsx` is `lg:hidden`. A bell "in the header" has nowhere to sit on a laptop. | §4: on laptops the bell goes in the sidebar header, next to the collapse button. | S3 owns `web/components/Sidebar.tsx` (the header block only) |
| G2 | **The floating stack (Ask Meera, Setup guide) does not know about a tab bar.** At 360 px it would sit on top of the tabs. | §5.6: below `lg` both move into the top bar (audit §1.2); `--tabbar-h` is still added to the floating offsets for any page dock. | S4 owns `web/lib/floating.ts`, `web/components/onboarding/SetupGuide.tsx` (launcher only) |
| G3 | **The pet counter bill pins its Send bar to `bottom: 0`** (`web/components/pets/bill/CounterLayout.tsx`, `NarrowLayout`). With tabs it sits under them. | §5.5: the dock sits on top of the tabs (`bottom: var(--tabbar-h, 0px)`). One line. | S4 owns `CounterLayout.tsx` (`NarrowLayout` dock only) |
| G4 | **Floating Ask Meera in products mode on a phone** would share the bottom with five tabs and the Setup pill. | §5.6: below `lg` Meera moves into the top bar in both modes (pet mode already does this; audit §1.2). | S4 owns `web/components/MeeraAssistant.tsx` (the launcher class only) |
| G5 | **Home-screen icon is broken as it stands.** `web/app/apple-icon.png` (1024 px) has an opaque off-white frame around an already-rounded square (corner pixel `(255,254,252,255)`, checked). On an iPhone it would show as a small purple square inside a white tile. | §7.2: full-bleed icon set. | S3 owns `web/app/apple-icon.png` (replace) and `web/public/icons/**` |
| G6 | **Viewport + theme colour** (`viewportFit: "cover"`, `themeColor`, iOS status bar style) are set in the root layout. | §7.1. | S3 owns the `viewport` export and the two `<meta>` lines in `web/app/layout.tsx` |
| G7 | **New tokens** for the tab bar, badges and AA-safe brand text in dark mode. | §1. | S3 owns a new block at the end of `web/app/globals.css` (additive, no edits to existing values) |
| G8 | **Tab list for products mode differs from the plan** (Home replaces Orders). Not a founder ruling (D1–D8 do not cover tabs). | §5.1. | pm-tech-lead confirms; S4 acceptance (2) wording changes |

### 0a. Where this spec and `MOBILE_UI_AUDIT.md` §4 differ (pm-tech-lead picks; my call in bold)

| Topic | Audit §4 | This spec | Why |
|---|---|---|---|
| Products tabs | Home · Chats · Orders · Customers · More | **Home · Inbox · Leads · Customers · More** (plan: Inbox · Leads · Orders · Customers · More) | Phase 1 sells WhatsApp AI: orders arrive as Leads first, and the hot-lead badge lives on Leads. `/orders` is the first item in More. "Inbox" matches the plan and the pet sidebar's "WhatsApp inbox". |
| Pet tabs | Today · New bill (centre, primary) · Customers · Chats · More | **Today · Bill · Inbox · Customers · More** | Same five destinations. A raised centre "primary" tab is a second button style in the bar; the plain Bill tab plus the coral **New bill** button on Today and in the drawer is enough. Either is buildable; do not mix. |
| Pets manifest | a second manifest on the pets host, "SmartSeller Pets" | **one manifest, "SmartSeller"** | Founder ruling D6 (2026-12-11): one name and icon for both modes; a pets host is "later". |
| Tab breakpoint | under `lg` | **under `lg`** (aligned) | One phone-shell breakpoint with the top bar and drawer. |
| Setup guide on phones | top-bar chip "5/7" | **top-bar chip** (aligned) | Frees the bottom edge for tabs. |

---

## 1. Tokens (additive block at the end of `globals.css`)

No new colours outside this block. Every new component reads only these plus the existing tokens.

```
:root {                         /* dark CRM */
  --brand-text:   #A99FF5;      /* brand-coloured text/icons on dark cards: 7.6:1 on --bg-card #1A1626 */
  --tabbar-bg:    var(--bg-card);
  --tabbar-border: var(--border);
  --tabbar-fg:    var(--text-secondary);   /* #a39fb8 on #1A1626 ≈ 7:1 */
  --tabbar-fg-active: var(--brand-text);
  --tabbar-pill:  var(--brand-soft);
  --badge-danger: #DC2626;      /* white on it 4.8:1, same in both themes */
  --badge-brand:  #5448D9;      /* white on it 6.3:1 */
  --switch-off:   var(--text-muted);       /* #736f86 track on #1A1626 ≈ 3.6:1 (UI 3:1) */
  --switch-on:    var(--brand-text);
}
[data-theme="light"] {
  --brand-text:   #5448D9;      /* 6.3:1 on white */
  /* --switch-off = --text-muted #8a929b on white ≈ 3.3:1 */
}
[data-vertical="pet_shop"] {
  --brand-text:   #C93812;      /* 5.2:1 on white */
  --badge-danger: #C01F2F;
  --badge-brand:  #C93812;
}
```

Why `--brand-text`: `--brand` `#5448D9` on the dark card `#1A1626` is about 2.8:1, which fails AA for
text and the 3:1 UI-component bar. Today nothing brand-coloured sits on a dark card at 11 px; the tab
labels and switches would be the first.

**Type scale used here** (all existing Tailwind sizes, Inter; pet mode inherits its fonts from the
`[data-vertical]` block): card title 14/20 semibold (`text-sm font-semibold`, as every Settings
card) · body 14/20 · secondary 13/18 · meta 12/16 · tab label 11/14 (600 active, 500 idle) ·
badge 10/12 bold tabular. Sheet titles 17/24 semibold. No 10 px text except badge numbers.

**Spacing:** 4 px grid. Cards `rounded-2xl p-5` at sm+ and `p-4` below 640 px; rows inside cards
`py-3`, divided by `1px solid var(--border-soft)`. Every tappable thing is ≥ 44 × 44 px.

---

## 2. Install prompt (`web/components/pwa/InstallPrompt.tsx`)

### 2.1 When it shows (all must be true)
1. Host is the CRM host from `web/lib/config.ts` (never a `<slug>.smartseller.in` store, never `/chat/*`, `/review/*`, auth pages, `/admin/*`).
2. Inside the CRM shell, signed in, workspace loaded.
3. Not already running as the app: `matchMedia('(display-mode: standalone)').matches` is false and `navigator.standalone` is not true.
4. A phone or tablet: `matchMedia('(pointer: coarse)')` and width < 1024 px. (Laptops install from the browser's own icon; no nag.)
5. **Second day of use or later** on this browser (localStorage `ss.pwa.days` holds distinct IST dates seen; show when it has ≥ 2), and the owner has been on the current page for 20 s. Never in the first session: that is setup time.
6. Not snoozed: `ss.pwa.install.snoozeUntil` is in the past, and `ss.pwa.install.dismissals < 3`.
7. Not on a task screen: an open chat thread on `/bots/[id]/chats`, `/pet/bill`, `/setup`, `/billing` (checkout can open), `/website/*`.
8. No other overlay open: Paywall, Message limit, Meera panel, the More drawer, the bell sheet, or the push card (§3). One prompt per page view, ever.
9. On Android, the push card (§3) has been answered or snoozed first (push works in the Android browser without installing, and is the bigger win). On iPhone the install card comes first (push needs the Home Screen app).

After 3 "Not now"s it never shows on its own again. It stays reachable from the Settings card
(§3.4 "Get the app on this phone") and the help page "Get SmartSeller on your phone".

### 2.2 Look
A **docked card, not a modal** (the owner can keep working above it).
- Position: `fixed`, left/right 12 px (+ `env(safe-area-inset-left/right)`), bottom = `var(--tabbar-h, 0px) + 12px`. z-index 35 (above tabs 30, below Meera panel 90 and modals 100).
- Width: full minus 24 px up to 640 px; from 640 px, 400 px wide, bottom-right.
- `bg-card`, `1px solid var(--border)`, radius 16 px (pet: `var(--radius-card)` 24 px), shadow `0 8px 24px rgba(0,0,0,.12)` (pet: `var(--pet-shadow-card)`), padding 16 px.
- Layout: 40 px app icon (`/icons/icon-192.png`, radius 10) left; title + body; buttons row below, right-aligned at ≥ 390 px, full-width stacked at 360 px (primary first).
- Enter: slide up 8 px + fade 200 ms (`pet-toast-in` keyframe already exists; reuse). Reduced motion: no slide.
- Close: "Not now" button (not an X only). Esc also closes (counts as Not now).
- `role="dialog"` is wrong for a non-modal card: use `<section aria-label="Install SmartSeller">`; move focus to it only if opened by a tap (Settings row), never on auto-show.

### 2.3 Variants and exact copy

**A. Android, Chrome/Edge/Samsung Internet, `beforeinstallprompt` captured** (call `preventDefault()`, keep the event):
- Title: **Get SmartSeller on your phone**
- Body: **Open your shop in one tap from the home screen. No Play Store needed.**
- Buttons: **Install app** (primary) · **Not now** (ghost)
- Install app → `deferred.prompt()`. `userChoice` accepted → card closes; `appinstalled` → toast (bottom, 3 s): **SmartSeller is on your home screen.** Dismissed in the browser sheet → counts as one Not now.

**B. Android, no `beforeinstallprompt` within 5 s of eligibility** (Firefox, or Chrome's own rules not met):
- Same title. Body: **Tap ⋮ at the top right of your browser, then "Add to Home screen" or "Install app".**
- Buttons: **Got it** (primary, = snooze) only.
- Firefox for Android body: **Open app.smartseller.in in Chrome to install SmartSeller.** + **Copy link** (copies the current URL; button label turns to **Copied** for 2 s).

**C. iPhone/iPad Safari, iOS ≥ 16.4** (no install API exists):
- Title: **Add SmartSeller to your Home Screen**
- Body: **That's how your iPhone gets a ping when a customer needs you.**
- Buttons: **Show me how** (primary) · **Not now**
- Show me how → the **iPhone steps sheet** (§2.4).

**D. iPhone, another browser** (UA has `CriOS`, `FxiOS`, `EdgiOS`): Title as C. Body: **Open this page in Safari to add it to your Home Screen.** Buttons: **Copy link** · **Not now**. (Chrome on iOS can also add to the Home Screen from its Share menu; QA checks it on a real phone. Until then we point to Safari, which we know works.)

**E. In-app browser** (UA contains `WhatsApp`, `Instagram`, `FBAN`, `FBAV`, or Android `; wv)`): owners often open our links from WhatsApp.
- Title: **Open in your browser to install**
- Body Android: **This page is open inside another app. Open it in Chrome to install SmartSeller.** iPhone: **…Open it in Safari…**
- Buttons: **Copy link** · **Not now**

**F. iPhone below iOS 16.4**: no install card at all (no push there). The Settings card says why (§3.4).

### 2.4 iPhone steps sheet
`Modal` with `sheet` (bottom sheet below 640 px, centred card above), label "Add to Home Screen",
max-width 440 px, radius 20 px top (pet 24 px), padding 20 px, safe-area bottom padding.
- Title: **Add SmartSeller to your Home Screen** (17/24 semibold)
- Numbered steps, each a row: 28 px numbered circle (`--brand-soft` fill, `--brand-text` digit) + text 15/22, inline glyphs drawn as 16 px SVGs (Share = square with up arrow; More = three dots) with `aria-label`:
  1. **Tap Share [⬆︎] in Safari.** On iOS 26, if you don't see it, tap More [•••] first, then Share.
  2. **Scroll down and tap "Add to Home Screen".** Not in the list? Scroll to the end, tap "Edit Actions" and add it.
  3. **Keep "Open as Web App" on, then tap Add.**
  4. **Open SmartSeller from your Home Screen and log in once.** Then turn on notifications there.
- Footer: **Done** (primary, full width at 360 px; closes the sheet and snoozes the card 14 days).
- Steps checked against Apple's iOS 26 guide ("Turn a website into an app in Safari on iPhone"):
  More (…) then Share, or Share directly in the Bottom/Top tab layouts; Add to Home Screen; Open as
  Web App; Add.

### 2.5 Snooze rules (localStorage, per browser)
`ss.pwa.install.snoozeUntil` = now + 14 days on Not now / Got it / Done; `ss.pwa.install.dismissals`
+1. `appinstalled` or running standalone → never show again on this browser.

---

## 3. Push opt-in (`web/components/pwa/PushOptIn.tsx`) and the "This phone" state machine

### 3.1 Principle
The system permission prompt is only ever opened **from a tap on our own "Turn on" button**, in that
same click handler (iOS requires it; a refusal is not re-asked by the system). Our card is the
explanation; there is no second "are you sure" step in between.

### 3.2 Where the ask appears
1. **First launch of the installed app** (standalone, permission `default`, no subscription for this browser): the docked card slot from §2.2, shown after the first screen has loaded (no 20 s wait: installing was the intent).
2. **Android browser, not installed**: same card, from the **second day of use**, 20 s on the page, same task-screen and overlay rules as §2.1 (7, 8). Takes priority over the install card.
3. **Settings → Notifications card**, "This phone" row: always, every platform, including laptops.
4. **Bell sheet** (§4) empty state and footer, when this browser is not subscribed.
Never: on page load without a tap, in the first session, on a task screen, more than 3 auto-shows
in total (`ss.push.ask.dismissals`, snooze 14 days each), or on a laptop automatically.

### 3.3 The card (look as §2.2) and copy
- Title: **Get a ping when a customer needs you**
- Body: **We'll ping this phone when a customer is waiting, sends an order or has a complaint. Your bot keeps replying either way.**
- Buttons: **Turn on** (primary) · **Not now**
- Tap Turn on → button shows a 16 px spinner + **Turning on…** (disabled) → `Notification.requestPermission()` → if `granted`: `pushManager.subscribe({ userVisibleOnly: true, applicationServerKey })` → `POST /api/notifications/devices` → `POST /api/notifications/test` (once, on first opt-in only).
- Success: card body swaps to a success line with a check icon (`--success`): **You're set. We sent a test ping to this phone.** Auto-closes after 4 s.
- Permission `denied` from the prompt → card swaps to the **Blocked** content (§3.5), stays until closed.
- Prompt closed without a choice (permission still `default`) → counts as Not now.
- Subscribe or POST fails → inline error (`--danger`, 13 px): **Couldn't turn on notifications. Check your internet and try again.** Button returns to **Turn on**.

### 3.4 "This phone" states (Settings card row and bell footer share one hook, `usePushState()` in `web/components/pwa/`)

| State | Detected by | Pill (`StatusBadge`) | Text | Action |
|---|---|---|---|---|
| Loading | first render | — | skeleton line 60 % | — |
| On | permission `granted` and our device row exists for this endpoint | **On** (success) | **This phone gets pings.** {device label} | **Turn off** (secondary) → `DELETE /api/notifications/devices/{id}` + `subscription.unsubscribe()` |
| Off | permission `default` | **Off** (muted) | **Turn on to get a ping when a customer needs you.** | **Turn on** (primary) → §3.3 flow |
| Stopped | permission `granted` but no live device row (expired, removed by admin, 3 failures) | **Stopped** (warn) | **This phone stopped getting pings.** | **Turn on again** (primary): subscribes without a prompt |
| Blocked | permission `denied` | **Blocked** (danger) | See §3.5 | **I've turned it on** (secondary) → re-reads permission; if `granted`, runs the subscribe step |
| iPhone, not installed | iOS ≥ 16.4, not standalone | **Needs Home Screen** (info) | **On iPhone, add SmartSeller to your Home Screen first.** | **Show me how** → §2.4 sheet |
| iPhone too old | iOS < 16.4 | **Not available** (muted) | **Update your iPhone to iOS 16.4 or later to get notifications.** | none |
| Not supported | no `PushManager`/`serviceWorker` (in-app browser, old browser) | **Not available** (muted) | **This browser can't get notifications. Open app.smartseller.in in Chrome or Safari.** | **Copy link** |
| Paused platform-wide | settings API returns `platform_enabled: false` | **Paused** (warn) | **Phone notifications are paused for a short while. The list under the bell still fills up.** | none (switches stay editable) |

Device label (set server-side from the user agent, ≤ 40 chars): `Android · Chrome`, `Android ·
Samsung Internet`, `iPhone · Home Screen app`, `iPad · Home Screen app`, `Mac · Chrome`,
`Windows · Edge`, fallback `This device`.

### 3.5 Blocked: how to turn it back on (one block of text per platform, shown for the detected one only)
- Heading: **Notifications are blocked on this phone**
- **Android app (installed):** Press and hold the SmartSeller icon → App info → Notifications → turn on.
- **Android, in Chrome:** Tap the icon left of the web address → Permissions → Notifications → Allow.
- **iPhone:** Open Settings → Notifications → SmartSeller → turn on Allow Notifications.
- **Computer (Chrome/Edge):** Click the icon left of the web address → Notifications → Allow.
- Then: **I've turned it on** (secondary button). If still denied: inline muted line **Still blocked. Check the steps above, then try again.**

Never a dead "Turn on" button in this state (plan S3 acceptance 5).

### 3.6 Notification settings card (`web/components/settings/NotificationSettingsCard.tsx`)

**Mount:** `/settings`, `id="notifications"` (deep link `/settings#notifications`). Products mode:
right after "Business name". Pet mode: right after the receipts card (`PetSettingsCard`). Same
`<section className="rounded-2xl p-5 space-y-…">` frame as the other Settings cards
(`bg-card`, `1px solid var(--border)`), `p-4` below 640 px.

**Header row:** `h2` **Notifications** (14/20 semibold) · right side save status (12 px):
**Saving…** (muted) / **Saved** (success, fades after 2 s) / nothing.
Sub-line (13/18 `--text-secondary`): **SmartSeller pings you when a customer needs you. Your bot keeps replying either way.**

**Block 1 · This phone** (label 12 px semibold uppercase-free, `--text-muted`: "This phone"): the
§3.4 row. ≥ 390 px: icon 20 px + text left, pill + button right. 360 px: text, then pill, then the
button full-width (44 px).

**Block 2 · Other devices** (only if the owner has any other device row): one row per device:
label (14 px) · meta (12 px muted) **Added 3 Dec · Last ping today, 2:14 pm** or
**Stopped 5 Dec. Turn on again on that device.** · **Remove** (ghost button, 44 px, `--danger`
text). Remove asks inline: **Remove this device? It stops getting pings.** **Remove** / **Cancel**.

**Block 3 · Ping me when** (label "Ping me when"). Six rows; each row is a single `<button
role="switch" aria-checked>` spanning the full row (min-height 56 px), text left, switch right.
Switch: track 40 × 24, thumb 20, off `--switch-off`, on `--switch-on`, thumb white, 150 ms slide
(none with reduced motion); focus ring on the row. These are settings, not filters, and they are
grouped in one card with dividers and a description each (UI bar).

| Event key | Label (14 px, primary) | Description (13 px, secondary) | Default |
|---|---|---|---|
| `waiting` | **A customer is waiting for you** | The bot couldn't answer, they sent a photo or voice note, or they wrote while you'd taken over the chat. | On |
| `order` | **New order from a chat** | Someone placed an order on WhatsApp. | On |
| `hot_lead` | **Hot lead** | Someone is ready to buy. | On |
| `complaint` | **Complaint** | A customer is unhappy. | On |
| `bot_stopped` | **Your bot stopped replying** | Messages used up or plan not live. At most once a day. | On |
| `every_message` | **Every customer message** | A ping for each new message. Most shops keep this off. | Off |

If no device is On, a muted note under the block: **Turn on notifications on this phone to get these pings. They still show under the bell.**

**Block 4 · On the lock screen** (radiogroup, label "On the lock screen"). Two option cards side by
side from 390 px, stacked at 360 px; each min-height 44 px plus preview; selected = `2px solid
var(--brand-text)` border + `--brand-soft` fill; idle = `1px solid var(--border)`.
- **Name and message** (default) · preview mock: 12 px rounded panel `--bg-card-alt`, 16 px app icon, line 1 "SmartSeller · now" (11 px muted), line 2 **Customer name is waiting for you** (13 px semibold), line 3 "“First line of their message…”" (13 px secondary).
- **Name only** · same mock, line 3 **Open the chat to reply.**
- Help line (12 px muted): **Choose "Name only" if others can see your phone.**
(Preview uses the literal words "Customer name" and "First line of their message": no invented names.)

**Block 5 · Quiet hours.** Switch row (as Block 3): **Quiet hours** · **No pings at night. One summary when quiet hours end. New orders wait for the summary too.** · default On.
When on, a row below with **From** and **To** dropdowns side by side (each `max-w-[10rem]`, 44 px
tall). Reuse the house dropdown pattern in `web/app/settings/page.tsx` (`DurationDropdown`: button +
listbox, `--bg-app` fill); options every 30 minutes, label format `10:00 pm`, defaults
**10:00 pm** to **8:00 am**. Help line: **India time (IST).** If From = To: inline error
**Pick two different times.** and no save. Times save 600 ms after the last change.

**Block 6 · Footer** (top border `--border-soft`, `pt-4`): left **Send a test notification**
(secondary, 44 px; spinner + **Sending…**; then disabled 10 s); right **Reset to defaults** (text
button, muted). Reset asks inline: **Reset notification settings to the defaults?** **Reset** /
**Cancel**.
Test results (inline, 13 px, `role="status"`):
- all sent: **Sent to {n} device(s). Check your phone.** (success)
- none set up: **No device is set up yet. Turn on notifications on this phone first.** (warn)
- partial: **Sent to {ok} of {n}. {label} stopped getting pings and was switched off.** (warn)
- error: **Couldn't send the test. Try again.** (danger)

**Saving:** every switch and choice saves on change (`PUT /api/notifications/settings`, whole
object), optimistic. Failure: the control flips back and an `Alert` (error, sm) appears under the
header: **Couldn't save that change, so we put it back. Try again.**

**Card states:** Loading = header + 4 `skeleton-line` rows (h-4, widths 70/55/80/40 %). Load error =
`Alert` error **Couldn't load your notification settings.** + **Try again** button. Absent settings
row = defaults (server), no special state.

**Get the app row** (inside Block 1, below the phone row, only when §2.1 rules 1–4 hold): **Get the
app on this phone** · **Open your shop from the home screen.** · button **Install** (Android with a
captured prompt) or **Show me how** (iPhone sheet / Android menu text). Ignores snooze: a tap is
the owner asking.

---

## 4. Bell and notifications list (`web/components/pwa/NotificationBell.tsx`)

### 4.1 Where the bell sits
- **Below 1024 px:** in `MobileTopBar` (`Chrome.tsx`), the last item on the right. Order right to left: Bell · Ask Meera · Setup guide chip (§5.6).
- **1024 px and up (gap G1):** in the sidebar header row (`Sidebar.tsx`). Expanded: `[mark][wordmark] … [bell][collapse]`. Collapsed rail (76 px): bell under the mark, centred.
- Not on admin pages, auth pages, storefronts, `/chat/*`, or the full-screen website builder.

### 4.2 Button
44 × 44, round, icon 20 px (the lucide bell already in `web/components/pets/PetIcons.tsx`
`IconBell`; see Risk R4), colour `slate-300` on the ink bar, hover `bg-white/10`, focus ring (pet:
`#FF7A52` per `.on-ink`). Unread badge: top-right of the glyph, min 18 × 18, radius full, `--badge-danger`
fill, white 10 px bold tabular, `2px` ring of `var(--bg-sidebar)`; shows `1`–`9`, then `9+`.
`aria-label`: **Notifications** / **Notifications, 3 unread**. `aria-haspopup="dialog"`,
`aria-expanded`.

### 4.3 Panel
- **Below 768 px:** full-screen sheet (`Modal` portal, panel `fixed inset-0`, `100dvh`, safe-area top + bottom padding), slides up 200 ms.
- **768–1023 px:** popover under the bell, right-aligned, 380 px wide, `max-height: min(560px, 80dvh)`.
- **1024 px+:** popover to the right of the sidebar header (`left: sidebar width + 8px`, `top: 16px`), 380 px, same max height.
- Frame: `bg-card`, `1px solid var(--border)`, radius 16 (pet 24), shadow; Esc / backdrop tap closes; focus moves to the panel title and returns to the bell; Tab stays inside.
- Header (56 px): **Notifications** (17/24 semibold) · **Mark all read** (text button, 44 px tall, `--brand-text`, hidden when 0 unread) · close X (44 px; phone sheet only).
- List groups with sticky 11 px uppercase muted headings: **Today** · **Yesterday** · **Earlier** (IST dates).
- Footer (48 px, top border): **Notification settings** → `/settings#notifications`. When this browser is not subscribed, above it: muted line **Pings are off on this phone.** + **Turn on** (runs §3.3 / §3.4 by state).

### 4.4 Row (min-height 64 px, `px-4 py-3`, whole row is one link)
- Left: 36 px round tile, glyph 18 px, tone by event: `waiting` info (`--info-soft`/`--info`, chat glyph) · `order` success (receipt glyph) · `hot_lead` warn (flame glyph, SVG not emoji) · `complaint` danger (alert glyph) · `bot_stopped` danger (pause glyph) · `every_message` muted (chat glyph) · `summary` brand (moon glyph) · `test` muted (bell glyph).
- Middle: title 14/20, `font-semibold` when unread, `font-normal` read, one line, ellipsis. Body 13/18 `--text-secondary`, 2-line clamp. In the signed-in list the body always shows the message line (the lock-screen setting only affects pushes).
- Meta (12/16 `--text-muted`): relative time (**now**, **4 min**, **2:14 pm**, **Yesterday 9:05 pm**, **3 Dec**). If not pushed, append ` · Not pinged: quiet hours` / ` · Not pinged: this ping is off` / ` · Not pinged: no phone set up`. Throttled rows show nothing extra.
- Right: 8 px unread dot `--badge-brand`.
- Hover `--bg-hover`; pressed same; focus ring inset.
- Tap: `POST /api/notifications/read {ids:[id]}` (fire and forget), close the panel, go to the row's URL.

### 4.5 States
- **Loading:** 4 skeleton rows (tile circle + two `skeleton-line`s).
- **Empty:** centred, 32 px muted bell, **You're all caught up** (15 px semibold) + **When a customer needs you, it shows here.** + (not subscribed) **Turn on notifications on this phone** primary button.
- **Error:** **Couldn't load notifications.** + **Try again** (secondary).
- **Paging:** first 30 rows; **Show older** button at the end (30 more, 30 days max).

### 4.6 Freshness and the app badge
Unread count (`GET /api/notifications?limit=0` or a `unread` field) is fetched on mount, on
`visibilitychange` → visible, every 60 s while visible, and when the service worker posts
`{type:"push"}` to open clients. The service worker sets the home-screen app badge
(`navigator.setAppBadge(unread)`) on each push where supported; **Mark all read** clears it
(`clearAppBadge`). A URL with `?notifications=open` opens the panel on load (used by the summary push).

---

## 5. Bottom tabs on phones (`web/components/mobile/BottomTabs.tsx`)

### 5.1 Which tabs (data in `web/lib/nav.ts`, a `MOBILE_TABS: Record<NavConfig, MobileTab[]>` next to `NAV`; no second menu)

**Products mode: Home · Inbox · Leads · Customers · More**

| Tab | Goes to | Active when path | Icon (existing) | Badge |
|---|---|---|---|---|
| Home | `/` | exactly `/` | `IconDashboard` | — |
| Inbox | `/bots/{bot}/chats` | starts with `/bots/{bot}/chats` | `IconChat` (PetIcons) | needs-reply count, `--badge-brand` |
| Leads | `/bots/{bot}/orders` | starts with `/bots/{bot}/orders` | `IconOrders` | hot-lead count, `--badge-danger` |
| Customers | `/customers` | starts with `/customers` | `IconCustomers` | — |
| More | opens the drawer | drawer open, or the path matches no other tab | `IconMore` (PetIcons) | dot if Setup guide has steps left |

**Pet mode: Today · Bill · Inbox · Customers · More**

| Tab | Goes to | Active when | Icon | Badge |
|---|---|---|---|---|
| Today | `PET_HOME` | exactly | `IconToday` | — |
| Bill | `PET_BILL` | starts with | `IconReceipt` | — |
| Inbox | `/bots/{bot}/chats` | starts with `/bots/` or `/broadcasts` (PetBotTabs pages) | `IconChat` | needs-reply, `--badge-brand` |
| Customers | `PET_CUSTOMERS` | starts with | `IconPawPrint` | — |
| More | drawer | as products | `IconMore` | as products |

**Why Home instead of Orders (G8, needs pm-tech-lead's yes):** the installed app opens at
`start_url` `/`, which is the Dashboard; with the plan's list the app would open on a screen with no
active tab. Phase 1 sells WhatsApp AI, so orders arrive through Leads first; `/orders` stays one tap
away as the first item in More. Pet mode already starts on a tab (Today). If pm-tech-lead keeps the
plan's list, set `start_url` to `/?app=1` and make Home → Inbox redirect, and accept the no-tab landing.

No bot yet: Inbox and Leads go to `/setup` (same rule as the sidebar). WhatsApp locked: they go to
`/billing` (same `lockedHref` as the sidebar). Pet tools not granted: Bill and Customers still go
to their pages, which show the Early access card (no lock glyph on the tab: the page explains).
Badge counts come from the same `api.dashboardStats()` the sidebar already calls; share one fetch
(lift it into `SidebarContext` or a small hook), do not call it twice per page.

### 5.2 Look
- `fixed` bottom, full width, z-index 30. Height **56 px + `env(safe-area-inset-bottom)`**; side padding `env(safe-area-inset-left/right)`.
- `--tabbar-bg`, top border `1px solid var(--tabbar-border)`. No shadow in light; pet uses `pet-shadow-float`.
- 5 equal columns (72 px each at 360 px). Each tab is a `Link` (More is a `button`), full column, min 56 × 56.
- Inside: icon 24 px, then label 11/14, gap 2 px, centred. Idle `--tabbar-fg`, weight 500. Active: a 56 × 28 pill `--tabbar-pill` behind the icon, icon and label `--tabbar-fg-active`, weight 600, `aria-current="page"`.
- Badge: on the icon's top-right (offset −4/−8 px), min 16 × 16, 10 px bold white, `99+` cap, `2px` ring of `--tabbar-bg`. Screen-reader text inside the link: **Inbox, 4 chats need a reply** / **Leads, 2 hot leads**.
- Press: icon scales 0.92 for 100 ms (none with reduced motion). Focus: 2 px inset ring `--brand`.
- Labels never wrap or truncate: the longest is "Customers" (≈ 56 px at 11 px Inter) inside a 72 px column.

### 5.3 When it shows
Below **1024 px** (`lg`, the same breakpoint as the top bar and drawer) on every CRM shell page, **except**:
1. Any full-screen view that carries `data-float-hide` (audit §1.2 contract, one rule for tabs and floating UI): the open chat thread on `/bots/[id]/chats` (it has its own back button, `chats/page.tsx` ~line 876), the full-screen chat, and the test chat. The composer needs the bottom edge.
2. While a text field, textarea or select has focus (the keyboard is up). Hide on `focusin` of an editable element, show 150 ms after `focusout` if no other editable has focus.
3. Pages outside the shell (auth, admin, storefront, website builder: already excluded by `Chrome.tsx`).
At 768 px (tablet portrait) tabs show; 5 columns become 154 px each, icon and label stay centred (no max-width stretching of the pill). 1024 px+ unchanged: sidebar, no tabs.

Chrome publishes `--tabbar-h` on `<html>`: `calc(56px + env(safe-area-inset-bottom))` while the
bar is visible, `0px` when hidden. Everything that docks at the bottom reads it (§5.5, §5.6).
`<main>` adds `padding-bottom: var(--tabbar-h)` on top of its current padding.

### 5.4 More and the hamburger
- **More opens the existing drawer** (`setMobileOpen(true)`): same component, same full menu (including Coming soon pillars, Subscriptions/Billing, Settings, Help, theme switch, sign out), same focus trap and Esc. One menu, two ways in, no second list to keep in sync (R3).
- While the drawer is open, More shows active and `aria-expanded="true"`.
- Below `lg` the top bar's hamburger is **hidden** (More replaces it).
- Pet mode below `lg`: the top bar's **New bill** pill is hidden (the Bill tab replaces it; Today keeps its coral New bill button).

### 5.5 Pages with their own bottom bar
- Pet counter bill (`NarrowLayout` dock, G3): the dock's `bottom` becomes `var(--tabbar-h, 0px)`; its `env(safe-area-inset-bottom)` padding applies only when `--tabbar-h` is 0 (the tab bar already covers the inset). When the keyboard is up the tabs hide, `--tabbar-h` is 0 and the dock returns to the bottom edge. The page's own `--dock-h` padding adds `--tabbar-h`.
- Any page using `useFloatDock` keeps working: its dock reports its own height; offsets add `--tabbar-h`.

### 5.6 Floating buttons and the top bar below `lg`
- The **Setup guide** becomes the audit's top-bar chip below `lg` (44 px tall, "5/7" + progress ring, `aria-label="Setup guide, 5 of 7 done"`, hidden when done). `FLOAT_BOTTOM_CLS` and friends in `web/lib/floating.ts` still add `var(--tabbar-h,0px)` (G2) for anything that floats.
- **Ask Meera** moves into the top bar in **both** modes below `lg` (pet mode already does it, `OPEN_MEERA_EVENT`); the floating launcher is hidden there (G4). The Meera panel itself opens as today.
- Top bar below `lg`, left to right: brand mark 28 px (wordmark from 390 px, audit §1.2) · flexible space · Setup chip (≈ 64 px, while steps remain) · Ask Meera 44 · Bell 44. At 360 px: 16 + 28 + 64 + 8 + 44 + 44 + 16 = 220 px, fits; at 390 px the wordmark (≈ 85 px) still fits.
- In the installed iPhone app the top bar extends under the status bar: `padding-top: env(safe-area-inset-top)` on `MobileTopBar` (status bar style `black-translucent`, §7.1). Side insets on both bars in landscape.

---

## 6. Admin notifications card (`web/components/admin/NotificationsCard.tsx`, S5)

**Mount:** `/admin/users/[userId]`, directly after `WhatsAppUsageCard`. Same section frame as
`WhatsAppUsageCard` (`rounded-2xl p-5 space-y-4`, `bg-card`, border). Hidden when the user has no
workspace (as `WhatsAppUsageCard`). Both CRM themes.

**Header:** `h2` **Notifications** · right: `StatusBadge`
- **On · 2 devices** (success): at least one working device
- **Stopped** (warn): devices exist, none working
- **Not set up** (muted): no device rows ever
- **Off platform-wide** (danger): `NOTIFY_ENABLED` off

**Platform kill switch banner** (when off), `Alert` warning: **Notifications are switched off for
everyone (NOTIFY_ENABLED is off on Render). Nothing is sent to any device.** Send test is disabled.

**Summary** (definition list, 2 columns from 640 px, 1 column at 360 px; term 12 px muted, value
14 px):
- **Devices:** `2 working · 1 stopped` or `None`
- **Last ping delivered:** `11 Dec, 2:14 pm IST` or `Never`
- **Failed (last 7 days):** `0`
- **Pings on:** plain comma text, e.g. `Waiting, Orders, Hot leads, Complaints, Bot stopped` (every message: `+ every message`); `Default settings` when no settings row
- **Lock screen:** `Name and message` / `Name only`
- **Quiet hours:** `10:00 pm – 8:00 am IST` / `Off`

**Devices table** (≥ 640 px a table; at 360 px each device is a stacked mini-card):
| Device | Added | Last delivered | Failures | Status |
`Android · Chrome` · `3 Dec` · `Today 2:14 pm` · `0` · **Working** (success) / **Stopped 5 Dec · expired** (warn) / **Stopped · failed 3 times** (warn) / **Removed by admin** (muted).
No endpoint URL, no keys.

**Recent pings** (last 20, newest first; same responsive rule): Time · Event · Result.
Event labels: Waiting · Order · Hot lead · Complaint · Bot stopped · Every message · Summary · Test.
Result: **Pinged** (success) · **Held: quiet hours** (info) · **Held: hourly limit** (info) ·
**Off in settings** (muted) · **No device** (warn) · **Failed** (danger). **No customer name, no
phone number, no message text** on this card.

**Actions** (row at the bottom, wraps at 360 px, each 44 px tall):
- **Send test** (secondary) → `POST /api/admin/workspaces/{wsID}/notifications/test`. The owner sees **Test ping from SmartSeller / Our team sent this to check your notifications. Nothing to do.** Result line: **Sent to 2 devices.** / **No device to send to. The owner hasn't turned on notifications.** / **Sent to 1 of 2. Android · Chrome failed (expired) and is now stopped.** / **Couldn't send: {server message}.**
- **Remove all devices** (danger outline; disabled when 0 devices) → confirm `Modal`: title **Remove all devices for {owner email}?** · body **Their phones stop getting pings until the owner turns notifications on again on each one. Their settings and notification list are kept.** · **Cancel** / **Remove {n} devices** (danger). Success: **Removed {n} devices.** and the card reloads (status → Not set up / Stopped). Failure: `Alert` error **Couldn't remove the devices: {server message}.** Use: a lost or sold phone.

**States:** Loading = header + 3 skeleton lines. Error = `Alert` error **Couldn't load notifications
for this workspace.** + **Try again**. Not set up = summary still shows (settings), devices table
replaced by **This owner hasn't turned on notifications on any device.**

**Operator journey (who sets, sees, undoes):** device on = owner (§3) · seen by owner (Settings
card) and operator (this card) · undone by owner (Turn off / Remove), operator (Remove all
devices), system (expired / 3 failures). Settings = owner only; operator reads. Test = owner and
operator. Kill switch = Render env; seen on this card. Follow-up (not in S5): a platform line on
`/admin` "Phones with pings on: Android n · iPhone n" to decide D7.

---

## 7. App manifest, icons, theme colours (S3)

### 7.1 `web/app/manifest.ts` and the layout
```
name:             "SmartSeller"
short_name:       "SmartSeller"          // 11 chars, fits under an Android icon
id:               "/"
start_url:        "/?source=app"          // "/" redirects pet shops to /pet, as today (D6)
scope:            "/"
display:          "standalone"
orientation:      (not set; tablets rotate)
background_color: "#0C0A16"              // splash = the ink of the top bar (--bg-sidebar)
theme_color:      "#0C0A16"              // Android status bar = the ink top bar, both themes
lang:             "en-IN"
categories:       ["business", "productivity"]
description:      "Run your shop's WhatsApp from your phone. Get a ping when a customer needs you."
icons:            see 7.2
```
One manifest for both modes (D6: it is read before login). The top bar is ink in light, dark and
pet mode (`--bg-sidebar` `#0C0A16`, pet `#16141A`), so one ink theme colour fits all three; no
per-mode switching. Layout (G6): `viewport` export `{ viewportFit: "cover", themeColor: "#0C0A16" }`,
plus `<meta name="apple-mobile-web-app-capable" content="yes">` (also
`mobile-web-app-capable`), `<meta name="apple-mobile-web-app-title" content="SmartSeller">`,
`<meta name="apple-mobile-web-app-status-bar-style" content="black-translucent">`. Storefront hosts
get none of these and no manifest link (the root layout already branches on `storefront`).
No manifest `shortcuts` in v1 (the Inbox URL needs the bot id).

### 7.2 Icons (`web/public/icons/`, produced from the brand mark in `img&doc/SmartSeller_Official_Brand_Guidelines.pdf`; the existing `public/brand/app-icon.png` is NOT usable as is: white frame, G5)
| File | Size | Content | Manifest `purpose` |
|---|---|---|---|
| `icon-192.png`, `icon-512.png` | 192, 512 | Full-bleed square, brand gradient 135° `#5448D9`→`#7B42E5`, white S-mark with the Live Green dot, mark ≈ 62 % of the width, no transparency, no own rounded corners | `any` |
| `maskable-512.png` (+ `maskable-192.png`) | 512 | Same art, mark inside the central 80 % safe circle (≈ 52 % width) | `maskable` |
| `web/app/apple-icon.png` (replace) | 180 (or 1024 downscaled by Next) | Full-bleed gradient square, no frame, no transparency (iOS rounds it) | apple-touch-icon |
| `badge-96.png` | 96 | White S-mark silhouette on transparent, no dot, no gradient (Android status-bar badge is a mask) | used as `badge` in `showNotification` |
| `notification-192.png` | 192 | = `icon-192.png` | used as `icon` in `showNotification` |
`web/app/icon.png` (favicon, transparent mark) stays. One icon for both modes (D6); there is no
light/dark icon for web apps on iOS or Android, so none is made.

---

## 8. Push copy (filled in Go by `internal/notify`, zero LLM tokens)

### 8.1 Rules
- Plain Indian English, the same voice as the CRM (which uses no Hinglish today; per `.claude/rules/site-copy.md` we mirror Hinglish only where the surface already does). The customer's own words appear as they wrote them, Hinglish and emoji included. No AI words ("AI", "smart", "assistant"), no exclamation marks, no emoji of ours.
- **Name:** saved customer name → WhatsApp profile name → `Customer ···3210` (last 4 digits). Clip at 24 chars with `…`.
- **Line:** the customer's text, newlines → spaces, whitespace collapsed, clipped at 80 chars on a word boundary + `…`, wrapped in curly quotes “ ”. Media with no caption: `Sent a photo` / `Sent a voice note` / `Sent a video` / `Sent a document` / `Sent a sticker` / `Shared a location`. Media with a caption: the caption as the line.
- **Limits the validator enforces:** title ≤ 60 chars, body ≤ 120 chars (server clips after filling).
- **Mode words:** billing page is "Subscriptions" in products mode and "Billing" in pet mode (`web/lib/nav.ts`); the Go template picks by the workspace's mode.
- Push options: `tag` `chat:{bot}:{wa}` for chat events (a newer ping replaces the older one), `summary`, `bot_stopped`, `test`; `renotify: true` on chat tags; `icon` `/icons/notification-192.png`; `badge` `/icons/badge-96.png`; `timestamp`; `data.url`.

### 8.2 Copy per event
| Event | Title | Body: Name and message | Body: Name only | Opens |
|---|---|---|---|---|
| `waiting` (unanswered, fallback, paused-chat reply) | **{Name} is waiting for you** | “{line}” | Open the chat to reply. | `/bots/{bot}/chats?wa={phone}` |
| `waiting` (photo / voice note) | **{Name} is waiting for you** | Sent a photo · (caption if any) | Open the chat to reply. | same |
| `hot_lead` | **Hot lead: {Name}** | “{line}” | Ready to buy. Open the chat. | same |
| `order` | **New order from {Name}** | “{line}” | Open the chat to confirm it. | same |
| `complaint` | **Complaint from {Name}** | “{line}” | Open the chat to sort it out. | same |
| `every_message` | **Message from {Name}** | “{line}” | Open the chat to read it. | same |
| `bot_stopped` (messages used up) | **Your WhatsApp bot stopped replying** | This month's messages are used up. Add messages to start again. | (same: no customer data) | `/billing` |
| `bot_stopped` (not live) | **Your WhatsApp bot stopped replying** | Customers aren't getting replies right now. Open {Subscriptions\|Billing} to see why. | (same) | `/billing` |
| `summary` (quiet hours end) | **While you were away** | {n} customers waiting · {n} orders · {n} hot leads · {n} complaints (zeros left out; singular "1 customer waiting", "1 order") | (same: counts only) | `/?notifications=open` (pet: `/pet?notifications=open`) |
| throttle overflow | **{n} more customers need you** | Open SmartSeller to see who. | (same) | `/bots/{bot}/chats` |
| `test` (owner) | **Test ping from SmartSeller** | Notifications work on this phone. | (same) | `/settings#notifications` |
| `test` (admin) | **Test ping from SmartSeller** | Our team sent this to check your notifications. Nothing to do. | (same) | `/settings#notifications` |

The `bot_stopped` "not live" body deliberately names no trial or plan stage: in pet mode the cause
can be trial not started, ended, or revoked, and each has its own wording on the Billing page. The
push only sends the owner there.

What the lock screen shows above the title: Android installed "SmartSeller"; Android in Chrome
"Chrome · app.smartseller.in"; iPhone "SmartSeller". Not ours to change.

---

## 9. Acceptance checks (product-designer reviews against these; widths 360, 390, 414 px; tablet 768; laptop 1280)

**Every width, light and dark (products mode) and pet mode (light):**
1. No horizontal scroll on Home/Today, Inbox list, Leads, Customers, Settings, and with the bell sheet, install card, push card and iPhone sheet open (`document.documentElement.scrollWidth === innerWidth`).
2. Every new control is ≥ 44 × 44 px (DevTools box model): tabs, bell, Mark all read, card buttons, switch rows, Remove, sheet Done.
3. Text contrast ≥ 4.5:1 and switch/track/pill contrast ≥ 3:1 in all three looks (check the active tab label and the on switch in dark against `--bg-card`).
4. Visible focus ring on every tab, row and button by keyboard; bell sheet and iPhone sheet trap focus and return it.

**Bottom tabs (S4):**
5. At 360/390/414: products tabs read Home · Inbox · Leads · Customers · More (or the plan's list if G8 is refused); pet tabs Today · Bill · Inbox · Customers · More; labels on one line, none truncated.
6. Open a chat thread at 360 px: tabs gone, composer on the bottom edge; back to the list: tabs back.
7. Focus a text field (search on Customers): tabs hide; blur: they return.
8. Pet `/pet/bill` at 360 px (tools granted): Send bar sits on top of the tabs, not under them; nothing floats over the Send bar.
9. More opens the drawer with the full menu; no hamburger below 1024 px; at 768 px tabs shown, centred; 1280 px screenshot identical to before apart from the sidebar bell.
10. iPhone installed app (real device or Safari responsive mode with safe areas): tab bar clears the home indicator; top bar clears the status bar.

**Install + push (S3):**
11. Android Chrome, day 2, not installed: push card appears after 20 s on Home (not on Inbox thread/bill); Turn on → system prompt → test ping arrives → card says "You're set". Not now three times → no more auto-shows; Settings row still works.
12. iPhone Safari (not installed): Settings shows "Needs Home Screen" + Show me how; no push button. Steps sheet matches §2.4.
13. Denied: Settings shows Blocked with the platform's steps and "I've turned it on", never a dead button.
14. Storefront host and `/chat/*`: no install card, no service worker, no manifest link.
15. Settings card: toggling a switch shows Saving… → Saved; with the network offline the switch flips back and the error Alert shows. Quiet hours From = To shows the inline error. Send a test notification shows each result line.
16. Bell: unread badge matches the list; tapping a row opens the chat at `?wa=` and the row turns read; Mark all read clears the badge and the app badge; empty, loading and error states seen once each.

**Admin (S5):**
17. `/admin/users/[userId]` for the test account: card shows status pill, summary, devices, last 20 with no names/phones/text; Send test and Remove all devices show success and failure lines; as a normal user the admin route is refused.

**Copy:**
18. Each §8.2 row produced once from a test fixture in both preview modes (S2a/S2b unit table); a 200-char Hinglish message clips at 80 chars on a word boundary; a nameless contact shows `Customer ···3210`.

---

## 10. Kept out, and why
- **Lock-screen action buttons** (Reply / Mark handled): plan §4 defers them; partial on iOS.
- **Hinglish push copy:** the CRM has none today; adding it only in pushes would split the voice. Revisit with a language setting.
- **Per-mode home-screen icon or name** (D6): one manifest is read before login.
- **Manifest shortcuts:** need the bot id; later, via a `/inbox` redirect route.
- **A separate "More" list:** reusing the drawer keeps one menu (R3).
- **Auto-showing any prompt on laptops:** the browser's own install icon is enough there; the Settings card covers push.
- **Notification sounds/vibration patterns:** the OS owns them for web push.

---

## 11. Risks
- **R1 Prompt pile-up.** Install card, push card, Setup guide pill, Paywall and Message-limit popups compete for the same phone screen. The one-overlay rule (§2.1 rule 8) must be enforced in one place (a tiny "overlay in use" flag in `web/components/pwa/`), not by each component guessing.
- **R2 Keyboard detection.** Hiding tabs on `focusin` is reliable; `visualViewport` resize is not on every Android skin. QA checks Samsung Internet and Chrome on a budget Android phone.
- **R3 Chat page heights.** `chats/page.tsx` sizes the list with `70dvh` / `100dvh`; with tabs it must subtract `var(--tabbar-h)` or the last chat hides under the bar (S4 owns that file).
- **R4 Two bells in pet mode.** The sidebar's pet "Reminders" item already uses the bell glyph (`IconBell`, `Sidebar.tsx`). With the notifications bell in the top bar, pet owners see the same glyph for two things. Recommend a later one-line swap of Reminders to a calendar-clock glyph (pet-mode ticket, not this one).
- **R5 iOS 7-day storage.** If iOS clears a Home Screen app's storage, the owner is logged out and the push subscription may go with it; the Settings row would show Stopped. QA's 7-day check (plan S6) covers it.
