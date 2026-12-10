# Pet mode — SmartSeller Pets

verified: 2026-12-10 (routes, files and button labels checked in the code; flows not run; the
trial slice was being edited while this was written — re-check anything marked *in flight*)

## What it does, for whom
For a pet shop: bill at the counter and send the receipt on WhatsApp, keep customer and pet
profiles, send reminders (refills, grooming, vaccination) with consent, plus WhatsApp replies.
Status: **pilot.** A separate product with one price that includes WhatsApp replies; price not
published; not purchasable; unlocked by an admin grant or (in flight) a timed free trial.
Product truth: `docs/kb/product/PRODUCT.md`. Plans: `docs/plans/PET_TRIAL_PLAN.md` (§8 wins),
`docs/plans/PET_MODE_PLAN.md`. API contract: `docs/reference/PET_API.md`.

## The three gates
1. **Look and menu** = `workspaces.vertical = 'pet_shop'` (pet mode).
2. **Tools** = a `pet_shop` entitlement in `test`, `active` or `past_due` (`requirePetShop`,
   `internal/httpapi/petshop.go`; otherwise the pet routes answer 404).
3. **Real sends** (receipts, reminders, replies) = `pet_shop` live (`active` / `past_due`), which
   also counts as a live WhatsApp plan (`products.Satisfies`). `test` = "Setup mode": bills save,
   nothing sends.

## Journeys
**Customer** (the pet parent)
1. Buys at the counter → gets the bill as a WhatsApp receipt (needs an approved receipt template).
2. Is asked once for reminder consent (a WhatsApp button) → taps yes or "Stop reminders"
   (handled in `Processor.HandleInbound`, before the plan gate).
3. Messages the shop → the bot replies; health questions get no medical advice.

**Owner**
1. Signs up from the pets landing (`https://pets.smartseller.in` → `/signup?vertical=pet_shop`)
   → pets look (*in flight*: `web/components/VerticalBootstrap.tsx` calls `POST /api/pet/activate`).
2. Without a grant: every tool screen shows the Early access card
   (`web/components/pets/EarlyAccess.tsx`); *in flight*: "Request free trial" form
   (`web/components/pets/TrialRequestForm.tsx` → `POST /api/pet/trial-request`).
3. Today: `/pet` (`web/app/pet/page.tsx`). Counter bill: `/pet/bill`. Customers & pets:
   `/pet/customers`, `/pet/customers/[id]`. Reminders: `/pet/reminders`.
4. Receipts setup: `/settings` → receipts card (`web/components/pets/PetSettingsCard.tsx`): send
   window, submit the receipt templates to Meta.
5. WhatsApp inbox, Products, Orders: the shared CRM screens. Plan and trial dates: `/billing`
   (*in flight*: `web/components/pets/PetToolsPlanRow.tsx`).

**Operator** — all on `/admin/users/[userId]` → **Pet shop card**
(`web/components/admin/PetShopAdminCard.tsx`); find waiting shops on `/admin/users`
(*in flight*: "Waiting for approval" filter).
| Step | Control | Endpoint | Status |
|---|---|---|---|
| Put a workspace in pet mode / take it out | **Turn on / Turn off** | `PUT /api/admin/workspaces/{wsID}/vertical` | on `main` |
| Unlock tools without sends | **Grant trial** (being renamed **Setup only (nothing sends)**) | `PUT …/products/pet_shop` `{state:"test"}` | on `main` |
| Make everything send, no end date | **Make active** | same, `{state:"active"}` | on `main` |
| Take it away | **Revoke** | same, state removed | on `main` |
| Grant a timed free trial | **Start 15-day trial / Start 1-month trial / Custom…** | `POST …/pet/trial` | *in flight* |
| Change the end date / end it | **Extend… / End trial now** | `POST` / `DELETE …/pet/trial` | *in flight* |
| Refuse a request | **Decline** | `POST /api/admin/trial-requests/{id}/decline` | *in flight* |
| See it worked | status badge on the card (`GET …/pet`) | | on `main` |
NO SCREEN: taking payment for Pets (the "Pets payable" slice is not built).

## Data and endpoints
- Migrations `0050`, `0051`, `0053`, `0054`, `0056`–`0059` in `migrations/`; `0060_trial_requests` and `0061_order_paid_at` (*in flight*).
- Handlers: `internal/httpapi/petshop*.go`, `admin_pet.go`, `pet_trial.go` (*in flight*). Domain:
  `internal/petshop/`, `internal/subjects/`, `internal/consent/`, `internal/scheduler/`, `internal/trial/`.
- Frontend: `web/app/pet/`, `web/components/pets/`, `web/lib/petApi.ts`, `web/lib/pets.ts`, `web/lib/nav.ts`.

## Truth sources
Pets pricing story (§3) in `docs/kb/product/TRUTH_SOURCES.md`: one constant per app.

## Invariants
- No ₹ amount for Pets anywhere; never "₹0" as a price; a zero bill reads "Free" and sends no receipt.
- A workspace without a `pet_shop` row behaves exactly as before (non-pet CRM unchanged).
- A paid or admin-granted `whatsapp` row is never changed by a Pets trial.
- No reminder without consent; "Stop reminders" always honoured. WhatsApp STOP is per mode (founder 2026-12-10):
  a STOP to the Pets number stops Pets only, START to it lifts that STOP; staff **Re-subscribe** lifts it for the
  active mode only and narrows a pre-mode all-mode opt-out to the other modes; every change is audited (`0064`).
- No medical advice. Light-only. Bills are idempotent (`0057`). Only an admin unlocks tools; a signup gets the look only.

## Tests and evals
`internal/httpapi/petshop_test.go`, `petshop_counter_test.go`, `admin_pet_test.go`, `pet_trial_test.go` (*in flight*); `internal/petshop/petshop_test.go`; `internal/bot/trial_store_test.go`.
Live: `TestLivePetShopEval` (`internal/bot/live_petshop_eval_test.go`). DB-gated: own test database.

## Known gaps
- At trial end the bot stops for a shop with no WhatsApp plan of its own; only a banner warns.
