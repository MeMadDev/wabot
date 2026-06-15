-- Migration 0021_categories.sql (additive, idempotent)
-- The optional top organizing layer for products. Products keep their category
-- NAME (products.category); this table is the canonical, ORDERED list per
-- workspace so owners can create empty categories, reorder them (which controls
-- the storefront display order) and rename them (propagated to products).
CREATE TABLE IF NOT EXISTS categories (
    id           UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID        NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name         TEXT        NOT NULL,
    position     INT         NOT NULL DEFAULT 0,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS categories_ws_name_uniq ON categories (workspace_id, lower(name));
CREATE INDEX IF NOT EXISTS categories_ws_pos ON categories (workspace_id, position, name);
