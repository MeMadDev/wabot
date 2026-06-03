-- Phase B: connect WhatsApp per bot.
--
-- Each bot can store its OWN WhatsApp Cloud API access token so it sends as its
-- own number instead of the shared global token. The token is stored ENCRYPTED
-- (AES-256-GCM, key from ENCRYPTION_KEY) and is never returned by the API. A
-- null value means "fall back to the global WHATSAPP_GRAPH_TOKEN".
--
-- Idempotent; mirrored in the embedded schemaSQL (internal/bot/postgres.go).

alter table bots add column if not exists access_token text;
