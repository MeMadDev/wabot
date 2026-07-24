-- 0034_delivery_webhook.sql — WhatsApp pillar backlog B1:
-- Shiprocket (+ other courier) webhook ingestion.
--
-- Delivery partners POST shipment status updates to a per-workspace webhook URL.
-- Two pieces are needed to receive and route those callbacks safely:
--   1. a per-workspace secret to VERIFY the incoming webhook is genuinely from the
--      courier account this workspace connected (not a spoof); and
--   2. a fast lookup from the courier's AWB (tracking number) back to OUR order,
--      since the webhook payload identifies the shipment by AWB, not by order id.
--
-- Additive + idempotent (add-column / create-index IF NOT EXISTS), so it is safe to
-- re-run on the populated live DB. No existing row is rewritten: every current
-- delivery_accounts row gets webhook_token = '' (empty = "not yet issued"); the
-- backend mints a real token when the merchant connects/regenerates.

-- (1) Per-workspace token to verify the Shiprocket webhook. delivery_accounts is
-- keyed by workspace_id (see 0006), so this hangs the secret off the connection.
alter table delivery_accounts add column if not exists webhook_token text not null default '';

-- (2) AWB → order lookup for the webhook. orders.awb was added in 0006 (default '').
-- Partial index skips the vast majority of rows that have no AWB yet (web orders,
-- unshipped orders), keeping the index small and the webhook lookup O(log n).
create index if not exists orders_awb_idx on orders (awb) where awb <> '';
