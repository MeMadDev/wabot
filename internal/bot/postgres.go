package bot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/memaddev/wabot/internal/llm"
)

// schemaSQL mirrors migrations/0001–0008. Kept here so the server can run it
// at startup (idempotent). The migrations/ files are the canonical copy for
// manual/tooling runs.
const schemaSQL = `
-- workspaces (migration 0006)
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
    tenant_id       uuid,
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
-- workspace_id links each bot to its owner's workspace (migration 0006).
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
    bot_id        text        not null,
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
    bot_id     text        not null,
    wa_id      text        not null,
    kind       text        not null default 'enquiry', -- order | enquiry
    summary    text        not null default '',
    status     text        not null default 'new',      -- new | handled
    created_at timestamptz not null default now()
);
create index if not exists events_bot_status on events (bot_id, status, created_at);
create index if not exists events_bot_wa on events (bot_id, wa_id);

create table if not exists bot_usage (
    bot_id     text        primary key,
    tokens     bigint      not null default 0,
    calls      bigint      not null default 0,
    updated_at timestamptz not null default now()
);

create table if not exists products (
    id          bigserial   primary key,
    bot_id      text,                              -- transition column; null for workspace-owned rows (migration 0007)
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
-- Phase F.5: products are re-parented to the workspace (shared catalogue across
-- channels). Add workspace_id, relax bot_id, backfill from each product's bot.
alter table products add column if not exists workspace_id uuid references workspaces(id) on delete cascade;
alter table products alter column bot_id drop not null;
create index if not exists products_workspace_idx on products (workspace_id, position, id);
update products p set workspace_id = b.workspace_id
  from bots b where p.bot_id = b.id and p.workspace_id is null;
-- Phase G1.5: product vs service (migration 0009).
alter table products add column if not exists kind text not null default 'product';
-- Phase G1.5: multiple product photos — a gallery of image URLs (migration 0011).
alter table products add column if not exists images jsonb not null default '[]';
-- Phase G1.5: richer product page — long-form details (migration 0014).
alter table products add column if not exists details text not null default '';
-- Tier 1 offers: optional MRP (original price) → strikethrough + % off (migration 0016).
alter table products add column if not exists mrp text not null default '';
-- Tier 2 inventory: optional stock count (text; '' = untracked, '0' = sold out) (migration 0017).
alter table products add column if not exists stock text not null default '';
-- Tier 2 variants: optional single option group {name, options:[{label,price,stock}]} (migration 0020).
alter table products add column if not exists variants jsonb not null default '{}';

-- per-bot per-day counter for the PUBLIC channel — a durable circuit breaker so
-- an unauthenticated link/widget can't run up unbounded LLM cost.
create table if not exists public_usage (
    bot_id text        not null,
    day    date        not null,
    msgs   bigint      not null default 0,
    tokens bigint      not null default 0,
    primary key (bot_id, day)
);

-- Phase G1: one website per workspace, stored as data (WebsiteConfig JSONB) so
-- rendering is pure server-side substitution (0 tokens per view). Migration 0008.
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

-- Phase G1.5: structured orders + payments (migration 0010). Money in paise.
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
create unique index if not exists orders_payment_ref_uniq on orders (payment_provider, payment_ref) where payment_ref <> '';
drop trigger if exists orders_set_updated_at on orders;
create trigger orders_set_updated_at before update on orders
    for each row execute function set_updated_at();

-- Phase W-E: per-store customer accounts (migration 0015). A buyer belongs to ONE
-- workspace; the same email on different stores is independent (unique per workspace).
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

-- Tier 2 commerce: per-order charge breakdown (coupons/delivery/GST). All paise;
-- amount stays the grand total. Older orders keep a zero breakdown (migration 0018).
alter table orders add column if not exists subtotal     bigint not null default 0;
alter table orders add column if not exists discount     bigint not null default 0;
alter table orders add column if not exists delivery_fee bigint not null default 0;
alter table orders add column if not exists tax          bigint not null default 0;
alter table orders add column if not exists tax_label    text   not null default '';
alter table orders add column if not exists coupon_code  text   not null default '';

-- Tier 2 reviews & ratings: customer product reviews (migration 0019). Scoped to a
-- workspace + product; deleted with either. 1–5 stars + optional text.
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

-- Categories: the optional top organizing layer for products (migration 0021).
-- Products still carry the category NAME (products.category); this table is the
-- canonical, ORDERED list per workspace so owners can create empty categories,
-- reorder them (storefront display order) and rename (propagates to products).
create table if not exists categories (
    id           uuid        primary key default gen_random_uuid(),
    workspace_id uuid        not null references workspaces(id) on delete cascade,
    name         text        not null,
    position     int         not null default 0,
    created_at   timestamptz not null default now()
);
create unique index if not exists categories_ws_name_uniq on categories (workspace_id, lower(name));
create index if not exists categories_ws_pos on categories (workspace_id, position, name);

-- Per-merchant payment gateway connection (migration 0022). Each workspace
-- connects ITS OWN Razorpay account; secrets are AES-256-GCM encrypted at rest
-- (write-only over the API), so customers pay the shop directly.
create table if not exists payment_accounts (
    workspace_id       uuid        primary key references workspaces(id) on delete cascade,
    provider           text        not null default 'razorpay',
    key_id             text        not null default '',  -- public-ish (sent to Checkout)
    key_secret_enc     text        not null default '',  -- encrypted
    webhook_secret_enc text        not null default '',  -- encrypted
    enabled            boolean     not null default false,
    updated_at         timestamptz not null default now()
);

-- Reviews pillar: Google reputation collection via QR (migration 0023). Distinct
-- from the reviews table above (product ratings) -- this is product-agnostic
-- Google business reputation, hence the reputation_ prefix.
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
alter table reputation_config add column if not exists guidance text not null default '';
alter table reputation_config add column if not exists language text not null default 'English';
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

-- Per-product packaging / entitlements (migration 0026, PRODUCTS_PLAN.md).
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
-- NOTE: the one-time grandfather of pre-existing workspaces was applied via
-- migration 0026 when the feature shipped. It is intentionally NOT here: schemaSQL
-- runs on every boot, and an auto-grant on boot would silently make NEW signups
-- live for free (the paywall must require payment to go live). New workspaces start
-- with no entitlement; admins comp specific clients via the admin panel.
`

// PostgresStore persists bots in Postgres (Supabase). Templates live in a JSONB
// column, so the round-trip matches BotConfig exactly.
type PostgresStore struct {
	pool *pgxpool.Pool
}

var _ Store = (*PostgresStore)(nil)

// NewPostgresStore opens a connection pool and verifies connectivity.
func NewPostgresStore(ctx context.Context, url string) (*PostgresStore, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("connect postgres: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return &PostgresStore{pool: pool}, nil
}

// Migrate applies the schema (idempotent).
func (s *PostgresStore) Migrate(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, schemaSQL)
	return err
}

// Close releases the pool.
func (s *PostgresStore) Close() { s.pool.Close() }

func (s *PostgresStore) List() ([]BotConfig, error) {
	ctx := context.Background()
	rows, err := s.pool.Query(ctx,
		`select id,name,coalesce(phone_number_id,''),model,disabled,system_prompt,templates,(access_token is not null),public_enabled,coalesce(whatsapp_number,''),coalesce(workspace_id::text,'') from bots order by id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []BotConfig
	for rows.Next() {
		cfg, err := scanBot(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, cfg)
	}
	return out, rows.Err()
}

func (s *PostgresStore) Get(id string) (BotConfig, error) {
	if !validID.MatchString(id) {
		return BotConfig{}, fmt.Errorf("invalid bot id %q", id)
	}
	row := s.pool.QueryRow(context.Background(),
		`select id,name,coalesce(phone_number_id,''),model,disabled,system_prompt,templates,(access_token is not null),public_enabled,coalesce(whatsapp_number,''),coalesce(workspace_id::text,'') from bots where id=$1`, id)
	cfg, err := scanBot(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return BotConfig{}, fmt.Errorf("bot %q not found", id)
	}
	return cfg, err
}

func (s *PostgresStore) Save(cfg BotConfig) (BotConfig, error) {
	if err := validateConfig(&cfg); err != nil {
		return BotConfig{}, err
	}
	tpl, err := json.Marshal(cfg.Templates)
	if err != nil {
		return BotConfig{}, err
	}
	// Encrypt a newly-provided WhatsApp token; an empty token leaves the stored
	// one untouched (coalesce below), so editing other fields never wipes it.
	var encToken string
	if cfg.AccessToken != "" {
		encToken, err = encryptSecret(cfg.AccessToken)
		if err != nil {
			return BotConfig{}, err
		}
	}
	// Store NULL (not '') for a number-less bot so the partial unique index lets
	// many of them coexist; nullif maps the empty string to NULL.
	_, err = s.pool.Exec(context.Background(),
		`insert into bots (id,name,phone_number_id,model,disabled,system_prompt,templates,access_token,public_enabled,whatsapp_number)
		 values ($1,$2,nullif($3,''),$4,$5,$6,$7,nullif($8,''),$9,nullif($10,''))
		 on conflict (id) do update set
		   name=excluded.name, phone_number_id=excluded.phone_number_id,
		   model=excluded.model, disabled=excluded.disabled,
		   system_prompt=excluded.system_prompt, templates=excluded.templates,
		   access_token=coalesce(nullif($8,''), bots.access_token),
		   public_enabled=excluded.public_enabled,
		   whatsapp_number=nullif($10,'')`,
		cfg.ID, cfg.Name, cfg.PhoneNumberID, cfg.Model, cfg.Disabled, cfg.SystemPrompt, tpl, encToken, cfg.PublicEnabled, cfg.WhatsAppNumber)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" { // unique_violation
			return BotConfig{}, fmt.Errorf("phone_number_id %q already used by another bot", cfg.PhoneNumberID)
		}
		return BotConfig{}, err
	}
	// Never echo the secret back; reflect connection state instead.
	if cfg.AccessToken != "" {
		cfg.WhatsAppConnected = true
	}
	cfg.AccessToken = ""
	return cfg, nil
}

// BotAccessToken returns the decrypted per-bot WhatsApp token, or "" if the bot
// has none (caller falls back to the global token).
func (s *PostgresStore) BotAccessToken(botID string) (string, error) {
	var enc *string
	err := s.pool.QueryRow(context.Background(),
		`select access_token from bots where id=$1`, botID).Scan(&enc)
	if errors.Is(err, pgx.ErrNoRows) || enc == nil || *enc == "" {
		return "", nil // no token → caller uses the global token
	}
	if err != nil {
		return "", err // real DB error: surface it so the caller logs + falls back
	}
	return decryptSecret(*enc)
}

func (s *PostgresStore) Delete(id string) error {
	if !validID.MatchString(id) {
		return fmt.Errorf("invalid bot id %q", id)
	}
	_, err := s.pool.Exec(context.Background(), `delete from bots where id=$1`, id)
	return err
}

// ── Workspace-scoped bot CRUD ─────────────────────────────────────────────────

// ListByWorkspace returns all bots belonging to the given workspace.
func (s *PostgresStore) ListByWorkspace(wsID string) ([]BotConfig, error) {
	ctx := context.Background()
	rows, err := s.pool.Query(ctx,
		`select id,name,coalesce(phone_number_id,''),model,disabled,system_prompt,templates,(access_token is not null),public_enabled,coalesce(whatsapp_number,''),coalesce(workspace_id::text,'')
		 from bots where workspace_id=$1 order by id`, wsID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BotConfig
	for rows.Next() {
		cfg, err := scanBot(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, cfg)
	}
	return out, rows.Err()
}

// GetInWorkspace returns a bot only when it belongs to the given workspace.
func (s *PostgresStore) GetInWorkspace(id, wsID string) (BotConfig, error) {
	if !validID.MatchString(id) {
		return BotConfig{}, fmt.Errorf("invalid bot id %q", id)
	}
	row := s.pool.QueryRow(context.Background(),
		`select id,name,coalesce(phone_number_id,''),model,disabled,system_prompt,templates,(access_token is not null),public_enabled,coalesce(whatsapp_number,''),coalesce(workspace_id::text,'')
		 from bots where id=$1 and workspace_id=$2`, id, wsID)
	cfg, err := scanBot(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return BotConfig{}, fmt.Errorf("bot %q not found", id)
	}
	return cfg, err
}

// SaveInWorkspace validates, persists a bot, and ties it to a workspace.
// On conflict the workspace_id is only set when the row had none (backfill path).
func (s *PostgresStore) SaveInWorkspace(cfg BotConfig, wsID string) (BotConfig, error) {
	if err := validateConfig(&cfg); err != nil {
		return BotConfig{}, err
	}
	tpl, err := json.Marshal(cfg.Templates)
	if err != nil {
		return BotConfig{}, err
	}
	var encToken string
	if cfg.AccessToken != "" {
		encToken, err = encryptSecret(cfg.AccessToken)
		if err != nil {
			return BotConfig{}, err
		}
	}
	_, err = s.pool.Exec(context.Background(),
		`insert into bots (id,name,phone_number_id,model,disabled,system_prompt,templates,access_token,public_enabled,whatsapp_number,workspace_id)
		 values ($1,$2,nullif($3,''),$4,$5,$6,$7,nullif($8,''),$9,nullif($10,''),$11)
		 on conflict (id) do update set
		   name=excluded.name, phone_number_id=excluded.phone_number_id,
		   model=excluded.model, disabled=excluded.disabled,
		   system_prompt=excluded.system_prompt, templates=excluded.templates,
		   access_token=coalesce(nullif($8,''), bots.access_token),
		   public_enabled=excluded.public_enabled,
		   whatsapp_number=nullif($10,''),
		   workspace_id=coalesce(bots.workspace_id, excluded.workspace_id)
		 where bots.workspace_id is null or bots.workspace_id = $11`,
		cfg.ID, cfg.Name, cfg.PhoneNumberID, cfg.Model, cfg.Disabled, cfg.SystemPrompt, tpl, encToken, cfg.PublicEnabled, cfg.WhatsAppNumber, wsID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return BotConfig{}, fmt.Errorf("phone_number_id %q already used by another bot", cfg.PhoneNumberID)
		}
		return BotConfig{}, err
	}
	if cfg.AccessToken != "" {
		cfg.WhatsAppConnected = true
	}
	cfg.AccessToken = ""
	return cfg, nil
}

// DeleteInWorkspace deletes a bot only when it belongs to the given workspace.
func (s *PostgresStore) DeleteInWorkspace(id, wsID string) error {
	if !validID.MatchString(id) {
		return fmt.Errorf("invalid bot id %q", id)
	}
	_, err := s.pool.Exec(context.Background(),
		`delete from bots where id=$1 and workspace_id=$2`, id, wsID)
	return err
}

// ── WorkspaceStore implementation ─────────────────────────────────────────────

func (s *PostgresStore) GetOrCreateWorkspace(ownerID string) (Workspace, error) {
	var ws Workspace
	err := s.pool.QueryRow(context.Background(), `
		insert into workspaces (owner_id, name, plan)
		values ($1, '', 'free_trial')
		on conflict (owner_id) do update set owner_id = excluded.owner_id
		returning id, owner_id, name, plan, created_at, updated_at
	`, ownerID).Scan(&ws.ID, &ws.OwnerID, &ws.Name, &ws.Plan, &ws.CreatedAt, &ws.UpdatedAt)
	return ws, err
}

func (s *PostgresStore) GetWorkspace(id string) (Workspace, error) {
	var ws Workspace
	err := s.pool.QueryRow(context.Background(),
		`select id, owner_id, name, plan, created_at, updated_at from workspaces where id=$1`, id).
		Scan(&ws.ID, &ws.OwnerID, &ws.Name, &ws.Plan, &ws.CreatedAt, &ws.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Workspace{}, fmt.Errorf("workspace %q not found", id)
	}
	return ws, err
}

func (s *PostgresStore) UpdateWorkspace(ws Workspace) (Workspace, error) {
	err := s.pool.QueryRow(context.Background(), `
		update workspaces set name=$2, plan=$3
		where id=$1
		returning id, owner_id, name, plan, created_at, updated_at
	`, ws.ID, ws.Name, ws.Plan).
		Scan(&ws.ID, &ws.OwnerID, &ws.Name, &ws.Plan, &ws.CreatedAt, &ws.UpdatedAt)
	return ws, err
}

func (s *PostgresStore) ListWorkspaces() ([]Workspace, error) {
	rows, err := s.pool.Query(context.Background(),
		`select id, owner_id, name, plan, created_at, updated_at from workspaces order by created_at desc`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Workspace
	for rows.Next() {
		var ws Workspace
		if err := rows.Scan(&ws.ID, &ws.OwnerID, &ws.Name, &ws.Plan, &ws.CreatedAt, &ws.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, ws)
	}
	return out, rows.Err()
}

// ── Admin workspace listing ───────────────────────────────────────────────────

// ListAdminWorkspaces returns all workspaces with their owner email, bots,
// and computed channel statuses. Used exclusively by the platform admin panel.
func (s *PostgresStore) ListAdminWorkspaces(ctx context.Context) ([]AdminWorkspaceDetail, error) {
	// 1. All workspaces + owner email.
	wsRows, err := s.pool.Query(ctx, `
		SELECT w.id, w.owner_id, u.email, w.name, w.plan, w.created_at
		FROM workspaces w
		JOIN auth.users u ON u.id = w.owner_id
		ORDER BY w.created_at DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("list workspaces: %w", err)
	}
	defer wsRows.Close()

	var details []AdminWorkspaceDetail
	wsIndex := map[string]int{} // workspace id → slice index
	for wsRows.Next() {
		var d AdminWorkspaceDetail
		if err := wsRows.Scan(&d.ID, &d.OwnerID, &d.OwnerEmail, &d.Name, &d.Plan, &d.CreatedAt); err != nil {
			return nil, err
		}
		d.WebsiteStatus = "not_connected" // updated below from website_config
		d.InstagramStatus = "coming_soon"
		d.MarketingStatus = "premium"
		wsIndex[d.ID] = len(details)
		details = append(details, d)
	}
	if err := wsRows.Err(); err != nil {
		return nil, err
	}

	// Website status per workspace (Website pillar is live): a published site →
	// "active", an unpublished draft → "draft", none → "not_connected".
	if siteRows, err := s.pool.Query(ctx, `select workspace_id::text, published from website_config`); err == nil {
		for siteRows.Next() {
			var wsid string
			var published bool
			if siteRows.Scan(&wsid, &published) == nil {
				if idx, ok := wsIndex[wsid]; ok {
					if published {
						details[idx].WebsiteStatus = "active"
					} else {
						details[idx].WebsiteStatus = "draft"
					}
				}
			}
		}
		siteRows.Close()
	}

	// 2. All bots (workspace_id included via scanBot).
	botRows, err := s.pool.Query(ctx,
		`select id,name,coalesce(phone_number_id,''),model,disabled,system_prompt,templates,(access_token is not null),public_enabled,coalesce(whatsapp_number,''),coalesce(workspace_id::text,'')
		 from bots order by id`)
	if err != nil {
		return nil, fmt.Errorf("list bots for workspaces: %w", err)
	}
	defer botRows.Close()

	for botRows.Next() {
		b, err := scanBot(botRows)
		if err != nil {
			return nil, err
		}
		idx, ok := wsIndex[b.WorkspaceID]
		if !ok {
			continue // bot not yet assigned to a workspace (pre-migration)
		}
		details[idx].Bots = append(details[idx].Bots, b)
	}
	if err := botRows.Err(); err != nil {
		return nil, err
	}

	// 3. Compute per-workspace counters + channel statuses.
	for i := range details {
		bots := details[i].Bots
		details[i].BotCount = len(bots)
		if details[i].Bots == nil {
			details[i].Bots = []BotConfig{}
		}

		hasActiveWA := false    // phone set AND bot not disabled
		hasConnectedWA := false // phone set (any state)
		activeCount := 0
		for _, b := range bots {
			if !b.Disabled {
				activeCount++
			}
			if b.PhoneNumberID != "" {
				hasConnectedWA = true
				if !b.Disabled {
					hasActiveWA = true
				}
			}
		}
		details[i].ActiveBotCount = activeCount

		switch {
		case hasActiveWA:
			details[i].WhatsAppStatus = "active"
		case hasConnectedWA:
			details[i].WhatsAppStatus = "inactive"
		default:
			details[i].WhatsAppStatus = "not_connected"
		}
	}

	return details, nil
}

// ── Workspace-scoped dashboard stats ─────────────────────────────────────────

// AggregateStatsByWorkspace returns totals + recent activity scoped to one workspace.
func (s *PostgresStore) AggregateStatsByWorkspace(wsID string) (DashboardStats, error) {
	ctx := context.Background()
	var st DashboardStats

	_ = s.pool.QueryRow(ctx,
		`select count(*), count(*) filter (where not disabled) from bots where workspace_id=$1`, wsID).
		Scan(&st.Bots, &st.ActiveBots)

	_ = s.pool.QueryRow(ctx,
		`select count(distinct (m.bot_id, m.wa_id))
		 from messages m join bots b on b.id=m.bot_id
		 where b.workspace_id=$1`, wsID).Scan(&st.Conversations)

	_ = s.pool.QueryRow(ctx,
		`select
		   count(*) filter (where e.kind='order'),
		   count(*) filter (where e.kind='enquiry'),
		   count(*) filter (where e.status='new')
		 from events e join bots b on b.id=e.bot_id
		 where b.workspace_id=$1`, wsID).
		Scan(&st.Orders, &st.Enquiries, &st.NeedsReply)

	// Commerce orders (storefront checkout — web + WhatsApp) for this workspace.
	// Counts ALL orders so the dashboard matches the /orders page exactly.
	_ = s.pool.QueryRow(ctx,
		`select count(*) from orders where workspace_id=$1`, wsID).Scan(&st.CommerceOrders)

	_ = s.pool.QueryRow(ctx,
		`select coalesce(sum(bu.tokens),0)
		 from bot_usage bu join bots b on b.id=bu.bot_id
		 where b.workspace_id=$1`, wsID).Scan(&st.Tokens)

	_ = s.pool.QueryRow(ctx,
		`select count(*) from products p join bots b on b.id=p.bot_id
		 where b.workspace_id=$1 and p.active`, wsID).Scan(&st.Products)

	st.Cost = float64(st.Tokens) / 1_000_000 * CostPerMillionTokens

	rows, err := s.pool.Query(ctx, `
		select m.bot_id, m.wa_id, max(m.created_at) as last_at,
		    (select body from messages m2 where m2.bot_id=m.bot_id and m2.wa_id=m.wa_id
		     order by created_at desc, id desc limit 1) as last_body,
		    exists(select 1 from events e where e.bot_id=m.bot_id and e.wa_id=m.wa_id and e.status='new') as needs_attention
		 from messages m
		 join bots b on b.id=m.bot_id
		 where b.workspace_id=$1
		 group by m.bot_id, m.wa_id
		 order by needs_attention desc, last_at desc
		 limit 10`, wsID)
	if err != nil {
		return st, nil
	}
	defer rows.Close()
	for rows.Next() {
		var rc RecentConversation
		var at time.Time
		if err := rows.Scan(&rc.BotID, &rc.WaID, &at, &rc.LastMessage, &rc.NeedsAttention); err != nil {
			continue
		}
		rc.LastAt = at.Format(time.RFC3339)
		st.Recent = append(st.Recent, rc)
	}
	return st, nil
}

// scanBot reads a row (from Query or QueryRow) into a BotConfig.
// The SELECT must produce columns in this exact order:
//
//	id, name, phone_number_id, model, disabled, system_prompt, templates,
//	whatsapp_connected (bool expr), public_enabled, whatsapp_number, workspace_id
func scanBot(row pgx.Row) (BotConfig, error) {
	var cfg BotConfig
	var tpl []byte
	if err := row.Scan(&cfg.ID, &cfg.Name, &cfg.PhoneNumberID, &cfg.Model, &cfg.Disabled,
		&cfg.SystemPrompt, &tpl, &cfg.WhatsAppConnected, &cfg.PublicEnabled, &cfg.WhatsAppNumber, &cfg.WorkspaceID); err != nil {
		return BotConfig{}, err
	}
	if len(tpl) > 0 {
		if err := json.Unmarshal(tpl, &cfg.Templates); err != nil {
			return BotConfig{}, fmt.Errorf("decode templates for %q: %w", cfg.ID, err)
		}
	}
	return cfg, nil
}

// --- ConvoLog (message persistence + inbound dedup) ---

// RecordInbound stores a user message; returns false if wa_message_id was
// already recorded (a Meta retry), so the caller skips re-processing.
func (s *PostgresStore) RecordInbound(botID, waID, body, waMessageID, channel string) bool {
	ctx := context.Background()
	if waMessageID != "" {
		tag, err := s.pool.Exec(ctx,
			`insert into messages (bot_id,wa_id,direction,body,wa_message_id,channel)
			 values ($1,$2,'in',$3,$4,$5) on conflict do nothing`,
			botID, waID, body, waMessageID, channel)
		if err != nil {
			return true // on error, don't drop the message
		}
		return tag.RowsAffected() == 1 // 0 => duplicate (conflict)
	}
	_, _ = s.pool.Exec(ctx,
		`insert into messages (bot_id,wa_id,direction,body,channel) values ($1,$2,'in',$3,$4)`,
		botID, waID, body, channel)
	return true
}

// RecordOutbound stores a message we sent, tagged with its wamid + initial
// status so delivery/read updates can be matched to it.
func (s *PostgresStore) RecordOutbound(botID, waID, body, waMessageID, channel string) {
	_, _ = s.pool.Exec(context.Background(),
		`insert into messages (bot_id,wa_id,direction,body,wa_message_id,status,channel)
		 values ($1,$2,'out',$3,nullif($4,''),'sent',$5)`,
		botID, waID, body, waMessageID, channel)
}

// ReservePublicSlot atomically increments today's public message count and
// returns the new value (so an over-cap request is rejected before the LLM).
func (s *PostgresStore) ReservePublicSlot(botID string) (int, error) {
	var n int
	err := s.pool.QueryRow(context.Background(),
		`insert into public_usage (bot_id,day,msgs) values ($1,current_date,1)
		 on conflict (bot_id,day) do update set msgs=public_usage.msgs+1
		 returning msgs`, botID).Scan(&n)
	return n, err
}

// AddPublicTokens adds today's public token usage (after the reply).
func (s *PostgresStore) AddPublicTokens(botID string, tokens int) {
	if tokens <= 0 {
		return
	}
	_, _ = s.pool.Exec(context.Background(),
		`update public_usage set tokens=tokens+$2 where bot_id=$1 and day=current_date`,
		botID, tokens)
}

// statusRank orders statuses so we never downgrade (e.g. a late "delivered"
// after "read" is ignored).
var statusRank = map[string]int{"sent": 1, "delivered": 2, "read": 3, "failed": 3}

// UpdateStatus advances the status of a sent message (matched by wamid),
// never moving backwards.
func (s *PostgresStore) UpdateStatus(waMessageID, status, reason string) {
	if waMessageID == "" || status == "" {
		return
	}
	_, _ = s.pool.Exec(context.Background(),
		`update messages set status=$2,
		   error_reason = case when $2='failed' then nullif($4,'') else error_reason end
		 where wa_message_id=$1 and direction='out'
		   and coalesce($3,0) >= coalesce((select case status
		        when 'sent' then 1 when 'delivered' then 2 when 'read' then 3 when 'failed' then 3 else 0 end), 0)`,
		waMessageID, status, statusRank[status], reason)
}

// Flag records an order/enquiry event for staff attention.
func (s *PostgresStore) Flag(botID, waID, kind, note string) {
	if kind != "order" {
		kind = "enquiry"
	}
	_, _ = s.pool.Exec(context.Background(),
		`insert into events (bot_id,wa_id,kind,summary) values ($1,$2,$3,$4)`,
		botID, waID, kind, note)
}

// SetHandled marks all open events for a conversation as handled.
func (s *PostgresStore) SetHandled(botID, waID string) {
	_, _ = s.pool.Exec(context.Background(),
		`update events set status='handled' where bot_id=$1 and wa_id=$2 and status='new'`,
		botID, waID)
}

// Events lists recent orders/enquiries for a bot (newest first).
func (s *PostgresStore) Events(botID string) ([]Event, error) {
	rows, err := s.pool.Query(context.Background(),
		`select id, wa_id, kind, summary, status, created_at from events
		 where bot_id=$1 order by (status='new') desc, created_at desc limit 200`, botID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var e Event
		var at time.Time
		if err := rows.Scan(&e.ID, &e.WaID, &e.Kind, &e.Summary, &e.Status, &at); err != nil {
			return nil, err
		}
		e.CreatedAt = at.Format(time.RFC3339)
		out = append(out, e)
	}
	return out, rows.Err()
}

// HandleEvent marks one event handled.
func (s *PostgresStore) HandleEvent(botID string, eventID int64) error {
	_, err := s.pool.Exec(context.Background(),
		`update events set status='handled' where bot_id=$1 and id=$2`, botID, eventID)
	return err
}

// Stats returns the dashboard overview counters (tokens added in a later phase).
func (s *PostgresStore) Stats(botID string) (BotStats, error) {
	var st BotStats
	ctx := context.Background()
	_ = s.pool.QueryRow(ctx,
		`select count(distinct wa_id) from messages where bot_id=$1`, botID).Scan(&st.Conversations)
	_ = s.pool.QueryRow(ctx,
		`select
		   count(*) filter (where kind='order'),
		   count(*) filter (where kind='enquiry'),
		   count(*) filter (where status='new')
		 from events where bot_id=$1`, botID).Scan(&st.Orders, &st.Enquiries, &st.NeedsReply)
	_ = s.pool.QueryRow(ctx,
		`select coalesce(tokens,0), coalesce(calls,0) from bot_usage where bot_id=$1`, botID).Scan(&st.Tokens, &st.Calls)
	st.Cost = float64(st.Tokens) / 1_000_000 * CostPerMillionTokens
	return st, nil
}

// AggregateStats returns platform-wide totals + recent activity for the main
// dashboard, in a handful of cheap queries.
func (s *PostgresStore) AggregateStats() (DashboardStats, error) {
	ctx := context.Background()
	var st DashboardStats
	_ = s.pool.QueryRow(ctx,
		`select count(*), count(*) filter (where not disabled) from bots`).Scan(&st.Bots, &st.ActiveBots)
	_ = s.pool.QueryRow(ctx,
		`select count(distinct (bot_id, wa_id)) from messages`).Scan(&st.Conversations)
	_ = s.pool.QueryRow(ctx,
		`select
		   count(*) filter (where kind='order'),
		   count(*) filter (where kind='enquiry'),
		   count(*) filter (where status='new')
		 from events`).Scan(&st.Orders, &st.Enquiries, &st.NeedsReply)
	_ = s.pool.QueryRow(ctx, `select count(*) from orders`).Scan(&st.CommerceOrders)
	_ = s.pool.QueryRow(ctx, `select coalesce(sum(tokens),0) from bot_usage`).Scan(&st.Tokens)
	_ = s.pool.QueryRow(ctx, `select count(*) from products where active`).Scan(&st.Products)
	st.Cost = float64(st.Tokens) / 1_000_000 * CostPerMillionTokens

	rows, err := s.pool.Query(ctx,
		`select m.bot_id, m.wa_id, max(m.created_at) as last_at,
		    (select body from messages m2 where m2.bot_id=m.bot_id and m2.wa_id=m.wa_id
		     order by created_at desc, id desc limit 1) as last_body,
		    exists(select 1 from events e where e.bot_id=m.bot_id and e.wa_id=m.wa_id and e.status='new') as needs_attention
		 from messages m
		 group by m.bot_id, m.wa_id
		 order by needs_attention desc, last_at desc
		 limit 10`)
	if err != nil {
		return st, nil // totals are still useful even if recent fails
	}
	defer rows.Close()
	for rows.Next() {
		var r RecentConversation
		var at time.Time
		if err := rows.Scan(&r.BotID, &r.WaID, &at, &r.LastMessage, &r.NeedsAttention); err != nil {
			continue
		}
		r.LastAt = at.Format(time.RFC3339)
		st.Recent = append(st.Recent, r)
	}
	return st, nil
}

// AddUsage increments the bot's token + call counters.
func (s *PostgresStore) AddUsage(botID string, tokens int) {
	_, _ = s.pool.Exec(context.Background(),
		`insert into bot_usage (bot_id,tokens,calls,updated_at) values ($1,$2,1,now())
		 on conflict (bot_id) do update set tokens=bot_usage.tokens+$2, calls=bot_usage.calls+1, updated_at=now()`,
		botID, tokens)
}

// History returns the most recent turns for (botID, waID), oldest first.
func (s *PostgresStore) History(botID, waID string) []llm.Message {
	rows, err := s.pool.Query(context.Background(),
		`select direction, body from (
		    select direction, body, created_at, id from messages
		    where bot_id=$1 and wa_id=$2 order by created_at desc, id desc limit $3
		 ) t order by created_at asc, id asc`,
		botID, waID, historyLimit)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []llm.Message
	for rows.Next() {
		var dir, body string
		if rows.Scan(&dir, &body) != nil {
			continue
		}
		role := llm.RoleUser
		if dir == "out" {
			role = llm.RoleAssistant
		}
		out = append(out, llm.Message{Role: role, Text: body})
	}
	return out
}

// Conversations lists each contact's thread for a bot (most recent first).
func (s *PostgresStore) Conversations(botID string) ([]ConversationSummary, error) {
	rows, err := s.pool.Query(context.Background(),
		`select m.wa_id, count(*) as cnt, max(m.created_at) as last_at,
		    (select body from messages m2 where m2.bot_id=$1 and m2.wa_id=m.wa_id
		     order by created_at desc, id desc limit 1) as last_body,
		    exists(select 1 from events e where e.bot_id=$1 and e.wa_id=m.wa_id and e.status='new') as needs_attention,
		    coalesce((select summary from events e where e.bot_id=$1 and e.wa_id=m.wa_id and e.status='new'
		              order by created_at desc limit 1),'') as note
		 from messages m where m.bot_id=$1
		 group by m.wa_id
		 order by needs_attention desc, last_at desc`, botID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ConversationSummary
	for rows.Next() {
		var c ConversationSummary
		var lastAt time.Time
		if err := rows.Scan(&c.WaID, &c.Count, &lastAt, &c.LastMessage, &c.NeedsAttention, &c.Note); err != nil {
			return nil, err
		}
		c.LastAt = lastAt.Format(time.RFC3339)
		out = append(out, c)
	}
	return out, rows.Err()
}

// ConversationMessages returns the full thread for one contact (oldest first).
func (s *PostgresStore) ConversationMessages(botID, waID string) ([]StoredMessage, error) {
	rows, err := s.pool.Query(context.Background(),
		`select direction, body, coalesce(status,''), coalesce(error_reason,''), created_at from messages
		 where bot_id=$1 and wa_id=$2 order by created_at asc, id asc limit 500`,
		botID, waID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StoredMessage
	for rows.Next() {
		var m StoredMessage
		var at time.Time
		if err := rows.Scan(&m.Direction, &m.Body, &m.Status, &m.ErrorReason, &at); err != nil {
			return nil, err
		}
		m.CreatedAt = at.Format(time.RFC3339)
		out = append(out, m)
	}
	return out, rows.Err()
}

// --- products ---

func (s *PostgresStore) ListProducts(botID string) ([]Product, error) {
	rows, err := s.pool.Query(context.Background(),
		`select id,name,description,price,image_url,buy_url,category,position,active,kind,images,details,mrp,stock,variants
		 from products where bot_id=$1 order by position, id`, botID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanProducts(rows)
}

func (s *PostgresStore) SaveProduct(botID string, p Product) (Product, error) {
	ctx := context.Background()
	if p.ID == 0 {
		err := s.pool.QueryRow(ctx,
			`insert into products (bot_id,name,description,price,image_url,buy_url,category,position,active,kind,images,details,mrp,stock,variants)
			 values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15) returning id`,
			botID, p.Name, p.Description, p.Price, p.ImageURL, p.BuyURL, p.Category, p.Position, p.Active, NormalizeKind(p.Kind), marshalImages(p.Images), p.Details, p.MRP, p.Stock, marshalVariants(p.Variants)).Scan(&p.ID)
		return p, err
	}
	_, err := s.pool.Exec(ctx,
		`update products set name=$3,description=$4,price=$5,image_url=$6,buy_url=$7,category=$8,position=$9,active=$10,kind=$11,images=$12,details=$13,mrp=$14,stock=$15,variants=$16
		 where bot_id=$1 and id=$2`,
		botID, p.ID, p.Name, p.Description, p.Price, p.ImageURL, p.BuyURL, p.Category, p.Position, p.Active, NormalizeKind(p.Kind), marshalImages(p.Images), p.Details, p.MRP, p.Stock, marshalVariants(p.Variants))
	return p, err
}

// scanProducts reads product rows in the column order:
// id,name,description,price,image_url,buy_url,category,position,active,kind,images,details,mrp,stock,variants
func scanProducts(rows pgx.Rows) ([]Product, error) {
	var out []Product
	for rows.Next() {
		var p Product
		var imgs, variants []byte
		if err := rows.Scan(&p.ID, &p.Name, &p.Description, &p.Price, &p.ImageURL, &p.BuyURL, &p.Category, &p.Position, &p.Active, &p.Kind, &imgs, &p.Details, &p.MRP, &p.Stock, &variants); err != nil {
			return nil, err
		}
		if len(imgs) > 0 {
			_ = json.Unmarshal(imgs, &p.Images)
		}
		if len(variants) > 0 {
			_ = json.Unmarshal(variants, &p.Variants)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// marshalImages serialises a product's gallery to JSONB ("[]" when empty).
func marshalImages(imgs []string) []byte {
	if len(imgs) == 0 {
		return []byte("[]")
	}
	b, err := json.Marshal(imgs)
	if err != nil {
		return []byte("[]")
	}
	return b
}

// marshalVariants serialises a product's option group to JSONB ("{}" when empty).
func marshalVariants(v VariantGroup) []byte {
	if len(v.Options) == 0 {
		return []byte("{}")
	}
	b, err := json.Marshal(v)
	if err != nil {
		return []byte("{}")
	}
	return b
}

func (s *PostgresStore) DeleteProduct(botID string, id int64) error {
	_, err := s.pool.Exec(context.Background(), `delete from products where bot_id=$1 and id=$2`, botID, id)
	return err
}

// ── Workspace-scoped products (the shared catalogue, Phase F.5) ──────────────

// ListProductsByWorkspace returns the workspace's shared catalogue. This is the
// source every channel (WhatsApp, Website, …) reads from.
func (s *PostgresStore) ListProductsByWorkspace(wsID string) ([]Product, error) {
	rows, err := s.pool.Query(context.Background(),
		`select id,name,description,price,image_url,buy_url,category,position,active,kind,images,details,mrp,stock,variants
		 from products where workspace_id=$1 order by position, id`, wsID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanProducts(rows)
}

// SaveProductInWorkspace inserts/updates a product in the workspace catalogue.
// Workspace-owned rows carry no bot_id (it stays NULL).
func (s *PostgresStore) SaveProductInWorkspace(wsID string, p Product) (Product, error) {
	ctx := context.Background()
	if p.ID == 0 {
		err := s.pool.QueryRow(ctx,
			`insert into products (workspace_id,name,description,price,image_url,buy_url,category,position,active,kind,images,details,mrp,stock,variants)
			 values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15) returning id`,
			wsID, p.Name, p.Description, p.Price, p.ImageURL, p.BuyURL, p.Category, p.Position, p.Active, NormalizeKind(p.Kind), marshalImages(p.Images), p.Details, p.MRP, p.Stock, marshalVariants(p.Variants)).Scan(&p.ID)
		return p, err
	}
	// Scope the update to the workspace so user B can never edit user A's product.
	tag, err := s.pool.Exec(ctx,
		`update products set name=$3,description=$4,price=$5,image_url=$6,buy_url=$7,category=$8,position=$9,active=$10,kind=$11,images=$12,details=$13,mrp=$14,stock=$15,variants=$16
		 where workspace_id=$1 and id=$2`,
		wsID, p.ID, p.Name, p.Description, p.Price, p.ImageURL, p.BuyURL, p.Category, p.Position, p.Active, NormalizeKind(p.Kind), marshalImages(p.Images), p.Details, p.MRP, p.Stock, marshalVariants(p.Variants))
	if err != nil {
		return Product{}, err
	}
	if tag.RowsAffected() == 0 {
		return Product{}, ErrNotFound // not in this workspace → fail closed
	}
	return p, nil
}

// DeleteProductInWorkspace removes a product only when it belongs to the workspace.
func (s *PostgresStore) DeleteProductInWorkspace(wsID string, id int64) error {
	tag, err := s.pool.Exec(context.Background(),
		`delete from products where workspace_id=$1 and id=$2`, wsID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound // not in this workspace → fail closed
	}
	return nil
}

// ReplaceProductsInWorkspace swaps the workspace's whole catalogue (used when
// seeding from AI generation).
func (s *PostgresStore) ReplaceProductsInWorkspace(wsID string, ps []Product) error {
	ctx := context.Background()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `delete from products where workspace_id=$1`, wsID); err != nil {
		return err
	}
	for i, p := range ps {
		if _, err := tx.Exec(ctx,
			`insert into products (workspace_id,name,description,price,image_url,buy_url,category,position,active,kind,images,details,mrp,stock,variants)
			 values ($1,$2,$3,$4,$5,$6,$7,$8,true,$9,$10,$11,$12,$13,$14)`,
			wsID, p.Name, p.Description, p.Price, p.ImageURL, p.BuyURL, p.Category, i, NormalizeKind(p.Kind), marshalImages(p.Images), p.Details, p.MRP, p.Stock, marshalVariants(p.Variants)); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// ReplaceProducts swaps a bot's whole product set (used when seeding from AI generation).
// ── Platform admin — read from auth.users directly (same Supabase project) ──

// AuthUser is a view of a Supabase auth.users row for the admin panel.
type AuthUser struct {
	ID           string     `json:"id"`
	Email        string     `json:"email"`
	CreatedAt    time.Time  `json:"created_at"`
	LastSignInAt *time.Time `json:"last_sign_in_at,omitempty"`
	Plan         string     `json:"plan"`
	Notes        string     `json:"notes"`
	WorkspaceID  string     `json:"workspace_id,omitempty"` // set once 0006 migration has run
}

// ListAuthUsers returns all rows from auth.users joined with workspaces.
// Plan is read from workspaces.plan when available (source of truth after 0006),
// falling back to raw_user_meta_data for users without a workspace yet.
func (s *PostgresStore) ListAuthUsers(ctx context.Context) ([]AuthUser, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT u.id::text, u.email,
		       u.created_at, u.last_sign_in_at,
		       coalesce(w.plan, u.raw_user_meta_data->>'plan', '')  AS plan,
		       coalesce(u.raw_user_meta_data->>'notes', '')          AS notes,
		       coalesce(w.id::text, '')                              AS workspace_id
		FROM auth.users u
		LEFT JOIN public.workspaces w ON w.owner_id = u.id::uuid
		ORDER BY u.created_at DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("list auth users: %w", err)
	}
	defer rows.Close()

	var users []AuthUser
	for rows.Next() {
		var u AuthUser
		if err := rows.Scan(&u.ID, &u.Email, &u.CreatedAt, &u.LastSignInAt, &u.Plan, &u.Notes, &u.WorkspaceID); err != nil {
			return nil, err
		}
		if u.Plan == "" {
			u.Plan = "Free Trial"
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

// UpdateAuthUserPlan writes plan to workspaces.plan (source of truth after
// migration 0006) and keeps raw_user_meta_data in sync as a fallback for the
// 2-week transition period (per open question 3 in WORKSPACE_PLAN.md).
func (s *PostgresStore) UpdateAuthUserPlan(ctx context.Context, uid, plan, notes string) error {
	// Keep raw_user_meta_data in sync (fallback during transition).
	meta, _ := json.Marshal(map[string]string{"plan": plan, "notes": notes})
	if _, err := s.pool.Exec(ctx, `
		UPDATE auth.users
		SET raw_user_meta_data = raw_user_meta_data || $1::jsonb
		WHERE id = $2::uuid
	`, string(meta), uid); err != nil {
		return err
	}
	// Update workspaces.plan (primary source of truth).
	_, err := s.pool.Exec(ctx,
		`UPDATE workspaces SET plan=$2 WHERE owner_id=$1::uuid`, uid, plan)
	return err
}

func (s *PostgresStore) ReplaceProducts(botID string, ps []Product) error {
	ctx := context.Background()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `delete from products where bot_id=$1`, botID); err != nil {
		return err
	}
	for i, p := range ps {
		if _, err := tx.Exec(ctx,
			`insert into products (bot_id,name,description,price,image_url,buy_url,category,position,active,kind,images,details,mrp,stock,variants)
			 values ($1,$2,$3,$4,$5,$6,$7,$8,true,$9,$10,$11,$12,$13,$14)`,
			botID, p.Name, p.Description, p.Price, p.ImageURL, p.BuyURL, p.Category, i, NormalizeKind(p.Kind), marshalImages(p.Images), p.Details, p.MRP, p.Stock, marshalVariants(p.Variants)); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
