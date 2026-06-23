-- 0009_log_bodies.sql — capture request + response bodies on the log tables so the
-- Ask-AI assistant can read what was actually sent/received (e.g. template vs text
-- WhatsApp sends, payment payloads, journeys with content). Redacted + 8 KB cap.
-- Idempotent: add-column-if-not-exists.

-- request_logs.body already holds the inbound request payload; add the response.
ALTER TABLE request_logs  ADD COLUMN IF NOT EXISTS response_body text;

-- outbound calls: what we sent and what the third party returned.
ALTER TABLE outbound_logs ADD COLUMN IF NOT EXISTS request_body  text;
ALTER TABLE outbound_logs ADD COLUMN IF NOT EXISTS response_body text;
