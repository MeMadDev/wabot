# WEBSITE_V4_S10_CODE_CAGE_SPEC.md — bounded code escape hatches (custom CSS + curated embeds)

**Status:** ✅ APPROVED-FOR-BUILD (2026-07-07). **Author:** security-auditor (LEADS this slice — the gate
designs the cage). **For:** backend-engineer (the sanitizer + validator hook) + frontend-engineer (the
surface) + product-designer (the editor UX). **Parent:** [WEBSITE_V4_PLAN.md](WEBSITE_V4_PLAN.md) S10 (row +
§2.5 + §6.3, founder-LOCKED 2026-07-04). Mirrors the discipline of [embed.go](../../internal/website/embed.go)
(reconstruct-not-passthrough) and [color.go](../../internal/website/color.go) (strip-to-safe-token).

**Founder lock (do not relitigate in this slice):** S10 ships **custom CSS + a formalized curated-embed
allow-list ONLY**. Sanitized custom-**HTML** is HELD to v2 (§1 gives the founder the decision input). Raw
merchant **JavaScript is OUT permanently** (XSS/session risk on shared `*.smartseller.in`).

**Freeze-safe:** everything lives inside the existing `/website/editor` UI + the storefront renderer + the
existing `/api/website` write path + `internal/website`. No nav/route/default-theme change; the Meta
reviewer's CRM walkthrough is untouched. **0-token render** (the sanitizer is deterministic Go, never the
LLM; render = pure substitution). **No CSP change** (a `<style>` block runs no script; `style-src` already
allows `'unsafe-inline'`; no new `frame-src` host). **Published byte-identity** holds: the new Config field
omits when empty, so every legacy config marshals unchanged.

---

## 0. The one principle

**Custom CSS is DATA that restyles a sandboxed container — never code that runs.** The server is the ONLY
trust boundary: it *tokenizes* the merchant's CSS (never substring-blacklists it), *scopes* every selector
under the storefront root, *drops* every construct that can fetch/execute/exfiltrate, and *re-serializes*
from the parsed tree — so the only bytes that reach the page are style declarations the parser understood
and the cage approved. The storefront can be restyled deeply; it can neither run script, escape its
container, nor reach the CRM. And because the CRM session is a **Bearer token in `app.smartseller.in`
localStorage — no shared `.smartseller.in` cookie exists** (§1), even the *hypothetical* script path could
not read it from a storefront origin. That single origin/cookie fact is what makes the whole "code escape
hatch" idea safe to open at all.

---

## 1. HTML-viability verdict + the cookie finding (the founder decision input)

### 1.1 The #1 fact — auth-cookie scope (decisive)
The CRM authenticates with **Supabase JS created with no options** — `createClient(url, anon)` in
[`web/lib/supabase.ts`](../../web/lib/supabase.ts) — so supabase-js v2 uses its **defaults**:
`persistSession: true` + `storage = globalThis.localStorage` (confirmed in
`web/node_modules/@supabase/auth-js/src/GoTrueClient.ts`: `persistSession` default `true`, storage falls
to `localStorage` in the browser). The session (access + refresh token, key `sb-<ref>-auth-token`) lives in
**localStorage on `app.smartseller.in`**, and every API call attaches it as `Authorization: Bearer` pulled
from `supabase.auth.getSession()` ([`web/lib/api.ts`](../../web/lib/api.ts) `req()` line ~97). The Go API
verifies it via JWKS/ES256 ([`internal/httpapi/auth.go`](../../internal/httpapi/auth.go)).

**There is NO auth cookie at all** — not host-only, not domain-wide. Verified: `@supabase/ssr` is **not
installed** (only `@supabase/supabase-js`), and there is **no `document.cookie` / `cookieOptions` /
`domain:` auth code** anywhere under `web/` (grep clean). **Therefore a storefront at
`<slug>.smartseller.in` — a different origin from `app.smartseller.in` — cannot read the CRM session:
localStorage is origin-scoped, and there is no shared cookie for a subdomain to inherit.** This removes the
single catastrophic escalation (a storefront XSS stealing a CRM/admin/**Meta-reviewer** session).

*(The storefront's OWN customer-account token is a per-slug localStorage key on that store's own origin —
[`StorefrontApp.tsx`](../../web/components/website/StorefrontApp.tsx) `tokenKey` — so store A cannot read
store B's, and the CRM cannot be reached from either. It grants only that one store's customer their own
account; the merchant already owns that data in the CRM.)*

### 1.2 The storefront CSP reality
The storefront CSP ([`web/next.config.ts`](../../web/next.config.ts), scoped to `/storefront/:path*` only)
sets **`script-src 'self' 'unsafe-inline' https://*.razorpay.com`**. `'unsafe-inline'` means an injected
inline `<script>` **or** an `onerror=`/`onload=` attribute **WOULD execute** if any markup slipped through a
sanitizer. This is the hinge:
- **For custom CSS:** irrelevant to script execution — a `<style>` block runs no JS. The only script risk a
  CSS box carries is a `</style>` **breakout** back into HTML; the cage neutralizes `<`/`>` unconditionally
  (§2.4), so this is closed by construction. No CSP change is needed for S10.
- **For custom HTML:** `'unsafe-inline'` turns *any* HTML-sanitizer bypass into **live XSS**. Shipping HTML
  safely would require **also** replacing `'unsafe-inline'` with a **nonce-based** `script-src` (feasible in
  Next App Router — read a per-request nonce in middleware, propagate to Next's inline bootstrap + the
  JSON-LD `<script type="application/ld+json">` — but a real project), so that even a bypass cannot execute.

### 1.3 Residual cross-subdomain risks (weighed for BOTH paths)
Even with session theft off the table (§1.1), a `*.smartseller.in` subdomain carries platform risk:
- **Phishing / defacement** on a SmartSeller-branded domain. **CSS path:** bounded — CSS restyles only the
  merchant's own store (they already author its content); worst case is hiding "Powered by SmartSeller" or
  an overlay = an **abuse/ToS** matter, not a code exploit. **HTML path:** severe — a fake pre-Razorpay
  card-capture form or credential-phish under a trusted subdomain.
- **CSS-exfiltration of sensitive DOM.** The storefront has **no sensitive DOM to leak**: no login form
  (auth is Bearer in JS/localStorage, never in a DOM attribute), and checkout **card entry is a
  cross-origin Razorpay iframe** (CSS/JS cannot reach into it). The classic `input[value^=…]{background:url()}`
  trick matches the HTML *attribute*, not the live value a customer types, so even the checkout name/phone
  fields don't leak via CSS. Residual = a `background-image: url(https://attacker/…)` **visitor-IP beacon**,
  which is already possible today via product images (`img-src 'self' https:`) — **low, accepted** (§2.6).
- **Platform-reputation abuse:** a script path (HTML only) could serve malware / mine / run a botnet from a
  `*.smartseller.in` host → domain blocklisting that harms **every** merchant. CSS cannot.

### 1.4 VERDICT (one paragraph — take this to the founder)
**Custom HTML in v1 = KEEP v2.** The cookie finding (CRM auth is a Bearer token in `app.smartseller.in`
localStorage with **no shared `.smartseller.in` cookie**) means a storefront XSS **cannot** steal a
CRM/admin/Meta-reviewer session, so HTML would **not** be a cross-tenant or session catastrophe — but it is
**still not safe enough for v1**, because the storefront CSP ships `script-src 'unsafe-inline'`, so a single
HTML-sanitizer bypass is **live XSS on a SmartSeller-branded subdomain** (customer-PII / fake-payment
phishing + platform-reputation abuse). Shipping HTML safely needs **two** hard, never-"done" commitments —
an airtight, continuously-maintained server-side HTML sanitizer (parser-differential / mutation-XSS
resistant, a far larger surface than CSS) **and** a nonce-based CSP that drops `unsafe-inline` — both out of
scope for an S/M slice. **Custom CSS is Shopify's actual non-theme-dev code lever** (Shopify likewise does
not hand arbitrary merchants raw `<script>`), it runs no script, needs no CSP change, and fits a bounded
tokenize→scope→reconstruct cage. **Ship CSS + curated embeds now; gate custom HTML behind a dedicated
future "storefront-hardening" slice** whose entry criteria are: nonce-based storefront CSP (no
`unsafe-inline`) + an adopted, fuzz-tested HTML sanitizer + confirmed storefront-origin isolation.

---

## 2. The custom-CSS cage

### 2.1 Where it lives, and the ONE cross-language contract
- **Store (UPDATED 2026-07-08 — reconciled with the UX spec's lossless-box requirement after the S10 QA
  gate; supersedes the "one field, sanitized" wording below):** TWO **last** fields on `website.Config`
  ([config.go](../../internal/website/config.go)), both appended AFTER `ProductTemplate`, both
  `omitempty` (empty ⇒ omitted ⇒ byte-identical marshal):
  - ``CustomCSSSource string `json:"custom_css_source,omitempty"` `` — the **RAW** owner input (what the
    editor box binds to → lossless round-trip; the fix for QA D3). Capped at `maxCustomCSSBytes`. **Never
    rendered anywhere** and **stripped from `PublicView()`** — it only echoes back into the editor
    `<textarea>` value (safe: a textarea value is not an HTML/CSS sink on the privileged CRM origin).
  - ``CustomCSS string `json:"custom_css,omitempty"` `` — the **sanitized, already-scoped** output that is
    the ONLY thing rendered (public storefront + editor preview). **Server-derived:** `Validate` sets
    `CustomCSS = SanitizeCSS(CustomCSSSource).safe`. Kept in `PublicView()`.
  **Invariant (unchanged):** the RENDERED field is always server-sanitized; the RAW field is never a sink.
  This keeps the security posture identical to the one-field design while giving the owner a lossless box.
- **Scope contract (the single Go↔TS coupling):** the sanitizer emits CSS in which **every** selector is
  prefixed with a fixed root token `#ss-store`; the renderer sets `id="ss-store"` on the storefront root
  `<div>`. Export it once as `website.StoreScopeID = "ss-store"` and document that the TSX literal must
  match. **Drift fails SAFE** — if the ids don't match, the CSS simply doesn't apply (fail-closed, never
  fail-open).
- **Render:** in `StoreChrome` ([SiteRenderer.tsx](../../web/components/website/SiteRenderer.tsx), the root
  `<div style={rootStyle} className="min-h-full w-full">` ~line 381) add `id="ss-store"` and, only when
  `config.custom_css` is non-empty, emit a single
  `<style id="ss-custom-css" dangerouslySetInnerHTML={{ __html: config.custom_css }} />` **inside** that
  root. Non-empty-gated like the existing `announcement` / `FontLoader` blocks, so legacy DOM is unchanged.

### 2.2 Scoping (how a selector can never break out)
Scoping is done **server-side in the sanitizer** (never trust the client to prefix). Because the sanitizer
re-serializes from a parsed tree, a merchant cannot inject a stray `}` to close our scope and start an
unscoped rule — a `}` inside their input is just a token the parser resolves; the output is only
well-formed, scoped rules.
- Each style rule's selector list is split **at the token level** (not on the `,` byte); **every** complex
  selector is rewritten as `#ss-store <selector>`.
- `html`, `body`, `:root`, and a bare `*` as the FIRST compound are **remapped to** `#ss-store` (so
  `body{…}` styles the store root), never allowed to select the real document root / CRM `<body>`.
- `:host`, `:host-context`, `::part`, `::slotted` (shadow-DOM piercing) → the rule is **dropped**.
- `:is()/:where()/:not()/:has()` are kept — their subject stays under `#ss-store`, so they cannot reach up
  and out. (`:where()`'s zero specificity is a UX note for product-designer, not a security matter.)
- **Why this holds even in the editor preview:** the editor renders the same `<style>` on the *privileged*
  origin `app.smartseller.in` (which has **no** storefront CSP). Scoping keeps merchant CSS off the CRM
  chrome, and the `<`/`>` neutralization (§2.4) keeps a `</style>` breakout impossible on that origin too —
  making the preview safe. (CSS cannot escalate regardless; this is defense-in-depth.)

### 2.3 Sanitizer rules table (construct → action → reason)
Convention (per the builder's "clamp/drop, don't reject"): **DROP** the smallest safe unit and surface a
note; **REJECT** the whole submission only for size / untokenizable input, where dropping would be
misleading.

| Construct | Action | Reason |
|---|---|---|
| `@import` | **DROP at-rule** | Arbitrary-host fetch + data exfil + pulls in un-sanitized CSS. |
| `@charset`, `@namespace` | **DROP at-rule** | Unneeded; `@namespace` enables selector-scope tricks. |
| `@font-face` (any `src`) | **DROP at-rule** | `src:url()` to any host = IP/exfil beacon + font-src surface. Fonts are already a curated theme setting; custom CSS never needs it. (CSP `font-src` also blocks non-gstatic, but don't rely on it.) |
| `@page`, `@document`, `@apply`, unknown at-rules | **DROP at-rule** | Not needed; closed allow-list of at-rules is safer than a blocklist. |
| `@media`, `@supports`, `@container`, `@layer`, `@keyframes`/`@-webkit-keyframes` | **KEEP** — recurse: scope inner selectors, namespace `@keyframes` name with `ss-`, enforce nesting-depth cap | Legit responsive/animation CSS; inner rules get the same treatment; renamed keyframes can't clobber our tokens. |
| `url( javascript: | vbscript: | data:<non-image> | file: | http: | // )` (any non-`https`, non-`data:image/*`) | **DROP declaration** | `javascript:`/`vbscript:` = legacy script; non-image `data:` + `//` + `http:` = exfil / mixed-content. Checked on the **decoded** url (post-unescape), lowercased. |
| `url( https://… )` and `url( data:image/… )` | **KEEP** | Consistent with existing `img-src 'self' https: data:`; residual IP-beacon accepted (§2.6). |
| `expression( … )` | **DROP declaration** | Legacy IE script-in-CSS. |
| property `behavior`, `-moz-binding`, `-o-link`, `-o-link-source`, `-ms-behavior` | **DROP declaration** | IE HTC / Firefox XBL → script/markup execution. |
| `-ms-filter` / `filter` whose value contains `progid:` or `expression(` | **DROP declaration** | Legacy IE filter code path. (Modern `filter:` values are kept.) |
| ANY token (ident/string/url) containing `<` or `>` (esp. `</style`) | **DROP declaration + final-pass escape** (§2.4) | The `<style>`→HTML breakout — the one script vector a CSS box has. Non-negotiable. |
| custom property `--x: …` | Apply the **same** url()/`expression`/`<`/`>` value checks | `var(--x)` can smuggle a bad `url()` into a sink; validate the definition. |
| `position: fixed | sticky`, full-viewport overlays | **KEEP** (counts toward caps) | Legit layout; a merchant already controls their own page — overlay-phish of their own customers is an **abuse/ToS** concern (§4), not a code exploit; noted, not blocked. |
| `content: attr(…)`, `counter(…)` | **KEEP** | Cannot exfiltrate alone (needs a `url()`, already scheme-caged); visual only. |
| animations / `will-change` / large `transform` | **KEEP** (counts toward caps) | Perf, not security — self-inflicted on the merchant's own CWV (S11 gate). |
| CSS comments `/* */`, escapes `\26`, control/null bytes | **NORMALIZED AWAY** by tokenize+reconstruct | Removes the obfuscation channel that defeats substring blacklists. |
| Unparseable / malformed at the tokenizer | **DROP** the bad rule (keep the rest) | Reconstruct-only; never pass through raw bytes. |
| Raw input > `maxCustomCSSBytes` (50 KiB) or > rule/nesting caps | **REJECT** (friendly error) | Abuse / DoS on the sanitizer + render payload; dropping would be misleading. |

### 2.4 The `</style>` breakout guard (single most important sink detail)
The output is injected via `dangerouslySetInnerHTML` into a `<style>` element. If any string/url value
contained `</style>`, the HTML parser would close the style element and begin markup — **live XSS**. Two
layers, both required:
1. **Token-level:** drop any declaration whose values contain `<` or `>` (a valid CSS value never needs
   them).
2. **Final pass (belt-and-suspenders):** after serialization, replace any residual `<` → `\3c ` and `>` →
   `\3e ` in the entire stylesheet string before it is stored/emitted. **Postcondition (fuzz-asserted): the
   sanitizer output contains no `<` and no `>` for ANY input.** This is what makes the same `<style>` safe
   to render in the editor preview on the privileged `app.smartseller.in` origin.

### 2.5 Caps (all fit under the 256 KiB config cap)
- `maxCustomCSSBytes = 50 * 1024` (50 KiB) on the **raw input**, checked first → hard reject over. (Draft
  body cap is 512 KiB; config cap 256 KiB — 50 KiB CSS + a normal config sits well under both.)
- `maxCSSRules = 2000` total style rules (including those nested in at-rules) → reject over.
- `maxSelectorsPerRule = 32` comma-separated selectors per rule → excess selectors dropped.
- `maxAtRuleNestingDepth = 3` (e.g. `@layer > @media > rule`) → deeper nesting dropped.
- The sanitized result still passes through the existing `maxConfigBytes = 256*1024` marshal check in
  `Validate` last, so the total row/payload stays bounded.

### 2.6 CSS-injection exfiltration — residual-risk conclusion
With `@import`/`@font-face` dropped and `url()` capped to `https:` + `data:image/*`, the only remaining
exfiltration primitive is `background-image: url(https://attacker/…)` (fires on match). On a storefront this
is **low residual**: (a) there is **no sensitive DOM** — no CSRF token, no session (Bearer lives in JS /
localStorage, not a DOM attribute), and card entry is a **cross-origin Razorpay iframe** CSS cannot pierce;
(b) attribute-selector tricks match the static HTML `value` attribute, **not** what a customer types, so
checkout inputs don't leak; (c) an IP-beacon is **already** achievable today via product-image URLs
(`img-src https:`). Conclusion: **accepted residual** — no new sensitive-data exfiltration channel is opened
by scoped custom CSS.

### 2.7 Freeze / 0-token / byte-identity compliance
- **0-token:** `SanitizeCSS` is deterministic Go; the LLM is never in the path; render is pure
  data→`<style>` substitution.
- **Byte-identity:** empty `custom_css` → field omitted → every legacy/S9 config marshals unchanged; the
  `<style>` tag renders only when non-empty → legacy storefront DOM unchanged. Golden test required (§5).
- **No CSP change:** `style-src 'unsafe-inline'` already covers the inline `<style>`; no new `frame-src`
  host; script-src untouched.

---

## 3. Curated embeds — formalization (no rebuild, no new surface)

The S6 embed cage ([embed.go](../../internal/website/embed.go) + the Maps path in
[registry_validate.go](../../internal/website/registry_validate.go) `safeEmbedURL`/`isGoogleMapsPath`) is the
whole allow-list. S10 **formalizes and freezes** it; it adds nothing.

**Definitive host set (reconstructed/allow-listed → and each is present in the storefront CSP `frame-src`):**

| Embed | Cage function | Output host (the only host that reaches the iframe) | In CSP `frame-src`? |
|---|---|---|---|
| YouTube (`video`) | `safeYouTubeEmbed` — extract 11-char id, **reconstruct** `youtube-nocookie.com/embed/<id>` | `www.youtube-nocookie.com` | ✅ |
| Instagram (`instagram-embed`) | `safeInstagramEmbed` — extract shortcode, **reconstruct** `instagram.com/<p|reel|tv>/<code>/embed` | `www.instagram.com` | ✅ |
| Google Maps (`hours-location`) | `safeEmbedURL` + `isGoogleMapsPath` — host allow-list `{google.com,www.google.com,maps.google.com}` + strict `[A-Za-z0-9/_-]` `/maps` path | `www.google.com` / `maps.google.com` / `google.com` | ✅ |
| Razorpay checkout | (payments program; not a merchant embed) | `*.razorpay.com` | ✅ |

**The rule (frozen):** **reconstruct-not-passthrough** for YouTube/Instagram (only a charset-caged id ever
reaches `src`); **host-allow-list + strict char-allow-list path** for Maps (no dot-segment / `%` / `\` can
survive to ride Google's `/url` open redirect). Any bad host, wrong-length id, or `%`-encoded path → `""` →
no iframe. **No S10 code change; no new host; no new `frame-src` entry.**

**Gap check (performed):** the three section `AllowHosts` sets (`youTubeEmbedHosts`, `instagramEmbedHosts`,
`googleMapsEmbedHosts`) are input-side defense-in-depth; the reconstruct/allow-list logic is the real gate,
and every **output** host is a subset of the storefront `frame-src`. **No gap found.** One durable
tripwire to ADD (cheap, do it in S10): a CI test asserting `frame-src ⊇ {youtube-nocookie.com,
www.instagram.com, maps hosts}` so a future CSP edit can't silently strip a host the cage still emits (today
this is verified by hand). Flag: keep `TestYouTubeEmbedHostsCovered` and the Maps/IG host lists frozen.

---

## 4. Threat model (attacker goal → why neutralized)

Attacker = a merchant authoring their own storefront config (or anyone who gains config-write via a
compromised merchant account / a hypothetical API bug). All writes flow through `Config.Validate`
(`decodeValidDraft` line 327, plus publish/restore/assist), so the cage runs on 100% of paths.

1. **Steal a CRM / admin / Meta-reviewer session (cross-tenant escalation).** CSS runs no script; and even a
   hypothetical script path can't read `app.smartseller.in` localStorage from a `<slug>.smartseller.in`
   origin — **no shared cookie exists** (§1.1). *Neutralized (origin/cookie model).* 
2. **Break out of `<style>` into HTML/JS.** Tokenize→reconstruct + unconditional `<`/`>` neutralization →
   no `</style>` can appear; enforced on every write. *Neutralized (§2.4).* 
3. **Escape the storefront scope into CRM chrome (editor preview).** Every selector server-prefixed with
   `#ss-store`; `html`/`body`/`:root`/`*` remapped to the scope; re-serialization blocks `}`-injection.
   *Neutralized (§2.2).* 
4. **Exfiltrate data / beacon visitor IPs (`@import`, foreign `url()`, `@font-face`).** `@import`/`@font-face`
   dropped; `url()` capped to `https:` + `data:image/*`; no sensitive storefront DOM; card data in a
   cross-origin iframe. *Neutralized / low accepted residual (§2.6).* 
5. **Legacy script-in-CSS (`expression()`, `-moz-binding`, `behavior:`).** Declarations dropped (modern
   browsers ignore them anyway). *Neutralized.* 
6. **Attack another merchant's store (cross-store).** Impossible by construction — A's CSS ships only in A's
   config, renders only on A's origin, scoped to A's `#ss-store`. *Neutralized.* 
7. **Phish / deface a `*.smartseller.in` subdomain / hide "Powered by SmartSeller".** CSS restyles only the
   merchant's own store content; treated as an **abuse/ToS** concern with monitoring — not a code exploit.
   *Bounded residual (§1.3).* 
8. **DoS the sanitizer / bloat the row (pathological CSS).** 50 KiB raw cap + rule/nesting caps + linear
   tokenizer; reject over cap; result still passes the 256 KiB config cap. *Neutralized (§2.5).* 
9. **Poison our own theme CSS variables.** Untouched — custom CSS is a separate scoped `<style>`; the scheme
   pipeline (`safeColor`, scheme.go) is unchanged. *Out of reach.* 

---

## 5. What backend-engineer builds

**New file `internal/website/customcss.go`:**
- `const StoreScopeID = "ss-store"` (the Go↔TS scope contract).
- Caps: `maxCustomCSSBytes = 50 << 10`, `maxCSSRules = 2000`, `maxSelectorsPerRule = 32`,
  `maxAtRuleNestingDepth = 3`.
- **Contract:**
  ```go
  // SanitizeCSS parses raw merchant CSS, scopes every selector under "#"+StoreScopeID,
  // drops forbidden at-rules/declarations/url-schemes, neutralizes '<'/'>' , and
  // re-serializes from the parse tree. Deterministic; no LLM; no network.
  //   safe  — scoped, breakout-free CSS ("" when input is empty/all-dropped)
  //   notes — human strings for the editor ("removed @import", "blocked url(javascript:)")
  //   err   — ONLY on hard-reject: raw > maxCustomCSSBytes, or > rule/nesting caps
  // Guarantees (fuzz-asserted): output has no '<'/'>'; no @import/@charset/@namespace/
  //   @font-face (post-unescape); every top-level rule's selectors begin with "#ss-store";
  //   output re-parses cleanly; SanitizeCSS is IDEMPOTENT (sanitize∘sanitize == sanitize).
  func SanitizeCSS(raw string) (safe string, notes []string, err error)
  ```
- **Parser choice (DECISION for pm/backend):** use a real CSS **tokenizer**, never substring-blacklisting —
  regex-blacklisting CSS is exactly the parser-differential anti-pattern `embed.go` warns against.
  **Recommend adding `github.com/tdewolff/parse/v2/css`** (permissive, tiny, no transitive deps, actively
  maintained; implements CSS Syntax L3 tokenization incl. escapes/strings/url-tokens). This is one new
  direct dep against a deliberately-minimal `go.mod` — flag it for approval; a hand-rolled L3 tokenizer is
  the fallback if zero-dep is mandated. **Either way the fuzz corpus below is mandatory.**

**Edit `internal/website/config.go`:**
- Add ``CustomCSS string `json:"custom_css,omitempty"` `` as the **last** Config field (after
  `ProductTemplate`).
- In `Validate`, after `sanitizePages` and **before** the `maxConfigBytes` marshal check, call
  `safe, _, err := SanitizeCSS(c.CustomCSS)`; on `err` return it (friendly, like the size-cap message); else
  `c.CustomCSS = safe`. (Discard notes here — Validate stays silent/idempotent; notes surface via the
  handler, §6.) This is the single hook — it runs on manual save, autosave, AI-assist, publish
  re-validate, and version restore, exactly like `safeColor`/`safeImageURL`.
- `PublicView()` keeps `CustomCSS` (it must render) — only coupon defs are stripped, unchanged.

**Optional handler touch (`internal/httpapi/website.go`):** so the editor can show *what* was removed, have
`saveWebsite`/`autosaveWebsite` (or a tiny `POST /api/website/css-lint`) call `SanitizeCSS` once to capture
`notes` and return them alongside the saved site. Idempotency makes the extra call harmless.

**Tests `internal/website/customcss_test.go` (the XSS/CSS-abuse corpus — assert exact outcomes):**
1. `@import url(https://evil/x.css);` → no `@import` in output.
2. `body{background:url(javascript:alert(1))}` → decl dropped; `body` remapped to `#ss-store`.
3. `x{background:url(//evil/b.png)}` and `…url(http://evil)…` → dropped (scheme-relative / http).
4. `x{background:url(https://ok/p.png)}` → kept as `#ss-store x{background:url(https://ok/p.png)}`.
5. `x{content:"</style><script>alert(1)</script>"}` → no `<`/`>` in output; no `</style>`.
6. `x{behavior:url(e.htc)}` / `x{-moz-binding:url(e.xml#e)}` → declarations dropped.
7. `x{width:expression(alert(1))}` → dropped.
8. `}</style><img src=x onerror=alert(1)>{color:red}` → output is only scoped rules; no markup.
9. `@font-face{font-family:e;src:url(https://evil/f.woff)}` → whole at-rule gone.
10. `:root{--x:url(javascript:alert(1))} a{background:var(--x)}` → `--x` decl dropped; `:root`→`#ss-store`.
11. `a{background:URL( JAVASCRIPT:alert(1) )}` (case/space obfuscation, escapes `\6a…`) → dropped.
12. `@media (max-width:600px){body{background:url(javascript:1)}}` → `@media` kept, inner decl dropped,
    inner `body`→`#ss-store`, depth counted.
13. `*{position:fixed;inset:0;background:url(https://ok.png)}` → kept, scoped `#ss-store *` (overlay
    bounded, §4.7).
14. raw > 50 KiB, or > 2000 rules, or nesting depth 4 → `err != nil`.
15. **Idempotency:** `SanitizeCSS(SanitizeCSS(x)) == SanitizeCSS(x)` over the corpus.
16. **Byte-identity golden:** a legacy config with `CustomCSS==""` marshals to bytes identical to pre-S10
    (extend `upgrade_test.go` goldens).
17. **`go test -fuzz`** on `SanitizeCSS` asserting the four postconditions in the contract (no `<`/`>`; no
    forbidden at-rules; every rule scoped; output re-parses) — the fuzz gate the plan's S10 row requires.

**Green bar:** `go build ./... && go vet ./... && go test ./...`.

---

## 6. What frontend-engineer builds (UX owned by product-designer)

- **Scope hook:** add `id="ss-store"` to the `StoreChrome` root `<div>` (must equal `website.StoreScopeID`).
- **Render:** when `config.custom_css` is non-empty, emit
  `<style id="ss-custom-css" dangerouslySetInnerHTML={{ __html: config.custom_css }} />` inside that root —
  renders on both the storefront route and the editor preview (safe because server-sanitized + scoped +
  `<`/`>`-free). Non-empty-gated → legacy DOM unchanged.
- **Editor surface (inside `/website/editor` — NOT the frozen CRM nav):** a **"Custom CSS"** entry in the
  global theme/settings panel: a monospace textarea (≥16px input, char counter vs 50 KiB), a short "scoped
  to your storefront; no `@import`, no JavaScript" helper, and a **notes area** that renders the server's
  `notes[]` after save ("We removed 2 unsafe rules: `@import`, `url(javascript:)`"). **Clamp/drop, don't
  block** on per-rule drops (save succeeds, notes shown); **block with the friendly error** only on hard
  reject (over size / rule caps). `lib/api.ts` types extend to carry `custom_css` + the returned `notes`.
- **Hand to product-designer:** exact placement, copy, the monospace editor affordance, the removed-rule
  notice styling, and the empty/at-cap/error states — mirror the S8 assistant's honest "here's what I
  changed / here's what I couldn't" tone. Responsive: ≥44px targets, ≥16px editor, no h-scroll at 320px.

---

## 7. Deliberately kept OUT (S10)

- **Custom HTML** — HELD to v2 behind a dedicated storefront-hardening slice (entry criteria: nonce-based
  storefront CSP with no `unsafe-inline` + an adopted, fuzz-tested HTML sanitizer + confirmed storefront-
  origin isolation). §1.4.
- **Raw merchant JavaScript** — OUT permanently (XSS/session risk on shared `*.smartseller.in`).
- **`@import`, `@font-face`, external `url()` beyond `https:`/`data:image`, `expression()`,
  `-moz-binding`, `behavior:`** — cage-forbidden.
- **Any new embed host / any new `frame-src` entry / any CSP relaxation.**
- **Per-section custom CSS** (v1 = one site-wide scoped block; per-section is a clean later add).
- **Merchant-supplied fonts via CSS** (fonts stay the curated Google-Fonts theme setting).

---

## 8. Compliance checklist (gate)
Freeze-safe (UI in `/website/editor`; write path in `/api/website`; renderer touch additive + non-empty-
gated → published + Meta-reviewer DOM byte-identical) · 0-token render (deterministic Go sanitizer) · no CSP
change · single Validate hook (runs on save/autosave/assist/publish/restore) · scope contract fails-closed ·
`<`/`>`-free output proven by fuzz · embed allow-list frozen + `frame-src ⊇ cage-hosts` CI tripwire ·
cross-tenant isolation held (origin/cookie model, §1.1). **HTML verdict: KEEP v2.**
