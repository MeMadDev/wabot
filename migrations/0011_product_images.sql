-- Phase G1.5: multiple product photos.
--
-- Products can carry a gallery of image URLs (the storefront product modal shows
-- them as a gallery). image_url stays the primary thumbnail (used by the WhatsApp
-- catalogue cards). Photos are referenced by URL for now — file upload/storage is
-- a later phase. Additive, idempotent.

ALTER TABLE products ADD COLUMN IF NOT EXISTS images JSONB NOT NULL DEFAULT '[]';
