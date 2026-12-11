package bot

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/memaddev/wabot/internal/petshop"
	"github.com/memaddev/wabot/migrations"
)

// Migration 0062 (mode separation, expand step). The backfill only runs on the
// FIRST apply, so the shared test database (already migrated by other tests)
// cannot show it: this test creates its own scratch database, applies every file
// before 0062, seeds a Products workspace and a Pets workspace that still runs a
// hotel bot (the prod test account's shape), then lets PostgresStore.Migrate apply
// 0062 and checks the backfill, a no-re-stamp re-run, old-code inserts and
// ON CONFLICT targets, the vertical FK, and the per-mode opt-out table.
func TestModeSeparationMigrationLive(t *testing.T) {
	adminURL := os.Getenv("DATABASE_URL")
	if adminURL == "" {
		t.Skip("set DATABASE_URL (local test Postgres) to run")
	}
	m := openModeSepScratch(t, adminURL)
	m.seedModeSep()
	// Later files (0063 contract, ...) are recorded as applied so Migrate applies
	// exactly 0062 here, as the first boot after S1 did on prod; 0063 has its own test.
	m.recordAfter("0062")

	// The real boot path: Migrate applies only 0062; a second Migrate skips it.
	if err := m.s.Migrate(m.ctx); err != nil {
		t.Fatalf("Migrate (0062 first apply): %v", err)
	}
	if err := m.s.Migrate(m.ctx); err != nil {
		t.Fatalf("Migrate (second boot): %v", err)
	}

	m.assertBackfill()
	m.assertRerunNoRestamp()
	m.assertOldWrites()
	m.assertOptOut()
}

// Seed ids. Pets workspace "Paw Shop" runs a hotel bot, like the prod test account.
const (
	msGen = "11111111-0000-0000-0000-000000000001"
	msPet = "22222222-0000-0000-0000-000000000002"

	msA = "aaaaaaaa-0000-0000-0000-00000000000a" // counter bill only (+ a receipt WE sent)
	msB = "bbbbbbbb-0000-0000-0000-00000000000b" // a pet + a reminder
	msC = "cccccccc-0000-0000-0000-00000000000c" // wrote to the hotel bot only
	msD = "dddddddd-0000-0000-0000-00000000000d" // counter bill AND wrote to the hotel bot
	msF = "ffffffff-0000-0000-0000-00000000000f" // no activity at all
	msG = "a1000000-0000-0000-0000-000000000001" // counter bill + an imported marketing contact
	msK = "a1000000-0000-0000-0000-000000000002" // counter bill + a STOP-created ('whatsapp') contact
	msH = "a1000000-0000-0000-0000-000000000003" // a pet only
	msS = "a1000000-0000-0000-0000-000000000004" // counter bill + a storefront login account
	msE = "eeeeeeee-0000-0000-0000-00000000000e" // Products workspace customer
)

type modeSepDB struct {
	t    *testing.T
	ctx  context.Context
	s    *PostgresStore
	file string // the 0062 SQL, for the raw re-apply
}

// openModeSepScratch creates a scratch database (dropped on cleanup), applies every
// migration before 0062 and records it in schema_migrations the way Migrate does,
// so the real Migrate applies exactly 0062, as on prod.
func openModeSepScratch(t *testing.T, adminURL string) *modeSepDB {
	t.Helper()
	ctx := context.Background()
	steps, err := migrations.All()
	if err != nil {
		t.Fatal(err)
	}
	m := &modeSepDB{t: t, ctx: ctx}
	for _, f := range steps {
		if strings.HasPrefix(f.Name, "0062_") {
			m.file = f.SQL
		}
	}
	if m.file == "" {
		t.Fatal("migrations/0062_*.sql not embedded")
	}

	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("itest_modesep_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "create database "+name); err != nil {
		admin.Close(ctx)
		t.Fatalf("create scratch database (needs CREATEDB, as in CI and ss-testpg): %v", err)
	}
	t.Cleanup(func() {
		if m.s != nil {
			m.s.Close()
		}
		if _, err := admin.Exec(context.Background(), "drop database if exists "+name+" with (force)"); err != nil {
			t.Errorf("drop scratch database %s: %v", name, err)
		}
		admin.Close(context.Background())
	})
	u, err := url.Parse(adminURL)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	if m.s, err = NewPostgresStore(ctx, u.String()); err != nil {
		t.Fatal(err)
	}

	m.exec(`create table schema_migrations (
	    name text primary key, sha256 text not null, applied_at timestamptz not null default now())`)
	for _, f := range steps {
		if f.Name >= "0062" {
			break
		}
		if _, err := m.s.pool.Exec(ctx, f.SQL); err != nil {
			t.Fatalf("migration %s: %v", f.Name, err)
		}
		sum := sha256.Sum256([]byte(f.SQL))
		m.exec(`insert into schema_migrations (name, sha256) values ($1,$2)`, f.Name, hex.EncodeToString(sum[:]))
	}
	return m
}

// recordAfter records every migration whose name sorts after prefix as applied
// (real hash, not executed), so Migrate skips it.
func (m *modeSepDB) recordAfter(prefix string) {
	m.t.Helper()
	steps, err := migrations.All()
	if err != nil {
		m.t.Fatal(err)
	}
	for _, f := range steps {
		if f.Name > prefix && !strings.HasPrefix(f.Name, prefix) {
			sum := sha256.Sum256([]byte(f.SQL))
			m.exec(`insert into schema_migrations (name, sha256) values ($1,$2)`, f.Name, hex.EncodeToString(sum[:]))
		}
	}
}

// applyRecorded runs the migration whose name starts with prefix and records it,
// the way Migrate does (one Exec = one implicit transaction).
func (m *modeSepDB) applyRecorded(prefix string) string {
	m.t.Helper()
	steps, err := migrations.All()
	if err != nil {
		m.t.Fatal(err)
	}
	for _, f := range steps {
		if strings.HasPrefix(f.Name, prefix) {
			m.exec(f.SQL)
			sum := sha256.Sum256([]byte(f.SQL))
			m.exec(`insert into schema_migrations (name, sha256) values ($1,$2)`, f.Name, hex.EncodeToString(sum[:]))
			return f.SQL
		}
	}
	m.t.Fatalf("migration %s not embedded", prefix)
	return ""
}

func (m *modeSepDB) exec(q string, args ...any) {
	m.t.Helper()
	if _, err := m.s.pool.Exec(m.ctx, q, args...); err != nil {
		m.t.Fatalf("%s: %v", q, err)
	}
}

// seedModeSep writes pre-0062 data: one Products workspace, one Pets workspace
// with a hotel bot, and a profile for every membership branch.
func (m *modeSepDB) seedModeSep() {
	m.t.Helper()
	m.exec(`insert into workspaces (id, owner_id, name, vertical) values
	      ($1, gen_random_uuid(), 'Gen Shop', ''), ($2, gen_random_uuid(), 'Paw Shop', 'pet_shop')`, msGen, msPet)
	m.exec(`insert into bots (id, name, workspace_id) values ('gen-bot','gen',$1), ('hotel-bot','hotel',$2)`, msGen, msPet)
	m.exec(`insert into products (name, workspace_id) values ('Saree',$1), ('Deluxe Room',$2)`, msGen, msPet)
	m.exec(`insert into categories (workspace_id, name) values ($1,'Food'), ($2,'Rooms')`, msGen, msPet)

	var storefront string
	if err := m.s.pool.QueryRow(m.ctx, `insert into customers (workspace_id, email, password_hash)
	      values ($1,'s@example.test','x') returning id::text`, msPet).Scan(&storefront); err != nil {
		m.t.Fatal(err)
	}
	m.exec(`insert into customer_profiles (id, workspace_id, phone_normalized, storefront_customer_id) values
	      ($1,$11,'910000000001',null), ($2,$11,'910000000002',null), ($3,$11,'910000000003',null),
	      ($4,$11,'910000000004',null), ($5,$11,'910000000005',null), ($6,$11,'910000000007',null),
	      ($7,$11,'910000000008',null), ($8,$11,'910000000009',null), ($9,$11,'910000000010',$13::uuid),
	      ($10,$12,'910000000006',null)`,
		msA, msB, msC, msD, msF, msG, msK, msH, msS, msE, msPet, msGen, storefront)
	m.exec(`insert into orders (workspace_id, source, customer_profile_id) values
	      ($1,'counter',$2), ($1,'counter',$3), ($1,'counter',$4), ($1,'counter',$5), ($1,'counter',$6),
	      ($1,'whatsapp',null), ($7,'web',$8)`, msPet, msA, msD, msG, msK, msS, msGen, msE)
	m.exec(`insert into marketing_contacts (workspace_id, phone, opt_in_status, opt_in_source) values
	      ($1,'910000000007','opted_in','import'), ($1,'910000000008','opted_out','whatsapp')`, msPet)

	var subj string
	if err := m.s.pool.QueryRow(m.ctx, `insert into subjects (workspace_id, customer_profile_id, name)
	      values ($1,$2,'Bruno') returning id::text`, msPet, msB).Scan(&subj); err != nil {
		m.t.Fatal(err)
	}
	m.exec(`insert into subjects (workspace_id, customer_profile_id, name) values ($1,$2,'Tiger')`, msPet, msH)
	m.exec(`insert into scheduled_messages (workspace_id, customer_profile_id, subject_id, kind, category, due_at)
	      values ($1,$2,$3,'refill_due','reminders', now() + interval '1 day')`, msPet, msB, subj)
	m.exec(`insert into messages (bot_id, wa_id, direction, body, customer_profile_id) values
	      ('hotel-bot','910000000003','in','room?',null),
	      ('hotel-bot','910000000004','in','hi',$1),
	      ('hotel-bot','910000000001','out','your receipt',null),
	      ('gen-bot','910000000006','in','saree?',$2)`, msD, msE)
}

// stamps maps kind:key → the row's vertical; several rows under one key are joined
// with '|' in (kind, key, vertical) order, so ” sorts before pet_shop.
func (m *modeSepDB) stamps() map[string]string {
	m.t.Helper()
	rows, err := m.s.pool.Query(m.ctx, `
	  select 'bot', id, vertical from bots
	  union all select 'product', name, vertical from products
	  union all select 'category', workspace_id::text || '/' || name, vertical from categories
	  union all select 'order', workspace_id::text || '/' || source, vertical from orders
	  union all select 'sched', kind, vertical from scheduled_messages
	  union all select 'member', customer_profile_id::text, vertical from customer_profile_verticals
	  order by 1, 2, 3`)
	if err != nil {
		m.t.Fatal(err)
	}
	type row struct{ kind, key, vertical string }
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var x row
		return x, r.Scan(&x.kind, &x.key, &x.vertical)
	})
	if err != nil {
		m.t.Fatal(err)
	}
	got := map[string]string{}
	for _, x := range out {
		k := x.kind + ":" + x.key
		if prev, ok := got[k]; ok {
			got[k] = prev + "|" + x.vertical
		} else {
			got[k] = x.vertical
		}
	}
	return got
}

// assertBackfill: everything ” except counter bills and reminders (founder ruling,
// MODE_SEPARATION_PLAN §14); membership per MODE_SEPARATION_SCHEMA §4.
func (m *modeSepDB) assertBackfill() {
	m.t.Helper()
	got := m.stamps()
	want := map[string]string{
		"bot:gen-bot":                  "",
		"bot:hotel-bot":                "", // founder: the Pets workspace's hotel bot is Products mode
		"product:Saree":                "",
		"product:Deluxe Room":          "",
		"category:" + msGen + "/Food":  "",
		"category:" + msPet + "/Rooms": "",
		"order:" + msGen + "/web":      "",
		"order:" + msPet + "/whatsapp": "",
		"order:" + msPet + "/counter":  "pet_shop|pet_shop|pet_shop|pet_shop|pet_shop",
		"sched:refill_due":             "pet_shop",
		"member:" + msA:                "pet_shop",
		"member:" + msB:                "pet_shop",
		"member:" + msC:                "",
		"member:" + msD:                "|pet_shop",
		"member:" + msF:                "",
		"member:" + msG:                "|pet_shop", // import contact counts as Products activity
		"member:" + msK:                "pet_shop",  // a STOP-created contact does not
		"member:" + msH:                "pet_shop",
		"member:" + msS:                "|pet_shop", // storefront account counts as Products activity
		"member:" + msE:                "",
	}
	for k, v := range want {
		if got[k] != v {
			m.t.Errorf("%s: vertical = %q, want %q", k, got[k], v)
		}
	}
}

// assertRerunNoRestamp: owners move rows and flip modes; re-applying the file (as an
// edited migration would) must not re-stamp anything or add memberships.
func (m *modeSepDB) assertRerunNoRestamp() {
	m.t.Helper()
	m.exec(`update products set vertical='pet_shop' where name='Deluxe Room'`)
	m.exec(`update workspaces set vertical='pet_shop' where id=$1`, msGen)
	before := m.stamps()
	m.exec(m.file)
	if after := m.stamps(); fmt.Sprint(after) != fmt.Sprint(before) {
		m.t.Errorf("re-applying 0062 changed rows:\nbefore %v\nafter  %v", before, after)
	}
}

// assertOldWrites: old code (no `vertical` in its inserts, old ON CONFLICT targets)
// keeps working in the deploy window, and a typo vertical is refused by the FK.
func (m *modeSepDB) assertOldWrites() {
	m.t.Helper()
	pet := msPet
	oldInserts := map[string]string{
		"bots":                `insert into bots (id, name, workspace_id) values ('old-bot','old','` + pet + `') returning vertical`,
		"products":            `insert into products (name, workspace_id) values ('old','` + pet + `') returning vertical`,
		"categories":          `insert into categories (workspace_id, name) values ('` + pet + `','Old') returning vertical`,
		"orders (web)":        `insert into orders (workspace_id, source) values ('` + pet + `','web') returning vertical`,
		"orders (counter)":    `insert into orders (workspace_id, source) values ('` + pet + `','counter') returning vertical`,
		"marketing_templates": `insert into marketing_templates (workspace_id, name) values ('` + pet + `','old_tpl') returning vertical`,
		"marketing_campaigns": `insert into marketing_campaigns (workspace_id) values ('` + pet + `') returning vertical`,
		"scheduled_messages":  `insert into scheduled_messages (workspace_id, customer_profile_id, kind, category, due_at) values ('` + pet + `','` + msA + `','refill_due','reminders',now()) returning vertical`,
		"import_jobs":         `insert into import_jobs (workspace_id, source) values ('` + pet + `','csv') returning vertical`,
		"business_briefs":     `insert into business_briefs (workspace_id) values ('` + pet + `') returning vertical`,
		"recommendations":     `insert into recommendations (workspace_id) values ('` + pet + `') returning vertical`,
	}
	wantOld := map[string]string{"orders (counter)": "pet_shop", "scheduled_messages": "pet_shop"}
	for table, q := range oldInserts {
		var v string
		if err := m.s.pool.QueryRow(m.ctx, q).Scan(&v); err != nil {
			m.t.Errorf("old-code insert into %s: %v", table, err)
			continue
		}
		if v != wantOld[table] {
			m.t.Errorf("old-code insert into %s: vertical = %q, want %q", table, v, wantOld[table])
		}
	}

	for _, q := range []string{
		`insert into categories (workspace_id, name) values ('` + msGen + `','food') on conflict (workspace_id, lower(name)) do nothing`,
		`insert into marketing_contacts (workspace_id, phone) values ('` + pet + `','910000000003') on conflict (workspace_id, phone) do update set name='x'`,
		`insert into marketing_contacts (workspace_id, phone) values ('` + pet + `','910000000003') on conflict (workspace_id, phone) do update set name='y'`,
		`insert into orders (workspace_id, idempotency_key) values ('` + pet + `','k1') on conflict (workspace_id, idempotency_key) where idempotency_key is not null do nothing`,
		`insert into orders (workspace_id, idempotency_key) values ('` + pet + `','k1') on conflict (workspace_id, idempotency_key) where idempotency_key is not null do nothing`,
		`insert into contact_consents (workspace_id, customer_profile_id, category, status, source) values ('` + pet + `','` + msA + `','reminders','granted','counter_verbal') on conflict (workspace_id, customer_profile_id, category) do nothing`,
	} {
		if _, err := m.s.pool.Exec(m.ctx, q); err != nil {
			m.t.Errorf("old ON CONFLICT target: %v\n%s", err, q)
		}
	}

	for _, q := range []string{
		`insert into products (name, workspace_id, vertical) values ('typo','` + pet + `','petshop')`,
		`update workspaces set vertical='petshop' where id='` + msGen + `'`,
		`insert into contact_opt_outs (workspace_id, vertical, phone) values ('` + pet + `','petshop','91')`,
	} {
		_, err := m.s.pool.Exec(m.ctx, q)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "23503" {
			m.t.Errorf("typo vertical not refused by FK (want 23503): %v\n%s", err, q)
		}
	}
}

// assertOptOut: one row per (workspace, mode, phone), idempotent upsert; the same
// phone can opt out of one mode and not the other.
func (m *modeSepDB) assertOptOut() {
	m.t.Helper()
	for i := 0; i < 2; i++ {
		m.exec(`insert into contact_opt_outs (workspace_id, vertical, phone, bot_id)
		      values ($1,'pet_shop','910000000001','hotel-bot')
		      on conflict (workspace_id, vertical, phone) do nothing`, msPet)
	}
	var pet, general int
	if err := m.s.pool.QueryRow(m.ctx, `
	    select count(*) filter (where vertical='pet_shop'), count(*) filter (where vertical='')
	      from contact_opt_outs where workspace_id=$1 and phone='910000000001'`, msPet).Scan(&pet, &general); err != nil {
		m.t.Fatal(err)
	}
	if pet != 1 || general != 0 {
		m.t.Errorf("contact_opt_outs pet=%d general=%d, want 1 and 0", pet, general)
	}
}

// ── 0063: the contract step ─────────────────────────────────────────────────────

// Profiles / rows written by OLD code between 0062 and the S2a/S2b deploy.
const (
	msN = "a1000000-0000-0000-0000-000000000011" // Pets: old-code counter bill, no membership
	msM = "a1000000-0000-0000-0000-000000000012" // Products: inbound to gen-bot, no membership
	msZ = "a1000000-0000-0000-0000-000000000013" // Pets: no activity, no membership
)

// Migration 0063 (MODE_SEPARATION_SCHEMA §6): a DB at the post-0062 state with
// deploy-gap rows, then the real Migrate applies 0063 (and anything after it);
// checks the membership catch-up, the pet_pack re-stamp, the per-mode category
// name, the dropped indexes and trigger, that counter bills are
// still stamped pet_shop by the store, and that a raw re-apply changes nothing.
func TestModeSeparationContractMigrationLive(t *testing.T) {
	adminURL := os.Getenv("DATABASE_URL")
	if adminURL == "" {
		t.Skip("set DATABASE_URL (local test Postgres) to run")
	}
	m := openModeSepScratch(t, adminURL)
	m.seedModeSep()
	m.applyRecorded("0062_")
	m.seedDeployGap()

	if err := m.s.Migrate(m.ctx); err != nil {
		t.Fatalf("Migrate (0063 first apply): %v", err)
	}
	if err := m.s.Migrate(m.ctx); err != nil {
		t.Fatalf("Migrate (second boot): %v", err)
	}

	m.assertCatchUp()
	m.assertContractSchema()
	m.assertCategoryPerMode()
	m.assertCounterBillStamp()

	// A raw re-apply (as an edited file would re-run) changes no row.
	var file string
	steps, _ := migrations.All()
	for _, f := range steps {
		if strings.HasPrefix(f.Name, "0063_") {
			file = f.SQL
		}
	}
	m.exec(`update workspaces set vertical='pet_shop' where id=$1`, msGen)
	before := m.stamps()
	m.exec(file)
	if after := m.stamps(); fmt.Sprint(after) != fmt.Sprint(before) {
		t.Errorf("re-applying 0063 changed rows:\nbefore %v\nafter  %v", before, after)
	}
}

// seedDeployGap writes what old code wrote after 0062 and before S2a/S2b.
func (m *modeSepDB) seedDeployGap() {
	m.t.Helper()
	m.exec(`insert into customer_profiles (id, workspace_id, phone_normalized) values
	      ($1,$4,'910000000011'), ($2,$5,'910000000012'), ($3,$4,'910000000013')`, msN, msM, msZ, msPet, msGen)
	m.exec(`insert into orders (workspace_id, source, customer_profile_id) values ($1,'counter',$2)`, msPet, msN) // trigger → pet_shop
	m.exec(`insert into messages (bot_id, wa_id, direction, body, customer_profile_id) values ('gen-bot','910000000012','in','hi',$1)`, msM)
	m.exec(`insert into marketing_templates (workspace_id, name, source) values ($1,'ss_pet_receipt','pet_pack'), ($1,'my_offer','manual')`, msPet)
}

func (m *modeSepDB) assertCatchUp() {
	m.t.Helper()
	got := m.stamps()
	for k, v := range map[string]string{
		"member:" + msN: "pet_shop", // old-code counter bill
		"member:" + msM: "",         // wrote to a Products bot
		"member:" + msZ: "",         // no evidence → Products
		"member:" + msA: "pet_shop", // had a row: untouched (no '' added)
		"member:" + msD: "|pet_shop",
		"member:" + msK: "pet_shop",
	} {
		if got[k] != v {
			m.t.Errorf("%s: vertical = %q, want %q", k, got[k], v)
		}
	}
	rows, err := m.s.pool.Query(m.ctx, `select name || '=' || vertical from marketing_templates where workspace_id=$1 order by name`, msPet)
	if err != nil {
		m.t.Fatal(err)
	}
	tpl, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		m.t.Fatal(err)
	}
	if fmt.Sprint(tpl) != "[my_offer= ss_pet_receipt=pet_shop]" {
		m.t.Errorf("templates after 0063 = %v, want the pet_pack one re-stamped pet_shop only", tpl)
	}
}

func (m *modeSepDB) assertContractSchema() {
	m.t.Helper()
	for name, want := range map[string]int{
		"bots_one_per_mode_uq":             0, // §6 step 2 deferred (founder decision)
		"bots_ws_vertical_idx":             1,
		"categories_ws_vertical_name_uniq": 1,
		"categories_ws_name_uniq":          0,
		"bots_workspace_idx":               0,
		"products_workspace_idx":           0,
		"categories_ws_pos":                0,
		"orders_workspace_idx":             1, // kept: cross-mode reads
	} {
		var n int
		if err := m.s.pool.QueryRow(m.ctx, `select count(*) from pg_indexes where indexname=$1`, name).Scan(&n); err != nil {
			m.t.Fatal(err)
		}
		if n != want {
			m.t.Errorf("index %s: count %d, want %d", name, n, want)
		}
	}
	var trig, fn int
	if err := m.s.pool.QueryRow(m.ctx, `select
	      (select count(*) from pg_trigger where tgname='orders_counter_vertical'),
	      (select count(*) from pg_proc where proname='orders_counter_vertical')`).Scan(&trig, &fn); err != nil {
		m.t.Fatal(err)
	}
	if trig != 0 || fn != 0 {
		m.t.Errorf("orders_counter_vertical: trigger=%d function=%d, want both dropped", trig, fn)
	}
	// §6 step 6 is deliberately NOT in 0063: defaults stay until every insert names the column.
	var defaults int
	if err := m.s.pool.QueryRow(m.ctx, `select count(*) from information_schema.columns
	      where column_name='vertical' and column_default is not null
	        and table_name in ('bots','products','categories','orders','scheduled_messages','marketing_campaigns')`).Scan(&defaults); err != nil {
		m.t.Fatal(err)
	}
	if defaults != 6 {
		m.t.Errorf("vertical defaults present on %d of 6 tables, want 6 (step 6 not in 0063)", defaults)
	}
	// With the trigger gone, an insert that omits vertical is Products, even a counter one.
	var v string
	if err := m.s.pool.QueryRow(m.ctx, `insert into orders (workspace_id, source) values ($1,'counter') returning vertical`, msPet).Scan(&v); err != nil {
		m.t.Fatal(err)
	}
	if v != "" {
		m.t.Errorf("raw counter insert without vertical = %q, want '' (trigger dropped)", v)
	}
	m.exec(`delete from orders where workspace_id=$1 and source='counter' and customer_profile_id is null`, msPet)
}

func (m *modeSepDB) assertCategoryPerMode() {
	m.t.Helper()
	var genID string
	if err := m.s.pool.QueryRow(m.ctx, `select id::text from categories where workspace_id=$1 and vertical='' and name='Food'`, msGen).Scan(&genID); err != nil {
		m.t.Fatal(err)
	}
	pet, err := m.s.CreateCategory(msGen, VerticalPetShop, "food")
	if err != nil {
		m.t.Fatalf("same category name in the Pets mode: %v", err)
	}
	if pet.ID == genID {
		m.t.Errorf("Pets 'food' returned the Products category %s", genID)
	}
	again, err := m.s.CreateCategory(msGen, VerticalPetShop, "FOOD")
	if err != nil || again.ID != pet.ID {
		m.t.Errorf("re-create in the same mode: id %s err %v, want %s (idempotent)", again.ID, err, pet.ID)
	}
	if err := m.s.DeleteCategory(msGen, VerticalPetShop, pet.ID); err != nil {
		m.t.Fatal(err)
	}
}

// The store stamps pet_shop itself (no trigger), even in a Products-active
// workspace; its quick item lands in the Pets catalogue too.
func (m *modeSepDB) assertCounterBillStamp() {
	m.t.Helper()
	in := CounterBillInput{OrderID: petshop.NewID(), IdempotencyKey: "contract-1", Phone: "910000000020", Name: "Asha",
		Items:       []OrderItem{{ProductID: 0, Name: "Treats", Qty: 1, AmountEach: 15000, Price: "₹150", Kind: "product"}},
		AmountPaise: 15000, Payment: petshop.PaymentCash}
	b, _, err := m.s.CreateCounterBill(m.ctx, msGen, in)
	if err != nil {
		m.t.Fatalf("CreateCounterBill: %v", err)
	}
	var ov, pv string
	if err := m.s.pool.QueryRow(m.ctx, `select o.vertical,
	      (select p.vertical from products p where p.workspace_id=o.workspace_id and p.name='Treats')
	      from orders o where o.id=$1`, b.Order.ID).Scan(&ov, &pv); err != nil {
		m.t.Fatal(err)
	}
	if ov != VerticalPetShop || pv != VerticalPetShop {
		m.t.Errorf("counter bill vertical=%q quick item vertical=%q, want pet_shop for both", ov, pv)
	}
}
