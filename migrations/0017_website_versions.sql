-- 0017_website_versions.sql — Website v4 (development website-v4, ticket S2):
-- draft/publish split on website_config + append-only version history
-- (WEBSITE_V4_PLAN §7.3–7.4, §8.2, §8.5).
--
-- Additive + idempotent: new nullable/defaulted columns + create-if-not-exists.
-- Safe on the populated live DB — the existing published site keeps rendering from
-- `config` exactly as before; nothing reads the new columns until backend S2 ships.
--
-- The editing model this enables (backend-owned semantics, recorded here so the
-- schema's intent survives):
--   * `config`       = the LIVE, published site (what /public/site/{slug} renders).
--   * `draft_config` = the work-in-progress copy the editor reads/writes.
--                      null = no draft open; backend seeds it from `config` on first edit.
--   * PUBLISH        = one atomic UPDATE: config := draft_config, published_at := now()
--                      (+ a kind='publish' snapshot row below). Restore = copy a
--                      snapshot's config into draft_config — restoring NEVER writes
--                      the live column directly; it goes through publish.
--   * Publish-time re-validation against the current catalogue (no dangling product
--     ids live) happens in Go before the UPDATE (plan §8.5).
--
-- SIZE CAP: total config size is capped at ~256KB, enforced in Go website.Validate()
-- on every draft save — deliberately NOT a DB constraint (plan §7.6), so a cap change
-- is a deploy, not a migration. Pages (S9) stay INSIDE the config jsonb under this cap.

-- 1. website_config: draft + config schema version + last-publish time.
alter table website_config add column if not exists draft_config jsonb;
-- config_version = the SCHEMA version of the config/draft_config JSON (v1 today; v2
-- when the new section registry ships). Upgrade-on-read is pure and NOT persisted
-- until the next save (plan §8.2); backend bumps this only when it persists an
-- upgraded config. DEFAULT 1 correctly tags every pre-existing row as v1.
alter table website_config add column if not exists config_version int not null default 1;
-- Last successful publish. Null = never published OR published before this migration
-- (we deliberately do NOT backfill from updated_at — a plausible-but-wrong timestamp
-- is worse than an honest null; the existing `published` boolean stays the is-live flag).
alter table website_config add column if not exists published_at timestamptz;

-- 2. website_versions — append-only history (publish snapshots + rolling autosaves).
--    Tenancy key = workspace_id, matching website_config's own tenancy key (its
--    workspace_id is UNIQUE — one site per workspace), FK'd to workspaces so a
--    deleted workspace cascades its history away. Deliberately NOT FK'd to
--    website_config.id: history must survive a config-row recreate (it's the
--    recovery mechanism, not a child of the live row).
--
--    RETENTION (plan §7.4) is APP-ENFORCED — no cron/trigger in the DB: after each
--    insert, backend prunes beyond the newest ~20 kind='publish' rows and expires
--    old autosaves on its rolling window. With retention enforced, per-workspace
--    volume stays in the tens of rows, so the single (workspace_id, created_at desc)
--    index serves listing, restore-picker, and the prune scan alike.
create table if not exists website_versions (
    id             uuid        primary key default gen_random_uuid(),
    workspace_id   uuid        not null references workspaces(id) on delete cascade,
    config         jsonb       not null,               -- the full WebsiteConfig snapshot
    -- Schema version OF THIS SNAPSHOT (db-architect addition, flagged on ticket S2):
    -- a v1 snapshot restored after the app moves to v2 must be upgraded-on-read;
    -- without this the restorer would have to sniff the payload shape.
    config_version int         not null default 1,
    kind           text        not null
                   constraint website_versions_kind_check
                   check (kind in ('publish','autosave')), -- closed 2-value set, stable forever → DB CHECK (ticket-specified)
    created_at     timestamptz not null default now()
);
create index if not exists website_versions_ws_created_idx
    on website_versions (workspace_id, created_at desc);
-- Append-only: no updated_at, no trigger. Rows are inserted and pruned, never edited.
