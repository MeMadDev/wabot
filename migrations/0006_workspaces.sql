-- Phase F: workspace isolation.
--
-- Every Supabase user gets exactly one workspace (1:1 for now, 1:many later
-- for teams/agencies). All bots belong to a workspace. Regular API routes
-- filter by workspace; the /admin panel bypasses the filter to see everything.
--
-- Idempotent. Run on Supabase via the SQL editor BEFORE deploying the
-- matching Go + frontend code.
--
-- After running this migration, execute the backfill block below, verify, then
-- enforce NOT NULL.

-- ── 1. workspaces table ──────────────────────────────────────────────────────

CREATE TABLE IF NOT EXISTS workspaces (
    id           UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id     UUID        NOT NULL,          -- auth.users.id (Supabase sub claim)
    name         TEXT        NOT NULL DEFAULT '',
    plan         TEXT        NOT NULL DEFAULT 'free_trial',
    -- plan values: free_trial | starter | growth | pro
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- One workspace per user for now (relax for teams later).
CREATE UNIQUE INDEX IF NOT EXISTS workspaces_owner_uniq ON workspaces (owner_id);
CREATE INDEX        IF NOT EXISTS workspaces_owner_idx  ON workspaces (owner_id);

-- Auto-update updated_at on every write.
CREATE OR REPLACE FUNCTION set_workspace_updated_at()
RETURNS TRIGGER AS $$ BEGIN NEW.updated_at = now(); RETURN NEW; END; $$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS workspaces_set_updated_at ON workspaces;
CREATE TRIGGER workspaces_set_updated_at
    BEFORE UPDATE ON workspaces
    FOR EACH ROW EXECUTE FUNCTION set_workspace_updated_at();

-- ── 2. add workspace_id to bots (nullable first; backfill below) ─────────────

ALTER TABLE bots ADD COLUMN IF NOT EXISTS workspace_id UUID REFERENCES workspaces(id) ON DELETE CASCADE;
CREATE INDEX IF NOT EXISTS bots_workspace_idx ON bots (workspace_id);

-- ── 3. backfill — run AFTER the table + column exist ─────────────────────────
--
-- Step 1: Create a workspace for the existing admin user.
INSERT INTO workspaces (owner_id, name, plan)
SELECT id, 'SmartSeller Admin', 'pro'
FROM auth.users
WHERE email = 'devanshkhandelwal930@gmail.com'
ON CONFLICT (owner_id) DO NOTHING;

-- Step 2: Assign all existing unassigned bots to the admin workspace.
UPDATE bots
SET workspace_id = (
    SELECT w.id FROM workspaces w
    JOIN auth.users u ON u.id = w.owner_id
    WHERE u.email = 'devanshkhandelwal930@gmail.com'
)
WHERE workspace_id IS NULL;

-- Step 3: Verify — must return 0 before proceeding to step 4.
-- SELECT COUNT(*) FROM bots WHERE workspace_id IS NULL;

-- ── 4. enforce NOT NULL after backfill returns 0 ─────────────────────────────
-- Run this ONLY after step 3 confirms 0 unassigned bots:
--
-- ALTER TABLE bots ALTER COLUMN workspace_id SET NOT NULL;
