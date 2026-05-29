// Command syncbots pushes the file-based bot configs (bots/<id>/) into the
// Postgres store, overwriting the DB rows. Use it to deploy prompt/template
// edits to a Postgres-backed environment.
//
//	DATABASE_URL=... go run ./cmd/syncbots
package main

import (
	"context"
	"log"
	"os"

	"github.com/memaddev/wabot/internal/bot"
)

func main() {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		log.Fatal("DATABASE_URL is required")
	}
	dir := os.Getenv("BOTS_DIR")
	if dir == "" {
		dir = "bots"
	}

	ctx := context.Background()
	pg, err := bot.NewPostgresStore(ctx, url)
	if err != nil {
		log.Fatalf("connect postgres: %v", err)
	}
	defer pg.Close()
	if err := pg.Migrate(ctx); err != nil {
		log.Fatalf("migrate: %v", err)
	}

	fs := bot.NewFileStore(dir)
	bots, err := fs.List()
	if err != nil {
		log.Fatalf("read file bots: %v", err)
	}
	for _, b := range bots {
		if _, err := pg.Save(b); err != nil {
			log.Printf("FAILED %s: %v", b.ID, err)
			continue
		}
		log.Printf("synced %s (%s, %d templates)", b.ID, b.PhoneNumberID, len(b.Templates))
	}
}
