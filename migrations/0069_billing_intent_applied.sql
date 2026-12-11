-- 0069: billing_intents.applied_at + outcome — a plan checkout is applied
-- exactly once, and only an applied one outranks an older checkout (dev
-- demo-data-mobile-qa, ticket a60d4a06). Additive and idempotent.
--
--   applied_at  set when the server applied, or deliberately discarded (a
--               paid duplicate, refund owed), the purchase of this Razorpay
--               order or subscription. A replayed verify or a retried webhook
--               of a stamped intent writes nothing.
--   outcome     'applied' | 'discarded', set with applied_at. Only an applied
--               checkout supersedes an older one
--               (internal/bot/billing_intent_store.go PlanSuperseded).
-- The partial index serves "is there a newer applied plan for this workspace".
--
-- The backfill stamps plan checkouts settled before these columns existed:
-- one a workspace_products row still links was applied; one whose only trace
-- is SmartSeller's cancel (an adjustment carrying the id) was a discarded
-- duplicate. Re-running it is a no-op (it only touches rows with applied_at
-- null).
--
-- lock_timeout: billing_intents is a live table; fail fast and retry on the
-- next boot. SET LOCAL ends with this file's implicit transaction.

set local lock_timeout = '5s';

alter table billing_intents add column if not exists applied_at timestamptz;
alter table billing_intents add column if not exists outcome text
    check (outcome in ('applied', 'discarded'));

create index if not exists billing_intents_ws_applied
    on billing_intents (workspace_id, created_at) where outcome = 'applied';

update billing_intents bi
   set applied_at = bi.created_at,
       outcome = case when exists (select 1 from workspace_products wp
                                    where wp.workspace_id = bi.workspace_id
                                      and bi.razorpay_id in (wp.razorpay_subscription_id, wp.razorpay_order_id))
                      then 'applied' else 'discarded' end
 where bi.applied_at is null and bi.kind = 'plan'
   and (exists (select 1 from workspace_products wp
                 where wp.workspace_id = bi.workspace_id
                   and bi.razorpay_id in (wp.razorpay_subscription_id, wp.razorpay_order_id))
        or exists (select 1 from billing_events ev
                    where ev.workspace_id = bi.workspace_id and ev.kind = 'adjustment'
                      and ev.razorpay_ref = bi.razorpay_id));
