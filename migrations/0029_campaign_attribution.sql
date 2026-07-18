-- 0029_campaign_attribution.sql — campaign attribution + analytics (last-touch, 72h).
--
-- Inbound WhatsApp messages (and the enquiry/order events they produce) are stamped
-- with the campaign that last reached the sender within the 72h attribution window,
-- so a campaign can report replied/leads counts. on delete SET NULL deliberately —
-- conversation history must survive campaign deletion.
--
-- Additive + idempotent; applied on boot via embed.go after 0001–0028.

alter table messages add column if not exists campaign_id uuid references marketing_campaigns(id) on delete set null;
alter table events   add column if not exists campaign_id uuid references marketing_campaigns(id) on delete set null;
create index if not exists messages_campaign_idx on messages (campaign_id) where campaign_id is not null;
create index if not exists events_campaign_idx   on events   (campaign_id) where campaign_id is not null;
-- The attribution lookup: last send that reached (workspace, phone), newest first.
create index if not exists marketing_campaign_sends_attrib_idx
    on marketing_campaign_sends (workspace_id, phone, created_at desc)
    where status in ('sent','delivered','read');
