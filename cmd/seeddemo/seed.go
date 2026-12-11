package main

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type options struct {
	OwnerEmail string
	Apply      bool // false = dry run (the default): nothing is written
	Purge      bool
}

// run is the whole tool: guards, then seed (or purge), dry run unless Apply.
func run(ctx context.Context, db *pgxpool.Pool, o options, now time.Time, w io.Writer) error {
	if err := checkOwnerEmail(o.OwnerEmail); err != nil {
		return err
	}
	if err := checkSchema(ctx, db); err != nil {
		return err
	}
	t, err := resolveTarget(ctx, db, o.OwnerEmail)
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "workspace %s %q (active mode %q)\n", t.WorkspaceID, t.Name, t.Vertical)
	if o.Purge {
		return purge(ctx, db, t, o.Apply, w)
	}
	warn, err := checkCannotSend(ctx, db, t.WorkspaceID)
	if err != nil {
		return err
	}
	for _, s := range warn {
		fmt.Fprintln(w, "WARNING:", s)
	}
	m := newModel(t, now)
	m.buildProducts()
	m.buildPets()
	fmt.Fprintf(w, "products bot: %s   pets bot: %s\n", m.bots[modeProducts], m.bots[modePets])
	if t.ProductsBot != "" {
		fmt.Fprintf(w, "(existing products bot %q: demo catalogue and chats use the hotel theme)\n", t.ProductsBotName)
	}
	p1 := m.emitPhase1()
	if n, err := legacyDemoRows(ctx, db, t.WorkspaceID); err != nil {
		return err
	} else if n > 0 {
		fmt.Fprintf(w, "WARNING: %d demo rows use the old id marker; --apply will refuse until --purge --apply removes them\n", n)
	}
	if !o.Apply {
		all := p1.planned()
		all.addAll(m.emitPhase2(map[string]int64{}).planned())
		all.print(w, "DRY RUN — rows that --apply would insert (existing demo rows are skipped):")
		return nil
	}
	ins, err := apply(ctx, db, m, p1)
	if err != nil {
		return err
	}
	ins.print(w, "inserted (0 = already there):")
	c, err := countDemo(ctx, db, t.WorkspaceID)
	if err != nil {
		return err
	}
	c.print(w, "demo rows now in the workspace:")
	return nil
}

// apply writes the model in one transaction: phase 1, the bot-owner check, the product ids, phase 2,
// the customer rollups, then the safety assertions. Any failure rolls back all.
func apply(ctx context.Context, db *pgxpool.Pool, m *model, p1 *plan) (tally, error) {
	tx, err := db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after Commit
	ws := m.ws.WorkspaceID
	if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended($1, 0))`, "seeddemo:"+ws); err != nil {
		return nil, err
	}
	if n, err := legacyDemoRows(ctx, tx, ws); err != nil {
		return nil, err
	} else if n > 0 {
		return nil, refuse("%d demo rows use the old id marker (%s-…): run --purge --apply first, then seed", n, legacyUUIDPrefix)
	}
	ins, err := p1.send(ctx, tx)
	if err != nil {
		return nil, err
	}
	if err := assertBotsOwned(ctx, tx, ws, m.botIDs()); err != nil {
		return nil, err
	}
	ids, err := demoProductIDs(ctx, tx, ws)
	if err != nil {
		return nil, err
	}
	more, err := m.emitPhase2(ids).send(ctx, tx)
	if err != nil {
		return nil, err
	}
	ins.addAll(more)
	if err := rollupProfiles(ctx, tx, ws); err != nil {
		return nil, err
	}
	if err := assertCannotSend(ctx, tx, ws); err != nil {
		return nil, err
	}
	return ins, tx.Commit(ctx)
}

// legacyDemoRows counts the workspace's rows seeded under the old id scheme.
// Seeding beside them would give the same customers a second profile id, so
// apply refuses until they are purged.
func legacyDemoRows(ctx context.Context, q querier, ws string) (int, error) {
	var n int
	err := q.QueryRow(ctx, `select
		  (select count(*) from customer_profiles where workspace_id = $1 and id::text like $2)
		+ (select count(*) from orders where workspace_id = $1 and id::text like $2)
		+ (select count(*) from scheduled_messages where workspace_id = $1 and id::text like $2)
		+ (select count(*) from subjects where workspace_id = $1 and id::text like $2)
		+ (select count(*) from categories where workspace_id = $1 and id::text like $2)
		+ (select count(*) from marketing_contacts where workspace_id = $1 and id::text like $2)
		+ (select count(*) from marketing_campaigns where workspace_id = $1 and id::text like $2)`, ws, legacyUUIDLike).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count old-marker demo rows: %w", err)
	}
	return n, nil
}

func demoProductIDs(ctx context.Context, tx pgx.Tx, ws string) (map[string]int64, error) {
	rows, err := tx.Query(ctx, `select source_id, id from products where workspace_id = $1 and source_platform = $2`, ws, demoSource)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var k string
		var id int64
		if err := rows.Scan(&k, &id); err != nil {
			return nil, err
		}
		out[k] = id
	}
	return out, rows.Err()
}

// rollupProfiles recomputes the demo customers' stored totals from their rows
// (same spend rule as bot.spendSQL: a live counter bill counts paid or due; any
// other order counts once paid).
func rollupProfiles(ctx context.Context, tx pgx.Tx, ws string) error {
	_, err := tx.Exec(ctx, `
		update customer_profiles cp set
		  orders_count = (select count(*) from orders o where o.customer_profile_id = cp.id),
		  total_spent_paise = (select coalesce(sum(o.amount), 0) from orders o where o.customer_profile_id = cp.id
		     and (case when o.source = 'counter' then o.status <> 'cancelled' and o.payment_status in ('paid', 'unpaid')
		               else o.payment_status = 'paid' end)),
		  conversations_count = (select count(*) from messages x where x.customer_profile_id = cp.id)
		 where cp.workspace_id = $1 and cp.id::text ~ $2`, ws, demoUUIDRe)
	return err
}

// assertCannotSend re-checks, inside the seeding transaction, the facts that make
// sending impossible (the full guard-2 check plus guard 4); a violation rolls
// everything back.
func assertCannotSend(ctx context.Context, tx pgx.Tx, ws string) error {
	why, err := sendBlockers(ctx, tx, ws)
	if err != nil {
		return err
	}
	var open int
	if err := tx.QueryRow(ctx, `select count(*) from scheduled_messages where workspace_id = $1 and id::text ~ $2
		   and (status in ('pending', 'deferred', 'sending') or due_at > now() or sent_at > now())`, ws, demoUUIDRe).Scan(&open); err != nil {
		return err
	}
	if open > 0 {
		why = append(why, fmt.Sprintf("%d demo scheduled message(s) are open or due in the future", open))
	}
	if len(why) > 0 {
		return refuse("rolled back: %s", strings.Join(why, "; "))
	}
	return nil
}
