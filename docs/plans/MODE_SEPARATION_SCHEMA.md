# Mode separation: schema spec (db-architect)

Dev `mode-separation`, ticket `bfe84e8c` (scope) and `59a3f77a` (build, S1), 2026-12-10. This is
the schema half; the product and sequencing half is `docs/plans/MODE_SEPARATION_PLAN.md`
(pm-tech-lead). **Built:** `migrations/0062_mode_separation.sql` (expand) and its DB-gated test
`internal/bot/mode_migration_test.go`. **0063** is reserved for the contract step (§6) in
`docs/kb/STATE.md`. The founder's answers (PLAN §14) changed two things against the scope draft:
the backfill (§4, A2 rejected) and STOP / opt-out, now per mode (§11, A3 superseded for opt-out).

## 0. Assumptions (reconcile these with the PLAN)

| # | Assumption | If the PLAN says otherwise |
|---|---|---|
| A1 | `workspaces.vertical` stays the **active mode**. Nothing in this migration stores "modes this owner owns". That set comes later, from entitlements (`workspace_products.sku`) or a small `workspace_verticals` table. | Add that table in its own migration. It does not change anything below. |
| A2 | ~~Backfill = each row inherits its workspace's current vertical.~~ **Rejected by the founder (PLAN §14).** Built rule: every existing row is `''` (Products mode) except what is pet by nature: counter bills and `scheduled_messages` → `pet_shop`; membership per §4. The test workspace's hotel bot and hotel products land in `''`. | — |
| A3 | **The customer is one person per workspace** (ADR 0001, phone-first spine). Modes get a membership row, not a second profile. Consent (`contact_consents`) stays per workspace. **STOP / opt-out is per mode** (founder, PLAN §14.2): §11. | If the founder wants a pet customer and a general customer with the same phone to be two people, that is a new identity island and needs its own ADR. |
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
`workspace_intel_agents`, `marketing_contacts` (one contact row per phone; its `opted_out` flag
now means "every mode", and the per-mode STOP lives in the new `contact_opt_outs`, §11),
`contact_consents` (consent is given to the business; when clinic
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
| At most one bot per (workspace, mode) | **Deferred: pending a founder decision (2026-12-11); not in 0063.** Nothing in code or schema limits bots per mode today: `saveBot` has no count check, and the CRM picks one with `primaryBot()` (`web/lib/api.ts`). If the founder approves it, a later migration first checks `select workspace_id, vertical, count(*) from bots where not self_serve group by 1,2 having count(*) > 1;` returns 0 rows (a unique index that meets a duplicate fails the migration, and so the boot), then adds `create unique index bots_one_per_mode_uq on bots (workspace_id, vertical) where not self_serve`. |
| `categories (workspace_id, lower(name))` | **Widen** to `(workspace_id, vertical, lower(name))`. Expand: 0062 adds the new unique and **keeps the old one**. `categories.go:68` targets the old one in `ON CONFLICT`, and old code during the deploy window still needs it. Contract (0063): drop `categories_ws_name_uniq` after the code targets the new index. Until 0063, the same name in two modes is still refused (§8 shows it). This is acceptable because no workspace has two modes yet. |
| `products_ws_source_uniq` (0016), `products_external_uid_idx` (0038), `orders_external_uid_idx` (0039) | **Leave as is.** Importers and connectors are general-only (A6), and `ON CONFLICT` targets in `postgres.go:1158`, `import_store.go:200` and `external_orders.go:57` depend on them. Widen them only if a per-mode import is ever wanted, with the same expand/contract pattern. |
| `orders_idempotency_uq (workspace_id, idempotency_key)` (0057) | **Leave.** Keys are client UUIDs, and workspace-wide is stricter, which is safe. |
| `orders_payment_ref_uniq` (global) | Leave. |
| `marketing_templates (workspace_id, name)` | **Leave.** Meta names are unique per WABA, and two modes may share one WABA, so workspace-wide is the safe superset. |
| `customer_profiles (workspace_id, phone_normalized)` | **Leave** (A3). |
| Allowed `vertical` values | **Lookup table `verticals(key)` + FK** on `workspaces.vertical` and every new column. It replaces `workspaces_vertical_check` from 0050. Why it beats copying the CHECK: there would be ~11 columns, and with CHECKs, adding `clinic` would mean dropping and re-adding 11 constraints. With the table it is one `insert into verticals`. A typo still fails at write time (§8: `petshop` refused on products and workspaces). The Go mirror `bot.IsKnownVertical` stays. Considered and rejected: a domain type, because I am not sure how pgx scans domain OIDs and it was not worth the risk. |
| Indexes on the `vertical` FK columns | **Deliberately none** (beyond the composite mode indexes in §5). The parent is `verticals`, whose rows are never deleted or re-keyed, so no parent-side FK check ever scans the child tables. |
| `bots.vertical` immutability (A4) | Code rule: no `update bots set vertical`. A trigger is possible but not proposed. Review it in code-review. |

## 4. Backfill and idempotency

**Built backfill rule (founder ruling, PLAN §14):**

| Table | Existing rows get |
|---|---|
| `bots`, `products`, `categories`, `marketing_*`, `import_jobs`, `business_briefs`, `recommendations` | `''` (the column default; no row rewrite) |
| `orders` | `''`, except `source = 'counter'` → `pet_shop` |
| `scheduled_messages` | `pet_shop` (the column default is `'pet_shop'` here: pet reminders are its only producer, so old-code inserts also land right) |
| `customer_profile_verticals` | `pet_shop` if the profile has a counter bill, a subject (pet) or a scheduled message. `''` if it has any other activity: storefront account, a non-counter order, an **inbound** message to a `''` bot (by profile id or by `wa_id` = phone; a receipt we sent is not the customer's activity), or a marketing contact not created by a STOP (import / manual / storefront). A profile with no pet evidence also gets `''`, so no existing person is left in no mode. A profile may get both rows. |

**Deploy gap (S1 ships before S2a, possibly days).** Old code inserts without `vertical`:
- counter bills: a `before insert` trigger `orders_counter_vertical` stamps `source='counter'` rows
  that arrive as `''` to `pet_shop`. Dropped in 0063.
- scheduled_messages: the `'pet_shop'` default covers them.
- bots / products created in a Pets workspace by old code land in `''` (we cannot tell a hotel bot
  from a pet bot). 0063 step 1 lists them for a manual check.
- profiles created by old code get **no membership row**. 0063 re-runs the §4 membership rule for
  profiles with no row (`where not exists (select 1 from customer_profile_verticals ...)`), unless
  S2a/S2b ship their own write-time upsert first and a catch-up is still run once.

- **One-shot by construction.** For each table the `add column` and the backfill `update` sit in
  one `DO` block, and they run only if the column does not exist yet. `customer_profile_verticals`
  is created and filled only if `to_regclass` is NULL. A re-run (an edited file re-runs on the
  next boot, CLAUDE.md "migrations/") is a no-op for data. It can never re-stamp rows after owners
  start toggling. §8 checks this: the workspace was flipped, the file re-applied, and the bots did
  not move.
- **Cost.** `add column ... default ''` is metadata-only (PG 11+ fast default), so there is no
  table rewrite. The only data update is `orders where source='counter'` (pet test data today);
  the membership insert reads every profile once. The inline FK validates existing rows with one scan per table,
  which is small at current volume.
- **`lock_timeout = '5s'`** (`SET LOCAL`, as in 0050). It fails fast instead of queueing live
  traffic, and the next boot retries. A boot that fails with a lock timeout on 0062 is safe
  (the whole file rolled back, nothing recorded in `schema_migrations`): redeploy.
- The file runs as one implicit transaction (`Migrate` sends it as a single simple-protocol
  `Exec`, `internal/bot/postgres.go:84`), so a failure leaves nothing half-applied.
- Never edit 0043/0044/0050. This is a new file.
- Side effect: the counter-bill `update` fires the `set_updated_at` trigger on `orders`, so those
  rows get a fresh `updated_at`. Harmless (pet test data only).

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

**Built in `migrations/0063_mode_separation_contract.sql` (2026-12-11):** steps 1 (membership
catch-up), 3, 4 and 5, plus the pet_pack template re-stamp (`source='pet_pack'` → `pet_shop`).
**Step 2 deferred** (founder decision: one bot per mode is not a rule yet; the index would add a
boot-blocking failure mode). **Step 6 deferred**: `internal/bot/external_orders.go:52` (orders) and
`internal/bot/scheduler_store.go:87` (scheduled_messages) still omit `vertical`, as do many DB-gated
tests; it needs its own numbered file once every insert names the column.

1. Verify: `select id, created_at from bots where vertical='' and workspace_id in (select id from workspaces where vertical<>'') and created_at > <0062 applied_at>`;
   the same for `products`. These are rows written by old code between S1 and S2a. Fix them by
   hand if any exist (pet test account only). Orders and scheduled_messages are covered (trigger,
   default). Then the membership catch-up from §4 "Deploy gap".
2. Verify the one-bot-per-mode query (§3). Then add `bots_one_per_mode_uq`.
3. `drop index if exists categories_ws_name_uniq;` (only after `categories.go` targets the new index).
4. Drop the indexes the new ones supersede: `bots_workspace_idx`, `products_workspace_idx`,
   `categories_ws_pos`. **Keep** `orders_workspace_idx` (admin/customer cross-mode reads use it).
5. `drop trigger if exists orders_counter_vertical on orders; drop function if exists orders_counter_vertical();`
   (only after `counter_bill_store.go` stamps `pet_shop` itself). Until then a Products-mode
   counter bill is impossible: the trigger turns any `source='counter'` row inserted as `''` into
   `pet_shop`. Products-mode counter bills are blocked until 0063 drops the trigger.
6. `alter table {bots, products, categories, orders, scheduled_messages, marketing_campaigns} alter column vertical drop default;`
   This must come only after a grep confirms every insert names the column, `FileStore` and
   `cmd/syncbots` included. Otherwise boots and seeds break.

## 7. Rollback

- **0062 is additive.** Rolling back = redeploy the previous code. Old code ignores the new
  columns and the table, and its inserts get `default ''`. The old category unique index is still
  in place, so old `ON CONFLICT` targets work. Nothing needs to run on the database.
- **Full schema reversal** (manual SQL, never a migration, only while no workspace uses two
  modes, because it loses the mode stamps):
  `drop table customer_profile_verticals; drop table contact_opt_outs;` (this loses per-mode STOPs: copy them into
  `marketing_contacts` as `opted_out` first), `drop trigger orders_counter_vertical on orders; drop function orders_counter_vertical();`, then for each §2 table `alter table X drop column vertical;`
  (the column FKs go with it), then `alter table workspaces drop constraint workspaces_vertical_fk;
  alter table workspaces add constraint workspaces_vertical_check check (vertical in ('', 'pet_shop'));
  drop table verticals;`. Remove the `0062` row from `schema_migrations`.
- **0063** drops `categories_ws_name_uniq`, the three indexes superseded by 0062's
  `(workspace_id, vertical, …)` ones (`bots_workspace_idx`, `products_workspace_idx`,
  `categories_ws_pos`) and the counter-bill trigger and function (`orders_counter_vertical`). It
  keeps the column defaults. Rolling back past it: recreate the three indexes from their original
  definitions (all three: `migrations/0001_init.sql`), recreate
  `categories_ws_name_uniq` (fails if two modes now share a category name), and recreate the trigger
  and function from `migrations/0062_mode_separation.sql`.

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

(The dry run above used the superseded A2 draft. The build run below is the built file.)

**Build run (ticket 59a3f77a, 2026-12-10, own DBs in `ss-testpg`, all dropped after):**
1. psql: 0001-0061 applied to a fresh DB, seeded (Products workspace; Pets workspace "Paw Shop"
   with a hotel bot, hotel product, counter bills, a pet + reminder, chat-only / both / bare
   profiles), 0062 applied three times, exit 0 each. Backfill exactly per §4 (hotel bot and
   products `''`, counter bills and the reminder `pet_shop`, memberships per profile). Old-code
   inserts on all 10 altered tables succeed; old `ON CONFLICT` targets work; `petshop` refused by
   `products_vertical_fk`, `workspaces_vertical_fk`, `contact_opt_outs_vertical_fkey`.
2. `internal/bot/mode_migration_test.go` (`TestModeSeparationMigrationLive`): own scratch DB,
   files before 0062 recorded in `schema_migrations`, then the real `PostgresStore.Migrate` applies
   0062 and a second `Migrate` skips it; checks backfill, no re-stamp on a raw re-apply after
   rows moved and the workspace flipped, old inserts, old `ON CONFLICT`, FK typo, opt-out upsert.
   A mutation (counter backfill broken) makes it fail.
3. `go test -count=1 -p 1 ./...` against a fresh DB (clean boot through `Migrate`): all packages ok.

**Still to run:**
1. `-race` on the full suite (the build run above was without `-race`).
2. Boot the server twice against the same DB: the second boot skips 0062 by hash.
3. New store tests (backend-engineer): for two bots in two modes of one workspace, the products,
   orders, conversations, leads, campaigns and customers lists each return only their mode;
   `MarketingCreds(ws, vertical)` returns that mode's number; `loadCatalogue` uses the bot's mode
   after the workspace toggles; the scheduler sends a pet reminder from the pet bot only.
4. After S2b, the per-mode STOP tests (backend-engineer):
   - STOP on the Pets workspace's only number (a `''` bot, as backfilled) → a `pet_shop` reminder
     to that phone is NOT sent (blocked by the row for the sending bot's mode).
   - STOP on the Products number only → a Pets reminder from the Pets number IS sent; a Products
     broadcast is not.
   - Legacy `marketing_contacts` `opted_out` → blocked in every mode.
   - A `pet_shop` reminder when the workspace has no bound `pet_shop` bot → skipped and logged,
     nothing sent from the Products number (no fallback).

## 9. The SQL

The built file is `migrations/0062_mode_separation.sql` (the one home of the SQL; the scope draft
that used to sit here is superseded). Differences from the draft: flat `''` backfill + counter /
scheduled exceptions (§4); the membership rule (§4); `scheduled_messages` defaults to `pet_shop`;
the `orders_counter_vertical` trigger; `workspaces_vertical_fk` is added in a guarded `DO` block
(no re-validation on a re-run); the label of `''` is "Products"; `scheduled_messages_ws_vertical_idx`;
and `contact_opt_outs` (§11).

Steps: **apply** (boot) → **verify** (`select vertical, count(*) from bots group by 1` = all `''`
on prod; `select vertical, count(*) from orders where source='counter' group by 1` = all
`pet_shop`; every profile has at least one membership row) → **enforce** in 0063 (§6).

## 10. Operator journey

`workspaces.vertical` (the active mode) is the only granted or revoked state here. The admin Pet shop card
writes it today: "pet mode on/off" (`web/components/admin/PetShopAdminCard.tsx` on `/admin/users/[userId]`, `SetWorkspaceVertical`,
`internal/bot/postgres.go:328`), and self-serve adoption goes through `AdoptWorkspaceVertical`
(`:349`). The owner-facing **mode toggle** for a two-mode owner has no screen yet. It is in the
PLAN's scope, not this schema's. `verticals` is seed data with no screen; it is edited only by
migration.

## 11. STOP / opt-out per mode (founder, PLAN §14.2)

**Where opt-out lives today** (read 2026-12-10):
- `marketing_contacts.opt_in_status = 'opted_out'`, unique `(workspace_id, phone)`. Written by
  `SetMarketingOptOut` (`internal/bot/marketing_store.go:170`, called from `handleStopKeyword`,
  `internal/bot/processor.go:607`), by staff edits and imports (all `ON CONFLICT (workspace_id, phone)`).
- `contact_consents` category `whatsapp` status `revoked` (plus `reminders` revoked), written by
  `RevokeOnWhatsAppOptOut` (`internal/bot/scheduler_worker_store.go:81`) for pet workspaces.
- Read by `whatsAppOptedOutSQL` (`scheduler_worker_store.go:192`: either source blocks every
  platform send), `MarketingOptInStatus` (STOP idempotency), and every broadcast audience /
  count query (`opt_in_status = 'opted_in'`).
- The 0027 bot pause (`conversation_state.bot_paused`) is a staff take-over switch, not an opt-out.

**Built (0062):** a new table `contact_opt_outs (workspace_id, vertical, phone, source, bot_id,
created_at)`, primary key `(workspace_id, vertical, phone)`, FK `vertical → verticals`,
`bot_id → bots on delete set null` (which number got the STOP). Row present = this phone opted out
of this mode. No staff write or delete path. `marketing_contacts` and `contact_consents` are **not
altered**, so every old write and `ON CONFLICT` target works through the deploy window.

**Chosen: keep the workspace-level flag meaning "all modes", no backfill copy.** Why:
1. Existing opt-outs keep blocking exactly what they block today, in every mode, including modes
   added later (clinic). A copy into each current mode would miss future modes.
2. Old instances keep writing STOPs to `marketing_contacts` during the deploy window; those stay
   all-mode (the safe side) and are never lost by a read that only looks at the new table.
3. One fact, one home: no duplicated opt-out rows to keep in sync.

**What S2b must change:**
0. **Phone normalization:** `contact_opt_outs.phone` is written with the same normalizer as
   `marketing_contacts.phone` and `customer_profiles.phone_normalized`
   (`marketing.NormalizePhone`: E.164 digits, no `+`). Any other form never matches and the opt-out
   is silently ignored.
1. `handleStopKeyword`: idempotency check = `opted out in b.Vertical` (legacy flag OR a
   `contact_opt_outs` row for `(ws, b.Vertical, phone)`); write =
   `insert into contact_opt_outs (workspace_id, vertical, phone, source, bot_id) values ($1, b.Vertical, $phone, 'stop_keyword', b.ID) on conflict (workspace_id, vertical, phone) do nothing`.
   It must **stop** calling `SetMarketingOptOut` (that would opt the person out of every mode).
   Creating a plain `marketing_contacts` row (status unchanged) for the contact list is allowed.
2. `RevokeOnWhatsAppOptOut`: run only when **`b.Vertical == pet_shop`** (not the workspace's
   vertical); revoke `reminders` only; stop writing the `whatsapp` consent revoke (workspace-wide
   by shape); cancel only `scheduled_messages` with `vertical = b.Vertical`.
3. `WhatsAppOptedOut` / `whatsAppOptedOutSQL` take **two** verticals, the data's mode and the
   sending bot's mode. A send is blocked when ANY of these holds:
   - the legacy flag (`marketing_contacts` `opted_out`, or the `contact_consents` `whatsapp`
     revoke) is set;
   - a `contact_opt_outs` row exists for (ws, **the sending bot's** vertical, phone);
   - a `contact_opt_outs` row exists for (ws, **the data's** vertical, phone).
   Why both: the Pets workspace's only number today is the hotel bot, backfilled to `''`, while its
   reminders are `pet_shop`. A STOP typed to that number is stored under `''`, and it must still
   stop reminders sent from that number. ("STOP on one number stops that number.")
   **Scheduler rule:** the sending number is the bound bot of the data's mode
   (`MarketingCreds(ws, scheduled_messages.vertical)`, §5). When that mode has no bound bot, the
   row is skipped and logged (`not_connected`); it never falls back to another mode's number.
4. Every audience and count query (`marketing_campaign_store.go:125`, `intel_exec_store.go:91-199`,
   `intel_store.go:310`, `intel_snapshot.go:124`, `marketing_segment_store.go`): `opt_in_status =
   'opted_in'` AND membership in mode M (`customer_profile_verticals`) AND no `contact_opt_outs`
   row for `(ws, M, phone)`. The PK serves that anti-join.
5. The contacts / pet customer screens show "opted out" per mode: legacy flag or a row for the
   active mode.
6. Consent (`contact_consents`) stays per workspace: its categories (`receipt`, `reminders`) are
   pet-only today. A clinic slice namespaces categories or adds `vertical` to the PK in its own
   expand/contract pair.

**Undo path.** S2b added a staff re-subscribe per mode (`ResubscribeInMode`,
`internal/bot/mode_optout.go`, founder 2026-12-10). A customer-typed START per mode is still an
open question for pm-tech-lead; the audit table below already has the `start` action for it.

### 11.1 Audit trail: `contact_optout_events` (migration 0064, security review M2)

`contact_opt_outs` is current state only: a re-subscribe deletes its row, which erases the
evidence. WhatsApp policy expects proof of re-consent, so every change is ALSO appended to
`contact_optout_events` in the same transaction as the state change.

| Column | Type | Rule |
|---|---|---|
| `id` | `bigint` identity PK | DB-generated; never insert it |
| `workspace_id` | `uuid not null` | FK `workspaces`, on delete cascade |
| `vertical` | `text not null` | FK `verticals` (the mode the change applies to) |
| `phone` | `text not null`, `<> ''` | `marketing.NormalizePhone` form, same as `contact_opt_outs.phone` |
| `action` | `text not null` | `stop` · `start` · `staff_resubscribe` · `legacy_split` (CHECK) |
| `source` | `text not null`, `<> ''` | e.g. `stop_keyword`, `manual`, `legacy_split` |
| `actor_user_id` | `text`, nullable, `<> ''` when set | signed-in staff user id; NULL for the customer's own action. **Required for `staff_resubscribe`** (CHECK `contact_optout_events_staff_actor`) |
| `reason` | `text`, nullable | what staff typed |
| `bot_id` | `text`, nullable | FK `bots`, on delete set null: the number that got the STOP |
| `created_at` | `timestamptz not null default now()` | |

Indexes: `(workspace_id, phone, created_at desc)` (a customer's history; covers the workspace FK)
and partial `(bot_id) where bot_id is not null` (the set-null FK action).

**Append-only, DB-enforced.** A trigger refuses any direct `UPDATE` or `DELETE` (SQLSTATE
`42501`). Foreign-key actions run at trigger depth > 1 and are allowed, so deleting a workspace
(cascade) or a bot (set null) still works. There is no correction path: a wrong entry is
followed by a new entry.

**What the writers record** (backend-engineer, S2b):
- STOP to a mode's number: one `stop` row (`source='stop_keyword'`, `bot_id` = the bot,
  actor NULL), only when `RecordModeOptOut` actually inserted (not on a repeat STOP).
- Staff re-subscribe: one `staff_resubscribe` row for the mode turned back on (actor required,
  reason if given), plus, when a legacy opt-out was split, one `legacy_split` row per mode that
  received a `legacy_split` opt-out row (same actor). All in the `ResubscribeInMode` transaction.
- A future customer START: one `start` row, actor NULL.

**Legacy splits and future modes (security m1).** A legacy all-mode STOP that staff split for one
mode lives on as `contact_opt_outs` rows with `source='legacy_split'` for every OTHER mode that
existed at split time. A mode added later would have no row, so the old STOP would silently stop
covering it. Rule: **any migration that inserts a new key into `verticals` (e.g. `clinic`) must, in
the same file, give every phone that has a `legacy_split` row a `legacy_split` opt-out for the new
mode**, and append the matching audit rows:
```sql
with added as (
    insert into contact_opt_outs (workspace_id, vertical, phone, source)
    select distinct workspace_id, 'clinic', phone, 'legacy_split'
      from contact_opt_outs where source = 'legacy_split'
    on conflict (workspace_id, vertical, phone) do nothing
    returning workspace_id, vertical, phone
)
insert into contact_optout_events (workspace_id, vertical, phone, action, source)
select workspace_id, vertical, phone, 'legacy_split', 'migration_00NN' from added;
```
Phones whose legacy flag was never split are still covered by the flag itself (it means every
mode, §11), so they need nothing.
