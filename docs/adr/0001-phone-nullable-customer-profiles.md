# ADR 0001 — Make `customer_profiles.phone_normalized` nullable for phone-less channels

- **Date:** 2026-07-01
- **Status:** Accepted (founder-approved)
- **Ticket:** DEV-002 (Instagram pillar), H-0
- **Migration:** `migrations/0015_instagram.sql`

## Context

The unified customer spine (`customer_profiles`, migration `0010`) is **phone-first**:
`phone_normalized` is `NOT NULL` and one profile per `(workspace_id, phone_normalized)` is
enforced by the unique index `customer_profiles_ws_phone_uniq`. Every channel to date
(WhatsApp, website orders, marketing, reviews) has a phone number, so this held.

Instagram breaks that assumption. An inbound Instagram contact is identified only by its
**IGSID** (Instagram-scoped sender id) — there is no phone number, and Meta does not expose
one. To honour the spine's goal (MANIFESTO_ALIGNMENT §1.3: *one profile per human, one
timeline, one order history*), an Instagram contact must be able to exist as a real
`customer_profiles` row that can later be merged with the same human's phone-based profile —
not live in a separate identity island.

## Decision

1. **Relax `phone_normalized` to nullable.** A profile may now exist with no phone, so a
   phone-less Instagram contact is a first-class person on the spine.
2. **Preserve phone dedup with a partial unique index.** The old global-per-workspace
   uniqueness is replaced by a **partial** unique index of the *same scope*, restricted to
   real phones:

   ```sql
   create unique index customer_profiles_ws_phone_uniq
       on customer_profiles (workspace_id, phone_normalized)
       where phone_normalized is not null;
   ```

   Real phones still dedup exactly as before (one profile per workspace+phone); phone-less
   profiles are simply not constrained by it.
3. **Channel identity lives in `customer_identities`** (`channel`, `external_id` → profile),
   a generalised mapping so the IGSID resolver (a later backend ticket) can bind an IG
   contact to the same profile across channels.

## Why this shape

- **One human, one profile.** Without nullable phone, an IG contact would need a fake/sentinel
  phone or a parallel table — both fragment the customer record. Nullable + a channel-identity
  table keeps the spine single-source.
- **The dedup invariant is not weakened for phones.** The partial index keeps the exact
  guarantee that made identity single-source; it only stops applying where there is no phone
  to dedup on.

## Safeguards / blast radius

- **Widening only.** `DROP NOT NULL` can never reject an existing row; the index swap keeps
  the same `(workspace_id, phone_normalized)` scope.
- **The phone-based `ResolveProfile` path is UNAFFECTED.** It normalises phone, returns
  `ErrNoPhone` on empty, keys every read/write on `phone_normalized`, and never inserts a
  null-phone row. Existing phone profiles continue to dedup identically. Creating phone-less
  profiles is a separate (later) write path (the IGSID resolver), not this one.
- **Live-table safe + idempotent.** The migration is additive; the constraint swap is guarded
  with `DROP ... IF EXISTS` then `CREATE ... IF NOT EXISTS`, so re-running is a no-op.

## One-way door

Making a column nullable is hard to reverse once null rows exist (re-adding `NOT NULL` would
require backfilling/removing them). This is accepted deliberately: phone-less profiles are a
required, permanent capability of the multi-channel spine, not a temporary state.

## Consequences

- Backend code that assumes a profile always has a phone must be reviewed (the resolver and any
  rollup/merge logic) — tracked in later DEV-002 tickets, out of scope for H-0 (schema only).
- A future profile-merge path (IG profile ↔ phone profile, when the same human is recognised
  on both) should reconcile to a single row; the `customer_identities` table is the join seam
  for that.
