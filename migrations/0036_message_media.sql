-- 0036_message_media.sql — WhatsApp inbox UX E6: staff send media.
--
-- When staff send an image or a PDF from the inbox, the thread must render it as a
-- REAL media bubble (image preview / document card) and survive a page reload. To do
-- that we persist OUR OWN stored copy of the file plus its metadata on the message row,
-- rather than dropping a "[image]" text placeholder into `body`.
--
-- Additive + idempotent (add-column IF NOT EXISTS with safe defaults), so it is safe to
-- re-run on the populated live DB. No existing row is rewritten: every current message
-- gets media_type = '' (empty = plain text, i.e. today's exact behaviour), so all rows
-- stay valid and the thread renderer treats them exactly as before.
--
-- Free-text like the sibling columns (status, error_reason, channel) — no CHECK
-- constraint. media_type is an app-level enum: '' (text) | 'image' | 'document'.
alter table messages add column if not exists media_type text   not null default '';  -- '' text | image | document
alter table messages add column if not exists media_url  text   not null default '';  -- our stored public URL of the file
alter table messages add column if not exists media_name text   not null default '';  -- original filename (document card)
alter table messages add column if not exists media_size bigint not null default 0;   -- bytes (for "PDF · 1.2 MB")
alter table messages add column if not exists media_mime text   not null default '';  -- e.g. image/jpeg, application/pdf
