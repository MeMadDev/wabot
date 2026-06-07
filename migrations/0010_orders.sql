-- Phase G1.5: orders & payments.
--
-- Structured web orders (and, later, unified whatsapp orders). Money is stored as
-- INTEGER minor units (paise) — never floats. The amount is computed server-side
-- from the catalogue; payments are server-confirmed; create + confirm are
-- idempotent (dedupe on the payment ref). Additive, idempotent.

CREATE TABLE IF NOT EXISTS orders (
    id               UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id     UUID        NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    source           TEXT        NOT NULL DEFAULT 'web',     -- web | whatsapp
    kind             TEXT        NOT NULL DEFAULT 'order',   -- order | booking
    customer_name    TEXT        NOT NULL DEFAULT '',
    customer_phone   TEXT        NOT NULL DEFAULT '',        -- the WhatsApp number to notify
    customer_addr    TEXT        NOT NULL DEFAULT '',
    note             TEXT        NOT NULL DEFAULT '',        -- booking date/time / extra details
    items            JSONB       NOT NULL DEFAULT '[]',      -- [{product_id,name,price,amount_each,qty,kind}]
    amount           BIGINT      NOT NULL DEFAULT 0,         -- minor units (paise)
    currency         TEXT        NOT NULL DEFAULT 'INR',
    status           TEXT        NOT NULL DEFAULT 'pending', -- pending|confirmed|packed|shipped|delivered|cancelled
    payment_status   TEXT        NOT NULL DEFAULT 'unpaid',  -- unpaid|paid|failed|refunded
    payment_provider TEXT        NOT NULL DEFAULT 'dummy',
    payment_ref      TEXT        NOT NULL DEFAULT '',        -- provider txn id (unique per provider)
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS orders_workspace_idx ON orders (workspace_id, created_at DESC);
CREATE UNIQUE INDEX IF NOT EXISTS orders_payment_ref_uniq ON orders (payment_provider, payment_ref)
    WHERE payment_ref <> '';

DROP TRIGGER IF EXISTS orders_set_updated_at ON orders;
CREATE TRIGGER orders_set_updated_at
    BEFORE UPDATE ON orders
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
