package main

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Demo scope, always inside the one workspace (:ws): rows with a demo id
// (:uuid regex on the id text, new node marker or legacy prefix), anything that belongs to a demo phone (:phone regex — a fake
// 91 5xxxx number is never a real customer, so a pet or bill staff added for a
// demo customer while testing goes too), demo message wamids (:wamid), demo
// products (:src source_platform) and the bots the seeder creates (:bots, the
// exact demoBotIDs of the workspace).
const demoProfilesSQL = `(select id from customer_profiles where workspace_id = :ws and (id::text ~ :uuid or phone_normalized ~ :phone))`
const wsBotsSQL = `(select id from bots where workspace_id = :ws)`

type step struct{ table, sql string }

// purgeSteps run in this order (children before parents). A demo bot that is
// bound to a number (botBoundSQL) keeps its row; its demo data still goes. customer_profile_verticals,
// customer_identities, order_notifications and marketing_campaign_sends cascade.
var purgeSteps = []step{
	{"scheduled_messages", `delete from scheduled_messages where workspace_id = :ws and (id::text ~ :uuid or customer_profile_id in ` + demoProfilesSQL + `)`},
	{"contact_consents", `delete from contact_consents where workspace_id = :ws and customer_profile_id in ` + demoProfilesSQL},
	{"subjects", `delete from subjects where workspace_id = :ws and (id::text ~ :uuid or customer_profile_id in ` + demoProfilesSQL + `)`},
	{"marketing_campaigns", `delete from marketing_campaigns where workspace_id = :ws and id::text ~ :uuid`},
	{"orders", `delete from orders where workspace_id = :ws and (id::text ~ :uuid or customer_phone ~ :phone or customer_profile_id in ` + demoProfilesSQL + `)`},
	{"marketing_contacts", `delete from marketing_contacts where workspace_id = :ws and (id::text ~ :uuid or phone ~ :phone)`},
	{"contact_opt_outs", `delete from contact_opt_outs where workspace_id = :ws and phone ~ :phone`},
	{"messages", `delete from messages where bot_id in ` + wsBotsSQL + ` and (wa_message_id like :wamid or wa_id ~ :phone)`},
	{"events", `delete from events where bot_id in ` + wsBotsSQL + ` and wa_id ~ :phone`},
	{"conversation_state", `delete from conversation_state where bot_id in ` + wsBotsSQL + ` and wa_id ~ :phone`},
	{"customer_profiles", `delete from customer_profiles where id in ` + demoProfilesSQL},
	{"products", `delete from products where workspace_id = :ws and source_platform = :src`},
	{"categories", `delete from categories where workspace_id = :ws and id::text ~ :uuid`},
	{"bots", `delete from bots where workspace_id = :ws and id = any(:bots) and not ` + botBoundSQL},
}

// bind turns the named markers of a demo-scope query into $n placeholders
// (numbered in order of first use: Postgres refuses an unreferenced $n) and
// returns the matching arguments.
func bind(sql, ws string) (string, []any) {
	vals := map[string]any{":ws": ws, ":uuid": demoUUIDRe, ":phone": demoPhoneRe,
		":wamid": demoWamidLike, ":src": demoSource}
	var args []any
	num := map[string]int{}
	out := namedParam.ReplaceAllStringFunc(sql, func(m string) string {
		lead, name := m[:len(m)-len(namedParam.FindStringSubmatch(m)[2])-1], ":"+namedParam.FindStringSubmatch(m)[2]
		if _, ok := num[name]; !ok {
			v := vals[name]
			if name == ":bots" {
				v = demoBotIDs(ws)
			}
			args = append(args, v)
			num[name] = len(args)
		}
		return lead + fmt.Sprintf("$%d", num[name])
	})
	return out, args
}

// namedParam matches :name but not a ::cast (the char before must not be ':').
var namedParam = regexp.MustCompile(`(^|[^:]):(ws|uuid|phone|wamid|src|bots)\b`)

func purge(ctx context.Context, db *pgxpool.Pool, t target, apply bool, w io.Writer) error {
	before, err := countDemo(ctx, db, t.WorkspaceID)
	if err != nil {
		return err
	}
	before.print(w, "demo rows in the workspace:")
	if !apply {
		fmt.Fprintln(w, "DRY RUN — add --apply to delete them")
		return nil
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after Commit
	if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended($1, 0))`, "seeddemo:"+t.WorkspaceID); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `select id from bots where workspace_id = $1 and id = any($2) and `+botBoundSQL+` order by id`,
		t.WorkspaceID, demoBotIDs(t.WorkspaceID))
	if err != nil {
		return fmt.Errorf("check bound demo bots: %w", err)
	}
	bound, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return fmt.Errorf("check bound demo bots: %w", err)
	}
	if len(bound) > 0 {
		fmt.Fprintf(w, "WARNING: demo bot(s) %s hold a WhatsApp number or send credentials: their demo data is deleted, "+
			"the bot row is kept (purge never deletes a bound bot)\n", strings.Join(bound, ", "))
	}
	deleted := tally{}
	for _, s := range purgeSteps {
		q, args := bind(s.sql, t.WorkspaceID)
		tag, err := tx.Exec(ctx, q, args...)
		if err != nil {
			return fmt.Errorf("purge %s: %w", s.table, err)
		}
		deleted[s.table] = int(tag.RowsAffected())
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	deleted.print(w, "deleted:")
	return nil
}

// countQueries return (mode, count) rows of demo data per table; "" mode is
// Products, NULL (no mode column) prints as "all".
var countQueries = []step{
	{"bots", `select vertical, count(*) from bots where workspace_id = :ws and id = any(:bots) group by 1`},
	{"categories", `select vertical, count(*) from categories where workspace_id = :ws and id::text ~ :uuid group by 1`},
	{"products", `select vertical, count(*) from products where workspace_id = :ws and source_platform = :src group by 1`},
	{"customer_profiles", `select null::text, count(*) from customer_profiles where id in ` + demoProfilesSQL},
	{"customer_profile_verticals", `select vertical, count(*) from customer_profile_verticals where customer_profile_id in ` + demoProfilesSQL + ` group by 1`},
	{"subjects", `select null::text, count(*) from subjects where workspace_id = :ws and customer_profile_id in ` + demoProfilesSQL},
	{"orders", `select vertical, count(*) from orders where workspace_id = :ws and (id::text ~ :uuid or customer_phone ~ :phone) group by 1`},
	{"orders (counter bills)", `select vertical, count(*) from orders where workspace_id = :ws and id::text ~ :uuid and source = 'counter' group by 1`},
	{"order_notifications", `select o.vertical, count(*) from order_notifications n join orders o on o.id = n.order_id where o.workspace_id = :ws and o.id::text ~ :uuid group by 1`},
	{"scheduled_messages", `select vertical, count(*) from scheduled_messages where workspace_id = :ws and customer_profile_id in ` + demoProfilesSQL + ` group by 1`},
	{"contact_consents", `select null::text, count(*) from contact_consents where workspace_id = :ws and customer_profile_id in ` + demoProfilesSQL},
	{"contact_opt_outs", `select vertical, count(*) from contact_opt_outs where workspace_id = :ws and phone ~ :phone group by 1`},
	{"marketing_contacts", `select null::text, count(*) from marketing_contacts where workspace_id = :ws and (id::text ~ :uuid or phone ~ :phone)`},
	{"marketing_campaigns", `select vertical, count(*) from marketing_campaigns where workspace_id = :ws and id::text ~ :uuid group by 1`},
	{"marketing_campaign_sends", `select c.vertical, count(*) from marketing_campaign_sends s join marketing_campaigns c on c.id = s.campaign_id where c.workspace_id = :ws and c.id::text ~ :uuid group by 1`},
	{"messages", `select b.vertical, count(*) from messages m join bots b on b.id = m.bot_id where b.workspace_id = :ws and (m.wa_message_id like :wamid or m.wa_id ~ :phone) group by 1`},
	{"events", `select b.vertical, count(*) from events e join bots b on b.id = e.bot_id where b.workspace_id = :ws and e.wa_id ~ :phone group by 1`},
	{"conversation_state", `select b.vertical, count(*) from conversation_state c join bots b on b.id = c.bot_id where b.workspace_id = :ws and c.wa_id ~ :phone group by 1`},
}

// countDemo counts the demo rows of the workspace per "table|mode".
func countDemo(ctx context.Context, db *pgxpool.Pool, ws string) (tally, error) {
	out := tally{}
	for _, q := range countQueries {
		sql, args := bind(q.sql, ws)
		rows, err := db.Query(ctx, sql, args...)
		if err != nil {
			return nil, fmt.Errorf("count %s: %w", q.table, err)
		}
		err = forRows(rows, func(mode *string, n int) {
			label := "all"
			if mode != nil {
				label = modeLabel(*mode)
			}
			if n > 0 {
				out[q.table+"|"+label] += n
			}
		})
		if err != nil {
			return nil, fmt.Errorf("count %s: %w", q.table, err)
		}
	}
	return out, nil
}

func forRows(rows pgx.Rows, f func(*string, int)) error {
	defer rows.Close()
	for rows.Next() {
		var mode *string
		var n int
		if err := rows.Scan(&mode, &n); err != nil {
			return err
		}
		f(mode, n)
	}
	return rows.Err()
}
