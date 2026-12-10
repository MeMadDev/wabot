# Mode separation: schema spec (db-architect)

Dev `mode-separation`, ticket `bfe84e8c`, scope stage, 2026-12-10. This is the schema half; the
product and sequencing half is `docs/plans/MODE_SEPARATION_PLAN.md` (pm-tech-lead). Draft SQL
is in §9. No migration file exists yet: **0062** is ours (0061 is `0061_order_paid_at.sql`: `orders.paid_at timestamptz`, `orders.paid_via text`, a counter bill settled later; existing orders columns, no interaction with this spec). Reserve 0062 (expand) and 0063 (contract) in `docs/kb/STATE.md` before the files are written.

## 0. Assumptions (reconcile these with the PLAN)

| # | Assumption | If the PLAN says otherwise |
|---|---|---|
| A1 | `workspaces.vertical` stays the **active mode**. Nothing in this migration stores "modes this owner owns". That set comes later, from entitlements (`workspace_products.sku`) or a small `workspace_verticals` table. | Add that table in its own migration. It does not change anything below. |
| A2 | **Backfill = each row inherits its workspace's current vertical**, not a flat `''`. For the 7 general workspaces this is the same as "all general". For the 1 pet_shop test workspace, its bot, catalogue, counter bills and reminders stay visible in pet mode. A flat `''` would hide them in pet mode and show them in general. | Flat `''` is a one-line change (drop the `update` in §9 step 2). I recommend against it. |
| A3 | **The customer is one person per workspace** (ADR 0001, phone-first spine). Modes get a membership row, not a second profile. STOP / opt-out and consent stay workspace-wide. | If the founder wants a pet customer and a general customer with the same phone to be two people, that is a new identity island and needs its own ADR. |
| A4 | A bot belongs to **one mode for life**. Switching mode never moves a bot, a number or a row. | — |
| A5 | **Write paths take the mode from the owner of the write.** Webhook and inbound paths use the **bot's** `vertical`. CRM requests use the **workspace's active** `vertical`, read at request time. The webhook path never reads `workspaces.vertical`, because the owner may have toggled while customers keep messaging the other mode's number. | — |
| A6 | Website / storefront, Reviews, Instagram and the WooCommerce/Shiprocket connectors are **general-mode only** for now. Their writes stamp `''`. | Each would need its own mode column (website_config is 1 per workspace today). |
| A7 | Prod counts from the ticket: 8 workspaces, 7 general (7 bots, 2 bound), 1 pet (1 bot, 0 bound). I could not check prod (no Supabase access by rule). Whether any workspace has more than one bot is **unverified**; see §3. | — |

## 1. Column choice

`vertical text not null default ''` on every per-mode table. It has the same name, type and
values as `workspaces.vertical` (0050), so `where x.vertical = w.vertical` reads naturally and the
Go type `bot.Vertical*` is reused. I rejected `mode`: a second word for the same thing would
drift. I also rejected a nullable column meaning "all modes": nothing is shared across modes by
design, so NULL would only hide bugs.

`default ''` exists only for the **expand** step. During a Render deploy the old instance keeps
serving while the new one migrates, and old code inserts without the column, so its rows land in
general (proved in §8). The contract step (§6) drops the default on the main write tables so
that a forgotten insert path fails loudly instead of quietly filing pet data under general.

## 2. Table inventory (every `workspace_id` or `bot_id` table in `migrations/`)

**Per mode: gets `vertical` in 0062**

| Table | Created in | Why |
|---|---|---|
| `bots` | 0001 | One bot per mode. Every chat, lead and usage table hangs off `bot_id`. |
| `products` | 0001 (+0016, 0038) | Each mode has its own catalogue. |
| `categories` | 0001 | Category list per catalogue. The name is unique per mode (§3). |
| `orders` | 0001 | Counter bills (pet) vs storefront/WhatsApp orders (general). Workspace-only key today. |
| `marketing_campaigns` | 0004 | A broadcast goes out from one mode's bot or number, to that mode's audience. |
| `marketing_templates` | 0003 | Templates are listed per mode (the pet receipt pack vs general). Name uniqueness stays workspace-wide (§3). |
| `scheduled_messages` | 0053 | Pet-only today, but clinic reminders use the same table. The worker must send from **that mode's** number (today `scheduler/sender.go:55` takes `MarketingCreds(wsID)` = whichever bot was updated last). |
| `import_jobs` | 0016 | An import targets one mode's catalogue. |
| `business_briefs`, `recommendations` | 0012 | The Brain snapshot reads orders, products and events, which become per mode, so a brief belongs to a mode or the pet brief shows in general. Optional: drop these two if the PLAN keeps the Brain general-only. They cost nothing either way. |

**Derived via `bot_id` (no column; join `bots` and filter `b.vertical`)**

`messages`, `events`, `conversation_state`, `bot_usage`, `public_usage`, `bot_knowledge`,
`unanswered_questions` (both also carry `workspace_id`, but `bot_id` is NOT NULL and is the real
owner). Leads (`events`) and chats (`messages`) therefore split by mode with no data change.

**Derived via another parent**

`marketing_campaign_sends` (campaign_id), `order_notifications` (order_id), `reviews` (product_id),
`subjects` (pet by `kind`; clinic would be `kind='patient'`), `customer_identities` (profile).

**Customer spine: workspace-wide identity plus a new mode membership table**

`customer_profiles` (0010/0015) keeps unique `(workspace_id, phone_normalized)`. A new table,
`customer_profile_verticals (customer_profile_id, vertical)`, records which modes a person is a
customer of. The FK is `(workspace_id, customer_profile_id)` → `customer_profiles (workspace_id, id)`
(the 0051 unique index) with `ON DELETE CASCADE`. Its write rule: any path that creates or
touches a profile **in a mode** upserts the membership (inbound message → bot's mode; counter
bill → pet; CSV import → active mode). The rollups on `customer_profiles` (`orders_count`,
`total_spent_paise`, `channels`) stay workspace-wide. Per-mode lists compute them from `orders`
filtered by mode, the way `customers_spine.go:30-36` already does with subqueries.

Alternative, rejected: derive membership from activity (messages via bot, orders.vertical,
subjects). A CSV-imported contact with no activity would belong to no mode, and every list query
would need a 3-way `exists`.

**Workspace-wide: no column (one business, one bill, one legal identity)**

`workspaces`, `workspace_products`, `billing_events`, `billing_intents`, `message_packs`,
`whatsapp_usage`, `whatsapp_usage_daily`, `ai_usage` (the quota is per workspace or plan),
`payment_accounts`, `delivery_accounts`, `platform_connections`, `website_config`,
`website_versions`, `customers`, `customer_addresses` (storefront accounts, general), `reputation_*`,
`instagram_connections`, `instagram_comment_funnels`, `activation_events`,
`workspace_intel_agents`, `marketing_contacts` (holds opt-in and STOP, which must stop **every**
mode: the legally safe side), `contact_consents` (consent is given to the business; when clinic
lands, namespace the category, e.g. `clinic.reminders`, or add `vertical` to the PK then),
`workspace_send_windows` (shop hours), `trial_requests` (already keyed by `sku`). Global or admin
tables: `verticals` (new), `product_pricing`, `intel_agents`, `admin_tasks`, `developments`,
`dev_tickets`, `dev_ticket_comments`, logs.

**Deferred: needs a primary-key change, so do it only when a second mode needs it**

`marketing_automations`, PK `(workspace_id, event)` (0006). Order-lifecycle automations are a
general-mode feature today. Moving the PK to `(workspace_id, vertical, event)` breaks the old
code's `ON CONFLICT (workspace_id, event)` during the deploy window, so it needs its own
expand/contract pair. Until then, code must not fire general automations for pet counter bills.
Check this in review.

## 3. Constraints and uniqueness

| Rule | Decision |
|---|---|
| `bots_phone_number_id_uniq` (global, partial) | **Unchanged.** One number = one bot = one mode. |
| At most one bot per (workspace, mode) | **Recommended, enforced in 0063, not 0062.** Nothing in code limits bots per workspace today: `saveBot` (`internal/httpapi/admin.go:1132+`) has no count check, and the CRM picks one with `primaryBot()` = first non-disabled (`web/lib/api.ts:154`). Prod data is unverified (A7). A unique index that meets a duplicate fails the migration, and so the boot. Verify first: `select workspace_id, vertical, count(*) from bots where not self_serve group by 1,2 having count(*) > 1;` must return 0 rows, then 0063 adds `create unique index bots_one_per_mode_uq on bots (workspace_id, vertical) where not self_serve`. |
| `categories (workspace_id, lower(name))` | **Widen** to `(workspace_id, vertical, lower(name))`. Expand: 0062 adds the new unique and **keeps the old one**. `categories.go:68` targets the old one in `ON CONFLICT`, and old code during the deploy window still needs it. Contract (0063): drop `categories_ws_name_uniq` after the code targets the new index. Until 0063, the same name in two modes is still refused (§8 shows it). This is acceptable because no workspace has two modes yet. |
| `products_ws_source_uniq` (0016), `products_external_uid_idx` (0038), `orders_external_uid_idx` (0039) | **Leave as is.** Importers and connectors are general-only (A6), and `ON CONFLICT` targets in `postgres.go:1158`, `import_store.go:200` and `external_orders.go:57` depend on them. Widen them only if a per-mode import is ever wanted, with the same expand/contract pattern. |
| `orders_idempotency_uq (workspace_id, idempotency_key)` (0057) | **Leave.** Keys are client UUIDs, and workspace-wide is stricter, which is safe. |
| `orders_payment_ref_uniq` (global) | Leave. |
| `marketing_templates (workspace_id, name)` | **Leave.** Meta names are unique per WABA, and two modes may share one WABA, so workspace-wide is the safe superset. |
| `customer_profiles (workspace_id, phone_normalized)` | **Leave** (A3). |
| Allowed `vertical` values | **Lookup table `verticals(key)` + FK** on `workspaces.vertical` and every new column. It replaces `workspaces_vertical_check` from 0050. Why it beats copying the CHECK: there would be ~11 columns, and with CHECKs, adding `clinic` would mean dropping and re-adding 11 constraints. With the table it is one `insert into verticals`. A typo still fails at write time (§8: `petshop` refused on products and workspaces). The Go mirror `bot.IsKnownVertical` stays. Considered and rejected: a domain type, because I am not sure how pgx scans domain OIDs and it was not worth the risk. |
| `bots.vertical` immutability (A4) | Code rule: no `update bots set vertical`. A trigger is possible but not proposed. Review it in code-review. |

## 4. Backfill and idempotency

- **One-shot by construction.** For each table the `add column` and the backfill `update` sit in
  one `DO` block, and they run only if the column does not exist yet. `customer_profile_verticals`
  is created and filled only if `to_regclass` is NULL. A re-run (an edited file re-runs on the
  next boot, CLAUDE.md "migrations/") is a no-op for data. It can never re-stamp rows after owners
  start toggling. §8 checks this: the workspace was flipped, the file re-applied, and the bots did
  not move.
- **Cost.** `add column ... default ''` is metadata-only (PG 11+ fast default), so there is no
  table rewrite. The backfill updates only rows in workspaces whose vertical is not `''`: today
  that is the one test workspace. The inline FK validates existing rows with one scan per table,
  which is small at current volume.
- **`lock_timeout = '5s'`** (`SET LOCAL`, as in 0050). It fails fast instead of queueing live
  traffic, and the next boot retries.
- The file runs as one implicit transaction (`Migrate` sends it as a single simple-protocol
  `Exec`, `internal/bot/postgres.go:84`), so a failure leaves nothing half-applied.
- Never edit 0043/0044/0050. This is a new file.
- Side effect: the backfill `update` fires the `set_updated_at` triggers on `bots`, `products` and
  `orders`, so the pet test workspace's rows get a fresh `updated_at`. That is harmless (test data).

## 5. Query impact: what must add the mode filter

Rule: **CRM list and count queries filter by the active mode. Webhook and inbound queries filter by
the bot's mode. `bot_id`-keyed queries are already correct** once the caller has the right bot.

| Where | Today | Change | Index |
|---|---|---|---|
| `bot/postgres.go:203-207` `ListByWorkspace` | `where workspace_id=$1` | add `and vertical=$2` (or a new `BotForMode`). The callers then stop guessing: `httpapi/embedded_signup.go:161`, `assistant.go:125,177`, `instagram_webhook.go:251` (→ `''`), `intel_exec.go:126`, `orders.go:671`, `bot/backfill.go:97` | `bots_ws_vertical_idx` |
| `bot/postgres.go:521, 531-546, 553-556, 563-578` `AggregateStatsByWorkspace` | `b.workspace_id=$1` joins | add `and b.vertical=$2` to every bots join; `orders` (`:549`) and `products` (`:559`) add `and vertical=$2` | bots idx, `orders_ws_vertical_created_idx`, `products_ws_vertical_pos_idx` |
| `bot/postgres.go:1135-1138` `ListProductsByWorkspace` + insert/update/delete `:1156-1199` | workspace only | add vertical to read + write. Callers: `processor.go:814-824` `loadCatalogue` must pass **`b.Vertical`** (A5); website `httpapi/website.go:691,867`, `reviews.go:31`, `reputation.go:322` → `''`; `petshop_bills.go:161` → `pet_shop`; `admin.go:290,349`, `orders.go:120`, `assistant.go:263` → active mode | `products_ws_vertical_pos_idx` |
| `bot/categories.go:41, 66-68, 87-123` | workspace only | add vertical everywhere, including the rename/delete cascades onto `products.category` (`:97, :123`); switch `ON CONFLICT` to `(workspace_id, vertical, lower(name))` | `categories_ws_vertical_*` |
| `bot/orders.go:209` (insert), `:264` list, `:282` get | workspace only | insert stamps the mode; the list filters by it. `counter_bill_store.go:139` stamps `pet_shop`, `:222` product lookup adds `vertical`; `external_orders.go:52` and storefront → `''`; event→order (`event_order.go`) → the bot's mode | `orders_ws_vertical_*` |
| `bot/marketing_store.go:28-34` `MarketingCreds` | "latest updated bot with a number" | **take a vertical.** With two bound bots this picks a random mode's number. Callers: `scheduler/sender.go:55` (use `scheduled_messages.vertical`), `httpapi/marketing.go:238,432,474,763,889,953`, `automation_drafts.go:89`, `order_lifecycle.go:134` | bots idx |
| `bot/marketing_campaign_store.go:48,66`; `marketing_store.go:328,347,362` | workspace only | add vertical | campaigns / templates idx |
| `bot/customers_spine.go:37`, `pet_parents_store.go` list, `intel_store.go:298-318`, `marketing_segment_store.go:58-73` | `cp.workspace_id=$1` | `join customer_profile_verticals cpv on cpv.customer_profile_id=cp.id and cpv.vertical=$2`; order/event subqueries add the mode | `customer_profile_verticals_list_idx` |
| `bot/metrics.go:24` (`needsReplySQL`), `event_order.go:47,77,85,130`, `intel_store.go:276-290` | `events e join bots b` | add `b.vertical=$n` | bots idx + existing `events_bot_status` |
| `bot/intel_snapshot.go:67,76-78,120-133,200,290-383,402-406,434` | workspace only | the whole snapshot takes a mode; `:200` picks the bot by `(workspace, vertical)` | as above |
| `bot/knowledge_store.go` unanswered list (`unanswered_questions_ws_idx`) | `workspace_id` | join bots on the mode, or list by the mode's `bot_id` (better: uses `unanswered_questions_open_uq`) | existing |
| `bot/vertical_rules.go:43` `verticalFor` | **workspace** vertical (cached) | use **`b.Vertical`**: the pet safety rules must follow the bot, not the toggle | — |
| `bot/quota_store.go:262` `UnlivenedConnectedBots` | per workspace plan | unchanged (plan is workspace-wide); revisit if Pets is billed as its own sku gate | — |

Not affected: webhook routing by `phone_number_id`, message dedup, delivery status by wamid,
the scheduler claim (`scheduled_messages_claim_idx` on `due_at`), billing and quota.

At current volume (8 workspaces) every one of these is sub-millisecond with or without the new
indexes. The indexes are there for 100 to 1,000 businesses. The planner uses them when seq-scan
is not cheaper (§8 `explain`).

## 6. Contract step (0063, after the code ships and is verified)

1. Verify: `select count(*) from products where vertical='' and workspace_id in (select id from workspaces where vertical<>'')`.
   Do the same for `orders`, `bots` and `scheduled_messages`. These are rows written by old code
   during the deploy window. Fix them by hand if any exist (pet test account only).
2. Verify the one-bot-per-mode query (§3). Then add `bots_one_per_mode_uq`.
3. `drop index if exists categories_ws_name_uniq;` (only after `categories.go` targets the new index).
4. Drop the indexes the new ones supersede: `bots_workspace_idx`, `products_workspace_idx`,
   `categories_ws_pos`. **Keep** `orders_workspace_idx` (admin/customer cross-mode reads use it).
5. `alter table {bots, products, categories, orders, scheduled_messages, marketing_campaigns} alter column vertical drop default;`
   This must come only after a grep confirms every insert names the column, `FileStore` and
   `cmd/syncbots` included. Otherwise boots and seeds break.

## 7. Rollback

- **0062 is additive.** Rolling back = redeploy the previous code. Old code ignores the new
  columns and the table, and its inserts get `default ''`. The old category unique index is still
  in place, so old `ON CONFLICT` targets work. Nothing needs to run on the database.
- **Full schema reversal** (manual SQL, never a migration, only while no workspace uses two
  modes, because it loses the mode stamps):
  `drop table customer_profile_verticals;`, then for each §2 table `alter table X drop column vertical;`
  (the column FKs go with it), then `alter table workspaces drop constraint workspaces_vertical_fk;
  alter table workspaces add constraint workspaces_vertical_check check (vertical in ('', 'pet_shop'));
  drop table verticals;`. Remove the `0062` row from `schema_migrations`.
- **0063** drops the default and the old unique. Rolling back past it requires re-adding them
  (`alter column vertical set default ''`; recreate `categories_ws_name_uniq`, which fails if two
  modes now share a category name).

## 8. Test plan and the dry run already done

**Done for this spec (2026-12-10).** I created a fresh database `ss_modesep_41600` in the shared
`ss-testpg` container and applied all 56 files in `migrations/` in sorted order, each with
`psql -1` (single transaction, like `Migrate`), including the uncommitted 0060. I seeded one general
workspace and one pet_shop workspace (a bot, product, category, order and profile each, plus one
pet reminder), then applied the §9 draft **twice**. Results:

- Both applies exit 0. The second apply only prints `already exists, skipping` notices.
- Backfill: `gen-bot`, `Saree`, the general `Food`, the `web` order and the general profile
  membership → `''`. `pet-bot`, `Dog food`, the pet `Food`, the `counter` order, the
  `refill_due` reminder and the pet profile membership → `pet_shop`.
- Re-run safety: I flipped the general workspace to `pet_shop` and re-applied. Still 1 general bot
  (no re-stamp).
- FK: `vertical='petshop'` was refused on `products` and on `workspaces` (`violates foreign key
  constraint "products_vertical_fk"` / `"workspaces_vertical_fk"`).
- Expand-phase unique: a second `Food` in `pet_shop` mode was refused by the **old**
  `categories_ws_name_uniq`. This is expected until 0063.
- Old-code insert (no vertical) into the pet workspace returned `vertical = ''`. This is the
  deploy-window risk, confirmed (§6.1).
- Cascade: deleting a profile removed its membership row.
- `explain` with `enable_seqscan=off`: products → `Index Only Scan using
  products_ws_vertical_pos_idx`; orders list → `orders_ws_vertical_created_idx`; mode customer
  list → `customer_profile_verticals_list_idx`.
- `drop database ss_modesep_41600` → `DROP DATABASE`; `pg_database` count 0.
- Re-run after 0061_order_paid_at.sql landed: a fresh DB with all 57 files (last = 0061), a pet counter order with `paid_via=upi`, the draft applied twice (exit 0 both times) → `counter|upi|pet_shop`; the DB was dropped.

**Still to run when the build ticket writes `migrations/0062_mode_separation.sql`** (own fresh
DB in `ss-testpg`, never `.env`, drop it after; `docs/kb/code/RUN.md`):
1. `DATABASE_URL=postgres://postgres:testpw@127.0.0.1:55432/<own_db>?sslmode=disable go test -race -count=1 -p 1 ./...`:
   the full DB-gated suite on a clean boot through `PostgresStore.Migrate`.
2. Boot the server twice against the same DB: the second boot skips 0062 by hash.
3. New store tests (backend-engineer): for two bots in two modes of one workspace, the products,
   orders, conversations, leads, campaigns and customers lists each return only their mode;
   `MarketingCreds(ws, vertical)` returns that mode's number; `loadCatalogue` uses the bot's mode
   after the workspace toggles; the scheduler sends a pet reminder from the pet bot only.
4. `TestMigrationsIdempotent`-style check: apply 0062 to a DB that already has it, and no rows change.

## 9. Draft SQL: `migrations/0062_mode_separation.sql` (not yet created)

```sql
-- 0062 — mode separation (dev mode-separation). Additive + idempotent.
-- Rows record the mode they belong to in `vertical` (same name/type/values as
-- workspaces.vertical). Allowed values move from 0050's CHECK to a lookup table:
-- a new vertical = one insert. Go mirror: bot.IsKnownVertical.
-- Backfill: rows inherit their workspace's CURRENT vertical, and only in the block
-- that creates the column/table, so a re-run never re-stamps rows.
set local lock_timeout = '5s';

-- 1. The allowed set
create table if not exists verticals (
    key        text        primary key,
    label      text        not null default '',
    created_at timestamptz not null default now()
);
insert into verticals (key, label) values
    ('',         'General'),
    ('pet_shop', 'Pet shop')
on conflict (key) do nothing;

alter table workspaces drop constraint if exists workspaces_vertical_check;
alter table workspaces drop constraint if exists workspaces_vertical_fk;
alter table workspaces add constraint workspaces_vertical_fk
    foreign key (vertical) references verticals (key);

-- 2. Per-mode tables get `vertical` (+ one-shot backfill)
do $$
declare
    t text;
begin
    foreach t in array array[
        'bots', 'products', 'categories', 'orders',
        'marketing_campaigns', 'marketing_templates',
        'scheduled_messages', 'import_jobs',
        'business_briefs', 'recommendations'
    ] loop
        if not exists (select 1 from pg_attribute
                        where attrelid = to_regclass(t)
                          and attname = 'vertical' and not attisdropped) then
            execute format(
                'alter table %I add column vertical text not null default '''' '
                'constraint %I references verticals (key)', t, t || '_vertical_fk');
            execute format(
                'update %I x set vertical = w.vertical from workspaces w '
                'where w.id = x.workspace_id and w.vertical <> ''''', t);
        end if;
    end loop;
end $$;

-- 3. Mode membership on the customer spine (identity stays one row per person)
do $$
begin
    if to_regclass('customer_profile_verticals') is null then
        create table customer_profile_verticals (
            workspace_id        uuid        not null references workspaces(id) on delete cascade,
            customer_profile_id uuid        not null,
            vertical            text        not null references verticals (key),
            first_seen_at       timestamptz not null default now(),
            last_activity_at    timestamptz,
            primary key (customer_profile_id, vertical),
            constraint customer_profile_verticals_profile_fk
                foreign key (workspace_id, customer_profile_id)
                references customer_profiles (workspace_id, id) on delete cascade
        );
        insert into customer_profile_verticals
               (workspace_id, customer_profile_id, vertical, first_seen_at, last_activity_at)
        select cp.workspace_id, cp.id, w.vertical, cp.first_seen_at, cp.last_activity_at
          from customer_profiles cp
          join workspaces w on w.id = cp.workspace_id
        on conflict do nothing;
    end if;
end $$;
create index if not exists customer_profile_verticals_list_idx
    on customer_profile_verticals (workspace_id, vertical, last_activity_at desc nulls last);

-- 4. Indexes for the mode-filtered hot paths
create index if not exists bots_ws_vertical_idx
    on bots (workspace_id, vertical);
create index if not exists products_ws_vertical_pos_idx
    on products (workspace_id, vertical, position, id);
create index if not exists categories_ws_vertical_pos_idx
    on categories (workspace_id, vertical, position, name);
-- same category name allowed once PER MODE; the old (workspace_id, lower(name))
-- unique stays until code targets this one (contract step, 0063)
create unique index if not exists categories_ws_vertical_name_uniq
    on categories (workspace_id, vertical, lower(name));
create index if not exists orders_ws_vertical_created_idx
    on orders (workspace_id, vertical, created_at desc);
create index if not exists orders_ws_vertical_status_idx
    on orders (workspace_id, vertical, status);
create index if not exists marketing_campaigns_ws_vertical_idx
    on marketing_campaigns (workspace_id, vertical, created_at desc);
create index if not exists marketing_templates_ws_vertical_idx
    on marketing_templates (workspace_id, vertical, meta_status);
create index if not exists import_jobs_ws_vertical_idx
    on import_jobs (workspace_id, vertical, created_at desc);
create index if not exists business_briefs_ws_vertical_idx
    on business_briefs (workspace_id, vertical, generated_at desc);
create index if not exists recommendations_ws_vertical_idx
    on recommendations (workspace_id, vertical, status, created_at desc);
```

Steps: **apply** (boot) → **verify** (the §6.1 counts are 0, and
`select vertical, count(*) from bots group by 1` matches 7 general / 1 pet) → **enforce** in 0063
(one bot per mode, drop the expand-phase defaults and the old unique).

## 10. Operator journey

`workspaces.vertical` (the active mode) is the only granted or revoked state here. The admin Pet shop card
writes it today: "pet mode on/off" (`web/components/admin/PetShopAdminCard.tsx` on `/admin/users/[userId]`, `SetWorkspaceVertical`,
`internal/bot/postgres.go:328`), and self-serve adoption goes through `AdoptWorkspaceVertical`
(`:349`). The owner-facing **mode toggle** for a two-mode owner has no screen yet. It is in the
PLAN's scope, not this schema's. `verticals` is seed data with no screen; it is edited only by
migration.
