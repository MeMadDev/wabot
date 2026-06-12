-- Migration 0015_customers.sql (additive, idempotent)
-- Per-STORE customer accounts (W-E). A buyer belongs to ONE workspace (store): the
-- same email on two different stores is two independent accounts. Isolation is
-- enforced by the schema (unique per workspace), not just the app.

CREATE TABLE IF NOT EXISTS customers (
    id            UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id  UUID        NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    email         TEXT        NOT NULL,
    password_hash TEXT        NOT NULL,           -- PBKDF2-HMAC-SHA256; never returned over the API
    name          TEXT        NOT NULL DEFAULT '',
    phone         TEXT        NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- Same email allowed on different stores; unique only WITHIN a store.
CREATE UNIQUE INDEX IF NOT EXISTS customers_workspace_email_uniq
    ON customers (workspace_id, lower(email));

CREATE TABLE IF NOT EXISTS customer_addresses (
    id            UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    customer_id   UUID        NOT NULL REFERENCES customers(id) ON DELETE CASCADE,
    workspace_id  UUID        NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, -- denormalised for scoping
    label         TEXT        NOT NULL DEFAULT '',
    address       TEXT        NOT NULL DEFAULT '',
    is_default    BOOLEAN     NOT NULL DEFAULT false,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS customer_addresses_customer_idx ON customer_addresses (customer_id);

-- Link orders to a customer (nullable — guest orders have none).
ALTER TABLE orders ADD COLUMN IF NOT EXISTS customer_id UUID REFERENCES customers(id) ON DELETE SET NULL;
CREATE INDEX IF NOT EXISTS orders_customer_idx ON orders (workspace_id, customer_id);
