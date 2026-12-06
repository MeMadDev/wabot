## Session status — 2026-12-06 (wrap-up)

**Shipped to `main` today:** reply-quality round (Hindi fix, owner-control rules, complaint kind, exact
policies, relative dates; live hotel eval 16/16), CRM quality (not-connected 409 + "Connect WhatsApp",
photo upload/removal/URL checks, one definition per inbox metric, names in Recent activity, grouped
Leads, editable growth goal, Meera fast + language + markdown + Teach-your-bot answers), review fixes
(unique/grapheme-safe titles, Meera `self_serve` opt-out via migration 0047, storefront photo-loss fix,
complaints never hot leads, Hinglish detection strong/weak markers), and the marketing **pricing section
= WhatsApp AI only, 3 plan cards**. Earlier (2026-11-22): Teach your bot (0045/0046) + AI reliability.

**Follow-ups (deferred by the wrap-up):**
1. Brain: WhatsApp-lane complaint card (`address_complaint` is gated on Reviews; route to Leads `?type=complaint`), no-freebie draft goal.
2. Customer 360 timeline: include complaints (`appendProfileEnquiries`, `CustomerEventKind`).
3. Promo audiences (winback, request_review, upsell, launch_campaign, abandoned_cart) exclude open complainers.
4. Meera `toolComplaints` → workspace `count(*)` + untrusted-text framing; enforce 12 s budget/max tools in code; workspace-wide needs-reply in `toolConversations`.
5. 409 on converting a complaint to an order; validate image URLs on bulk/import paths; rate-limit `POST /api/uploads`.
6. Re-run the full hotel QA on the live test account (Hotel Royal Orbit, `memadmax0309`) after this deploy.
7. Storefront order-confirmation missing space (`StorefrontApp.tsx:634`) — awaiting founder OK (storefront freeze).

**Also shipped 2026-12-06:** CRM Subscriptions "My subscription" view (migration 0048), storefront
"order is confirmed" spacing, Connections locked for Phase 1, Disable/Delete removed from bot Overview,
no limit popup on `/billing`. Item 7 above is done.

**Founder status:** Razorpay keys set + live payment tested ✅ · `SUPABASE_SERVICE_ROLE_KEY` set ✅ ·
Gemini credits recharged ✅ (consider auto-recharge) · Vercel primary domain → `smartseller.in` (later) ·
pick lines from `docs/plans/COPY_RECOMMENDATIONS.md`.
**Small open item:** website Meera replied in Hinglish to an English question ("I want the yearly plan").

**QA test data (Hotel Royal Orbit, workspace `c4b0deb6…`):** products 1241–1246 (3 with photos), 8 fake
WhatsApp customers 919000000101–108 (55 messages, ids `wamid.QAIN.*` / `wamid.QAFAKE.*`), events incl.
292 (handled), 36 simulated sends on this month's quota. No real WhatsApp message was sent.

# HANDOFF — continue here

Read [CLAUDE.md](CLAUDE.md) first (full architecture). This file is the live "what's
done / what's next" so a new session needs no re-explanation.

> ⭐ **NEW DIRECTION (2026-06-26):** the founder's [MANIFESTO.md](MANIFESTO.md) reframes SmartSeller as
> the **Business Growth OS** — *"Grow your business. We'll handle the rest."* (full category pivot;
> SmartSeller is the doer, the owner stays in control, AI stays in the background). The *current build
> below is unchanged* — it is being re-told, not rebuilt. The active program (docs reframe →
> marketing-site redesign → CRM "what should I do next?" reframe → modular pricing labels) and the
> reprioritised roadmap live in [MANIFESTO_ALIGNMENT.md](MANIFESTO_ALIGNMENT.md). **Start there for what's next.**

## 📍 Session status — 2026-11-21 (read this to resume) — PHASE 1 LAUNCH

**Founder decision:** launch the **WhatsApp bot only** to the first **100 businesses** on **Render +
Supabase (free plans for now)**; everything else ships later; AWS + RDS after Phase 1. **Real WhatsApp
messages only for a live workspace** = paid on `/billing` (Razorpay code ready, keys not yet on Render)
or admin-granted free (friends & family). **10,000 messages/month included, then ₹100 per 1,000-message
pack**; at the limit the bot stops replying and the CRM shows a buy-a-pack popup. Meta Tech Provider
approved 2026-07-15. Instagram review not submitted.
**Plan, checklist, onboarding runbook and the live second-number gate: [docs/plans/PHASE1_LAUNCH.md](docs/plans/PHASE1_LAUNCH.md).**

**What happened between 2026-07-05 and 2026-08-04 (not recorded here before):** Brain v2 shipped
(07-12); Website v4 S6–S11 + Website AI v2 + landing mode (07-07→07-11); billing autopay (07-15);
Meta approval → permanent System-User token + Embedded-Signup-only connect (07-15); WhatsApp launch
tasks + go-live blockers (STOP opt-out, bot pause, media acks, broadcast resume) (07-16→07-18);
leads inbox, Smart Send, campaign attribution, Brain growth loop (07-17→07-21); order lifecycle
messages + Shiprocket (07-25); two-pane inbox + staff media (07-29); Connector: WooCommerce import +
order sync, Shiprocket self-serve (08-02→08-04); Rank on Google + review-gating fix on branch
`rank-on-google` (08-04, **not merged, not part of Phase 1** — `phase1-launch` is branched from `main`). Detail: `docs/plans/WHATSAPP_PILLAR_BACKLOG.md` + git log.

**Shipped 2026-11-21 — all on `main`, live** (table of changes: PHASE1_LAUNCH §2):
- `f613164` **Phase 1 launch** — go-live gate (real WhatsApp sends only for paid/admin-granted
  workspaces; `internal/bot/quota.go`, kill switch `WHATSAPP_ENFORCE_PLAN=off`); 10k msgs/month +
  ₹100 per 1,000-message pack (`internal/httpapi/quota.go`, `MessageLimitModal.tsx`, admin
  `WhatsAppUsageCard`); payment verify bound to `billing_intents`; Embedded Signup entitlement gate;
  daily AI budget (`internal/bot/ai_budget.go`, table `ai_usage`) + Test chat caps; Brain advises
  WhatsApp only (`internal/intel/launched.go`); Meta billing note (`MetaBillingNote.tsx`); panic-safe
  goroutines (`internal/safego`), graceful shutdown, LLM retry, CI. Migrations 0042 + 0043 (one-time
  data: grandfathered live bots, price book, Meera's copy).
- `710da14` **Pricing** — ₹999/month · ₹2,499/3 months · ₹8,999/year stored as totals
  (`monthly_paise`, `quarterly_paise`, `annual_paise`; `yearly_paise` legacy/unused); per-month +
  savings derived (`internal/products`, `web/lib/pricing.ts`, `site/lib/products.ts`); bots quote
  prices via `{{price.<sku>.<field>}}` tokens (`internal/bot/price_tokens.go`); admin edits all three
  with validation. Migration 0044.
- `00881d7` **Meera in the CRM v1** (read-only) — `internal/assistant` (engine + `kb.md`),
  `POST /api/assistant/chat` (`internal/httpapi/assistant.go`: 6 workspace-bound tools, phone
  masking, limits), `MeeraAssistant.tsx`. CRM_ASSISTANT_PLAN A1 done.
- `f055a96` **Mobile UI fixes** — hero visible at first paint, login no sideways scroll + "Create a
  free account" link, 44px tap targets, ≥12px text outside mock-ups, plan toggle, smaller
  auto-tucking site Meera bubble, signup defaults to coming-soon.
- Docs: `docs/plans/COPY_RECOMMENDATIONS.md` (🟡 PROPOSED titles/descriptions — not applied).

**UI/SEO audit (2026-11-21, Playwright 360/390/768/1440):** canonical/sitemap say `smartseller.in` but
it 308-redirects to `www`; JSON-LD price stale (₹399–₹1,999); footer About/Blog/Careers → `#`; only 4
sitemap URLs; help center on the app subdomain (robots-disallowed + login). Live API calls take
6–12 s each (Render free + Supabase) — performance follow-up. Checklist: PHASE1_LAUNCH §3.5 / §7.

**Founder decisions (2026-11-21):** Phase 1 = WhatsApp only; Render + Supabase free plans for now; no
points wallet (Meta bills template fees to the business; we're a Tech Provider); the CRM assistant is
**Meera**, replies in the user's language, read-only first; build order A1 ✅ → B1+B3 → B2+B4 → A2.

**NEXT:**
1. **Build B1 + B3** — Brain bot-health + setup-first brief (docs/plans/CRM_ASSISTANT_PLAN.md).
2. **E2E hotel test** running on the test account "Hotel Royal Orbit" — record the result.
3. **Founder:** pick lines in COPY_RECOMMENDATIONS.md → then apply them.
4. **Founder — Vercel:** make apex `smartseller.in` the primary domain (stop the 308 to `www`).
5. **Razorpay keys + webhook** on Render (until then `/billing` + packs show "contact us").
6. Then: review grandfathered workspaces in /admin → second real number gate (PHASE1_LAUNCH §5) →
   onboard pilots.

> Older statuses below are history; where they say "Meta review in flight / nav frozen", that is over.

---

## 📍 Session status — 2026-07-05 (read this to resume)

**⭐ Website Builder v4 — the builder that wins switchers — S1–S5 COMPLETE, REVIEWED, COMMITTED (local, NOT pushed). Builder is functionally DONE.**
Full plan [docs/plans/WEBSITE_V4_PLAN.md](docs/plans/WEBSITE_V4_PLAN.md); specs
[WEBSITE_V4_EDITOR_SPEC.md](docs/plans/WEBSITE_V4_EDITOR_SPEC.md) + [WEBSITE_V4_S4_SECTIONS_SPEC.md](docs/plans/WEBSITE_V4_S4_SECTIONS_SPEC.md).
Board: dev-flow `website-v4`. Local commits (push HELD pending founder — deploy runs migrations 0016/0017):
- `907f0f1` v4 backend — **S1 product import** (paste Shopify URL → catalogue imports; +CSV; SSRF-safe,
  image-bomb + XSS guards) + **S2 foundation** (section registry, config-v2 upgrade-on-read, draft/publish
  + versions). Migrations 0016 + 0017 apply on deploy boot, **not yet run on live**.
- `65b25e9`/`647df7aa` S1 import UI (paste-URL + preview/confirm; E2E QA'd vs 4 real Indian Shopify stores).
- `a25c91c` **S3 design system** (7-role schemes + 10 contrast-verified looks + tokens; 0-token
  role→CSS-var render) + **editor** (settings-from-registry panel, Theme gear w/ scheme editor + Looks
  gallery, draft/publish + version history) + **S4 India sections** (price-list, google-reviews [honest,
  no fake names], hours-location [allow-listed Maps embed], trust-strip, whatsapp-banner + floating WA
  button, booking-cta, offer-festival [CCPA-safe countdown]). Security: 2 HIGH found+closed+re-verified
  (embed traversal → strict char allowlist; color CSS-injection → safeColor cage + CSS-var routing; CSP
  added). QA SHIP. **All opt-in + freeze-safe (existing storefronts pixel-identical).**
- `a0a77b9` **Documentation Center** — 37 articles under /help (killed stale Razorpay/billing claims).
- `edf978c` product-designer agent on the dev-flow roster (7 agents now).

- `c3577e4` **S5 editor UX** — section-tree drag-reorder + eye-hide + delete + reorderable block children;
  Add-section drawer w/ LIVE merchant-themed preset mini-renders (via an additive output-neutral
  `SectionPreview` export — storefront byte-identical) + search + add-block chooser; undo/redo (depth 50,
  coalesced, survives Save/Publish/autosave — beats Shopify). Zero new deps. QA: compat HELD; one MAJOR
  fixed (services/gallery drawer previews). Now fully Shopify-familiar.

**⏳ REMAINING (all non-code / deploy-time):**
1. **Deploy decision (founder):** `git push origin main` → Render auto-deploys + runs migrations 0016/0017
   live (additive, verified; 0 published storefronts today so blast radius is empty). The whole S1–S5
   builder ships together. **Push is HELD pending founder go-ahead.**
2. **Deploy-gate:** confirm the storefront CSP header lands on a real `*.smartseller.in` subdomain (Next
   `headers()` source scoping vs the middleware rewrite — flagged in `web/next.config.ts`). HIGH-1 is fixed
   at source so the CSP is defense-in-depth, not the sole control.
3. **Non-blocking follow-ups:** S5 D2 (undo coalescing for non-section text — `theme:{field}` key; undo
   works, just per-keystroke granularity); S4 body copy ignores `body_scale`; google-reviews summary can
   exceed shown cards; DC-S5 docs wave 2 (marketing/payments/IG, gated). Stray `/ticket` build artifact
   is now gitignored.

**⚠️ Coordination:** a second cloud agent works `site/` + CRM (`bots/` prompts, **light-theme-default +
dashboard redesign** = CRM_IA items it shipped — the Meta-review freeze posture may have shifted; confirm
with founder). Always `git add` explicit paths; never stage `site/`/`bots/`.

> Older (2026-07-04, scoping) status below for reference.

---

### Older 2026-07-04 (v4 scoping)

**Website Builder v4 SCOPED, board live** — the founder brief + research phase. This session produced:
- **Research (verified 2026-07-04):** [docs/research/WEBSITE_V4_MARKET_RESEARCH.md](docs/research/WEBSITE_V4_MARKET_RESEARCH.md)
  (Shopify OS 2.0 sections/blocks/presets model, 20-section library w/ India P0 spine, competitor lane
  verified open, onboarding evidence, mobile CWV bar) + [docs/research/PRODUCT_IMPORT_RESEARCH.md](docs/research/PRODUCT_IMPORT_RESEARCH.md)
  (**empirical: Shopify `products.json` is public/zero-auth and works on Indian stores; WooCommerce Store
  API public; CSV formats; full pipeline design + field mapping**).
- **Plan:** [docs/plans/WEBSITE_V4_PLAN.md](docs/plans/WEBSITE_V4_PLAN.md) — 11 slices: S1 import ∥ S2
  foundation (registry+blocks+presets, config v2 upgrade-on-read, draft/publish+versions) → S3 design
  system (color schemes) → S4 India-spine sections → S5 Shopify-familiar editor → S6 sections wave 2 ∥
  S7 onboarding funnel → S8 AI chat-to-edit → S9 multi-page → S10 code hatches (CSS+embeds; NO raw JS)
  → S11 mobile CWV gate. All freeze-safe (inside `/website` routes; storefronts byte-identical via
  golden snapshots). **Founder decisions LOCKED (2026-07-04, plan §6):** pay-to-go-live stays ·
  pages = product + About/Contact/Policies only · custom-HTML section held to v2 · vernacular not now ·
  booking = "Book on WhatsApp" CTA.
- **Board:** dev-flow development **`website-v4`** — scope ticket done; S0 (add product-designer to the
  devflow roster) + S1 (db/backend/frontend + SSRF security gate + QA) + S2 (db/backend/frontend +
  security + **the byte-identical compat gate**) tickets open with dependencies.
- **New agent:** `.claude/agents/product-designer.md` (design specs before frontend work, design-QA
  after; read-only) — spawnable now; board roster addition is ticket S0.
**NEXT:** S1 + S2 running in parallel through the agent pipeline (db-architect first).
**ALSO STARTED — CRM Documentation Center (dev-flow `docs-center`):** founder ask (2026-07-04): a
Google/Facebook-grade help center documenting every pillar (WhatsApp, Website Builder, Products/Orders,
Reviews, Instagram, Marketing, Billing) for end users. **Freeze-safe placement: lives under the
existing `/help` route** (already in the nav — no sidebar/nav change); renaming the nav item to
"Documentation" is parked until the Meta review clears.
**⚠️ Coordination:** a second cloud agent works on `site/` in this same tree — do NOT touch/commit
`site/*` from this line of work; commit specific paths only, pull before committing.

---

## 📍 Session status — 2026-07-01 (read this to resume)

**New dev workflow — the agent team + dev-flow board (DEV-001, SHIPPED).** Development is now run by a
**sub-agent team** in `.claude/agents/` (pm-tech-lead, db-architect, backend-engineer, frontend-engineer,
security-auditor, qa-blackbox), orchestrated through an admin **dev-flow** ticket board
(`/admin/dev-flow` + the `cmd/ticket` CLI; dev-flow tables in migration **0014**). DEV-001 = the dev-flow
tool itself; **DEV-002 = the Instagram pillar** (below). Tickets are tracked on the board; this session
closes ticket **H-12** (docs).

**⭐ Instagram pillar (Phase H) v1 — BUILT, code-complete, all tests green; pending go-live (DEV-002).**
v1 = **Connect Instagram + AI DM auto-reply + comment-to-DM funnels**, plugged into the unified customer
spine as a new channel. Built **freeze-safely** — entitlement-gated, the Meta reviewer's CRM walkthrough
untouched (see the freeze warning below).
- **New package `internal/instagram`** — transport only: webhook parse, HMAC signature verify, Send
  client, OAuth helpers. Mirrors `internal/whatsapp`; no coupling between the two.
- **`internal/bot`** — `HandleInbound` channel-generic core (WhatsApp refactored onto it,
  behaviour-identical); `instagram_store.go` (connection + funnel stores + `ResolveProfileByIGSID`).
- **`internal/httpapi`** — `/api/instagram/{status,connect,disconnect,funnels}`, `/instagram/callback`
  (OAuth, signed-state CSRF), `/webhook/instagram` (verify-token + signature + rate-limited).
- **DB: migration 0015** — `instagram_connections`, `customer_identities`, `instagram_comment_funnels`;
  `customer_profiles.phone_normalized` made **nullable** (a partial unique index preserves phone dedup) so
  **phone-less IG contacts join the ONE customer spine**. ADR: `docs/adr/0001-phone-nullable-customer-profiles.md`.
- **Gated-on-config + entitlement-gated** — inert until the Render IG env is set AND a workspace owns the
  `instagram` entitlement. The Instagram product is now **unlocked/selectable** in signup + on the marketing site.

**Go-live gate for Instagram (remaining, 2 items):**
1. **Set Render env** — `INSTAGRAM_APP_ID` (or reuse `META_APP_ID`), `INSTAGRAM_APP_SECRET` (or reuse
   `WHATSAPP_APP_SECRET`), `INSTAGRAM_VERIFY_TOKEN`, `INSTAGRAM_REDIRECT_URI`
   (=`https://wabot-2v0w.onrender.com/instagram/callback`); optional `INSTAGRAM_CONFIG_ID` /
   `INSTAGRAM_STATE_SECRET` (falls back to `ENCRYPTION_KEY`, already set).
2. **Submit Instagram App Review** — `instagram_business_manage_messages` +
   `instagram_business_manage_comments` (runs **parallel** to the in-flight WhatsApp review;
   Business Verification is shared).

**Instagram fast-follows (deferred):** merge IG + WhatsApp into one profile when the same person shares a
phone (merge-on-phone TODO); per-commenter rate-limit on comment-to-DM; show `@handle` instead of the raw
IGSID in the inbox.

**⛔ Freeze still in force.** The WhatsApp App Review is still in flight — the reviewer's recorded
walkthrough must keep matching the live app. The Instagram work was built freeze-safely (entitlement-gated;
reviewer walkthrough untouched). **Keep the freeze warnings intact** (next block) — do NOT change
navigation/routes or the default theme until the review is approved.

> Older (2026-06-29 EOD) status below for reference.

---

## 📍 Session status — 2026-06-29 (read this to resume) — END OF DAY

**Shipped to `main` today (2026-06-29, all live + tested):**
- **Unified customer spine (EXECUTION_PLAN Stage A) — DONE.** Persisted `customer_profiles` (phone-first,
  migration `0010`) + `schema_migrations` tracking; `ResolveProfile` upsert; write-time stamping
  (orders/marketing/reputation); idempotent backfill (`cmd/backfillprofiles`, run + verified live);
  Customer 360 reads now driven by the spine (single source; web-session false-positives fixed);
  **writable 360** (edit name/email + merge duplicates). Future-proofing (Instagram channel seam,
  EXECUTION_PLAN §8 ad-intelligence) + **Q2 schema parity** (migration `0011`, tenancy NOT NULL).
- **⭐ The Brain — Growth Intelligence Engine (INTELLIGENCE_PLAN.md) — v1 DONE + DEPLOYED.** Multi-agent,
  **data-driven + admin-editable agents** (`intel_agents`) with **per-business overrides**
  (`workspace_intel_agents` + `workspaces.growth_goals`); migration `0012`; Business Context (0-token
  snapshot from the spine); **capability registry** (agents only recommend real actions); **critic**
  (deterministic grounding — drops baseless advice); **learning loop** (approve/dismiss biases ranking);
  tiered Gemini (flash/pro, swap to Claude per task later). API + **admin `/admin/agents` editor**
  (global + per-business tuning, multi-DB scope) + dashboard **"SmartSeller recommends"** (approve-first
  + thinking-chain animation). Live-verified end to end.
- **CRM fixes:** sidebar bugs (Overview-exact, post-setup refresh); **Conversations** — source filter
  (WhatsApp/Web segmented), friendly names, in-panel scroll, mobile, working Needs-reply filter.
- **Docs:** MD sprawl organized (root 27→8; rest under `docs/{reference,plans,archive}`, links rewritten).

**Brain hardened via BLACK-BOX QA (2026-06-29).** An independent blind tester (no code access)
designed 4 scenarios — salon (service) · boutique (product) · home-chef (mixed) · dry-cleaner
(healthy "nothing's wrong" trap) — with expected actions + traps. Running them found + fixed 3 real
defects (now all pass): (1) the Brain never acted on **customers waiting for a reply** or **complaints** →
added `reply_enquiry` + `address_complaint` capabilities, a ComplaintsCount snapshot signal, and a
**Customer Care agent** (migration `0013`) that surfaces them first; (2) agents **fabricated "no sales /
get your first order"** on a thriving shop (scope-blindness — marketing scope lacked revenue) → every
agent now sees the headline numbers + an anti-fabrication guardrail; the healthy shop now gets 2
proportional actions, no lies; (3) "one-time" mislabels → order-count guardrail. Also: plain-language
output (no jargon), one-rec-per-capability, no recommendation pile-up, approve/dismiss→learning re-ranks
(all verified live). Test account = **`memadmax0309@gmail.com`** ("Noida Selon" workspace), seeded
coherently (catalogue↔orders). **NEXT for the Brain (Wave 3): execution wiring — approve a recommendation
→ draft a plain-language message + resolve the audience → create a DRAFT campaign the owner reviews & sends
(live send needs a connected WhatsApp number + Meta-approved template, so it's gated on the review/connect);
+ exercise the order-lifecycle automations (confirmed→shipped→out-for-delivery→delivered) + more templates
per business type.**

**⛔ #1 PRIORITY — Meta App Review must go through smoothly.** The reviewer's recorded walkthrough must keep
matching the live app. **Do NOT change navigation/routes or the default theme until the review is approved.**
The CRM nav restructure + light-theme default are designed + PARKED in
[CRM_IA.md](docs/plans/CRM_IA.md) — apply only after the review clears.

**🔜 NEXT (founder, end of 2026-06-29) — build during the review-wait window:**
1. **Instagram pillar (Phase H)** — FIRST. DM auto-reply + comment-to-DM, then submit **its own** App
   Review (parallelises the approval bottleneck; Business Verification is shared).
   [INTEGRATIONS_PLAN.md](docs/plans/INTEGRATIONS_PLAN.md) P3. Plugs into the spine as a channel (seam ready).
2. **Payments & Delivery** — SECOND. Razorpay test→live (real money loop) +
   Shiprocket delivery booking. [PAYMENTS_DELIVERY_PLAN.md](docs/plans/PAYMENTS_DELIVERY_PLAN.md).
3. **Diverse test data + full system test** — ⚠️ `smartseller.service@gmail.com` is the **REAL/LIVE**
   account (the Meera bot lives there; it's the Meta reviewer login) — **do NOT seed test data there or
   disrupt it.** The founder will provide a **SEPARATE test account**. On that test account: seed realistic
   businesses (salon w/ bookings, boutique w/ abandoned carts + lapsed customers, home chef w/ reviews) and
   exercise spine → 360 → Brain on real data.
4. **AFTER review passes:** apply [CRM_IA.md](docs/plans/CRM_IA.md) (concrete nav grouping + light default + toggle-at-top + 375px mobile audit).
5. **Brain fast-follows:** per-business tuning UI for OWNERS (admin editor exists); conversion-attribution
   v2 (did the win-back drive a sale); LLM critic; Google/Meta-ads agents **only once ad data is ingested**.

> Older (2026-06-28) status + the EXECUTION_PLAN 3-week sequence are below for reference.

---

## 📍 Session status — 2026-06-28

**Shipped to `main` since the manifesto pivot (all live):**
- **Marketing site reframe** (`site/`) → Business Growth OS narrative: Hero ("Grow your business. We'll
  handle the rest."), How-it-works (FlowScene), "What SmartSeller does for you" deliverables, Growth
  Lifecycle, Daily Business Brief section, modular pricing copy, honest FAQ; legal pages live with the
  registered address; new `/data-deletion` page.
- **CRM reframe Steps 1–5** ([CRM_REFRAME_PLAN.md](docs/plans/CRM_REFRAME_PLAN.md)): positioning copy; dashboard
  **Daily Business Brief** ("what needs you today" + yesterday's numbers); sidebar tidy; **unified
  Customer 360** (`/customers` + `/customers/[phone]`, read-only aggregation by phone — no schema
  change); win-back nudge. Conversations panel got a **refresh button**.
- **WhatsApp one-click Embedded Signup** ([project memory], INTEGRATIONS_PLAN P2): in-app popup +
  backend exchange/subscribe/register + auto-stores phone_number_id/encrypted token/**waba_id**.
  Gated on `META_APP_ID`/`META_CONFIG_ID`/`WHATSAPP_APP_SECRET` (all set on Render; `ENCRYPTION_KEY` set).
- **Meta App Review SUBMITTED 2026-06-28** for `whatsapp_business_messaging` + `whatsapp_business_management`
  + `public_profile`. Business Verification approved. Test number live on a **non-expiring System User
  token**. Reviewer login = `smartseller.service@gmail.com`. **State + Meta IDs are in the
  `project_whatsapp_embedded_signup` memory.**

**🔜 NEXT — ⭐ ACTIVE PLAN: [EXECUTION_PLAN.md](EXECUTION_PLAN.md) (2026-06-28).** The concrete 3-week sequence
to reach ~70-80% + production-safe + onboard real customers by ~July 20. Founder-locked: persisted unified
customer spine (phone-first `customer_profiles`, migration `0010`) → actionable approve-first Daily Brief →
Razorpay LIVE → quality hardening (P0/P1 in EXECUTION_PLAN §2.1) gated on every stage; Instagram/Operations
are stretch. **Start there.** Legacy backlog below for reference:
1. **Watch App Review** — respond if Meta asks for more info / a clearer video (waiting on Meta's clock).
2. **Instagram pillar (Phase H)** — build DM auto-reply + comment-to-DM, then submit **its own** App
   Review (no "Tech Provider"; Business Verification is shared). *Recommended next build — parallelises
   the approval bottleneck while WhatsApp review runs.*
3. **Real payments — Razorpay live** (test→live keys): makes the money loop real + unlocks subscription billing.
4. **Proactive Daily Business Brief actions** — one-tap "do it for me" (win-back, abandoned-cart) via the marketing engine.
5. **Operations (Phase 2):** invoices, delivery (Shiprocket), appointment reminders.
6. **Pricing reframe** to the modular "AI-Manager" labels (MANIFESTO_ALIGNMENT §4) — presentation only, engine kept.
7. **Smaller wins:** Meta-hosted-link redirect handler (send-a-link onboarding); conversations
   auto-refresh/poll; template-modal live preview.
8. **Tech debt (foundation):** unified customer data spine, schema single-source, `internal/bot`
   god-package split (RESTRUCTURE_PLAN / ARCHITECTURE_AUDIT) — needed before scaling more pillars.

## Where everything runs
- Backend → **Render** `https://wabot-2v0w.onrender.com` (auto-deploys on push to `main`,
  GitHub `MeMadDev/wabot`). Webhook = `<url>/webhook`. **Kept warm** by an external **cron-job.org**
  monitor hitting `/healthz` **every 10 min** (set up 2026-06-20) — defeats the free-tier 15-min
  spin-down/cold-start, and emails on failure (free uptime alerting). To change the cadence/target,
  edit the job in the cron-job.org dashboard (no repo/deploy change). `/healthz` is auth/DB/LLM-free.
- Frontend (CRM) → **Vercel** at **`https://app.smartseller.in`** (root dir `web/`; old `wabot-sooty.vercel.app` still works). Marketing → **`https://smartseller.in`** (root `site/`). Storefronts → **`<slug>.smartseller.in`** (Vercel wildcard, routed by `web/middleware.ts`). Domain on GoDaddy with **Vercel nameservers** (ns1/ns2.vercel-dns.com). Backend kept on the Render URL (never user-facing; CORS `*` so the new origin works). Supabase auth Site URL/redirects = app.smartseller.in. Migrated 2026-06-12.
- DB → **Supabase** Postgres (session-pooler in `DATABASE_URL`). Auth via Supabase (JWKS/ES256).
- WhatsApp test number `+1 555-168-9777` (phone_number_id `909170012289535`), Meta app in Live mode.
- Local dev: `export PATH="/opt/homebrew/bin:$PATH"`, `set -a; source .env; set +a`, then
  `go run ./cmd/server` (:8080) and `cd web && npm run dev` (:3000). Tests: `go test ./...`.
  Live tests: `DATABASE_URL=… GEMINI_API_KEY=… go test -run 'TestPostgres|TestLiveGemini' ./internal/bot/ -v`.

## ✅ DONE (deployed & verified)
- **Marketing pillar — M0 contacts foundation (2026-06-21, in progress)** — first build of the
  Marketing pillar (WhatsApp template/HSM broadcasts). Plan: [MARKETING_PLAN.md](docs/plans/MARKETING_PLAN.md).
  Decisions locked with founder: templates will support **both** create-and-submit-to-Meta **and**
  paste-existing-name; audience = **both** CSV import + past customers (M2); the pillar **rides the
  `whatsapp` entitlement** (not a separate Marketing SKU). Connect MVP reuses `bots.phone_number_id`
  + encrypted `access_token` (+ a `waba_id` to be added in M1); later swaps to Embedded Signup OAuth
  with no send-code change. Shipped in small pushed slices (each build/vet/test + web build green):
  - **M0.1 (`12bd348`):** `migrations/0002_marketing_contacts.sql` (`marketing_contacts` — uuid PK,
    workspace cascade FK, `(workspace_id, phone)` unique, opt-in index, `set_updated_at` trigger;
    additive/idempotent, auto-applies on boot). New leaf pkg **`internal/marketing`** (Contact/
    OptInStatus types, Store iface, pure `NormalizePhone` (India E.164) + `ParseContactsCSV` — unit
    tested). `bot.PostgresStore` implements `marketing.Store` (`internal/bot/marketing_store.go`):
    list/upsert/delete/import. **Compliance:** a CSV re-import NEVER re-opts-in an opted-out contact.
  - **M0.2 (`1c73d7a`):** `internal/httpapi/marketing.go` — workspace-scoped `/api/marketing/contacts`
    (GET/POST/DELETE) + `/import` (multipart CSV, 5MB; `consent=true` ⇒ imported opted_in). Mounted in
    the requireWorkspace group. Contact management ungated; the entitlement gate lands on **send** (M2).
  - **M0.3:** CRM `/marketing` unlocked — **Overview** (audience stats + how-it-works) + **Contacts**
    page (list, search, opt-in filter, add, CSV import w/ consent + result summary, per-row opt-in/
    delete). `api.ts` gained `MarketingContact`/`listContacts`/`saveContact`/`deleteContact`/
    `importContacts`. Sidebar: Marketing is now a NavSection (Overview · Contacts), gated on `whatsapp`.
  - **M1 templates — SHIPPED (`6f5a937` backend + frontend):** migration `0003_marketing_templates.sql`
    (`bots.waba_id` + `marketing_templates`, status draft|pending|approved|rejected). `internal/marketing`
    Template + validators (variables must be `{{1}}..{{n}}` w/ a sample each); `internal/whatsapp/
    templates.go` `CreateTemplate`/`ListTemplates` (Graph `/{WABA_ID}/message_templates`); `Connection`
    iface resolves a workspace's creds (phone_number_id/decrypted token/waba_id) from its connected bot.
    API `/api/marketing/templates` CRUD + `/{id}/submit` + `/sync` + `/existing` (paste-approved) +
    `/connection` (waba_id). CRM `/marketing/templates` (list, create/edit draft w/ live variable
    samples, submit-to-Meta, add-approved, sync, WABA-connect card). Approved/pending templates are
    immutable. Both create-and-submit + paste-existing paths shipped.
  - **Template builder v2 — REBUILT proper (`c75c262` backend + frontend, 2026-06-23):** the first
    builder was too basic. Now Meta-accurate: **header** = none/text(≤60,≤1 var)/**image (upload)**/
    video/document; **buttons** = quick-reply/URL(≤2, optional dynamic var)/phone(≤1)/copy-code(≤1),
    ≤10 total, text ≤25; **body** rules enforced (≤1024, sequential vars, no two adjacent, can't
    start/end with a var, sample per var); footer ≤60 no vars. Media headers submit via the Graph
    **Resumable Upload API** → header handle (needs `META_APP_ID`; set it in Render for image headers).
    `whatsapp.SendTemplate` now sends header media + body + button params. CRM builder is a two-pane
    editor with **live WhatsApp preview**, image upload, per-variable samples, and a buttons builder
    with live limit enforcement. Migration `0005` (header columns). **⚠️ set `META_APP_ID` on Render.**
  - **M2 campaigns — SHIPPED (`e2acff4` backend + frontend):** migration `0004_marketing_campaigns.sql`
    (`marketing_campaigns` + `marketing_campaign_sends`, wamid-indexed). `internal/marketing/campaigns.go`
    (Campaign/CampaignSend + variable bindings literal/name/phone/attribute + `ResolveVariables`,
    unit-tested; `CampaignStore`). `whatsapp.SendTemplate` sends an approved template with body params.
    API `/api/marketing/campaigns` (list/create/get) + `/preview` (audience count) + `/{id}/send` —
    **entitlement-gated on `products.WhatsApp`**, resolves opted-in audience, launches a **throttled
    (~3/sec) background worker** (founder's chosen send model); empty-variable recipients recorded
    failed, not sent. The **status webhook now also advances `campaign_sends`** (delivered/read/failed)
    → live counters. CRM `/marketing/campaigns` (list w/ live progress, new-campaign modal: approved
    template → variable mapping → audience tags + live count → Save draft / Send now, detail modal w/
    per-recipient delivery). Sidebar gains Campaigns. **MVP caveat:** a mid-send restart leaves a
    partial campaign (no resume yet); durable queue deferred.
  - **M3 order automations — SHIPPED (`ba8e5d7` backend + frontend):** migration `0006_marketing_
    automations.sql` (`marketing_automations`, one row per workspace+event, **enabled default false**).
    Events = order_confirmed / order_shipped / order_delivered (mapped from the order status).
    `marketing.Automation` + `ResolveOrderVariables` (order-field bindings: customer_name/order_number/
    amount/status/literal). API `/api/marketing/automations` (GET list + PUT /{event}); enabling
    requires an approved template + matching variable count. `fireOrderAutomation` is hooked into
    `updateOrderStatus` (best-effort, detached; reuses `buildBaseTemplateMessage`). CRM `/marketing/
    automations` — per-event toggle (default OFF) + approved-template picker + order-field mapping.
    **Abandoned-cart deferred** (needs cart-session tracking we don't have).
  - **WhatsApp marketing pillar is feature-complete (M0–M3 + proper template builder).** **Still TODO:**
    inbound **STOP→opt-out** handler (today opt-out is manual/at-import); set **`META_APP_ID`** on Render
    for image-header template submits. Opt-in + per-number quality rating remain non-negotiable (§8).
- **Architecture / DB / route consistency program (2026-06-21)** — full read-only audit
  ([ARCHITECTURE_AUDIT.md](docs/reference/ARCHITECTURE_AUDIT.md)), verified against the live DB, then fixed in
  small pushed slices (each gated: build/vet/test + boot-against-DB + web build):
  - **Phase A:** rate-limited 4 open public routes (order-status/pay/confirm, product-review list);
    fixed stale route-collision comments.
  - **Slice 1 — schema single source:** the hand-mirrored `schemaSQL` Go constant + the
    non-self-contained `migrations/0002…0026` files were collapsed into one embedded
    `migrations/0001_init.sql` (+ `migrations/embed.go`), run on boot. No more drift.
  - **Slice 2 — referential integrity:** FK `ON DELETE CASCADE` on the 5 bot-scoped tables
    (messages/events/bot_usage/public_usage/conversation_state → bots); dropped dead `bots.tenant_id`.
  - **Slice 3 — route naming:** `/api/reviews/*` → `/api/reputation/*` (disambiguated from storefront
    product star-ratings at `/public/site/{slug}/reviews`); api.ts + TEST.md updated.
  - **Dashboard bug fix:** product-count stat joined on the dead `products.bot_id` (always 0) → now
    counts by `workspace_id` (verified: a 42-product workspace now reports 42).
  - **CRM nav:** reconciled the two disagreeing admin navs to one set; renamed WhatsApp
    "Orders & Enquiries" → "Enquiries" (no longer collides with commerce Orders).
  - **Docs:** archived the 6 fully-shipped plans to [docs/archive/](docs/archive/) (history kept).
  - **Deferred (low value / core-path surgery risk):** dropping `products.bot_id` + `workspaces.plan`;
    catalogue money text→paise; retiring the legacy `/bots/[id]/*` tree. See the audit's §6 plan.
- **Reviews pillar — Google reputation collection via QR (2026-06-18)** — NEW 5th pillar. Full plan:
  [REVIEWS_PLAN.md](docs/archive/REVIEWS_PLAN.md). Built end-to-end (Go build/vet/test + web build green; live
  smoke-tested incl. Gemini suggestions):
  - **Schema:** migration **0023_reputation.sql** (`reputation_config` per-workspace + `reputation_responses`)
    — **applied to Supabase + verified**, mirrored in `schemaSQL`. Distinct from the existing `reviews`
    table (product ratings) — this is product-agnostic Google reputation.
  - **Backend:** new leaf pkg **`internal/reputation`** (Config/Response/Aggregate, pluggable
    `Connector` — manual Place-ID/review-link → Google `writereview` deep link, OAuth slots in later;
    `Suggest()` = Gemini AI review drafts with a static fallback). `bot.PostgresStore` implements
    `reputation.Store` (`internal/bot/reputation_store.go`). Routes in `internal/httpapi/reputation.go`:
    authed `/api/reviews/config` (GET/PUT), `/api/reviews` (list+stats), `/api/reviews/{id}/approve|handled`;
    **admin** `/api/admin/reputation/{wsID}` (GET/PUT — customise any client); **public** (rate-limited,
    own CORS) `/public/review/{id}` (landing+scan), `/suggest` (LLM, tighter cap), `/submit`. The high/low
    ROUTE is decided **server-side** from the stored threshold (default 4).
  - **CRM:** **Reviews** sidebar pillar → Overview (QR via `qrcode.react`, download PNG, copy link,
    metrics), Feedback (private low-star inbox + approve testimonials), Connect Google (paste review
    link/Place ID, business name/category, threshold, Live toggle, Show-on-website toggle). All
    mobile/tablet-friendly. Admin: `/admin/reviews` per-client editor.
  - **Storefront:** approved high-star reviews shown as a **testimonials band** in `SiteRenderer` when
    the owner enables "show on website" (threaded via `publicSite` payload → `StorefrontApp`). 0 tokens/view.
  - **Public landing** `web/app/review/[id]` (Chrome-bypassed, mobile-first): stars → 4–5★ AI suggestions
    + copy + Google deep link · 1–3★ private feedback form → CRM.
  - **Deferred (later):** Google OAuth connector (D1 phase 2, coordinated with INTEGRATIONS_PLAN
    verification gate); dashboard widget; logging suggest tokens to a workspace-level usage table.

- **Marketing site overhaul + Storefront commerce (2026-06-13, in progress)** — [WEBSITE_V3_PLAN.md](docs/archive/WEBSITE_V3_PLAN.md) Parts B+C. All pushed to `main`:
  - **Marketing site (`site/`, Part B):** added **framer-motion** (`Reveal` scroll-ins on Features/Problem/
    Pricing) · **UseCases** ("Made for businesses like yours") · **FAQ** (compact 2-col; `FAQS` also feeds
    FAQ schema) · **Showcase** (browser-framed storefront mockup) · **SEO** (FAQPage + AggregateOffer JSON-LD,
    generated `opengraph-image.tsx` + `icon.tsx` via `next/og`, expanded keywords) · sharper hero subheadline.
    **Removed the hero "WhatsApp AI — live and deployed" badge.** **Support email → `smartseller.service@gmail.com`**
    (single source: `site/lib/config.ts` + `web/lib/config.ts`; no hardcoded literals). Commits: `0eee091`,
    `6fde214`, `013b4d4`, `0a1f32d`, `c41686a`. Site build green. **Owner pick: F1=framer-motion.**
  - **Storefront commerce — Tier 1 (Part C), owner-confirmed.** Market scan (Shopify/Dukaan/Wix/Square/
    BigCommerce/Instamojo) → Part C in the plan. Tier 1 = categories + load-more + offers + richer sidebar.
    - ✅ **C-a categories + C-b load-more (`76bbc22`):** extracted `web/components/website/ProductCard.tsx`;
      new client **`ProductGrid.tsx`** groups products by `category` (>1 cat → category sub-headings; one/none
      → flat grid, unchanged look) and shows first 8 + **"Load more"**. `ProductCard` already renders **offers**
      (MRP strikethrough + "X% OFF" badge) when `p.mrp` is set; `api.ts` Product gained optional `mrp`.
    - ✅ **C-c offers (`59a7a1a`):** migration **0016** (`products.mrp`) — **applied to Supabase + lockstep-
      verified** (mirrored in `schemaSQL`; threaded through all 6 product SQL sites + `scanProducts` + struct).
      Products editor has an **MRP** field; storefront shows **MRP strikethrough + "X% OFF"**. Per-store
      **announcement bar** (`website.Config.Announcement`, JSONB — no migration) renders atop `SiteRenderer`,
      editable in **Style & colours**.
    - ✅ **C-d Website sidebar (refined):** Website dropdown = **Overview · Design/Editor · Discounts**.
      (Products + Orders stay top-level/centralised; Preview lives inside the editor — removed from the Website
      dropdown to avoid duplicate/unnecessary entries, per owner.)
    - **✅ TIER 1 COMPLETE. ✅ TIER 2 COMPLETE** (2026-06-15). Tier 2 slices:
      - ✅ **search · category filter · sort (`ProductGrid` browse toolbar, frontend-only, 0 migration)** —
        toolbar appears once a catalogue is >8 products or multi-category; no active control = layout
        byte-for-byte unchanged (grouped or flat+load-more). (Pushed with the Discounts-manager commit.)
      - ✅ **"You may also like" related products** (`ProductDetail` + `StorefrontApp.relatedTo`,
        same-category-first, frontend-only).
      - ✅ **Discounts manager page** (`/website/discounts`) + sidebar entry (set sale/MRP per product).
      - ✅ **Stock / inventory (`34b9bf6`):** migration **0017** (`products.stock` text; additive/idempotent,
        mirrored in `schemaSQL`, threaded through all product SQL sites + `scanProducts` + struct + `api.ts`).
        Semantics: `''`=untracked (default, unchanged) · `'0'`=sold out (storefront hides buy, shows "Sold
        out") · small N → "Only N left" badge. `ProductCard` (all 3 variants) + `ProductDetail` + cart honour
        it; `QtyStepper` gained optional `max`; `addToCart` refuses sold-out & clamps to stock; Products
        editor has a **Stock** field. ⚠️ migration **0017 applied to Supabase + verified**.
      - ✅ **Coupons · delivery · GST · min order (`bca2362`):** `website.Commerce` on the site Config
        (JSONB — no migration for the settings; coupon **codes stripped** from the public payload via
        `Config.PublicView`). `Commerce.Quote` computes the breakdown (**unit-tested**); **server-authoritative**
        (amounts never trusted from the client). Migration **0018** (`orders.subtotal/discount/delivery_fee/
        tax/tax_label/coupon_code`) persists it; `amount` stays the grand total. New quote endpoints
        (`POST /public/site/{slug}/quote` + authed `/api/orders/preview/quote`) → storefront shows a live
        total + coupon box + below-min guard; CRM editor has a **Checkout & delivery** tab (₹→paise).
      - ✅ **Reviews & ratings (`5a71bb2`):** migration **0019** (`reviews` table) + `bot.ReviewStore`
        (create/list/aggregate). Public `GET/POST /public/site/{slug}/reviews` (rate-limited; product
        validated vs the store catalogue; 1–5 clamp). Public site payload includes per-product rating
        aggregates (stars on cards, no N+1). `Stars` component; `ProductCard` shows avg+count; `ProductDetail`
        has a rating summary + review list + “Write a review” form (live store only).
      - ✅ **Product variants (`a9b2f36`):** migration **0020** (`products.variants` jsonb — single option
        group `{name, options:[{label,price?,stock?}]}`). `buildOrderItems` resolves the option
        **server-side** (price from the matched option; rejects a variant product with no valid selection).
        Storefront: `variants.ts` helpers, `ProductDetail` selector (per-option sold-out + effective
        price/stock), cart lines keyed by product+option; CRM Products editor manages the group; Orders
        detail shows the chosen variant + the charge breakdown.
      - ✅ **Stock decrement on confirmed order (`4f1fc3b`):** `bot.StockStore.DecrementStockForOrder` —
        one transaction, rows locked `FOR UPDATE`, gated on the paid transition (idempotent, once per order);
        variant lines decrement the option, plain lines the product; preview/test orders never touch real
        stock. (Closes the Tier-2 inventory follow-up.)
      - ⚠️ migrations **0018/0019/0020 applied to Supabase + verified** (Render also self-migrates on boot).
      - **Next — Tier 3:** wishlist · recently-viewed · abandoned-cart WhatsApp nudges · storefront analytics ·
        blog (SEO). (See WEBSITE_V3_PLAN.md Part C.)
    - **Marketing B3 copy polish:** owner said "polish + compact FAQ" — FAQ compacted + hero done; deeper copy
      pass still optional.
- **Website Builder v3 (2026-06-13)** — [WEBSITE_V3_PLAN.md](docs/archive/WEBSITE_V3_PLAN.md) Part A, all pushed:
  - **A1+A4 (`b41f999`):** the creation wizard is now a **single screen** (business name + description +
    🎤 + website link → Generate). Template/colour pickers removed — we auto-recommend the best-fit
    template (`recommendTemplateId`) + a fitting starter colour; the owner refines in the editor. A
    **personalised "magic" build animation** (shimmer skeleton + ticking step checklist). The **editor
    opens on "Style & colours"** (moved above Business info; default tab) with the **suggested template
    sorted first**.
  - **A5 (`0a1e1d7`):** if the catalogue is **truly empty** at generation, seed **theme-matched sample
    products** (real, editable; web images via loremflickr keyword+lock) so a site never looks empty —
    `internal/bot/samples.go` `SampleProductsFor(businessType)`. Real products always take precedence.
  - **A2 (`6cee65b`):** **10 templates** now (+fresh-market, +studio-folio, +care-clinic, +boutique-luxe),
    each a **distinct combo** (hero/card/cols/radius/heading/nav) + a section-**tint** personality
    (warm / all-white editorial / grey bands) via `bandBg()` in `SiteRenderer`. Recommender expanded.
  - **A3 (`fbd114b`):** product page trust row + sticky mobile buy bar.
  - **Next (Part B):** marketing site (smartseller.in) overhaul — framer-motion + mockups, trust/FAQ,
    copy, SEO. **F1=framer-motion, F2=builder-first (done), F3=seed samples when empty, F4=+4 templates.**
- **Website v2 — stabilization (2026-06-13)** — after testing feedback:
  - **AI chat-to-edit (W-D) REMOVED** at the owner's request (it was failing only because of the
    gemini-2.5-pro thinking bug, now fixed — but removed as asked). Deleted `internal/website/edit.go`,
    the `/api/website/section/edit` route+handler, `api.editWebsiteSection`, and the editor's "Edit with
    AI" panel. Easy to re-add later.
  - **Website builder reverted to `gemini-2.5-flash` by default** (`WEBSITE_LLM_MODEL`) — faster +
    the v1-verified path; Pro is opt-in via the env var. (The pro thinking-mode fix stays in the client.)
  - **"Products not picked" diagnosed = workspace/account scoping, NOT a codegen bug.** Verified live:
    generation picks catalogue products fine (flash 12 / pro 14 product refs) for a workspace that has
    them. DB check: the 11 products live only in the **Indian Blocks Print** workspace (which has no
    website yet); the other workspace has 0 products. → generating on an empty/other account yields no
    products. Fix: generate while logged into the account that owns the catalogue, or add products there.
  - Go `build/vet/test` + web build green. The new builder wizard redesign (W-F) is **shelved/unstarted**.
- **Website v2 — Phases W-C/W-D/W-E (2026-06-13)** — three big builds from [WEBSITE_V2_PLAN.md](docs/archive/WEBSITE_V2_PLAN.md):
  - **W-C image uploads + section images:** `internal/storage` Supabase Storage `Uploader` (Disabled
    fallback) + authed `POST /api/uploads` (5MB, content-type sniffed, workspace-scoped path). Sections
    gain an optional `image` (sanitised http(s)) rendered as a hero background / split-hero panel / About
    photo; `ImageUpload` component in the editor; product-photo Upload button now works. **Needs a
    public-read Supabase Storage bucket + `SUPABASE_SERVICE_ROLE_KEY`** (reused) + `SUPABASE_STORAGE_BUCKET`.
  - **W-D AI chat-to-edit + Gemini 2.5 Pro:** `WEBSITE_LLM_MODEL` (default `gemini-2.5-pro`) builds a
    separate `websiteProvider` in `main.go` (WhatsApp bot stays on flash). `POST /api/website/section/edit`
    rewrites ONE section's content from a plain-language instruction (validated, type/image preserved,
    0 tokens/view). Editor "✨ Edit with AI" panel (type or 🎤 voice) + one-tap undo.
  - **W-E per-store customer accounts:** migration **0015** (`customers`, `customer_addresses`,
    `orders.customer_id`) + schemaSQL mirror. New `internal/customer` pkg (PBKDF2-HMAC-SHA256 hashing via
    **stdlib `crypto/pbkdf2`** — no new dep; HMAC bearer sessions; Store iface + unit tests). Public
    endpoints (own CORS + **`X-Customer-Token`**, rate-limited, generic errors): signup/login/account/
    profile/addresses. Storefront account modal (login/signup), saved addresses, order history, checkout
    auto-fill + saved-address select; orders link to the buyer; **optional login** (guests still check out).
    **Cross-store isolation** enforced by schema (unique per workspace) + workspace-scoped store calls +
    workspace-bound token. ⚠️ **run migration 0015 on Supabase; set `CUSTOMER_SESSION_SECRET` in prod.**
  - Go `build/vet/test` + `npm run build` green. Frontend needs a Vercel redeploy; backend self-migrates.
- **Website v2 — Phase W-B3 (2026-06-13):** two new templates — **Bold Shop** (food/restaurant; full-bleed
  banner hero + image-overlay tiles) and **Warm Craft** (home chef/handmade; warm hero + soft cards) — in
  the registry + `templateStyles.ts` + picker thumbnails + keyword recommender. 6 templates total.
- **Website v2 — Phase W-B2: in-editor template switcher + suggestion (2026-06-13, frontend-only)** —
  the editor's **Style & colours** tab now lets the owner switch template instantly (W-B1 made it a
  **0-token re-skin** — same content, new look, live preview updates) and badges a **"✨ Suggested"**
  template via `recommendTemplateId` (a deterministic keyword classifier over name/tagline/about — 0
  tokens, instant) with a one-tap "Use the suggested style". (`templateStyles.ts` + `editor/page.tsx`.)
  The LLM `recommended_template` fold-in is parked as optional. Web build green.
- **Website v2 — Phase W-B1: templates actually look different (2026-06-13, frontend-only)** — new
  `web/components/website/templateStyles.ts` registry maps each template id → hero/card/layout/typography
  **variants**; `SiteRenderer` now reads `config.template` and renders the shared section primitives with
  those variants (classic = centered hero + elevated cards; modern-grid = split hero + image-overlay
  cards + denser grid; elegant = editorial hero + flat cards + uppercase tracked headings; minimal =
  compact hero + flat cards + roomy 2-col). **Colour still comes from the theme** (orthogonal); render is
  still **0 tokens/view**; unknown/empty template → classic **fallback** (behaviour-preserving, live
  storefront safe). Web build green. Pending in W-B: AI `recommended_template` (W-B2) + new business-type
  templates (W-B3). Visual check on the Vercel preview (local storefront render needs Postgres+auth).
- **Website v2 — Phase W-A quick wins (2026-06-13, frontend-only, needs Vercel redeploy)** — first slice
  of [WEBSITE_V2_PLAN.md](docs/archive/WEBSITE_V2_PLAN.md):
  - **W2 cart quantity made visible:** new reusable `web/components/website/QtyStepper.tsx` (premium
    Shopify-style pill — framed track, theme-`primary` glyphs, bold count, hover/press + a11y) replaces
    the tiny grey inline steppers in the cart drawer (`StorefrontApp.tsx`) and product page
    (`ProductDetail.tsx`); cart rows now show a per-line total so qty's effect is obvious (count also
    stays visible via the sticky header cart badge).
  - **W1a template clarity:** added `best_for []string` (+ populated `business_type`) to the Go template
    registry (`internal/website/templates.go`) → flows through `/api/website/templates` (no handler
    change) → shown as "Great for…" chips in the `/website/new` picker; `WebsiteTemplate` TS type gains
    `best_for`; `TemplateThumb` now renders a **distinct** mini-layout per template (header height/grid
    density/spacing) instead of a recoloured copy.
  - **Deferred to W-B** (next): business-type filter chips, AI `recommended_template`, and truly distinct
    template **layouts** (templates still render via one `SiteRenderer` today). Go + web builds green.
- **Responsive CRM shell (2026-06-12)** — the console is now mobile/tablet/laptop friendly:
  - New `components/SidebarContext.tsx` holds `collapsed` (desktop icon-rail, persisted in
    `localStorage` as `od-sidebar-collapsed`) + `mobileOpen` (off-canvas drawer); drawer auto-closes
    on route change; `isDesktop` (matchMedia, behaviour-only) decides rail-click = expand vs toggle.
  - `Chrome.tsx` wraps the shell in `<SidebarProvider>`, adds a `lg:hidden` mobile top bar
    (hamburger + brand) and a tap-to-close backdrop.
  - `Sidebar.tsx`: `fixed` drawer (`-translate-x-full`/`translate-x-0`) on mobile, `lg:sticky` rail
    on desktop; collapse toggle in the logo row; collapsed rail = icon-only (`lg:` gated so the mobile
    drawer always shows labels), badges become a dot, sections expand-on-click.
  - Conversations page: fixed `260px+1fr` grid → master/detail on mobile (list → tap → thread with a
    back button), two columns at `lg`.
  - Responsive page padding (`p-8` → `p-4 sm:p-6 lg:p-8`) across all page roots; admin tables wrapped
    in `overflow-x-auto` + `min-w`; search inputs `w-full sm:w-64`; stray `grid-cols-2` given a
    `grid-cols-1` base. Web build green. **Frontend-only — needs a Vercel redeploy.**
- **CRM UX polish (2026-06-07)** — 7 console tweaks:
  (1) dashboard **Products** stat card; (2) fixed invisible white Quick-Action text in light mode
  (the `.text-white[style*=background]` rule was keeping CTA-style buttons white — switched to
  `var(--text-primary)`); (3) dashboard **"Your Links"** card (website storefront link + **wa.me**
  WhatsApp link + web bot-chat link); (4) redesigned WhatsApp-overview **Manage** cards (accent
  icon tiles + hover lift, `.action-card` CSS); (5) **search + sort** (Recent/Needs reply/Most
  active) on the chats contact list; (6) Settings **"Chat on WhatsApp"** wa.me deep link with an
  editable pre-filled message; (7) reworded the behaviour-prompt helper (`PromptTips`).
  Backed by a new **dialable WhatsApp number** field — `bots.whatsapp_number` (migration `0012`,
  mirrored in `schemaSQL`, additive/idempotent), exposed on `BotConfig` + Settings input.
  Migration `0012` **applied to Supabase & verified** (2026-06-07). Frontend needs a Vercel
  redeploy to ship; backend (Render) self-migrates via `schemaSQL` on boot.
- Webhook (verify + signature + async), WhatsApp text + interactive taps + AI flow.
- Gemini two-layer generate→validate→self-correct (temp 0.4, thinking off).
- AI-judged templates + **products** as catalogue source (server-substituted exact data).
- AI **bot generation from a URL** (scrape → structured prompt + templates + products), any
  business type; always synthesizes a greeting.
- Inbound dedup; delivery/read ✓✓ status.
- **Dashboard Phase 1** — events (orders/enquiries), `/orders` page, stats, staff reply.
- **Dashboard Phase 2** — products table + `/products` CRUD + runtime catalogue/cards + gen auto-fill.
- **Dashboard Phase 3** — token usage: providers return tokens → `bot_usage` → "Tokens" stat.
- **Dashboard Phase 4** — tabbed bot workspace at `/bots/[id]`: `layout.tsx` (client) renders a
  bot-name header + tab bar (Overview | Conversations | Orders | Products | Settings); editor moved
  to `settings/page.tsx`; new Overview `page.tsx` (stat cards + summary + Enable/Delete); per-page
  back-headers trimmed; dashboard cards link to the workspace; `BotModal` removed (superseded).
- **User guide** — the in-app **Documentation Center** at `/help` (app.smartseller.in/help), sourced from `web/lib/help/`; `GUIDE.md` is now a pointer to it.
- **Phase 0** — product **descriptions** now fed to the LLM (`productInstructions`) so it
  recommends the best-fit item, not just name/price.
- **Phase A — decouple WhatsApp + in-app test chat** (done): `phone_number_id` nullable + partial unique index (migration `0002`, mirrored in
  `schemaSQL`); `buildRegistry` skips number-less bots (indexed by ID via `Registry.ByID`), so a
  draft bot can't break the live bot's routing; channel-agnostic `Processor.Reply()` core +
  `TestReply()`; authed `POST /api/bots/{id}/message`; `/bots/[id]/test` chat tab; setup wizard's
  number is optional and create lands in the test chat. Regression-tested.
- **Token optimization + cost** — history window 20→12, catalogue capped at 60 in the prompt;
  per-bot **Tokens + estimated Cost** on Overview (`bot_usage.calls`, `CostPerMillionTokens`,
  `LLM_COST_PER_MTOK`). Test-chat tokens are excluded from a bot's cost. See [TOKENS.md](docs/reference/TOKENS.md).
- **Process docs** — [TEAM.md](docs/reference/TEAM.md) (roles + SOP + definition-of-done) and a senior-engineer
  review gate are now part of the workflow.

- **Phase B — Connect WhatsApp** (done): per-bot **encrypted** `access_token` (AES-256-GCM, key
  from `ENCRYPTION_KEY`) — write-only over the API, never returned (UI shows `whatsapp_connected`);
  per-bot `whatsapp.Client` via `SendAs` with **global-token fallback**; "Connect WhatsApp"
  Settings card (number + token). Migration `0003`. ⚠️ **Set `ENCRYPTION_KEY` (32-byte hex/base64)
  in Render** or connecting a per-bot token errors (global token still works). Passed senior review.
- **Phase C — inbox quality** (done): failure reason on ⚠ (Meta `errors[]` → `messages.error_reason`,
  migration `0004`, hover tooltip + inline note); template **description** field in the editor; staff
  **quick replies** + **product** chips in the chat panel behind an insert-menu button; conversation
  thread fixed height + auto-scroll to latest. Documents media type **deferred**.
- **Product image reliability** (done): the LLM no longer emits raw/hallucinated image URLs
  (`FormatInstructions` offers `product`/`catalogue`, `dropRawImages` guard); the server uploads the
  catalogue image to WhatsApp **by media-id** (`UploadMediaFromURL`, browser UA, `Accept: jpeg/png`
  so content-negotiating CDNs return JPEG), with a text-card fallback. Test chat renders any https
  image. Verified end-to-end in prod.
- **Phase D — dashboard totals** (done): `GET /api/stats` (`AggregateStats`) → bots/active,
  conversations, products, orders/enquiries, needs-reply, tokens + ₹ cost (the endpoint also
  returns recent conversations, currently unused by the UI); dashboard shows a totals row.

- **Phase E — public link + widget** (done, security-reviewed): per-bot `public_enabled` (default
  OFF) → `/public` router (own CORS): `GET /public/bots/{id}` (name only) + `POST /public/chat/{id}`.
  Guardrails: per-IP + per-bot rate limits, atomic reserve-then-act daily cap (`public_usage`,
  `PublicDailyMessageCap=500`), input cap, notify filtered from public replies. Web channel
  (`messages.channel`, `web:<uuid>`); public `/chat/[botId]` page (no chrome); Settings
  "Share & embed". Migration `0005`. ⚠️ Rotate the Gemini key before heavy public traffic.

- **Marketing website** (`site/`) — done & pushed. Full SmartSeller landing page (Next.js 16,
  Tailwind v4, port 3001). Sections: Nav (scroll-aware, mobile drawer), Hero (dark bg + WhatsApp
  phone mockup), Problem (3 pain cards + advantage callout on "no website"), Features (4 pillars:
  Website Builder with SEO inside, WhatsApp AI, Instagram, Digital Marketing), How It Works
  (3 stages × 3 steps: website → WhatsApp → Instagram), Pricing (per-product à la carte + All-Access —
  [PRODUCTS_PLAN.md](docs/plans/PRODUCTS_PLAN.md)),
  CTA Banner ("every channel" messaging), Footer. Deploy: new Vercel project, root dir = `site/`.

- **CRM dark sidebar shell** (done, 2026-06-06, commit `ef0038f`) — full visual overhaul of `web/`:
  - **Color palette**: `#080E1C` sidebar + `#0D1526` content + `#f97316` orange accent — matches
    the marketing site hero exactly so the CRM feels like the same product.
  - **`web/components/Sidebar.tsx`** (new): left sidebar with logo, collapsible WhatsApp sub-nav
    (6 items), locked Instagram/Marketing with lock icons, user avatar + email + sign-out.
    Active nav item highlights in orange (`var(--brand-soft)` bg).
  - **`web/components/Chrome.tsx`** rewritten: sidebar layout for authenticated routes; `/chat/*`
    and `/login` bypass the sidebar.
  - **`web/app/globals.css`**: CSS custom properties (`--bg-sidebar`, `--bg-card`, `--brand`,
    `--border`, `--text-muted`, etc.) matching the site palette. Dark scrollbar. Fade-up animation.
  - **Dashboard** (`web/app/page.tsx`): 3 stat cards (Conversations · Orders & Enquiries · Needs
    Reply — cost card removed); bot chat link + copy button; 4 quick-action buttons; 4-pillar
    channel status cards (WhatsApp active/disabled/not set, Website coming soon, Instagram locked,
    Marketing premium); orange "WhatsApp not connected" callout.
  - **Bot workspace** (`web/app/bots/[id]/layout.tsx`): simplified — tab bar removed, sidebar
    handles navigation.
  - **All sub-pages dark-themed**: chats and test-chat use WhatsApp dark colors (`#0B141A` chat bg,
    `#005C4B` outbound, `#202C33` inbound — matching the site phone mockup). Orders, Products,
    Settings, Overview all use dark cards with orange/emerald accents.
  - **New pages**: `/website` (store URL + products tile + coming-soon tiles), `/instagram`
    (locked teaser with feature list), `/marketing` (premium add-on CTA, mailto link).
  - **Login page**: branded dark screen (navy bg, logo, orange button, gradient blobs).
  - **`CRM_PLAN.md`**: full cross-functional team planning document (sidebar map, dashboard layout,
    onboarding tour 5-step spec, build order, definition of done).
  - Build: `npm run build` — zero errors, all 15 routes generated. Deployed Vercel auto-deploy.

## ✅ Phase F — DONE (deployed 2026-06-07, commit `c916353` + follow-up)

Phase F is fully shipped. All items below are complete:

### Workspace isolation (migration 0006, in production)
- `workspaces` table (id, owner_id, name, plan, timestamps) — live in Supabase
- `workspace_id` FK on `bots` — NOT NULL, backfilled for all 5 existing bots
- `requireWorkspace` middleware auto-creates workspace on first JWT request
- All user-facing routes (`/api/bots`, `/api/stats`, etc.) are workspace-scoped
- `/admin/*` routes bypass workspace filter (admin sees everything)
- `GET/PUT /api/workspace` — user can read/rename their workspace
- `GET /api/admin/workspaces` — admin sees all workspaces with channel status + bots

### Self-serve signup
- `/signup` page — email + password via Supabase, email confirmation flow
- Site CTAs wired: "Start Free Trial" → `/signup`, "Login" → `/login`

### Settings
- Settings page shows plan from `workspaces.plan` (not hardcoded)

### Admin panel — workspace visibility (latest addition)
- **`/admin`** overview: Workspaces + WA-Active stat cards, Workspaces quick link
- **`/admin/workspaces`** — new page: all workspaces with owner, plan, channel status
  grid (WhatsApp active/inactive/not_connected, Website/Instagram/Marketing), bots chips
- **`/admin/users`** — WhatsApp channel status column + bot count, "Workspace view →" button
- **`/admin/users/[userId]`** — workspace card with 4-channel status grid, bots filtered
  to that workspace (possible because `BotConfig` now carries `workspace_id`)

## 🔜 REMAINING (do next, in order)

### ⭐ NEXT MAJOR WORK — Shared Catalogue + Website Builder + Orders/Payments

**Full plan: [WEBSITE_PLAN.md](docs/archive/WEBSITE_PLAN.md)** (drafted 2026-06-07, core scope LOCKED). A new
session continuing this work should start here. Two coupled initiatives, in order:

**Phase F.5 — Shared Product Catalogue — ✅ BUILT 2026-06-07 (code complete; deploy gated on migration).**
Products were bot-owned (`products.bot_id`). Re-parented to the **workspace** so one catalogue feeds
WhatsApp + Website + Instagram ("add once, sell everywhere"). What shipped:
- Migration `0007_products_workspace.sql`: `products.workspace_id` (nullable → backfill from
  `bots.workspace_id` → enforce NOT NULL manually after verify); `bot_id` relaxed to nullable
  (workspace rows carry no bot). Mirrored in `schemaSQL`. Additive/idempotent.
- Backend: `ProductWorkspaceLister` + workspace-scoped CRUD (`ListProductsByWorkspace`,
  `SaveProductInWorkspace`, `DeleteProductInWorkspace`, `ReplaceProductsInWorkspace`) on
  `PostgresStore`. `Processor.loadCatalogue(b)` reads by the bot's `workspace_id` (falls back to
  bot-scoped in file/dev mode). Catalogue/substitution logic unchanged — only the source query.
  Unit tests: `processor_test.go` (workspace preferred over bot-scoped, fallback, nil store).
- API: top-level `/api/products` GET/POST/PUT/DELETE (workspace-scoped via `workspaceFromCtx`);
  bot-scoped `/api/bots/{id}/products` kept as aliases (now also workspace-scoped); generation
  product seeding writes the workspace catalogue.
- Frontend: top-level **Products** sidebar item + `/products` page (shared-catalogue editor +
  "add once, sell everywhere" callout); WhatsApp Products sub-tab → pointer page; dashboard/overview
  product links → `/products`; `api.ts` `listCatalogue`/`saveCatalogueProduct`/`deleteCatalogueProduct`.
- **⚠️ BEFORE DEPLOY:** run `migrations/0007` on Supabase, run the backfill, verify
  `SELECT COUNT(*) FROM products WHERE workspace_id IS NULL` = 0, then `ALTER ... SET NOT NULL`.
  **Live-bot gate:** confirm `indian-blocks-print` still answers AND lists its catalogue.

**Phase G1 — Website Builder MVP — ✅ BUILT 2026-06-07 (migration 0008 applied; deploying).**
AI-assisted, template-based, Shopify-style. Flow shipped: pick template → describe (type **or 🎤
voice**) → pick theme → **ONE** AI generation → section editor → publish to `<slug>.smartseller.in`.
- **TOKEN RULE honoured:** the LLM emits **content JSON only, never HTML/CSS** (`internal/website`
  meta-prompt). Templates are static React (`SiteRenderer`); render = pure substitution =
  **0 tokens/view**. **Live-verified: one site ≈ 1.9k tokens.** Editing = direct JSON edits, 0 tokens.
  Reuses the Generator→Validator loop + `internal/scrape` (the "paste your site" option).
- Backend: `internal/website` (config+Validate, 4 templates, 6 theme presets, generate, store iface);
  `bot.PostgresStore` implements `website.Store`; APIs `GET /api/website`, `/api/website/templates`,
  `POST /api/website/generate`, `PUT /api/website`, `POST /api/website/publish|unpublish`, public
  `GET /public/site/{slug}` (rate-limited, cached, read-only, 0 LLM). Migration `0008_website.sql`
  (`website_config`, one per workspace, D6) — applied to Supabase + mirrored in `schemaSQL`.
- Frontend: `/website` overview (status + live URL + copy), `/website/new` 4-step wizard (full-screen,
  VoiceInput), `/website/editor` (section list + reorder/visibility/add/delete + live preview +
  per-section/business/theme panels + publish modal), public SSR `/storefront/[slug]` (SEO metadata,
  Chrome-bypassed), `SiteRenderer` shared by preview + storefront, Website sidebar dropdown
  (Overview · Design/Editor). `provider` passed into `httpapi.NewServer` for one-shot generation.
- **Deferred to G2:** Vercel wildcard subdomain (DNS — preview via `/storefront/<slug>` now), Domain/
  SEO/Analytics/Settings sidebar tabs, per-section "rewrite copy", more templates/sections.

**Phase G1.5 — Orders & Payments — ✅ BUILT 2026-06-07 (sandbox; migrations 0009/0010/0011 applied).**
The storefront is now a real e-commerce store, not a WhatsApp funnel:
- **internal/payment** — pluggable `payment.Provider` + `DummyProvider` (sandbox pay screen with
  success/fail; server-confirms via `Verify`). `PAYMENT_PROVIDER` env (default dummy); Razorpay later
  (OQ-10 locked) = config + one adapter. Wired into `httpapi.NewServer`.
- **Data** — migration `0010` (`orders`: items jsonb, amount in **paise**, status, payment_status,
  payment_ref unique-per-provider), `0009` (`products.kind` product|service), `0011`
  (`products.images` gallery). All mirrored in `schemaSQL`, applied to Supabase.
- **Public commerce APIs** (rate-limited, own router): `POST /public/site/{slug}/order` (amount
  computed **server-side** from the catalogue), `/pay/{ref}`, `/pay/{ref}/confirm` (server-verified,
  idempotent), `GET /order/{ref}`. **Admin**: `GET /api/orders`, `/api/orders/{id}`,
  `PUT /api/orders/{id}/status` → WhatsApp update via `ManualReply` (24h-window caveat, OQ-9).
- **Storefront** — header nav (Shop/About/Contact + cart), product **quick-view modal** (image
  gallery, qty, Add to cart / Order now; services → **Book now**), cart drawer, checkout form,
  sandbox **pay screen**, confirmation. `SiteRenderer` is now an e-commerce layout (shared by the
  editor preview + public store); `StorefrontApp` (client) owns cart/checkout/pay state.
- **CRM** — `/orders` inbox (web+whatsapp source-tagged, status stepper → WhatsApp) + sidebar
  **Orders** item. Products editor: **product/service** toggle + **multiple photo URLs** + disabled
  **Upload** (storage later). Templates reframed as **visual styles** (no business-type lock).
  VoiceInput is **continuous** (60s cap, manual stop); description capped **1000 chars**; **full-tab
  Preview** at `/website/preview`.
- **Remaining (G2):** real Razorpay adapter + Meta HSM templates for out-of-window updates; photo
  upload/storage; per-section "rewrite copy"; wildcard subdomain.

**(Original plan) Phase G1.5 — Orders & Payments (D8).** Website checkout → payment screen → order in the CRM →
fulfilment status updates pushed to the customer on **WhatsApp**. (The user's "orders vendor, track
from there, update on WhatsApp" system.)
- **Pluggable `payment.Provider`** (mirrors swappable `llm.Provider`): **DummyProvider / sandbox
  Paytm-style screen NOW** (test the whole loop with fake payments + a fail path), real
  Paytm/Razorpay swapped in later with no rework. `PAYMENT_PROVIDER` env, default `dummy`.
- Migration `0009_orders.sql` (`orders`: items jsonb, amount in **paise/integer**, status,
  payment_status, payment_ref). Amount computed **server-side** from the catalogue; payment
  **server-confirmed** via `provider.Verify` (never trust a client "paid"); idempotent on
  payment_ref; gateway callbacks signature-verified.
- CRM **Orders inbox** (web + whatsapp, source-tagged) + status stepper; status change sends a
  WhatsApp update via existing `whatsapp.Client.SendAs`. **24h-window caveat** (DESIGN §3): free-form
  only inside 24h; Meta-approved HSM templates needed for out-of-window updates at real go-live.
- **Zero LLM tokens** in the entire order/payment/notification path (all deterministic code).

Decisions locked: D1 (re-parent products), D2 (section editor), D7 (3–4 templates), D8 (orders +
payments, dummy now). D3–D6 are sensible defaults; open questions OQ-1…10 in WEBSITE_PLAN §13.
Build order: **F.5 → G1 → G1.5 → G2** (more templates + real gateway). Each phase ships independently;
every schema change is additive/idempotent + mirrored in `schemaSQL` + carries the live-bot gate.

### Phase F — Still outstanding

#### 1. Onboarding tour (5 steps, `react-joyride`)
- Fires on first login (`localStorage` flag `onboarding_complete`)
- Steps: Dashboard → WhatsApp sidebar → Conversations tab → Test Chat tab → Celebration card
- Re-launchable from Help page ("Take the tour again")
- See [CRM_PLAN.md](docs/archive/CRM_PLAN.md) §3 for full step content

#### 2. Settings page — account name field
- Allow users to set their workspace name (already backed by `PUT /api/workspace`)
- Currently only shows email + password change + plan

### After the website/orders work
- **Website builder + orders/payments** — see the ⭐ section above + [WEBSITE_PLAN.md](docs/archive/WEBSITE_PLAN.md)
  (this is now the next major build, not deferred).
- **Per-product packaging + billing** — ⭐ **ACTIVE PLAN: [PRODUCTS_PLAN.md](docs/plans/PRODUCTS_PLAN.md)** (signed
  off 2026-06-20). The 5 pillars become 5 sellable products (à la carte **₹99/mo · ₹1,200/yr** each +
  **All-Access ₹299/mo · ₹2,999/yr**, all **admin-configurable**); **free test forever, pay to go live**;
  multi-select signup; per-product entitlements (`workspace_products`, migration `0026`) gated server-side
  on the go-live endpoints; **admin panel grants/revokes + edits prices**; platform Razorpay (one-time
  period MVP). Backfill-before-enforce keeps the live bot/storefront safe. Build order S0→S5.
- **Instagram automation** — Meta Graph API, DM auto-replies, comment funnels — Phase H.
- **Documents media type** + native Shadow-DOM widget — on demand.
- **Rotate the Gemini key** before heavy public traffic.

## 📌 Conventions / gotchas (also in CLAUDE.md)
- Bot config lives in **Postgres**; editing `bots/<id>/` files needs `go run ./cmd/syncbots`
  + a Render redeploy to take effect. Running bot reads config from DB.
- `NEXT_PUBLIC_*` env bake at build → redeploy Vercel after changing.
- One WhatsApp number = one bot. Live bindings: `indian-blocks-print` → test number (ACTIVE);
  `looks-salon`/`barber`/`demo` → placeholder/parked.
- New message types are server-substituted before send: `template`, `catalogue`, `product`;
  `notify` is filtered out (flags an event). Add validation in `outbound.Validate` + parse
  in `outbound/schema.go` for any new type.
- Outbound store is per-message with wamid; status webhook updates it (no downgrade).

## Pending product asks (backlog)
- Custom domain (`api.` → Render, `app.` → Vercel; then set Meta webhook once).
- Rotate the Gemini key (it was committed in `.env.example` history earlier).
- Optional: refresh `looks-salon`'s prompt (generated before the structured-prompt + kind fixes).
- Later: River queue, multi-tenancy (`tenant_id` on `bots`), per-conversation agent-mode (pause bot).
