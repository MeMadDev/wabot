# SmartSeller on the phone — mobile app plan

Status: **scope draft, 2026-12-11** · Owner: pm-tech-lead · Dev-flow: `demo-data-mobile-qa`
(ticket `5248d6b8`) · Serves the current program: Phase 1, WhatsApp AI for the first 100
businesses plus the SmartSeller Pets pilot (`docs/kb/STATE.md`).

Founder ask (2026-12-11): *"build a mobile app from the CRM so people can manage their business
using the mobile app, get a notification when a message comes, and more."*

---

## 0. Founder decisions needed (answer in one pass; the recommended default is in bold)

| # | Question | Recommended default | Why |
|---|---|---|---|
| D1 | What do we build first? | **An installable app from the CRM we already have (a PWA on `app.smartseller.in`) with real push notifications. No Play Store / App Store app in Phase 1.** | Works on Android today and on iPhone (iOS 16.4+) once added to the Home Screen. ₹0 store fees, no review queue, every CRM fix ships to the app the same minute. Section 2. |
| D2 | Which events ping the owner's phone by default? | **ON:** a customer is waiting for you (the bot could not answer, a photo/voice note came in, the bot is paused because you took over and the customer wrote again); a new order from a chat; a hot lead; a complaint; "your bot stopped replying" (message limit reached or plan not live, at most once a day). **OFF:** every single customer message. | The bot already answers most messages. Pinging on every message trains owners to mute us. "Needs you" pings are the ones that save a sale. The owner can turn "every message" on. |
| D3 | What does the notification show on the lock screen? | **Customer name + the first line of their message.** Owner can switch to "name only". | Fastest to act on; the switch covers shops where staff share the phone. |
| D4 | Quiet hours? | **On by default, 10 pm – 8 am India time, with one summary at 8 am** ("While you were away: 3 customers waiting, 1 order"). Owner can change or turn off. New orders still wait for the summary. | The bot answers at night anyway; owners asked for less noise, not more. If you want orders to always ring, say so and we make orders the exception. |
| D5 | Price | **Included in every plan and in the Pets trial. No new plan, no new price.** | Nothing on `TRUTH_SOURCES.md` changes; no pricing copy to update. |
| D6 | App name and icon on the home screen | **"SmartSeller", one icon for both modes.** A pet shop opens straight into pet mode after login, as today. | The install manifest is read before login, so it cannot know the mode. A separate "SmartSeller Pets" icon needs a separate host (later). |
| D7 | Buy store accounts now? | **No.** Revisit when 20+ live businesses ask "is it on Play Store?". Then: Google Play first (one-time USD 25), registered as an **organisation** account (needs a D-U-N-S number; it skips the 12-testers-for-14-days rule that new personal accounts face). Apple (USD 99 / year) only if iPhone owners are a real share of paying shops. | Section 2.3. Store presence is discovery, not capability; the PWA already does push. |
| D8 | Do we announce it on smartseller.in? | **Not until it is checked live on a real Android phone and a real iPhone.** Then one line on the landing page ("Manage your shop from your phone, get a ping when a customer needs you") and a help page. | "Shipped" means checked live (CLAUDE.md). No "Coming soon" claim is needed before then. |

Exact lines for `docs/kb/decisions/LOG.md` once you answer are in §11.

---

## 1. The recommendation in five lines

1. Make the existing CRM installable (manifest + service worker) and add **Web Push**, sent by
   our Go backend with zero LLM tokens.
2. Notify on **"needs you" events**, all of which already pass through one function
   (`ConvoLog.Flag`), so the hook is a single wrapper, not edits across the reply path.
3. Give the app a **phone-first shell** (bottom tabs: Home, Inbox, Leads, Customers, More, with Orders first in More (G8, pm-tech-lead 2026-12-11); pet
   mode: Today, Bill, Inbox, Customers, More) over the screens we already have. No second screen
   for anything that exists (R3).
4. The owner controls it in **Settings → Notifications**; the admin can see and reset it on
   **`/admin/users/[userId]`**.
5. Store apps (Play first, via a Trusted Web Activity wrapper of the same PWA) are a later,
   cheap step, not a rewrite.

**North Star fit:** Conversion (a waiting customer gets a human answer in minutes, not hours),
Customer satisfaction (complaints seen fast), Operational efficiency (the owner runs the shop from
the counter, not a laptop). Repeat purchase and revenue follow from the first two. Nothing here
is AI; the copy says "SmartSeller pings you when a customer needs you".

---

## 2. Options compared for our stage

### 2.1 Facts checked (2026-12-11)
- **iPhone Web Push** works only for a web app **added to the Home Screen**, from iOS/iPadOS
  16.4; permission must be asked from a tap, and a refusal is not re-asked by the system. iOS 18.4
  added Declarative Web Push. On iOS 26, sites added to the Home Screen open as web apps by default.
  [WebKit: Web Push for Web Apps on iOS](https://webkit.org/blog/13878/web-push-for-web-apps-on-ios-and-ipados/),
  [WebKit: Meet Declarative Web Push](https://webkit.org/?p=16535),
  [Apple: sending web push](https://developer.apple.com/documentation/usernotifications/sending-web-push-notifications-in-web-apps-and-browsers),
  [OneSignal: web push for iOS](https://documentation.onesignal.com/docs/web-push-for-ios).
- **Android / Chrome** supports Web Push in the browser and in the installed app; the Next.js docs
  list "iOS 16.4+ for applications installed to the home screen, Chromium based browsers, Firefox"
  and show the manifest (`app/manifest.ts`) + service worker pattern.
  [Next.js PWA guide (updated 2026-11-23)](https://nextjs.org/docs/app/guides/progressive-web-apps).
- **Capacitor needs a static export** to bundle the app. Next.js static export does **not**
  support: dynamic routes without `generateStaticParams()`, redirects, headers, proxy/middleware,
  server actions, cookies. [Next.js static exports](https://nextjs.org/docs/app/guides/static-exports).
  Our CRM has **19 dynamic `[param]` pages** (e.g. `web/app/bots/[id]/chats/page.tsx`,
  `web/app/customers/[phone]/page.tsx`, `web/app/pet/customers/[id]/page.tsx`), uses
  `redirects()` and `headers()` in `web/next.config.ts`, and `web/middleware.ts` for storefronts.
  So Capacitor would load the live site in a WebView (remote URL), which is the classic
  "web wrapper".
- **Apple guideline 4.2 (minimum functionality)** routinely rejects web-wrapper apps; developer
  reports say push notifications or location alone did not clear it.
  [Apple forum: Capacitor app rejected under 4.2](https://developer.apple.com/forums/thread/812889),
  [MobiLoud: review guidelines for WebView apps](https://www.mobiloud.com/blog/app-store-review-guidelines-webview-wrapper).
- **Store costs:** Apple Developer Program USD 99 per membership year; Google Play one-time
  USD 25 registration. [Adalo: Apple Developer Program 2026](https://studio.adalo.com/blog/apple-developer-program-guide),
  [Capgo: cost to publish on the App Store](https://capgo.app/cost/cost-to-publish-app-on-app-store/),
  [PrimeTestLab: Google Play developer fee](https://primetestlab.com/blog/google-play-developer-fee).
- **Google Play, new personal accounts** (created after 2023-11-13): a closed test with at least
  12 testers opted in for 14 days before production access.
  [Google Play Console help](https://support.google.com/googleplay/android-developer/answer/14151465).
  Organisation accounts are reported exempt (third-party sources, not confirmed on Google's page):
  [DEV: personal vs organisation account](https://dev.to/tizoc_araujo_3cd9fb67191f/google-play-personal-account-vs-organization-account-does-the-12-tester-rule-apply-to-you-242n).
- **Trusted Web Activity (Bubblewrap)** packages a PWA as a Play Store app (`.aab`) without a
  rewrite. [Chrome: What's new for Web in Play](https://developer.chrome.com/docs/android/trusted-web-activity/whats-new/).
- **Capacitor push** uses `@capacitor/push-notifications` (FCM on Android, APNs on iOS; needs a
  physical iPhone and an APNs key). [Capacitor push notifications](https://capacitorjs.com/docs/v7/apis/push-notifications),
  [Capacitor + Firebase guide](https://capacitorjs.com/docs/v7/guides/push-notifications-firebase).

### 2.2 Comparison

Time = our agent team's build time, an estimate, not a measurement.

| | **A. PWA (recommended)** | B. Capacitor wrapping the CRM | C. React Native / Expo rewrite |
|---|---|---|---|
| What it is | The CRM, installable, with Web Push | A native shell loading `app.smartseller.in` in a WebView, native push | A new native app; the CRM stays for desktop |
| Store fees | ₹0 | USD 25 once (Play) + USD 99/yr (Apple) | Same as B |
| Build time (estimate) | ~2–3 weeks for v1 (slices S1–S6) | A's work **plus** ~2–3 weeks (native projects, FCM/APNs, deep-link listener, store listings) | 3–6 months to reach today's CRM screens; two UIs to keep in step forever |
| Store review effort | None | Play: low (organisation account) or 14-day 12-tester test (personal). Apple: **high risk of 4.2 rejection** as a web wrapper | Normal review; passes 4.2 |
| iPhone push | Yes, iOS 16.4+, after "Add to Home Screen" (one extra step we must teach) | Yes, any supported iOS | Yes |
| Android push | Yes, in Chrome, installed or not | Yes | Yes |
| Updates | Instant (Vercel deploy) | Web part instant; native shell needs store releases | Every change through store review (or OTA updates) |
| Fit with Phase 1 (free tiers, 100 shops) | Best: no new infra, no new vendor, push sent from our Go server | Adds Firebase project + Apple account + a release process | Wrong stage: rebuilds a product that works |
| Single-source risk (R1/R3) | None: one codebase | Low | High: every screen twice |

### 2.3 Recommendation
**A now.** Our buyer is a shop owner on an Android phone in India (`docs/kb/product/PRODUCT.md`:
"usually on a phone"); Android gets everything with no install friction, iPhone gets push after
one Home Screen step that we teach in-app. **Later, only on demand:** wrap the same PWA as a
Trusted Web Activity for Google Play (USD 25, organisation account, D7). **Apple native** only
when iPhone shops are a meaningful share of paying customers, and then with real native value
(e.g. share-sheet "send this photo to a customer", widgets) so it clears 4.2. **C is not
recommended** at this stage.

---

## 3. Notification pipeline

### 3.1 Where the event happens today (read in the code, 2026-12-11)
- WhatsApp: `POST /webhook` → `Processor.Handle` → `Processor.HandleInbound`
  (`internal/bot/processor.go:417`). Instagram enters the same `HandleInbound`
  (`internal/httpapi/instagram_webhook.go:239`).
- **Every "needs you" moment already calls `ConvoLog.Flag(botID, waID, kind, note, intent, campaignID)`**
  (`internal/bot/convo.go:37`, Postgres impl `internal/bot/postgres.go:819`):
  - plan gate / message limit → `processor.go:472` (kind `enquiry`, note says why not answered)
  - chat paused because staff took over, customer wrote again → `pauseGate`, `processor.go:698`
  - inbound photo / voice note → `handleInboundMedia`
  - the model's notify signal (order, enquiry with intent, complaint) → `flagNotify`,
    `internal/bot/knowledge_reply.go:82`; unanswered question → same function, kind `enquiry`
  - fallback reply (model failed) → `processor.go:522`
- Hot lead = open event with `intent = 'high'` and `kind <> 'complaint'` (`internal/bot/metrics.go:31`).
- Deep link to a chat already exists: `/bots/{id}/chats?wa=<phone>` (`web/app/bots/[id]/chats/page.tsx:237`).

### 3.2 The hook (one place, not scattered)
- New package **`internal/notify`** (new concern with its own data, R2; not `internal/bot`).
- **A `ConvoLog` decorator** built in `cmd/server` wiring: it delegates every call to the real
  store, and after `Flag` (and, only when the owner turned on "every message", after a `true`
  `RecordInbound`) it **enqueues** a small event `{bot_id, wa_id, kind, intent, note}` on a
  bounded in-memory channel and returns. The reply path never waits on push.
- One explicit call for the **"bot stopped"** alert (plan not live / limit reached) because the
  owner needs a different message than "customer waiting": a nil-safe `Alerter` on `Processor`,
  called next to `processor.go:472`. Deduped to **once per workspace per day**.
- A worker started through `internal/safego` (`s.goBackground`) drains the channel: resolve
  bot → workspace (registry), workspace → owner (`workspaces.owner_id`, one owner per workspace,
  `migrations/0001_init.sql:14`), customer display name (spine profile), apply settings, write the
  `notifications` row, send.
- **Zero LLM tokens.** Title and body are templates filled in code: "Riya is waiting for a reply",
  "New order from Riya", "Hot lead: Riya", "Complaint from Riya", "Your WhatsApp bot stopped
  replying: messages used up". The preview line is the customer's own text, clipped in code.

### 3.3 Which events (D2)

| Event key | Trigger (code) | Default | Tap opens |
|---|---|---|---|
| `waiting` | `Flag` kind `enquiry`, intent not high (unanswered, media, fallback, paused-chat reply) | ON | `/bots/{bot}/chats?wa={phone}` |
| `hot_lead` | `Flag` with intent `high`, kind not complaint | ON | same chat |
| `order` | `Flag` kind `order` (order captured in chat) | ON | same chat (Leads list later) |
| `complaint` | `Flag` kind `complaint` | ON | same chat |
| `bot_stopped` | plan gate error (`processor.go:471`) | ON, max 1/day | `/billing` |
| `every_message` | new inbound (`RecordInbound` true) on a real channel | OFF | same chat |
| `payment` | Deferred: storefront payments and platform renewals are not in Phase 1 scope; pet bills are recorded by the owner themself | — | — |

Never notify: the owner's own test chat (`/bots/[id]/test`), staff-created orders, or anything
the owner did themself. QA must prove the test chat does not push (acceptance check S2b-6).

### 3.4 Batching, throttling, quiet hours (deterministic)
- **Collapse per chat:** push `tag = bot:wa`, so a second ping for the same customer replaces the
  first on the device. Server side, at most one push per chat per 2 minutes; extra events still
  land in the in-app list.
- **Per-workspace cap:** at most 20 pushes per hour; past that, one "12 more customers are waiting"
  push per 15 minutes. (Numbers are tunables in `internal/notify`, not product promises.)
- **Quiet hours (D4):** stored per owner, evaluated in `Asia/Kolkata`. Inside the window: write
  the row, do not push. At the window's end, one summary push built from unsent rows. Render free
  tier stays warm (pinged every 10 min, `docs/kb/STATE.md`), so a 1-minute ticker in the same
  worker is enough; on boot the worker also sweeps unsent rows younger than 24 h (recovery after a
  deploy).
- **Dead subscriptions:** a push service answering 404/410 disables that device row; 3 failures in
  a row also disable it. The owner sees "This phone stopped receiving notifications. Turn on
  again" on the settings card.

### 3.5 Sending Web Push from Go (no vendor SDK)
- Protocol: VAPID (RFC 8292, ES256 JWT) + message encryption (RFC 8291, aes128gcm). Go 1.25
  (`go.mod`) has `crypto/ecdh`, `crypto/hkdf`, `crypto/ecdsa`, `crypto/aes` in the stdlib, so this
  is ~250 lines in `internal/notify/webpush` with the RFC 8291 test vector as a unit test. Adding a
  third-party `webpush-go` module is the alternative; per `.claude/rules/go.md` a new dependency is
  a flagged decision, so **default: stdlib**.
- **SSRF guard (security-auditor):** the subscription endpoint is a URL the browser hands us and
  the server will POST to it. Only accept `https` endpoints on known push services (Chrome/FCM
  `fcm.googleapis.com`, Apple `*.push.apple.com`, Mozilla `updates.push.services.mozilla.com`,
  Microsoft `*.notify.windows.com`), and send through `internal/safehttp`. Exact host list is
  verified by the backend engineer against each browser's real subscription on day one.
- Env (names only): `VAPID_PUBLIC_KEY`, `VAPID_PRIVATE_KEY`, `VAPID_SUBJECT` (a `mailto:` of the
  support address in `web/lib/config.ts`), `NOTIFY_ENABLED` (kill switch, default on). Frontend:
  `NEXT_PUBLIC_VAPID_PUBLIC_KEY` (bakes in at build; redeploy after setting). All via
  `internal/config/config.go`, `.env.example` placeholders, `render.yaml`, `docs/reference/RUNBOOK.md`.
- Payload: Web Push is end-to-end encrypted to the device, so push services cannot read it; the
  lock screen still shows it (D3). Logs carry event key, workspace and status, **never** the
  message text or the endpoint URL.

### 3.6 Storage — one migration, number = **next free from `docs/kb/STATE.md` at build time** (db-architect reserves it there first)
- `push_subscriptions`: `id`, `workspace_id`, `user_id`, `channel` (`webpush` now; `fcm`/`apns`
  reserved for a later store app), `endpoint` (unique), `p256dh`, `auth`, `device_label`
  (e.g. "Android · Chrome", from the user agent, set in code), `created_at`, `last_success_at`,
  `fail_count`, `disabled_at`.
- `notification_settings` (one row per owner): `user_id` PK, `workspace_id`, per-event booleans
  (`waiting`, `hot_lead`, `order`, `complaint`, `bot_stopped`, `every_message`), `preview`
  (`full` | `name_only`), `quiet_enabled`, `quiet_start`, `quiet_end` (minutes from midnight IST),
  `updated_at`. Absent row = defaults from D2/D3/D4, in code.
- `notifications` (in-app list + batching + audit): `id`, `workspace_id`, `user_id`, `event`,
  `bot_id`, `wa_id`, `title`, `body`, `url`, `created_at`, `pushed_at`, `suppressed_reason`
  (`quiet` | `throttled` | `disabled` | `no_device`), `read_at`. Retention: rows older than 30 days
  deleted by the worker (personal data minimisation).
- Additive and idempotent; no change to existing tables.

---

## 4. What the owner does in the app

### v1 (this plan)
Everything below already exists as a CRM screen; v1 makes it phone-first and reachable in one tap.

| Job | Screen (route + file) | v1 work |
|---|---|---|
| See who needs me, reply, take over / hand back to the bot, send a photo | `/bots/[id]/chats` (`web/app/bots/[id]/chats/page.tsx`) | Opens from a push on the exact chat (`?wa=`); mobile layout polish; reply box above the keyboard |
| Leads: orders, enquiries, complaints; mark handled | `/bots/[id]/orders` (`web/app/bots/[id]/orders/page.tsx`) | Tab in the bottom bar |
| Orders, status updates, record a payment on a bill | `/orders` (`web/app/orders/page.tsx`, `web/components/pets/PaymentPanel.tsx`) | Tab |
| Customers and their history | `/customers`, `/customers/[phone]` | Tab |
| Pets: Today, counter bill with WhatsApp receipt, customers & pets, reminders | `/pet`, `/pet/bill`, `/pet/customers/[id]`, `/pet/reminders` | Pet-mode tabs |
| Quick numbers | Overview / Today cards (existing) | No new stats screen |
| Notification settings + this phone on/off | **New card on `/settings`** (`web/app/settings/page.tsx` + new `web/components/settings/NotificationSettingsCard.tsx`) | New |
| Install the app / turn on notifications | **New** install + permission prompt (`web/components/pwa/InstallPrompt.tsx`, `PushOptIn.tsx`) | New |
| Recent pings, missed while away | **New** bell in the top bar listing `notifications` rows (`web/components/pwa/NotificationBell.tsx`) | New |

### Later (deferred, with why)
- **Offline mode / reply queue** — owners have data most of the time; cost is high (cache
  invalidation of chats). Revisit on complaints.
- **Notification action buttons** ("Reply", "Mark handled" from the lock screen) — Android
  supports them; iOS web push support is partial. After v1 usage data.
- **Play Store app (TWA)** — D7, on demand.
- **Staff accounts with their own phones** — the product has one owner per workspace today
  (`workspaces_owner_uniq`); multi-user is its own feature.
- **Payment pings** — when storefront checkout or Pets payable ships (not Phase 1).
- **Bot setup, Teach your bot, broadcasts, billing on mobile** — they work in the mobile browser
  already; no phone-first redesign in v1.
- **Daily Brief as a morning push** — strong retention idea, but the Brain advises on WhatsApp
  only; revisit after v1 opt-in numbers.

---

## 5. API and auth gaps

| Gap | Finding | Fix (slice) |
|---|---|---|
| Session in the installed app | `web/lib/supabase.ts` is the browser client; `web/lib/api.ts` calls `supabase.auth.getSession()` before each call (lines 175, 295, …), which refreshes an expired access token from the stored refresh token. Works in a PWA. On iPhone, a Home Screen web app has **its own storage**, so the owner logs in once inside the installed app (unverified detail: whether iOS's 7-day storage cap applies to Home Screen apps; QA checks a 7-day-old login on a real iPhone before D8). | Install prompt copy says "you'll log in once in the app" (S3). QA item (S6). |
| 401 mid-session | No retry-once-after-refresh on a 401 was found in `api.ts` (grep showed only `getSession` reads). A phone left open overnight can hit it. | S3: on 401, call `refreshSession()` once and retry; else go to `/login?next=<current>`. |
| Deep link after login | Push tap opens `/bots/{bot}/chats?wa=…`; a logged-out device must come back there after login. | S3: `next` param honoured by `/login` (check `web/app/login/page.tsx`; add if missing). Same-origin paths only (no open redirect). |
| Deep links for orders / pets | Chat link exists. Order and pet links: verify; add `?id=` handling only where a push needs it. | S3 |
| CORS / origin | PWA runs on `app.smartseller.in`, the same origin as today, so **no CORS change**. A later Capacitor shell would call from `capacitor://localhost` (iOS) / `https://localhost` (Android): add those to `ADMIN_CORS_ORIGIN` (comma list, `internal/httpapi/cors.go:8`) then. | None in v1. New prefix `/api/notifications/*` still needs the real-router preflight check (`TestPreflightEveryRoute` + one real browser call). |
| Service worker vs middleware and headers | `web/middleware.ts` rewrites storefront hosts; `next.config.ts` sets `X-Frame-Options` / CSP on CRM paths. `/sw.js` and the manifest must be served on `app.smartseller.in` untouched, `/sw.js` with `Cache-Control: no-cache`. | S3: header rule for `/sw.js` in `web/next.config.ts`; check middleware matcher skips both. |
| Storefront hosts | `<slug>.smartseller.in` must **not** register the CRM service worker or show the install prompt. | S3: register only when host is the CRM host from `web/lib/config.ts`. |

---

## 6. Journey table (operator-journey)

| New thing | Who sets it | Who sees it | Who undoes it |
|---|---|---|---|
| App installed on a phone | Owner: browser "Install" / iPhone Share → Add to Home Screen, guided by `web/components/pwa/InstallPrompt.tsx` (shown in CRM on phones, not storefronts) | Owner | Owner: removes the icon (OS) |
| This phone's push subscription (`push_subscriptions` row) | Owner: **Turn on notifications** in `PushOptIn.tsx` (prompt) or the Notifications card on `/settings` → `POST /api/notifications/devices` | Owner: device list on the `/settings` Notifications card. Operator: **Notifications card on `/admin/users/[userId]`** (`web/components/admin/NotificationsCard.tsx`, new): devices, last delivered, failures | Owner: **Remove** per device on `/settings` → `DELETE /api/notifications/devices/{id}`. Operator: **Remove all devices** on the admin card (lost phone) → `DELETE /api/admin/workspaces/{wsID}/notifications/devices`. System: auto-disable on 404/410 |
| Per-event switches, preview, quiet hours (`notification_settings`) | Owner: `/settings` → Notifications card (`web/components/settings/NotificationSettingsCard.tsx`) → `PUT /api/notifications/settings`. Defaults in code | Owner on the card. Operator: read-only summary on the admin card | Owner: same card; **Reset to defaults** button |
| A notification (`notifications` row) | System (`internal/notify` worker) | Owner: push on the phone + bell list (`NotificationBell.tsx`) → `GET /api/notifications`. Operator: counts + last 20 (event, time, pushed/suppressed reason, **no message text**) on the admin card | Owner: **Mark all read** in the bell → `POST /api/notifications/read`. Rows expire after 30 days |
| Test ping | Owner: **Send a test notification** on the settings card → `POST /api/notifications/test`. Operator: same button on the admin card, sends to that owner's devices | Owner's phone | n/a |
| Kill switch `NOTIFY_ENABLED` | Founder/operator on Render (an emergency stop, not a product control; the per-workspace controls above are the product controls) | Admin card shows "Notifications are switched off platform-wide" when off | Same env |

Customer journey: **unchanged.** The customer sees nothing new; the only effect is a faster human
reply. Pet bot rules (no medical advice) and STOP handling are untouched.

---

## 7. Slices (dev-flow format)

Order: **S1 → S2a → S2b → (S3 ∥ S5) → S4 → S6.** S3 and S5 own disjoint files and can run in
parallel. Riskiest first: the push sender + SSRF guard (S2a) and the reply-path hook (S2b).

### S1 · db · notification tables
- **Owner:** db-architect. **Reviewer:** db-architect self-check + code-reviewer; security-auditor
  reads the schema with S2a (personal data).
- **Files owned:** `migrations/<NNNN>_notifications.sql` (NNNN = next free in `docs/kb/STATE.md`,
  reserved there and on the ticket before writing); the migrations line in `docs/kb/STATE.md`.
- **Must not touch:** any other migration; 0043/0044; reserved 0052/0055/0063.
- **Acceptance:** (1) migration applies twice on a fresh DB in `ss-testpg` with no error
  (idempotent); (2) `\d push_subscriptions`, `\d notification_settings`, `\d notifications` show §3.6
  columns, unique `endpoint`, FK/indexes on `workspace_id` and `(user_id, created_at)`; (3) full
  `go test -p 1 ./...` against own DB green.
- **Evidence:** psql output, test tail, DB name created and dropped.

### S2a · backend · `internal/notify` core (no wiring yet)
- **Owner:** backend-engineer. **Reviewers:** code-reviewer, **security-auditor (required:
  personal data, outbound HTTP to user-supplied URLs, new secrets)**.
- **Files owned:** `internal/notify/**` (store, settings + defaults, classifier
  `Flag → event key`, throttle, quiet hours, summary text, `webpush/` sender RFC 8291/8292),
  `internal/config/config.go` (VAPID + `NOTIFY_ENABLED` only), `.env.example` (placeholders),
  `render.yaml`, `docs/reference/RUNBOOK.md` (VAPID key generation + where to set).
- **Acceptance:** (1) RFC 8291 test vector passes; (2) endpoint allowlist rejects `http://`,
  private IPs, unknown hosts (table test); (3) classifier table test: order / complaint /
  intent-high / enquiry / test-chat source; (4) quiet-hours test across midnight IST; (5) throttle
  test (same chat twice in 2 min = 1 push); (6) 410 response disables the device; (7)
  `go build ./... && go vet ./... && go test ./internal/notify/...` green; DB-gated store tests on
  own DB.
- **Evidence:** command outputs; a log line sample proving no message text or endpoint is logged.

### S2b · backend · hook + routes
- **Owner:** backend-engineer. **Reviewers:** code-reviewer, security-auditor (new routes), QA.
- **Files owned:** `internal/httpapi/notifications.go` (new: owner routes
  `GET/PUT /api/notifications/settings`, `POST /api/notifications/devices`,
  `DELETE /api/notifications/devices/{id}`, `POST /api/notifications/test`,
  `GET /api/notifications`, `POST /api/notifications/read`), its mount line in
  `internal/httpapi/admin.go` (inside `requireWorkspace`), admin routes in
  `internal/httpapi/platform_admin.go` (`GET /api/admin/workspaces/{wsID}/notifications`,
  `DELETE …/notifications/devices`, `POST …/notifications/test`), the decorator wiring in
  `cmd/server/main.go`, the nil-safe `Alerter` field + one call at the plan-gate branch in
  `internal/bot/processor.go`, `internal/httpapi/webhook_e2e_test.go` additions.
- **Shared-tree warning:** `processor.go`, `admin.go`, `platform_admin.go`, `main.go` may carry other
  sessions' uncommitted hunks (mode-separation; and the stale `cors/admin/public.go` trap in
  `docs/kb/STATE.md`). The orchestrator checks `git diff` on these before the build and stages
  only this slice's hunks.
- **Acceptance:** (1) webhook e2e: an inbound that the model flags as an order produces exactly one
  `notifications` row with `event='order'` and one push attempt to a fake push server;
  (2) reply latency unchanged: push failure or a full queue never blocks or fails the reply (test
  with a sender that sleeps 5 s); (3) `TestPreflightEveryRoute` green and covers
  `/api/notifications/*`; (4) a workspace cannot read or delete another workspace's devices (403/404
  test); (5) `bot_stopped` fires once per day per workspace; (6) the owner's test chat produces no
  notification; (7) full suite on own DB green.
- **Evidence:** test outputs; the e2e log lines.

### S3 · frontend · installable app + push opt-in + settings + bell
- **Owner:** frontend-engineer (product-designer specs the prompt, card and bell first).
  **Reviewers:** code-reviewer, QA, product-designer.
- **Files owned:** `web/app/manifest.ts`, `web/public/sw.js`, `web/public/icons/**`,
  `web/components/pwa/**` (`InstallPrompt.tsx`, `PushOptIn.tsx`, `NotificationBell.tsx`,
  `registerSW.ts`), `web/components/settings/NotificationSettingsCard.tsx`, the card's mount in
  `web/app/settings/page.tsx`, the bell's mount in `web/components/Chrome.tsx`,
  `web/next.config.ts` (`/sw.js` headers only), a notifications section appended to
  `web/lib/api.ts` (+ the 401 retry), `web/app/login/page.tsx` (`next` param, only if missing),
  `web/lib/help/` new page "Get SmartSeller on your phone", `docs/kb/product/SURFACES.md` rows.
- **Acceptance:** (1) `cd web && npm run build` green; (2) Chrome DevTools → Application shows a
  valid manifest and an active service worker on `app.smartseller.in` paths, and **none** on a
  storefront host; (3) on 375 px, light and dark, and pet mode (light): prompt, card and bell
  readable, tap targets ≥ 44 px; (4) "Send a test notification" shows a notification; tapping it
  opens the target URL; (5) denied permission shows how to re-enable, not a dead button; (6) iPhone
  Safari (not installed) shows the Add to Home Screen steps instead of a push button.
- **Evidence:** build tail, screenshots per width/theme, route + file opened.

### S4 · frontend · phone-first shell
- **Owner:** frontend-engineer, after S3 (both touch `Chrome.tsx`). **Reviewers:** product-designer, QA.
- **Files owned:** `web/components/mobile/BottomTabs.tsx` (new; tabs derived from `web/lib/nav.ts`,
  no second menu), `web/components/Chrome.tsx` (mount on narrow / standalone; safe-area insets),
  `web/app/bots/[id]/chats/page.tsx` (mobile layout fixes only), `web/lib/nav.ts` (a `mobileTab`
  marker on existing items).
- **Acceptance:** (1) build green; (2) at 375 px in products mode the tabs are Inbox, Leads,
  Orders, Customers, More; in pet mode Today, Bill, Inbox, Customers, More; (3) no horizontal scroll
  on the five tab screens; (4) chat reply box stays visible with the keyboard open (Android Chrome);
  (5) desktop layout unchanged (screenshot diff at 1280 px).
- **Evidence:** screenshots, build tail.

### S5 · frontend · operator card (parallel with S3)
- **Owner:** frontend-engineer #2. **Reviewers:** QA (operator journey), code-reviewer.
- **Files owned:** `web/components/admin/NotificationsCard.tsx` (new), its mount in
  `web/app/admin/users/[userId]/page.tsx`, admin calls in a section of `web/lib/api.ts` (**sequence
  after S3's `api.ts` edit, or S3 adds both sections**: the orchestrator decides; no parallel
  edits to `api.ts`), `docs/kb/features/admin-panel.md` row.
- **Acceptance:** (1) build green; (2) on the test account's user page the card lists devices,
  last delivered time, failures, and the last 20 events without message text; (3) **Remove all
  devices** and **Send test** work and show the result.
- **Evidence:** route + file opened, screenshots.

### S6 · review + live gate
- **pm-tech-lead** (synthesis), **code-reviewer**, **security-auditor**, **qa-blackbox**.
- QA walks all three journeys on the **live** URL after deploy, with the test account
  `memadmax0309@gmail.com` only (never the reviewer account, never Meera):
  - Android phone, Chrome, installed: turn on → test ping → a real inbound message to the test
    workspace's own number that the bot cannot answer → ping within 30 s → tap opens that chat.
  - iPhone (iOS ≥ 16.4): Add to Home Screen → log in inside the app → turn on → test ping → tap
    deep link. Re-open after 7 days for the session check (can run after ship; tracked).
  - Quiet hours: set a window covering now → no push, row in the bell → summary at window end.
  - Operator: open `/admin/users/[userId]` → Notifications card → Remove all devices → next event
    shows `no_device`.
  - One real cross-origin browser call to `/api/notifications/settings` (preflight 204).
- A real inbound needs a live number on the test workspace. If none is connected, the live push
  check is **BLOCKED** (said once, plainly); the test-ping path is still checked.

**KB in the same change:** `docs/kb/product/SURFACES.md` (settings card, bell, install prompt,
admin card), `docs/kb/STATE.md` (live line + migration number), new brief
`docs/kb/features/notifications.md` from `_TEMPLATE.md`, `docs/kb/features/admin-panel.md`,
help page in `web/lib/help/`. `TRUTH_SOURCES.md`: no change if D5 = included.

---

## 8. Required reviewers, and who is skipped
- **security-auditor: required** (S2a, S2b): personal data in payloads and tables, outbound requests
  to browser-supplied URLs (SSRF), new secrets (VAPID private key), new API routes.
- **db-architect: required** (S1).
- **product-designer: required** before S3/S4 (install prompt, settings card, bell, bottom tabs; UI
  bar: grouped settings card, no raw toggle rows used as filters).
- **Live LLM evals: skipped** — no prompt or reply-logic change; zero tokens added.

## 9. Live-bot and storefront safety
- The hook is a decorator that delegates first and enqueues after; a notify failure, panic (safego)
  or full queue cannot change, delay or block a customer reply. S2b acceptance (2) proves it.
- No WhatsApp message is ever sent by this feature. Push goes to the owner's own devices only.
- Storefront hosts never register the service worker (S3 acceptance 2). The storefront freeze
  (`SiteRenderer.tsx`) is untouched.
- Kill switch `NOTIFY_ENABLED=off` stops all pushes without a deploy of code.

## 10. Risks
- **iPhone owners skip "Add to Home Screen"** → no push. Mitigation: clear in-app steps; measure
  the opt-in rate per platform on the admin card before deciding D7.
- **Android battery savers** (common on budget phones) delay web push. Mitigation: the bell list
  and the Overview counts remain the truth; QA notes the delay seen on a real device.
- **Noise → muted.** Defaults are "needs you" only plus throttles; review opt-out rate after two weeks.
- **Shared tree conflicts** on `processor.go`, `admin.go`, `Chrome.tsx`, `api.ts` (see slices).
- **Push host allowlist drift** (a browser changes push service host) → subscribe returns a clear
  error, logged; a one-line config change.

## 11. Lines for `docs/kb/decisions/LOG.md` (once the founder answers; edit if the answer differs)
- `2026-12-1x · Mobile app v1 = installable PWA of the CRM with Web Push; no store apps in Phase 1 · founder · supersedes: none`
- `2026-12-1x · Push defaults: needs-you events on (waiting, order, hot lead, complaint, bot stopped), every-message off; lock-screen preview = name + first line; quiet hours 22:00–08:00 IST with a summary · founder · supersedes: none`
- `2026-12-1x · Mobile app and notifications are included in every plan and the Pets trial; no new SKU · founder · supersedes: none`
