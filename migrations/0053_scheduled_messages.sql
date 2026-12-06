-- 0053 — scheduled_messages (pet shop v1, PETSHOP_PLAN §4). Additive + idempotent.
-- 0052 is RESERVED for slice 3 product_reorder and will be applied AFTER this file
-- on existing databases but BEFORE it on an empty one (files apply in name order)
-- — so 0052 must NOT depend on anything created in 0053+.
--
-- A generic outbound queue with NO vertical knowledge: "send template X to this
-- customer at time T, under consent category C". The worker (internal/scheduler,
-- slice 1b) claims due rows with FOR UPDATE SKIP LOCKED, re-checks consent / STOP /
-- subject / entitlement / quota / quiet hours at SEND time, then records the outcome.
--
-- Lifecycle:  pending ──claim──▶ sending ──▶ sent | failed
--                ▲                  │
--                └──── deferred ◀───┘   (quiet hours, closed day, 131049 → retry later)
--             pending/deferred ──▶ cancelled (STOP, pet in memory, replaced …)
-- "Open" = pending | deferred: both are claimable once due and both take part in
-- dedupe, so a new bill REPLACES a deferred reminder exactly like a pending one
-- (otherwise a deferred refill + the new bill's refill would both go out).
-- At-most-once on crash (accepted): a row stuck in 'sending' is failed, not resent.
--
-- dedupe_key (nullable = no dedupe): at most ONE open row per (workspace, customer, key). An
-- enqueue with the same key overwrites the open row (bill again → reminder moves;
-- attempts reset — a new reminder is a new message). A row already 'sending' is
-- outside the index, so a re-enqueue then makes a fresh pending row instead.
--
-- last_error holds only a code + short fixed reason (≤ 200 chars, truncated in
-- the store) — never message bodies or customer data.
--
-- Tenancy is DB-enforced via composite FKs (see 0051):
--   * (workspace_id, customer_profile_id) → customer_profiles: ON DELETE NO ACTION
--     — MergeProfiles re-points rows first; a workspace delete still cascades.
--   * (workspace_id, customer_profile_id, subject_id) → subjects: the subject must
--     be a pet of THIS customer. ON UPDATE CASCADE so moving a pet to the kept
--     profile in a merge carries its queued rows along; ON DELETE CASCADE so a
--     deleted pet leaves no orphan reminders.

create table if not exists scheduled_messages (
    id                  uuid        primary key default gen_random_uuid(),
    workspace_id        uuid        not null references workspaces(id) on delete cascade,
    customer_profile_id uuid        not null,
    subject_id          uuid,
    kind                text        not null check (kind <> ''),      -- e.g. refill_due, grooming_day_before
    category            text        not null check (category <> ''),  -- consent category: receipt | reminders | …
    template_key        text        not null default '',              -- curated template-pack key
    payload             jsonb       not null default '{}'::jsonb
                        check (jsonb_typeof(payload) = 'object'),
    due_at              timestamptz not null,
    status              text        not null default 'pending'
                        check (status in ('pending', 'sending', 'sent', 'failed', 'deferred', 'cancelled')),
    dedupe_key          text,
    attempts            int         not null default 0,
    last_error          text        not null default '',
    wa_message_id       text,
    created_at          timestamptz not null default now(),
    updated_at          timestamptz not null default now(),
    sent_at             timestamptz,
    constraint scheduled_messages_profile_fk foreign key (workspace_id, customer_profile_id)
        references customer_profiles (workspace_id, id) on delete no action,
    constraint scheduled_messages_subject_fk foreign key (workspace_id, customer_profile_id, subject_id)
        references subjects (workspace_id, customer_profile_id, id) on update cascade on delete cascade
);

-- Dedupe: one OPEN row per (workspace, customer, key). Enqueue upserts against
-- this index. Scoped per customer so one customer's key can never replace (or be
-- blocked by) another customer's reminder, whatever key a producer builds.
create unique index if not exists scheduled_messages_open_dedupe_uq
    on scheduled_messages (workspace_id, customer_profile_id, dedupe_key)
    where status in ('pending', 'deferred') and dedupe_key is not null;
-- Claiming: the worker scans open rows by due time (tiny partial index — done rows
-- drop out of it, so it stays small however large the history grows).
create index if not exists scheduled_messages_claim_idx
    on scheduled_messages (due_at) where status in ('pending', 'deferred');
-- Stale-'sending' sweep (crash between claim and outcome).
create index if not exists scheduled_messages_sending_idx
    on scheduled_messages (updated_at) where status = 'sending';
-- Cancel-by-subject.
create index if not exists scheduled_messages_ws_subject_idx
    on scheduled_messages (workspace_id, subject_id) where subject_id is not null;
-- Cancel-by-customer + per-customer timeline; its leading (workspace_id,
-- customer_profile_id) columns also cover both composite FKs' parent-side checks.
create index if not exists scheduled_messages_ws_profile_idx
    on scheduled_messages (workspace_id, customer_profile_id, due_at desc);
-- Delivery status webhooks resolve the row by Meta's message id.
create index if not exists scheduled_messages_wamid_idx
    on scheduled_messages (wa_message_id) where wa_message_id is not null;

drop trigger if exists scheduled_messages_set_updated_at on scheduled_messages;
create trigger scheduled_messages_set_updated_at before update on scheduled_messages
    for each row execute function set_updated_at();
