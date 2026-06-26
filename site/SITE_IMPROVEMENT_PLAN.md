# SmartSeller marketing site — UX / conversion improvement plan

_Audit done on the live local build (desktop 1280px + mobile 390px), against the live
price book (`/public/plans`). 0 console errors, 0 broken images, 0 failed requests, scrolls
end-to-end. The craft is high — this plan is about **trust and conversion**, not bugs._

## What's already strong (keep)
- Cohesive brand, real platform logos (WhatsApp/Instagram/Google), tasteful motion, the
  Meera persona, the live storefront demo, accurate live prices, clean responsive layout.

## The gaps, prioritized

### P0 — trust & conversion (highest leverage; do first)

1. **No social proof anywhere.** Not one testimonial, customer name, photo, rating, or
   "N businesses run on SmartSeller". The hero stat row (63M+ MSMEs, ₹0, 5 min, 24/7) is
   *market size and features*, not proof anyone uses us. For an Indian SMB owner, trust is
   THE buying barrier — this is the single biggest missing thing on the page.
   **Fix:** add a testimonial wall (3–6 quotes: name · business · city · photo · result)
   + a "trusted by N businesses" / logo strip. No customers yet? Use honest pilot/beta
   quotes or founder credibility — but show *humans*.

2. **Hidden setup fee = a trust trap.** The FAQ reveals a one-time ₹2,000–5,000 setup fee,
   but the Pricing section never mentions it. A buyer who commits at "₹999/mo" and then
   discovers a setup fee feels misled — worse than knowing up front.
   **Fix:** state the setup fee transparently in Pricing (or drop it if it's not real).

3. **The story's "number of things" keeps changing.** Hero = "On WhatsApp" (1). Features =
   "Four things… Nothing else" (4). FlowScene shows 4 channels. We actually *sell 5* pillars,
   and **Reviews has no feature card at all** despite being a paid product (₹99/mo). A first-
   time visitor can't tell if this is a WhatsApp tool, a 4-thing platform, or a 5-pillar suite.
   **Fix:** pick ONE narrative count and thread it through hero → features → flowscene →
   pricing in the same order. Either "5 ways to grow" (add the Reviews card) or clearly frame
   Reviews as part of the bundle.

### P1 — clarity & credibility

4. **The actual product is never shown.** Buyers see a phone chat mock and a fake storefront,
   but never the CRM dashboard they'll live in. "Show the product" is a conversion staple.
   **Fix:** add a real (polished) dashboard screenshot — "Run everything from one place."

5. **Problem section is visually unbalanced.** Of the three problem cards, only the *middle*
   one carries the green "Our fix" callout; the other two have dead space below, so the fix
   reads as arbitrary.
   **Fix:** give all three a one-line fix, or move a single fix to a shared strip under the row.

6. **Hero subhead is a run-on.** Two long sentences packing website + store + WhatsApp + orders
   + bookings + 3 languages + 24/7 + 4 business types — high cognitive load above the fold.
   **Fix:** one crisp promise + one supporting line; push the detail down to Features.

7. **CTA copy/casing drifts.** "Try free →", "Try Free", "See how it works", "Talk to us
   first". **Fix:** standardize the primary CTA label + casing site-wide.

### P2 — polish, accessibility, performance

8. **Contrast + reduced-motion.** Verify WCAG-AA contrast on muted text over the dark
   FlowScene/footer; confirm `prefers-reduced-motion` disables the scroll scene, Lenis, and
   ambient motion (a11y + low-end Android, which is most of the audience).
9. **FlowScene feels sparse/abstract on mobile** — lots of empty dark space, the hub shrinks
   tiny, and the metaphor may not land for a non-technical owner. Tighten scene height on
   mobile and/or add one literal line of what's happening.
10. **Decorative overflow on mobile** — a few absolute background blobs exceed viewport width
    (406–640px at 390). Harmless only if `overflow-x:hidden`; confirm no horizontal jiggle.
11. **Lighthouse pass** — metadata/OG verified, but measure INP/LCP on a throttled mobile
    profile; smooth-scroll libs can hurt INP on cheap phones.

## Recommended build order
1. **P0-1 social proof** + **P0-2 pricing transparency** (same deploy — biggest trust jump).
2. **P0-3 unify the pillar story** (decide 5 vs 4, add Reviews card, align everywhere).
3. **P1-4 dashboard screenshot** + **P1-5 problem balance** + **P1-6/7 hero & CTA copy**.
4. **P2** a11y/perf sweep.
