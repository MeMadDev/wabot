-- 0024_subscription_cancel.sql — cancel-at-period-end for monthly autopay plans.
--
-- When a customer cancels a monthly (autopay) subscription we cancel it on
-- Razorpay at the END of the current paid cycle (cancel_at_cycle_end), so they
-- keep the month they've already paid for. This flag marks that pending state:
-- the product stays entitled (active) until current_period_end, then the
-- subscription.cancelled/completed webhook flips it to canceled. One-time yearly
-- plans never set this — there's no autopay to cancel.
alter table workspace_products
  add column if not exists cancel_at_period_end boolean not null default false;
