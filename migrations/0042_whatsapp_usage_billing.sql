-- 0042 — WhatsApp message allowance + verified billing intents (Phase 1).
-- (0040/0041 are reserved by the unmerged rank-on-google branch.)
-- Additive + idempotent.

-- Real WhatsApp messages a workspace sent, per calendar month (Asia/Kolkata).
-- Incremented on every successful send (bot replies, staff replies, broadcasts,
-- order updates). The monthly allowance is checked against this row.
create table if not exists whatsapp_usage (
    workspace_id uuid        not null references workspaces(id) on delete cascade,
    month        date        not null,          -- first day of the IST month
    sent         integer     not null default 0,
    updated_at   timestamptz not null default now(),
    primary key (workspace_id, month)
);

-- Extra messages on top of the included monthly allowance: bought packs
-- (1,000 messages = ₹100) or admin top-ups (comped, amount 0). Valid for the
-- month they were credited in. ref is the idempotency key (Razorpay order id
-- for purchases), so the browser callback and the webhook can both credit safely.
create table if not exists message_packs (
    id           uuid        primary key default gen_random_uuid(),
    workspace_id uuid        not null references workspaces(id) on delete cascade,
    month        date        not null,
    messages     integer     not null check (messages > 0),
    amount_paise bigint      not null default 0,
    source       text        not null check (source in ('purchase', 'admin')),
    ref          text        not null unique,
    created_at   timestamptz not null default now()
);
create index if not exists message_packs_ws_month_idx on message_packs (workspace_id, month);

-- What the SERVER decided to charge at checkout, keyed by the Razorpay order /
-- subscription id. Verification reads the product, period and amount from here,
-- never from the browser — so a cheap payment can't be replayed as a dearer plan,
-- and one workspace's payment can't activate another workspace.
create table if not exists billing_intents (
    razorpay_id  text        primary key,
    workspace_id uuid        not null references workspaces(id) on delete cascade,
    kind         text        not null check (kind in ('plan', 'message_pack')),
    sku          text        not null default '',
    period       text        not null default '',
    packs        integer     not null default 0,
    amount_paise bigint      not null,
    created_at   timestamptz not null default now()
);

-- Daily AI budget per workspace and feature (Test chat, bot generation, prompt
-- help, website AI, price-list scans, review drafts, Daily Brief). Reserve-then-
-- act: a call only runs if it fits today's (IST) limit, so a spammed endpoint
-- can't burn LLM credit. Survives restarts, unlike the per-minute limiters.
create table if not exists ai_usage (
    workspace_id uuid        not null references workspaces(id) on delete cascade,
    day          date        not null,
    kind         text        not null,
    calls        integer     not null default 0,
    primary key (workspace_id, day, kind)
);

-- 3-month package (Phase 1: WhatsApp ₹2,499 for 3 months). The TOTAL charged
-- once for 3 months of access (unlike yearly_paise, which is a per-month rate).
-- 0 = no 3-month option for that product.
alter table product_pricing add column if not exists quarterly_paise bigint not null default 0;
