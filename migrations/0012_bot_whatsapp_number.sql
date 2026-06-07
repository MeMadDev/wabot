-- Dialable WhatsApp number for customer-facing wa.me deep links.
--
-- The bot already stores phone_number_id (Meta's internal routing id), which
-- cannot build a wa.me/<number> link. whatsapp_number holds the business's
-- dialable number (digits only, country code first, e.g. "919812345678") so the
-- dashboard "Your Link" card and the Share & embed section can generate a
-- WhatsApp deep link with a prefilled greeting. Optional, additive, idempotent.

ALTER TABLE bots ADD COLUMN IF NOT EXISTS whatsapp_number TEXT;
