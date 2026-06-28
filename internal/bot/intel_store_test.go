package bot

import (
	"context"
	"os"
	"testing"

	"github.com/memaddev/wabot/internal/intel"
	"github.com/memaddev/wabot/internal/llm"
)

// TestBrainGenerateBriefLive exercises the whole Brain end-to-end against a real
// Postgres + Gemini: seeded agents → BusinessSnapshot from the spine → agents run →
// ranked recommendations → synthesized summary → persisted. Uses a throwaway workspace
// with realistic data and cleans up. Gated on DATABASE_URL + GEMINI_API_KEY.
//
//	DATABASE_URL=… GEMINI_API_KEY=… go test -run TestBrainGenerateBriefLive ./internal/bot/ -v
func TestBrainGenerateBriefLive(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	key := os.Getenv("GEMINI_API_KEY")
	if url == "" || key == "" {
		t.Skip("set DATABASE_URL and GEMINI_API_KEY to run the live Brain test")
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

	// Throwaway workspace with a growth goal.
	var wsID string
	if err := s.pool.QueryRow(ctx,
		`insert into workspaces (owner_id, name, growth_goals)
		 values (gen_random_uuid(), 'itest-brain', 'Grow repeat customers and recover lost sales')
		 returning id`).Scan(&wsID); err != nil {
		t.Fatal(err)
	}
	defer s.pool.Exec(ctx, `delete from workspaces where id=$1`, wsID)

	// A customer with a paid order 40 days ago (win-back candidate) + a recent unpaid
	// order (abandoned), linked to one profile.
	var pid string
	if err := s.pool.QueryRow(ctx,
		`insert into customer_profiles (workspace_id, phone_normalized, name, channels)
		 values ($1,'919812345678','Test Buyer','{whatsapp,website}') returning id`, wsID).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx,
		`insert into orders (workspace_id, source, customer_name, customer_phone, customer_profile_id, amount, status, payment_status, created_at)
		 values ($1,'web','Test Buyer','919812345678',$2, 250000, 'confirmed','paid', now()-interval '40 days')`, wsID, pid); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx,
		`insert into orders (workspace_id, source, customer_name, customer_phone, customer_profile_id, amount, status, payment_status)
		 values ($1,'web','Test Buyer','919812345678',$2, 180000, 'pending','unpaid')`, wsID, pid); err != nil {
		t.Fatal(err)
	}

	// Tiered Gemini: flash for fast, pro for smart.
	models := intel.Models{
		Fast:  llm.NewGemini(key, ""),
		Smart: llm.NewGemini(key, "gemini-2.5-pro"),
	}
	engine := intel.New(s, models)

	brief, err := engine.GenerateBrief(ctx, wsID)
	if err != nil {
		t.Fatalf("generate brief: %v", err)
	}

	// Snapshot reflects the seeded data.
	if brief.Snapshot.CustomersTotal != 1 {
		t.Errorf("customers_total = %d, want 1", brief.Snapshot.CustomersTotal)
	}
	if brief.Snapshot.OrdersTotal != 2 || brief.Snapshot.OrdersPaid != 1 {
		t.Errorf("orders total/paid = %d/%d, want 2/1", brief.Snapshot.OrdersTotal, brief.Snapshot.OrdersPaid)
	}
	if brief.Snapshot.AbandonedCount != 1 {
		t.Errorf("abandoned = %d, want 1", brief.Snapshot.AbandonedCount)
	}
	if brief.Snapshot.WinBackCount != 1 {
		t.Errorf("winback = %d, want 1 (paid order 40d ago)", brief.Snapshot.WinBackCount)
	}
	if brief.Summary == "" {
		t.Error("brief summary should not be empty")
	}
	// Every recommendation must reference a REAL capability (no hallucinated actions).
	for _, r := range brief.Recommendations {
		if !intel.ValidCapability(r.CapabilityID) {
			t.Errorf("recommendation has invalid capability: %q", r.CapabilityID)
		}
		if r.ID == "" {
			t.Error("recommendation not persisted (no id)")
		}
	}
	// The brief persisted.
	var n int
	s.pool.QueryRow(ctx, `select count(*) from business_briefs where workspace_id=$1`, wsID).Scan(&n)
	if n != 1 {
		t.Errorf("business_briefs rows = %d, want 1", n)
	}
	t.Logf("brief summary: %s", brief.Summary)
	t.Logf("recommendations: %d", len(brief.Recommendations))
}
