-- 0067 — bots.admin_paused: a platform-admin pause, independent of the owner's
-- own on/off (dev admin-ux, ticket B3). Additive + idempotent.
--
-- Two flags, two owners:
--   disabled      the OWNER's choice (bot overview / settings toggle)
--   admin_paused  the platform ADMIN's (PUT /api/admin/bots/{id}/disabled,
--                 internal/bot/admin_bots.go SetBotDisabled writes only this)
-- A bot replies only when both are false (BotConfig.Silenced / Bot.Silenced).
-- An admin resume restores the owner's choice instead of overwriting it.
-- While admin_paused is set the owner cannot change or clear the bot's number
-- or delete the bot (either would free the number for an unpaused bot).
-- Read-only over the owner API: no owner write path sets this column.

alter table bots add column if not exists admin_paused boolean not null default false;
