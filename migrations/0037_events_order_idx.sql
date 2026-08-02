-- 0037_events_order_idx.sql — index the events.order_id reverse lookup.
--
-- GetOrderSourceLead (internal/bot/event_order.go) looks up the originating lead
-- for an order on every GET /api/orders/{id}; without an index that's a full
-- sequential scan of events. Partial + additive, matches events_campaign_idx's
-- pattern in 0029.

create index if not exists events_order_idx on events (order_id) where order_id is not null;
