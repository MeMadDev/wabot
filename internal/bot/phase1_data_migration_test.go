package bot

import (
	"context"
	"os"
	"strings"
	"testing"
)

// Migration 0043 (one-time Phase 1 data): grandfathers bots that were already live,
// sets the Phase 1 price book, and updates ONLY Meera's prompt + templates.
func TestPhase1DataMigrationLive(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL (local test Postgres) to run")
	}
	ctx := context.Background()
	s, err := NewPostgresStore(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	sql, err := os.ReadFile("../../migrations/0043_phase1_golive_data.sql")
	if err != nil {
		t.Fatal(err)
	}
	mk := func(name string) string {
		var id string
		if err := s.pool.QueryRow(ctx, `insert into workspaces (owner_id, name) values (gen_random_uuid(), $1) returning id`, name).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	live, canceled, meeraWS := mk("itest-gf-live"), mk("itest-gf-canceled"), mk("itest-gf-meera")
	t.Cleanup(func() {
		_, _ = s.pool.Exec(ctx, `delete from bots where id in ('itest-gf-a','itest-gf-b','smartseller-assistant') and workspace_id = any($1)`, []string{live, canceled, meeraWS})
		_, _ = s.pool.Exec(ctx, `delete from workspaces where id = any($1)`, []string{live, canceled, meeraWS})
	})
	bot := func(id, ws, phone string) {
		if _, err := s.pool.Exec(ctx,
			`insert into bots (id, name, phone_number_id, system_prompt, templates, workspace_id, public_enabled)
			 values ($1, $1, $2, 'old prompt', '[]'::jsonb, $3, true)`, id, phone, ws); err != nil {
			t.Fatal(err)
		}
	}
	_, _ = s.pool.Exec(ctx, `delete from bots where id in ('itest-gf-a','itest-gf-b') or phone_number_id like 'itest-pn-%'`)
	bot("itest-gf-a", live, "itest-pn-a")
	bot("itest-gf-b", canceled, "itest-pn-b")
	_, _ = s.pool.Exec(ctx, `delete from bots where id='smartseller-assistant'`)
	bot("smartseller-assistant", meeraWS, "itest-pn-meera")
	_, _ = s.pool.Exec(ctx, `insert into workspace_products (workspace_id, sku, state) values ($1, 'whatsapp', 'canceled')`, canceled)

	for i := 0; i < 2; i++ { // a second run must change nothing more
		if _, err := s.pool.Exec(ctx, string(sql)); err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
	}

	if ok, _ := s.EntitledTo(live, "whatsapp"); !ok {
		t.Error("a connected bot without a plan must be grandfathered live")
	}
	if ok, _ := s.EntitledTo(meeraWS, "whatsapp"); !ok {
		t.Error("Meera's workspace must be grandfathered live")
	}
	if ok, _ := s.EntitledTo(canceled, "whatsapp"); ok {
		t.Error("a canceled plan must stay canceled")
	}
	var events int
	_ = s.pool.QueryRow(ctx, `select count(*) from billing_events where workspace_id=$1 and razorpay_ref='phase1-grandfather'`, live).Scan(&events)
	if events != 1 {
		t.Errorf("grandfather logged %d times, want 1 (re-run must not duplicate)", events)
	}

	var m, y, q int64
	var st string
	_ = s.pool.QueryRow(ctx, `select monthly_paise, yearly_paise, quarterly_paise, status from product_pricing where sku='whatsapp'`).Scan(&m, &y, &q, &st)
	if m != 99900 || y != 0 || q != 249900 || st != "live" {
		t.Errorf("whatsapp price = %d/%d/%d %s", m, y, q, st)
	}
	var soon int
	_ = s.pool.QueryRow(ctx, `select count(*) from product_pricing where sku in ('website','reviews','instagram','marketing','all_access') and status <> 'coming_soon'`).Scan(&soon)
	if soon != 0 {
		t.Errorf("%d non-Phase-1 products not coming soon", soon)
	}

	b, err := s.Get("smartseller-assistant")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.SystemPrompt, "₹999/month") || len(b.Templates) != 12 {
		t.Errorf("Meera not updated: prompt has ₹999=%v, templates=%d", strings.Contains(b.SystemPrompt, "₹999/month"), len(b.Templates))
	}
	if b.PhoneNumberID != "itest-pn-meera" || !b.PublicEnabled {
		t.Errorf("Meera's binding/public flag changed: phone=%q public=%v", b.PhoneNumberID, b.PublicEnabled)
	}
	if err := ValidateTemplates(b.Templates); err != nil {
		t.Errorf("Meera's stored templates invalid: %v", err)
	}
}
