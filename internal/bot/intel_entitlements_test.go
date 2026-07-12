package bot

import (
	"context"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/products"
)

// TestEntitlementContextLive proves the S5 snapshot fields mirror the EXACT EntitledTo
// predicate: active + past_due count as live (grace), test/canceled/absent do not, and
// all_access grants every pillar. The raw Entitlements map reflects every seeded row.
// Gated on DATABASE_URL (pure SQL, 0 tokens).
//
//	DATABASE_URL=… go test -run TestEntitlementContextLive ./internal/bot/ -v
func TestEntitlementContextLive(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL to run the live entitlement-context test")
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

	newWS := func() string {
		var wsID string
		if err := s.pool.QueryRow(ctx,
			`insert into workspaces (owner_id, name) values (gen_random_uuid(),'itest-ent') returning id`).Scan(&wsID); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.pool.Exec(ctx, `delete from workspaces where id=$1`, wsID) })
		return wsID
	}
	seed := func(wsID, sku, state string) {
		if _, err := s.pool.Exec(ctx,
			`insert into workspace_products (workspace_id, sku, state) values ($1,$2,$3)`, wsID, sku, state); err != nil {
			t.Fatal(err)
		}
	}
	sorted := func(v []string) []string { sort.Strings(v); return v }

	t.Run("per-state live/not-live mirror", func(t *testing.T) {
		wsID := newWS()
		seed(wsID, string(products.WhatsApp), "active")    // live
		seed(wsID, string(products.Website), "past_due")   // live (grace)
		seed(wsID, string(products.Reviews), "test")       // not live
		seed(wsID, string(products.Instagram), "canceled") // not live
		// Marketing: no row (absent) → not live.

		ents, live := s.entitlementContext(wsID)
		wantLive := sorted([]string{string(products.WhatsApp), string(products.Website)})
		if strings.Join(sorted(live), ",") != strings.Join(wantLive, ",") {
			t.Errorf("LiveSKUs = %v, want %v", live, wantLive)
		}
		if ents[string(products.Reviews)] != "test" || ents[string(products.Instagram)] != "canceled" {
			t.Errorf("Entitlements map did not mirror the raw states: %v", ents)
		}
		if _, ok := ents[string(products.Marketing)]; ok {
			t.Errorf("absent pillar must not appear in the Entitlements map: %v", ents)
		}
	})

	t.Run("all_access grants every pillar", func(t *testing.T) {
		wsID := newWS()
		seed(wsID, string(products.AllAccess), "active")
		_, live := s.entitlementContext(wsID)
		if len(live) != len(products.Pillars) {
			t.Errorf("all_access LiveSKUs = %v, want all %d pillars", live, len(products.Pillars))
		}
	})
}
