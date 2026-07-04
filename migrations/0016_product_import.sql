-- 0016_product_import.sql — Website v4 (development website-v4, ticket S1):
-- product-import provenance columns + the import_jobs pipeline table
-- (WEBSITE_V4_PLAN §7.1–7.2, PRODUCT_IMPORT_RESEARCH §6 + §7 risk 5).
--
-- NUMBERING NOTE (S1 housekeeping, resolved 2026-07-04): two existing files share
-- number 0006 (0006_delivery_accounts.sql, 0006_marketing_automations.sql). The
-- runner (migrations/embed.go All() + PostgresStore.Migrate) orders by FULL
-- FILENAME via sort.Strings and tracks each file by name+sha256 in
-- schema_migrations, so both 0006 files are individually recorded and their
-- relative order ('d' < 'm') is deterministic and name-stable. Verified against
-- the live DB 2026-07-04: both present in schema_migrations. Renaming either
-- would change its identity → it would RE-RUN on next boot (harmless — idempotent)
-- and orphan its old schema_migrations row, for zero functional gain. They stay.
-- Convention from here: unique, monotonic numbers; 0016 (this file) and 0017 are
-- the next free numbers after 0015_instagram.sql.
--
-- Additive + idempotent (add-column/create-if-not-exists; the one named CHECK is
-- added via drop-then-add): safe to re-run on the populated live DB. No existing
-- row is touched — the new products columns are nullable, so hand-created rows
-- (source_* = null) are entirely unaffected.

-- 1. products: import provenance. Null on every hand-created row; set together by
--    importers. This is the idempotent re-import key (research §7 risk 5): re-running
--    an import UPSERTS instead of duplicating, keyed on the source's stable id.
alter table products add column if not exists source_platform text;  -- 'shopify' | 'woocommerce' | 'csv' | ... (Go-validated, open set)
alter table products add column if not exists source_id       text;  -- the platform-scoped stable id (e.g. Shopify product id/handle)
alter table products add column if not exists source_url      text;  -- the product's page at the source (retry/debug/provenance)

-- One imported row per (workspace, platform, source id). PARTIAL so the unlimited
-- hand-created rows (source_id null) stay unconstrained. Backend upserts MUST use
-- the matching inference clause:
--   insert ... on conflict (workspace_id, source_platform, source_id)
--               where source_id is not null do update ...
create unique index if not exists products_ws_source_uniq
    on products (workspace_id, source_platform, source_id)
    where source_id is not null;

-- Guard the key's integrity: a source_id without a source_platform would dodge the
-- unique index (nulls never match in a btree key) and silently re-duplicate on the
-- next import. Importers write BOTH or NEITHER. Existing rows all have source_id
-- null, so adding this validates instantly; drop-then-add keeps the file re-runnable.
alter table products drop constraint if exists products_source_pair_check;
alter table products add constraint products_source_pair_check
    check (source_id is null or source_platform is not null);

-- MONEY CONVENTION (documented per WEBSITE_V4_PLAN §7.1 — deliberately NOT redesigned
-- in this program): products.price and products.mrp are DISPLAY TEXT (e.g. '₹1,799'),
-- not numeric. Importers must parse source money DETERMINISTICALLY into integer paise
-- internally (strip currency symbols/commas; never float math), detect currency from
-- the source's JSON-LD/OG priceCurrency and BLOCK non-INR behind an explicit user
-- decision (research §7 risk 2 — never auto-convert FX), then FORMAT paise → the
-- display string only at write time. The same rule applies to per-variant price
-- overrides inside the variants jsonb. Orders — the money-critical path — already
-- store integer paise and are untouched here.

-- 2. import_jobs — one row per import run (async job + progress polling + resumable
--    checkpoint + preview-before-commit, research §5 pipeline).
--    STATUS gets a DB CHECK deliberately (unlike the 0014/0015 "Go-validated"
--    convention): it is a CLOSED, plan-locked state machine that polling + resume
--    logic key on — a stray value strands a job invisibly. `source` stays an OPEN
--    Go-validated set so a new importer never needs a migration. Extending status
--    later = a new migration: drop constraint import_jobs_status_check, re-add with
--    the wider set.
create table if not exists import_jobs (
    id           uuid        primary key default gen_random_uuid(),
    workspace_id uuid        not null references workspaces(id) on delete cascade,
    source       text        not null,                -- 'shopify' | 'csv' | 'woocommerce' | ... (Go-validated)
    source_url   text,                                -- null for file uploads (CSV path)
    status       text        not null default 'pending'
                 constraint import_jobs_status_check
                 check (status in ('pending','fetching','preview_ready','importing','done','failed')),
    total        int         not null default 0,      -- products discovered at the source
    imported     int         not null default 0,      -- rows upserted so far
    failed       int         not null default 0,      -- rows skipped/errored (never blocks the rest)
    warnings     jsonb       not null default '[]'::jsonb, -- [{code,message,...}] preview warnings (variant squash, currency, truncation)
    checkpoint   int         not null default 0,      -- last fully-imported source page; resume point (0 = none). 'checkpoint' is an UNRESERVED keyword — verified fine unquoted on PG 17
    preview      jsonb,                               -- normalized preview payload; null until preview_ready
    error        text        not null default '',     -- terminal failure reason when status='failed'
    created_at   timestamptz not null default now(),
    updated_at   timestamptz not null default now()
);
-- Job history/list + "latest job" lookups per workspace.
create index if not exists import_jobs_ws_created_idx
    on import_jobs (workspace_id, created_at desc);
drop trigger if exists import_jobs_set_updated_at on import_jobs;
create trigger import_jobs_set_updated_at before update on import_jobs
    for each row execute function set_updated_at();
