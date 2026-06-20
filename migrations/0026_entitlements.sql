-- 0026_entitlements.sql — per-product packaging (PRODUCTS_PLAN.md).
-- The five pillars become separately-sellable products: a workspace holds an
-- entitlement per product (test = free, active = paid/live). Additive + idempotent
-- (safe to re-run on the live Supabase DB). Mirrored in internal/bot/postgres.go
-- schemaSQL (R1: one schema source).
--
-- Live-safety (PRODUCTS_PLAN P-D6): the backfill below grants existing workspaces
-- active All-Access BEFORE any enforcement exists, so turning enforcement on later
-- can never paywall the live bot or a published storefront.

-- What products a workspace has, and in what state. ONE row per (workspace, sku).
create table if not exists workspace_products (
    workspace_id             uuid        not null references workspaces(id) on delete cascade,
    sku                      text        not null,   -- website|whatsapp|reviews|instagram|marketing|all_access
    state                    text        not null default 'test',  -- test|active|past_due|canceled
    period                   text        not null default '',       -- ''|monthly|yearly
    current_period_end       timestamptz,                            -- null for test / lifetime grant
    razorpay_subscription_id text        not null default '',
    razorpay_order_id        text        not null default '',
    created_at               timestamptz not null default now(),
    updated_at               timestamptz not null default now(),
    primary key (workspace_id, sku)
);

-- Append-only billing ledger (auditable) — every purchase/renewal/refund/admin adjustment.
create table if not exists billing_events (
    id           uuid        primary key default gen_random_uuid(),
    workspace_id uuid        not null references workspaces(id) on delete cascade,
    sku          text        not null,
    kind         text        not null,                 -- purchase|renewal|refund|adjustment
    amount_paise bigint      not null default 0,
    period       text        not null default '',
    razorpay_ref text        not null default '',
    created_at   timestamptz not null default now()
);
create index if not exists billing_events_ws_idx on billing_events (workspace_id, created_at desc);

-- Admin-editable price book. ONE row per sku. The server seeds it from
-- internal/products.Defaults on boot (single source for the seed values), then the
-- admin edits prices here; nothing reads the Go defaults once a row exists.
create table if not exists product_pricing (
    sku           text        primary key,  -- website|whatsapp|reviews|instagram|marketing|all_access
    name          text        not null default '',
    monthly_paise bigint      not null default 0,
    yearly_paise  bigint      not null default 0,
    status        text        not null default 'live',  -- live|coming_soon|hidden
    updated_at    timestamptz not null default now()
);

-- Grandfathering pre-existing clients is done deliberately by an admin (admin panel
-- grant), NOT by an automatic backfill. An auto-grant here is dangerous: a date
-- cutoff is in the future relative to real server time, so it would grant active
-- All-Access to EVERY workspace — including new signups — letting them go live for
-- free. New workspaces must start with no entitlement and pay to go live.
