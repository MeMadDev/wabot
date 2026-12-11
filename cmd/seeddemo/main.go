// Command seeddemo fills the test account's workspace with believable demo data
// in BOTH modes (Products = the hotel, Pets = the pet shop) so every screen can be
// tested, and removes it again. It can never cause a real WhatsApp message:
//
//   - only memadmax0309@gmail.com (never the reviewer account) — guard 1;
//   - refuses if any bot of the workspace holds a number or send credentials, or
//     an Instagram account is connected; a live plan is only a warning — guard 2;
//   - demo phones are 91 5xxxx xxxxx (not an Indian mobile series) — guard 3;
//   - every scheduled message is sent/cancelled and due in the past; every demo
//     order has all lifecycle stages pre-claimed — guard 4;
//   - deterministic ids + ON CONFLICT DO NOTHING: re-running changes nothing — 5.
//
// Dry run by default; nothing is written without --apply. It never migrates.
//
//	DATABASE_URL=... go run ./cmd/seeddemo --owner-email memadmax0309@gmail.com            # dry run
//	DATABASE_URL=... go run ./cmd/seeddemo --owner-email memadmax0309@gmail.com --apply    # seed
//	DATABASE_URL=... go run ./cmd/seeddemo --owner-email memadmax0309@gmail.com --purge --apply
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	var o options
	flag.StringVar(&o.OwnerEmail, "owner-email", "", "account to seed (only "+allowedOwner+")")
	dry := flag.Bool("dry-run", true, "print what would change (the default); writes need --apply")
	flag.BoolVar(&o.Apply, "apply", false, "write (seed, or delete with --purge)")
	flag.BoolVar(&o.Purge, "purge", false, "delete the demo rows instead of seeding")
	flag.Parse()
	// --dry-run is on unless --apply is given; an explicit --dry-run wins over --apply.
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "dry-run" && *dry {
			o.Apply = false
		}
	})

	// DATABASE_URL is read directly, like the other one-shot cmd tools
	// (backfillprofiles): config.Load would demand the server's WhatsApp/LLM env.
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		fail(errors.New("DATABASE_URL is required"))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	db, err := connect(ctx, url)
	if err != nil {
		fail(err)
	}
	defer db.Close()
	if err := run(ctx, db, o, time.Now(), os.Stdout); err != nil {
		fail(err)
	}
}

func connect(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	cfg.MaxConns = 2
	cfg.ConnConfig.ConnectTimeout = 10 * time.Second
	// No named prepared statements: works through a transaction-mode pooler too.
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeExec
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}
	if err := db.Ping(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("connect: %w", err)
	}
	return db, nil
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "seeddemo:", err)
	os.Exit(1)
}
