-- 0060 — trial_requests (SmartSeller Pets free trial, PET_TRIAL_PLAN §2). Additive + idempotent.
-- (0052 is reserved for slice 3 product_reorder, 0055 for slice 5 care_items.)
--
-- An owner's request for a free trial of one product (sku — 'pet_shop' today; the
-- table is generic so the clinic vertical reuses it). The owner files it in the
-- CRM; a platform admin approves it (granting a timed trial and recording the
-- length in trial_days) or declines it. This table is ONLY the request inbox:
-- the trial itself lives in workspace_products (state 'active', period 'trial',
-- current_period_end) and every grant/extend/end is a billing_events row — never
-- derive entitlement from a row here.
--
-- status: open -> approved | declined (one-way; "Ask for more time" after a trial
-- ends is a NEW row). trial_requests_one_open allows at most ONE open request per
-- (workspace_id, sku) — the insert race guard behind the API's 409 request_open
-- (unique violation 23505 on that index). Resolved rows are kept as history and
-- are not constrained.
--
-- shop_name / city / whatsapp_phone / note are what the owner typed (sanitised and
-- length-capped in the API; the phone is stored normalised). requested_by /
-- resolved_by are auth user ids ('' = unknown / not resolved yet), text like
-- contact_consents.captured_by — no FK into auth.users. trial_days is NULL until
-- approved. Lengths and the 1–90 day range are API rules, not constraints here.
--
-- New, empty table: no backfill, no lock on any live table. Workspace delete
-- cascades. Not touched by ResetWorkspace (it is entitlement history, like
-- workspace_products / billing_events).

create table if not exists trial_requests (
    id             uuid        primary key default gen_random_uuid(),
    workspace_id   uuid        not null references workspaces(id) on delete cascade,
    sku            text        not null default 'pet_shop',
    shop_name      text        not null,
    city           text        not null,
    whatsapp_phone text        not null,
    note           text        not null default '',
    requested_by   text        not null default '',
    status         text        not null default 'open' check (status in ('open', 'approved', 'declined')),
    trial_days     int,
    resolved_by    text        not null default '',
    resolved_at    timestamptz,
    created_at     timestamptz not null default now()
);

-- At most one open request per workspace per product.
create unique index if not exists trial_requests_one_open
    on trial_requests (workspace_id, sku)
    where status = 'open';

-- The admin inbox: open requests, newest first (and the open_count badge).
create index if not exists trial_requests_status_created_idx
    on trial_requests (status, created_at desc);
