# CRM_IA.md — CRM information architecture + theme polish (POST-REVIEW)

**Status**: 🟡 DESIGN — partly superseded. The Meta App Review **passed (2026-07-15)**, so the gate below no longer applies; the light theme (07-05) and a nav reorg (Broadcasts under WhatsApp, Marketing→Ads, Connector top-level; 07-16→08-04) already shipped. Re-check §2 against the current `Sidebar.tsx` before applying anything. Not in Phase 1 scope.
**Created**: 2026-06-29. Subordinate to [MANIFESTO.md](../../MANIFESTO.md) + [MANIFESTO_ALIGNMENT.md](../../MANIFESTO_ALIGNMENT.md).

> ⛔ **HARD CONSTRAINT (founder, top priority): the Meta App Review must go through smoothly.**
> A reviewer screen-recording walks the CURRENT CRM. Any **visible navigation change** (labels, order,
> grouping) or **default theme change** risks the reviewer's video not matching the live app. So:
> **nothing in this doc ships until the review is approved.** It is captured here so it's ready to apply
> the day the review clears. Routes/paths must NOT change regardless (the recorded flow depends on them).

---

## 1. Why this exists
The owner CRM grew organically into a flat tool-list. We want it to read like a finished product for a
non-technical Indian SMB owner ("shouldn't feel like a CRM"), and to have a clear home for what's coming
(Marketing as multi-channel incl. **Facebook/Google ad analysis**, a merchant **Insights/analytics** area).
A first attempt used abstract section labels (**Sell / Manage / Grow**) — **rejected**: not relatable,
not how real CRMs read. This doc picks concrete, familiar grouping instead.

## 2. The chosen structure (concrete, Shopify-familiar)
Recommended owner sidebar (labels are concrete CRM terms, not abstract verbs):

```
Home                     ← the Daily Brief / "what to do today" (the Brain). (renamed from Dashboard)

Orders                   ← core commerce (no section header — these are the everyday items)
Products
Customers

SALES CHANNELS           ← the places customers come in + convert
  WhatsApp               (Conversations · Enquiries · AI & Templates · Test Chat)
  Online Store           (Overview · Design · Discounts)         [was "Website"]
  Instagram   🔒          (coming soon)

MARKETING                ← bring customers back; multi-channel by design
  Campaigns · Audience · Templates · Automations
  Ads — Google & Meta 🔒  (coming soon)
  Ad insights & attribution 🔒
Reviews                  (Overview · Feedback · Connect Google)

INSIGHTS 🔒              ← future merchant analytics / Business Health home

────────────────
Subscriptions · Settings · Help · Admin (admin only)
```

**Naming rules:** use the words owners know — "Sales channels", "Marketing", "Insights", "Online Store".
Avoid invented buckets. Section headers are sparse (only 3: Sales channels, Marketing, Insights); the
everyday items (Home/Orders/Products/Customers) sit at the top with no header, like Shopify.

**Alternative if even 3 headers feel heavy:** a clean flat list with a single divider between the core
items and the channels — no section labels at all. (Owner's call.)

## 3. Theme
- **Default to LIGHT mode** in the CRM (currently dark). Light reads as more "business software" + better
  on cheap mobile screens in daylight. Keep dark as an option.
- **Move the light/dark toggle to the top** (header/top bar), not the sidebar footer — it's a quick,
  frequently-wanted control.
- Implementation note: the theme is persisted in `localStorage` `od-theme`; change the *default* when none
  is saved from `"dark"` to `"light"` (Sidebar.tsx theme-init), and relocate the `IconSun`/`IconMoon`
  toggle into the top bar (Chrome.tsx mobile bar + a desktop header slot).

## 4. Mobile-first (most users will be on mobile)
- The whole CRM must be excellent on phones (first + majority of users; a mobile web-app may follow).
- Master/detail already exists on Conversations; extend the same discipline everywhere: lists scroll
  within their panel (`min-h-0` on flex scroll children — see the Conversations fix), the page never grows
  unbounded, tap targets ≥44px, the sidebar is a drawer on mobile (already is).
- Audit each screen at 375px width before this ships.

## 5. Path-preservation checklist (applies WHENEVER nav is touched, even post-review)
Renaming a sidebar *label* is fine; changing a *route* is not (breaks links, bookmarks, the reviewer flow).
Keep these routes exactly: `/`, `/products`, `/orders`, `/customers`, `/website*`, `/reviews*`,
`/bots/[id]/*`, `/marketing*`, `/billing`, `/settings`, `/help`, `/admin*`. New (locked) items point to
`/billing` until built. Re-verify every route after any nav edit.

## 6. Rollout (the day the review clears)
1. Apply §2 grouping + §3 theme behind one reviewable slice; `npm run build` green.
2. Walk every route at 375px + desktop; confirm nothing 404s and the reviewer's recorded flow still works.
3. Ship. Update HANDOFF.
