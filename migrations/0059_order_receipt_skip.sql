-- 0059 — orders.receipt_skip (pet shop slice 2 review). Additive + idempotent.
--
-- Why a counter bill's WhatsApp receipt was not queued (petshop.ReceiptSkip*:
-- pet_shop_not_live, receipt_cap, …), recorded when the bill is created so GET /bills/{id}
-- and a same-key replay report the same reason as the create. NULL = a receipt
-- was queued, or the row is not a counter bill. No other path reads it.

set local lock_timeout = '5s';

alter table orders add column if not exists receipt_skip text;
