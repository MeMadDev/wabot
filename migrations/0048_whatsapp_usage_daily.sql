-- Per-day WhatsApp send counts (IST day), written in the same statement as the
-- monthly whatsapp_usage counter. Feeds the daily bars on the CRM Subscriptions
-- page; the monthly row stays the source of truth for the allowance. Days before
-- this migration have no rows (the page shows them as empty).
create table if not exists whatsapp_usage_daily (
    workspace_id uuid        not null references workspaces(id) on delete cascade,
    day          date        not null,          -- IST calendar day
    sent         integer     not null default 0,
    primary key (workspace_id, day)
);
