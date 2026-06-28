-- 0010_customer_profiles.sql — the unified customer spine (EXECUTION_PLAN §1).
--
-- One persisted "person" per workspace, keyed by normalized phone (E.164 digits,
-- no '+'), optionally bridged to a storefront login account by email. This replaces
-- the read-only runtime aggregation in internal/bot/customers.go: instead of joining
-- four tables by phone on every read, every channel resolves the SAME profile row at
-- write time and stamps its id, so the customer record is single-source.
--
-- This migration is STRICTLY ADDITIVE: a new table + four NULLABLE, initially-unused
-- FK columns. It changes no existing behavior and cannot affect the live bot or the
-- Meta reviewer account. Backfill + write-time stamping land in a later slice.
--
-- Every statement stays idempotent (create-if-not-exists / add-column-if-not-exists).

create table if not exists customer_profiles (
    id                     uuid        primary key default gen_random_uuid(),
    workspace_id           uuid        not null references workspaces(id) on delete cascade,
    phone_normalized       text        not null,                 -- E.164 digits, e.g. "919876543210"
    email                  text,                                 -- optional; many WhatsApp-only customers have none
    name                   text        not null default '',
    storefront_customer_id uuid        references customers(id) on delete set null,  -- link to login account
    opt_in_status          text        not null default 'unknown',   -- opted_in | opted_out | unknown
    total_spent_paise      bigint      not null default 0,
    orders_count           int         not null default 0,
    conversations_count    int         not null default 0,
    channels               text[]      not null default '{}',        -- whatsapp | website | marketing | reviews
    first_seen_at          timestamptz not null default now(),
    last_activity_at       timestamptz,
    created_at             timestamptz not null default now(),
    updated_at             timestamptz not null default now()
);
-- One profile per (workspace, phone) — the dedup key that makes identity single-source.
create unique index if not exists customer_profiles_ws_phone_uniq
    on customer_profiles (workspace_id, phone_normalized);
create index if not exists customer_profiles_ws_email_idx
    on customer_profiles (workspace_id, email) where email is not null;
create index if not exists customer_profiles_ws_activity_idx
    on customer_profiles (workspace_id, last_activity_at desc);
drop trigger if exists customer_profiles_set_updated_at on customer_profiles;
create trigger customer_profiles_set_updated_at before update on customer_profiles
    for each row execute function set_updated_at();

-- Linkage FKs (nullable; populated at write-time + by the backfill in the next slice).
-- ON DELETE SET NULL: deleting a profile never deletes the underlying order/message.
alter table orders
    add column if not exists customer_profile_id uuid references customer_profiles(id) on delete set null;
create index if not exists orders_profile_idx on orders (customer_profile_id) where customer_profile_id is not null;

alter table messages
    add column if not exists customer_profile_id uuid references customer_profiles(id) on delete set null;
create index if not exists messages_profile_idx on messages (customer_profile_id) where customer_profile_id is not null;

alter table marketing_contacts
    add column if not exists customer_profile_id uuid references customer_profiles(id) on delete set null;
create index if not exists marketing_contacts_profile_idx on marketing_contacts (customer_profile_id) where customer_profile_id is not null;

alter table reputation_responses
    add column if not exists customer_profile_id uuid references customer_profiles(id) on delete set null;
create index if not exists reputation_responses_profile_idx on reputation_responses (customer_profile_id) where customer_profile_id is not null;
