-- 0006_marketing_automations.sql — Marketing pillar (M3): order-event automations.
--
-- Additive, idempotent. An automation fires an approved UTILITY template when an
-- order reaches a status (confirmed / shipped / delivered). DEFAULT OFF — a row is
-- created disabled and only sends once the merchant enables it in settings and
-- picks an approved template. One row per (workspace, event).

create table if not exists marketing_automations (
    workspace_id uuid        not null references workspaces(id) on delete cascade,
    event        text        not null,                  -- order_confirmed | order_shipped | order_delivered
    enabled      boolean     not null default false,    -- OFF until the merchant turns it on
    template_id  uuid        references marketing_templates(id) on delete set null,
    variables    jsonb       not null default '[]'::jsonb, -- per-{{n}} binding: [{kind,value}] over order fields
    created_at   timestamptz not null default now(),
    updated_at   timestamptz not null default now(),
    primary key (workspace_id, event)
);

drop trigger if exists marketing_automations_set_updated_at on marketing_automations;
create trigger marketing_automations_set_updated_at before update on marketing_automations
    for each row execute function set_updated_at();
