-- Migration 0019_reviews.sql (additive, idempotent)
-- Tier 2 reviews & ratings: customers leave a 1–5 star rating + optional text on a
-- product. Scoped to a workspace and product (cascades on delete of either).
CREATE TABLE IF NOT EXISTS reviews (
    id           UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID        NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    product_id   BIGINT      NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    author       TEXT        NOT NULL DEFAULT '',
    rating       INT         NOT NULL CHECK (rating BETWEEN 1 AND 5),
    body         TEXT        NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS reviews_product_idx ON reviews (workspace_id, product_id, created_at DESC);
