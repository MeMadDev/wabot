-- 0015_instagram.sql — the Instagram pillar's persistence (development DEV-002, ticket H-0).
--
-- Instagram brings two firsts to the data model:
--   1. A NEW identity channel that has NO phone number. An IG contact is keyed only by its
--      IGSID (Instagram-scoped sender id). The phone-first spine (0010) cannot represent
--      such a person, so this migration RELAXES customer_profiles.phone_normalized from
--      NOT NULL to nullable — the one-way door, founder-APPROVED. The safeguard: the global
--      phone-dedup uniqueness is replaced by a PARTIAL unique index that still enforces one
--      profile per (workspace, phone) for REAL phones, while admitting phone-less profiles.
--   2. A channel→profile mapping table (customer_identities) so a future IGSID resolver can
--      find the same human across channels. This generalises beyond IG (any 'channel' +
--      'external_id'), keeping identity single-source per MANIFESTO_ALIGNMENT §1.3.
--
-- Per-workspace IG connection creds live in their OWN table (instagram_connections), mirroring
-- how WhatsApp creds are stored but kept separate (one provider per table). Comment-to-DM
-- funnel config lives in instagram_comment_funnels.
--
-- SCHEMA ONLY: the AES-256-GCM token write, the IGSID resolver, and webhook routing are later
-- backend tickets. No DB CHECK constraints — allowed values are validated in Go (repo convention).
--
-- Additive + idempotent (create/alter-if-(not-)exists, guarded constraint swap): safe to run
-- twice and on a populated live DB. The phone-based ResolveProfile path is UNAFFECTED — it keys
-- every read/write on phone_normalized and never inserts a null-phone row, so existing phone
-- profiles still dedup exactly as before.

-- 1. instagram_connections — per-workspace IG connection + creds (one IG per workspace in v1).
create table if not exists instagram_connections (
    id               uuid        primary key default gen_random_uuid(),
    workspace_id     uuid        not null references workspaces(id) on delete cascade,
    ig_account_id    text        not null default '',          -- the IG account id; inbound is routed by it
    display_name     text        not null default '',
    access_token_enc text        not null default '',          -- AES-256-GCM, written by backend later
    token_expires_at timestamptz,
    last_refreshed_at timestamptz,
    status           text        not null default 'active',     -- active|expired|error|disconnected (Go-validated)
    last_error       text        not null default '',
    created_at       timestamptz not null default now(),
    updated_at       timestamptz not null default now()
);
-- One IG connection per workspace (v1).
create unique index if not exists instagram_connections_ws_uniq
    on instagram_connections (workspace_id);
-- Route inbound webhooks to the owning workspace by IG account id (only when set).
create unique index if not exists instagram_connections_account_uniq
    on instagram_connections (ig_account_id) where ig_account_id <> '';
drop trigger if exists instagram_connections_set_updated_at on instagram_connections;
create trigger instagram_connections_set_updated_at before update on instagram_connections
    for each row execute function set_updated_at();

-- 2. customer_identities — channel→profile mapping (generalises beyond IG).
--    The IGSID resolver (later ticket) upserts here to bind an external_id to the SAME
--    customer_profiles row, so one human stays single-source across channels.
create table if not exists customer_identities (
    id                  uuid        primary key default gen_random_uuid(),
    workspace_id        uuid        not null references workspaces(id) on delete cascade,
    channel             text        not null,                  -- e.g. 'instagram' (Go-validated)
    external_id         text        not null,                  -- the channel-scoped id, e.g. the IGSID
    customer_profile_id uuid        not null references customer_profiles(id) on delete cascade,
    created_at          timestamptz not null default now()
);
-- One identity per (workspace, channel, external_id) — the dedup key for channel logins.
create unique index if not exists customer_identities_ws_chan_ext_uniq
    on customer_identities (workspace_id, channel, external_id);
-- Reverse lookup: all channel identities for a profile (and FK index for the cascade).
create index if not exists customer_identities_profile_idx
    on customer_identities (customer_profile_id);

-- 3. instagram_comment_funnels — per-workspace comment-to-DM config (v1 includes comments).
create table if not exists instagram_comment_funnels (
    id           uuid        primary key default gen_random_uuid(),
    workspace_id uuid        not null references workspaces(id) on delete cascade,
    keyword      text        not null default '',
    response     text        not null default '',
    enabled      boolean     not null default true,
    created_at   timestamptz not null default now(),
    updated_at   timestamptz not null default now()
);
create index if not exists instagram_comment_funnels_ws_enabled_idx
    on instagram_comment_funnels (workspace_id, enabled);
drop trigger if exists instagram_comment_funnels_set_updated_at on instagram_comment_funnels;
create trigger instagram_comment_funnels_set_updated_at before update on instagram_comment_funnels
    for each row execute function set_updated_at();

-- 4. Relax customer_profiles.phone_normalized — the one-way door (founder-APPROVED).
--    Widen NOT NULL → nullable so a phone-less IG profile is legal. This is safe (widening
--    can never reject an existing row).
alter table customer_profiles alter column phone_normalized drop not null;

-- Replace the EXISTING per-workspace unique index 'customer_profiles_ws_phone_uniq'
-- (from 0010: a plain UNIQUE INDEX on (workspace_id, phone_normalized)) with a PARTIAL one
-- of the SAME scope, restricted to non-null phones. Phone dedup STILL holds for real phones;
-- phone-less IG profiles are no longer caught by it. (0010 created an INDEX, not a table
-- CONSTRAINT, so we DROP INDEX — drop the constraint form too, defensively, in case any
-- environment promoted it.)
alter table customer_profiles drop constraint if exists customer_profiles_ws_phone_uniq;
drop index if exists customer_profiles_ws_phone_uniq;
create unique index if not exists customer_profiles_ws_phone_uniq
    on customer_profiles (workspace_id, phone_normalized)
    where phone_normalized is not null;
