package bot

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/memaddev/wabot/internal/importer"
)

// Lead→order conversion (migration 0032): a staff-recorded order can be linked
// back to the chat event (enquiry) it came from, so campaign attribution and the
// Brain's Orders count stay exact. One order = one kind='order' event.

// EnquiryConverter is the store surface for linking a staff-recorded order to the
// chat event it converted. Postgres-only — the API type-asserts for it.
type EnquiryConverter interface {
	// GetEventInWorkspace loads one event, tenancy-guarded through the owning
	// bot's workspace and mode (a cross-workspace or other-mode id reads as not
	// found).
	GetEventInWorkspace(wsID, vertical string, eventID int64) (Event, error)
	// ConvertEnquiryEvent marks the source event handled + stamps order_id, and
	// (for an enquiry source) inserts the attribution kind='order' event, all in
	// one transaction. An order-kind source is stamped in place — never a second
	// kind='order' row, which would double-count campaign/Brain order metrics.
	// An already-linked event is never re-converted: ErrEventAlreadyConverted
	// (the guard holds under concurrency — checked on the locked row). The
	// event's bot must be in the order's mode (order.Vertical): a lead converts
	// into an order of its own bot's mode.
	ConvertEnquiryEvent(wsID string, eventID int64, order Order) error
}

// ErrEventAlreadyConverted reports a conversion target that already carries an
// order_id — one enquiry converts to exactly one order; the original stamp and
// its single attribution event are preserved.
var ErrEventAlreadyConverted = errors.New("enquiry already converted to an order")

var _ EnquiryConverter = (*PostgresStore)(nil)

// GetEventInWorkspace fetches one event joined to bots so the workspace + mode
// check and the read are a single tenancy-safe query.
func (s *PostgresStore) GetEventInWorkspace(wsID, vertical string, eventID int64) (Event, error) {
	var e Event
	var at time.Time
	err := s.pool.QueryRow(context.Background(),
		`select e.id, e.wa_id, e.kind, e.summary, e.intent, e.status, e.order_id::text, e.created_at
		 from events e join bots b on b.id = e.bot_id
		 where e.id=$1 and b.workspace_id=$2 and b.vertical=$3`, eventID, wsID, vertical).
		Scan(&e.ID, &e.WaID, &e.Kind, &e.Summary, &e.Intent, &e.Status, &e.OrderID, &at)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Event{}, ErrNotFound
		}
		return Event{}, err
	}
	e.CreatedAt = at.Format(time.RFC3339)
	return e, nil
}

// ConvertEnquiryEvent links order to the event that produced it, atomically:
//  1. tenancy guard — the event must belong to a bot in wsID and in the order's
//     mode (row locked)
//  2. THIS event (only, not the thread) → status='handled', order_id stamped
//  3. attribution — an enquiry source gets a new kind='order' event (summary from
//     orderEventSummary, handled, campaign_id inherited, order_id set); an order
//     source is already the one kind='order' event, so step 2 sufficed.
func (s *PostgresStore) ConvertEnquiryEvent(wsID string, eventID int64, order Order) error {
	ctx := context.Background()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// order_id is null is the re-conversion guard: a racing second caller blocks
	// on the row lock, then sees the winner's stamp and gets no row.
	var kind string
	err = tx.QueryRow(ctx,
		`select e.kind from events e join bots b on b.id = e.bot_id
		 where e.id=$1 and b.workspace_id=$2 and b.vertical=$3 and e.order_id is null for update of e`,
		eventID, wsID, order.Vertical).Scan(&kind)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// Distinguish "already linked" from "gone/cross-workspace" for honest
			// logs; the caller degrades both into a logged link failure.
			var linked bool
			if lerr := tx.QueryRow(ctx,
				`select e.order_id is not null from events e join bots b on b.id = e.bot_id
				 where e.id=$1 and b.workspace_id=$2 and b.vertical=$3`, eventID, wsID, order.Vertical).Scan(&linked); lerr == nil && linked {
				return ErrEventAlreadyConverted
			}
			return ErrNotFound
		}
		return err
	}
	if _, err := tx.Exec(ctx,
		`update events set status='handled', order_id=$2 where id=$1`, eventID, order.ID); err != nil {
		return err
	}
	if kind != "order" {
		if _, err := tx.Exec(ctx,
			`insert into events (bot_id, wa_id, kind, summary, intent, status, campaign_id, order_id)
			 select bot_id, wa_id, 'order', $2, '', 'handled', campaign_id, $3 from events where id=$1`,
			eventID, orderEventSummary(order), order.ID); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// OrderSourceLookup finds the chat lead (event) an order was converted from —
// the reverse of EnquiryConverter.ConvertEnquiryEvent, so an order detail view
// can link back to the originating conversation. Optional: the API type-asserts
// for it and omits the link when unsupported (file mode) or when the order has
// no source lead (the common case — most orders are direct purchases, not
// staff-converted enquiries).
type OrderSourceLookup interface {
	// GetOrderSourceLead returns the bot + WhatsApp contact of the event that
	// converted into orderID, tenancy-guarded through the owning bot's
	// workspace. ErrNotFound means "no source lead", not a failure.
	GetOrderSourceLead(wsID, orderID string) (botID, waID string, err error)
}

var _ OrderSourceLookup = (*PostgresStore)(nil)

// GetOrderSourceLead reads the events.order_id link written by ConvertEnquiryEvent
// in reverse. Both rows a conversion can stamp (the original event and, for an
// enquiry source, the attribution event) share the same bot_id/wa_id, so the
// earliest match is enough.
func (s *PostgresStore) GetOrderSourceLead(wsID, orderID string) (string, string, error) {
	var botID, waID string
	err := s.pool.QueryRow(context.Background(),
		`select e.bot_id, e.wa_id from events e join bots b on b.id = e.bot_id
		 where e.order_id = $1 and b.workspace_id = $2
		 order by e.created_at asc limit 1`, orderID, wsID).Scan(&botID, &waID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", ErrNotFound
		}
		return "", "", err
	}
	return botID, waID, nil
}

// orderEventSummary renders the staff-facing attribution line. The amount is
// pre-formatted to rupees — event summaries reach LLM prompts (the Brain), and
// raw paise there is the known 100× bug class.
func orderEventSummary(o Order) string {
	units := 0
	for _, it := range o.Items {
		units += it.Qty
	}
	amount := importer.FormatINR(o.Amount)
	if amount == "" { // zero-amount order (price-on-request catalogue, no override)
		amount = "₹0"
	}
	return fmt.Sprintf("Order recorded from chat — %s, %d item(s).", amount, units)
}
