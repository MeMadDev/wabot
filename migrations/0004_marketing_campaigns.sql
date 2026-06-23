-- 0004_marketing_campaigns.sql — Marketing pillar (M2): campaigns + per-recipient sends.
--
-- Additive, idempotent migration applied after 0001–0003 on boot (embed.go).
-- A campaign sends ONE approved template to a chosen audience; each recipient gets
-- a marketing_campaign_sends row tracked through the delivery lifecycle (the status
-- webhook updates it by wa_message_id, same as the messages table).
--
-- Every statement stays idempotent (create-if-not-exists).

create table if not exists marketing_campaigns (
    id              uuid        primary key default gen_random_uuid(),
    workspace_id    uuid        not null references workspaces(id) on delete cascade,
    name            text        not null default '',
    template_id     uuid        references marketing_templates(id) on delete set null,
    template_name   text        not null default '',           -- Meta name snapshot at send time
    language        text        not null default 'en',
    variables       jsonb       not null default '[]'::jsonb,   -- per-{{n}} binding: [{kind,value}]
    audience        jsonb       not null default '{}'::jsonb,   -- filter spec (MVP: all opted-in, optional tags)
    status          text        not null default 'draft',       -- draft | sending | done | failed
    total_count     int         not null default 0,
    sent_count      int         not null default 0,
    delivered_count int         not null default 0,
    read_count      int         not null default 0,
    failed_count    int         not null default 0,
    created_at      timestamptz not null default now(),
    updated_at      timestamptz not null default now()
);
create index if not exists marketing_campaigns_ws_idx on marketing_campaigns (workspace_id, created_at desc);
drop trigger if exists marketing_campaigns_set_updated_at on marketing_campaigns;
create trigger marketing_campaigns_set_updated_at before update on marketing_campaigns
    for each row execute function set_updated_at();

create table if not exists marketing_campaign_sends (
    id            uuid        primary key default gen_random_uuid(),
    campaign_id   uuid        not null references marketing_campaigns(id) on delete cascade,
    workspace_id  uuid        not null references workspaces(id) on delete cascade,
    contact_id    uuid,                                          -- nullable: the contact may be deleted later
    phone         text        not null,
    wa_message_id text,                                          -- wamid for delivery-status correlation
    status        text        not null default 'queued',         -- queued | sent | delivered | read | failed
    error_reason  text        not null default '',
    created_at    timestamptz not null default now(),
    updated_at    timestamptz not null default now()
);
create index if not exists marketing_campaign_sends_campaign_idx on marketing_campaign_sends (campaign_id);
-- The status webhook looks a send up by its wamid (mirrors messages_out_wamid).
create index if not exists marketing_campaign_sends_wamid_idx
    on marketing_campaign_sends (wa_message_id) where wa_message_id is not null;
drop trigger if exists marketing_campaign_sends_set_updated_at on marketing_campaign_sends;
create trigger marketing_campaign_sends_set_updated_at before update on marketing_campaign_sends
    for each row execute function set_updated_at();
