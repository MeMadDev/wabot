-- 0024_reputation_guidance.sql — owner's free-text description of their business
-- and the kind of reviews they want. Fed into the Smart Reviews AI prompt so
-- suggestions match the business. Additive + idempotent; mirrored in schemaSQL.
alter table reputation_config add column if not exists guidance text not null default '';
