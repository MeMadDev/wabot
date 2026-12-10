-- 0062 — mode separation, EXPAND step (dev mode-separation; spec
-- docs/plans/MODE_SEPARATION_SCHEMA.md). Additive + idempotent.
--
-- A workspace runs one active mode at a time (workspaces.vertical: '' = Products
-- mode, 'pet_shop' = Pets, clinic later) and keeps SEPARATE data per mode. Mode-owned
-- root rows record their mode in `vertical` (same name, type and values as
-- workspaces.vertical). Children follow their parent (messages/events/... via bot_id).
--
-- Allowed values move from 0050's CHECK to a lookup table `verticals`: adding a
-- vertical = one insert, not a drop/re-add of a CHECK on every column. A typo
-- ('petshop') is still refused at write time by the FK. Go mirror: bot.IsKnownVertical.
--
-- Backfill (founder ruling 2026-12-10, MODE_SEPARATION_PLAN §14): every existing row
-- is Products mode ('') — the column default does that with no row rewrite — EXCEPT
-- what is pet by nature: counter bills (orders.source = 'counter') and
-- scheduled_messages (only pet reminders exist) → 'pet_shop'. Profile membership:
-- pet evidence (counter bill / pet subject / scheduled message) → 'pet_shop'; any
-- other activity, or no pet evidence at all → ''; a profile may get both.
-- Every backfill runs ONLY in the block that creates its column/table, so a re-run
-- (an edited file re-runs on the next boot) never re-stamps rows owners have since
-- moved between modes.
--
-- Deploy window: old and new instances overlap on Render. Old code inserts without
-- `vertical` → the default applies ('' everywhere; 'pet_shop' on scheduled_messages,
-- whose only producer is pets; an old-code counter bill is stamped 'pet_shop' by
-- the orders_counter_vertical trigger). Every old ON CONFLICT target is kept: the old
-- categories unique stays until the contract step (0063).
--
-- WhatsApp STOP becomes per mode (founder, MODE_SEPARATION_PLAN §14.2) via the new contact_opt_outs table
-- (section 5). marketing_contacts is NOT altered: its opted_out flag and the
-- contact_consents 'whatsapp' revoke keep meaning "opted out of EVERY mode".
--
-- lock_timeout: this touches live tables; fail fast and retry on the next boot
-- instead of queueing live traffic behind us. SET LOCAL: the file runs as one
-- implicit transaction (Migrate sends it as one Exec), so nothing is half-applied
-- and the setting never leaks onto a pooled connection.

set local lock_timeout = '5s';

-- 1. The allowed set ------------------------------------------------------------
create table if not exists verticals (
    key        text        primary key,
    label      text        not null default '',
    created_at timestamptz not null default now()
);
insert into verticals (key, label) values
    ('',         'Products'),
    ('pet_shop', 'Pets')
on conflict (key) do nothing;

do $$
begin
    if not exists (select 1 from pg_constraint
                    where conname = 'workspaces_vertical_fk'
                      and conrelid = 'workspaces'::regclass) then
        alter table workspaces add constraint workspaces_vertical_fk
            foreign key (vertical) references verticals (key);
    end if;
end $$;
alter table workspaces drop constraint if exists workspaces_vertical_check;

-- 2. Per-mode root tables get `vertical` (one-shot, with the column) ---------------
do $$
declare
    t text;
begin
    foreach t in array array[
        'bots', 'products', 'categories', 'orders',
        'marketing_campaigns', 'marketing_templates',
        'scheduled_messages', 'import_jobs',
        'business_briefs', 'recommendations'
    ] loop
        if not exists (select 1 from pg_attribute
                        where attrelid = to_regclass(t)
                          and attname = 'vertical' and not attisdropped) then
            execute format(
                'alter table %I add column vertical text not null default %L '
                'constraint %I references verticals (key)',
                t,
                case when t = 'scheduled_messages' then 'pet_shop' else '' end,
                t || '_vertical_fk');
            -- Pet by nature: a counter bill. Everything else keeps the default ''.
            if t = 'orders' then
                update orders set vertical = 'pet_shop' where source = 'counter';
            end if;
        end if;
    end loop;
end $$;

-- Until the code stamps orders.vertical itself (S2a), old code keeps inserting
-- counter bills without it, and that can last days (this file ships before S2a).
-- A counter bill is pet by nature, so stamp it here instead of filing it under
-- Products. Only touches a row that arrives as '' with source 'counter'; dropped by
-- the contract step (0063) once every insert names the column.
create or replace function orders_counter_vertical() returns trigger
language plpgsql as $$
begin
    if new.source = 'counter' and new.vertical = '' then
        new.vertical := 'pet_shop';
    end if;
    return new;
end $$;
drop trigger if exists orders_counter_vertical on orders;
create trigger orders_counter_vertical before insert on orders
    for each row execute function orders_counter_vertical();

-- 3. Mode membership on the customer spine (one person per workspace, ADR 0001) ----
do $$
begin
    if to_regclass('customer_profile_verticals') is null then
        create table customer_profile_verticals (
            workspace_id        uuid        not null references workspaces(id) on delete cascade,
            customer_profile_id uuid        not null,
            vertical            text        not null references verticals (key),
            first_seen_at       timestamptz not null default now(),
            last_activity_at    timestamptz,
            primary key (customer_profile_id, vertical),
            constraint customer_profile_verticals_profile_fk
                foreign key (workspace_id, customer_profile_id)
                references customer_profiles (workspace_id, id) on delete cascade
        );

        with ev as (
            select cp.workspace_id, cp.id, cp.first_seen_at, cp.last_activity_at,
                   (exists (select 1 from orders o
                             where o.customer_profile_id = cp.id and o.source = 'counter')
                 or exists (select 1 from subjects s
                             where s.workspace_id = cp.workspace_id and s.customer_profile_id = cp.id)
                 or exists (select 1 from scheduled_messages sm
                             where sm.workspace_id = cp.workspace_id and sm.customer_profile_id = cp.id)
                   ) as pet,
                   (cp.storefront_customer_id is not null
                 or exists (select 1 from orders o
                             where o.customer_profile_id = cp.id and o.source <> 'counter')
                 -- the customer wrote to a Products-mode bot (inbound only: a
                 -- receipt WE sent is not the customer's activity)
                 or exists (select 1 from messages m join bots b on b.id = m.bot_id
                             where m.customer_profile_id = cp.id and m.direction = 'in'
                               and b.vertical = '')
                 or exists (select 1 from messages m join bots b on b.id = m.bot_id
                             where b.workspace_id = cp.workspace_id and b.vertical = ''
                               and m.wa_id = cp.phone_normalized and m.direction = 'in')
                 -- imported / hand-added / storefront contacts (a STOP-created
                 -- row is 'whatsapp' and already implies an inbound message)
                 or exists (select 1 from marketing_contacts mc
                             where mc.workspace_id = cp.workspace_id
                               and (mc.customer_profile_id = cp.id or mc.phone = cp.phone_normalized)
                               and mc.opt_in_source <> 'whatsapp')
                   ) as general
              from customer_profiles cp
        )
        insert into customer_profile_verticals
               (workspace_id, customer_profile_id, vertical, first_seen_at, last_activity_at)
        select workspace_id, id, 'pet_shop', first_seen_at, last_activity_at from ev where pet
        union all
        -- '' for any non-pet activity, and for a profile with no pet evidence at
        -- all, so no existing person is left in no mode
        select workspace_id, id, '', first_seen_at, last_activity_at from ev where general or not pet
        on conflict do nothing;
    end if;
end $$;
create index if not exists customer_profile_verticals_list_idx
    on customer_profile_verticals (workspace_id, vertical, last_activity_at desc nulls last);

-- 4. Indexes for the mode-filtered hot paths --------------------------------------
create index if not exists bots_ws_vertical_idx
    on bots (workspace_id, vertical);
create index if not exists products_ws_vertical_pos_idx
    on products (workspace_id, vertical, position, id);
create index if not exists categories_ws_vertical_pos_idx
    on categories (workspace_id, vertical, position, name);
-- Same category name allowed once PER MODE. The old (workspace_id, lower(name))
-- unique STAYS until categories.go targets this one (contract step, 0063), so old
-- ON CONFLICT (workspace_id, lower(name)) keeps working in the deploy window.
create unique index if not exists categories_ws_vertical_name_uniq
    on categories (workspace_id, vertical, lower(name));
create index if not exists orders_ws_vertical_created_idx
    on orders (workspace_id, vertical, created_at desc);
create index if not exists orders_ws_vertical_status_idx
    on orders (workspace_id, vertical, status);
create index if not exists marketing_campaigns_ws_vertical_idx
    on marketing_campaigns (workspace_id, vertical, created_at desc);
create index if not exists marketing_templates_ws_vertical_idx
    on marketing_templates (workspace_id, vertical, meta_status);
create index if not exists scheduled_messages_ws_vertical_idx
    on scheduled_messages (workspace_id, vertical, due_at desc);
create index if not exists import_jobs_ws_vertical_idx
    on import_jobs (workspace_id, vertical, created_at desc);
create index if not exists business_briefs_ws_vertical_idx
    on business_briefs (workspace_id, vertical, generated_at desc);
create index if not exists recommendations_ws_vertical_idx
    on recommendations (workspace_id, vertical, status, created_at desc);

-- 5. Per-mode WhatsApp opt-out (STOP on one number stops only that mode) ----------
-- One row = this phone said STOP to this workspace's number in this mode. The row's
-- presence is the opt-out; there is no staff write or delete path (a customer's own
-- STOP is never undone by staff). Keyed by normalized phone, like marketing_contacts
-- and the existing opt-out checks, so a STOP is recorded even before a profile exists.
--
-- NOT backfilled, on purpose: an existing marketing_contacts.opt_in_status =
-- 'opted_out' (and a contact_consents category 'whatsapp' revoke) keeps meaning
-- "opted out of EVERY mode", today's and any added later (clinic). That is the safe
-- side, needs no copy, and covers old code's STOP writes during the deploy window.
-- The send-time check becomes: legacy workspace flag OR a row for (ws, mode, phone).
create table if not exists contact_opt_outs (
    workspace_id uuid        not null references workspaces(id) on delete cascade,
    vertical     text        not null references verticals (key),
    phone        text        not null check (phone <> ''),
    source       text        not null default 'stop_keyword' check (source <> ''),
    bot_id       text        references bots(id) on delete set null,  -- the number that got the STOP
    created_at   timestamptz not null default now(),
    primary key (workspace_id, vertical, phone)
);
create index if not exists contact_opt_outs_bot_idx
    on contact_opt_outs (bot_id) where bot_id is not null;
