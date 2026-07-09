# WEBSITE_DOMAINS_LANDING_PLAN.md — your own domain + landing-page mode

**Status:** 🟡 SCOPED — pm-tech-lead 2026-07-09, awaiting founder sign-off on §8.
**Owner:** the agent team via the dev-flow board (development slug: `website-domains-landing`).
**Derives from:** the founder's brief (2026-07-09: the two remaining website-builder gaps) +
[MANIFESTO_ALIGNMENT.md](../../MANIFESTO_ALIGNMENT.md) — subordinate to [MANIFESTO.md](../../MANIFESTO.md).
**Sits after:** [WEBSITE_V4_PLAN.md](WEBSITE_V4_PLAN.md) S1–S10 (shipped); honours the same freeze +
byte-identity constraints.

---

## 0. The founder's brief (2026-07-09)

Two gaps close the website builder: **(1) custom domains** — a merchant connects `www.theirbrand.com`
to their storefront (today only `<slug>.smartseller.in` works, via the Vercel wildcard +
`web/middleware.ts`); **(2) landing-page-only mode** — a user who wants a simple business site, not a
store: no products/cart/checkout pressure, WhatsApp enquiry as the conversion path.

## 1. North Star

- **Custom domains → Conversion + Customer Satisfaction + Revenue.** A real domain is the #1 "is this
  a real business?" trust signal; it's table stakes vs Shopify/Dukaan (both ship connect-domain). It
  deepens lock-in on the paid Website product (pay-to-go-live → now pay-to-own-your-brand).
- **Landing mode → activation width.** Salons, clinics, coaches, tutors — a huge share of Indian SMBs
  don't sell SKUs online. Today the builder pressures them into a product grid. Landing mode turns
  them into publishes (→ paid) and WhatsApp leads (→ the platform's core loop). Lead gen via WhatsApp
  IS the landing page's conversion event — no new pillar needed.

## 2. Verified platform facts (Vercel) — do not re-derive

Verified against Vercel docs 2026-07-09 (research links in §Sources):

- **Add domain to project:** `POST /v10/projects/{idOrName}/domains` body `{"name":"www.brand.com"}`
  (+ `?teamId=` if a team). 400 if already on THIS project; if the domain is **in use by another Vercel
  account**, the response carries a `verification` challenge (TXT on `_vercel.<domain>`) — completing
  it allows use WITHOUT moving the domain (the 409-conflict flow).
- **Trigger verification:** `POST /v9/projects/{idOrName}/domains/{domain}/verify`.
- **Status:** `GET /v9/projects/{idOrName}/domains/{domain}` → `verified`;
  `GET /v6/domains/{domain}/config` → `misconfigured` boolean + the **recommended DNS values**.
- **⚠ DNS values are NOT stable constants.** Vercel migrated from apex A `76.76.21.21` to
  `216.198.79.1`, and subdomain CNAMEs are now **per-project** (e.g. `d1d4fc829fe7bc7c.vercel-dns-017.com`;
  legacy `cname.vercel-dns.com` still resolves). **LOCKED: never hardcode DNS values — the Domain tab
  displays exactly what the Vercel config endpoint returns** (`recommendedIPv4`/`recommendedCNAME`).
- **SSL:** auto-issued per-domain once DNS points; no action from us. Copy: "DNS changes can take up to
  24–48 hours" (usually minutes).
- **Removal:** `DELETE /v9/projects/{idOrName}/domains/{domain}`.
- **Plan cap:** Hobby = **50 custom domains per project**. Fine for v1; Vercel Pro is the scale path (§8.4).
- Wildcard `*.smartseller.in` (nameserver-verified) is untouched — customer domains are ADDITIONAL
  project domains; both routing paths coexist in the one `web/` project.

## 3. Decisions (locked at scope time)

1. **One custom domain per site, v1.** `UNIQUE(workspace_id)` + global `UNIQUE(lower(domain))` — a
   domain maps to exactly ONE store, ever. Apex + `www` handled as a pair (§4.2), stored as one row.
2. **We connect domains; we don't sell them (v1).** Merchant buys at GoDaddy/Hostinger/etc.; we show
   records + verify. Domain reselling = possible later revenue line (§8.3).
3. **Custom domain rides the existing Website entitlement** — attach requires the site to be
   **published** (which already requires the paid product). No separate SKU unless founder says so (§8.1).
4. **Once active, the subdomain 308-redirects to the custom domain** (path-preserving). Dual-serving
   splits link equity and confuses WhatsApp shares; canonical + OG + sitemap + JSON-LD all move to the
   custom domain. Detach instantly restores the subdomain (it never stops being attached).
5. **Middleware never trusts an arbitrary Host.** Custom hosts resolve ONLY through a verified-domains
   lookup (backend-sourced, cached). Bonus containment: Vercel won't route a host that isn't attached.
6. **Landing mode is a config field, not a fork.** `Config.Kind` (`omitempty`, `""` = store) — legacy
   configs stay **byte-identical** (same golden-test tripwire as v4). One renderer, one editor, one
   publish pipeline; `kind` only gates commerce chrome, commerce endpoints, and the generation recipe.
7. **The wizard ASKS; the AI does not infer.** One extra tap ("Online store" / "Simple website —
   landing page", default store; pasting a store URL auto-selects store). A wrong inference mis-sets
   the whole site chrome; a tap is cheaper than a surprise. Wizard stays two-input + one choice.
8. **Landing → store is a supported flip** ("Turn on selling" in editor settings), purely additive.
   Store → landing warns if orders exist (orders/CRM history kept; checkout just hides).

## 4. Part 1 — custom domains

### 4.1 Data model (migration `0021_custom_domains.sql` — 0019/0020 are taken by the Brain session)

New table `website_domains`: `workspace_id` (FK, **UNIQUE** — one per site) · `domain` TEXT (lowercase,
**UNIQUE**) · `www_pair` BOOL · `status` TEXT (`pending_dns` | `active` | `error` | `conflict`) ·
`verification_txt` TEXT NULL · `dns_records` JSONB (echoed from Vercel's config endpoint) ·
`last_checked_at` / `created_at` / `verified_at`. Separate table (not columns on the site row): the
attach/verify/detach lifecycle + audit is its own thing; `UNIQUE` does the two uniqueness jobs.

**Hostname validation (server, strict):** lowercase; RFC-1123 labels; must contain a dot; ≤253 chars;
ASCII v1 (IDN rejected, §8.5); deny-list `smartseller.in` + `*.smartseller.in` + `vercel.app` +
`vercel-dns*` + IP literals + `localhost`. Normalise `https://`, paths, trailing dots out of input.

### 4.2 The flow (Shopify/Dukaan-familiar)

1. Merchant opens **Website → Domain** (an in-page tab inside the existing `/website` workspace —
   **freeze-checked:** no new sidebar item, no new top-level route; same pattern as Overview/Editor).
2. Pastes `www.theirbrand.com` (or apex). Backend validates → `POST /v10 projects/domains` for the
   typed host **and its sibling** (apex↔www; sibling attached with Vercel's redirect-to-primary) →
   reads `GET /v6/domains/{domain}/config` → stores + returns the records: **A `<recommendedIPv4>`**
   for apex, **CNAME `<recommendedCNAME>`** for www (+ the `_vercel` TXT if Vercel returned a conflict).
3. The tab shows a copy-paste DNS table + registrar hints (GoDaddy first) + "usually minutes, up to 24–48h".
4. **"Verify" button** → backend `/verify` + re-read config/status → updates `status`. Polling is
   click-driven + one lazy server recheck when the tab loads and status is `pending_dns` (no cron).
5. On `active`: celebrate (activation event `domain_connected`), storefront serves on the custom
   domain, subdomain 308s, canonical/OG/sitemap move over.
6. **Detach:** button → Vercel DELETE (both siblings) → row deleted → caches expire (≤5 min) →
   subdomain is primary again. Unpublish does NOT detach.

### 4.3 Serving: middleware host→slug resolution (the hot path)

- `web/middleware.ts` gains a second branch: host is not `*.smartseller.in`, not reserved, not
  `*.vercel.app`/localhost → resolve host→slug → path-preserving rewrite to the SAME
  `/storefront/<slug>/…` tree (one route tree — no duplicate screens).
- **Caching (locked):** per-edge-instance in-memory Map (TTL **300s positive / 60s negative**) → on
  miss, ONE fetch to a new `GET /public/resolve-domain?host=…` → `{slug}` **only for `status='active'`
  rows**, `Cache-Control: public, s-maxage=300`, per-IP rate-limited, tiny indexed lookup (+ 60s
  in-process cache backend-side). No Redis. Vercel bounds the blast radius (unattached hosts never reach us).
- **Links + canonical:** `storeBasePath()` (`web/lib/storefront.ts`) returns `/storefront/<slug>` for
  non-subdomain hosts today — a custom-domain page would emit broken links. Fix at the source: the
  public site payload gains `custom_domain` (when active); `storeBasePath`/`storeURL` return
  `""`/`https://<custom_domain>` when set. `storeURL` is the single canonical-origin source — one change
  moves canonical, OG, JSON-LD, sitemap, and `pageMetadata` for all S9 pages at once.
- **Subdomain 308:** in the SSR storefront pages off the already-fetched payload (`custom_domain` set +
  host is the subdomain → `redirect()`, path-preserving). Zero middleware cost.

### 4.4 Ops/env

- Render env: `VERCEL_API_TOKEN` + `VERCEL_PROJECT_ID` (+ `VERCEL_TEAM_ID` if applicable). **Token is
  account/team-scoped — server-side only, never in the web build.**
- **File-ownership seam:** the parallel Brain session owns `internal/config` + `cmd/server/main.go`. The
  new `internal/vercel` client (stdlib HTTP, leaf pkg) reads its env via `os.Getenv` inside the package
  v1 so NO shared file is touched; migrate to `internal/config` in a follow-up once that session lands.
- Failure modes: Vercel 400 already-on-project (idempotent re-attach) · conflict/other-account →
  `status='conflict'` + TXT challenge · Vercel 5xx/rate-limit → status unchanged + "try again" ·
  stale-cache after detach ≤5 min.

## 5. Part 2 — landing-page mode

### 5.1 Model

- `Config.Kind string ` + "`json:\"kind,omitempty\"`" + ` — `""` = store (legacy byte-identical; golden
  tests are the tripwire), `"landing"` = landing. `Validate()` normalises anything else to `""`. No
  migration — it lives in the config JSONB like every v4 field.
- **What changes when `kind="landing"`:**
  - **Generation recipe** (a branch in the generator prompt; validator untouched): hero → value props
    (`multicolumn`/`image-with-text`) → proof (`gallery`/`before-after`/`google-reviews`) →
    `testimonials` → `faq` → **strong WhatsApp CTA** (`whatsapp-banner`/`booking-cta`) →
    `contact`/`hours-location`. NO product grid, NO price-list by default. The S4/S6 library is already
    the complete landing toolkit — zero new section types.
  - **Storefront chrome:** `StorefrontApp` passes no cart/account handlers (header buttons already
    conditional in `SiteRenderer`); cart/checkout client routes short-circuit home; floating WhatsApp stays.
  - **Backend hardening:** `/public/site/{slug}/order|pay|confirm` (+ quote) reject for landing sites —
    chrome hiding is UX, the endpoint block is the guarantee.
  - **Wizard:** the one-tap type choice (§3.7); landing skips the product-import lane; editor Settings
    gets "Site type" with the flip flows (§3.8).
- **What does NOT change:** publish/pay-to-go-live · SEO/OG/share cards (JSON-LD emits `LocalBusiness`
  instead of `Store`+`Product`) · S9 pages (About/Contact) · draft/versions/autosave · Ask SmartSeller.

### 5.2 Explicitly kept out (v1)

Lead-capture/contact **forms** (Marketing pillar owns communications — WhatsApp tap-to-chat is the lead
channel) · landing-specific templates · A/B testing · multi-landing-pages per workspace.

## 6. Slices, sizes, gates

| # | Slice | Lead | Size | Ships | Gate |
|---|---|---|---|---|---|
| **L1** | Landing mode core — `Config.Kind` + validation + landing recipe + wizard type choice + editor "Site type" + backend commerce-endpoint block | backend→frontend | M | a coach/salon generates a no-store landing site end to end | Golden byte-identity (legacy `kind` absent); QA salon/tutor/clinic + landing→store flip |
| **L2** | Landing chrome + SEO polish — hide cart/account/checkout on `kind=landing`; `LocalBusiness` JSON-LD; Overview empty-state copy | frontend | S | published landing = zero commerce pressure, WhatsApp CTA prominent | QA: no checkout reachable by URL; store sites unchanged |
| **D1** | Domain plumbing — migration `0021` + `internal/vercel` client (attach/config/verify/status/detach, stdlib, env via os.Getenv) + authed `/api/website/domain` CRUD + strict validation + published gate | db→backend | M | attach/verify/detach via curl against a real test domain | security-auditor on validation/deny-list/token; Vercel-client unit tests vs recorded fixtures |
| **D2** | Domain tab UX — in-page tab: paste → DNS table (echoed values) + registrar hints + Verify + status chips + propagation copy + detach + conflict-TXT | frontend (designer spec first) | M | a GoDaddy owner connects without support | freeze check; design-QA (CRM-grade, no chip grids) |
| **D3** | Serving + SEO cutover — middleware custom-host branch + edge cache + `/public/resolve-domain` + `custom_domain` in payload + storeBasePath/storeURL awareness + subdomain 308 + sitemap/OG/canonical/JSON-LD | frontend+backend | M | `www.brand.com` serves every S9 route; subdomain redirects | **security-auditor host-spoof suite** (unverified/unknown/deny-listed never resolve; cache key = exact lowercased host); QA full-route matrix + **live-subdomain regression on every existing store** |
| **D4** | Hardening + docs — detach/expiry regression, 409-conflict e2e, activation event, /help article, Render runbook | qa | S | — | pm final review both tracks |

**Sequencing: L-track first, D-track follows (D1 may start in parallel — disjoint, new-files-only).**
L first: smaller, no external dependency, no ops prerequisite, widens activation now — and it makes
domains MORE valuable (a landing page on your own domain is the whole point for brand-first users).
D-track needs the founder to mint the Vercel token and dodges the Brain session's `internal/config` /
`cmd/server/main.go` ownership via the `os.Getenv` seam. Hard constraints carried from v4: ⛔ Meta-review
freeze (no nav/route/default-theme changes — both tracks live inside `/website` + the storefront) ·
0-token render · live bot untouched · published storefronts never change under an owner's feet.

## 7. Security notes (consolidated)

- **Host-header trust:** middleware honours a custom host ONLY via the resolve lookup returning an
  `active` row; `storefrontSlug()` string-parsing stays subdomain-only. Unknown hosts pass through
  (Vercel doesn't route unattached hosts to us at all).
- **Resolve endpoint:** public but boring — `{slug}` only (already public), active-only, per-IP
  rate-limited, 60s negative cache, no enumeration value beyond public DNS.
- **No SSRF surface:** backend talks to `api.vercel.com` only (fixed host, no user-supplied URLs).
- **Token:** Render env only; account-scoped — never logged, never in responses.
- **Landing mode:** endpoint-level commerce block (not just hidden buttons).
- **Freeze:** re-confirmed — no sidebar/nav/route additions; Domain is an in-page tab.

## 8. Founder decisions — 🔶 NEEDED

1. **Custom-domain pricing:** recommended = included in the paid Website product (Shopify/Dukaan
   parity). Alternative: separate add-on SKU. Default if silent: included.
2. **Subdomain 308-redirect once custom domain active** (recommended, §3.4) vs both live. Default: redirect.
3. **Domain reselling** (buy a domain inside SmartSeller): OUT of v1; future revenue line. Confirm out.
4. **Vercel plan:** Hobby caps 50 custom domains/project (and commercial use sits uneasily on Hobby
   ToS). Recommend budgeting Vercel Pro before domain adoption scales. Acknowledge.
5. **IDN/non-ASCII domains rejected in v1.** Confirm.

Ops prerequisite for the D-track: mint `VERCEL_API_TOKEN` + `VERCEL_PROJECT_ID` into Render env.

## 9. Kept out (both parts)

Multiple domains per site · domain transfer/registration · email/MX management ("we don't touch your
email" — only A/CNAME/TXT change) · lead-capture forms (Marketing pillar) · apex-only edge cases beyond
the A-record path · per-landing-page analytics (Insights pillar later).

## Sources
- Vercel REST: Add a domain to a project · Get a Domain's configuration · Verify project domain ·
  Adding & Configuring a Custom Domain · Configuring Custom Domains (multi-tenant) · Troubleshooting domains.
