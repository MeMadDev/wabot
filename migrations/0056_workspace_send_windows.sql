-- 0056 — workspace_send_windows (pet shop v1 slice 1b, PETSHOP_PLAN §2/§4). Additive + idempotent.
-- (0052 is reserved for slice 3 product_reorder, 0055 for slice 5 care_items.)
--
-- When a workspace's scheduled messages may go out: [open_minute, close_minute)
-- minutes after midnight, India time (IST, fixed offset — no tz column: the
-- product is India-only and the runtime image carries no tzdata), never on
-- closed_weekday (0 = Sunday … 6 = Saturday, Go time.Weekday; NULL = open daily).
-- No row = the default 10:00–20:00, open every day (scheduler.DefaultSendWindow).
-- Overnight windows are deliberately not allowed (open < close).
-- Read by the scheduler worker only; nothing else changes for workspaces without a row.

create table if not exists workspace_send_windows (
    workspace_id   uuid        primary key references workspaces(id) on delete cascade,
    open_minute    int         not null default 600  check (open_minute between 0 and 1439),
    close_minute   int         not null default 1200 check (close_minute between 1 and 1440),
    closed_weekday smallint    check (closed_weekday between 0 and 6),
    updated_at     timestamptz not null default now(),
    constraint workspace_send_windows_order check (open_minute < close_minute)
);

drop trigger if exists workspace_send_windows_set_updated_at on workspace_send_windows;
create trigger workspace_send_windows_set_updated_at before update on workspace_send_windows
    for each row execute function set_updated_at();
