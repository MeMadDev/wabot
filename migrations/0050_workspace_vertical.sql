-- 0050 — workspace vertical (pet shop v1, PETSHOP_PLAN §4). Additive + idempotent.
--
-- workspaces.vertical is the business-system identity a workspace runs: '' = the
-- generic product exactly as today (every existing row gets the default — no
-- backfill, no behaviour change); 'pet_shop' = vertical #1. Every vertical feature
-- is gated on this column (plus its own entitlement), so the live WhatsApp product
-- is untouched for workspaces with no vertical.
--
-- A CLOSED set on purpose: code switches on this value, so a typo ('petshop') must
-- fail loudly at write time instead of silently leaving a shop's features dark.
-- Adding a vertical (clinic next) = a new migration that drops + re-adds this
-- constraint with the extra value. Mirror: bot.IsKnownVertical.
--
-- lock_timeout: this touches the LIVE workspaces table; never queue behind a long
-- lock (and block every request behind us) — fail fast and retry on next boot.
-- SET LOCAL: the file runs as one implicit transaction, so the setting ends with
-- it and never leaks onto the pooled connection that later serves live traffic.

set local lock_timeout = '5s';

alter table workspaces add column if not exists vertical text not null default '';

alter table workspaces drop constraint if exists workspaces_vertical_check;
alter table workspaces add constraint workspaces_vertical_check
    check (vertical in ('', 'pet_shop'));
