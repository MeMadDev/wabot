package bot

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"
)

func TestOrderEventSummary(t *testing.T) {
	cases := []struct {
		name  string
		order Order
		want  string
	}{
		{
			"rupees + total units",
			Order{Amount: 125000, Items: []OrderItem{{Qty: 2}, {Qty: 1}}},
			"Order recorded from chat — ₹1,250, 3 item(s).",
		},
		{
			"indian grouping on a big amount",
			Order{Amount: 12345600, Items: []OrderItem{{Qty: 1}}},
			"Order recorded from chat — ₹1,23,456, 1 item(s).",
		},
		{
			"zero amount never renders empty",
			Order{Amount: 0, Items: []OrderItem{{Qty: 1}}},
			"Order recorded from chat — ₹0, 1 item(s).",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := orderEventSummary(c.order); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

// TestConvertEnquiryEventLive proves the lead→order link transaction against a
// real Postgres (migration 0032): an enquiry source is handled + stamped AND
// spawns exactly one attribution kind='order' event (campaign_id inherited,
// order_id set); an order source is stamped in place with NO second row; a
// cross-workspace call fails with ErrNotFound and changes nothing. Throwaway
// workspaces only (cascade-deleted) — never the live bot.
//
//	DATABASE_URL=... go test -run TestConvertEnquiryEventLive ./internal/bot/ -v
func TestConvertEnquiryEventLive(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL to run the live enquiry-conversion test")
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

	newWorkspace := func(name string) string {
		var id string
		if err := s.pool.QueryRow(ctx,
			`insert into workspaces (owner_id, name) values (gen_random_uuid(), $1) returning id`, name).Scan(&id); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.pool.Exec(ctx, `delete from workspaces where id=$1`, id) })
		return id
	}
	wsID := newWorkspace("itest-convert")
	otherWS := newWorkspace("itest-convert-other")

	// Unique per run: a fixed id + t.Cleanup strands its order events when a prior
	// run is SIGKILLed (Cleanup doesn't fire), poisoning the next run's attribution
	// count. A per-run id keeps the count scoped to this run's own events.
	botID := fmt.Sprintf("itest-convert-bot-%d", time.Now().UnixNano())
	if _, err := s.pool.Exec(ctx,
		`insert into bots (id, name, workspace_id) values ($1, 'itest', $2)`, botID, wsID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.pool.Exec(ctx, `delete from bots where id=$1`, botID) })

	var campaignID string
	if err := s.pool.QueryRow(ctx,
		`insert into marketing_campaigns (workspace_id, name) values ($1, 'itest-camp') returning id::text`, wsID).Scan(&campaignID); err != nil {
		t.Fatal(err)
	}

	newEvent := func(kind, campaign string) int64 {
		var id int64
		if err := s.pool.QueryRow(ctx,
			`insert into events (bot_id, wa_id, kind, summary, campaign_id)
			 values ($1, '9198000', $2, 'itest', nullif($3,'')::uuid) returning id`, botID, kind, campaign).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}

	order, err := s.CreateOrder(Order{
		WorkspaceID: wsID, Source: "whatsapp", Kind: "order",
		CustomerName: "Asha", CustomerPhone: "919876500003",
		Items:  []OrderItem{{ProductID: 1, Name: "Kurta", Qty: 2, AmountEach: 50000}},
		Amount: 100000, Subtotal: 100000, Currency: "INR", PaymentProvider: "manual",
	})
	if err != nil {
		t.Fatal(err)
	}

	t.Run("tenancy: cross-workspace converts nothing", func(t *testing.T) {
		evID := newEvent("enquiry", "")
		if err := s.ConvertEnquiryEvent(otherWS, evID, order); !errors.Is(err, ErrNotFound) {
			t.Fatalf("cross-workspace convert: err=%v, want ErrNotFound", err)
		}
		ev, err := s.GetEventInWorkspace(wsID, "", evID)
		if err != nil {
			t.Fatal(err)
		}
		if ev.Status != "new" || ev.OrderID != nil {
			t.Errorf("cross-workspace attempt mutated the event: status=%q order_id=%v", ev.Status, ev.OrderID)
		}
		if _, err := s.GetEventInWorkspace(otherWS, "", evID); !errors.Is(err, ErrNotFound) {
			t.Errorf("GetEventInWorkspace leaked across workspaces: err=%v", err)
		}
	})

	// countAttribution counts kind='order' events other than the given source row
	// — the duplicate-detection a single-row scan would silently miss.
	countAttribution := func(t *testing.T, excludeID int64) int {
		t.Helper()
		var n int
		if err := s.pool.QueryRow(ctx,
			`select count(*) from events where bot_id=$1 and kind='order' and id<>$2`, botID, excludeID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	t.Run("enquiry source: handled + stamped + one attribution event", func(t *testing.T) {
		evID := newEvent("enquiry", campaignID)
		if err := s.ConvertEnquiryEvent(wsID, evID, order); err != nil {
			t.Fatal(err)
		}
		src, err := s.GetEventInWorkspace(wsID, "", evID)
		if err != nil {
			t.Fatal(err)
		}
		if src.Status != "handled" || src.OrderID == nil || *src.OrderID != order.ID {
			t.Errorf("source event: status=%q order_id=%v, want handled/%s", src.Status, src.OrderID, order.ID)
		}
		if n := countAttribution(t, evID); n != 1 {
			t.Fatalf("attribution events = %d, want exactly 1", n)
		}
		var kind, summary, gotCampaign, gotOrder, status string
		err = s.pool.QueryRow(ctx,
			`select kind, summary, coalesce(campaign_id::text,''), coalesce(order_id::text,''), status
			 from events where bot_id=$1 and kind='order' and id<>$2`, botID, evID).
			Scan(&kind, &summary, &gotCampaign, &gotOrder, &status)
		if err != nil {
			t.Fatalf("attribution event missing: %v", err)
		}
		if gotCampaign != campaignID {
			t.Errorf("campaign_id = %q, want inherited %q", gotCampaign, campaignID)
		}
		if gotOrder != order.ID || status != "handled" {
			t.Errorf("attribution event order_id=%q status=%q, want %s/handled", gotOrder, status, order.ID)
		}
		if want := "Order recorded from chat — ₹1,000, 2 item(s)."; summary != want {
			t.Errorf("summary = %q, want %q", summary, want)
		}

		// Re-conversion guard: a second call (racing loser / repeat submit) with a
		// DIFFERENT order must fail with the sentinel, keep the original stamp, and
		// never add a second attribution event.
		order2, err := s.CreateOrder(Order{
			WorkspaceID: wsID, Source: "whatsapp", Kind: "order",
			CustomerName: "Asha", CustomerPhone: "919876500003",
			Items: []OrderItem{{ProductID: 1, Name: "Kurta", Qty: 1, AmountEach: 50000}},
			Amount: 50000, Subtotal: 50000, Currency: "INR", PaymentProvider: "manual",
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := s.ConvertEnquiryEvent(wsID, evID, order2); !errors.Is(err, ErrEventAlreadyConverted) {
			t.Fatalf("second convert: err=%v, want ErrEventAlreadyConverted", err)
		}
		src, err = s.GetEventInWorkspace(wsID, "", evID)
		if err != nil {
			t.Fatal(err)
		}
		if src.OrderID == nil || *src.OrderID != order.ID {
			t.Errorf("second convert overwrote the stamp: order_id=%v, want the original %s", src.OrderID, order.ID)
		}
		if n := countAttribution(t, evID); n != 1 {
			t.Errorf("attribution events after re-convert = %d, want still exactly 1", n)
		}
	})

	t.Run("order source: stamped in place, never duplicated", func(t *testing.T) {
		var before int
		if err := s.pool.QueryRow(ctx,
			`select count(*) from events where bot_id=$1 and kind='order'`, botID).Scan(&before); err != nil {
			t.Fatal(err)
		}
		evID := newEvent("order", "")
		if err := s.ConvertEnquiryEvent(wsID, evID, order); err != nil {
			t.Fatal(err)
		}
		src, err := s.GetEventInWorkspace(wsID, "", evID)
		if err != nil {
			t.Fatal(err)
		}
		if src.Status != "handled" || src.OrderID == nil || *src.OrderID != order.ID {
			t.Errorf("order-kind source: status=%q order_id=%v, want handled/%s", src.Status, src.OrderID, order.ID)
		}
		var after int
		if err := s.pool.QueryRow(ctx,
			`select count(*) from events where bot_id=$1 and kind='order'`, botID).Scan(&after); err != nil {
			t.Fatal(err)
		}
		if after != before+1 { // only the row newEvent inserted — no attribution copy
			t.Errorf("kind='order' rows went %d → %d; an order source must never spawn a second order event", before, after)
		}
	})

	t.Run("GetOrderSourceLead: reverse lookup, both source kinds, tenancy, not-found", func(t *testing.T) {
		enqOrder, err := s.CreateOrder(Order{
			WorkspaceID: wsID, Source: "whatsapp", Kind: "order",
			CustomerName: "Priya", CustomerPhone: "919876500004",
			Items: []OrderItem{{ProductID: 1, Name: "Kurta", Qty: 1, AmountEach: 50000}},
			Amount: 50000, Subtotal: 50000, Currency: "INR", PaymentProvider: "manual",
		})
		if err != nil {
			t.Fatal(err)
		}
		evID := newEvent("enquiry", "")
		if err := s.ConvertEnquiryEvent(wsID, evID, enqOrder); err != nil {
			t.Fatal(err)
		}
		botGot, waGot, err := s.GetOrderSourceLead(wsID, enqOrder.ID)
		if err != nil {
			t.Fatalf("enquiry-source lookup: %v", err)
		}
		if botGot != botID || waGot != "9198000" {
			t.Errorf("enquiry-source lookup = (%q,%q), want (%q,%q)", botGot, waGot, botID, "9198000")
		}

		ordOrder, err := s.CreateOrder(Order{
			WorkspaceID: wsID, Source: "whatsapp", Kind: "order",
			CustomerName: "Rahul", CustomerPhone: "919876500005",
			Items: []OrderItem{{ProductID: 1, Name: "Kurta", Qty: 1, AmountEach: 50000}},
			Amount: 50000, Subtotal: 50000, Currency: "INR", PaymentProvider: "manual",
		})
		if err != nil {
			t.Fatal(err)
		}
		ordEvID := newEvent("order", "")
		if err := s.ConvertEnquiryEvent(wsID, ordEvID, ordOrder); err != nil {
			t.Fatal(err)
		}
		botGot, waGot, err = s.GetOrderSourceLead(wsID, ordOrder.ID)
		if err != nil {
			t.Fatalf("order-source lookup: %v", err)
		}
		if botGot != botID || waGot != "9198000" {
			t.Errorf("order-source lookup = (%q,%q), want (%q,%q)", botGot, waGot, botID, "9198000")
		}

		if _, _, err := s.GetOrderSourceLead(otherWS, enqOrder.ID); !errors.Is(err, ErrNotFound) {
			t.Errorf("cross-workspace lookup: err=%v, want ErrNotFound", err)
		}

		// order has no linked event at all — must read as "no source lead", not a failure.
		unlinked, err := s.CreateOrder(Order{
			WorkspaceID: wsID, Source: "whatsapp", Kind: "order",
			CustomerName: "Vikram", CustomerPhone: "919876500006",
			Items: []OrderItem{{ProductID: 1, Name: "Kurta", Qty: 1, AmountEach: 50000}},
			Amount: 50000, Subtotal: 50000, Currency: "INR", PaymentProvider: "manual",
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := s.GetOrderSourceLead(wsID, unlinked.ID); !errors.Is(err, ErrNotFound) {
			t.Errorf("no-link lookup: err=%v, want ErrNotFound", err)
		}
	})
}
