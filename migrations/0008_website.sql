-- Phase G1: Website Builder.
--
-- One website per workspace (D6). The site is stored as data (a WebsiteConfig
-- JSONB) — never HTML — so rendering is pure server-side substitution (0 tokens
-- per page view). slug maps to <slug>.smartseller.in and is set on first publish.
--
-- Additive, idempotent. Run on Supabase via the SQL editor BEFORE deploying the
-- matching Go + frontend code.

CREATE TABLE IF NOT EXISTS website_config (
    id            UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id  UUID        NOT NULL UNIQUE REFERENCES workspaces(id) ON DELETE CASCADE,
    slug          TEXT        UNIQUE,                 -- <slug>.smartseller.in (null until first publish)
    template      TEXT        NOT NULL DEFAULT '',
    config        JSONB       NOT NULL DEFAULT '{}',  -- the WebsiteConfig
    published     BOOLEAN     NOT NULL DEFAULT false,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS website_workspace_idx ON website_config (workspace_id);
CREATE INDEX IF NOT EXISTS website_slug_idx      ON website_config (slug) WHERE slug IS NOT NULL;

-- Auto-update updated_at on every write (reuses the shared trigger function).
DROP TRIGGER IF EXISTS website_set_updated_at ON website_config;
CREATE TRIGGER website_set_updated_at
    BEFORE UPDATE ON website_config
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
