-- 0035_order_lifecycle_messages.sql — WhatsApp pillar backlog B2:
-- order-lifecycle automated WhatsApp messages (confirmed → shipped →
-- out_for_delivery → delivered → review-ask), each as EDITABLE owner copy.
--
-- Additive + idempotent. Two changes, both safe to re-run on the populated live DB.
--
-- NOTE: the lifecycle status set (out_for_delivery, returned, review, …) is a
-- Go-constant change — orders.status / marketing_automations.event are free-text
-- with no DB CHECK constraint, so new events need no migration and none is added.

-- (1) marketing_automations already carries `enabled` + optional approved
-- `template_id` + `variables` (see 0006_marketing_automations). It has no place for
-- the owner's own message wording. Add a per-stage editable free-form body so each
-- automation row can send the owner's plain-text copy (used when in the 24h service
-- window / when no template is attached) alongside the optional approved template.
alter table marketing_automations add column if not exists freeform_body text not null default '';

-- (2) Idempotency ledger: each order lifecycle event (confirmed / shipped /
-- out_for_delivery / delivered / review) must send EXACTLY ONCE, even if the courier
-- webhook re-fires or a status is re-saved. A row is inserted the first time an
-- event is sent; the (order_id, event) primary key makes a repeat insert a no-op
-- (ON CONFLICT DO NOTHING), so the send is skipped.
--
-- order_id is UUID to match orders.id (0001_init: id uuid primary key). ON DELETE
-- CASCADE ties these guard rows to the order's lifetime.
create table if not exists order_notifications (
    order_id uuid        not null references orders(id) on delete cascade,
    event    text        not null,          -- confirmed | shipped | out_for_delivery | delivered | review
    sent_at  timestamptz not null default now(),
    primary key (order_id, event)
);
