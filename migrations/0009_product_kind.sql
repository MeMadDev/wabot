-- Phase G1.5: product vs service.
--
-- A catalogue item is either a buyable PRODUCT (Add to cart → checkout → pay) or
-- a bookable SERVICE (Book now → date/time + details). The storefront renders the
-- right call-to-action per item. Additive, idempotent, defaults to 'product' so
-- every existing item keeps working.

ALTER TABLE products ADD COLUMN IF NOT EXISTS kind TEXT NOT NULL DEFAULT 'product';
