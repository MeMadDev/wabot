# Pet mode CRM — plan (scope, 2026-12-09)

Dev-flow `petshop-v1`, ticket e5f958bc. Founder decisions: one CRM (web/) on app.smartseller.in; pet mode via
`workspaces.vertical='pet_shop'`; signup from pets site sets the vertical (look) only; pet tools unlock on admin
`pet_shop` grant; ~~one plan = WhatsApp AI price~~.

> **Superseded 2026-12-10 — [PET_TRIAL_PLAN.md](PET_TRIAL_PLAN.md) wins.** "One plan = WhatsApp AI price" is
> withdrawn: SmartSeller Pets is a separate product with ONE price that includes WhatsApp replies (price not
> published), started by an owner-requested, admin-granted timed free trial. A live `pet_shop` row counts as a
> live WhatsApp plan (`products.Satisfies`, PET_TRIAL_PLAN §8).

## Orchestrator rulings (where the PM plan and the design spec differ — these WIN)
1. **Gate model = PM's**: vertical = look + pet nav; `granted` (admin pet_shop test/active/past_due) = tools;
   grant `active|past_due` + live WhatsApp plan = sends. `/activate` is ungated, '' → pet_shop only (S0).
   The designer's §3.6 "Turn on pet tools / can_activate" flow is replaced: not-granted pet workspaces see the
   **Early access — awaiting pilot approval** card on pet tool screens (Today still shows WhatsApp card).
2. **Signup hint = PM's**: `?vertical=pet_shop` (allow-list), Supabase `user_metadata.vertical`, `VerticalBootstrap`
   calls `POST /api/pet/activate`. Pets site links use `petsSignupHref()` / `petsLoginHref()`. Not `from=pets`.
3. **Attribute**: `<html data-vertical="pet_shop">`, cache key `localStorage["ss-vertical"]`, cleared on sign-out;
   head script never stamps storefront/admin/chat/review paths.
4. **Colour**: pet `--brand` = **#C93812** in the CRM (AA on warm surfaces); landing keeps #D83E16. Pet mode is
   **light-only** in v1 (don't overwrite the saved theme).
5. **Routes**: pet home `/pet` (`/` redirects there in pet mode); `/pet/bill`; `/pet/customers` + `/pet/customers/[id]`
   (pet API list; link "All WhatsApp contacts" → `/customers`, which stays unchanged); `/pet/reminders`.
6. **Nav**: config-driven `web/lib/nav.ts`; standard config must reproduce today's order exactly.
7. Customer-stopped reminders: hide Ask / counter-yes (respect their choice).
8. Undo shows **8 s** against the server's 10 s.
9. Backend asks folded into S0: customers list widened (pet OR bill) + reminders/whatsapp_opted_out;
   `/bills?customer_id=`; `/today` receipt breakdown; `price_paise` on products if cheap.

## Slices
S0 backend gate + API asks → S1 shell (provider, tokens, fonts, nav, Early access, stubs) → S2 Counter bill + Today
+ receipt settings → S3 Customers & pets + Reminders → S4 signup hint + site links + billing relabel + Meera kb + help.
Reviews each slice: code-reviewer + qa-blackbox; security-auditor on S0 and S4.

---
## Appendix A — PM/tech-lead scope (verbatim)
## Pet mode for the CRM: scope plan (dev-flow petshop-v1, ticket e5f958bc)

**Verdict:** this is buildable as planned. It needs one small backend change first, because the founder's decision 3 breaks an assumption in the current API.

### The one finding that changes the plan
Today the vertical is the only gate on the pet tools. `requirePetShop` in `internal/httpapi/petshop.go:142` lets a workspace use every `/api/pet/*` route as soon as `workspaces.vertical='pet_shop'`. That includes saving bills, creating customers and pets, and adding quick items to Products. Only sends need the entitlement to be live. The vertical was safe as the gate because `/activate` needs an admin-granted entitlement. `products.IsPillar` already keeps `pet_shop` out of `POST /api/workspace/products`, so a workspace cannot seed it.

Decision 3 says signup sets the vertical but never the entitlement. If we change nothing, any self-signup gets working pet tools, which is the exact "self-activate the dark vertical" finding again. So the gate has to move: **vertical = the look, admin grant = the tools, live grant + live WhatsApp plan = sends.** That is Slice 0.

---

### (a) How web/ learns the vertical
- **Source:** `GET /api/pet/status`. It answers for every workspace and returns vertical, entitlement and live in one call. `GET /api/workspace` has `vertical` but nothing about the grant, so the screen still couldn't choose between "Early access" and the tools.
- **Where it's fetched:** a new `VerticalProvider` mounted once in `Chrome.tsx`'s `Shell`. It is fetched once per full page load, not on every click, and exposes `useVertical()` → `{vertical, granted, live, entitlement, loading}`. It refetches on `entitlements:updated` and a new `vertical:updated` event.
- **Caching and flicker:**
  - The provider writes `localStorage["ss-vertical"]` and sets `<html data-vertical="pet_shop">`.
  - The existing anti-flash script in `web/app/layout.tsx` also reads `ss-vertical` and sets `data-vertical` before first paint. Only render that part when not on a storefront host, and skip `/admin`, `/storefront/`, `/chat/` and `/review/` paths.
  - If nothing is cached, render the standard CRM straight away. Non-pet users never wait on a cold-start request. A pet user sees the standard shell once, on their first load on a new device.
  - Clear the cache on sign-out (`Sidebar.signOut`).
  - If the fetch fails, keep the cached value; with no cache, use the standard CRM.

### (b) Theme scoping
- **Two independent attributes on `<html>`:** `data-theme` (light/dark, unchanged) and `data-vertical`. In `globals.css`, add a block for `[data-vertical="pet_shop"]` and another for `[data-vertical="pet_shop"][data-theme="light"]`. The compound selector beats the plain light-theme rule. These blocks override only tokens:
  - `--brand` = #D83E16 (the AA-safe coral: white-on-coral and coral text on white)
  - `--brand-hover` = #B8320F
  - `--brand-2` and `--brand-gradient` = #FF5B2E → #D83E16
  - `--brand-soft` and `--brand-glow` = coral tints
  - `--bg-sidebar` = ink #16141A
  - The remapped `--color-orange-50…900` ramp. Tailwind v4 utilities read these variables, so every `*-orange-*` class turns coral with no edits at the call sites.
- **#FF5B2E is decoration only**, as on the landing (`site/app/(pets)/pets.css`). The designer must check coral as text on the dark sidebar; I suggest a `--brand-on-dark` token around #FF7A52 for the active nav item.
- **Fonts:** in `web/app/layout.tsx`, declare `Bricolage_Grotesque` and `Plus_Jakarta_Sans` through `next/font/google` with `preload: false` and `variable`. Use them only inside the pet block (body text → Jakarta; h1–h3 → Bricolage). Browsers only download a font when an element uses it, so non-pet users fetch nothing new.
- **Light/dark:** keep the toggle and default to light, matching the white/ink landing. Dark mode gets the coral tokens over the existing dark surfaces. Login and signup in pet mode use coral auth tokens.
- **Paw mark:** port `site/components/pets/BrandMark.tsx` (PawSticker) to `web/components/pets/PawMark.tsx`. web/ and site/ are separate apps, so this copy is acceptable. The sidebar and mobile top bar show "SmartSeller **Pets**".

### (c) Nav model: driven by config, not a fork
- **New `web/lib/nav.ts`:** a `NavKey` union plus `NAV: Record<Vertical, {key, label?, href?}[]>`.
  - **Standard order** is exactly today's order: dashboard, products, orders, customers, connections, website, reviews, whatsapp, instagram, marketing, divider, admin, billing ("Subscriptions"), settings, help. This guarantees a zero-diff render for non-pet workspaces.
  - **Pet order:** today (`/pet`), counter (`/pet/bill`), customers (label "Customers & pets", href `/customers`), reminders (`/pet/reminders`), whatsapp (label "WhatsApp inbox", same section and children), products, orders, divider, admin, billing (label "Billing"), settings, help. Website, Reviews, Connections, Instagram, Marketing and Dashboard are left out of the pet list. Hiding them in the nav is enough; their routes stay behind their own entitlements.
- **`Sidebar.tsx`:** the existing JSX becomes a `renderers: Record<NavKey, (o)=>ReactNode>` map. The whatsapp renderer keeps its botId children and badges. The nav becomes `NAV[vertical].map(...)`. `NavItem`, `NavSection` and `SubNavItem` don't change.
- **`/` in pet mode:** `app/page.tsx` redirects to `/pet`, about 3 lines, keyed on `useVertical()`. The dashboard itself is untouched.
- **Floating Meera / setup-guide stack:** add `/pet/bill` to `isComposerPage` in `web/lib/floating.ts` so it never covers the send bar.

### (d) Signup vertical hint, end to end
1. **Pets landing links:** add `petsSignupHref()` to `site/lib/pets.ts`, returning `${SIGNUP_URL}?products=whatsapp&vertical=pet_shop`, and `petsLoginHref()`, returning `${LOGIN_URL}?vertical=pet_shop`. Swap them into `site/components/pets/{Navbar,HeroSection,PetsPricing,PilotAndFooter,FeatureModal}.tsx`. Leave `tryHref` unchanged for the main site. `pet_shop` never appears in `products=`.
2. **Signup page:** an allow-list in new `web/lib/vertical.ts` (`VERTICALS = ["pet_shop"]`); any other value is ignored. With a valid hint the page shows:
   - the pet look (an `AuthShell` pet variant), copy "SmartSeller Pets" and "Start free";
   - no product picker, with `selected_products: ["whatsapp"]` fixed;
   - `vertical: "pet_shop"` added to Supabase `user_metadata`.
   
   The login page with `?vertical=pet_shop` only changes the look; it writes nothing.
3. **Workspace:** workspaces are auto-created by `requireWorkspace` → `GetOrCreateWorkspace`. Nothing should be read from the JWT there, because user metadata can be edited by the client. Instead a `VerticalBootstrap`, a twin of `ProductBootstrap` (once per user, a flag in localStorage), sees `user_metadata.vertical === "pet_shop"` with `status.vertical === ""` and calls **`POST /api/pet/activate`**.
4. **Backend change to `/activate`:** it becomes "turn on pet mode (the look)":
   - no body, idempotent, no entitlement check;
   - only `'' → 'pet_shop'`, never overwriting another vertical (clinic later), and never clearing one;
   - `can_activate` = `vertical == ""`;
   - turning it off stays admin-only (`PUT /api/admin/workspaces/{id}/vertical {"vertical":""}`).
   
   This keeps one write path and adds no new endpoint. The admin path stays as it is: `/admin/users/<id>` grants `pet_shop` (test or active) plus the existing vertical endpoint.
5. **The entitlement is never granted by signup.** Spoofed metadata gets the look only, because the tools now need the admin grant (Slice 0). ProductBootstrap only seeds pillars (`IsPillar` excludes `pet_shop`), and checkout refuses `coming_soon` SKUs.

### (e) Screen → endpoint map, and the API gaps

**Gate states every pet screen reads from `useVertical()`:**

| State | What the pet screen shows |
|---|---|
| not granted (`entitlement` "" ) | "Early access — awaiting pilot approval" card |
| `canceled` | "Your pilot has ended" card |
| `test` | Tools work, with a banner "Trial — receipts aren't sent yet" |
| `active`, WhatsApp plan not live | Banner "Go live on WhatsApp to send receipts" → `/billing` |

**Screens:**
- **Today `/pet`:**
  - `GET /api/pet/today` gives count, ₹ total, `receipts_failed` (shown as "N receipts didn't go out") and recent bills with receipt chips.
  - A big "New bill" button.
  - The needs-reply count from the existing `dashboardStats`, linking to the inbox.
  - The existing Daily Brief card component, reused.
  - Setup banners from `GET /api/pet/templates` (`features.receipt != ready` → "Turn on WhatsApp receipts") and from `GET /api/workspace` (blank name → `shop_name_missing`).
- **Counter bill `/pet/bill`:**
  - `GET /api/products` for the catalogue and search.
  - Recent and favourite items come from `GET /api/pet/bills`, aggregated on the client. No new endpoint.
  - `GET /customers/lookup` once 10 digits are typed (debounced). It auto-fills the name and offers active pets as chips.
  - `POST /pets` for "+ Pet".
  - `POST /bills` with a uuid `idempotency_key` created per bill. On a network error or 5xx, retry with the same key; keep the pending body plus key in sessionStorage so a reload retries it.
  - `DELETE /bills/{id}` behind an 8-second Undo toast (the server allows 10 s; a 409 `undo_expired` shows "Too late to undo — cancel it in Orders").
  - After `undo_until`, poll `GET /bills/{id}` 2–3 times for the receipt chip.
  - Receipt copy: one map in new `web/lib/petReceipt.ts`, covering every status/reason in PET_API (queued → "Sending receipt…", sent ✓, `whatsapp_not_live`, `opted_out`, `not_indian_mobile`, `template_not_approved`, …). Today and the bill screen both use it.
- **Customers & pets:** a pet section added to the existing `/customers` and `/customers/[phone]` screens, not a duplicate screen (R3).
  - List: pet chips plus a reminders chip, joined by phone from `GET /api/pet/customers`.
  - Profile: a Pets panel using `GET /customers/lookup?phone=`, `PUT /pets/{id}`, `PUT /pets/{id}/status` (In memory / Archive), `PUT …/consent` and `POST …/consent/ask` (409 `outside_window` → "Ask at the counter instead").
- **Reminders `/pet/reminders`:**
  - A consent list: said yes / not asked / opted out of reminders / opted out of WhatsApp.
  - Actions: "Heard yes at counter" and "Ask on WhatsApp".
  - A pack-status card ("Refill reminders: waiting for WhatsApp approval"; Slice 3 fills it in).
  - Per-customer `GET /customers/{id}/scheduled` in a drawer.
- **Settings (pet section, granted only):** `GET/PUT /settings/send-window`, `GET /templates`, `POST /templates/submit`. This is **load-bearing**: no approved `ss_pet_receipt` means no receipts at all.

**API gaps:**

| # | Gap | When |
|---|---|---|
| 1 | Gate move | Slice 0, required |
| 2 | `GET /api/pet/customers` rows lack `reminders` and `whatsapp_opted_out`; add them | Slice 0 |
| 3 | That list only has customers with at least one pet, so a bill-only customer with consent never shows on Reminders. Widen it to "≥1 pet OR ≥1 counter bill" | Slice 0, recommended |
| 4 | No "retry receipt / edit number" endpoint | Deferred; v1 shows the reason plus "Message them from the inbox" |

> **Superseded 2026-12-10 by [PET_TRIAL_PLAN.md](PET_TRIAL_PLAN.md) §8** — the paragraph below is history. Built
> instead: sends need a live `pet_shop` row only (it counts as the WhatsApp plan via `products.Satisfies`); the
> `whatsapp` card keeps the name "WhatsApp AI"; Pets is its own product row with a free trial.

**Founder decision 4, backend:** nothing needed now. The pilot sends need the `pet_shop` grant plus a live WhatsApp plan, and the admin grants `pet_shop`. **Later**, when pet goes self-serve: change `petLive` (petshop.go:161) and the scheduler's `VerticalSKU` check from the `pet_shop` entitlement to "vertical = pet_shop AND a live WhatsApp plan". `pet_shop` then becomes only the pilot/tools flag, or is retired. Billing in pet mode needs a display-name change only: the `whatsapp` card is titled "SmartSeller Pets", the coming-soon cards are hidden, the SKU and checkout don't change. One small thing remains: the Razorpay description string is set by the backend.

### (f)(g) Slices, riskiest first, each one dark or harmless

**S0. Backend gate (backend-engineer; review by code-reviewer, qa-blackbox, security-auditor)**
- Files: `internal/httpapi/petshop.go` (`requirePetShop` needs vertical AND `petActivatable(entitlement)`; `/activate` ungated, `''→pet_shop` only; `petStatusJSON` gains `Granted bool`), `internal/httpapi/petshop_test.go`, `internal/bot/pet_parents_store.go` (gaps 2 and 3), `docs/reference/PET_API.md` (Gating, activation, `/customers` shape).
- Exit:
  - vertical without a grant → every tool route 404s;
  - test/active/past_due → 200;
  - `/activate` without a grant → 200 with the look only;
  - `/activate` never overwrites another vertical;
  - worker and consent-tap tests still green;
  - security PASS;
  - a prod read confirms no `pet_shop` workspace exists without a grant.
- Safe because no UI calls it yet and granted pilots behave the same.

**S1. Shell: vertical, theme, nav (product-designer specs tokens, sidebar and Early-access card → frontend-engineer)**
- New: `web/lib/vertical.ts`, `web/lib/nav.ts`, `web/lib/petApi.ts` (the pet client; don't grow the ~2.4k-line `web/lib/api.ts`), `web/components/VerticalProvider.tsx`, `web/components/pets/PawMark.tsx`, `web/components/pets/EarlyAccess.tsx`, and stubs `web/app/pet/page.tsx`, `web/app/pet/bill/page.tsx`, `web/app/pet/reminders/page.tsx`.
- Modify: `web/app/layout.tsx`, `web/app/globals.css`, `web/components/Chrome.tsx`, `web/components/Sidebar.tsx`, `web/app/page.tsx` (redirect).
- Exit:
  - non-pet workspace pixel-identical (Dashboard, WhatsApp, Billing at 375 and 1280, both themes);
  - an admin-set pet workspace shows the coral shell and pet nav with no flash on reload;
  - no pet font requests for non-pet users (Network tab).

**S2. Counter bill + Today + receipts setup, the core value (designer leads at 375px → frontend-engineer)**
- Files: `web/app/pet/page.tsx`, `web/app/pet/bill/page.tsx`, `web/components/pets/{CustomerLookup,PetChips,BillLines,SendBar,UndoToast,ReceiptChip,PetSettingsCard}.tsx`, `web/lib/petReceipt.ts`, `web/lib/floating.ts`, `web/app/settings/page.tsx` (pet section slot).
- Exit:
  - a returning customer is billed in ≤ 30 s and 4 taps on a 375px phone;
  - a double-tap or retry gives exactly one bill;
  - Undo works within 8 s;
  - each receipt reason shows its copy;
  - each bill appears once in Orders;
  - the template pack is submitted from Settings.

**S3. Customers & pets + Reminders consent (frontend-engineer; backend only if gap 3 slipped)**
- Files: `web/app/customers/page.tsx`, `web/app/customers/[phone]/page.tsx` (pet slots gated on `isPet`), `web/components/pets/{PetPanel,PetForm,ConsentChip}.tsx`, `web/app/pet/reminders/page.tsx`.
- Exit:
  - non-pet `/customers` unchanged;
  - `consent_locked`, `outside_window` and `rate_limited` each give a clear message;
  - In memory hides the pet from the bill picker.

**S4. Public entry: signup hint, site links, billing relabel, Meera, help (frontend-engineer on web/ and site/; backend-engineer for Meera; security-auditor because the auth/signup path changes)**
- Files:
  - `web/app/signup/page.tsx`, `web/app/login/page.tsx`, `web/components/AuthShell.tsx`, new `web/components/VerticalBootstrap.tsx` (mounted next to ProductBootstrap in Chrome);
  - `web/app/billing/page.tsx` plus a display-name helper in `web/lib/products.ts`;
  - `site/lib/pets.ts` and the 5 pets components listed in (d);
  - `internal/assistant/kb.md` (pet section) and `internal/assistant/assistant.go:297` (add `/pet`, `/pet/bill`, `/pet/reminders` to the allowed links, with a test);
  - `web/lib/help/pet-shop.tsx` plus `web/lib/help/index.ts`.
- Exit:
  - a fresh signup from pets.smartseller.in lands in pet mode with a WhatsApp `test` entitlement and **no `pet_shop` row** (DB check);
  - pet tools show Early access;
  - the WhatsApp bot setup works as today;
  - editing metadata gives the look only;
  - the main site's signup links are unchanged.

**Hand-off order:** S0 backend → S1 designer then frontend → S2 designer then frontend → S3 frontend → S4 frontend, site and backend (Meera) in parallel. Review gate on every slice: code-reviewer + qa-blackbox; security-auditor on S0 and S4.

**Deferred:**
- Grooming and care reminders (Slices 4–5 of PETSHOP_PLAN)
- Retry receipt / edit number
- Laptop keyboard shortcuts
- A self-serve "switch back to standard CRM" (admin can reset)
- An admin "Pet mode" chip on `/admin/users`
- A pets-branded Razorpay description
- Self-serve pet pricing (the `petLive` change above)

### (h) Risks
- **Regression for existing users:** the nav refactor is the main exposure. The standard config must reproduce today's order exactly, checked with screenshot diffs. The head script must never stamp storefronts or admin. One extra `/api/pet/status` request per page load for everyone is acceptable. The data-derived `SetupGuide` checklist may suggest website steps in pet mode; the designer should check it.
- **Meera:** `kb.md` needs a pet section (pet mode, the counter flow, receipt reasons, the 24-hour consent rule, Early access meaning admin approval, no medical advice), and the link allow-list needs updating. Otherwise Meera describes menus pet owners can't see.
- **Help docs:** add a "Pet shop" article set (counter bill, receipts and what each reason means, reminders consent, In memory).
- **Mobile counter at 375px is the make-or-break:**
  - one column; a sticky bottom bar with total plus a 56px "Send bill to 98200 12345" button that reads the number back;
  - `inputmode="tel"` on the number field;
  - 44px quantity steppers;
  - recent-item chips above the search;
  - the Undo toast sits above the bar;
  - no Meera pill over the bar;
  - the existing 16px input rule stops iOS zoom;
  - retry-safe saving with the same idempotency key.
- **Contrast:** coral on dark and the sidebar active state need an AA check.

**Production safety:**
- Live bot, connected businesses' bots and webhook: no change to the processor or reply path. The `pet:` tap routing is unchanged; it still only fires on replies to our own messages.
- Storefront: untouched, and the head script is excluded there.
- Real sends: still need a live grant plus a live WhatsApp plan, and the worker re-checks at send time.
- Non-pet CRM: zero change, enforced by S1's exit criteria.


---
## Appendix B — Product design spec (verbatim; rulings above override)

# Pet mode for the SmartSeller CRM: design spec
Dev-flow `petshop-v1`, ticket e5f958bc. Product Designer, scope stage. I only read code; nothing was edited.

**What I read:** the CRM shell (`web/components/Chrome.tsx`, `Sidebar.tsx`, `AuthShell.tsx`, `Logo.tsx`, `lib/floating.ts`, `web/app/layout.tsx`, `globals.css`), the dashboard (`app/page.tsx`), the orders page (`app/orders/page.tsx` source badges), billing (`app/billing/page.tsx`, `components/billing/MySubscription.tsx`), login and signup, and `lib/api.ts` (`Product`, `formatINR`). I also read the pets visual source (`site/app/(pets)/pets.css`, `site/components/pets/BrandMark.tsx` and `Icons.tsx`, `site/lib/pets.ts`), the scratchpad v2 screenshots, `docs/reference/PET_API.md` and `docs/plans/PETSHOP_PLAN.md` §2, §5 and §5b.

**What I did not run:** the dev server. The shell sits behind AuthGuard, and the token and structure findings came straight from the code. All contrast ratios below were computed (WCAG formula), not estimated.

---

## 0. Six findings that change the brief (please read first)

1. **#D83E16 fails AA on the CRM's warm and tinted surfaces.**
   - On white it passes: 4.55.
   - It fails as text on #FAF7F2 (4.25), on #FFF0EC (4.10) and on #EFEAE1 (3.79).
   - The CRM puts `var(--brand)` text on `--bg-app` and on `--brand-soft` everywhere (active sub-nav, badges, links). A plain token swap to #D83E16 therefore fails AA on the shared screens.
   - **Recommendation:** use **#C93812** as pet `--brand` in the CRM: 5.18 on white, 4.84 on #FAF7F2, 4.66 on #FFF0EC, and white text on it is 5.18. It is visually almost the same coral.
   - The landing keeps #D83E16. **Founder to confirm.**
   - The fallback (keep #D83E16 and add a `--brand-fg` #B8320F text token) needs every shared `color: var(--brand)` call site changed. That is not a token-only swap.
2. **Dark mode cannot be AA with one brand token.**
   - A coral that carries white text needs luminance ≤ 0.183.
   - A coral that reads as text on a warm-dark card needs luminance ≥ 0.229.
   - No single value meets both. So in v1, **pet mode is light-only** (§1.4).
3. **`GET /api/pet/customers` lists only customers with ≥1 pet.** A counter customer billed without a pet never shows up in "Customers & pets". **Backend ask:** list customers with ≥1 pet **or** ≥1 counter bill.
4. **There is no per-customer bill history.** `GET /bills` has no customer filter. **Backend ask:** add `GET /bills?customer_id=`.
5. **Today and Reminders can't show what the brief asks for yet.**
   - `/today` has `receipts_failed` but no sent count and no reasons breakdown.
   - The `GET /customers` list items have no `reminders` or `whatsapp_opted_out`, so a workspace-wide consent overview is impossible.
   - **Backend ask:** add `receipts_sent`, `receipts_on_the_way` and `receipts_not_out: {reason: n}` to `/today`, and `reminders` + `whatsapp_opted_out` to `/customers` items.
   - Interim UI is specified for both.
6. **Product prices are free strings** (`Product.price?: string`). The pre-send total must parse them, and the server's parse may differ.
   - **Backend ask:** expose `price_paise` on products, or add a `POST /bills/preview` with no write.
   - Interim: a strict client parse, `^₹?\s?[\d,]+(\.\d{1,2})?$`. Anything else shows as "Set price" and is sent as `unit_price_paise`. After Send, the server's `total` always replaces the estimate.

Smaller notes:
- The API says to show an **8 s** Undo against a 10 s server window. The brief said 10 s. I spec 8 s visible.
- The CRM accent is now Indigo, not orange. `globals.css` remaps `orange-*` to indigo, and pet mode overrides those same variables.
- `site/lib/pets.ts` signup links need a cosmetic `&from=pets` (§8). That is a site change.

---

## 1. Pet theme tokens

### 1.1 Mechanism (extend the existing system; no parallel one)

**Where the attribute lives**
- `<html data-vertical="pet">` sits beside the existing `data-theme`.
- Pet values go in `globals.css` under `[data-vertical="pet"]`, written after the `[data-theme="light"]` block so they win.
- The core CSS stays byte-identical for non-pet workspaces.

**When it is set**
- When `GET /api/pet/status` returns `vertical === "pet_shop"`.
- Also in the "awaiting approval" case, which comes from the pets hint (§3.6).

**Anti-flash**
- The existing head script in `layout.tsx` also reads `localStorage['od-vertical']`, plus `od-vertical-hint` on auth pages.
- If the value is `pet`, it sets `data-vertical="pet"` and forces `data-theme="light"` before first paint.
- The real status call re-confirms and clears it if wrong.

**Orange ramp remap.** Many call sites use `*-orange-*`. Remap under `[data-vertical=pet]`:

| Var | Value |
|---|---|
| `--color-orange-50` | #FFF8F5 |
| `100` | #FFF0EC |
| `200` | #FFD9CC |
| `300` | #FFB49C |
| `400` | #FF5B2E (decorative only) |
| `500` | #C93812 |
| `600` | #B8320F |
| `700` | #9E2A0C |
| `800` | #84230A |
| `900` | #6A1C08 |

Frontend: grep `text-orange-400` / `text-orange-300` on light surfaces. Those would fail AA and should move to 600.

### 1.2 Light (pet) values

| Token | Core light | Pet | Contrast checks |
|---|---|---|---|
| `--bg-sidebar` | #0C0A16 | **#16141A** ink | |
| `--bg-app` | #f6f5fb | **#FAF7F2** warm | ink 17.1 |
| `--bg-card` | #fff | #FFFFFF | |
| `--bg-card-alt` | #faf9fd | **#FAF7F2** | |
| `--bg-hover` | #f1eefb | **#F3EEE6** | |
| `--border` / `--border-soft` | | **#E6DFD3** / **#EFECE6** | |
| `--text-primary` | #3A4047 | **#16141A** | 17.1 on #FAF7F2 |
| `--text-secondary` | | **#5C5866** | 6.46 on #FAF7F2 |
| `--text-muted` | #8a929b (fails AA) | **#6B6575** | 5.25 on #FAF7F2, 5.61 on white |
| `--brand` | #5448D9 | **#C93812** (see §0.1) | 5.18 / 4.84 / 4.66; white on it 5.18 |
| `--brand-hover` | | **#B8320F** | white 6.0 |
| `--brand-2` | | #FF5B2E (decorative fills only) | |
| `--brand-soft` | | **#FFF0EC** | |
| `--brand-glow` | | rgba(216,62,22,.18) | |
| `--brand-gradient` | indigo→violet | **linear-gradient(135deg,#16141A,#312D38)** | white on ink 17+ |
| `--slate` | | #16141A | |
| `--input-bg` / `--input-border` | | #FFFFFF / **#8F8778** | border 3.56 (1.4.11) |
| `--warn` / soft / border | | **#9E5B00** / #FFF5D6 / #FFE18D | 4.88 |
| `--success` / soft / border | | **#0B7A43** / #E8FAF0 / #A7EBC7 | 4.99 |
| `--info` / soft / border | | **#4C2EC4** violet / #F2EEFF / #DCD2FF | 7.39 |
| `--danger` / soft / border | | **#C01F2F** crimson / #FDF0F1 / rgba(192,31,47,.22) | 6.04 / 5.44 |
| `--live-green`, `--emerald` | | #12B76A (dots only) | |
| `--wa-green`, `--wa-chat-*` | | unchanged (they are WhatsApp's colours, not ours) | |

Notes on the table:
- **`--brand-gradient`.** The landing's dark featured card is the reference. Coral gradients with white text fail (white on #FF5B2E is 3.09). So the All-Access-style banners and Daily Brief hero become ink cards with a gold badge.
- **Danger vs coral.** Danger is a crimson that sits apart from coral. Every error also carries an icon and a word. Coral is never used to mean "error".
- **New sidebar tokens.** Add `--nav-fg` #B8B2C0 (8.85 on ink), `--nav-fg-active` #16141A, `--nav-bg-active` #FAF7F2, `--nav-icon-active` (`--brand`, a non-text icon at 3:1) and `--nav-coral-on-ink` #FF7A52 (7.1).
  - Default each to the current inline values so core stays identical.
  - This is the only Sidebar refactor: the inline `var(--brand)` / `var(--brand-soft)` in NavItem/SubNavItem/NavGroup move to these tokens.
- **New radius tokens.** `--radius-card: 24px` (pet) vs the current 16px rounded-2xl. `--radius-control: 9999px` for primary pills.
  - Apply them only on the new pet screens.
  - Shared screens keep their own radii (token swap only).

### 1.3 Type

**Font loading.** In `web/app/layout.tsx`, load Bricolage Grotesque (`axes:["opsz"]`), Plus Jakarta Sans and JetBrains Mono (500/600) through `next/font` with **`preload:false`**. This mirrors `site/app/(pets)/layout.tsx`. The browser only downloads a face when a pet page uses it, so core users pay nothing.

**Pet CSS:**
- `[data-vertical=pet] body { font-family: var(--font-pet-body) }`
- `h1, h2` and stat numbers use `--font-pet-display` with `letter-spacing: -0.03em` and `font-optical-sizing: auto`.
- `h3` and smaller use Jakarta 700.
- New utility `.pet-mono`: JetBrains Mono 11px, 600 weight, uppercase, `tracking 0.12em`. Use it for eyebrows, bill numbers, timestamps and chip labels.
- Money uses `font-variant-numeric: tabular-nums`.

**Scale:**

| Use | Spec |
|---|---|
| Page H1 | 24 (375) / 28 (768) / 32 (1280), Bricolage 700 |
| Section H2 | 18 / 20 |
| Stat value | 28 / 32 Bricolage |
| Bill total | 24 (375 bar) / 32 (ticket panel) |
| Body | 14 (rows) / 15 (helper) |
| Inputs | 16 minimum (the iOS-zoom rule already exists) |
| Counter phone field | 18 |

### 1.4 Dark

**v1: pet mode is light-only.**
- The head script forces `data-theme="light"` while `data-vertical="pet"`.
- The sidebar theme toggle is hidden in pet mode.
- The user's saved `od-theme` is **not overwritten**. If the workspace stops being a pet shop, their dark choice comes back.

**Why:**
- Single-token AA is impossible in dark (§0.2).
- The landing is light-only.
- Counters are bright places.

Copy (Settings → Appearance, pet mode only): *"SmartSeller Pets uses the light look so bills and prices stay easy to read at the counter."*

### 1.5 Focus

- Keep `*:focus-visible { outline: 2px solid var(--brand); outline-offset: 2px }`: 5.18 vs white and 4.84 vs #FAF7F2, both ≥ 3:1.
- In the ink sidebar and on ink cards: `[data-vertical=pet] .on-ink :focus-visible { outline-color: #FF7A52 }` (7.3).
- On coral-filled buttons, the 2px offset ring shows against the page.
- Inputs: 2px `--brand` ring **plus** the border turns `--brand`. Never rely on a colour change alone.
- Tap targets ≥ 44px everywhere. Counter controls are 48–56px.

---

## 2. The shell in pet mode

### 2.1 Structure (reuse)

- Same `Chrome` → `SidebarProvider` → `Shell` → `Sidebar` + `MobileTopBar`.
- Add a `PetModeProvider`, inside AuthGuard, that exposes `{ isPet, status, refresh }` from `GET /api/pet/status`.
- `Sidebar.tsx` gets a `petNav` branch, not a new sidebar.
- `MobileTopBar` gets the brand from the provider.

### 2.2 Brand lockup

- Port `WaggingMascot` and `PawSticker` to `web/components/pets/PetMark.tsx`. The coral-deep tile has a gold corner dot and a white paw. They are copies, because site/ and web/ are separate projects.
- Wordmark: "SmartSeller" in white, plus "Pets" in #FF7A52, Bricolage 700 at 16px, on ink.
- Collapsed sidebar (76px): tile only.
- The wag is hover-only and switched off under `prefers-reduced-motion`.

### 2.3 Menu (fixed order, founder list)

Mono section labels (#9A93A3 on ink, 10.5px) group the items:

| Group | Item | Route | Icon (Lucide, stroke 2, 18px; port into `web/components/pets/PetIcons.tsx` like site `Icons.tsx`) | Badge |
|---|---|---|---|---|
| COUNTER | Today | `/` (pet home) | `sun` | |
| | Counter bill | `/pet/bill` | `receipt` | |
| | Customers & pets | `/pet/customers` | `paw-print` | |
| | Reminders | `/pet/reminders` | `bell` | mono "SOON" chip (ink-2 bg, #B8B2C0) |
| WHATSAPP | WhatsApp inbox | group | existing WhatsApp glyph | needs-reply count (coral #C93812 fill, white 11px bold); hot-lead dot uses `--danger` |
| SHOP | Products | `/products` | `package` | |
| | Orders | `/orders` | `shopping-bag` | |
| (bottom) | Billing | `/billing` | `credit-card` | |
| | Settings | `/settings` | `settings` | |
| | Help | `/help` | `circle-help` | |

**WhatsApp inbox group.** Sub-items in this order: Conversations (badge) · Overview · Teach your bot · Configuration · Test chat · Broadcasts. With no bot: "Set up your bot". Config stays reachable; the inbox comes first.

**Hidden in pet mode:** Dashboard (Today replaces it), generic Customers, Connections, Website, Reviews, Instagram, Marketing.
- The generic `/customers` stays reachable from a link on Customers & pets.
- The Admin Panel link stays for admins.

**Item states:**
- Idle: `--nav-fg`, transparent.
- Hover: rgba(255,255,255,.06) bg with white text.
- **Active:** cream pill (`#FAF7F2` bg, ink text, 600 weight, coral icon), rounded-xl. This echoes the landing's segmented ink/cream control.
- Focus: #FF7A52 ring.
- Locked: the existing lock icon, 60% text; the item links to Today, which explains why.
- In the awaiting-approval state, Counter bill, Customers & pets and Reminders show as locked.

**Bottom of nav:** the primary CTA is **"+ New bill"**, a coral pill 44px tall, full width (icon-only when collapsed). It replaces the "Set up your bot" slot, which moves into the WhatsApp group.

### 2.4 Mobile drawer (below lg, so 375 and 768)

**Top bar:**
- Ink, 56px.
- Left: a 44px hamburger, then the paw tile (28px) and "SmartSeller **Pets**".
- Right: a compact **"New bill"** coral pill (44px tall, receipt icon + label; icon-only under 360px). Hidden on `/pet/bill`.

**Drawer:**
- The same sidebar at w-72 with the existing backdrop.
- It closes on navigation and on Esc, traps focus, and returns focus to the hamburger.

**Floating buttons:**
- Add `/pet/bill` to `isComposerPage()` in `lib/floating.ts`. The bill's bottom bar owns that edge, so Meera and the Setup pill dock at the top.
- Other `/pet/*` pages keep the existing `pb-20` stack.
- No extra sticky New-bill bar: the top-bar button covers the plan's "sticky + New bill on every pet screen" and avoids a three-layer bottom stack with Meera.

---

## 3. Today (`/` in pet mode)

### 3.1 Data

- `GET /api/pet/today`, plus `GET /api/stats` for needs-reply and hot leads, plus status from the provider.
- Refresh on window focus, every 60 s while visible, and right after a bill is sent.

### 3.2 Layout

**375** (single column, 16px gutters):
1. Eyebrow: `.pet-mono` "TODAY · TUE 9 DEC" (IST).
2. H1: "Today". The subline is the shop name when set.
3. Stat tiles in a 2-col grid; the third tile is full width:
   - **Bills**: `bills_count`.
   - **Sales**: the `total` string.
   - **Receipts**: "All on their way", or "**1 didn't go out**" in a warn chip.
4. "Receipts that didn't go out" card (only if `receipts_failed > 0`).
5. Recent bills.
6. WhatsApp card.
7. Reminders card.

**768:**
- The three stat tiles sit in one row.
- The rest stays single column, max-w 720 centred.

**1280** (12-col grid, container max 1200, 32px gutters):
- Top row: H1 left, **New bill** coral pill right.
- Stat row: 3 tiles.
- Main column (8 cols): receipts-not-out, then recent bills.
- Side column (4 cols): WhatsApp, Reminders, Pet tools status.

### 3.3 Components

**Stat tile**
- White card, `--border`, 24px radius, 20px padding.
- Mono label, then a Bricolage value at 28/32.
- Optional one-line foot in `--text-muted`.

**Receipts that didn't go out**
- Rows come from `recent_bills` where the receipt is not on its way.
- Each row: name or number, total, then the reason copy (§4.6) with its fix link. For example "Add shop name" → `/settings`, or "Go live" → `/billing`.
- If `bills_count > 20`, add the foot "From your last 20 bills." This stays until the backend ask in §0.5 lands.

**Recent bills row** (64px)
- Left: mono time "10:44 AM".
- Middle: customer name or phone, then "3 items · Cash" in secondary text.
- Right: total (tabular), then the receipt chip below it.
- Voided bills show a strike-through total with an "Undone" chip.
- Tap opens a bill sheet: lines, total, payment, receipt state + reason, "Open in Orders".

**WhatsApp card**
- "**N chats need a reply**" (from stats) and a hot-lead line if there are any. Button: "Open inbox".
- No bot: "Set up WhatsApp so SmartSeller can answer customers." → `/setup`.

**Reminders card** (placeholder until Slice 3)
- Bell icon, "Reminders" and a "Coming soon" StatusPill.
- Body: "Refill, grooming and vaccination reminders will show here. They go only to customers who said yes."
- Link: "See who said yes" → `/pet/reminders`.

**Pet tools status (side column)**
- A StatusPill row plus one line. Shown only when something needs attention (test/not-live).

### 3.4 States

| State | Treatment |
|---|---|
| Loading | Skeleton tiles: 3 `.skeleton-line` blocks with fixed heights, then 4 row skeletons. Never a "₹0" or "0" placeholder (the landing's never-₹0 rule). |
| Empty day | Tiles show 0 and "₹0" (real values). Recent bills shows: "No bills yet today. Your first bill shows up here." CTA "New bill". |
| `/today` error | `Alert` danger inline: "Couldn't load today's bills. Check your internet and try again." Button "Try again". The rest of the page (WhatsApp card) still renders. |
| Stats error | The WhatsApp card shows "Couldn't load chats." with a retry link. |

### 3.5 Pet tools banners (from `/status`)

| Status | Banner (top of Today, `Alert` tone) |
|---|---|
| pet_shop, `active` / `past_due` (`live`) | none (`past_due` is already covered by the existing RenewBanner) |
| pet_shop, `test` | warn: "**Trial mode.** Bills save and customers are added, but receipts don't go on WhatsApp yet. We'll switch on sending when your pilot starts." |
| pet_shop, `""` / `canceled` | warn: "Pet tools are paused. Bills still save, but receipts won't go out. Talk to us to turn them back on." Link: support mailto. |

### 3.6 Early access: awaiting pilot approval

This applies when the pets hint is present but `vertical` isn't `pet_shop`.
- If `can_activate` is true: show the card "**Your pet tools are ready.**" with the button **"Turn on pet tools"** (`POST /activate`, spinner). On 403: "We couldn't turn them on yet — we'll email you when your pilot is approved."
- If `can_activate` is false: Today becomes a full-width card on the warm canvas:
  - Mono eyebrow "EARLY ACCESS".
  - H1 "Awaiting pilot approval".
  - Body: "Pet profiles, counter bills on WhatsApp and reminders are in early access. We switch them on shop by shop."
  - Three status rows using the landing pills: ● Live today: WhatsApp replies · ● Early access: pet-shop tools · ● Coming later: clinics.
  - Primary button: "Set up WhatsApp" (→ `/setup`, or bot overview if a bot exists).
  - Secondary: "Join the pilot" (the same mailto as `PILOT_MAILTO`).
- No dates, no counts, no promises.

---

## 4. Counter bill (`/pet/bill`): the key screen

### 4.1 Model

One screen, one scroll. The four zones are Customer, Items, Payment and Reminders, and they can be filled in any order. Send is gated on: a usable phone, ≥ 1 line, every line priced.

### 4.2 Layout at 375

```
┌ ink top bar ───────────────────────────────┐
│ ☰  🐾 SmartSeller Pets                      │
├────────────────────────────────────────────┤
│ NEW BILL (mono)          Receipt, not a GST │
│ H1 "Counter bill"                 invoice   │
│ ┌ Customer ─────────────────────────────┐  │
│ │ [+91 | 98200 12345        ⟳ ]  56px   │  │
│ │ Asha · returning customer             │  │
│ │ For: (🐕 Bruno ✓) (🐈 Coco) (+ Pet)    │  │
│ │ Reminders: On · they tapped Yes 6 Dec │  │
│ └───────────────────────────────────────┘  │
│ ┌ Items ────────────────────────────────┐  │
│ │ Royal Canin 10 kg     [−] 2 [+] ₹6,400│  │
│ │ ₹3,200 each · Bruno          (edit ›) │  │
│ │ Chew toy (quick)      [−] 1 [+]  ₹199 │  │
│ │ [🔍 Search products ] [+ Quick item]  │  │
│ │ Recent on this phone / All products   │  │
│ │ Dog food 3kg ........ ₹1,150  [ + ]   │  │
│ │ Litter 5kg .......... Set price [ + ] │  │
│ └───────────────────────────────────────┘  │
│ Payment  [ Cash ✓ ][  UPI  ][ Due ]  48px  │
│ ☐ Customer said yes to WhatsApp reminders  │
│   Only tick if they said yes just now.     │
│ Receipt in English · Change                │
│            (spacer = bar height)           │
├─ sticky bottom bar (safe-area) ────────────┤
│ TOTAL  ₹6,599      [ Send bill  ➤ ]  52px  │
│ 3 items            to 98200 12345          │
└────────────────────────────────────────────┘
```

**Bottom bar**
- White, a top border `--border`, and the shadow `pet-shadow-float`.
- Left: mono "TOTAL", the total (Bricolage 24, tabular) and "N items".
- Right: Send, flex-1, min 52px. The label is "Send bill"; the sublabel is the read-back number "to 98200 12345". This covers the plan's "Send to 98xxx?" check with no extra tap.
- When disabled, one hint line above the bar says what's missing, in this priority:
  1. "Add the customer's phone number"
  2. "Add at least one item"
  3. "Set a price for 1 item"

### 4.3 Layout at 768 and 1280

**768 (tablet at the counter)** is two columns:
- Left `1fr`: the Items picker (search, quick item, product list as rows).
- Right 340px **ticket panel**, sticky, full height: Customer, then lines, then Payment, then Reminders, then the total and Send at the panel's bottom.
- No page-level bottom bar.

**1280** has the same split, with these changes:
- The picker is a grid of product tiles (min 150px, 3–4 cols): name (2-line clamp), price, and a qty badge when the item is in the bill. Tiles are 88px tall and the whole tile is the button.
- The ticket panel is 400px.
- Keyboard hint row (mono, muted): `/` search · `Enter` add · `Ctrl+Enter` send · `U` undo.

### 4.4 Customer zone

**Phone field**
- `type=tel`, `inputmode=numeric`, 56px tall, 18px font, with a fixed "+91" adornment.
- Accepts any Indian format and shows it grouped as "98200 12345".
- Lookup fires 300 ms after ≥10 digits.

**Lookup results**
- **Found:** "Name · returning customer", then pet chips and the consent line. The name is read-only, with a small "Not them? Clear" link.
- **Not found:** "New customer" plus an optional **Name** field (≤80, placeholder "Customer name (optional)").
- **400 `invalid`:** inline danger "That number doesn't look right. Check it and try again."
- **Lookup network error:** muted "Couldn't look up this number. You can still send the bill." The lookup must not block billing.

**Pet chips** ("For:")
- Only `status=active` pets, each with a species icon (dog / cat / paw-print).
- Selecting one applies it to every line by default; per-line overrides live in the line sheet.
- If the customer has exactly one active pet, it is pre-selected and visibly ticked; one tap clears it.
- With two or more pets, nothing is pre-selected.

**"+ Pet" sheet** (`POST /pets`, using `phone` + `customer_name` for a new customer)
- Name: required, ≤80.
- Species: segmented Dog / Cat / Other.
- Breed: optional, ≤80.
- Birthday: optional, a date with max = today.
- Save adds the chip and selects it.
- Errors show inline with the server's safe `error` text.

**Customer flags**
- `whatsapp_opted_out`: warn row "Opted out of WhatsApp — the bill will save, but no receipt will go."
- Reminders line: see §4.8.

### 4.5 Items zone

**Product list**
- Source: `GET /api/products`, active only.
- Order: "Recent on this phone" (the last 12 used, kept in localStorage), then all products A–Z.
- Search filters client-side by name.
- Rows: 56px at 375, with a `+` button. Tapping the row also adds the item. A second tap increments; the qty badge pulses (no motion under reduced-motion).

**Lines**
- Stepper `−`/`+` buttons are 44×44, with the qty in between.
- At qty 1, `−` turns into a trash icon. Remove is undoable only by re-adding (no confirm, since the cost is low).

**Line sheet** (tap the line)
- Qty: 1–999.
- "Price for this bill": ₹, decimal keypad. Helper: "Changes this bill only. Your product price stays the same." `0` shows as "Free".
- Pet: picker or "None".
- Remove.

**Unpriceable products** (price string doesn't parse, or the item has variants) show "Set price" and open the line sheet on add.

**Quick item sheet**
- Name (≤80; `<` `>` and control characters stripped on input), Price (> 0, ≤ ₹10,00,000), Qty.
- Foot: "Saved to your Products for next time."
- After 10 new quick items on one bill, the button disables with "Up to 10 new items per bill."

**Limits:**
- 50 lines. After that, add is disabled with "A bill can have up to 50 items."
- A switched-off product is refused (400). Show: "This product is switched off in Products. Turn it on or use a quick item."

### 4.6 Payment, language and totals

**Payment** is a segmented control with three 48px buttons: **Cash** · **UPI** · **Due**.
- Due helper: "Saved as unpaid."
- Default is the last one used on this device (Cash the first time). It is always visibly selected next to Send.

**Receipt language:** "Receipt in English · Change" toggles English/Hinglish (remembered per device; sent as `language`).

**Totals:** the pre-send total is the one place the client formats paise (`formatINR`). After the response, only server strings (`total`, `line_total`) are shown.

### 4.7 Send, Undo and receipt state

1. **Press Send.**
   - A synchronous ref guard (not React state alone) blocks re-entry.
   - The button shows a spinner and "Saving…".
   - The whole form gets `inert`.
   - The same guard covers Ctrl+Enter.
2. **On 201, or 200 with `replayed:true`:** the form resets at once for the next customer and gets a new idempotency key. Then the **bill toast** appears:
   - Position: above the bottom bar at 375 (full width minus 16px); bottom-right of the ticket panel at ≥768.
   - `role=status`, `aria-live=polite`.
   - Line 1: ✓ "Bill #5A1B2C3D saved · ₹9,998.50"
   - Line 2: the receipt state: "Receipt goes on WhatsApp in a few seconds". If `not_queued`, the reason copy and fix link instead.
   - **Undo** button: 44px, with a ring countdown from **8 s**, computed from `undo_until − 2 s` against the device clock.
   - Replay copy: "This bill was already saved."
3. **Undo.**
   - `DELETE /bills/{id}`.
   - Toast: "Bill undone. Nothing was sent."
   - If the form is still empty, the lines, customer and payment are **restored into the form** so the owner can fix and resend, under a new key.
   - **409 `undo_expired`:** "Too late to undo — the receipt is already on its way. You can cancel the bill in Orders."
4. **After the Undo window.**
   - The toast becomes a receipt-state chip.
   - Poll `GET /bills/{id}` at `undo_until + 2 s`, then every 5 s until a terminal state or 60 s.
   - When `sent`: the toast auto-hides after 4 s.
   - Failure states stay until dismissed.
   - The last 5 bills of the session stay as a compact strip under the H1 ("Just now: #5A1B… ₹9,998.50 · Sent").
5. **Network failure, timeout or 5xx** (outcome unknown).
   - The form stays **locked**, keeping the same key.
   - Bar: "Couldn't reach SmartSeller. Your bill is safe to retry." with the primary button **"Try again"** (same key).
   - Secondary: "Edit bill", which opens a confirm: "If the first try went through, editing makes a second bill. Check Today first." with the options "Check Today" / "Edit anyway". Edit anyway uses a new key.
6. **4xx** (`invalid`, `pet_not_found`, `request_too_large`). Nothing was written.
   - Show the server `error` inline next to the field or line it refers to, with a summary in the bar.
   - The form unlocks, and the key regenerates on the next edit.
   - `pet_not_found` copy: "That pet isn't active for this customer any more. Pick again."

**Receipt chip labels** (always icon + word, never colour alone):

| Status | Label | Tone |
|---|---|---|
| queued | On its way | neutral |
| sending | Sending | neutral |
| sent | Sent | success, ✓✓ |
| delayed | Delayed | warn |
| failed | Didn't go out | danger |
| cancelled | Not sent | neutral |
| not_queued | Not sent | warn |

**Receipt reason copy.** Single source is `web/lib/pets/receipt.ts`. Every line ends with the reassurance that the bill is saved, unless noted.

| reason | Copy | Action |
|---|---|---|
| phone_throttle | "This number already got 5 receipts today, so we didn't send another. Bill saved." | none |
| receipt_cap | "Your shop has sent 500 receipts today — that's the daily limit. Bill saved. Receipts start again tomorrow." | none |
| opted_out | "This customer has stopped WhatsApp messages from your shop. Bill saved, no receipt sent." | none |
| not_indian_mobile | "Receipts go only to Indian mobile numbers (10 digits starting with 6–9). Bill saved." | "Check number" (focuses the phone on the next bill) |
| shop_name_missing | "Add your shop name so receipts can go out. Bill saved." | "Add shop name" → /settings |
| whatsapp_not_live | "WhatsApp isn't live on your account yet, so no receipt went. Bill saved." | "Go live" → /billing |
| quota_exhausted | "This month's WhatsApp messages are used up. Bill saved." | "Add messages" → /billing |
| pet_shop_not_live | "Receipts start once your pet tools are switched on. Bill saved." | none |
| whatsapp_not_connected | "Connect your WhatsApp number to send receipts. Bill saved." | "Connect WhatsApp" → /setup |
| template_not_approved | "WhatsApp is still approving your receipt message. Bill saved." | none |
| delayed (+ `check_failed`) | "Receipt is taking a little longer. We'll try again at {h:mm a}." | none |
| bill_voided | "This bill was undone, so no receipt was sent." | none |
| quota_blocked | "Messages ran out before this receipt could go. Bill saved." | "Add messages" |
| meta_131049 | "WhatsApp held this receipt back — it limits business messages to one person. Bill saved." | none |
| receipt_stale | "Couldn't send within 6 hours, so we didn't send it late. Bill saved." | none |
| delivery_failed | "WhatsApp couldn't deliver this receipt. Check the number with the customer." | none |
| send_failed / unknown | "The receipt didn't go out. Bill saved." | none |

### 4.8 Reminders consent row (`counter_verbal`)

- The checkbox is **never pre-ticked**. The box is 24px inside a 48px row.
- Label: "Customer said yes to WhatsApp reminders". Helper: "Only tick this if they said yes just now. They can stop any time."
- States by lookup:

| Lookup result | Row shows |
|---|---|
| granted | Row hidden. Customer line reads "Reminders: On · they tapped Yes on 6 Dec" (or "· you noted a yes on 6 Dec"). |
| revoked by `customer_tap` / `stop_keyword` (**locked**) | Disabled row with a lock icon: "They stopped reminders themselves. Only they can turn them back on." |
| revoked by `owner` | Checkbox available. |
| whatsapp_opted_out | Row hidden (covered by the opt-out warning). |

- Response `reminders_consent: "locked_by_customer"`: the toast adds "They stopped reminders themselves, so we didn't turn them on."
- Response `reminders_consent: "granted"`: the toast adds "Reminders: on".

### 4.9 Bill-screen states

| State | Treatment |
|---|---|
| Products loading | 6 row skeletons; the phone field is usable straight away. |
| No products | "No products yet. Add a quick item to bill now — it's saved to Products for next time." with a big Quick item button. |
| Products error | "Couldn't load your products. You can still add quick items." with retry. |
| Not a pet shop or awaiting approval | The route shows the §3.6 card. |
| Trial (`test`) | Banner under the H1: "Trial mode — bills save, receipts don't go out yet." |

---

## 5. Customers & pets

### 5.1 List (`/pet/customers`)

- Header: H1 "Customers & pets". Actions: "Add pet parent" (sheet: phone, name, first pet) and the link "All WhatsApp contacts →" (/customers).
- Search: name, phone or pet name, client-side over ≤200.
- Filter chips: All · Reminders on · Not asked · Opted out. These need the backend fields from §0.5; hide the chips until they exist.
- **Row (72px):**
  - Initial avatar (sand #EFEAE1 bg, ink letter).
  - Name, or the phone when unnamed.
  - The phone on the second line.
  - Pet chips (max 3, then "+N"; in-memory pets are excluded from the chips).
  - Right: a reminders chip and the mono "last activity" time.
- **375:** list only; tap goes to the detail route.
- **768:** list with wider rows.
- **1280:** master-detail, with the list at 420px and the detail pane at 1fr. The URL updates.

| State | Copy |
|---|---|
| Loading | 8 row skeletons |
| Empty | "No pet parents yet. Your first bill or pet adds them here." with "New bill" and "Add pet parent" |
| No search match | "No one matches "{q}"." |
| Error | "Couldn't load customers. Try again." |

### 5.2 Detail (`/pet/customers/[id]`)

**Header card**
- Name (Bricolage 24) and phone.
- "Open chat" (the existing inbox `?wa=` deep link) and "New bill for them", which pre-fills the phone.
- Badges: "Opted out of WhatsApp" (danger) and "Opted out of reminders" (warn).

**Pets**
- Card grid: 1 col at 375, 2 cols at 768, 2 cols in the 1280 pane.
- Card: species tile, then name (h3), "Indie · 2 yrs" (age derived from birthday: months under 1 year, years otherwise), "Birthday 1 Mar", the notes preview (2 lines), and an edit button.
- A "⋯" menu holds: Mark as in memory · Archive · Make active.
- **In memory** confirm: "Mark Bruno as in memory? We'll stop every reminder about Bruno. Their history stays." Buttons: "Yes, mark in memory" / "Cancel". The result toast says "Stopped {n} reminders".
- In-memory and archived pets sit behind "Show past pets (n)". They are muted, with an "In memory" chip.
- **Edit sheet** fields: name, species, breed, birthday and Notes (≤500 characters, stored in `attrs.notes`).
  - **PUT replaces every field.** The sheet must send the full pet, including the existing `attrs`.

**Reminders consent card**
- Status line, by source:
  - "On — they tapped 'Yes, remind me' on 6 Dec"
  - "On — you noted a yes at the counter on 6 Dec"
  - "Off — they tapped 'No thanks' on …"
  - "Off — they typed STOP on …"
  - "Off — you turned them off on …"
  - "Not asked yet"
- Actions: **Ask on WhatsApp** (secondary button), "They said yes at the counter" (PUT granted, with confirm), and "Turn off reminders" (PUT revoked, confirm, then the toast "Reminders off. {n} queued reminders cancelled.").

| Result | UI |
|---|---|
| sending | Button spinner, "Sending…" |
| 202 | success: "Question sent. Their answer will show here." |
| 409 `outside_window` | info: "They haven't messaged you in the last 24 hours, so WhatsApp won't let us ask. Ask at the counter instead." Reveals "They said yes at the counter". |
| 409 `opted_out` | "They've stopped WhatsApp messages from your shop." |
| 409 `whatsapp_not_connected` | "Connect your WhatsApp number first." → /setup |
| 409 `send_blocked` | Show the server `error` text as-is (it is safe). Retry stays enabled. |
| 429 | The button disables with "Already asked today — try tomorrow". |
| 403 `pet_shop_not_live` | "Asking on WhatsApp starts once your pet tools are switched on." |
| 409 `consent_locked` (PUT granted) | "They stopped reminders themselves. Only they can turn them back on." |
| 503 | "Not available right now." |

- When locked (customer-stopped): hide "Ask" and "counter yes" in v1, to respect their choice. **PM to confirm.**

**Bills**
- Newest first: date, mono #number, "3 items", total, receipt chip. Tap opens the bill sheet.
- Needs the §0.4 endpoint. Until then, hide the section (don't show a partial list).

**WhatsApp messages**
- From `GET /customers/{id}/scheduled`. Rendered only when non-receipt rows exist (reminders, from Slice 3): kind, due/sent time, status chip.

**Detail error and loading:** skeleton header plus 2 pet cards. On 404: "This customer isn't in your shop." with a link back.

---

## 6. Reminders (`/pet/reminders`)

- **Header:** H1 "Reminders". Sub: "Reminders go only to customers who said yes. They can stop any time with one tap."
- **Consent overview:**
  - Four tiles (2×2 at 375, a row of 4 at ≥768): Said yes · Not asked yet · Stopped reminders · Opted out of WhatsApp.
  - Below them: a "Not asked yet" list, with each row linking to the customer.
  - Until the §0.5 backend ask lands, show one card instead: "Open a customer to see or ask about reminders." with a link to Customers & pets. No fake counts.
- **Coming soon cards** (3, with the StatusPill "Coming soon"; no dates):
  - **Refill reminders**: "A nudge when food or litter is likely running low."
  - **Grooming**: "Confirm bookings and remind the day before."
  - **Vaccination & care**: "A heads-up on dates you note. No medical advice."
- Empty, loading and error follow the list patterns above.

---

## 7. Shared screens: token swap plus copy

Inbox, Products, Orders, Billing, Settings and Help take the token swap with no layout change.

- **WhatsApp chat colours stay WhatsApp's.**
- **Meera and the Setup pill:** their fills follow `--brand`.

Copy changes:

| Screen | Change |
|---|---|
| Billing | Nav label "Billing". Page H1 "Billing" (not "Subscriptions"). **Hide the All-Access banner and the other product cards** (All-Access doesn't include pet tools, so it would only confuse). The WhatsApp card is titled **"SmartSeller Pets plan"** with the mono sub "WHATSAPP", the same live-price-book terms (₹999/month autopay · ₹2,499 / 3 months · ₹8,999 / year, rendered from the price book, never hard-coded) and the same CTAs. Add a "Pet-shop tools" row: StatusPill Early access / Active / Trial, plus "Pet-shop tools are in early access. Pricing is confirmed before they launch." Foot: the existing MetaBillingNote. |
| Orders | Add `counter: { label: "Counter bill", tone: "neutral" }` to `SOURCE_META` (`app/orders/page.tsx`). Order drawer note for counter orders: "Counter bill — changing the status here sends no WhatsApp message. Cancelling before the receipt goes stops the receipt." |
| Products | Sub line: "Your products power counter bills and WhatsApp replies." Quick items appear here, unmarked. |
| Settings | Under business name: "This name prints on WhatsApp receipts. Keep it to your shop name — links and phone numbers are removed." Appearance note from §1.4. |

---

## 8. Signup and login (pets look)

**Hint**
- `?from=pets` on /signup and /login. This is cosmetic only and never a product SKU.
- The pets site must append it (`tryHref("whatsapp") + "&from=pets"`, plus the login links). That is a **site change for frontend**.
- The value is stored as `localStorage['od-vertical-hint']='pets'` (strict equality; anything else is ignored). It persists through forgot/reset password and the first post-signup load.
- It grants nothing; activation stays server-gated (PET_API Decision 1).

**`AuthShell variant="pets"`**
- Light warm canvas #FAF7F2, unlike the core auth, which stays dark.
- White card: 28px radius, `#E6DFD3` border, `pet-shadow-card`.
- Lockup: PetMark (40px) + "SmartSeller **Pets**" (ink + #C93812).
- Bricolage H1, Jakarta body.
- Inputs: white, 48px, `--input-border` #8F8778, coral focus ring.
- Primary button: coral pill, 48px, white text.
- Links: #C93812 (passes on white and on the warm canvas).
- Notices use the pet `--danger` and `--success` tints.

**Copy**

| Page | Copy |
|---|---|
| Login | H1 "Welcome back" · sub "Log in to SmartSeller Pets." |
| Signup H1 / sub | "Start free" · "Try SmartSeller with your own products. Pay only when you go live on WhatsApp." |
| Signup product picker | Hidden; WhatsApp is preselected. In its place: "Includes WhatsApp replies — live today." |
| Signup side column (wide layout) | The three landing status rows (Live today / Early access / Coming later), then "We switch on pet tools for pilot shops." |

**Breakpoints:**
- **375:** single column, card full width minus 32px.
- **768:** card max 440px, centred.
- **1280:** signup is two columns (status story left, form right). Login is a single 400px card.

---

## 9. Component reuse

**New (`web/components/pets/`)**

| File | Purpose |
|---|---|
| `PetMark` | Port of WaggingMascot/PawSticker |
| `PetIcons` | Lucide paths: sun, receipt, paw-print, bell, package, shopping-bag, credit-card, settings, circle-help, dog, cat, lock |
| `StatusPill` | Port |
| `ReceiptChip` | Receipt status chip |
| `BillToast` | Undo ring + poll |
| `PetChip` | Pet chip |
| `PetSheet` | Add/edit pet |
| `ConsentCard` | Reminders consent card |
| `QuickItemSheet` | Quick item |
| `LineSheet` | Bill line edit |
| `PetToday` | The home |
| `PetModeProvider` / `usePetMode` | Pet-mode state |

Also new:
- `web/lib/pets/receipt.ts`: the single copy map for reasons and statuses.
- `lib/api.ts`: typed pet client functions mirroring PET_API.

**Reuse:** `Alert.tsx` (all banners), `.skeleton-line`, `Modal` (add a `sheet` prop under 640px for the bottom sheets), `formatINR` (pre-send estimate only), Sidebar NavItem/SubNavItem/NavGroup (with the new nav tokens), `MobileTopBar`, `AuthShell` (variant), `isComposerPage`, `MetaBillingNote`, `RenewBanner`.

---

## 10. Content limits (the frontend mirrors the server)

| Field | Limit |
|---|---|
| Phone | Indian formats. Receipts go only to 91 + 10 digits starting 6–9. |
| Customer name | ≤ 80 |
| Pet name | required, ≤ 80 |
| Breed | ≤ 80 |
| Species | dog / cat / other / "" |
| Birthday | YYYY-MM-DD, not in the future |
| Notes (`attrs.notes`) | ≤ 500 chars (`attrs` ≤ 4 KB) |
| Items per bill | 1–50 |
| Qty | 1–999 |
| Unit price | ≤ ₹10,00,000. 0 = free for catalogue lines; quick items > 0. |
| New quick items per bill | ≤ 10 |
| Idempotency key | `crypto.randomUUID()` (36 ≤ 100) |
| Shop name | stored ≤ 80; the receipt uses ≤ 60 after stripping |

---

## 11. Deliberately kept out (and why)

- **Pet dark palette:** AA is impossible with one brand token (§0.2). It becomes v2 together with a `--brand-fg` split.
- **Persistent offline "pending bills" outbox:** PET_API D7 leaves it open. v1 retries with the same key while the page is open. That is a product call before it becomes a build item.
- **Barcode scanning, GST invoice, stock decrement, pet photos, refill-cycle fields and the grooming screen:** out of v1 scope, Slices 3–5, or explicitly excluded. The bill screen labels itself "Receipt, not a GST invoice", matching the landing.
- **Restyling the WhatsApp chat colours:** they deliberately mirror WhatsApp.
- **Workspace-wide reminder lists and real "sent" receipt counts:** these wait on the backend asks in §0.3–§0.6. Interim UI shows no invented numbers.
- **Any motion beyond the hover wag and the qty pulse:** all of it is switched off under `prefers-reduced-motion`.

**Rules respected:**
- Every pet screen uses only data from PET_API and the existing APIs. No LLM is called at render time.
- Storefronts are not touched (no TemplateVersion impact).
- Nothing pet-specific renders unless the status or hint says so, so the CRM on `app.` is unchanged for every other workspace.

**Next:**
1. Founder: confirm #C93812 (§0.1) and light-only pet mode (§1.4).
2. Backend: the asks in §0.3–§0.6.
3. PM: hiding Ask for customer-stopped reminders (§5.2).
4. Frontend: the `&from=pets` site link change (§8).

