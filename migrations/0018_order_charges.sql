-- Migration 0018_order_charges.sql (additive, idempotent)
-- Tier 2 commerce: a per-order charge breakdown so coupons, delivery and GST are
-- recorded alongside the grand total. All money in paise. `amount` stays the
-- grand total (= subtotal − discount + tax + delivery_fee). Existing orders keep
-- a zero breakdown, so their amount continues to equal the item subtotal.
ALTER TABLE orders ADD COLUMN IF NOT EXISTS subtotal     BIGINT NOT NULL DEFAULT 0;
ALTER TABLE orders ADD COLUMN IF NOT EXISTS discount     BIGINT NOT NULL DEFAULT 0;
ALTER TABLE orders ADD COLUMN IF NOT EXISTS delivery_fee BIGINT NOT NULL DEFAULT 0;
ALTER TABLE orders ADD COLUMN IF NOT EXISTS tax          BIGINT NOT NULL DEFAULT 0;
ALTER TABLE orders ADD COLUMN IF NOT EXISTS tax_label    TEXT   NOT NULL DEFAULT '';
ALTER TABLE orders ADD COLUMN IF NOT EXISTS coupon_code  TEXT   NOT NULL DEFAULT '';
