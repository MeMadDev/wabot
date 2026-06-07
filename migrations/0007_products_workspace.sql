-- Phase F.5: shared product catalogue.
--
-- Products were bot-owned (products.bot_id). The catalogue must now power every
-- channel (WhatsApp + Website + Instagram), so it is re-parented to the
-- WORKSPACE: one catalogue, every channel ("add once, sell everywhere").
--
-- Additive, idempotent, LIVE-BOT-SAFE: the running `indian-blocks-print` bot must
-- still list its catalogue after this runs. We add workspace_id, backfill it from
-- each product's bot's workspace, and relax bot_id to nullable (workspace-owned
-- products created from now on have no single owning bot). bot_id is kept for the
-- transition; the processor switches to reading products by workspace_id.
--
-- Idempotent. Run on Supabase via the SQL editor BEFORE deploying the matching
-- Go + frontend code. After running, execute the backfill, verify 0 orphans,
-- then enforce NOT NULL.

-- ── 1. add workspace_id (nullable first; backfill below) ─────────────────────

ALTER TABLE products ADD COLUMN IF NOT EXISTS workspace_id UUID REFERENCES workspaces(id) ON DELETE CASCADE;
CREATE INDEX IF NOT EXISTS products_workspace_idx ON products (workspace_id, position, id);

-- ── 2. bot_id becomes optional ───────────────────────────────────────────────
-- Workspace-owned products have no single owning bot. Existing rows keep their
-- bot_id (harmless); new shared-catalogue rows are inserted with bot_id NULL.

ALTER TABLE products ALTER COLUMN bot_id DROP NOT NULL;

-- ── 3. backfill — every product inherits its bot's workspace ─────────────────

UPDATE products p
SET    workspace_id = b.workspace_id
FROM   bots b
WHERE  p.bot_id = b.id AND p.workspace_id IS NULL;

-- ── 4. verify — must return 0 before proceeding to step 5 ────────────────────
-- SELECT COUNT(*) FROM products WHERE workspace_id IS NULL;

-- ── 5. enforce NOT NULL after backfill returns 0 ─────────────────────────────
-- Run this ONLY after step 4 confirms 0 unassigned products:
--
-- ALTER TABLE products ALTER COLUMN workspace_id SET NOT NULL;
