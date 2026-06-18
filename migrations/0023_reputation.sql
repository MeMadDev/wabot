-- 0023_reputation.sql — Reviews pillar: Google reputation collection via QR.
-- Additive + idempotent (safe to re-run on the live Supabase DB). Mirrored in
-- internal/bot/postgres.go schemaSQL (R1: one schema source).
--
-- NOTE: distinct from the existing `reviews` table (migration 0019), which holds
-- on-storefront PRODUCT ratings. This pillar is GOOGLE business reputation and is
-- product-agnostic — hence the `reputation_*` prefix and a separate Go package.

-- Per-workspace configuration (one row per workspace). The owner connects their
-- Google listing here; a platform admin can override any field per client.
create table if not exists reputation_config (
    workspace_id        uuid        primary key references workspaces(id) on delete cascade,
    connector           text        not null default 'manual',  -- manual | google_oauth (future)
    place_id            text        not null default '',         -- Google Place ID (not secret)
    review_url          text        not null default '',         -- pasted review link OR derived from place_id
    business_name       text        not null default '',         -- shown on the landing page (falls back to workspace name)
    category            text        not null default '',         -- e.g. "salon" — feeds the AI prompt
    intercept_threshold int         not null default 4 check (intercept_threshold between 1 and 5),
    enabled             boolean     not null default false,       -- landing page live / QR active
    show_on_website     boolean     not null default false,       -- surface approved reviews on the storefront
    oauth_token_enc     text        not null default '',          -- reserved for OAuth phase (AES-256-GCM)
    oauth_refresh_enc   text        not null default '',          -- reserved for OAuth phase
    scans               bigint      not null default 0,           -- QR/page-open counter (cheap metric)
    updated_at          timestamptz not null default now()
);

-- Every rating submission. route='google' (>= threshold) or 'feedback' (< threshold).
-- Powers metrics, the private feedback inbox, and (opt-in) storefront testimonials.
create table if not exists reputation_responses (
    id           uuid        primary key default gen_random_uuid(),
    workspace_id uuid        not null references workspaces(id) on delete cascade,
    rating       int         not null check (rating between 1 and 5),
    route        text        not null,                            -- google | feedback
    review_text  text        not null default '',                 -- high-star text (for website testimonials)
    feedback     text        not null default '',                 -- low-star private message
    contact      text        not null default '',                 -- optional phone/email left by the customer
    approved     boolean     not null default false,              -- owner-approved to show on the website
    handled      boolean     not null default false,              -- low-star feedback actioned by staff
    created_at   timestamptz not null default now()
);
create index if not exists reputation_responses_ws_idx
    on reputation_responses (workspace_id, created_at desc);
