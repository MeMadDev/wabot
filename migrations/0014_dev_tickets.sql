-- 0014_dev_tickets.sql — dev-flow / agent-ticketing schema (development DEV-001, ticket T1).
-- A "development" is one "build the X" effort; it holds an ordered set of dev_tickets that
-- move through stages (scope|build|review) and statuses; each ticket carries an append-only
-- comment trail (dev_ticket_comments) for the review/update history.
--
-- Platform-wide (NOT workspace-scoped) — this is the internal build/agent-flow board, the
-- same way admin_tasks (0007) is platform-wide. Status/stage are plain text with inline
-- comments (allowed values validated in Go at T2, not as DB CHECK constraints) to match the
-- admin_tasks convention.
--
-- Additive + idempotent (create-if-not-exists + create-index-if-not-exists): re-running on a
-- populated DB is a no-op. Does NOT touch admin_tasks or any existing table.

-- developments — one row per "build the X"
create table if not exists developments (
    id          uuid        primary key default gen_random_uuid(),
    slug        text        not null,                       -- CLI handle, e.g. 'instagram'
    title       text        not null,
    description text        not null default '',
    status      text        not null default 'active',      -- active|done|paused
    created_at  timestamptz not null default now(),
    updated_at  timestamptz not null default now()
);
create unique index if not exists developments_slug_uniq on developments (slug);

-- dev_tickets — the work items inside a development
create table if not exists dev_tickets (
    id             uuid        primary key default gen_random_uuid(),
    development_id uuid        not null references developments(id) on delete cascade,
    from_agent     text        not null default '',
    to_agent       text        not null default '',
    title          text        not null,
    detail         text        not null default '',
    status         text        not null default 'open',     -- open|in_progress|in_review|done|blocked
    stage          text        not null default 'build',    -- scope|build|review
    sort_order     int         not null default 0,
    depends_on     uuid        references dev_tickets(id) on delete set null, -- single dependency for v1
    created_at     timestamptz not null default now(),
    updated_at     timestamptz not null default now()
);
create index if not exists idx_dev_tickets_dev_stage_order on dev_tickets (development_id, stage, sort_order);
create index if not exists idx_dev_tickets_to_agent        on dev_tickets (to_agent);

-- dev_ticket_comments — append-only review/update trail per ticket
create table if not exists dev_ticket_comments (
    id         uuid        primary key default gen_random_uuid(),
    ticket_id  uuid        not null references dev_tickets(id) on delete cascade,
    from_agent text        not null default '',
    body       text        not null,
    created_at timestamptz not null default now()
);
create index if not exists idx_dev_ticket_comments_ticket on dev_ticket_comments (ticket_id);
