-- 0003_marketing_templates.sql — Marketing pillar (M1): WhatsApp message templates.
--
-- Additive, idempotent migration applied after 0001/0002 on boot (embed.go).
-- A WhatsApp marketing message must be a Meta-APPROVED template (HSM) to reach a
-- contact outside the 24h session window. This table holds the seller's templates
-- and tracks their Meta approval status. Distinct from `bots.templates` (the bot's
-- internal AI reply-substitution templates — unrelated concept).
--
-- Every statement stays idempotent (create-if-not-exists / add-if-not-exists).

-- WhatsApp Business Account id — needed to manage/submit templates via the Graph
-- API (distinct from phone_number_id, which routes messages). Null until connected.
alter table bots add column if not exists waba_id text;

create table if not exists marketing_templates (
    id                uuid        primary key default gen_random_uuid(),
    workspace_id      uuid        not null references workspaces(id) on delete cascade,
    name              text        not null,                       -- Meta name: [a-z0-9_], lowercased by the app
    category          text        not null default 'marketing',   -- marketing | utility | authentication
    language          text        not null default 'en',
    header            text        not null default '',            -- optional header text
    body              text        not null default '',            -- body with {{1}},{{2}} placeholders
    footer            text        not null default '',            -- optional footer text
    buttons           jsonb       not null default '[]'::jsonb,    -- [{type,text,url?}] quick-reply / URL buttons
    variable_samples  jsonb       not null default '[]'::jsonb,    -- example values for {{1}}.. (Meta requires samples)
    meta_template_name text       not null default '',            -- the name registered with Meta
    meta_status       text        not null default 'draft',       -- draft | pending | approved | rejected
    meta_reject_reason text       not null default '',
    created_at        timestamptz not null default now(),
    updated_at        timestamptz not null default now()
);

-- One template name per workspace (Meta also requires unique names per WABA).
create unique index if not exists marketing_templates_ws_name_uniq
    on marketing_templates (workspace_id, name);
create index if not exists marketing_templates_ws_status_idx
    on marketing_templates (workspace_id, meta_status);

drop trigger if exists marketing_templates_set_updated_at on marketing_templates;
create trigger marketing_templates_set_updated_at before update on marketing_templates
    for each row execute function set_updated_at();
