package bot

import (
	"context"
	"os"
	"testing"

	"github.com/memaddev/wabot/internal/marketing"
)

// TestCreateExternalOrderLive verifies the three load-bearing guarantees of an
// externally-synced order against a real Postgres:
//   - the platform-mapped status + external provenance are preserved (not forced
//     pending/unpaid),
//   - the order_notifications ledger is PRE-SEEDED for every lifecycle stage, so no
//     lifecycle WhatsApp message can ever fire for a synced order,
//   - the customer spine is enriched WITH the buyer's email; a re-poll upserts (no
//     duplicate) and a phone-less order still saves.
//
//	DATABASE_URL=... go test -run TestCreateExternalOrderLive ./internal/bot/ -v
func TestCreateExternalOrderLive(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL to run the live CreateExternalOrder integration test")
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

	var wsID string
	if err := s.pool.QueryRow(ctx,
		`insert into workspaces (owner_id, name) values (gen_random_uuid(), 'itest-extorders') returning id`,
	).Scan(&wsID); err != nil {
		t.Fatal(err)
	}
	defer s.pool.Exec(ctx, `delete from workspaces where id=$1`, wsID) // cascades to orders + profiles

	// Sync a historical, already-delivered order carrying a buyer email.
	in := Order{
		WorkspaceID:    wsID,
		CustomerName:   "Asha Rao",
		CustomerPhone:  "+91 98765 43210",
		CustomerAddr:   "12 MG Road, Pune",
		Items:          []OrderItem{{Name: "Blue Kurta", Qty: 2, AmountEach: 79950, Kind: "product"}},
		Amount:         159900,
		Status:         "delivered",
		PaymentStatus:  "paid",
		ExternalSource: "woocommerce",
		ExternalID:     "812",
		ExternalStatus: "completed",
	}
	o, err := s.CreateExternalOrder(in, "asha@example.com")
	if err != nil {
		t.Fatalf("CreateExternalOrder: %v", err)
	}

	// (1) Status + provenance preserved (not forced to pending/unpaid).
	got, err := s.GetOrderInWorkspace(wsID, o.ID)
	if err != nil {
		t.Fatalf("GetOrder: %v", err)
	}
	if got.Status != "delivered" || got.PaymentStatus != "paid" {
		t.Errorf("status/payment = %q/%q, want delivered/paid", got.Status, got.PaymentStatus)
	}
	if got.ExternalSource != "woocommerce" || got.ExternalID != "812" || got.ExternalStatus != "completed" {
		t.Errorf("provenance = %q/%q/%q", got.ExternalSource, got.ExternalID, got.ExternalStatus)
	}

	// (2) The ledger is pre-seeded for EVERY lifecycle stage — a later claim (the only
	// gate before any send) returns false, so no lifecycle message can ever fire.
	for _, ev := range marketing.AutomationEvents {
		claimed, err := s.ClaimOrderNotification(o.ID, ev)
		if err != nil {
			t.Fatalf("claim %s: %v", ev, err)
		}
		if claimed {
			t.Errorf("event %q was NOT pre-seeded — a lifecycle message could fire on a synced order", ev)
		}
	}

	// (3) Spine enriched WITH email.
	p, err := s.GetProfileByPhone(wsID, "+91 98765 43210")
	if err != nil {
		t.Fatalf("GetProfileByPhone: %v", err)
	}
	if p.Email != "asha@example.com" {
		t.Errorf("profile email = %q, want asha@example.com (email enrichment)", p.Email)
	}

	// Re-poll: same external id UPSERTs (no duplicate) and updates the status.
	in.Status = "cancelled"
	in.ExternalStatus = "cancelled"
	o2, err := s.CreateExternalOrder(in, "asha@example.com")
	if err != nil {
		t.Fatalf("re-poll CreateExternalOrder: %v", err)
	}
	if o2.ID != o.ID {
		t.Errorf("re-poll created a duplicate: %q vs %q", o2.ID, o.ID)
	}
	var count int
	if err := s.pool.QueryRow(ctx,
		`select count(*) from orders where workspace_id=$1 and external_source='woocommerce' and external_id='812'`, wsID).
		Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("order count = %d, want 1 (upsert, not duplicate)", count)
	}

	// A phone-less synced order still saves (link skipped, sync not failed).
	noPhone := Order{
		WorkspaceID: wsID, CustomerName: "Walk-in", Amount: 5000, Status: "delivered", PaymentStatus: "paid",
		ExternalSource: "woocommerce", ExternalID: "999", ExternalStatus: "completed",
	}
	if _, err := s.CreateExternalOrder(noPhone, ""); err != nil {
		t.Errorf("phone-less order should still save, got %v", err)
	}
}
