---
paths:
  - "web/**"
---

# CRM rules (`web/**`, Next.js 16, Tailwind v4)

- **Next 16:** `params` is a Promise (await it in server components; client components use
  `useParams()`). `NEXT_PUBLIC_*` bakes in at build: redeploy after changing. Route groups
  `(name)/` change no URLs; a moved URL ships with a redirect. See `web/AGENTS.md`.
- **Tokens, not hex (R5):** colours, spacing and fonts come from the CSS tokens in
  `web/app/globals.css`. The CRM is light by default with a dark toggle (`data-theme` on
  `<html>`, set in `web/app/layout.tsx`); every screen must read correctly in both themes.
  Pet mode (`data-vertical="pet_shop"`) is light-only.
- **Reuse before rebuild (R3):** search `web/components/` first (`Modal.tsx`, `Guidance.tsx`,
  `Alert.tsx`, `Chrome.tsx`, `Sidebar.tsx`, `PaywallModal.tsx`, and the `pets/`, `billing/`,
  `broadcasts/`, `contacts/`, `import/`, `orders/`, `website/` folders). Never a second screen
  for something that exists.
- **Single source (R1):** API base, domains, support email and brand in `web/lib/config.ts`;
  API calls in `web/lib/api.ts` (pet calls in `web/lib/petApi.ts`); product display defaults in
  `web/lib/products.ts`; price maths in `web/lib/pricing.ts`; pet copy and routes in
  `web/lib/pets.ts`; the menu in `web/lib/nav.ts`; verticals in `web/lib/vertical.ts`.
- **Prices:** never type a ₹ amount for a SmartSeller plan. Live prices come from the price book
  (`docs/kb/product/TRUTH_SOURCES.md`). SmartSeller Pets shows no ₹ amount and never "₹0".
- **UI bar:** production-grade (Stripe / Shopify). No chip grids, tag clouds or raw toggle rows as
  filters: use a compact dropdown bar; date filters have presets plus a custom range. Empty,
  loading and error states say the next step.
- **Responsive:** check 375 px, tablet and desktop; no horizontal scroll; tap targets ≥ 44 px.
- **A new or changed screen** adds or updates its row in `docs/kb/product/SURFACES.md` in the same change.
- **A new API prefix** is tried from a real browser against the real backend once (CORS preflight).
- **Secrets** never reach the frontend; the API returns booleans such as `whatsapp_connected`, never tokens.
- **Storefront freeze:** `web/components/website/SiteRenderer.tsx` + `templateStyles.ts` render
  published stores with 0 LLM tokens and existing stores stay byte-identical; redesigns ship
  behind `Theme.TemplateVersion`.
- **Gate:** `cd web && npm run build` green, output pasted. Say what you actually opened: route, width, theme.
- **Dependencies:** a new npm package needs a written reason (bundle cost, why an existing component cannot do it).
