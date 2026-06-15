-- Migration 0022_payment_accounts.sql (additive, idempotent)
-- Per-merchant payment gateway connection: each workspace connects ITS OWN
-- Razorpay account so customers pay the shop directly. Secrets are AES-256-GCM
-- encrypted at rest (ENCRYPTION_KEY) and write-only over the API.
CREATE TABLE IF NOT EXISTS payment_accounts (
    workspace_id       UUID        PRIMARY KEY REFERENCES workspaces(id) ON DELETE CASCADE,
    provider           TEXT        NOT NULL DEFAULT 'razorpay',
    key_id             TEXT        NOT NULL DEFAULT '',
    key_secret_enc     TEXT        NOT NULL DEFAULT '',
    webhook_secret_enc TEXT        NOT NULL DEFAULT '',
    enabled            BOOLEAN     NOT NULL DEFAULT false,
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);
