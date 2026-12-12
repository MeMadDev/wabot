-- 0070: marketing_campaigns.skipped_count — recipients a campaign refused
-- before calling Meta (a blank with no value, an unsafe link value; send status
-- 'skipped'), kept beside the other counters so the campaign list reads a
-- column instead of a per-campaign subquery (ticket d2507ad1). Additive and
-- idempotent.
--
-- The send path recomputes it (internal/bot/marketing_campaign_sends_store.go
-- recomputeCampaignCounters): distinct phones with a skipped row and no other
-- row in the campaign. The same change makes failed_count distinct phones with
-- a failed row and no sent, delivered or read row (a phone Meta refused twice,
-- or refused and then reached on Resume, no longer counts twice). The backfills
-- apply both rules to every campaign with skipped or failed rows, so an old
-- campaign's numbers do not shift on its next send; re-running them writes the
-- same values.
--
-- lock_timeout: marketing_campaigns is a live table; fail fast and retry on
-- the next boot. SET LOCAL ends with this file's implicit transaction.

set local lock_timeout = '5s';

alter table marketing_campaigns add column if not exists skipped_count int not null default 0;

update marketing_campaigns c set skipped_count = (
    select count(distinct sk.phone) from marketing_campaign_sends sk
     where sk.campaign_id = c.id and sk.status = 'skipped'
       and not exists (select 1 from marketing_campaign_sends sko
                        where sko.campaign_id = sk.campaign_id and sko.phone = sk.phone and sko.status <> 'skipped'))
 where exists (select 1 from marketing_campaign_sends s where s.campaign_id = c.id and s.status = 'skipped');

update marketing_campaigns c set failed_count = (
    select count(distinct f.phone) from marketing_campaign_sends f
     where f.campaign_id = c.id and f.status = 'failed'
       and not exists (select 1 from marketing_campaign_sends r
                        where r.campaign_id = f.campaign_id and r.phone = f.phone
                          and r.status in ('sent', 'delivered', 'read')))
 where exists (select 1 from marketing_campaign_sends s where s.campaign_id = c.id and s.status = 'failed');
