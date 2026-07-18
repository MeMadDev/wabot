-- 0028_workspace_pause_resume.sql — workspace-customizable bot auto-resume (wa-pause-setting).
--
-- 0027 gave every WhatsApp thread a staff pause (conversation_state.bot_paused +
-- paused_at) with a FIXED 12h auto-resume (bot.pauseTimeout const). The founder
-- wants that window per business: "after you take over, the AI resumes after ___
-- hours" — a salon may want 1h, a boutique may want a full day. Default stays 12h.
--
-- Placement: one typed column on `workspaces`, NOT a settings jsonb. Workspace
-- prefs today are plain typed columns (name, plan) — there is no jsonb settings
-- pattern in this schema, and one knob doesn't justify inventing a settings
-- framework. Workspace-level (not per-bot): it's a business-policy setting the
-- owner sets once in Settings; every bot in the workspace shares it. A per-bot
-- or per-pause override can be layered additively later without touching this.
--
-- Unit: MINUTES (int). The pause endpoint already speaks `resume_minutes`, and
-- minutes allow sub-hour windows (15/30 min) that hours can't express; the UI
-- presents hours. Money-style discipline: an integer of the smallest unit we
-- ever need, never a float or an interval.
--
-- NOT NULL DEFAULT 720 (= 12h, matching the current pauseTimeout const), so:
--   * every existing workspace keeps today's behaviour with zero backfill
--     (ADD COLUMN with a constant default is metadata-only on Postgres — no
--     table rewrite on the live Supabase DB);
--   * the Go scan stays a plain int (same reasoning as bot_paused in 0027) —
--     no NULL-means-default branch in every reader.
--
-- The CHECK is the stable-forever invariant only (a resume window must be a
-- positive duration — 0/negative would make every pause instantly expire and
-- the AI would barge back into a thread a human just took over). Product-policy
-- bounds (min 15 minutes, max 7 days = 10080) are enforced in code on
-- PUT /api/workspace, per repo convention (see 0017: DB CHECK = closed/stable
-- sets; tunable policy = code), so tightening or loosening them never needs a
-- migration.
--
-- No index: the value is only ever read via the workspaces primary key (joined
-- from bots.workspace_id on the pause lookup) — never a scan predicate.
--
-- Additive + idempotent (add column if not exists — the named CHECK is created
-- with the column and skipped with it on re-run): safe on the populated live DB,
-- and on a fresh DB it applies after 0001 creates workspaces because migrations
-- run in filename order on boot.

alter table workspaces
  add column if not exists pause_resume_minutes int not null default 720
    constraint workspaces_pause_resume_minutes_positive
    check (pause_resume_minutes > 0);
