package bot

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestLenientPriceToPaise(t *testing.T) {
	cases := map[string]int64{
		"₹1,799":    179900,
		"₹500":      50000,
		"From ₹500": 50000,
		"1299":      129900,
		"₹99.50":    9950,
		"":          0,
		"call us":   0,
		"₹1,00,000": 10000000, // Indian grouping
	}
	for in, want := range cases {
		if got := LenientPriceToPaise(in); got != want {
			t.Errorf("LenientPriceToPaise(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestNormalizeKind(t *testing.T) {
	if NormalizeKind("service") != "service" {
		t.Error("service should pass through")
	}
	for _, k := range []string{"", "product", "garbage"} {
		if NormalizeKind(k) != "product" {
			t.Errorf("NormalizeKind(%q) should default to product", k)
		}
	}
}

func TestValidOrderStatus(t *testing.T) {
	if !ValidOrderStatus("shipped") {
		t.Error("shipped should be valid")
	}
	if ValidOrderStatus("teleported") {
		t.Error("teleported should be invalid")
	}
}

// TestOrderScheduledAtRoundTripLive proves scheduled_at persists and round-trips
// through CreateOrder → orderSelect/scanOrder against a real Postgres: a timed
// booking keeps its exact UTC instant, and a product order (nil) stays SQL NULL
// (nil), so every pre-column order is 100% preserved. Uses a throwaway workspace
// (cascade-deleted) so it never touches the live bot or real data.
//
//	DATABASE_URL=... go test -run TestOrderScheduledAtRoundTripLive ./internal/bot/ -v
func TestOrderScheduledAtRoundTripLive(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL to run the live scheduled_at round-trip test")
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
		`insert into workspaces (owner_id, name) values (gen_random_uuid(), 'itest-scheduled') returning id`,
	).Scan(&wsID); err != nil {
		t.Fatal(err)
	}
	defer s.pool.Exec(ctx, `delete from workspaces where id=$1`, wsID) // cascades to orders

	// 1. A timed booking: the exact UTC instant must survive the round-trip.
	when := time.Now().Add(72 * time.Hour).UTC().Truncate(time.Second)
	booking, err := s.CreateOrder(Order{
		WorkspaceID: wsID, Source: "web", Kind: "booking",
		CustomerName: "Asha", CustomerPhone: "919876500001",
		ScheduledAt: &when, Currency: "INR",
	})
	if err != nil {
		t.Fatalf("create booking: %v", err)
	}
	if booking.ScheduledAt == nil || !booking.ScheduledAt.Equal(when) {
		t.Fatalf("CreateOrder returned scheduled_at %v, want %v", booking.ScheduledAt, when)
	}
	got, err := s.GetOrder(booking.ID)
	if err != nil {
		t.Fatalf("get booking: %v", err)
	}
	if got.ScheduledAt == nil {
		t.Fatal("scheduled_at lost on read (got nil)")
	}
	if !got.ScheduledAt.Equal(when) {
		t.Errorf("read scheduled_at = %v, want %v (instant must survive)", got.ScheduledAt.UTC(), when)
	}

	// 2. A product order with no time: nil must persist as SQL NULL and read back
	//    as nil — scanOrder handles NULL and existing behaviour is preserved.
	product, err := s.CreateOrder(Order{
		WorkspaceID: wsID, Source: "web", Kind: "order",
		CustomerName: "Ravi", CustomerPhone: "919876500002",
		Currency: "INR",
	})
	if err != nil {
		t.Fatalf("create product order: %v", err)
	}
	if product.ScheduledAt != nil {
		t.Errorf("product order carried a time: %v", product.ScheduledAt)
	}
	gotProduct, err := s.GetOrder(product.ID)
	if err != nil {
		t.Fatalf("get product order: %v", err)
	}
	if gotProduct.ScheduledAt != nil {
		t.Errorf("untimed order read back non-nil: %v (NULL must stay nil)", gotProduct.ScheduledAt)
	}

	// 3. The workspace list read path (ListOrdersByWorkspace) also carries the
	//    instant for the booking and nil for the product order.
	list, err := s.ListOrdersByWorkspace(wsID, "")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	seen := map[string]*time.Time{}
	for _, o := range list {
		seen[o.ID] = o.ScheduledAt
	}
	if v, ok := seen[booking.ID]; !ok || v == nil || !v.Equal(when) {
		t.Errorf("list booking scheduled_at = %v, want %v", v, when)
	}
	if v, ok := seen[product.ID]; !ok || v != nil {
		t.Errorf("list product scheduled_at = %v, want nil", v)
	}
}
