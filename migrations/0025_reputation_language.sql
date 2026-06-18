-- 0025_reputation_language.sql — preferred language for AI review suggestions
-- (English, Hinglish, Hindi, regional languages…). Additive + idempotent.
alter table reputation_config add column if not exists language text not null default 'English';
