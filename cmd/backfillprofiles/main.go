// Command backfillprofiles populates the unified customer spine (customer_profiles)
// from existing orders/contacts/reviews/conversations and stamps each source row's
// customer_profile_id. Idempotent — safe to re-run. One-time after migration 0010.
//
//	set -a; source .env; set +a && go run ./cmd/backfillprofiles
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/memaddev/wabot/internal/bot"
)

func main() {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		fmt.Println("DATABASE_URL is required")
		os.Exit(1)
	}
	ctx := context.Background()
	store, err := bot.NewPostgresStore(ctx, url)
	if err != nil {
		fmt.Println("connect:", err)
		os.Exit(1)
	}
	defer store.Close()
	if err := store.Migrate(ctx); err != nil {
		fmt.Println("migrate:", err)
		os.Exit(1)
	}

	fmt.Println("backfilling customer profiles…")
	rep, err := store.BackfillProfiles(ctx)
	if err != nil {
		fmt.Println("backfill error:", err)
		os.Exit(1)
	}
	out, _ := json.MarshalIndent(rep, "", "  ")
	fmt.Println(string(out))
}
