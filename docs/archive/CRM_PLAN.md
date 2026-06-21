# SmartSeller — CRM Planning Document
*Cross-functional team discussion — June 2026*
*Present: Product Manager · UX Designer · Frontend Engineer · Backend Engineer · AI Engineer*

> **⚠️ STATUS UPDATE (2026-06-12):** This is the ORIGINAL CRM shell plan. Since then the **Website
> pillar is fully BUILT & LIVE** — AI website builder + e-commerce storefront (cart, checkout, sandbox
> payments, orders → WhatsApp), SEO, and per-store share cards — see [WEBSITE_PLAN.md](WEBSITE_PLAN.md)
> and [HANDOFF.md](../../HANDOFF.md). Top-level **Products** and **Orders** are live too. The "coming soon /
> locked" states below now apply ONLY to **Instagram** and **Marketing** — Website is NOT coming soon.

---

## Context

The WhatsApp AI engine is live and deployed. The current `web/` panel is a functional bot console
but feels like a developer tool. Phase F is the unlock: **self-serve signup + a real CRM panel**
that a small business owner (salon owner, boutique, clinic) can use without any guidance.

This document is the team's shared design agreement before any code is written.
Reference UI: the blocksprint / digitaldukandar.in screenshot provided — it has the right spirit
(dark sidebar, clean stats cards, store URL section, quick actions). We adapt it for our four-pillar
platform.

---

## 1. Product Manager — What We're Building & Why

### The user we're designing for

Priya runs a salon in Jaipur. She's 32. She uses Instagram and WhatsApp every day.
She has never used a SaaS dashboard. She will open our CRM from her phone or a basic laptop.
She needs to understand what's happening in her business **in under 30 seconds** of looking at the screen.
She should never feel lost.

### The three jobs the CRM must do

1. **Show her the pulse** — at a glance: how many conversations today, any new orders, anything needing her attention.
2. **Let her manage things** — reply to customers, update products, edit the bot prompt.
3. **Help her grow** — hint at features she hasn't unlocked yet (Instagram, Marketing) so she upgrades naturally.

### What we are NOT building in Phase F

- Billing/subscription management (Razorpay) — deferred
- Website builder with full template editor — deferred (show a "coming soon" card)
- Instagram automation — deferred (show a locked/coming soon workspace)
- Marketing campaigns — locked placeholder only
- Mobile app — deferred

### Phase F scope (must ship together, atomically)

1. Self-serve signup + per-owner data scoping
2. New CRM shell (sidebar layout)
3. Onboarding tour (guided walkthrough on first login)
4. All existing bot features lifted into the new layout

---

## 2. UX Designer — Layout, Navigation & Onboarding

### 2.1 Overall Layout

```
┌─────────────────────────────────────────────────────────────────────┐
│  Logo / Brand              [Notifications 🔔]  [User Avatar ▼]       │ ← Top bar (slim, 48px)
├──────────────┬──────────────────────────────────────────────────────┤
│              │                                                        │
│  SIDEBAR     │   CONTENT AREA                                         │
│  (240px)     │   (full width, scrollable)                             │
│              │                                                        │
│  ● Dashboard │                                                        │
│  ○ Website   │                                                        │
│  ○ WhatsApp  │                                                        │
│  ○ Instagram │                                                        │
│  ○ Marketing │                                                        │
│              │                                                        │
│  ─────────── │                                                        │
│  ○ Settings  │                                                        │
│  ○ Help      │                                                        │
│              │                                                        │
│  [Sign Out]  │                                                        │
└──────────────┴────────────────────────────────────────────────────── ┘
```

- **Sidebar**: dark background (#0f0f0f or near-black), white text, icon + label per item.
  Active item: highlighted pill (like the blocksprint reference).
- **Content area**: slightly lighter dark (#1a1a1a) with white/grey text. Clean cards.
- WhatsApp and Website items expand to show sub-navigation (like "Growth" in the reference).

### 2.2 Sidebar Navigation Map

```
Dashboard                          → Aggregate stats + activity feed
Website  ▼                         → Sub-nav expands inline
  └─ Store                         → Store URL, QR, template picker (basic)
  └─ Products                      → Product catalog CRUD
  └─ SEO & Analytics               → (coming soon card)
WhatsApp  ▼                        → Sub-nav expands inline
  └─ Overview                      → Bot stats + enable/disable
  └─ Conversations                  → Chat inbox
  └─ Orders & Enquiries            → Orders list
  └─ AI Prompt & Templates         → Bot config editor
  └─ Test Chat                     → In-app test
Instagram  ▼                       → Sub-nav expands inline (all locked)
  └─ Connect Instagram             → Coming soon
  └─ DM Auto-replies               → Coming soon
  └─ Comment Funnels               → Coming soon
Marketing                          → Locked — upgrade CTA
─────────────────────────────────
Settings                           → Account, subscription, WhatsApp connect
Help                               → In-app guide + video links
```

### 2.3 Dashboard Page

**Top section — Welcome banner (personalised)**
```
┌─────────────────────────────────────────────────────────────────────┐
│  Welcome back, Priya! 👋                                             │
│  Here's what's happening with [Bot Name] today.                      │
├─────────────────────────────────────────────────────────────────────┤
│  [PROMO BANNER — if on Starter: "Upgrade to Growth →"]               │
└─────────────────────────────────────────────────────────────────────┘
```

**Stat cards row (4 cards)**
```
┌──────────────┐ ┌──────────────┐ ┌──────────────┐ ┌──────────────┐
│ Conversations│ │    Orders    │ │  Needs Reply │ │  Est. Cost   │
│     124      │ │      8       │ │    ● 3       │ │   ₹ 12.40    │
│  📈 +12 today│ │  this month  │ │  urgent      │ │  this month  │
└──────────────┘ └──────────────┘ └──────────────┘ └──────────────┘
```

**Second row — Store URL + Quick Actions (like the blocksprint reference)**
```
┌───────────────────────────────────────┐ ┌────────────────────────────┐
│ 🛒 Your WhatsApp Bot Link             │ │ Quick Actions              │
│ https://app.smartseller.in/chat/[id]  │ │ [+ Add Product]            │
│ [Copy Link]  [Generate QR]            │ │ [View Conversations]       │
└───────────────────────────────────────┘ │ [Edit Bot Prompt]          │
                                          │ [Connect WhatsApp]         │
                                          └────────────────────────────┘
```

**Third row — Recent Activity feed**
```
┌─────────────────────────────────────────────────────────────────────┐
│ Recent Activity                                                       │
│ ● New order from +91-98XX-XXXXX — Hair Colour Service  [12 min ago] │
│ ● New conversation started — Priya S.                  [1 hr ago]   │
│ ● Bot replied to 14 messages automatically             [Today]      │
└─────────────────────────────────────────────────────────────────────┘
```

**Fourth row — Channel status cards (the four pillars at a glance)**
```
┌──────────────────┐ ┌──────────────────┐ ┌──────────────────┐ ┌────────────────────┐
│ 🤖 WhatsApp AI   │ │ 🌐 Website       │ │ 📸 Instagram     │ │ 📣 Marketing       │
│ ✅ Active        │ │ 🔜 Coming soon   │ │ 🔒 Locked        │ │ 🔒 Premium add-on  │
│ [Go to WhatsApp] │ │ [Set up website] │ │ [Learn more]     │ │ [Upgrade]          │
└──────────────────┘ └──────────────────┘ └──────────────────┘ └────────────────────┘
```

### 2.4 WhatsApp Workspace (existing features, reorganised)

Sub-nav rendered as tabs inside the WhatsApp workspace area:

```
[Overview] [Conversations] [Orders & Enquiries] [AI Prompt & Templates] [Test Chat]
```

All these already exist in `web/app/bots/[id]/` — this is a structural lift, not a rebuild.

**Overview tab**: stat cards (Chats, Orders, Enquiries, Needs Reply, Tokens, Cost) + Enable/Disable + Delete.
**Conversations tab**: the existing `/chats` page.
**Orders & Enquiries tab**: the existing `/orders` page.
**AI Prompt & Templates tab**: the existing `/settings` page (prompt + templates editor).
**Test Chat tab**: the existing `/test` page.

### 2.5 Website Workspace

For Phase F: a simple "Getting started" state.

```
┌─────────────────────────────────────────────────────────────────────┐
│ 🌐 Your Online Store                                                 │
│                                                                       │
│ Your store URL:  https://[slug].smartseller.in                       │
│ [Copy Link]  [Generate QR]  [Preview]                                │
│                                                                       │
│ ┌─────────────────────────────────────────────────────┐              │
│ │  Products        Analytics       SEO Settings        │              │
│ │  [Manage →]      [Coming soon]   [Coming soon]       │              │
│ └─────────────────────────────────────────────────────┘              │
└─────────────────────────────────────────────────────────────────────┘
```

Products under Website shows the same products table as the WhatsApp workspace (same data, different context).

### 2.6 Instagram & Marketing Workspaces (Locked State)

**Instagram — locked with a teaser:**
```
┌─────────────────────────────────────────────────────────────────────┐
│ 📸 Instagram Automation                      [Coming in Growth plan] │
│                                                                       │
│ Turn Instagram followers into WhatsApp customers — automatically.    │
│                                                                       │
│ ✦ Auto-reply to DMs with your WhatsApp link                         │
│ ✦ Comment-to-DM funnels ("comment PRICE → get a DM")                │
│ ✦ Instagram inquiry → WhatsApp purchase flow                         │
│                                                                       │
│ [Notify me when it's ready]    [Upgrade to Growth →]                 │
└─────────────────────────────────────────────────────────────────────┘
```

**Marketing — locked with upgrade CTA:**
```
┌─────────────────────────────────────────────────────────────────────┐
│ 📣 Digital Marketing                         [Premium add-on]        │
│                                                                       │
│ Google Ads · Meta Ads · WhatsApp Broadcasts — all in one place.      │
│                                                                       │
│ [Get in touch →]                                                      │
└─────────────────────────────────────────────────────────────────────┘
```

### 2.7 Settings Page

Sections:
1. **Account** — name, email, change password
2. **Your WhatsApp Bot** — bot name, enable/disable toggle, bot public link toggle
3. **Connect WhatsApp** — phone number ID + access token (existing "Connect WhatsApp" card)
4. **Subscription** — current plan, usage, upgrade CTA (Razorpay — Phase G)
5. **Danger zone** — delete account

---

## 3. Onboarding Tour — The Guided Walkthrough

This is the single highest-impact UX feature. **Every good SaaS has it.** 
First login → a modal/overlay appears → user taps through the tour.

### 3.1 When it triggers

- First login **after signup** (new user), `onboarding_complete = false` in their profile.
- User can re-launch it from the Help page anytime ("Take the tour again").

### 3.2 Tour structure (5 steps)

Each step highlights a specific part of the UI with a spotlight overlay + tooltip.

```
Step 1 — Dashboard
  Spotlight: Dashboard stat cards
  Message: "This is your Dashboard. See all your conversations, orders, and
            costs at a glance. We'll always start here."
  [Skip tour]  [Next →]

Step 2 — WhatsApp
  Spotlight: WhatsApp sidebar item
  Message: "Your WhatsApp AI is already set up. Click here to see conversations,
            manage orders, and edit your bot's behaviour."
  [← Back]  [Next →]

Step 3 — Conversations tab
  Navigate to: WhatsApp > Conversations
  Spotlight: The conversation list
  Message: "Every WhatsApp message your customers send appears here. You can
            read the thread and reply directly — or let the AI handle it."
  [← Back]  [Next →]

Step 4 — Test Chat tab
  Navigate to: WhatsApp > Test Chat
  Spotlight: The test chat panel
  Message: "Try your bot here — no WhatsApp needed. Type a message like a
            customer and see how the AI responds. This is where you refine it."
  [← Back]  [Next →]

Step 5 — You're ready
  Full-screen celebration card (no spotlight):
  🎉 "You're all set!"
  "Your AI bot is live and ready to answer customers 24/7.
   Here's what to do next:
   1. Add your products — so the bot can share your catalog
   2. Connect your WhatsApp number — to go live
   3. Share your bot link — with customers to start conversations"
  [Go to Products →]  [Finish]
```

### 3.3 Tour implementation approach

- Use a lightweight library like `driver.js` or `react-joyride` (no custom build needed).
- Tour state stored in `localStorage` + optionally the user profile API (`PATCH /api/me`).
- Each step is a JSON config: `{ selector, title, description, position }`.
- No backend required for the basic version (localStorage is enough for v1).

### 3.4 Persistent in-app help layer

Beyond the tour, every page has contextual help:

- **InfoDot (?)** icons next to complex fields (e.g. "Phone Number ID — where to find this in Meta").
- **Empty states** are instructional, not blank: "No conversations yet. Share your bot link to start."
- **Callout banners** for action items: "⚠ Your WhatsApp is not connected yet. [Connect now →]".
- **Help page** (`/help`) — already exists, linked from sidebar.

---

## 4. Frontend Engineer — Implementation Notes

### 4.1 What already exists (reuse, don't rebuild)

```
web/app/bots/[id]/page.tsx          → Overview tab content (lift into WhatsApp workspace)
web/app/bots/[id]/chats/page.tsx    → Conversations tab
web/app/bots/[id]/orders/page.tsx   → Orders & Enquiries tab
web/app/bots/[id]/products/page.tsx → Products tab (shared between Website + WhatsApp)
web/app/bots/[id]/settings/page.tsx → AI Prompt & Templates tab
web/app/bots/[id]/test/page.tsx     → Test Chat tab
web/app/bots/[id]/layout.tsx        → Tab bar layout (replace with sidebar-aware version)
web/app/dashboard/page.tsx          → Stat cards (lift aggregate stats to new dashboard)
web/components/                     → Stat cards, ChatThread, TemplateEditor — all reusable
```

The new CRM shell is **a new layout wrapper** that replaces the top-level nav + per-bot tabs with the sidebar. The page content components are reused unchanged.

### 4.2 New files to create

```
web/app/(crm)/layout.tsx            → Root CRM layout: sidebar + top bar + content slot
web/app/(crm)/dashboard/page.tsx    → New dashboard (aggregate stats + activity + channel cards)
web/app/(crm)/website/page.tsx      → Website workspace (store URL + products link)
web/app/(crm)/whatsapp/page.tsx     → WhatsApp workspace (lifts existing bot tabs)
web/app/(crm)/instagram/page.tsx    → Instagram locked state
web/app/(crm)/marketing/page.tsx    → Marketing locked state
web/app/(crm)/settings/page.tsx     → Settings page
web/components/Sidebar.tsx          → Left sidebar nav component
web/components/OnboardingTour.tsx   → Tour overlay (driver.js or react-joyride)
web/components/ChannelStatusCard.tsx → Four-pillar status cards on dashboard
web/components/ActivityFeed.tsx     → Recent activity list on dashboard
```

### 4.3 Routing strategy

Since one user now has one bot (Phase F: one business per account), the `/bots/[id]/` URL
structure simplifies. The bot ID is resolved from the user's `owner_id` — no need to navigate
to a specific bot ID. The sidebar always shows the current user's bot context.

For multi-bot support (Phase G+): sidebar can add a bot-switcher dropdown at the top.

### 4.4 Next.js 16 gotchas (known)

- `params` is a Promise in Next 16 — use `useParams()` in client components.
- `NEXT_PUBLIC_*` vars bake in at build — redeploy Vercel after `.env` changes.
- Route groups `(crm)` won't show in the URL — use them for layout isolation.

---

## 5. Backend Engineer — What Needs to Change

### 5.1 Phase F schema migration (migration 0006)

```sql
-- Add owner_id to all tables (nullable; existing rows = admin-owned)
ALTER TABLE bots       ADD COLUMN IF NOT EXISTS owner_id UUID REFERENCES auth.users(id);
ALTER TABLE messages   ADD COLUMN IF NOT EXISTS owner_id UUID;
ALTER TABLE products   ADD COLUMN IF NOT EXISTS owner_id UUID;
ALTER TABLE events     ADD COLUMN IF NOT EXISTS owner_id UUID;
ALTER TABLE bot_usage  ADD COLUMN IF NOT EXISTS owner_id UUID;
ALTER TABLE public_usage ADD COLUMN IF NOT EXISTS owner_id UUID;

-- Index for per-owner queries
CREATE INDEX IF NOT EXISTS idx_bots_owner ON bots(owner_id);
```

### 5.2 New API endpoints needed

```
POST /auth/signup                    → Supabase signup proxy (email + password)
GET  /api/me                         → Current user profile + onboarding_complete flag
PATCH /api/me                        → Update onboarding_complete = true

GET  /api/stats                      → Already exists (AggregateStats) — reuse
GET  /api/activity                   → New: last 10 events across bots (for activity feed)
```

### 5.3 Owner scoping middleware

Every `/api/*` route already extracts the JWT sub. Phase F adds:
- `requireOwner(next)` middleware wraps store calls with `WHERE owner_id = $jwt_sub`
- All `PostgresStore` methods get an `ownerID string` parameter
- New users get a bot auto-created (empty, no phone number) on first signup — or they use the wizard

### 5.4 Existing endpoints — no change needed

All the bot CRUD, chat, orders, products, stats endpoints stay the same.
The ownership filter is injected at the store layer, not the handler layer.

---

## 6. AI Engineer — Token & Cost Considerations

No changes to the LLM path. The onboarding tour and CRM layout are pure frontend.
The only new backend call is `GET /api/activity` (reads from `events` table — no LLM).

Token tracking (`bot_usage`) already works per-bot and will correctly scope to the owner
once the `owner_id` column is backfilled.

---

## 7. Feature Priority Matrix (Phase F scope)

| Feature | Priority | Who builds | Status |
|---|---|---|---|
| Self-serve signup (Supabase) | P0 — must ship | Backend | Not built |
| Per-owner data scoping (DB + middleware) | P0 — must ship | Backend | Not built |
| CRM sidebar layout | P0 | Frontend | Not built |
| Dashboard page (stats + quick actions + activity) | P0 | Frontend | Partial (stats exist) |
| Onboarding tour (5 steps) | P0 — biggest UX win | Frontend | Not built |
| WhatsApp workspace (lift existing tabs) | P0 | Frontend | Exists, needs lift |
| Website workspace (store URL + products) | P1 | Frontend | Not built |
| Instagram workspace (locked state) | P1 | Frontend | Not built |
| Marketing workspace (locked state) | P1 | Frontend | Not built |
| Settings page (account + subscription + WhatsApp) | P1 | Frontend | Partial |
| Persistent empty-state callouts | P1 | Frontend | Partial |
| "Start Free Trial" + "Login" on marketing site | P1 | Frontend | Not built |
| Activity feed on dashboard | P2 | Backend + Frontend | Not built |
| QR code generator | P2 | Frontend | Not built |

---

## 8. UX Decisions — Resolved

| Question | Decision | Reason |
|---|---|---|
| One bot per account (Phase F) or multi-bot? | One bot per owner in Phase F. Multi-bot (bot switcher) in Phase G. | Keeps routing simple. |
| Where do Products live — under Website or WhatsApp? | Both — same data, shown in both workspaces with a note "Synced across channels". | Products are shared across all channels. |
| Do we show the old `/bots/[id]/` URL? | No. Sidebar replaces it. Old URLs redirect to the new structure. | Cleaner for end users. |
| Tour library | `react-joyride` (well-maintained, accessible, 2kb gzip). | Simple API, already supports our spotlight-tooltip pattern. |
| Tour state storage | `localStorage` for v1. PATCH `/api/me` for persistence across devices (Phase G). | Fast to build, good enough for v1. |
| How to handle no-WhatsApp-connected state? | Show a persistent callout on the WhatsApp Overview tab: "Connect WhatsApp to go live →". | Non-blocking — user can still test the bot. |
| Dark or light theme? | Dark (matches the blocksprint reference and our current web/ app). | Consistent with existing UI. |

---

## 9. Open Questions (park for later)

- **Slug for public store URL** — auto-generated from business name, or user-chosen? (Phase G)
- **Multi-staff logins** — one account per business in v1; multi-staff (Pro plan) in Phase G.
- **Notifications (🔔 top bar)** — Phase G. For now the "Needs reply" count on the dashboard covers it.
- **Mobile responsiveness** — sidebar collapses to a bottom tab bar on mobile. Design in Phase G.
- **Billing UI** — Razorpay integration is Phase G. Settings shows current plan but no upgrade flow yet.

---

## 10. Definition of Done (Phase F CRM)

- [ ] Self-serve signup works end-to-end (email → verify → login → new account created)
- [ ] Per-owner scoping: user B cannot see user A's bots, messages, or products
- [ ] Sidebar renders with all sections; active state highlights correctly
- [ ] Dashboard shows real stats, store URL, and quick actions
- [ ] Onboarding tour fires on first login and can be re-launched from Help
- [ ] WhatsApp workspace: all 5 tabs work (conversations, orders, test chat, prompt, overview)
- [ ] Website workspace: store URL, copy link, products CRUD accessible
- [ ] Instagram + Marketing workspaces show correct locked states
- [ ] Settings: account info, WhatsApp connect, subscription placeholder
- [ ] "Start Free Trial" on `site/` links to `/signup`; "Login" links to `/login`
- [ ] `go build ./... && go vet ./... && go test ./...` pass
- [ ] `cd web && npm run build` passes with no type errors
- [ ] Live bot (`looks-salon` / `indian-blocks-print`) still answers after deploy
- [ ] Senior review passed
- [ ] Docs updated (CLAUDE.md, HANDOFF.md, GUIDE.md)

---

## 11. Build Order

```
Week 1 — Foundation
  1. Migration 0006 (owner_id columns + indexes)
  2. Signup API + requireOwner middleware
  3. CRM shell layout (Sidebar + top bar + route groups)

Week 2 — Core screens
  4. Dashboard page (stats + quick actions + channel status cards)
  5. WhatsApp workspace (lift existing tabs into sidebar structure)
  6. Settings page

Week 3 — Tour + polish
  7. Onboarding tour (react-joyride, 5 steps)
  8. Website workspace (store URL + products link)
  9. Instagram + Marketing locked states
  10. Wire "Start Free Trial" + "Login" on site/

Week 4 — QA + deploy
  11. Senior review
  12. Per-owner scoping integration tests (user A/B isolation)
  13. Deploy: Render + Vercel
  14. Verify live bot still works
  15. Update GUIDE.md for new CRM flow
```

---

*This document is the team's shared agreement. No code is written until this is reviewed and signed off.
Next step: review, adjust scope if needed, then open Week 1 tasks.*
