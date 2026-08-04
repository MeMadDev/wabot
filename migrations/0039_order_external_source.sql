-- 0039_order_external_source.sql (additive, idempotent)
-- WhatsApp pillar / platform-connections slice 2: sync orders from an EXTERNAL
-- e-commerce platform (v1: WooCommerce) into SmartSeller's existing `orders`
-- table, mirroring how 0038 did it for products.
--
-- Three pieces:
--   1. orders.external_source / external_id / external_status — the source
--      platform, that platform's order id, and the raw platform status string
--      (kept verbatim for the status map / debugging). Empty external_source =
--      SmartSeller-native order.
--   2. orders_external_uid_idx — a partial unique index so a re-poll UPSERTs
--      instead of duplicating; mirrors products_external_uid_idx from 0038.
--   3. platform_connections.last_order_sync_at — the poll cursor, mirroring the
--      existing last_import_at column (which is the product-import cursor).
--
-- Fully additive (add-column / create-index IF NOT EXISTS): safe to re-run on
-- the populated live DB. No existing row is rewritten — every current order gets
-- external_source = '' (empty = native), which the partial unique index
-- deliberately does not constrain.

-- (1) orders: remember which external platform a row was synced from so a
-- re-poll can upsert, plus the raw platform status for the status map / debugging.
alter table orders add column if not exists external_source text not null default '';
alter table orders add column if not exists external_id     text not null default '';
alter table orders add column if not exists external_status text not null default '';

-- (2) Idempotency key for re-poll: one row per (workspace, source platform,
-- source order id). Partial so it never constrains native orders (external_source = '').
create unique index if not exists orders_external_uid_idx
    on orders (workspace_id, external_source, external_id)
    where external_source <> '';

-- (3) platform_connections: the order-sync poll cursor (mirrors last_import_at,
-- which is the product-import cursor).
alter table platform_connections add column if not exists last_order_sync_at timestamptz;
