-- 0068: partial indexes for the admin activity queries on messages.
-- Additive and idempotent. Each index covers only the rows its query reads:
--   * last inbound message per workspace (admin_access.go loadWorkspaceActivity,
--     a per-bot max): (bot_id, created_at) where direction = 'in'
--   * recent send failures (admin_attention.go recentSendFailures, a created_at
--     range with no bot filter): (created_at) where status = 'failed'
--
-- lock_timeout: messages is a LIVE table; fail fast and retry on the next boot.
-- SET LOCAL ends with this file's implicit transaction.

set local lock_timeout = '5s';

create index if not exists messages_bot_inbound_time
    on messages (bot_id, created_at) where direction = 'in';
create index if not exists messages_failed_time
    on messages (created_at) where status = 'failed';
