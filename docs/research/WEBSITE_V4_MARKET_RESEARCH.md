# Website Builder v4 — Market & Product Research Report

**Date:** 2026-07-04. **Produced by:** research agents (6 parallel streams, ~120 sources; load-bearing
claims re-verified against official pages on 2026-07-04). **Feeds:** [WEBSITE_V4_PLAN.md](../plans/WEBSITE_V4_PLAN.md).
**Companion:** [PRODUCT_IMPORT_RESEARCH.md](PRODUCT_IMPORT_RESEARCH.md) (import mechanics, verified empirically).

**Scope:** 5 research areas → section library, Shopify familiarity model, competitor scan
(global + India), onboarding friction, mobile/quality bar. Confidence flags inline.

---

## Area 1 — The canonical SMB storefront section library, 2025–26

The Western "template canon" (hero → features → testimonials → CTA) is necessary but not sufficient
for India. The India-specific P0 spine is: **Hero+CTA, Products/Services, Google-review embed,
WhatsApp widget, Booking, Price list/menu, Hours+Maps, UPI/COD trust badges, Delivery info.** Key evidence:

- **Google reviews are the trust currency.** 87% of consumers use Google to evaluate local businesses;
  only 4% never read reviews; blind trust in reviews halved 2020→2025 (79%→42%), so **recency + owner
  responses + live embeds** now beat static hand-typed testimonials
  ([BrightLocal Local Consumer Review Survey, Jan 2025](https://www.brightlocal.com/research/local-consumer-review-survey-2025/)).
  Directly validates wiring SmartSeller's existing Reviews pillar into a storefront section.
- **WhatsApp click-to-chat is the conversion path, not a nicety.** ~536M Indian users, 78% of Indian
  SMBs run on WhatsApp, 45% of users have purchased via WhatsApp
  ([Hyperleap 2026](https://hyperleap.ai/blog/whatsapp-statistics-india-2026)); IndiaMART saw +33%
  buyer conversion moving to click-to-WhatsApp funnels
  ([Gupshup](https://www.gupshup.ai/resources/blog/click-to-chat-ads-conversions/)). Widget-vendor
  claims of "+45% conversion" are low-confidence, but the directional case is overwhelming.
- **Booking is revenue, not decoration.** ~46–57% of salon/spa bookings happen outside opening hours;
  adding online booking correlates with ~+27% revenue
  ([Zippia](https://www.zippia.com/advice/appointment-scheduling-statistics/),
  [Fernside 2026](https://fernsidestudio.com/blog/salon-spa-website-essentials/)). 72% of salon clients
  want **before/after photos of real work** before booking (same source) — a section type no Indian
  builder ships.
- **Payments trust: ~19% abandon checkout over payment-safety fears** (Baymard, n=4,000+); recognized
  badges lift conversion 8.4–21.3% in TrustedSite cases
  ([TrustSignals](https://www.trustsignals.com/blog/trust-badges-work-and-we-have-the-receipts-to-prove-it)).
  In India the recognized marks are **UPI logos, COD availability, and Razorpay's free Trusted Business
  badge** ([razorpay.com/trusted-badge](https://razorpay.com/trusted-badge/)) — not Norton/McAfee.
- **Shipping/COD info: unexpected costs are the #1 abandonment reason (48%)**, and banner blindness
  means 27% miss info shown *only* in an announcement bar — repeat delivery/COD terms in-context
  ([Baymard](https://baymard.com/blog/avoid-banners-only-free-shipping)). COD is still 60–65% of Indian
  e-commerce orders and is itself a trust signal, especially Tier-2/3
  ([Upstox](https://upstox.com/news/upstox-originals/investing/is-cash-on-delivery-quietly-costing-you-more/article-184260/)).
- **Festive skew:** festive season ≈ 40% of annual Indian e-commerce sales; Diwali week up to 3× orders
  ([Klub](https://klubworks.com/blog/110-festive-season-2024-sales-opportunities-for-d2c-brands)) — a
  first-class "festival offer" section (with genuine end dates) is India-essential.
- **Countdown timers are a legal/trust hazard if fake:** Princeton's crawl found ~40% of timers fake
  ([Mathur et al. 2019](https://arxiv.org/pdf/1907.07032)); honest timers still raised frustration in a
  2023 experiment; India's CCPA lists false urgency as a dark pattern. Ship timers only bound to real
  offer end-dates.
- **Vernacular matters:** ~90% of new Indian internet users consume content in Indian languages
  ([Inc42/Google-KPMG](https://inc42.com/buzz/90-new-internet-users-in-india-consume-content-in-regional-languages-google/));
  98% of internet users consume Indic-language content
  ([IAMAI–Kantar 2024](https://www.iamai.in/sites/default/files/research/Kantar_%20IAMAI%20report_2024_.pdf)).
  Not a section type, but a content-generation requirement.

---

## Area 2 — What makes Shopify feel premium + familiar

### The OS 2.0 editing model (the vocabulary to replicate)

- **JSON templates, "sections everywhere":** a page = `sections` map + an `order` array; every template
  type (home, product, collection, page…) is section-editable. Limits: 25 sections/template, 50
  blocks/section ([shopify.dev JSON templates](https://shopify.dev/docs/storefronts/themes/architecture/templates/json-templates),
  [OS 2.0](https://shopify.dev/docs/storefronts/themes/os20/index)).
- **Sections contain blocks** — reorderable content units (a column in Multicolumn, one FAQ row in
  Collapsible content). Section `{% schema %}` defines `name`, `settings`, `blocks` (typed, with own
  settings), `max_blocks`, `limit`, and **`presets`**
  ([section schema](https://shopify.dev/docs/storefronts/themes/architecture/sections/section-schema)).
- **Presets are the "Add section" contract:** no preset → the section can't be added from the editor.
  A preset = name + pre-filled settings + starter blocks. This is precisely the mechanism SmartSeller
  needs: every section ships with beautiful default content so "Add section" never yields an ugly empty box.
- **Typed settings vocabulary:** `text`, `richtext`, `image_picker` (with focal points), `color`,
  `color_scheme`, `font_picker`, `range` (min/max/step/unit), `select`, `checkbox`, `url`, `video`,
  `product_list`, `collection`…
  ([input settings](https://shopify.dev/docs/storefronts/themes/architecture/settings/input-settings)).
  A JSON settings schema per section type is the right architecture — it's what SmartSeller's
  Generator→Validator loop can target safely.
- **Global theme settings vs section settings**, and the killer feature: **color schemes** — defined
  once globally (background/text/button/shadow roles), then every section exposes a one-dropdown
  `color_scheme` picker ([color system](https://shopify.dev/docs/storefronts/themes/best-practices/design/color-system)).
  This single pattern is how Dawn sites get visual variety without breaking cohesion.
- **Theme styles/presets:** up to ~5 pre-configured looks per theme switchable without touching content
  ([Shopify Partners blog](https://www.shopify.com/partners/blog/shopify-theme-styles-and-presets)).

### Dawn's section list (the reference library)

announcement-bar, image-banner, slideshow, featured-collection, featured-product, featured-blog,
collection-list, rich-text, image-with-text, multicolumn, multirow, collage, video, collapsible-content
(FAQ), newsletter, email-signup-banner, contact-form, related-products + header/footer section groups
([Dawn sections dir](https://github.com/Shopify/dawn/tree/main/sections)). **Notably absent:
testimonials/reviews — merchants fake it with multicolumn.** That's a gap SmartSeller fills natively
via the Reviews pillar.

### What reads "premium" (the design-system knobs)

From [Dawn's settings_schema.json](https://github.com/Shopify/dawn/blob/main/config/settings_schema.json)
and [Theme Store requirements](https://shopify.dev/docs/storefronts/themes/store/requirements):

- **Type scale, not raw px:** heading/body font pickers + scale sliders (heading 100–150%, body
  100–130%, step 5).
- **4px spacing rhythm:** page width 1000–1600px (default 1200), section spacing 0–100px step 4, grid
  gaps step 4.
- **Component tokens:** border thickness/opacity/radius + shadow settings for buttons, inputs, cards —
  consistent across the theme.
- **Image discipline:** responsive images, lazy loading, focal-point cropping, fixed aspect ratios so
  variable merchant content never breaks layout ("no awkward gaps").
- **Quality gates:** Lighthouse performance ≥60 and accessibility ≥90, contrast 4.5:1, ≥24px touch
  targets, body ≥16px, settings written in merchant-friendly language.
- **Dawn's principles:** HTML-first/server-rendered, "JavaScript only as needed," "functionality
  defaults to no" until it's lean and reliable ([Dawn README](https://github.com/Shopify/dawn)) — which
  matches SmartSeller's 0-token SSR substitution architecture exactly.

### Shopify's exploitable pain points

1. **Template ≠ page confusion** — editing the product template edits *all* products; per-page
   uniqueness needs alternate templates assigned elsewhere in admin
   ([Maestrooo](https://support.maestrooo.com/article/693-alternate-templates)). SmartSeller (one page
   per store today) can offer true what-you-click-is-what-you-edit.
2. Copy/paste of sections across pages arrived late and breaks across schemas
   ([changelog](https://changelog.shopify.com/posts/copy-and-paste-when-editing-your-website),
   [EComposer](https://ecomposer.io/blogs/news/how-to-copy-sections-between-pages-on-shopify)).
3. Anything beyond the theme's knobs "hits walls" → developers, CSS, app-stacking that kills speed
   ([Market Clarity](https://mktclarity.com/blogs/news/pain-points-shopify-users)).
4. Essentials (reviews, size guides, countdowns, WhatsApp) = paid apps. SmartSeller can ship them as
   zero-app native sections.

---

## Area 3 — Competitor scan

### Global (fetched official pricing pages, 2026-07-04)

| Platform | Builder model | AI (2025-26) | India entry price (commerce) | Time to live | Migration tools |
|---|---|---|---|---|---|
| **Shopify** | Theme sections+blocks, Liquid code | Magic (free all plans) + Sidekick agent; AI themes | **₹1,499/mo Basic** (₹399 Starter; ₹20×3mo promo; ~2% gateway fee) | Hours–days | **Best in class**: official importer (Wix/Woo/Etsy/Amazon), CSV ([help.shopify.com](https://help.shopify.com/en/manual/migrating-to-shopify/migrating-from-wix)) |
| **Wix** | Freeform drag-drop + Velo code; **ADI retired Nov 2024** → AI Website Builder + Aria agent ([support.wix.com](https://support.wix.com/en/article/adi-sites-no-longer-supported)) | Chat → full site with working booking/payments "in minutes" | **₹399/mo Core** (₹199 no-commerce Light; annual-only + GST — third-party sourced, flagged) | Minutes (AI draft) | CSV; 3rd-party apps |
| **Squarespace** | Section/grid (Fluid Engine) + Design Intelligence | **Blueprint AI**: site in <4 min; >50% of new customers start with it ([Time Best Inventions 2025](https://time.com/collections/best-inventions-2025/7318292/squarespace-blueprint-ai/)) | USD only ($16–23/mo); **Indian merchants cannot process payments** ([support.squarespace.com](https://support.squarespace.com/hc/en-us/articles/205811248-Supported-countries-and-currencies-for-Squarespace-Commerce)) | ~4 min draft | CSV, WordPress |
| **Framer** | Free design canvas + code components | Wireframer (NL→responsive structure) + Workshop (AI components styled to your site) | USD only ($10/$30); commerce requires Shopify add-on | Minutes → days polished | Figma import; none for products |
| **Durable** | AI-generated, locked sections; output reviewed as samey ([Tooltester](https://www.tooltester.com/en/reviews/durable/)) | 3 questions → site in ~30s + AI agents (blog/CRM/marketing) ([durable.com](https://durable.com/ai-website-builder)) | USD only (~$22–49/mo) | **~30 seconds** | None |

**India traction notes:** Shopify India is growing fast — ~91–94k paid stores Q1 2025, +41% YoY
([aapta.in](https://www.aapta.in/blog/shopify-merchant-count-in-india-2025); scan-based estimate).
India is Wix's #3 traffic country ([Tooltester](https://www.tooltester.com/en/blog/wix-market-share/)).
Squarespace is effectively out of Indian commerce; Framer/Durable have no India story.

### India-focused

- **Dukaan — exited SMB.** Homepage now "Enterprise Ecommerce Platform" (verified by direct fetch
  2026-07-04, [mydukaan.io](https://mydukaan.io/)); dollarized pricing ($14.99+/mo via
  [GetApp](https://www.getapp.com/website-ecommerce-software/a/dukaan/pricing/)); famously replaced 90%
  of support with AI in 2023; team reportedly shrunk to skeleton scale
  ([ZoomInfo](https://www.zoominfo.com/c/my-dukaan/427666479), directional). Only ~1.8–2.3k live stores
  detectable ([StoreLeads](https://storeleads.app/reports/dukaan)). **The "30-second store for kiranas"
  vacuum it created is real and unfilled.**
- **Bikayi — dead as an SMB builder; reborn as BIK.** The YC/Peak XV-backed builder collapsed in 2022
  (counterfeit-seller revenue, forged contracts, Sequoia pulled a term sheet, ~90% workforce cut —
  [Inc42](https://inc42.com/features/bikayi-crash-sequoia-startup-zilingo-way/)); rebranded to
  [BIK.ai](https://bik.ai/), an "agentic AI CRM" selling WhatsApp/Instagram AI to funded Shopify D2C
  brands; ₹18.4Cr revenue FY25
  ([Tracxn](https://tracxn.com/d/companies/bikayi/__9Doy-ieZlWgCBHVZhmfz8_RZUKDzYeVr8Jzj0t0CWKg) —
  independently verified). **Validates SmartSeller's exact thesis (AI conversational commerce on
  WhatsApp), but at enterprise price points.**
- **Instamojo — the closest direct competitor.** RBI returned its PA licence application (2023);
  pivoted fully to store SaaS
  ([Entrackr](https://entrackr.com/2023/11/instamojo-suspends-payment-aggregator-biz-on-rbi-direction/),
  [Inc42](https://inc42.com/features/instamojo-pivot-payments-to-shopify-challenger-ecommerce/)).
  Official pricing (fetched 2026-07-04, [instamojo.com/pricing](https://www.instamojo.com/pricing/)):
  Lite ₹0 (5%+₹3 fee), Starter ₹6,999/yr, Growth ₹14,999/yr with WhatsApp *widget* + abandoned cart.
  1 free theme, 19+ paid. No AI. WhatsApp is a bolt-on chat widget, not conversational selling.
- **Zoho Commerce — suite-locked, consultative.** ~₹2,399–2,999/mo tier commonly cited
  ([SaaSworthy](https://www.saasworthy.com/product/zoho-commerce/pricing)); 0% transaction fees;
  "WhatsApp Commerce" on Professional+ ([zoho.com/commerce/pricing](https://www.zoho.com/commerce/pricing.html)).
  Too heavy for micro-SMBs; wins existing Zoho users.
- **GoDaddy Websites + Marketing India — cheap generalist, the only one with native appointments.**
  ~₹999/mo commerce plan; section-based editor; Airo AI push globally
  ([Forbes Advisor India](https://www.forbes.com/advisor/in/business/software/godaddy-web-hosting/);
  GoDaddy claims Airo adoption correlates with +9.2% ARPU —
  [GoDaddy newsroom](https://aboutus.godaddy.net/newsroom/news-releases/press-release-details/2025/GoDaddy-Brings-Agentic-AI-to-Small-Businesses-with-Launch-of-Airo-ai/default.aspx),
  vendor-reported). Weak India-native commerce (no WhatsApp/UPI depth).
- **ONDC storefronts — a checkbox, not a channel.** Retail orders fell 6.5M (Oct 2024) → ~4.3M
  (Apr 2025, −35%) after incentives were cut 90%; ~85% of registered sellers dormant; leadership exodus
  ([Business Standard](https://www.business-standard.com/companies/news/ondc-retail-decline-incentive-cuts-service-fee-growth-mobility-logistics-125032700419_1.html),
  [The ONDC Reckoning, Apr 2026](https://anitva.me/2026/04/01/the-ondc-reckoning-inside-indias-open-commerce-crossroads/)).
  Only demand-owning seller apps (magicpin: 150k daily food orders —
  [Business Standard](https://www.business-standard.com/companies/start-ups/magicpin-largest-food-delivery-app-on-ondc-logs-150-000-orders-daily-124100800892_1.html))
  win. Don't build for ONDC now.

**The open lane (nobody occupies it):** Wix-level INR pricing + Durable-level instant generation +
Shopify-level product import + **WhatsApp/UPI/COD-native selling + service-business support (booking,
price menus, before/after)**. Every India player treats WhatsApp as a widget; the only real
conversational-AI player (BIK) sells to enterprises; nobody serves salons/clinics/home chefs natively;
and post-Dukaan, **no one credibly promises a beautiful personalized store from a link in under a minute.**

---

## Area 4 — Onboarding friction (where stores die)

Honesty note: no platform publishes its creation→launch funnel. The strongest available evidence:

1. **Most created stores never launch.** Of ~9M Shopify sites ever detected, only ~53–61% are live
   (**~47% dormant**) — third-party crawls ([Wytlabs/BuiltWith/StoreLeads](https://wytlabs.com/blog/shopify-statistics/),
   directional). SaaS-wide, median activation is ~37.5% and ~60% of signups are lost before first value
   ([Userpilot benchmark, 547 SaaS cos](https://userpilot.com/saas-product-metrics/)).
2. **Payment KYC is India's hardest blocker.** ~40% of Indian gateway-onboarding delays are
   PAN↔bank-name mismatches; digital KYC 1–3 days, each rejection +2–3 days
   ([Razorpay](https://razorpay.com/blog/payment-gateway-kyc-onboarding-india/)). **COD is the escape
   hatch** — a store can take real orders day one with zero payment setup
   ([Vamaship](https://www.vamaship.com/post/how-offering-cash-on-delivery-cod-can-boost-e-commerce-sales-in-india)).
3. **Blank-canvas paralysis is real but unquantified** — the revealed preference is that every major
   builder (Wix, Squarespace, GoDaddy, Durable, Shopify Magic) replaced blank-start with AI generation.
   Critically, **90% of Wix AI users still hand-edit brand-sensitive details**
   ([Wix State of Websites](https://www.wix.com/data/state-of-websites)) → the winning pattern is
   **generate-then-edit**, not generate-and-done.
4. **Product photos kill listings.** Marketplace QC data (Meesho: white background, ≥500×500, no
   watermark) shows photos are the #1 listing rejection driver; Indian sellers already use AI cleanup
   tools ([Meesho guidelines](https://www.loharstudio.com/blog/meesho-listing-guidelines-image-size-rules-rejection-reasons),
   [StitchMagic](https://stitchmagic.in/blog/ai-product-photography-amazon-flipkart-meesho-india)).
5. **Checklists alone don't work: average completion 19.2% (median 10.1%)**
   ([Userpilot](https://userpilot.com/saas-product-metrics/)). Keep 3–5 steps, first step
   auto-completed by AI generation (endowed progress), aim the checklist at **first order**, not
   "complete setup." Early activation predicts retention (69% of products with strong activation also
   had strong 3-month retention — [Amplitude](https://amplitude.com/blog/ecommerce-product-benchmarks)).
6. **WhatsApp Business catalogues are the pre-existing product database** — ~15M Indian businesses on
   WhatsApp Business, catalogues hold up to 500 products
   ([AiSensy](https://m.aisensy.com/blog/whatsapp-statistics-for-businesses/),
   [Gallabox](https://gallabox.com/blog/whatsapp-business-statistics)). Importing a WA catalogue kills
   the product-entry cliff — and SmartSeller already has the WhatsApp connection.

Activation ladder to instrument: **signup → draft generated → publish → first product edit → first
order**, with celebration moments at publish and first order (first order = the retention-predictive
milestone per [Amplitude](https://amplitude.com/blog/ecommerce-product-benchmarks)).

---

## Area 5 — The mobile/quality bar

- **India traffic is ~2/3–4/5 mobile:** StatCounter India June 2026 = **67.5% mobile / 32.5% desktop**
  (verified by direct fetch; was 81% mobile Jan 2025 — panel mix caveat)
  ([gs.statcounter.com](https://gs.statcounter.com/platform-market-share/desktop-mobile/india)).
  **E-commerce skews higher: ~76% of Indian e-commerce runs on smartphones**
  ([Mordor Intelligence](https://www.mordorintelligence.com/industry-reports/india-ecommerce-market)).
  ~80% of India's 886M+ internet users are effectively mobile-only; rural = 55% of users
  ([IAMAI–Kantar](https://www.iamai.in/sites/default/files/research/Kantar_%20IAMAI%20report_2024_.pdf)).
- **The test device is a ₹15–25k Android on 4G:** Android = 94.8% of mobile OS share
  ([StatCounter](https://gs.statcounter.com/os-market-share/mobile/india)); smartphone ASP ~$282–300
  ([IDC](https://mediabrief.com/idc-india-smartphone-market-flat-at-152-million-units-in-2025-2026-volumes-seen-declining/));
  ~half of mobile data traffic is still 4G ([Ericsson Mobility Report via Business Standard, Jun 2026](https://www.business-standard.com/industry/news/india-s-5g-subscriptions-to-reach-1-1-billion-by-2031-ericsson-report-126061600569_1.html)).
- **Core Web Vitals 2026:** LCP ≤2.5s, **INP ≤200ms** (replaced FID on 2024-03-12), CLS ≤0.1, measured
  at p75 mobile ([web.dev/articles/vitals](https://web.dev/articles/vitals),
  [web.dev INP announcement](https://web.dev/blog/inp-cwv-march-12)). Google's own framing: CWV is a
  ranking input but "no single signal" and won't outrank content
  ([Google Search Central](https://developers.google.com/search/docs/appearance/page-experience)).
  **The business case is conversion, not SEO:** 0.1s mobile improvement → +8.4% retail conversion,
  +9.2% AOV ([Google/Deloitte "Milliseconds Make Millions"](https://web.dev/case-studies/milliseconds-make-millions));
  53% abandon mobile pages >3s
  ([Google/SOASTA](https://www.thinkwithgoogle.com/consumer-insights/consumer-trends/mobile-site-load-time-statistics)).
- **Highest-impact mobile patterns:** LCP-image discipline (preload hero, srcset, WebP/AVIF, never
  lazy-load the LCP image); zero-CLS via aspect-ratio boxes; **sticky add-to-cart bar** (CRO tests
  report 5–15% mobile lifts — [Traction](https://tractionmarketing.nz/insights/unlocking-small-wins-that-scale-what-we-learned-from-testing-a-sticky-add-to-cart-button-on-mobile/),
  directional; consistent with [Baymard checkout research](https://baymard.com/research/checkout-usability));
  short checkout (avg abandonment 70.2%; 18% cite checkout length; ideal ~7–8 fields vs US avg 23.5 —
  [Baymard](https://baymard.com/lists/cart-abandonment-rate)); **48px tap targets** (Android 48dp /
  iOS 44pt / WCAG 2.2 floor 24px); **≥16px inputs** (iOS auto-zoom below 16px —
  [CSS-Tricks](https://css-tricks.com/16px-or-larger-text-prevents-ios-form-zoom/)); bottom-anchored
  primary actions (thumb zone); commerce actions (cart, WhatsApp, call) persistently visible, not
  buried in the hamburger.
- **Breakpoints/testing matrix:** Dawn uses 3 bands — ≤749 / 750–989 / ≥990px
  ([Dawn base.css](https://github.com/Shopify/dawn/blob/main/assets/base.css)); Tailwind defaults
  640/768/1024/1280/1536 (what `web/` already uses). Test at 360–390px (dominant class), 768px, 1024px,
  1280–1440px; no horizontal scroll at 320px; **release gate = p75 mobile green CWV on throttled 4G
  mid-range Android.**

---

## Prioritized must-have section library

| # | Tier | Section | One-line rationale (evidence) |
|---|---|---|---|
| 1 | P0 | Hero + single CTA | Who/what/why in seconds, one primary action ([Shopify](https://www.shopify.com/blog/homepage-design), [GoDaddy](https://www.godaddy.com/resources/skills/homepage-elements-small-business-website)) |
| 2 | P0 | Featured products / bestsellers | Product discovery is the homepage's #1 job ([Baymard](https://baymard.com/research/homepage-and-category-usability)) |
| 3 | P0 | Services + price list / menu | Transparent pricing qualifies buyers; core for salon/clinic/home chef ([Fernside](https://fernsidestudio.com/blog/salon-spa-website-essentials/), [Booksy](https://biz.booksy.com/en-us/blog/hairdressing-salon-price-lists-how-to-design-an-effective-menu-that-wins-clients)) |
| 4 | P0 | Google reviews embed (live, via Reviews pillar) | 87% check Google reviews; recency+responses beat static quotes ([BrightLocal](https://www.brightlocal.com/research/local-consumer-review-survey-2025/)) |
| 5 | P0 | WhatsApp chat widget / click-to-chat | India's conversion path; +33% conversion case ([Gupshup](https://www.gupshup.ai/resources/blog/click-to-chat-ads-conversions/)); feeds the WhatsApp AI wedge |
| 6 | P0 | Appointment booking | ~half of bookings happen after hours; +27% revenue with online booking ([Zippia](https://www.zippia.com/advice/appointment-scheduling-statistics/)) |
| 7 | P0 | Hours + location + Google Maps | 34% of GBP interactions are direction taps; "open now" is high-intent ([Sterling Sky](https://www.sterlingsky.ca/interpret-google-business-profile-performance/)) |
| 8 | P0 | Payment trust badges (UPI / COD / Razorpay Trusted) | ~19% abandon over payment trust; badges lift 8–21% ([TrustSignals/Baymard](https://www.trustsignals.com/blog/trust-badges-work-and-we-have-the-receipts-to-prove-it), [Razorpay](https://razorpay.com/trusted-badge/)) |
| 9 | P0 | Delivery / COD / shipping info | #1 abandonment reason is surprise costs (48%); COD = trust in Tier-2/3 ([Baymard](https://baymard.com/blog/avoid-banners-only-free-shipping)) |
| 10 | P1 | Before/after gallery | 72% of salon clients want real-work proof pre-booking ([Fernside](https://fernsidestudio.com/blog/salon-spa-website-essentials/)); no Indian builder has it |
| 11 | P1 | About / team with real photos | Expertise evidence for high-trust services; the SMB's story is its moat ([Ramp Design](https://rampdesign.co/homepage-content-for-small-business/)) |
| 12 | P1 | FAQ (accordion) | Pre-purchase reliance high; 53% abandon without quick answers (Forrester via [Serbyte](https://www.serbyte.net/insights/website-conversion-optimization-guide)); Dawn ships it (collapsible-content) |
| 13 | P1 | Instagram reel/post embed | "Is this business alive?" proof; dwell/conversion lift directional ([Moast](https://www.moast.io/blog/embed-instagram-feed-on-website)); pairs with IG pillar |
| 14 | P1 | Festival / offer section (genuine end dates) | Festive season ≈ 40% of annual sales ([Klub](https://klubworks.com/blog/110-festive-season-2024-sales-opportunities-for-d2c-brands)); CCPA bans fake urgency |
| 15 | P1 | Announcement bar | Best slot for free-delivery/offer messaging — but repeat info in-context (banner blindness, 27% miss it — [Baymard](https://baymard.com/blog/avoid-banners-only-free-shipping)) |
| 16 | P1 | Image-with-text / multicolumn / collage (layout primitives) | Dawn's most-used generic sections; the flexibility layer that makes sites feel individual ([Dawn](https://github.com/Shopify/dawn/tree/main/sections)) |
| 17 | P2 | Video (YouTube embed / intro reel) | Proof-of-work for salons/clinics; "+80%" legacy claims inflated ([Levitate](https://levitatemedia.com/learn/video-conversion-statistics)) |
| 18 | P2 | Lead capture — WhatsApp opt-in first, email second | Popups convert 2–4%; WhatsApp ~98% open vs ~20% email in India ([Omnisend](https://www.omnisend.com/blog/email-popup-statistics/), [Gallabox](https://gallabox.com/blog/whatsapp-business-statistics)) |
| 19 | P2 | Countdown timer (offer-bound only) | Works short-term; 40% of timers online are fake = trust/legal hazard ([Mathur et al.](https://arxiv.org/pdf/1907.07032)) |
| 20 | P2 | Blog / tips; client logo strip | SEO slow-burn and B2B pattern respectively; wrong first ask for micro-SMBs ([Creatif](https://creatif.agency/essential-features-every-small-business-website-needs-in-2025/)) |

---

## The 10 highest-impact takeaways for SmartSeller

1. **Adopt Shopify's section/block/preset architecture wholesale** — sections with typed JSON settings
   schemas, blocks within sections, and presets with beautiful default content as the "Add section"
   contract. It's simultaneously the familiarity layer for switchers, the safe target for the
   Generator→Validator LLM loop, and the personalization substrate. (Area 2)
2. **Personalization = color schemes + layout variants + the business's own content, not more
   templates.** Dawn gets infinite-feeling variety from one theme via global color schemes
   (per-section dropdown), type-scale sliders, and section variants. Since Durable proves AI output
   reads "samey" and 90% of Wix AI users hand-edit anyway, generate copy/images from the owner's real
   reviews, Instagram, and catalogue — then let them nudge. (Areas 2, 3, 4)
3. **The India P0 spine is your differentiation, not the generic canon:** WhatsApp widget, live Google
   reviews, booking, price menus, before/after, hours+Maps, UPI/COD badges, delivery info, festival
   offers. No competitor ships more than 2 of these natively; SmartSeller already owns the Reviews
   pillar and WhatsApp engine they'd plug into. (Areas 1, 3)
4. **The competitive lane is verified open:** Dukaan exited SMB (enterprise pivot, dollar pricing),
   Bikayi's builder is dead (BIK sells enterprise AI), Instamojo has no AI and treats WhatsApp as a
   widget, Squarespace can't process Indian payments, Durable/Framer have no India story, ONDC is not
   an acquisition channel (−35% orders, 85% sellers dormant). Nobody combines instant AI generation +
   design quality + WhatsApp-native + INR micro-pricing. (Area 3)
5. **Never show a blank store; aim the funnel at first order, not setup completion.** ~47% of Shopify
   stores never go live; checklists complete at ~19%. Generate the full draft (from link/WhatsApp
   catalogue/3 voice answers), auto-complete step 1, defer domain/SEO/shipping until after the first
   order, and celebrate publish + first order. Instrument signup → draft → publish → first edit →
   first order; your own funnel data will beat any public benchmark within weeks. (Area 4)
6. **COD-first launch is the KYC cheat code.** Let every store go live taking COD/UPI-on-delivery
   orders immediately; run Razorpay KYC as a background checklist item with an upfront PAN↔bank-name
   match check (kills the cause of ~40% of delays). (Area 4)
7. **Import products from the WhatsApp Business catalogue** (+ CSV and Shopify CSV for switchers) with
   automatic AI photo cleanup (white background, sharpen — the workflow Meesho sellers already trust).
   SmartSeller's WhatsApp connection makes this a one-tap import no competitor can copy easily. (Areas 3, 4)
8. **The quality gate is p75-mobile CWV green on a mid-range Android over 4G** — LCP ≤2.5s, INP ≤200ms,
   CLS ≤0.1. The payoff is conversion (+8.4% per 0.1s), not SEO. SmartSeller's 0-token server-rendered
   substitution is already the right architecture; enforce it with a Dawn-style rule — "functionality
   defaults to no" until it's lean. (Area 5)
9. **Ship the mobile commerce kit as defaults, not options:** sticky add-to-cart/book bar, persistent
   WhatsApp + cart in view, 48px targets, ≥16px inputs, aspect-ratio-locked images with focal points,
   preloaded hero, ~7-field checkout with UPI first. Test matrix: 360/768/1024/1440. (Area 5)
10. **The builder is the wedge; WhatsApp is the lock-in.** Every P0 section funnels into the WhatsApp
    AI (chat widget → bot, booking → bot confirmations, orders → status updates, reviews → QR loop).
    Bikayi→BIK proves conversational AI commerce is the durable value; SmartSeller delivers it at
    ₹99–499/mo where BIK charges enterprise prices. Position the free beautiful site as the top of
    that funnel. (Areas 1, 3)

---

## 5 things that make a Shopify user feel at home

1. **The left-sidebar section tree with drag-reorder, eye-to-hide, and click-to-edit** — sections →
   expandable blocks, exactly Shopify's hierarchy and vocabulary ("Sections", "Blocks", "Theme
   settings"). Invalid drags snap back; hover shows delete.
2. **An "Add section" drawer with visual preset previews and search** — every section ships with a
   designed preset (pre-filled content + starter blocks), so adding never produces an empty grey box.
   Same for "Add block" inside sections.
3. **Per-section settings panel + global Theme settings split, including a per-section color-scheme
   dropdown** — typed controls (text, richtext, image with focal point, range sliders with units,
   select, checkbox, product picker) rendered from the section's JSON schema; global
   fonts/colors/spacing live under a separate gear, just like `settings_schema.json` vs `{% schema %}`.
4. **Live preview canvas with desktop/mobile/fullscreen toggles, undo/redo, and Save vs Publish
   (Live/Draft badge)** — plus Shopify's newer niceties that arrived late there: copy/paste sections
   and on-canvas reordering. Being born with these beats Dawn's decade of retrofits.
5. **A product-picker that binds sections to the real catalogue** — "Featured products" selects from
   the workspace catalogue the way Shopify's `product_list` setting does, with a Shopify-CSV importer
   in onboarding so a switcher's products, images, and prices appear in their first session — and then
   the one thing Shopify can't offer: every section pre-wired to WhatsApp.

**Where to deliberately break from Shopify:** true per-page editing (their template≠page confusion is
their #1 support theme), zero-app essentials (reviews, WhatsApp, booking, countdowns built in), and AI
that edits sections conversationally (Sidekick-style) rather than only generating at setup.

---

## Confidence notes

- **Independently re-verified 2026-07-04:** StatCounter India mobile share (67.5%), Shopify India INR
  pricing (official page), Dukaan enterprise pivot (homepage fetch), Bikayi/BIK status (Tracxn + Inc42
  agree), Instamojo/Zoho pricing (official pages).
- **Directional / vendor-sourced (use for narrative, not precision):** sticky-ATC lift ranges, WhatsApp
  widget "+45%", Instagram embed lifts, GoDaddy Airo ARPU, Shopify dormant-store share
  (BuiltWith-derived), Wix India annual-only billing.
- **Known gaps in public data (measure internally):** platform onboarding funnels, checklist-completion
  for store builders specifically, vernacular-content conversion impact.
