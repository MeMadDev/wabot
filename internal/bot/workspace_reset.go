package bot

import (
	"context"
	"fmt"
)

// ResetWorkspace deletes all CONTENT a workspace created — its bots (and their
// messages, events, usage), the shared product catalogue, the website, orders,
// customers, reviews, Google-reputation config/responses, categories, and the
// payment-gateway connection — so the owner can start from scratch.
//
// It deliberately KEEPS:
//   - the workspace itself (and the owner's login),
//   - subscription entitlements (workspace_products) — they paid for those,
//   - the billing ledger (billing_events) — audit history,
//   - the global, admin-managed price book (product_pricing).
//
// Everything runs in ONE transaction (all-or-nothing). Children are deleted before
// parents so it is safe regardless of each table's FK on-delete rule.
func (s *PostgresStore) ResetWorkspace(ctx context.Context, wsID string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after Commit

	botsOfWs := `(select id from bots where workspace_id=$1)`
	stmts := []string{
		// bot-scoped children (must run BEFORE the bots are deleted)
		`delete from messages   where bot_id in ` + botsOfWs,
		`delete from events     where bot_id in ` + botsOfWs,
		`delete from bot_usage  where bot_id in ` + botsOfWs,
		`delete from public_usage where bot_id in ` + botsOfWs,
		`delete from bots where workspace_id=$1`,
		// workspace-scoped content (orders/addresses before customers for FK safety)
		`delete from orders             where workspace_id=$1`,
		`delete from customer_addresses where workspace_id=$1`,
		`delete from customers          where workspace_id=$1`,
		`delete from products           where workspace_id=$1`,
		`delete from website_config     where workspace_id=$1`,
		`delete from reputation_responses where workspace_id=$1`,
		`delete from reputation_config  where workspace_id=$1`,
		`delete from reviews            where workspace_id=$1`,
		`delete from categories         where workspace_id=$1`,
		`delete from payment_accounts   where workspace_id=$1`,
	}
	for _, q := range stmts {
		if _, err := tx.Exec(ctx, q, wsID); err != nil {
			return fmt.Errorf("reset workspace: %q: %w", q, err)
		}
	}
	return tx.Commit(ctx)
}
