-- 0038_platform_connections.sql (additive, idempotent)
-- WhatsApp pillar / platform-connections: a merchant connects an EXTERNAL
-- e-commerce platform (v1: WooCommerce; Shopify later) so its catalogue can be
-- imported into the SmartSeller shared products catalogue.
--
-- Two pieces:
--   1. platform_connections — per-workspace, per-platform connection + encrypted
--      credentials (AES-256-GCM {consumer_key, consumer_secret}, write-only over
--      the API — this migration owns the column, the backend owns the crypto).
--      PK is (workspace_id, platform) so a WooCommerce and a later Shopify
--      connection can coexist for one workspace. FK + on-delete mirror
--      delivery_accounts / payment_accounts (references workspaces(id) on delete cascade).
--   2. products.external_source / external_id — the source platform + that
--      platform's product id, so a re-import UPSERTs instead of duplicating.
--
-- Fully additive (create-table / add-column / create-index IF NOT EXISTS): safe
-- to re-run on the populated live DB. No existing row is rewritten — every
-- current product gets external_source = '' (empty = SmartSeller-native), which
-- the partial unique index deliberately does not constrain.

-- (1) per-workspace per-platform external-store connection.
create table if not exists platform_connections (
    workspace_id      uuid        not null references workspaces(id) on delete cascade,
    platform          text        not null,              -- e.g. 'woocommerce'
    site_url          text        not null default '',   -- the merchant's store URL
    credentials_enc   text        not null default '',   -- AES-256-GCM {consumer_key, consumer_secret}
    status            text        not null default 'disconnected',
    enabled           boolean     not null default true,  -- reserved for the slice-2 sync enable/disable toggle

    last_validated_at timestamptz,
    last_import_at    timestamptz,
    created_at        timestamptz not null default now(),
    updated_at        timestamptz not null default now(),
    primary key (workspace_id, platform)
);

-- (2) products: remember which external platform a row was imported from so a
-- re-import can upsert. Empty external_source = SmartSeller-native product.
alter table products add column if not exists external_source text not null default '';
alter table products add column if not exists external_id     text not null default '';

-- Idempotency key for re-import: one row per (workspace, source platform, source
-- product id). Partial so it never constrains native products (external_source = '').
create unique index if not exists products_external_uid_idx
    on products (workspace_id, external_source, external_id)
    where external_source <> '';
