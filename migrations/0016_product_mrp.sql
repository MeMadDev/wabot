-- Migration 0016_product_mrp.sql (additive, idempotent)
-- Optional original price ("MRP") for offers/discounts. When set higher than the
-- product's `price` (the sale price), the storefront renders the MRP struck through
-- with an "X% off" badge. Stored as a display string like `price`.
ALTER TABLE products ADD COLUMN IF NOT EXISTS mrp TEXT NOT NULL DEFAULT '';
