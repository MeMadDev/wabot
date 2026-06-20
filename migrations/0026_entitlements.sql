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

-- Grandfather every workspace that existed when this shipped (created before the
-- cutoff) with active All-Access, but only if it has no entitlements yet. Idempotent;
-- never touches workspaces created later (those go through the test -> pay flow).
insert into workspace_products (workspace_id, sku, state)
select w.id, 'all_access', 'active'
  from workspaces w
 where w.created_at < timestamptz '2026-06-21 00:00:00+00'
   and not exists (select 1 from workspace_products wp where wp.workspace_id = w.id)
on conflict (workspace_id, sku) do nothing;
