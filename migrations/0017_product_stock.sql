-- Migration 0017_product_stock.sql (additive, idempotent)
-- Optional inventory tracking for a product. Stored as a display string (like
-- price/mrp) for a consistent product model:
--   ''  → untracked: always buyable, no stock badge (default; unchanged behaviour)
--   '0' → sold out: the storefront hides the buy/add action and shows "Sold out"
--   'N' → in stock: a small N shows an "Only N left" urgency badge
ALTER TABLE products ADD COLUMN IF NOT EXISTS stock TEXT NOT NULL DEFAULT '';
