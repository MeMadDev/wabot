---
paths:
  - "site/**"
  - "web/lib/help/**"
  - "internal/assistant/kb.md"
  - "internal/assistant/kb_pets.md"
---

# Copy rules (marketing site, help centre, Meera's knowledge)

- **No typed prices for SmartSeller plans.** The site reads the live price book
  (`site/lib/products.ts` holds display fallbacks and the maths); Meera and bots use
  `{{price.<sku>.<field>}}` tokens; help pages import constants. Sources and the allow-list:
  `docs/kb/product/TRUTH_SOURCES.md`. Run its grep after any copy change.
- **SmartSeller Pets:** a separate product with one price that includes WhatsApp replies. The
  price is not published: no ₹ amount for Pets anywhere, never "₹0", never "free forever". Use
  the one constant per app (`PET_PRICING_NOTE` in `web/lib/pets.ts`; the pricing block in
  `site/lib/pets.ts`). Current wording: `docs/plans/PET_TRIAL_PLAN.md` §8.
- **Status wording:** only WhatsApp AI is sold in Phase 1. Other products are "Coming soon",
  never hidden and never described as available.
- **Positioning:** SmartSeller does the work, the owner stays in control; AI is not the pitch
  (`MANIFESTO.md`).
- **No invented proof:** no made-up reviews, testimonials, customer names, numbers or "as seen in".
  Every statistic needs a source and date.
- **Pets and clinics:** no medical advice in any copy.
- **Meta fees:** template and conversation fees are billed by Meta to the business's own
  WhatsApp account; never imply SmartSeller includes them.
- **Meera's knowledge** (`internal/assistant/kb.md`) must match the product; links only to CRM pages
  that exist (`docs/kb/product/SURFACES.md`).
- **Plain language** an Indian shop owner understands; mirror Hinglish only where the surface already does.
- **Site constants:** domain, app URL and emails come from `site/lib/config.ts`.
