-- 0018_activation_events.sql — Website v4 (development website-v4, ticket S7):
-- the onboarding activation funnel (WEBSITE_V4_S7_ONBOARDING_SPEC.md). One row
-- per (workspace, milestone): signup → draft_generated → published → first_edit
-- → first_order. Events fire SERVER-SIDE at the real state transition, so the
-- funnel can't be spoofed by a client. Backend interface: internal/activation
-- (Store), implemented by bot.PostgresStore (internal/bot/activation_store.go).
--
-- Additive + idempotent (create-if-not-exists): a brand-new table touching no
-- existing row — safe to re-run on the populated live DB, safe on the live bot.
-- 0018 is the next free number after 0017_website_versions.sql.
--
-- DB-ARCHITECT NOTE: the S7 spec called for a "partial unique index
-- (workspace_id, event)". All five current milestones are once-only, so a FULL
-- unique index enforces "can't double-fire" exactly AND keeps the emit's
-- `on conflict (workspace_id, event) do nothing` inference simple (a partial
-- index would force the predicate into every ON CONFLICT clause). The `meta`
-- jsonb column is included per the locked shape (carries celebration-ack state:
-- {"acked": true}, and future per-event context). If a REPEATABLE meta-event is
-- introduced later, convert this to a partial unique index predicated on the
-- once-only event set and add the predicate to the ON CONFLICT clause.

create table if not exists activation_events (
    workspace_id uuid        not null references workspaces(id) on delete cascade,
    event        text        not null,      -- one of the five S7 milestones (Go-validated by internal/activation)
    created_at   timestamptz not null default now(),
    meta         jsonb       not null default '{}'::jsonb -- e.g. {"acked": true} for the celebration ack
);

-- Once-only per (workspace, milestone): the first write wins, later emits no-op.
-- This is the arbiter for the emit's ON CONFLICT (workspace_id, event) DO NOTHING.
create unique index if not exists activation_events_ws_event_uniq
    on activation_events (workspace_id, event);

-- Funnel roll-ups / cohort counts by milestone over time (admin analytics later).
create index if not exists activation_events_event_created_idx
    on activation_events (event, created_at);
