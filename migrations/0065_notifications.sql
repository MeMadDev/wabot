-- 0065 — owner notifications: push devices, per-owner settings, the in-app list
-- (dev mobile-app, slice S1; docs/plans/MOBILE_APP_PLAN.md §3.6). Additive +
-- idempotent: three NEW tables, no change to any existing table, no backfill.
--
-- push_subscriptions   one row per device (browser) an owner turned push on for.
--   endpoint is the push-service URL the browser hands us; it is UNIQUE across the
--   platform (one device = one row: re-subscribing upserts ON CONFLICT (endpoint)).
--   The host allowlist + SSRF guard live in internal/notify (code); the check here
--   only refuses a non-https URL. channel 'webpush' today; 'fcm' / 'apns' are
--   reserved for a later store app (they carry no p256dh / auth keys).
--   A device is "dead" once disabled_at is set (push service said 404/410, or
--   fail_count reached the code's limit); senders skip disabled rows.
--
-- notification_settings  one row per owner (user_id PK). ABSENT ROW = founder
--   defaults, applied in code; the column defaults below are the SAME defaults
--   (docs/kb/decisions/LOG.md 2026-12-11, plan §0 D2–D4): customer-waiting, hot
--   lead, new order, complaint and bot-stopped ON; every message OFF; lock-screen
--   preview = name + first line ('full'); quiet hours ON 22:00–08:00 Asia/Kolkata.
--   quiet_start / quiet_end are minutes from midnight IST (0–1439); start > end
--   means the window crosses midnight (the default). The "new order" switch is
--   column new_order (ORDER is a reserved word in SQL); its event key is 'order'.
--
-- notifications  the in-app list, the quiet-hours batch (rows held for the summary) and the audit of
--   what was pushed. One row per event per owner. pushed_at = when the push went
--   out (or was folded into a summary push); suppressed_reason = why it did not
--   go out on its own. url is an in-app path only ('/bots/…', '/billing'): the
--   service worker opens it, so an absolute or protocol-relative URL is refused.
--   bot_stopped is deduped to ONE row per workspace per IST day by a unique
--   index (insert … ON CONFLICT DO NOTHING). Rows older than 30 days are deleted
--   by the worker (personal data: customer name + their first line).
--
-- user_id is the Supabase auth subject (uuid, = workspaces.owner_id); no FK into
-- auth.users, as elsewhere. Workspace delete cascades all three tables; a bot
-- delete cascades its notifications. Personal data: notifications.title / body
-- hold the customer's name and first line; endpoint / p256dh / auth identify a
-- device. None of these is ever logged (plan §3.5).

set local lock_timeout = '5s';

create table if not exists push_subscriptions (
    id              uuid        primary key default gen_random_uuid(),
    workspace_id    uuid        not null references workspaces(id) on delete cascade,
    user_id         uuid        not null,
    channel         text        not null default 'webpush'
                    check (channel in ('webpush', 'fcm', 'apns')),
    endpoint        text        not null check (endpoint like 'https://%'),
    p256dh          text,
    auth            text,
    device_label    text        not null default '',
    created_at      timestamptz not null default now(),
    last_success_at timestamptz,
    fail_count      int         not null default 0 check (fail_count >= 0),
    disabled_at     timestamptz,
    constraint push_subscriptions_endpoint_key unique (endpoint),
    constraint push_subscriptions_webpush_keys
        check (channel <> 'webpush'
               or (coalesce(p256dh, '') <> '' and coalesce(auth, '') <> ''))
);
-- Workspace FK + the admin "devices for this workspace" view.
create index if not exists push_subscriptions_ws_idx
    on push_subscriptions (workspace_id);
-- The sender: an owner's live devices.
create index if not exists push_subscriptions_user_live_idx
    on push_subscriptions (user_id) where disabled_at is null;

create table if not exists notification_settings (
    user_id        uuid        primary key,
    workspace_id   uuid        not null references workspaces(id) on delete cascade,
    waiting        boolean     not null default true,
    hot_lead       boolean     not null default true,
    new_order      boolean     not null default true,
    complaint      boolean     not null default true,
    bot_stopped    boolean     not null default true,
    every_message  boolean     not null default false,
    preview        text        not null default 'full'
                   check (preview in ('full', 'name_only')),
    quiet_enabled  boolean     not null default true,
    quiet_start    smallint    not null default 1320 check (quiet_start between 0 and 1439), -- 22:00 IST
    quiet_end      smallint    not null default 480  check (quiet_end   between 0 and 1439), -- 08:00 IST
    updated_at     timestamptz not null default now()
);
-- Workspace FK (cascade looks rows up by workspace_id).
create index if not exists notification_settings_ws_idx
    on notification_settings (workspace_id);

create table if not exists notifications (
    id                uuid        primary key default gen_random_uuid(),
    workspace_id      uuid        not null references workspaces(id) on delete cascade,
    user_id           uuid        not null,
    -- waiting | hot_lead | order | complaint | bot_stopped | every_message are the
    -- owner-facing events (plan §3.3); summary = the end-of-quiet-hours digest,
    -- overflow = "N more customers are waiting", test = the owner's "send a test".
    event             text        not null
                      check (event in ('waiting', 'hot_lead', 'order', 'complaint', 'bot_stopped',
                                       'every_message', 'summary', 'overflow', 'test')),
    bot_id            text        references bots(id) on delete cascade,
    wa_id             text        check (wa_id <> ''),
    title             text        not null check (title <> '' and char_length(title) <= 200),
    body              text        not null default '' check (char_length(body) <= 1000),
    url               text        not null default ''
                      check (url = '' or (url like '/%' and url not like '//%')),
    created_at        timestamptz not null default now(),
    pushed_at         timestamptz,
    suppressed_reason text
                      check (suppressed_reason in ('quiet', 'throttled', 'disabled', 'no_device', 'failed')),
    read_at           timestamptz
);
-- The in-app list (newest first) for the signed-in owner.
create index if not exists notifications_user_created_idx
    on notifications (user_id, created_at desc);
-- The bell's unread count.
create index if not exists notifications_user_unread_idx
    on notifications (user_id, created_at desc) where read_at is null;
-- Workspace FK + the admin view of a workspace's notifications.
create index if not exists notifications_ws_created_idx
    on notifications (workspace_id, created_at desc);
-- Bots FK only (ON DELETE CASCADE looks rows up by bot_id). The per-chat
-- throttle lives in memory in internal/notify, not in this table.
create index if not exists notifications_bot_chat_idx
    on notifications (bot_id) where bot_id is not null;
-- The quiet-hours summary and the boot sweep (notify.PGStore.QuietPending):
-- quiet-held rows not folded into a summary yet.
create index if not exists notifications_unpushed_idx
    on notifications (created_at) where pushed_at is null and suppressed_reason = 'quiet';
-- 30-day retention delete.
create index if not exists notifications_created_idx
    on notifications (created_at);
-- bot_stopped: at most one per workspace per IST calendar day (race-safe dedupe).
create unique index if not exists notifications_bot_stopped_daily_uniq
    on notifications (workspace_id, ((created_at at time zone 'Asia/Kolkata')::date))
    where event = 'bot_stopped';
