-- 0001_init.sql — THE single source of truth for the SmartSeller schema.
--
-- This file is embedded into the binary (see embed.go) and run on every boot by
-- PostgresStore.Migrate (idempotent: create-if-not-exists + additive alters). It
-- replaces the old hand-mirrored `schemaSQL` Go constant and the drifted
-- 0002..0026 migration files, which were collapsed into this one baseline
-- (ARCHITECTURE_AUDIT.md §1). Future schema changes are NEW files (0002+), applied
-- in sorted order after this one.
--
-- Every statement MUST stay idempotent so re-running it on a populated DB is a
-- no-op.

-- workspaces (tenant boundary)
create table if not exists workspaces (
    id           uuid        primary key default gen_random_uuid(),
    owner_id     uuid        not null,
    name         text        not null default '',
    plan         text        not null default 'free_trial',
    created_at   timestamptz not null default now(),
    updated_at   timestamptz not null default now()
);
create unique index if not exists workspaces_owner_uniq on workspaces (owner_id);
create index        if not exists workspaces_owner_idx  on workspaces (owner_id);
create or replace function set_workspace_updated_at() returns trigger as $$
begin new.updated_at = now(); return new; end;
$$ language plpgsql;
drop trigger if exists workspaces_set_updated_at on workspaces;
create trigger workspaces_set_updated_at before update on workspaces
    for each row execute function set_workspace_updated_at();

create table if not exists bots (
    id              text primary key,
    name            text        not null,
    phone_number_id text,                            -- null until WhatsApp is connected
    model           text        not null default '',
    disabled        boolean     not null default false,
    system_prompt   text        not null default '',
    templates       jsonb       not null default '[]'::jsonb,
    created_at      timestamptz not null default now(),
    updated_at      timestamptz not null default now()
);
-- A bot can exist before WhatsApp is connected (try it in the in-app chat first),
-- so phone_number_id is optional. Existing live tables created it NOT NULL UNIQUE;
-- relax that here (idempotent) and enforce one-number-one-bot via a PARTIAL unique
-- index so many number-less (NULL) bots can coexist.
alter table bots alter column phone_number_id drop not null;
alter table bots drop constraint if exists bots_phone_number_id_key;
create unique index if not exists bots_phone_number_id_uniq
    on bots (phone_number_id) where phone_number_id is not null;
-- per-bot WhatsApp access token, stored ENCRYPTED (AES-256-GCM); null = use the
-- global token. Never returned by the API.
alter table bots add column if not exists access_token text;
-- public chat (shareable link + website widget) is OFF until the owner enables it.
alter table bots add column if not exists public_enabled boolean not null default false;
-- dialable WhatsApp number (digits only, country code first) for customer-facing
-- wa.me deep links; distinct from phone_number_id (Meta's internal routing id).
alter table bots add column if not exists whatsapp_number text;
-- workspace_id links each bot to its owner's workspace.
alter table bots add column if not exists workspace_id uuid references workspaces(id) on delete cascade;
create index if not exists bots_workspace_idx on bots (workspace_id);
create or replace function set_updated_at() returns trigger as $$
begin new.updated_at = now(); return new; end;
$$ language plpgsql;
drop trigger if exists bots_set_updated_at on bots;
create trigger bots_set_updated_at before update on bots
    for each row execute function set_updated_at();

create table if not exists messages (
    id            bigserial primary key,
    bot_id        text        not null references bots(id) on delete cascade,
    wa_id         text        not null,           -- the contact (user)
    direction     text        not null,           -- 'in' | 'out'
    body          text        not null default '',
    wa_message_id text,                            -- WhatsApp id (inbound dedup)
    created_at    timestamptz not null default now()
);
alter table messages add column if not exists status text;  -- outbound: sent|delivered|read|failed
alter table messages add column if not exists error_reason text;  -- why a failed message failed (Meta)
alter table messages add column if not exists channel text not null default 'whatsapp';  -- whatsapp | web
-- inbound dedup: a retried delivery has the same wa_message_id
create unique index if not exists messages_inbound_wamid
    on messages (wa_message_id) where direction = 'in' and wa_message_id is not null;
-- outbound status lookups by wamid
create index if not exists messages_out_wamid
    on messages (wa_message_id) where direction = 'out' and wa_message_id is not null;
create index if not exists messages_bot_wa_time on messages (bot_id, wa_id, created_at);

create table if not exists events (
    id         bigserial   primary key,
    bot_id     text        not null references bots(id) on delete cascade,
    wa_id      text        not null,
    kind       text        not null default 'enquiry', -- order | enquiry
    summary    text        not null default '',
    status     text        not null default 'new',      -- new | handled
    created_at timestamptz not null default now()
);
create index if not exists events_bot_status on events (bot_id, status, created_at);
create index if not exists events_bot_wa on events (bot_id, wa_id);

create table if not exists bot_usage (
    bot_id     text        primary key references bots(id) on delete cascade,
    tokens     bigint      not null default 0,
    calls      bigint      not null default 0,
    updated_at timestamptz not null default now()
);

create table if not exists products (
    id          bigserial   primary key,
    bot_id      text,                              -- transition column; null for workspace-owned rows
    name        text        not null,
    description text        not null default '',
    price       text        not null default '',  -- display string, e.g. "₹1,799"
    image_url   text        not null default '',
    buy_url     text        not null default '',
    category    text        not null default '',
    position    int         not null default 0,
    active      boolean     not null default true,
    created_at  timestamptz not null default now()
);
create index if not exists products_bot on products (bot_id, position, id);
-- products are re-parented to the workspace (shared catalogue across channels).
alter table products add column if not exists workspace_id uuid references workspaces(id) on delete cascade;
alter table products alter column bot_id drop not null;
create index if not exists products_workspace_idx on products (workspace_id, position, id);
update products p set workspace_id = b.workspace_id
  from bots b where p.bot_id = b.id and p.workspace_id is null;
alter table products add column if not exists kind text not null default 'product';
alter table products add column if not exists images jsonb not null default '[]';
alter table products add column if not exists details text not null default '';
alter table products add column if not exists mrp text not null default '';
alter table products add column if not exists stock text not null default '';
alter table products add column if not exists variants jsonb not null default '{}';

-- per-bot per-day counter for the PUBLIC channel — a durable circuit breaker so
-- an unauthenticated link/widget can't run up unbounded LLM cost.
create table if not exists public_usage (
    bot_id text        not null references bots(id) on delete cascade,
    day    date        not null,
    msgs   bigint      not null default 0,
    tokens bigint      not null default 0,
    primary key (bot_id, day)
);

-- one website per workspace, stored as data (WebsiteConfig JSONB) so rendering is
-- pure server-side substitution (0 tokens per view).
create table if not exists website_config (
    id           uuid        primary key default gen_random_uuid(),
    workspace_id uuid        not null unique references workspaces(id) on delete cascade,
    slug         text        unique,                 -- <slug>.smartseller.in (null until first publish)
    template     text        not null default '',
    config       jsonb       not null default '{}',
    published    boolean     not null default false,
    created_at   timestamptz not null default now(),
    updated_at   timestamptz not null default now()
);
create index if not exists website_workspace_idx on website_config (workspace_id);
create index if not exists website_slug_idx       on website_config (slug) where slug is not null;
drop trigger if exists website_set_updated_at on website_config;
create trigger website_set_updated_at before update on website_config
    for each row execute function set_updated_at();

-- structured orders + payments. Money in paise (integer).
create table if not exists orders (
    id               uuid        primary key default gen_random_uuid(),
    workspace_id     uuid        not null references workspaces(id) on delete cascade,
    source           text        not null default 'web',
    kind             text        not null default 'order',
    customer_name    text        not null default '',
    customer_phone   text        not null default '',
    customer_addr    text        not null default '',
    note             text        not null default '',
    items            jsonb       not null default '[]',
    amount           bigint      not null default 0,
    currency         text        not null default 'INR',
    status           text        not null default 'pending',
    payment_status   text        not null default 'unpaid',
    payment_provider text        not null default 'dummy',
    payment_ref      text        not null default '',
    created_at       timestamptz not null default now(),
    updated_at       timestamptz not null default now()
);
create index if not exists orders_workspace_idx on orders (workspace_id, created_at desc);
create index if not exists orders_status_idx on orders (workspace_id, status);
create unique index if not exists orders_payment_ref_uniq on orders (payment_provider, payment_ref) where payment_ref <> '';
drop trigger if exists orders_set_updated_at on orders;
create trigger orders_set_updated_at before update on orders
    for each row execute function set_updated_at();

-- per-store customer accounts. A buyer belongs to ONE workspace; the same email on
-- different stores is independent (unique per workspace).
create table if not exists customers (
    id            uuid        primary key default gen_random_uuid(),
    workspace_id  uuid        not null references workspaces(id) on delete cascade,
    email         text        not null,
    password_hash text        not null,
    name          text        not null default '',
    phone         text        not null default '',
    created_at    timestamptz not null default now(),
    updated_at    timestamptz not null default now()
);
create unique index if not exists customers_workspace_email_uniq on customers (workspace_id, lower(email));
drop trigger if exists customers_set_updated_at on customers;
create trigger customers_set_updated_at before update on customers
    for each row execute function set_updated_at();

create table if not exists customer_addresses (
    id           uuid        primary key default gen_random_uuid(),
    customer_id  uuid        not null references customers(id) on delete cascade,
    workspace_id uuid        not null references workspaces(id) on delete cascade,
    label        text        not null default '',
    address      text        not null default '',
    is_default   boolean     not null default false,
    created_at   timestamptz not null default now()
);
create index if not exists customer_addresses_customer_idx on customer_addresses (customer_id);

alter table orders add column if not exists customer_id uuid references customers(id) on delete set null;
create index if not exists orders_customer_idx on orders (workspace_id, customer_id);

-- per-order charge breakdown (coupons/delivery/GST). All paise; amount stays the
-- grand total. Older orders keep a zero breakdown.
alter table orders add column if not exists subtotal     bigint not null default 0;
alter table orders add column if not exists discount     bigint not null default 0;
alter table orders add column if not exists delivery_fee bigint not null default 0;
alter table orders add column if not exists tax          bigint not null default 0;
alter table orders add column if not exists tax_label    text   not null default '';
alter table orders add column if not exists coupon_code  text   not null default '';

-- customer PRODUCT reviews (storefront star ratings). Scoped to a workspace +
-- product; deleted with either. 1–5 stars + optional text. (Distinct from the
-- reputation_* Reviews pillar below.)
create table if not exists reviews (
    id           uuid        primary key default gen_random_uuid(),
    workspace_id uuid        not null references workspaces(id) on delete cascade,
    product_id   bigint      not null references products(id) on delete cascade,
    author       text        not null default '',
    rating       int         not null check (rating between 1 and 5),
    body         text        not null default '',
    created_at   timestamptz not null default now()
);
create index if not exists reviews_product_idx on reviews (workspace_id, product_id, created_at desc);

-- Categories: the optional top organizing layer for products. Products still carry
-- the category NAME (products.category); this table is the canonical, ORDERED list
-- per workspace so owners can create empty categories, reorder, and rename.
create table if not exists categories (
    id           uuid        primary key default gen_random_uuid(),
    workspace_id uuid        not null references workspaces(id) on delete cascade,
    name         text        not null,
    position     int         not null default 0,
    created_at   timestamptz not null default now()
);
create unique index if not exists categories_ws_name_uniq on categories (workspace_id, lower(name));
create index if not exists categories_ws_pos on categories (workspace_id, position, name);

-- Per-merchant payment gateway connection. Each workspace connects ITS OWN Razorpay
-- account; secrets are AES-256-GCM encrypted at rest (write-only over the API), so
-- customers pay the shop directly.
create table if not exists payment_accounts (
    workspace_id       uuid        primary key references workspaces(id) on delete cascade,
    provider           text        not null default 'razorpay',
    key_id             text        not null default '',  -- public-ish (sent to Checkout)
    key_secret_enc     text        not null default '',  -- encrypted
    webhook_secret_enc text        not null default '',  -- encrypted
    enabled            boolean     not null default false,
    updated_at         timestamptz not null default now()
);

-- Reviews pillar: Google reputation collection via QR. Distinct from the reviews
-- table above (product ratings) — this is product-agnostic Google business
-- reputation, hence the reputation_ prefix.
create table if not exists reputation_config (
    workspace_id        uuid        primary key references workspaces(id) on delete cascade,
    connector           text        not null default 'manual',
    place_id            text        not null default '',
    review_url          text        not null default '',
    business_name       text        not null default '',
    category            text        not null default '',
    intercept_threshold int         not null default 4 check (intercept_threshold between 1 and 5),
    enabled             boolean     not null default false,
    show_on_website     boolean     not null default false,
    oauth_token_enc     text        not null default '',
    oauth_refresh_enc   text        not null default '',
    scans               bigint      not null default 0,
    guidance            text        not null default '',
    language            text        not null default 'English',
    updated_at          timestamptz not null default now()
);
create table if not exists reputation_responses (
    id           uuid        primary key default gen_random_uuid(),
    workspace_id uuid        not null references workspaces(id) on delete cascade,
    rating       int         not null check (rating between 1 and 5),
    route        text        not null,
    review_text  text        not null default '',
    feedback     text        not null default '',
    contact      text        not null default '',
    approved     boolean     not null default false,
    handled      boolean     not null default false,
    created_at   timestamptz not null default now()
);
create index if not exists reputation_responses_ws_idx
    on reputation_responses (workspace_id, created_at desc);

-- Staff inbox flag: per (bot, contact) "needs a human" + the note (e.g. order
-- summary). Driven by the LLM `notify` message.
create table if not exists conversation_state (
    bot_id          text        not null references bots(id) on delete cascade,
    wa_id           text        not null,
    needs_attention boolean     not null default false,
    note            text        not null default '',
    updated_at      timestamptz not null default now(),
    primary key (bot_id, wa_id)
);

-- Per-product packaging / entitlements (PRODUCTS_PLAN.md).
create table if not exists workspace_products (
    workspace_id             uuid        not null references workspaces(id) on delete cascade,
    sku                      text        not null,
    state                    text        not null default 'test',
    period                   text        not null default '',
    current_period_end       timestamptz,
    razorpay_subscription_id text        not null default '',
    razorpay_order_id        text        not null default '',
    created_at               timestamptz not null default now(),
    updated_at               timestamptz not null default now(),
    primary key (workspace_id, sku)
);
-- Lapse/renewal lifecycle scans by state + expiry (PRODUCTS_PLAN S5).
create index if not exists workspace_products_state_idx on workspace_products (state, current_period_end);
create table if not exists billing_events (
    id           uuid        primary key default gen_random_uuid(),
    workspace_id uuid        not null references workspaces(id) on delete cascade,
    sku          text        not null,
    kind         text        not null,
    amount_paise bigint      not null default 0,
    period       text        not null default '',
    razorpay_ref text        not null default '',
    created_at   timestamptz not null default now()
);
create index if not exists billing_events_ws_idx on billing_events (workspace_id, created_at desc);
create table if not exists product_pricing (
    sku           text        primary key,
    name          text        not null default '',
    monthly_paise bigint      not null default 0,
    yearly_paise  bigint      not null default 0,
    status        text        not null default 'live',
    updated_at    timestamptz not null default now()
);
-- NOTE: new workspaces start with NO entitlement; admins comp specific clients via
-- the admin panel. We deliberately do NOT auto-grant on boot (that would make new
-- signups live for free; the paywall must require payment to go live).
