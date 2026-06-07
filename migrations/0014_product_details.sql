-- Phase G1.5: richer product page (migration 0014).
--
-- A longer "details" field (highlights / specs / what's included) shown on the
-- product detail page, separate from the short description. Additive, idempotent.

ALTER TABLE products ADD COLUMN IF NOT EXISTS details TEXT NOT NULL DEFAULT '';
