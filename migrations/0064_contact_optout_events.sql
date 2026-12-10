-- 0064 — contact_optout_events: append-only audit of WhatsApp opt-out changes
-- (dev mode-separation, slice S2b; security review M2). Additive + idempotent.
--
-- contact_opt_outs (0062) holds the CURRENT per-mode opt-out state; a staff
-- re-subscribe (ResubscribeInMode, internal/bot/mode_optout.go) deletes a row or
-- splits a legacy all-mode opt-out, which erases the evidence. WhatsApp policy
-- expects proof of re-consent, so every change is also written here, once, and
-- never edited: who, when, why, in which mode, through which number.
--
-- action:
--   stop              the customer typed STOP to a mode's number
--   start             the customer asked to be messaged again (no handler yet)
--   staff_resubscribe staff turned messages back on for one mode (actor required)
--   legacy_split      a legacy all-mode opt-out was narrowed to per-mode rows
-- actor_user_id: the signed-in staff user (auth subject id); NULL for a
-- customer's own action. reason: what staff typed (nullable).
--
-- Append-only, DB-enforced: a direct UPDATE or DELETE is refused. Foreign-key
-- actions (workspace delete → cascade, bot delete → set null) run as triggers at
-- depth > 1 and are allowed, so deleting a workspace or a bot still works.
--
-- Ordering: 0063 (mode-separation contract) is reserved and may be written after
-- this file. On an existing DB it applies after 0064, on a fresh one before; this
-- file depends only on 0062 (verticals), and 0063 must not depend on it.

set local lock_timeout = '5s';

create table if not exists contact_optout_events (
    id            bigint      generated always as identity primary key,
    workspace_id  uuid        not null references workspaces(id) on delete cascade,
    vertical      text        not null references verticals (key),
    phone         text        not null check (phone <> ''),     -- marketing.NormalizePhone form
    action        text        not null
                  check (action in ('stop', 'start', 'staff_resubscribe', 'legacy_split')),
    source        text        not null check (source <> ''),
    actor_user_id text        check (actor_user_id <> ''),
    reason        text,
    bot_id        text        references bots(id) on delete set null,
    created_at    timestamptz not null default now(),
    constraint contact_optout_events_staff_actor
        check (action <> 'staff_resubscribe' or actor_user_id is not null)
);

-- A customer's history in a workspace, newest first; also covers the workspace FK.
create index if not exists contact_optout_events_ws_phone_idx
    on contact_optout_events (workspace_id, phone, created_at desc);
-- bots FK (ON DELETE SET NULL looks rows up by bot_id).
create index if not exists contact_optout_events_bot_idx
    on contact_optout_events (bot_id) where bot_id is not null;

create or replace function contact_optout_events_append_only() returns trigger
language plpgsql as $$
begin
    if pg_trigger_depth() = 1 then
        raise exception 'contact_optout_events is append-only (% refused)', tg_op
            using errcode = 'insufficient_privilege';
    end if;
    if tg_op = 'DELETE' then
        return old;
    end if;
    return new;
end $$;
drop trigger if exists contact_optout_events_append_only on contact_optout_events;
create trigger contact_optout_events_append_only before update or delete on contact_optout_events
    for each row execute function contact_optout_events_append_only();
