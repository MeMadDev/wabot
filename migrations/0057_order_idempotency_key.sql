-- 0057 — orders.idempotency_key (pet shop v1 slice 2, counter bills). Additive + idempotent.
-- (0052 is reserved for slice 3 product_reorder, 0055 for slice 5 care_items.)
--
-- A counter bill (orders.source = 'counter') is created from a busy shop counter
-- on a flaky phone connection: a retried "Send bill" must return the SAME bill,
-- never charge/receipt the customer twice. The client sends one key per bill;
-- the partial unique index makes the insert idempotent per workspace.
--
-- NULL for every existing order and every non-counter order, which the partial
-- index deliberately does not constrain — no existing row or flow changes.
--
-- lock_timeout: orders is a LIVE table; never queue behind a long lock (and block
-- checkout behind us) — fail fast and retry on next boot. SET LOCAL ends with
-- this file's implicit transaction.

set local lock_timeout = '5s';

alter table orders add column if not exists idempotency_key text;

create unique index if not exists orders_idempotency_uq
    on orders (workspace_id, idempotency_key)
    where idempotency_key is not null;
