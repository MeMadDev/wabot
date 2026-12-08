-- 0058 — marketing_templates.meta_category / meta_body (pet shop slice 2 review,
-- security M1). Additive + idempotent.
--
-- What Meta currently holds for a template, recorded on every submit/sync: the
-- category Meta assigned (it can recategorise UTILITY → MARKETING) and the body
-- text (an owner can edit a template in WhatsApp Manager). A platform-pack row
-- is sendable only while Meta says UTILITY and, when Meta returned the body, it
-- still matches ours (marketing.Template.IsPlatformPack). '' = not yet synced.
-- Every existing row gets '' and no existing send path reads these columns.

set local lock_timeout = '5s';

alter table marketing_templates add column if not exists meta_category text not null default '';
alter table marketing_templates add column if not exists meta_body     text not null default '';
