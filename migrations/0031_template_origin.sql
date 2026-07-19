-- 0031_template_origin.sql — Brain growth loop: tag Brain-drafted templates so an
-- already-approved draft for a capability can be reused without a second LLM call.
--
-- Powers T2b's reuse-lookup: the newest marketing_templates row with
-- origin_capability=<cap> and meta_status='approved' is reused verbatim, so a repeat
-- campaign for the same capability skips the Generator→Validator LLM pass entirely.
--
-- LIVE-SAFETY:
--   * Additive only — two new columns, both `not null default ''`. Every existing row
--     gets the empty-string default in place; no row is rewritten to change behaviour,
--     no destructive ALTER, no drop/recreate. '' = pre-existing / non-Brain template.
--   * Idempotent — `add column if not exists`; safe to re-run on the populated shared
--     Supabase DB and on the live-bot / Meera workspaces.
--   * marketing_templates is a Marketing-pillar table; the messaging/webhook path never
--     reads these columns.
--
-- NO INDEX: the reuse-lookup is
--     `... from marketing_templates
--       where workspace_id=$1 and origin_capability=$2 and meta_status='approved'
--       order by updated_at desc limit 1`.
--   The (workspace_id, ...) prefix is already served by marketing_templates_ws_status_idx
--   (workspace_id, meta_status) from 0003; origin_capability is a cheap residual filter on
--   a workspace's own template set (an SMB has a handful of templates). No index warranted (R3).

alter table marketing_templates
    add column if not exists source            text not null default '',
    add column if not exists origin_capability text not null default '';
