-- Phase A: decouple a bot from WhatsApp.
--
-- A bot can now be created and used (in-app test chat) before a WhatsApp number
-- is connected, so phone_number_id becomes optional. We still want one-number-
-- one-bot for CONNECTED bots, so the old table-level UNIQUE (which would reject
-- multiple NULLs) is replaced by a PARTIAL unique index over non-null values.
--
-- Idempotent: safe to run repeatedly and on the live table. Mirrored in the
-- embedded schemaSQL in internal/bot/postgres.go (run at server startup).

alter table bots alter column phone_number_id drop not null;
alter table bots drop constraint if exists bots_phone_number_id_key;
create unique index if not exists bots_phone_number_id_uniq
    on bots (phone_number_id) where phone_number_id is not null;
