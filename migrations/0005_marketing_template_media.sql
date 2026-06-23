-- 0005_marketing_template_media.sql — Marketing pillar: rich template headers.
--
-- Additive, idempotent. A WhatsApp template header can be plain TEXT or a media
-- asset (IMAGE/VIDEO/DOCUMENT). The existing `header` column holds the header TEXT;
-- these columns add the format + the media sample URL (used both for the approval
-- example and as the media sent with each message) + a sample for a header text
-- variable. Buttons remain in the flexible `buttons` jsonb (no migration needed).

alter table marketing_templates add column if not exists header_format    text not null default ''; -- '' | text | image | video | document
alter table marketing_templates add column if not exists header_media_url text not null default '';
alter table marketing_templates add column if not exists header_sample    text not null default ''; -- example value for a header TEXT variable
