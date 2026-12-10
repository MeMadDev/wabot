-- 0061 — orders.paid_at + orders.paid_via (pet shop: settle a due counter bill). Additive + idempotent.
--
-- A counter bill recorded on credit (payment_provider = 'due', payment_status = 'unpaid')
-- is paid later at the counter: POST /api/pet/bills/{id}/payment records when and how.
-- payment_provider stays 'due' so the bill keeps that it was a credit sale.
--
-- Set only by that settle path. NULL on every other row: a cash/upi counter bill was
-- paid at creation (reads fall back to created_at and payment_provider), so no backfill.
--
-- lock_timeout: orders is a LIVE table; fail fast and retry on next boot. SET LOCAL
-- ends with this file's implicit transaction.

set local lock_timeout = '5s';

alter table orders add column if not exists paid_at  timestamptz;
alter table orders add column if not exists paid_via text;

-- The check is added NOT VALID (no table scan under the add's lock), then validated
-- (a scan that still lets reads and writes through). Re-running skips the add and
-- validating an already-valid check is a no-op.
do $$
begin
    if not exists (select 1 from pg_constraint
                    where conname = 'orders_paid_via_check' and conrelid = 'orders'::regclass) then
        alter table orders add constraint orders_paid_via_check
            check (paid_via is null or paid_via in ('cash', 'upi')) not valid;
    end if;
end $$;
alter table orders validate constraint orders_paid_via_check;
