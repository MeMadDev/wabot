-- 0032_event_order_link.sql — lead→order: link a converted enquiry event to the
-- order it produced. Set-null so conversation history survives order deletion.
alter table events add column if not exists order_id uuid references orders(id) on delete set null;
