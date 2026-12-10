# PRODUCT — what we sell today, to whom

verified: 2026-12-10 · Vision and long-form positioning: `MANIFESTO.md` (founder-owned, not copied here).

## The company in three lines
- **SmartSeller — the Business Growth OS.** Tagline: *Grow your business. We'll handle the rest.*
- SmartSeller does the work; the owner stays in control. AI is the quiet engine, never the pitch.
- Promise: more customers, less work, smarter decisions.

## Who the customer is
Indian small businesses that already sell or take bookings on WhatsApp: salons, boutiques,
clinics, home chefs, hotels, pet shops. The buyer is the owner, usually on a phone, often
writing in Hindi or Hinglish. Phase 1 target: the first 100 businesses.

## Products and their status

| Product | What it does for the owner | Status (2026-12-10) |
|---|---|---|
| **WhatsApp AI** | Replies to customers on the business's own WhatsApp number, 24/7, with exact prices from the owner's list; captures orders, enquiries and complaints; inbox where staff take over; broadcasts; order-update messages | **LIVE — the only product sold in Phase 1** |
| **SmartSeller Pets** | For pet shops: counter bill with a WhatsApp receipt, customer and pet profiles, reminders (refills, grooming, vaccination), plus the WhatsApp replies | **Pilot.** Admin-granted; free trial flow in flight; not purchasable yet |
| Website builder + storefront | AI-built store on `<slug>.smartseller.in` with cart, checkout, orders | Built; "Coming soon" |
| Reviews | Google reviews by QR code; private feedback inbox | Built; "Coming soon" |
| Instagram automation | DM auto-reply, comment-to-DM | Built; waits on Instagram App Review (not submitted) |
| Marketing / Ads | Google and Meta ads | Not built; "Coming soon" |
| Connector | WooCommerce import and order sync, Shiprocket | Built; locked in Phase 1 |
| The Brain / Daily Brief | A morning list of what to do next | Live inside the CRM; advises on WhatsApp only |
| Clinic vertical | Appointments and reports (no live queue) | Discovery only (`docs/plans/CLINIC_DISCOVERY.md`) |

Other products are shown as **Coming soon**, never hidden and never described as available.

## Modes — which CRM a workspace opens
- A workspace runs **exactly one mode at a time**: **products** (the general CRM;
  `workspaces.vertical = ''`), **pets** (`vertical = 'pet_shop'`), later **clinic**.
- The mode is set by the admin (`docs/kb/product/SURFACES.md` §3, Pet shop card). A pets-site
  signup only brings the pets look; tools unlock on the admin grant.
- Giving one user two products with a switch between them is a later idea. It is **not built**.

## The go-live rule (WhatsApp)
- **Test chat is free.** Real WhatsApp messages flow only for a **live** workspace: paid on
  `/billing`, or granted by an admin (free, no end date), or on a live SmartSeller Pets
  entitlement (which counts as a live WhatsApp plan: `products.Satisfies`).
- Checked on every real send (`Processor.CheckWhatsAppSend`). Kill switch: env
  `WHATSAPP_ENFORCE_PLAN=off`.
- A monthly message allowance is included; at the limit the bot stops replying and the owner can
  buy message packs. Numbers and prices: `docs/kb/product/TRUTH_SOURCES.md`.
- **Each business pays Meta directly** for its WhatsApp conversations and template messages.
  SmartSeller's price never includes Meta's fees.

## SmartSeller Pets — the product truth (founder, 2026-12-10)
- A **separate product** with **one price that includes WhatsApp replies**. A pet shop never pays
  for WhatsApp AI and Pets separately.
- **The price is not published.** No ₹ amount for Pets on any screen, and never "₹0" or "free forever".
- **Free trial:** the owner requests it in the CRM; the admin grants it and picks the length
  (15 days / 1 month / custom); every feature is included, receipts really send.
- A live `pet_shop` entitlement counts as a live WhatsApp plan. All-Access does not grant Pets.
- The pet bot gives **no medical advice**.
- Detail and current wording: `docs/plans/PET_TRIAL_PLAN.md` (§8 wins) and `docs/kb/features/pet-mode.md`.

## What the product never does
- The bot never guesses a business detail (price, policy, timing): it says it will check with the
  team and the question is captured for the owner (`docs/kb/features/teach-your-bot.md`).
- It never promises a refund or a confirmed booking unless the owner's instructions allow it.
- It never sends a real WhatsApp message for a workspace that is not live.
- It never sends a reminder without the customer's consent, and honours STOP.

## What we never claim
- That a "Coming soon" product is available.
- AI as the headline. We sell outcomes (more customers, less work), not "an AI bot".
- Made-up numbers, reviews, customer names or logos.
- A price for Pets. A price for anything that is not read from the price book.
- That SmartSeller's price covers Meta's fees.
