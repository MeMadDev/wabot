package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/petshop"
)

func TestCheckOwnerEmail(t *testing.T) {
	for _, c := range []struct {
		email string
		ok    bool
	}{
		{allowedOwner, true}, {" MemadMax0309@Gmail.com ", true},
		{"", false}, {reviewerOwner, false}, {"someone@example.com", false}, {"devanshkhandelwal930@gmail.com", false},
	} {
		err := checkOwnerEmail(c.email)
		if c.ok != (err == nil) || (err != nil && !errors.Is(err, errRefused)) {
			t.Errorf("checkOwnerEmail(%q) = %v, want ok=%v", c.email, err, c.ok)
		}
	}
}

func TestDemoMarkers(t *testing.T) {
	uuidRe := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-8[0-9a-f]{3}-5eedde005eed$`)
	if re := regexp.MustCompile(demoUUIDRe); !re.MatchString(demoUUID("order", "x")) || !re.MatchString(legacyLayout(strings.Repeat("ab", 20))) ||
		re.MatchString("5eedde01-0000-4000-8000-000000000000") || re.MatchString("00000000-0000-4000-8000-5eedde005eee") {
		t.Fatal("demoUUIDRe does not match exactly the new and legacy markers")
	}
	if id := demoUUID("order", "x"); !uuidRe.MatchString(id) || id != demoUUID("order", "x") || id == demoUUID("order", "y") {
		t.Fatalf("demoUUID not a stable demo uuid: %s", id)
	}
	phoneRe := regexp.MustCompile(demoPhoneRe)
	for n := 0; n < productsCount+petsCount; n++ {
		ph := demoPhone(n)
		if marketing.NormalizePhone(ph) != ph || !phoneRe.MatchString(ph) {
			t.Fatalf("demo phone %s is not kept as-is by NormalizePhone", ph)
		}
		if petshop.ReceiptPhoneOK(ph) {
			t.Fatalf("demo phone %s passes the Indian-mobile receipt check", ph)
		}
	}
	for _, cat := range [][]item{hotelCatalogue, petCatalogue} {
		for _, it := range cat {
			if got, ok := bot.ParsePricePaise(rupees(it.Paise)); !ok || got != it.Paise {
				t.Errorf("%s: price %q parses to %d, want %d", it.Key, rupees(it.Paise), got, it.Paise)
			}
		}
	}
}

// TestModelNothingSendable builds the data set at several times of day: every
// scheduled message is terminal (sent / cancelled) and due in the past, every
// timestamp is in the past, and no bot the seeder creates has a number.
func TestModelNothingSendable(t *testing.T) {
	for _, hh := range []int{2, 9, 13, 21} {
		now := time.Date(2026, 12, 11, hh, 15, 0, 0, ist)
		m := newModel(target{WorkspaceID: "22222222-2222-4222-8222-222222222222", Name: "Paw Shop"}, now)
		m.buildProducts()
		m.buildPets()
		if len(m.sched) == 0 || len(m.orders) < 150 || len(m.profiles) != 72 {
			t.Fatalf("unexpected sizes: sched %d orders %d profiles %d", len(m.sched), len(m.orders), len(m.profiles))
		}
		for _, s := range m.sched {
			if (s.Status != "sent" && s.Status != "cancelled") || !s.Due.Before(now) || (s.Sent != nil && !s.Sent.Before(now)) {
				t.Fatalf("%02d:15: sendable scheduled row %+v", hh, s)
			}
		}
		for _, x := range m.messages {
			if !x.At.Before(now) {
				t.Fatalf("message in the future: %v", x.At)
			}
		}
		for _, o := range m.orders {
			if !o.At.Before(now) {
				t.Fatalf("order in the future: %v", o.At)
			}
		}
		if len(m.newBots) != 2 {
			t.Fatalf("want a demo bot per mode when none exists, got %d", len(m.newBots))
		}
	}
}

// ── DB-gated: needs DATABASE_URL pointing at YOUR OWN test database ──

func testDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx := context.Background()
	st, err := bot.NewPostgresStore(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	st.Close()
	db, err := connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	var real bool
	_ = db.QueryRow(ctx, `select exists (select 1 from information_schema.columns
		 where table_schema = 'auth' and table_name = 'users' and column_name = 'encrypted_password')`).Scan(&real)
	if real {
		t.Skip("auth.users is a real Supabase schema: run this test against a local test database only")
	}
	exec(t, db, `create schema if not exists auth`)
	exec(t, db, `create table if not exists auth.users (id uuid primary key, email text)`)
	return db
}

func exec(t *testing.T, db *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := db.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func scalar(t *testing.T, db *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := db.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

const (
	fxOwner = "11111111-aaaa-4aaa-8aaa-111111111111"
	fxWS    = "22222222-aaaa-4aaa-8aaa-222222222222"
)

// fixture is the test account as it is in production: a Paw Shop workspace in
// pet mode, an unbound hotel bot, and a live WhatsApp + Pets plan.
func fixture(t *testing.T, db *pgxpool.Pool) {
	t.Helper()
	cleanup := func() {
		exec(t, db, `delete from workspaces where id = $1`, fxWS)
		exec(t, db, `delete from bots where id = 'hotel-royal-orbit'`)
		exec(t, db, `delete from auth.users where id = $1 or lower(email) = $2`, fxOwner, allowedOwner)
	}
	cleanup()
	t.Cleanup(cleanup)
	exec(t, db, `insert into auth.users (id, email) values ($1, $2)`, fxOwner, allowedOwner)
	exec(t, db, `insert into workspaces (id, owner_id, name, vertical) values ($1, $2, 'Paw Shop', 'pet_shop')`, fxWS, fxOwner)
	exec(t, db, `insert into bots (id, name, workspace_id, vertical) values ('hotel-royal-orbit', 'Hotel Royal Orbit', $1, '')`, fxWS)
	exec(t, db, `insert into workspace_products (workspace_id, sku, state) values ($1, 'whatsapp', 'active'), ($1, 'pet_shop', 'active')`, fxWS)
}

func runTool(t *testing.T, db *pgxpool.Pool, o options) (string, error) {
	t.Helper()
	var buf bytes.Buffer
	err := run(context.Background(), db, o, time.Now(), &buf)
	return buf.String(), err
}

func demoTotal(t *testing.T, db *pgxpool.Pool) int {
	t.Helper()
	c, err := countDemo(context.Background(), db, fxWS)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, v := range c {
		n += v
	}
	return n
}

func TestGuardsRefuseLive(t *testing.T) {
	db := testDB(t)
	fixture(t, db)
	apply := options{OwnerEmail: allowedOwner, Apply: true}

	if _, err := runTool(t, db, options{OwnerEmail: "someone@example.com", Apply: true}); !errors.Is(err, errRefused) {
		t.Fatalf("wrong email: want refused, got %v", err)
	}
	if _, err := runTool(t, db, options{OwnerEmail: reviewerOwner, Apply: true}); !errors.Is(err, errRefused) {
		t.Fatalf("reviewer email: want refused, got %v", err)
	}
	for _, set := range []string{"phone_number_id = '123456789012345'", "access_token = 'enc:abc'", "waba_id = '999'"} {
		exec(t, db, `update bots set `+set+` where id = 'hotel-royal-orbit'`)
		out, err := runTool(t, db, apply)
		if !errors.Is(err, errRefused) || !strings.Contains(err.Error(), "hotel-royal-orbit") {
			t.Fatalf("%s: want refused naming the bot, got %v\n%s", set, err, out)
		}
		exec(t, db, `update bots set phone_number_id = null, access_token = null, waba_id = null where id = 'hotel-royal-orbit'`)
	}
	exec(t, db, `insert into instagram_connections (workspace_id) values ($1)`, fxWS)
	if _, err := runTool(t, db, apply); !errors.Is(err, errRefused) {
		t.Fatalf("instagram connected: want refused, got %v", err)
	}
	exec(t, db, `delete from instagram_connections where workspace_id = $1`, fxWS)
	if n := demoTotal(t, db); n != 0 {
		t.Fatalf("refused runs wrote %d demo rows", n)
	}

	// Dry run (the default) writes nothing; a live plan is only a warning.
	out, err := runTool(t, db, options{OwnerEmail: allowedOwner})
	if err != nil || !strings.Contains(out, "DRY RUN") || !strings.Contains(out, "WARNING: WhatsApp is live") {
		t.Fatalf("dry run: %v\n%s", err, out)
	}
	if n := demoTotal(t, db); n != 0 {
		t.Fatalf("dry run wrote %d demo rows", n)
	}
}

func TestApplyIdempotentPurgeRestores(t *testing.T) {
	db := testDB(t)
	fixture(t, db)
	ctx := context.Background()
	apply := options{OwnerEmail: allowedOwner, Apply: true}
	if out, err := runTool(t, db, apply); err != nil {
		t.Fatalf("apply: %v\n%s", err, out)
	}
	first, _ := countDemo(ctx, db, fxWS)
	out, err := runTool(t, db, apply)
	if err != nil {
		t.Fatalf("re-apply: %v", err)
	}
	ins := out[strings.Index(out, "inserted"):strings.Index(out, "demo rows now")]
	if regexp.MustCompile(`\s[1-9][0-9]*\n`).MatchString(ins) {
		t.Fatalf("re-apply inserted rows:\n%s", ins)
	}
	second, _ := countDemo(ctx, db, fxWS)
	if !sameTally(first, second) || first["orders|products"] < 40 || first["subjects|all"] < 40 || first["customer_profile_verticals|products"] != productsCount {
		t.Fatalf("counts changed or too small:\n%v\n%v", first, second)
	}
	// Both modes for the overlap customers; per-mode STOPs in both modes.
	if n := scalar(t, db, `select count(*) from (select customer_profile_id from customer_profile_verticals
		 where workspace_id = $1 group by 1 having count(*) = 2) x`, fxWS); n != productsFirst+productsCount-petsFirst {
		t.Fatalf("customers in both modes = %d", n)
	}
	if first["contact_opt_outs|products"] == 0 || first["contact_opt_outs|pets"] == 0 {
		t.Fatalf("want per-mode opt-outs in both modes: %v", first)
	}

	// Non-demo rows in the same workspace and bot must survive the purge.
	exec(t, db, `insert into products (workspace_id, name, price, vertical) values ($1, 'Real Room', '₹3,000', '')`, fxWS)
	exec(t, db, `insert into categories (workspace_id, name, vertical) values ($1, 'Real Category', '')`, fxWS)
	exec(t, db, `insert into customer_profiles (workspace_id, phone_normalized, name) values ($1, '919876543210', 'Real Person')`, fxWS)
	exec(t, db, `insert into orders (workspace_id, customer_phone, customer_name, amount) values ($1, '919876543210', 'Real Person', 100)`, fxWS)
	exec(t, db, `insert into messages (bot_id, wa_id, direction, body) values ('hotel-royal-orbit', '919876543210', 'in', 'hi')`)
	exec(t, db, `insert into marketing_contacts (workspace_id, phone, name) values ($1, '919876543210', 'Real Person')`, fxWS)

	if out, err := runTool(t, db, options{OwnerEmail: allowedOwner, Purge: true}); err != nil || !strings.Contains(out, "DRY RUN") {
		t.Fatalf("purge dry run: %v\n%s", err, out)
	}
	if !sameTally(first, mustCount(t, db)) {
		t.Fatal("purge dry run deleted rows")
	}
	if out, err := runTool(t, db, options{OwnerEmail: allowedOwner, Purge: true, Apply: true}); err != nil {
		t.Fatalf("purge: %v\n%s", err, out)
	}
	if n := demoTotal(t, db); n != 0 {
		t.Fatalf("purge left %d demo rows: %v", n, mustCount(t, db))
	}
	for _, q := range []string{
		`select count(*) from products where workspace_id = $1 and name = 'Real Room'`,
		`select count(*) from categories where workspace_id = $1 and name = 'Real Category'`,
		`select count(*) from customer_profiles where workspace_id = $1 and phone_normalized = '919876543210'`,
		`select count(*) from orders where workspace_id = $1 and customer_phone = '919876543210'`,
		`select count(*) from messages where bot_id = 'hotel-royal-orbit' and wa_id = '919876543210' and $1::uuid is not null`,
		`select count(*) from marketing_contacts where workspace_id = $1 and phone = '919876543210'`,
		`select count(*) from bots where id = 'hotel-royal-orbit' and workspace_id = $1`,
	} {
		if scalar(t, db, q, fxWS) != 1 {
			t.Errorf("non-demo row did not survive the purge: %s", q)
		}
	}
	if out, err := runTool(t, db, apply); err != nil {
		t.Fatalf("apply after purge: %v\n%s", err, out)
	}
	if again := mustCount(t, db); !sameTally(first, again) {
		t.Fatalf("purge then apply did not restore:\n%v\n%v", first, again)
	}
}

// TestNoFutureSendable: after a real apply, the scheduler worker's own claim
// (ClaimDueScheduled, asked as of 100 years from now) picks up nothing of this
// workspace, because every demo row is sent or cancelled.
func TestNoFutureSendable(t *testing.T) {
	db := testDB(t)
	fixture(t, db)
	if out, err := runTool(t, db, options{OwnerEmail: allowedOwner, Apply: true}); err != nil {
		t.Fatalf("apply: %v\n%s", err, out)
	}
	if n := scalar(t, db, `select count(*) from scheduled_messages where workspace_id = $1`, fxWS); n < 100 {
		t.Fatalf("only %d scheduled rows seeded", n)
	}
	if n := scalar(t, db, `select count(*) from scheduled_messages where workspace_id = $1
		   and (status not in ('sent', 'cancelled') or due_at > now())`, fxWS); n != 0 {
		t.Fatalf("%d demo scheduled rows are open or future", n)
	}
	st, err := bot.NewPostgresStore(context.Background(), os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	claimed, err := st.ClaimDueScheduled(context.Background(), time.Now().AddDate(100, 0, 0), 100000)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range claimed {
		if m.WorkspaceID == fxWS {
			t.Fatalf("worker claimed demo row %s (%s)", m.ID, m.Status)
		}
	}
	// No demo order can ever fire an order-lifecycle message: every stage is pre-claimed.
	if n := scalar(t, db, `select count(*) from orders o where o.workspace_id = $1 and o.id::text ~ $2
		   and (select count(*) from order_notifications n where n.order_id = o.id) <> $3`,
		fxWS, demoUUIDRe, len(marketing.AutomationEvents)); n != 0 {
		t.Fatalf("%d demo orders without a full lifecycle ledger", n)
	}
	if n := scalar(t, db, `select count(*) from bots where workspace_id = $1 and coalesce(phone_number_id, '') <> ''`, fxWS); n != 0 {
		t.Fatalf("%d bots hold a number after seeding", n)
	}
}

func mustCount(t *testing.T, db *pgxpool.Pool) tally {
	t.Helper()
	c, err := countDemo(context.Background(), db, fxWS)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func sameTally(a, b tally) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func TestBind(t *testing.T) {
	q, args := bind(`select x::uuid from t where a = :ws and b like :uuid and c = :ws and d ~ :phone`, "W")
	if q != `select x::uuid from t where a = $1 and b like $2 and c = $1 and d ~ $3` || len(args) != 3 || args[0] != "W" || args[2] != demoPhoneRe {
		t.Fatalf("bind = %q %v", q, args)
	}
}

const (
	otherOwner = "33333333-bbbb-4bbb-8bbb-333333333333"
	otherWS    = "44444444-bbbb-4bbb-8bbb-444444444444"
)

// TestBotIDCollisionRefused: another workspace already owns the exact bot id the
// seeder would create for Pets. The seed must roll back and write nothing onto
// that tenant's bot (security review M1).
func TestBotIDCollisionRefused(t *testing.T) {
	db := testDB(t)
	fixture(t, db)
	cleanup := func() {
		exec(t, db, `delete from messages where bot_id in (select id from bots where workspace_id = $1)`, otherWS)
		exec(t, db, `delete from bots where workspace_id = $1`, otherWS)
		exec(t, db, `delete from workspaces where id = $1`, otherWS)
		exec(t, db, `delete from auth.users where id = $1`, otherOwner)
	}
	cleanup()
	t.Cleanup(cleanup)
	id := demoBotID(modePets, fxWS)
	exec(t, db, `insert into auth.users (id, email) values ($1, 'other@example.com')`, otherOwner)
	exec(t, db, `insert into workspaces (id, owner_id, name, vertical) values ($1, $2, 'Other', 'pet_shop')`, otherWS, otherOwner)
	exec(t, db, `insert into bots (id, name, workspace_id, vertical) values ($1, 'Other slug bot', $2, 'pet_shop')`, id, otherWS)

	out, err := runTool(t, db, options{OwnerEmail: allowedOwner, Apply: true})
	if !errors.Is(err, errRefused) || !strings.Contains(err.Error(), id) {
		t.Fatalf("want refused naming %s, got %v\n%s", id, err, out)
	}
	for _, q := range []string{
		`select count(*) from messages where bot_id = $1`,
		`select count(*) from events where bot_id = $1`,
		`select count(*) from conversation_state where bot_id = $1`,
		`select count(*) from contact_opt_outs where bot_id = $1`,
	} {
		if n := scalar(t, db, q, id); n != 0 {
			t.Errorf("CROSS-TENANT WRITE: %s = %d", q, n)
		}
	}
	if n := scalar(t, db, `select count(*) from bots where id = $1 and workspace_id = $2`, id, otherWS); n != 1 {
		t.Errorf("the other workspace's bot changed hands")
	}
	if n := demoTotal(t, db); n != 0 {
		t.Fatalf("refused seed wrote %d demo rows", n)
	}
}

// TestPurgeKeepsBoundDemoBot: a demo bot bound to a number after seeding keeps
// its row, while every demo data row (its messages too) is deleted; a
// seeddemo-* bot the seeder did not create is left alone.
func TestPurgeKeepsBoundDemoBot(t *testing.T) {
	db := testDB(t)
	fixture(t, db)
	const foreign = "seeddemo-not-ours"
	t.Cleanup(func() { exec(t, db, `delete from bots where id = $1`, foreign) })
	if out, err := runTool(t, db, options{OwnerEmail: allowedOwner, Apply: true}); err != nil {
		t.Fatalf("apply: %v\n%s", err, out)
	}
	exec(t, db, `insert into bots (id, name, workspace_id, vertical) values ($1, 'Not seeded', $2, '')`, foreign, fxWS)
	pets := demoBotID(modePets, fxWS)
	if n := scalar(t, db, `select count(*) from messages where bot_id = $1 and wa_message_id like $2`, pets, demoWamidLike); n == 0 {
		t.Fatal("seed wrote no messages on the demo pets bot")
	}
	exec(t, db, `update bots set whatsapp_number = '+91 98765 43210' where id = $1`, pets)

	out, err := runTool(t, db, options{OwnerEmail: allowedOwner, Purge: true, Apply: true})
	if err != nil || !strings.Contains(out, "WARNING: demo bot(s) "+pets) {
		t.Fatalf("purge with a bound demo bot: %v\n%s", err, out)
	}
	left := mustCount(t, db)
	if len(left) != 1 || left["bots|pets"] != 1 {
		t.Fatalf("purge left more than the bound bot: %v", left)
	}
	if n := scalar(t, db, `select count(*) from bots where id = $1 and workspace_id = $2 and whatsapp_number <> ''`, pets, fxWS); n != 1 {
		t.Fatal("the bound demo bot was deleted or changed")
	}
	if n := scalar(t, db, `select count(*) from messages where bot_id = $1`, pets); n != 0 {
		t.Fatalf("%d messages left on the bound demo bot", n)
	}
	if n := scalar(t, db, `select count(*) from bots where id = $1`, foreign); n != 1 {
		t.Fatal("purge deleted a seeddemo-* bot the seeder did not create")
	}
	exec(t, db, `delete from bots where id = $1`, pets)
}

// TestAssertCannotSendInTx: the in-transaction re-check covers every
// send-capability fact the pre-check covers (security review m1).
func TestAssertCannotSendInTx(t *testing.T) {
	db := testDB(t)
	fixture(t, db)
	ctx := context.Background()
	check := func() error {
		tx, err := db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx) //nolint:errcheck
		return assertCannotSend(ctx, tx, fxWS)
	}
	if err := check(); err != nil {
		t.Fatalf("clean workspace: %v", err)
	}
	for _, set := range []string{"phone_number_id = '1'", "access_token = 'enc:x'", "waba_id = '9'", "whatsapp_number = '+91 98765 43210'"} {
		exec(t, db, `update bots set `+set+` where id = 'hotel-royal-orbit'`)
		if err := check(); !errors.Is(err, errRefused) || !strings.Contains(err.Error(), "hotel-royal-orbit") {
			t.Errorf("%s: want refused naming the bot, got %v", set, err)
		}
		exec(t, db, `update bots set phone_number_id = null, access_token = null, waba_id = null, whatsapp_number = null where id = 'hotel-royal-orbit'`)
	}
	exec(t, db, `insert into instagram_connections (workspace_id) values ($1)`, fxWS)
	if err := check(); !errors.Is(err, errRefused) || !strings.Contains(err.Error(), "Instagram") {
		t.Errorf("instagram: want refused, got %v", err)
	}
	exec(t, db, `delete from instagram_connections where workspace_id = $1`, fxWS)
	t.Cleanup(func() { exec(t, db, `delete from bots where id = $1 and workspace_id = $2`, bot.MeeraBotID, fxWS) })
	if scalar(t, db, `select count(*) from bots where id = $1`, bot.MeeraBotID) == 0 {
		exec(t, db, `insert into bots (id, name, workspace_id, vertical) values ($1, 'Meera', $2, '')`, bot.MeeraBotID, fxWS)
		if err := check(); !errors.Is(err, errRefused) || !strings.Contains(err.Error(), bot.MeeraBotID) {
			t.Errorf("meera bot: want refused, got %v", err)
		}
	}
}

// legacyLayout is the id layout seeded before 2026-12-11: the marker in the
// first group, which the CRM shows as the order number.
func legacyLayout(h string) string {
	return fmt.Sprintf("%s-%s-4%s-8%s-%s", legacyUUIDPrefix, h[0:4], h[4:7], h[7:10], h[10:22])
}

// TestLegacyMarkerPurgeThenReseed: data seeded under the old id layout is
// counted and purged in full (including rows only the id marker identifies),
// a new seed refuses while it remains, and the new layout gives distinct
// visible order numbers that purge still finds.
func TestLegacyMarkerPurgeThenReseed(t *testing.T) {
	db := testDB(t)
	fixture(t, db)
	apply := options{OwnerEmail: allowedOwner, Apply: true}
	purgeApply := options{OwnerEmail: allowedOwner, Purge: true, Apply: true}

	newLayout := uuidLayout
	uuidLayout = legacyLayout
	out, err := runTool(t, db, apply)
	uuidLayout = newLayout
	if err != nil {
		t.Fatalf("legacy apply: %v\n%s", err, out)
	}
	// A legacy order whose phone is not a demo phone: only the id marker finds it.
	legacyOrder := legacyLayout(strings.Repeat("cd", 20))
	exec(t, db, `insert into orders (id, workspace_id, customer_phone, customer_name, amount) values ($1, $2, '919800000001', 'Demo', 100)`, legacyOrder, fxWS)
	legacy := scalar(t, db, `select count(*) from orders where workspace_id = $1 and id::text like $2`, fxWS, legacyUUIDLike)
	if legacy < 150 || scalar(t, db, `select count(*) from orders where workspace_id = $1 and id::text !~ $2`, fxWS, "^"+legacyUUIDPrefix+"-") != 0 {
		t.Fatalf("legacy seed: %d legacy orders, or some orders not in the legacy layout", legacy)
	}
	c := mustCount(t, db)
	if c["categories|products"] == 0 || c["marketing_campaigns|products"]+c["marketing_campaigns|pets"] == 0 {
		t.Fatalf("legacy id-only rows not counted: %v", c)
	}

	if out, err := runTool(t, db, apply); !errors.Is(err, errRefused) || !strings.Contains(err.Error(), "--purge --apply") {
		t.Fatalf("new seed beside legacy rows: want refused, got %v\n%s", err, out)
	}
	if out, _ := runTool(t, db, options{OwnerEmail: allowedOwner}); !strings.Contains(out, "old id marker") {
		t.Fatalf("dry run does not warn about legacy rows:\n%s", out)
	}
	if out, err := runTool(t, db, purgeApply); err != nil {
		t.Fatalf("purge: %v\n%s", err, out)
	}
	if n := demoTotal(t, db); n != 0 {
		t.Fatalf("purge left %d demo rows: %v", n, mustCount(t, db))
	}
	if n := scalar(t, db, `select count(*) from orders where id = $1`, legacyOrder); n != 0 {
		t.Fatal("purge missed the legacy order identified only by its id")
	}
	if n := scalar(t, db, `select count(*) from customer_profiles where workspace_id = $1`, fxWS); n != 0 {
		t.Fatalf("%d profiles left after purge", n)
	}

	out, err = runTool(t, db, apply)
	if err != nil {
		t.Fatalf("new apply: %v\n%s", err, out)
	}
	first8 := map[string]bool{}
	total := 0
	rows, err := db.Query(context.Background(), `select left(id::text, 8) from orders where workspace_id = $1`, fxWS)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			t.Fatal(err)
		}
		first8[p] = true
		total++
	}
	rows.Close()
	t.Logf("visible order numbers: %d distinct of %d orders", len(first8), total)
	if total < 150 || len(first8)*100 < total*95 || first8[legacyUUIDPrefix] {
		t.Fatalf("visible order numbers: %d distinct of %d", len(first8), total)
	}
	seeded := mustCount(t, db)
	out, err = runTool(t, db, apply)
	if err != nil {
		t.Fatalf("re-apply: %v", err)
	}
	if ins := out[strings.Index(out, "inserted"):strings.Index(out, "demo rows now")]; regexp.MustCompile(`\s[1-9][0-9]*\n`).MatchString(ins) {
		t.Fatalf("re-apply inserted rows:\n%s", ins)
	}
	if !sameTally(seeded, mustCount(t, db)) {
		t.Fatal("re-apply changed the demo counts")
	}
	if out, err := runTool(t, db, purgeApply); err != nil {
		t.Fatalf("purge new: %v\n%s", err, out)
	}
	if n := demoTotal(t, db); n != 0 {
		t.Fatalf("purge left %d new-layout demo rows: %v", n, mustCount(t, db))
	}
	if n := scalar(t, db, `select count(*) from orders where workspace_id = $1`, fxWS); n != 0 {
		t.Fatalf("%d new-layout orders left after purge", n)
	}
}
