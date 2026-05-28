-- Phase 1 schema (Supabase Postgres). Mirrors bot.BotConfig so the Postgres
-- store can replace the file store with no handler changes.
--
-- Templates are stored as JSONB (a list, exactly like templates.yaml) to keep
-- the store simple and the round-trip lossless. phone_number_id is UNIQUE at
-- the DB level — this is the routing key the shared webhook uses to pick a bot.

create table if not exists bots (
    id              text primary key,                 -- folder-style slug
    name            text        not null,
    phone_number_id text        not null unique,       -- webhook routing key
    model           text        not null default '',
    disabled        boolean     not null default false,
    system_prompt   text        not null default '',
    templates       jsonb       not null default '[]'::jsonb,
    tenant_id       uuid,                               -- Phase 2 multi-tenancy (nullable for now)
    created_at      timestamptz not null default now(),
    updated_at      timestamptz not null default now()
);

-- keep updated_at fresh on writes
create or replace function set_updated_at() returns trigger as $$
begin
    new.updated_at = now();
    return new;
end;
$$ language plpgsql;

drop trigger if exists bots_set_updated_at on bots;
create trigger bots_set_updated_at
    before update on bots
    for each row execute function set_updated_at();
