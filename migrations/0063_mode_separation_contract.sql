-- 0063 — mode separation, CONTRACT step (dev mode-separation; spec
-- docs/plans/MODE_SEPARATION_SCHEMA.md §6). Additive-safe + idempotent: every
-- statement is a no-op on a re-run.
--
-- Ships after the S2a/S2b code (every write names its mode; categories.go targets
-- the per-mode unique; counter_bill_store.go stamps pet_shop itself), so the old
-- instance still serving during the Render deploy window needs none of what this
-- file drops.
--
-- On an existing DB this applies AFTER 0064 (0064 was written first); on a fresh
-- DB before it. It depends only on 0062 and does not touch 0064's table.
--
-- NOT in this file: §6 step 2 (bots_one_per_mode_uq; founder decision pending)
-- and §6 step 6: dropping the `vertical`
-- column defaults. Production inserts still omit the column
-- (external_orders.go → orders, scheduler_store.go → scheduled_messages) and so do
-- many DB-gated tests; dropping the default would break them. It needs its own
-- migration once every insert names the column.
--
-- The file runs as one implicit transaction (Migrate sends it as one Exec): any
-- failure rolls ALL of it back and the next boot retries.

set local lock_timeout = '5s';

-- 1. Membership catch-up (§4 "Deploy gap") ------------------------------------------
-- Profiles created by old code between 0062 and S2a/S2b have no
-- customer_profile_verticals row. Re-run the §4 rule for exactly those (a profile
-- that has ANY row is never touched, so owners' later changes are never re-stamped).
-- Evidence now reads the stamped mode where 0062 had to infer it: orders.vertical,
-- inbound messages by the bot's vertical. No evidence at all → '' (Products), the
-- same as profileInModeSQL already shows such a person.
with gap as (
    select cp.workspace_id, cp.id, cp.first_seen_at, cp.last_activity_at,
           (exists (select 1 from orders o
                     where o.customer_profile_id = cp.id and o.vertical = 'pet_shop')
         or exists (select 1 from subjects s
                     where s.workspace_id = cp.workspace_id and s.customer_profile_id = cp.id)
         or exists (select 1 from scheduled_messages sm
                     where sm.workspace_id = cp.workspace_id and sm.customer_profile_id = cp.id
                       and sm.vertical = 'pet_shop')
         or exists (select 1 from messages m join bots b on b.id = m.bot_id
                     where m.customer_profile_id = cp.id and m.direction = 'in'
                       and b.vertical = 'pet_shop')
           ) as pet,
           (cp.storefront_customer_id is not null
         or exists (select 1 from orders o
                     where o.customer_profile_id = cp.id and o.vertical = '')
         or exists (select 1 from messages m join bots b on b.id = m.bot_id
                     where m.customer_profile_id = cp.id and m.direction = 'in'
                       and b.vertical = '')
         or exists (select 1 from messages m join bots b on b.id = m.bot_id
                     where b.workspace_id = cp.workspace_id and b.vertical = ''
                       and m.wa_id = cp.phone_normalized and m.direction = 'in')
         or exists (select 1 from marketing_contacts mc
                     where mc.workspace_id = cp.workspace_id
                       and (mc.customer_profile_id = cp.id or mc.phone = cp.phone_normalized)
                       and mc.opt_in_source <> 'whatsapp')
           ) as general
      from customer_profiles cp
     where not exists (select 1 from customer_profile_verticals x
                        where x.customer_profile_id = cp.id)
)
insert into customer_profile_verticals
       (workspace_id, customer_profile_id, vertical, first_seen_at, last_activity_at)
select workspace_id, id, 'pet_shop', first_seen_at, last_activity_at from gap where pet
union all
select workspace_id, id, '', first_seen_at, last_activity_at from gap where general or not pet
on conflict do nothing;

-- Pet-pack receipt templates are Pets by nature; rows saved before 0062 were
-- backfilled to ''. templateModeSQL (marketing_store.go) already reads them as
-- pet_shop by source; this makes the stored value agree. Idempotent.
update marketing_templates
   set vertical = 'pet_shop'
 where source = 'pet_pack' and vertical <> 'pet_shop';

-- 2. (§6 step 2, one bot per mode) is NOT in this file: not a founder rule yet,
-- and a unique index there would add a boot-blocking failure mode. Deferred.

-- 3. Same category name allowed once per mode ---------------------------------------
-- categories.go targets categories_ws_vertical_name_uniq (0062) since S2a; the
-- workspace-wide unique from 0001 now only blocks the same name in two modes.
drop index if exists categories_ws_name_uniq;

-- 4. Indexes superseded by 0062's (workspace_id, vertical, ...) ones ---------------
-- Each replacement leads with workspace_id, so the workspace FK cascade and any
-- workspace-only filter still have an index. orders_workspace_idx stays (admin and
-- customer reads across modes).
drop index if exists bots_workspace_idx;       -- → bots_ws_vertical_idx
drop index if exists products_workspace_idx;   -- → products_ws_vertical_pos_idx
drop index if exists categories_ws_pos;        -- → categories_ws_vertical_pos_idx

-- 5. Counter bills: the code stamps pet_shop itself --------------------------------
-- counter_bill_store.go inserts vertical = pet_shop; the only route to it is the
-- Pets-gated /api/pet/* (requirePetShop). Products-mode counter bills stay
-- unsupported by the product, so nothing else needs this trigger.
drop trigger if exists orders_counter_vertical on orders;
drop function if exists orders_counter_vertical();
