-- 0002_marketing_contacts.sql — Marketing pillar (M0): the contact audience.
--
-- Additive, idempotent migration applied after 0001_init.sql on boot (embed.go).
-- A workspace's marketing audience — distinct from `customers` (storefront login
-- accounts): these are phone-number contacts a seller broadcasts WhatsApp template
-- messages to. Opt-in is MANDATORY for marketing; campaigns send only to opted_in
-- (Meta quality-rating protection — see MARKETING_PLAN.md §8).
--
-- Every statement stays idempotent (create-if-not-exists), so re-running is a no-op.

create table if not exists marketing_contacts (
    id                uuid        primary key default gen_random_uuid(),
    workspace_id      uuid        not null references workspaces(id) on delete cascade,
    phone             text        not null,                       -- normalized digits (E.164 w/o '+'), set by the app
    name              text        not null default '',
    opt_in_status     text        not null default 'unknown',     -- opted_in | opted_out | unknown
    opt_in_source     text        not null default '',            -- import | storefront | whatsapp | manual
    tags              jsonb       not null default '[]'::jsonb,    -- string array (jsonb, matching products.images)
    attributes        jsonb       not null default '{}'::jsonb,    -- arbitrary CSV columns → template variables
    last_contacted_at timestamptz,
    created_at        timestamptz not null default now(),
    updated_at        timestamptz not null default now()
);

-- One row per phone per workspace (the app normalizes phone before upsert so
-- dedupe is reliable). Campaigns filter the audience by opt-in status.
create unique index if not exists marketing_contacts_ws_phone_uniq
    on marketing_contacts (workspace_id, phone);
create index if not exists marketing_contacts_ws_status_idx
    on marketing_contacts (workspace_id, opt_in_status);

drop trigger if exists marketing_contacts_set_updated_at on marketing_contacts;
create trigger marketing_contacts_set_updated_at before update on marketing_contacts
    for each row execute function set_updated_at();
