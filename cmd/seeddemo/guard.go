package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/products"
)

// allowedOwner is the only account this tool may seed (the test account,
// docs/kb/STATE.md). reviewerOwner hosts Meera and must never get test data.
const (
	allowedOwner  = "memadmax0309@gmail.com"
	reviewerOwner = "smartseller.service@gmail.com"
)

// errRefused wraps every guard refusal (the tool exits non-zero, writes nothing).
var errRefused = errors.New("refused")

func refuse(format string, a ...any) error {
	return fmt.Errorf("%w: %s", errRefused, fmt.Sprintf(format, a...))
}

// checkOwnerEmail is guard 1: only the test account, never the reviewer account.
func checkOwnerEmail(email string) error {
	e := strings.ToLower(strings.TrimSpace(email))
	switch {
	case e == "":
		return refuse("--owner-email is required")
	case e == reviewerOwner:
		return refuse("%s is the reviewer account that hosts Meera; it must never get demo data", reviewerOwner)
	case e != allowedOwner:
		return refuse("only %s may be seeded (got %q)", allowedOwner, email)
	}
	return nil
}

// target is the workspace being seeded and its bots by mode.
type target struct {
	WorkspaceID string
	Name        string
	Vertical    string
	OwnerID     string
	// ProductsBot / PetsBot: an existing (non-demo) bot of that mode, "" = none
	// (the seeder then creates a demo bot for the mode).
	ProductsBot     string
	ProductsBotName string
	PetsBot         string
}

// resolveTarget finds the owner's workspace (owner_id is unique per workspace).
func resolveTarget(ctx context.Context, db *pgxpool.Pool, email string) (target, error) {
	var t target
	err := db.QueryRow(ctx, `
		select w.id::text, w.name, w.vertical, w.owner_id::text
		  from auth.users u join workspaces w on w.owner_id = u.id
		 where lower(u.email) = lower($1)`, email).Scan(&t.WorkspaceID, &t.Name, &t.Vertical, &t.OwnerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, refuse("no workspace for %s", email)
	}
	if err != nil {
		return t, fmt.Errorf("find workspace: %w", err)
	}
	rows, err := db.Query(ctx, `select id, name, vertical from bots
		 where workspace_id = $1 and id not like $2 order by created_at, id`, t.WorkspaceID, demoBotLike)
	if err != nil {
		return t, fmt.Errorf("list bots: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, name, v string
		if err := rows.Scan(&id, &name, &v); err != nil {
			return t, err
		}
		switch {
		case v == modeProducts && (t.ProductsBot == "" || id == "hotel-royal-orbit"):
			t.ProductsBot, t.ProductsBotName = id, name
		case v == modePets && t.PetsBot == "":
			t.PetsBot = id
		}
	}
	return t, rows.Err()
}

// checkCannotSend is guard 2: refuse unless nothing in the workspace can put a
// message on WhatsApp (or Instagram): no bot with a number, token, WABA or
// display number (MarketingCreds needs a bot with a phone_number_id); no
// Instagram connection. A live WhatsApp plan (products.Satisfies(WhatsApp):
// whatsapp, all-access or a live SmartSeller Pets entitlement, state active or
// past_due — EntitledTo) is allowed, since without a number nothing can be
// sent, but it is returned as a warning (orchestrator ruling 2026-12-11).
func checkCannotSend(ctx context.Context, db *pgxpool.Pool, wsID string) ([]string, error) {
	why, err := sendBlockers(ctx, db, wsID)
	if err != nil {
		return nil, err
	}
	skus := []string{}
	for _, s := range products.Satisfies(products.WhatsApp) {
		skus = append(skus, string(s))
	}
	rows, err := db.Query(ctx, `select sku || ' (' || state || ')' from workspace_products
		 where workspace_id = $1 and state in ('active', 'past_due') and sku = any($2) order by sku`, wsID, skus)
	if err != nil {
		return nil, fmt.Errorf("check entitlements: %w", err)
	}
	live, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("check entitlements: %w", err)
	}
	if len(why) > 0 {
		return nil, refuse("this workspace could send real messages:\n  - %s", strings.Join(why, "\n  - "))
	}
	var warn []string
	if len(live) > 0 {
		warn = append(warn, fmt.Sprintf("WhatsApp is live (entitled) via %s. Allowed: no bot holds a number or send credentials, "+
			"so nothing can be sent. Do NOT bind a number to this workspace while demo data is in it; run --purge first.", strings.Join(live, ", ")))
	}
	return warn, nil
}

// botBoundSQL is true for a bot that holds a WhatsApp number or send credentials.
const botBoundSQL = `(coalesce(phone_number_id, '') <> '' or coalesce(access_token, '') <> ''
	or coalesce(waba_id, '') <> '' or coalesce(whatsapp_number, '') <> '')`

// querier is a pool or a transaction.
type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// sendBlockers lists what in the workspace could put a message on WhatsApp or
// Instagram: a bound bot (botBoundSQL), the Meera bot, an Instagram connection.
// The pre-check and the in-transaction re-check both use it.
func sendBlockers(ctx context.Context, q querier, wsID string) ([]string, error) {
	var why []string
	rows, err := q.Query(ctx, `select id from bots where workspace_id = $1 and (`+botBoundSQL+` or id = $2)
		 order by id`, wsID, bot.MeeraBotID)
	if err != nil {
		return nil, fmt.Errorf("check bots: %w", err)
	}
	bound, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("check bots: %w", err)
	}
	if len(bound) > 0 {
		why = append(why, fmt.Sprintf("bot(s) bound to WhatsApp or holding send credentials: %s", strings.Join(bound, ", ")))
	}
	var ig int
	if err := q.QueryRow(ctx, `select count(*) from instagram_connections where workspace_id = $1`, wsID).Scan(&ig); err != nil {
		return nil, fmt.Errorf("check instagram: %w", err)
	}
	if ig > 0 {
		why = append(why, "an Instagram account is connected")
	}
	return why, nil
}

// assertBotsOwned checks, inside the seeding transaction after the bots insert,
// that every bot the demo rows point at exists and belongs to workspace ws. Bot
// ids are global: a seeddemo-* id another workspace already owns makes the
// insert a no-op, and the demo messages would land on that tenant's bot.
func assertBotsOwned(ctx context.Context, tx pgx.Tx, ws string, ids []string) error {
	rows, err := tx.Query(ctx, `select id, workspace_id::text from bots where id = any($1) for share`, ids)
	if err != nil {
		return fmt.Errorf("check bot owners: %w", err)
	}
	owner := map[string]string{}
	err = forEach(rows, func(r pgx.Rows) error {
		var id string
		var w *string
		if err := r.Scan(&id, &w); err != nil {
			return err
		}
		owner[id] = ""
		if w != nil {
			owner[id] = *w
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("check bot owners: %w", err)
	}
	var bad []string
	for _, id := range ids {
		switch o, ok := owner[id]; {
		case !ok:
			bad = append(bad, id+" (missing)")
		case o != ws:
			bad = append(bad, id+" (belongs to another workspace)")
		}
	}
	if len(bad) > 0 {
		return refuse("rolled back: demo bot id(s) not owned by this workspace: %s", strings.Join(bad, ", "))
	}
	return nil
}

func forEach(rows pgx.Rows, f func(pgx.Rows) error) error {
	defer rows.Close()
	for rows.Next() {
		if err := f(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// requiredRelations must exist: the schema this tool writes (migrations 0062).
// The tool never migrates (a local tree may hold migrations prod has not run).
var requiredRelations = []string{"customer_profile_verticals", "contact_opt_outs", "subjects", "scheduled_messages", "contact_consents"}

func checkSchema(ctx context.Context, db *pgxpool.Pool) error {
	for _, r := range requiredRelations {
		var ok bool
		if err := db.QueryRow(ctx, `select to_regclass($1) is not null`, "public."+r).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return refuse("table %s is missing: the database is older than this tool (migration 0062)", r)
		}
	}
	return nil
}
