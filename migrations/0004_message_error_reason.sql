-- Surface WHY a message failed.
--
-- Meta's status webhook includes errors[] (code/title/details) on a failed
-- delivery. We now capture that into messages.error_reason so the dashboard can
-- show it on hover over the ⚠ marker instead of an unexplained failure.
--
-- Idempotent; mirrored in the embedded schemaSQL (internal/bot/postgres.go).

alter table messages add column if not exists error_reason text;
