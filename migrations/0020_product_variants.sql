-- Migration 0020_product_variants.sql (additive, idempotent)
-- Tier 2 variants: an optional single option group per product, e.g.
--   {"name":"Size","options":[{"label":"S","price":"","stock":"3"},{"label":"M"}]}
-- Each option may override the product's price/stock (blank = inherit). An empty
-- object ('{}') means a plain product with no variants (unchanged behaviour).
ALTER TABLE products ADD COLUMN IF NOT EXISTS variants JSONB NOT NULL DEFAULT '{}';
