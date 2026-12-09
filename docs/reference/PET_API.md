# PET_API — Pet shop API (vertical #1, slice 2)

The contract the `pets.smartseller.in` frontend is built against. Plan: [PETSHOP_PLAN.md](../plans/PETSHOP_PLAN.md).
Code: `internal/httpapi/petshop*.go` (handlers), `internal/petshop` (pricing, receipt params, template
pack, consent buttons), `internal/bot/counter_bill_store.go`, `pet_consent_tap.go`, `pet_parents_store.go`.

## Conventions

- Base URL: `https://wabot-2v0w.onrender.com/api/pet` (same backend + auth as every `/api` route:
  `Authorization: Bearer <Supabase JWT>`; the workspace comes from the token, never the body).
- JSON in and out. Request bodies are capped at 64 KB (larger → 413 `request_too_large`).
- **Money is integer paise** in every `*_paise` field. Every amount also comes pre-formatted as a
  rupee string (`total`, `unit_price`, …) — display those, never format paise yourself.
- **The server prices every bill.** A client total is never read.
- Times are RFC 3339. "Today" and send windows are India time (IST).
- Errors: **always** `{"error": "<human message>", "code": "<code>"}`. `error` is safe to show; it never
  carries a raw database, network or Meta message (those are logged server-side only).

| HTTP | code | Meaning |
|---|---|---|
| 400 | `invalid` | bad/missing field — `error` is safe to show |
| 400 | `pet_not_found` | a bill line names a pet that isn't an active pet of this customer |
| 403 | `pet_shop_not_live` | action sends to WhatsApp/Meta but the service isn't active (paid / admin-granted) |
| 404 | `not_found` | not this workspace's id — **or the workspace isn't in pet mode with a granted pet shop service** |
| 409 | `vertical_conflict` | `/activate` on a workspace that already runs a different business system (never overwritten) |
| 409 | `consent_locked` | the customer stopped reminders themselves; only their own tap re-enables |
| 409 | `opted_out` | the customer opted out of WhatsApp (typed STOP) |
| 409 | `outside_window` | customer hasn't messaged in 24 h, so the consent question can't be sent |
| 409 | `whatsapp_not_connected` | no WhatsApp number / Business Account connected |
| 409 | `send_blocked` | WhatsApp send refused — `error` is one of: WhatsApp not live on the account, this month's messages used up, no number connected, or a generic "WhatsApp didn't accept the message — please try again" |
| 409 | `undo_expired` | Undo too late (window passed or the receipt is already going out) |
| 413 | `request_too_large` | request body over 64 KB |
| 429 | `rate_limited` | the reminders question was already sent to this customer today |
| 500 | `internal` | server-side failure — `error` is a generic "something went wrong — please try again" |
| 503 | `unavailable` | WhatsApp / Postgres not configured on the server (dev only) |

## Gating (the feature is dark by default)

1. Every route **except** `GET /status` and `POST /activate` answers **404** unless the caller's workspace
   has **both** `vertical = 'pet_shop'` (pet mode — the look, self-serve) **and** a granted `pet_shop`
   entitlement (state `test`, `active` or `past_due` — admin-granted; `canceled`/none = not granted).
   A normal SmartSeller workspace — and a pets-host signup before an admin grant — sees nothing;
   nothing is written.
2. Things that put a message on WhatsApp or submit to Meta also need the **`pet_shop` entitlement to
   be live** (state `active` or `past_due`) → otherwise **403 `pet_shop_not_live`**:
   template submit, consent question. Bills are still saved when not live; only the receipt is skipped
   (`receipt.reason = "pet_shop_not_live"`).
   **Sending also needs the workspace's WhatsApp plan to be live with messages left** (the same gate as
   every real WhatsApp send) — a bill then saves with `receipt.reason` `whatsapp_not_live` /
   `quota_exhausted`, and the consent question answers 409 `send_blocked`.
3. All-Access does **not** include the pet shop service (it's sold separately).
4. The scheduler worker re-checks vertical + entitlement + consent + STOP + quota at **send time**
   and cancels anything no longer allowed (`not_entitled`, `vertical_off`, `opted_out`, …). A receipt
   that still hasn't gone out **6 hours** after the bill is cancelled (`receipt_stale`) — never sent late.

### How a workspace becomes a pet shop

Two independent switches: **pet mode** (`vertical = 'pet_shop'`, drives the look) and the **grant**
(`pet_shop` entitlement, unlocks the tools). Signup from `pets.smartseller.in` turns on pet mode only —
**never** the grant.

- **Pet mode (self-serve):** after signup the pets host calls `GET /status`; if `can_activate`
  (the workspace has no vertical yet), `POST /activate`. No entitlement needed. It only ever sets an
  empty vertical to `pet_shop` (atomic set-if-empty); it never overwrites another vertical (409
  `vertical_conflict`) and never clears one.
- **Grant (admin only):** grant **both** products:
  - `PUT /api/admin/workspaces/{wsID}/products/pet_shop` `{"state":"active"}` (existing grant UI; `"test"` = trial: tools unlocked, no real sends)
  - `PUT /api/admin/workspaces/{wsID}/products/whatsapp` `{"state":"active"}` — the WhatsApp plan every real
    send needs (receipts and the consent question included); without it bills save with no receipt
- **Admin vertical switch:** `PUT /api/admin/workspaces/{wsID}/vertical` `{"vertical":"pet_shop"}` → 204
  (`""` turns pet mode off; 400 unknown, 404 missing).
- **The real off switch is the entitlement.** The vertical is only the look: an admin who clears it
  while the grant stays can be undone by the owner (`POST /activate` sets it again) — accepted (QA D4).
  To switch a shop's tools off, revoke / cancel its `pet_shop` entitlement. The service can't be bought
  self-serve: `POST /api/billing/checkout` refuses `pet_shop` (400) whatever its price-book status, and
  it is not a pillar, so signup can't seed it.
- The customer's reminders consent tap (webhook) is recorded only for a workspace in pet mode **with**
  a granted entitlement — the same gate as the routes.

## Screens → endpoints

| Screen | Endpoints |
|---|---|
| Host bootstrap / activation | `GET /status`, `POST /activate` |
| **Today** | `GET /today`, `GET /bills` |
| **New bill** | `GET /customers/lookup`, `POST /pets` (+ Pet), `POST /bills`, `DELETE /bills/{id}` (Undo), `GET /api/products` (existing catalogue; each product carries `price_paise` — see below) |
| **Reminders** | `GET /customers/{id}/scheduled` (per customer; workspace-wide list comes with slice 3) |
| **Grooming** | none yet (slice 4) — templates already in the pack |
| **Pet parents** | `GET /customers`, `GET /customers/{id}`, `PUT /customers/{id}/consent`, `POST /customers/{id}/consent/ask`, `GET/PUT /pets/{id}`, `PUT /pets/{id}/status` |
| **Pet settings** | `GET/PUT /settings/send-window`, `GET /templates`, `POST /templates/submit` |

---

## Status & activation

### `GET /status` (any workspace)
```json
{ "vertical": "pet_shop", "enabled": true, "entitlement": "active", "granted": true, "live": true, "can_activate": false }
```
`enabled` = pet mode on. `entitlement`: `""` (none) · `test` · `active` · `past_due` · `canceled`.
`granted` = the tools are unlocked (test / active / past_due) — with `enabled`, the pet routes answer.
`live` = active or past_due (real sends). `can_activate` = the workspace has no vertical yet.
Pets host: `!enabled && can_activate` → turn on pet mode; `enabled && !granted` → "waiting for SmartSeller
to switch on your tools" screen; `enabled && granted` → Today.

### `POST /activate` (any workspace) — turn on pet mode
No body, no entitlement needed. 200 with the status object above; calling it again is a 200 no-op.
409 `vertical_conflict` if the workspace already runs a different vertical (unchanged).

## Today

### `GET /today`
```json
{ "date": "2026-12-07", "bills_count": 14, "total_paise": 3245000, "total": "₹32,450",
  "receipts_sent": 11, "receipts_on_the_way": 2, "receipts_failed": 1, "receipts_not_needed": 0,
  "receipts_not_out": { "pet_shop_not_live": 1 },
  "recent_bills": [ <bill>, … up to 20 ] }
```
Voided bills are excluded from the counts and total but appear in `recent_bills` with `status:"cancelled"`.
Every live bill today counts in exactly one of `receipts_sent` (sent), `receipts_on_the_way` (queued /
sending), `receipts_not_needed` (a free ₹0 bill — reason `zero_total`, no receipt by design, never a
failure) or `receipts_failed` — its receipt is **not on its way**: `not_queued`, `delayed`, `failed` or
`cancelled` (one rule in code, `petshop.ReceiptOnItsWay`); show it as "N receipts didn't go out".
So `receipts_sent + receipts_on_the_way + receipts_failed + receipts_not_needed = bills_count`.
A free bill still counts in `bills_count` and adds 0 to `total_paise`.
`receipts_not_out` splits `receipts_failed` by reason — the bill's `receipt.reason` (the not-queued
reasons table below, or the worker's code such as `send_failed`), or the receipt state (`delayed`,
`failed`, …) when there is none. Always an object (`{}` when none).

## Pet parents

A customer is the spine `customer_profiles` row (`id` = uuid). Shape used below:
```json
{ "id": "uuid", "name": "Asha", "phone": "919820012345",
  "pets": [ <pet>, … ],
  "reminders": { "status": "granted", "source": "customer_tap", "captured_at": "2026-12-07T10:00:00Z" },
  "whatsapp_opted_out": false }
```
`reminders.status`: `granted` · `revoked` · `not_asked`. `source`: `customer_tap` · `counter_verbal` ·
`stop_keyword` · `owner`. Show "Opted out of WhatsApp" when `whatsapp_opted_out`, "Opted out of
reminders" when `reminders.status = revoked`.

### `GET /customers/lookup?phone=98200%2012345`
Counter lookup while typing the number (any Indian format). `{"found": true, "customer": {…}}` or
`{"found": false, "phone": "919820012345"}`. 400 `invalid` for an unusable number.
`pets` lists **every** pet of the customer, including `in_memory` and `archived` ones — filter on
`status` (the New bill pet picker should offer only `active` pets; a bill line naming any other is
400 `pet_not_found`).

### `GET /customers`
`{"customers": [{"id","name","phone","last_activity_at","pets":[…],"reminders":{…},"whatsapp_opted_out":false}]}`
— customers with ≥ 1 pet **or** ≥ 1 live (not undone / cancelled) counter bill (a bill-only customer
has `"pets": []`), most recent first (max 200). `reminders` / `whatsapp_opted_out` are the same as in the customer shape above.
`pets` includes `in_memory` / `archived` pets too — filter on `status`.

### `GET /customers/{id}` → the customer shape. 404 if not this workspace's.

### `GET /customers/{id}/scheduled`
`{"messages": [ {id, kind, category, template_key, payload, due_at, status, last_error, sent_at, subject_id, …} ]}`
— the customer's queued/sent/cancelled messages, newest due first (max 100). `status`: pending · sending ·
sent · failed · deferred · cancelled; `last_error` is a short code (e.g. `no_consent`, `opted_out`,
`subject_inactive`, `bill_voided`, `meta_131049`).

### `PUT /customers/{id}/consent`
`{"status": "granted"}` = staff heard a verbal yes (`counter_verbal`); `{"status": "revoked"}` = owner
turns reminders off (cancels queued reminders). Response:
`{"reminders": {…}, "cancelled": 2}`. 409 `consent_locked` when staff try to turn reminders **on** after
the customer stopped them themselves. Turning them **off** over a customer's own stop is a 200 no-op that
returns the customer's row unchanged (`source` stays `customer_tap` / `stop_keyword`), so staff can never
erase who stopped them.

### `POST /customers/{id}/consent/ask`
Sends the WhatsApp question *"Would you like {shop} to remind you…?"* with buttons **Yes, remind me /
No thanks**. Only works if the customer messaged in the last 24 h (WhatsApp rule) — otherwise ask at the
counter and use `PUT …/consent`. At most **once per customer per day** (429 `rate_limited`). The send
finishes even if the counter closes the page. 202 `{"sent": true}`. Errors (all `{"error","code"}`): 403
`pet_shop_not_live`; 409 `opted_out` / `whatsapp_not_connected` / `outside_window`; 503 `unavailable`
(dev servers without WhatsApp); 409 `send_blocked`, where the day's slot depends on why:

| cause | `error` | day's slot |
|---|---|---|
| WhatsApp plan / monthly limit / no number | the plan's own message ("WhatsApp isn't live on this account yet…", "this month's WhatsApp messages are used up…") | given back — retry at once |
| WhatsApp unreachable (network error, timeout, 5xx) | "Couldn't reach WhatsApp — please try again in a moment." | given back — retry at once (same rule as the template-submit cooldown) |
| WhatsApp refused it (a 4xx answer) | "WhatsApp didn't accept the message — ask at the counter instead" | kept — a retry today gets 429; ask at the counter and use `PUT …/consent` |

The customer's tap is recorded automatically (inbound webhook) as `customer_tap`: **Yes** → granted;
**No thanks** / **Stop reminders** → reminders revoked (bills keep coming). A tap counts only when it
replies to a message we sent that customer (WhatsApp's `context.id` = a message from the shop's bot or
a scheduled template); any other `pet:` tap is logged and dropped, never answered by the AI. The
`pet:` button-id prefix is **reserved** (any case, surrounding spaces ignored): bot templates
can't use it as a button/row id (`PUT /api/bots/{id}/draft` and save/publish return 400), an owner's
WhatsApp template can't use it as quick-reply button text (400), and an AI or staff message carrying
it is never sent. Typed "stop"/"cancel" remains the existing full WhatsApp opt-out — and staff
can't undo it: editing that contact keeps `opted_out`, deleting it is refused (409), and the STOP is
also kept as a `whatsapp` consent revoke that every receipt / question / scheduled send checks.

## Pets

Pet shape (subjects row):
```json
{ "id": "uuid", "workspace_id": "uuid", "customer_profile_id": "uuid", "kind": "pet",
  "name": "Bruno", "species": "dog", "breed": "Indie", "birthday": "2022-03-01",
  "status": "active", "attrs": {}, "created_at": "…", "updated_at": "…" }
```
`species`: `dog` · `cat` · `other` · `""` (case-insensitive on input). `birthday` `YYYY-MM-DD` or empty,
never in the future (400 `invalid`). `name` and `breed` ≤ 80 characters.
`status`: `active` · `in_memory` · `archived`. `attrs`: free JSON object, ≤ 4 KB.

### `POST /pets` → 201 pet
Either `{"customer_id": "uuid", "name": "Bruno", "species": "dog", "breed": "", "birthday": ""}` or, for a
new customer at the counter, `{"phone": "9820012345", "customer_name": "Asha", "name": "Bruno", …}`
(creates the customer in the same transaction — concurrent first pets for a new number both succeed;
an existing name is never overwritten; a rejected pet creates no customer). 404 for another
workspace's customer.

### `GET /pets/{id}` · `PUT /pets/{id}`
PUT body: `name, species, breed, birthday, attrs` (owner and status can't change here) → pet.
**PUT replaces every field:** send the whole pet — a field left out is cleared (`attrs` → `{}`).

### `PUT /pets/{id}/status` `{"status": "in_memory"}`
→ `{"pet": {…}, "reminders_cancelled": 3}`. Leaving `active` cancels every queued message **about** that
pet in the same transaction; other pets are untouched; history is kept. A bill's receipt is about the
sale, not the pet, so it still goes out. Any other `status` → 400 `invalid` ("status must be active,
in_memory or archived").

## Bills (counter)

### `POST /bills`
```json
{ "phone": "98200 12345",
  "name": "Asha",
  "payment": "cash",
  "idempotency_key": "c1f6…-one-per-bill",
  "reminders_consent": true,
  "language": "en",
  "items": [
    { "product_id": 12, "qty": 2, "pet_id": "uuid" },
    { "product_id": 15, "qty": 1, "unit_price_paise": 45000 },
    { "name": "Chew toy", "unit_price_paise": 19900, "qty": 1 }
  ] }
```
- `phone`: any Indian format (`98200 12345`, `098200…`, `+91 98200…`, `+91 0 98200…`). Bills save for any
  usable number, but receipts go only to Indian mobiles (`not_indian_mobile` otherwise).
- `payment`: `cash` · `upi` (recorded paid) · `due` (recorded unpaid).
- `idempotency_key` (required, ≤ 100 chars): generate one per bill on the client and **reuse it on
  retry**. The same key returns the original bill (`200`, `"replayed": true`) and writes nothing. A
  reused key with a different body still returns the original bill.
- Items (1–50): a catalogue `product_id` (price from Products; optional `unit_price_paise` overrides it
  **for this bill only** — the catalogue is untouched; `0` makes it a free line), or a **quick item**
  `name` + `unit_price_paise` (> 0). A quick item reuses the product with the same name
  (case-insensitive); otherwise it is added to Products **only when the bill is stored** (never on a
  replay or a rejected bill) — once, even when several bills name the same new item at the same time —
  at most **10 new items per bill**. `<`, `>` and control characters are
  stripped from names. A `product_id` that is switched off in Products is refused (400 `invalid`); a
  catalogue product with no price needs a per-bill price. `qty` 1–999; unit price ≤ ₹10,00,000.
  `pet_id` (optional) must be an **active** pet of this customer → else 400 `pet_not_found` (checked
  in the bill's transaction — a rejected bill creates no customer).
- `reminders_consent: true` records the verbal yes (`counter_verbal`).
- `language`: receipt template variant `en` (default) · `hinglish` (falls back to the other if only one is approved).

Response **201** (bill shape, also used by every bill endpoint):
```json
{ "id": "5a1b2c3d-…", "number": "5A1B2C3D",
  "customer_id": "uuid", "customer_name": "Asha", "customer_phone": "919820012345",
  "items": [ { "product_id": 12, "name": "Royal Canin 10 kg", "qty": 2,
               "unit_price_paise": 320000, "unit_price": "₹3,200",
               "line_total_paise": 640000, "line_total": "₹6,400", "pet_id": "uuid" } ],
  "total_paise": 999850, "total": "₹9,998.50",
  "payment": "cash", "payment_status": "paid", "status": "delivered",
  "created_at": "2026-12-07T10:44:01+05:30", "undo_until": "2026-12-07T10:44:11+05:30",
  "receipt": { "status": "queued", "template_key": "ss_pet_receipt", "due_at": "…" },
  "reminders_consent": "granted" }
```
`number` is the bill's short reference — the first 8 characters of `id`, upper-cased (the same rule as
order numbers in WhatsApp order updates); it is what the receipt quotes.
`receipt.status`: `queued` · `sending` · `sent` · `delayed` (a short retry, e.g. a lookup failed;
`reason` says why, `due_at` when) · `failed` · `cancelled` · `not_queued`.
`receipt.reason` explains a non-sent state. A `not_queued` reason is stored with the bill, so
`GET /bills/{id}`, the bills list and a same-key replay show the same reason as the create:

| reason | meaning |
|---|---|
| `zero_total` | the bill's total is ₹0 (every line free) — no receipt is ever sent for it. Checked first, so a free bill never shows another reason. Not a failure (Today: `receipts_not_needed`) |
| `pet_shop_not_live` | pet shop service not active |
| `whatsapp_not_live` | the WhatsApp plan isn't live (not paid / not granted) |
| `quota_exhausted` | this month's WhatsApp messages are used up |
| `opted_out` | the customer opted out of WhatsApp |
| `whatsapp_not_connected` | no WhatsApp Business Account connected |
| `not_indian_mobile` | receipts go only to Indian mobile numbers (91 + 10 digits starting 6–9) |
| `shop_name_missing` | the business name is blank (or only a link / handle / phone number) — set it in Settings |
| `template_not_approved` | no approved SmartSeller receipt template yet |
| `receipt_cap` | the shop sent 500 receipts today (abuse cap) |
| `phone_throttle` | this number already got 5 receipts today |

Later states carry the worker's code: `quota_blocked` (plan/limit at send time — `cancelled` at once,
since the next try would be past 6 h), `meta_131049` (Meta's per-user limit — `failed` at once, same
reason), `receipt_stale` (not out within 6 h — dropped), `bill_voided` (the bill was undone **or**
cancelled in Orders before the receipt went), `delivery_failed`, `send_failed`, `opted_out`,
`check_failed` (`delayed`, retried in 15 min), ….
The receipt's shop name `{{1}}` is the business name with links, domains, @handles and phone-like
numbers removed, capped at 60 characters (`PUT /api/workspace` also strips control characters and
caps the stored name at 80).
`reminders_consent` (create only): `granted` · `locked_by_customer` (they stopped reminders themselves).

**The sale is always saved**, whatever happens to the receipt. A counter bill is an `orders` row
(`source:"counter"`, `status:"delivered"`) so it appears once in Orders; it **never** triggers
order-lifecycle WhatsApp messages (every stage is pre-claimed), even if its status is edited later.

### Undo — `DELETE /bills/{id}`
Within `undo_until` (server window 10 s; show an 8 s Undo) and before the receipt starts sending:
voids the bill (`status:"cancelled"`) and cancels its receipt → 200 bill. Idempotent. Later → 409
`undo_expired`. The receipt is queued due at `undo_until`, so it never goes out while Undo is possible.

### `GET /bills/{id}` → bill · `GET /bills?since=<RFC3339>&limit=50&customer_id=<uuid>`
List newest first; default last 30 days, `since` reaches back at most 366 days (earlier is clamped),
limit ≤ 500 (default 50): `{"bills": [ <bill>, … ]}`.
`customer_id` (optional) = only that customer's bills; another workspace's customer or a malformed id
returns an empty list (200), never someone else's bills.

### Catalogue prices for the counter estimate
`GET /api/products` (the existing catalogue route) returns each product with `price_paise`: the
product's `price` text read by **the same strict parser counter bills use** (`bot.ParsePricePaise`), or
`null` when it has no usable price (a bill line for it then needs `unit_price_paise`). Use it for the
on-screen estimate; the server still prices the bill.

The parser accepts exactly **one** amount: optional `₹` / `Rs` / `Rs.` / `INR`, digits with Indian
(`1,00,000`) or Western (`100,000`) grouping, up to 2 decimals, an optional `k` / `thousand` (×1,000),
`lakh` / `lakhs` / `lac` / `lacs` (×1,00,000 — a bare `L` is **not** lakh: at a pet shop `5 L` means
litres, so `₹5L` is no price) or `cr` / `crore` (×1,00,00,000) multiplier, and an optional trailing
`/-` or `only`. `Free` = 0. Anything else is **no price** (`null`): several amounts (`2 for ₹300`,
`MRP ₹999, now ₹799`), ranges (`₹100-200`), `From ₹500`, `₹500 per kg` (put the unit in the product's
`unit` field), or a 3-digit decimal (`₹1.299`). (`₹25k` = ₹25,000, `₹1.5 lakh` = ₹1,50,000.)

## Settings

### `GET /settings/send-window` · `PUT /settings/send-window`
```json
{ "open_minute": 600, "close_minute": 1200, "closed_day": 1 }
```
Minutes after midnight IST, `[open, close)`; `closed_day` 0 = Sunday … 6 = Saturday, omit/null = open
daily. Default 10:00–20:00 every day. Reminders wait for the next open slot; **receipts ignore the
window** (they answer a purchase that just happened). 400 `invalid` if `open ≥ close` or out of range.

### `GET /templates`
```json
{ "connected": true, "synced": true,
  "features": { "receipt": "ready", "refill_due": "waiting_for_approval", "grooming_confirmed": "not_submitted",
                "grooming_day_before": "not_submitted", "grooming_due": "rejected", "care_due": "waiting_for_approval" },
  "templates": [ { "key": "ss_pet_receipt", "purpose": "receipt", "variant": "en", "category": "utility",
                   "body": "Thanks for shopping at {{1}}! …", "footer": "Receipt - not a tax invoice",
                   "status": "approved" },
                 { "key": "ss_pet_refill_due", "purpose": "refill_due", "variant": "en", "category": "utility",
                   "body": "…", "buttons": [ { "type": "quick_reply", "text": "Stop reminders" } ],
                   "status": "rejected", "reject_reason": "PROMOTIONAL" }, … 12 ] }
```
Status per template: `not_submitted` · `pending` · `approved` · `rejected`. Each feature shows
**"Waiting for WhatsApp approval"** until one of its variants is `approved` (`features[purpose]`:
`ready` · `waiting_for_approval` · `rejected` · `not_submitted`). When connected, this call syncs the
review state from Meta first — at most **once a minute** per workspace (`synced:false` = not synced
on this call: throttled or Meta unreachable; the stored state is shown). `footer`, `buttons` and
`reject_reason` are **omitted when empty**.

### `POST /templates/submit` `{"variants": ["en", "hinglish"]}` (default `["en"]`)
Submits every pack template of those variants that isn't already pending/approved (rejected ones are
resubmitted — each template at most **once per 10 minutes**). The 10 minutes start only when Meta
answered (accepted it, or refused it with a 4xx); when Meta couldn't be reached (network error,
timeout, 5xx) nothing is counted and an immediate retry goes through. One failure never blocks the
rest; a per-template `error` is one of three fixed lines (Meta's own text is logged, not returned):
```json
{ "templates": [ { "key": "ss_pet_receipt", …, "status": "pending" },
                 { "key": "ss_pet_care_due", …, "status": "not_submitted",
                   "error": "WhatsApp didn't accept this template — try again later" },
                 { "key": "ss_pet_grooming_due", …, "status": "not_submitted",
                   "error": "couldn't reach WhatsApp — please try again" },
                 { "key": "ss_pet_refill_due", …, "status": "rejected",
                   "error": "submitted recently — try again in a few minutes" } ] }
```
Request errors: 400 `invalid` (unknown variant), 403 `pet_shop_not_live`, 409 `whatsapp_not_connected`,
503 `unavailable`. Templates appear in the owner's WhatsApp → Templates list too. Names starting with
`ss_` are **reserved for SmartSeller**: the owner's own template builder and the order-update
template drafts refuse them (400), and the Brain never drafts one, and a pack
send only ever uses a SmartSeller-authored row that is still categorised UTILITY (a template Meta
recategorises to MARKETING stops being used for receipts). Each sync records Meta's own category and
body for every pack template; a row is used only while Meta says UTILITY and its body is still the
pack's copy (an edit in WhatsApp Manager takes it out of use until resubmitted).

### The pack (fixed copy, zero LLM; all submitted as UTILITY)
| Purpose | Variables (same order in both variants) | Buttons | Used by |
|---|---|---|---|
| `receipt` | shop · bill no · date · items · total | none | counter bill (now) |
| `refill_due` | customer · pet · product · shop | Remind later · Stop reminders | slice 3 |
| `grooming_confirmed` | pet · day · time · shop | Change time · Cancel booking | slice 4 |
| `grooming_day_before` | pet · time · shop | I'll come · Change time · Cancel booking | slice 4 |
| `grooming_due` | weeks · pet · shop | Book grooming · Remind later · Stop reminders | slice 4 |
| `care_due` | customer · pet · care item · date · shop | Got it · Remind later · Stop reminders | slice 5 |

The receipt has **no buttons and no promotional line** so it stays a utility receipt; the reminders
question is the separate in-window message above (PETSHOP_PLAN §3).

**Quick-reply taps on pack templates.** The webhook now parses template quick-reply taps (Meta type
`button`). Only payloads starting with `pet:` are routed (to the consent handler); every other
template tap is dropped unprocessed exactly as before, so no other workspace changes. The pet
payloads (`pet:remind:stop`, …) are attached to each button **at send time** — that is Slice 3, when
reminders start sending; slice 2 sends only the receipt, which has no buttons.

---

## Decisions needed (safest default chosen — founder to confirm)

1. **Decided (founder, petshop-v1 S0):** pets-host signup / `POST /activate` turns on pet mode (the
   look) only; the tools unlock only when an admin grants `pet_shop` (`test` to explore, `active` to
   send). Signup never grants the entitlement.
2. **Entitlement lapse** cancels queued pet messages at send time (`not_entitled`), receipts included —
   never a late send. Refill reminders are re-created by the next bill (slice 3).
3. **All-Access does not include** the pet shop service (separate SKU `pet_shop`; placeholder price
   ₹999 / ₹2,499 / ₹8,999 — same terms as WhatsApp AI — status "Coming soon", so not purchasable;
   it appears in `/public/plans` but the CRM and marketing site render only the SKUs they know, so it
   shows only in `/admin/pricing`).
4. **Hinglish templates** are registered with Meta language code `en` (Latin script) under their own
   names (`…_hinglish`). Meta may prefer `hi`; review after the first submission.
5. **Reminder templates are submitted as UTILITY** per the plan (expect Meta to recategorise refill /
   grooming-due as marketing). No "Reply STOP" footer: typed STOP is a *full* opt-out now, so the
   "Stop reminders" button is the reminders-only path.
6. **Counter bills don't decrement tracked stock** (inventory is out of v1) and don't trigger the
   activation "first order" milestone.
7. **The consent question is staff-triggered** (`/consent/ask`, in-window only). Auto-asking when a
   billed customer first replies is a follow-up.
8. **Template quick-reply taps** are parsed and routed by `pet:` payload (see "The pack"); Slice 3 must
   set those payloads when it sends reminder templates.
9. Undo window is 10 s server-side for an 8 s on-screen Undo.
10. **Decided (PM, review D2): sending needs BOTH** the `pet_shop` service and a live WhatsApp plan with
    messages left. The bill checks the plan up front and reports `whatsapp_not_live` / `quota_exhausted`
    honestly; a receipt that can't go out within **6 hours** is dropped (`receipt_stale`) rather than sent
    late (reminders keep the existing 7-day quota retry).
11. **Receipt abuse caps:** 500 receipts per shop per IST day, 5 per customer number per day (the bill
    still saves; `receipt_cap` / `phone_throttle`; enforced under a per-shop lock, so simultaneous bills
    can't overshoot). Item names on the receipt are stripped of links, bare
    domains, @handles and phone-like numbers (8+ digits) — a name made only of those prints as "Item".
12. **Network failure while creating a bill (review D7, not built):** the client must retry with the
    **same** `idempotency_key` — the server returns the stored bill (`replayed: true`) or creates it once.
    A "pending bills" outbox on the device is a frontend decision.
13. **Meta call budgets** are per server process (in memory): template sync once a minute per shop,
    each template submit once per 10 minutes (only after Meta answered), the reminders question once per customer per day. Fine on the single Render instance; move to the DB if the
    API ever runs on several instances.
14. Quick items join Products as **active** products (so the WhatsApp bot can quote them); a quick
    item matched by name to a switched-off product is billed without switching it back on.

## TODO (deferred from the round-2 security review)

- **Security M4** — bind the pack's quick-reply payloads (`pet:remind:stop`, …) to the scheduled row
  they were sent with **before reminder templates start sending in Slice 3**. Today the only `pet:`
  buttons sent are the in-window consent question's, checked against `context.id`.
- **Security L2** — deferred as low; see the round-2 security-auditor report on the pet shop
  slice-2 dev-flow tickets.
