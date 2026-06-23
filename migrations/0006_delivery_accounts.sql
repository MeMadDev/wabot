-- 0006_delivery_accounts.sql (additive, idempotent)
-- Per-merchant delivery (logistics) connection: each workspace connects ITS OWN
-- aggregator account (Shiprocket / NimbusPost). Credentials are AES-256-GCM
-- encrypted JSON (write-only over the API). `pickup` carries the sender/pickup
-- details the provider needs to schedule a courier. Admin-only in the initial phase.
CREATE TABLE IF NOT EXISTS delivery_accounts (
    workspace_id    UUID        PRIMARY KEY REFERENCES workspaces(id) ON DELETE CASCADE,
    provider        TEXT        NOT NULL DEFAULT 'shiprocket',
    credentials_enc TEXT        NOT NULL DEFAULT '',
    pickup          JSONB       NOT NULL DEFAULT '{}',
    enabled         BOOLEAN     NOT NULL DEFAULT false,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Shipment fields populated when a seller approves & ships an order (B-2).
ALTER TABLE orders ADD COLUMN IF NOT EXISTS delivery_provider TEXT NOT NULL DEFAULT '';
ALTER TABLE orders ADD COLUMN IF NOT EXISTS shipment_id       TEXT NOT NULL DEFAULT '';
ALTER TABLE orders ADD COLUMN IF NOT EXISTS awb               TEXT NOT NULL DEFAULT '';
ALTER TABLE orders ADD COLUMN IF NOT EXISTS tracking_url      TEXT NOT NULL DEFAULT '';
