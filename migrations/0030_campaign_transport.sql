-- 0030_campaign_transport.sql — Smart Send: record how each campaign message went out.
-- 'template' backfills all existing rows correctly (everything so far was a template send).
alter table marketing_campaign_sends
    add column if not exists transport text not null default 'template'; -- template | freeform
