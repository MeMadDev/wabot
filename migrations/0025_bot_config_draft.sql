-- #7 draft/publish config: a bot's behaviour prompt + templates become draftable.
-- Editing auto-saves to a DRAFT; the live/running bot keeps using the PUBLISHED
-- system_prompt/templates until Publish (draft→live) or Discard.
--
-- NULL draft = no draft (live only) — correct for every existing bot, no backfill.
-- These columns are NEVER read by the live processor/webhook/registry path; only
-- the management-API GetBotWithDraft reads them. Do NOT give them a DEFAULT or
-- NOT NULL — NULL is the "no draft" sentinel.
--
-- Live pair (unchanged): bots.system_prompt text + bots.templates jsonb.
alter table bots add column if not exists draft_system_prompt text;   -- null = no draft
alter table bots add column if not exists draft_templates     jsonb;  -- null = no draft
