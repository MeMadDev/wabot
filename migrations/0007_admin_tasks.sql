-- 0007_admin_tasks.sql — admin-only task / sub-task board (ADMIN_TASKS_LOGGING_PLAN.md Part A).
-- Platform-wide (NOT workspace-scoped). One level of nesting via parent_id.
-- Idempotent: create-if-not-exists. Seeded from Go (SeedTasksIfEmpty) when empty.

create table if not exists admin_tasks (
    id          uuid        primary key default gen_random_uuid(),
    parent_id   uuid        references admin_tasks(id) on delete cascade,
    title       text        not null,
    detail      text        not null default '',
    category    text        not null default 'development', -- development|integration|uiux|partnership|marketing|infra
    status      text        not null default 'backlog',      -- backlog|todo|in_progress|blocked|done
    priority    text        not null default 'medium',        -- p0|p1|p2|medium|low
    source_doc  text        not null default '',               -- e.g. "INTEGRATIONS_PLAN — P2"
    sort_order  int         not null default 0,
    due_date    date,
    created_at  timestamptz not null default now(),
    updated_at  timestamptz not null default now()
);

create index if not exists idx_admin_tasks_parent   on admin_tasks(parent_id);
create index if not exists idx_admin_tasks_status    on admin_tasks(status);
create index if not exists idx_admin_tasks_category  on admin_tasks(category);
