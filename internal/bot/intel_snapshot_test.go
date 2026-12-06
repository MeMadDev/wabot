package bot

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
)

// TestBusinessSnapshotV2Live exercises every Snapshot v2 aggregate against a real
// Postgres: a throwaway workspace is seeded with products (sold-out best-seller,
// low-stock, junk-stock, never-sold), paid orders in the recent/prior 7-day windows,
// an abandoned order, an enquiry, reviews and a campaign — then BusinessSnapshot's
// numbers are asserted. No LLM involved (0 tokens). Gated on DATABASE_URL, following
// intel_store_test.go.
//
//	DATABASE_URL=… go test -run TestBusinessSnapshotV2Live ./internal/bot/ -v
func TestBusinessSnapshotV2Live(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL to run the live snapshot test")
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

	// Throwaway workspace (owner_id random; delete cascades every seeded row).
	var wsID string
	if err := s.pool.QueryRow(ctx,
		`insert into workspaces (owner_id, name, growth_goals)
		 values (gen_random_uuid(), 'itest-snap Boutique', 'sell more sarees')
		 returning id`).Scan(&wsID); err != nil {
		t.Fatal(err)
	}
	defer s.pool.Exec(ctx, `delete from workspaces where id=$1`, wsID)

	// Identity sources: a bot + a website config.
	botID := "itest-snap-" + wsID[:8]
	if _, err := s.pool.Exec(ctx,
		`insert into bots (id, name, workspace_id, system_prompt)
		 values ($1, 'Meera', $2, E'You are Meera, the assistant for a boutique.\nWe sell handloom sarees and kurtis from Jaipur.')`,
		botID, wsID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx,
		`insert into website_config (workspace_id, config)
		 values ($1, '{"business":{"tagline":"Handloom sarees from Jaipur","about":"Family-run boutique since 1998."}}')`,
		wsID); err != nil {
		t.Fatal(err)
	}

	// Products: sold-out best-seller / low tracked stock / junk stock (must not
	// break the ::int guard) / active but never sold.
	prodID := func(name, stock string) int64 {
		var id int64
		if err := s.pool.QueryRow(ctx,
			`insert into products (workspace_id, name, price, stock, active) values ($1,$2,'₹1,500',$3,true) returning id`,
			wsID, name, stock).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	silk := prodID("Silk Saree", "0")
	kurti := prodID("Cotton Kurti", "3")
	junk := prodID("Junk Stock", "lots") // non-numeric junk — regression for the cast guard
	prodID("Never Sold Vase", "")

	// Customers: one new this week, one older with two paid orders (repeat buyer).
	profile := func(phone, name, firstSeen string) string {
		var id string
		if err := s.pool.QueryRow(ctx,
			`insert into customer_profiles (workspace_id, phone_normalized, name, channels, first_seen_at)
			 values ($1,$2,$3,'{website}', now()-($4)::interval) returning id`,
			wsID, phone, name, firstSeen).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	c1 := profile("919812345001", "Asha", "2 days")
	c2 := profile("919812345002", "Ravi", "40 days")

	order := func(profileID string, amount int64, payment, age, items string) {
		if _, err := s.pool.Exec(ctx,
			`insert into orders (workspace_id, source, customer_name, customer_phone, customer_profile_id,
			                     amount, status, payment_status, created_at, items)
			 values ($1,'web','','', $2, $3, 'confirmed', $4, now()-($5)::interval, $6::jsonb)`,
			wsID, profileID, amount, payment, age, items); err != nil {
			t.Fatal(err)
		}
	}
	// Recent window (last 7d): Silk ×2 + Junk ×1, paid.
	order(c1, 350000, "paid", "3 days", fmt.Sprintf(
		`[{"product_id":%d,"name":"Silk Saree","qty":2,"amount_each":150000},
		  {"product_id":%d,"name":"Junk Stock","qty":1,"amount_each":50000}]`, silk, junk))
	// Prior window (7–14d ago): Kurti ×4 (declines to zero this week) + Silk ×1.
	order(c2, 320000, "paid", "10 days", fmt.Sprintf(
		`[{"product_id":%d,"name":"Cotton Kurti","qty":4,"amount_each":80000}]`, kurti))
	order(c2, 150000, "paid", "10 days", fmt.Sprintf(
		`[{"product_id":%d,"name":"Silk Saree","qty":1,"amount_each":150000}]`, silk))
	// Abandoned (unpaid) order sitting with a Silk Saree in it.
	order(c1, 150000, "unpaid", "1 hour", fmt.Sprintf(
		`[{"product_id":%d,"name":"Silk Saree","qty":1,"amount_each":150000}]`, silk))

	// An open enquiry this week, reviews, and a past campaign. Complaints = private
	// feedback rated 0–3★ only: the 2★ and the star-less (0★) notes count; the 1★
	// public Google review (the customer's own choice) and the 5★ private compliment
	// do not. The 0★ row is also excluded from the average.
	if _, err := s.pool.Exec(ctx,
		`insert into events (bot_id, wa_id, kind, summary, status, created_at)
		 values ($1,'919812345001','enquiry','price of silk saree','new', now()-interval '2 days')`, botID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx,
		`insert into reputation_responses (workspace_id, rating, route, handled, created_at) values
		 ($1, 5, 'google', true,  now()-interval '5 days'),
		 ($1, 2, 'feedback', false, now()-interval '4 days'),
		 ($1, 1, 'google', false, now()-interval '4 days'),
		 ($1, 5, 'feedback', false, now()-interval '4 days'),
		 ($1, 0, 'feedback', false, now()-interval '3 days')`, wsID); err != nil {
		t.Fatal(err)
	}
	var campID string
	if err := s.pool.QueryRow(ctx,
		`insert into marketing_campaigns (workspace_id, name, status, sent_count, delivered_count, read_count)
		 values ($1, 'Diwali Promo', 'done', 10, 8, 5) returning id`, wsID).Scan(&campID); err != nil {
		t.Fatal(err)
	}
	// Campaign-attributed engagement (migration 0029): 3 inbound replies from 2 distinct
	// contacts (Replied=2), a high-intent enquiry lead + a no-intent enquiry that must NOT
	// count (Leads=1), and one bot-order event (Orders=1). Dated old + handled so they do
	// not disturb the 7d / needs-reply windows above — the attribution subselects filter on
	// campaign_id/kind/intent only.
	if _, err := s.pool.Exec(ctx, `insert into messages (bot_id, wa_id, direction, body, campaign_id) values
		 ($1,'919812345001','in','hi',$2),($1,'919812345001','in','again',$2),($1,'919812345002','in','me too',$2)`,
		botID, campID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, `insert into events (bot_id, wa_id, kind, intent, status, created_at, campaign_id) values
		 ($1,'919812345001','enquiry','high','handled', now()-interval '20 days', $2),
		 ($1,'919812345003','enquiry','',    'handled', now()-interval '20 days', $2),
		 ($1,'919812345004','order',  '',    'handled', now()-interval '20 days', $2)`,
		botID, campID); err != nil {
		t.Fatal(err)
	}
	// A LATER-updated DRAFT campaign must never surface as "the last campaign" (a Brain
	// draft is a linked-but-unsent recommendation) — status<>'draft' excludes it even
	// though its updated_at is newest.
	if _, err := s.pool.Exec(ctx,
		`insert into marketing_campaigns (workspace_id, name, status, sent_count, delivered_count, read_count)
		 values ($1, 'Unsent Draft', 'draft', 0, 0, 0)`, wsID); err != nil {
		t.Fatal(err)
	}

	snap, err := s.BusinessSnapshot(wsID)
	if err != nil {
		t.Fatal(err)
	}

	// Trend windows.
	if snap.Revenue7dPaise != 350000 || snap.RevenuePrev7dPaise != 470000 {
		t.Errorf("revenue 7d/prev7d = %d/%d, want 350000/470000", snap.Revenue7dPaise, snap.RevenuePrev7dPaise)
	}
	if snap.Orders7d != 1 || snap.OrdersPrev7d != 2 {
		t.Errorf("orders 7d/prev7d = %d/%d, want 1/2", snap.Orders7d, snap.OrdersPrev7d)
	}
	if snap.Revenue30dPaise != 820000 || snap.OrdersPaid != 3 || snap.OrdersTotal != 4 {
		t.Errorf("30d revenue/paid/total = %d/%d/%d, want 820000/3/4",
			snap.Revenue30dPaise, snap.OrdersPaid, snap.OrdersTotal)
	}
	if snap.AOV30dPaise != 820000/3 {
		t.Errorf("aov_30d = %d, want %d", snap.AOV30dPaise, int64(820000/3))
	}

	// Product intelligence.
	if len(snap.TopProducts7d) != 2 || snap.TopProducts7d[0].Name != "Silk Saree" ||
		snap.TopProducts7d[0].Qty != 2 || snap.TopProducts7d[0].RevenuePaise != 300000 {
		t.Errorf("top_products_7d = %+v, want Silk Saree ×2 ₹3,00,000 first of 2", snap.TopProducts7d)
	}
	if len(snap.TopProducts30d) != 3 || snap.TopProducts30d[0].Name != "Silk Saree" ||
		snap.TopProducts30d[0].Qty != 3 || snap.TopProducts30d[0].RevenuePaise != 450000 ||
		snap.TopProducts30d[1].Name != "Cotton Kurti" {
		t.Errorf("top_products_30d = %+v, want Silk(3,450000) then Kurti", snap.TopProducts30d)
	}
	if len(snap.DecliningProducts) != 1 || snap.DecliningProducts[0].Name != "Cotton Kurti" ||
		snap.DecliningProducts[0].Qty != 0 {
		t.Errorf("declining = %+v, want Cotton Kurti at 0 this week", snap.DecliningProducts)
	}
	// Restock: Kurti (sold 4, stock 3) then Silk (sold 3, stock '0'); junk stock
	// 'lots' excluded WITHOUT a cast error.
	if len(snap.RestockAlerts) != 2 || snap.RestockAlerts[0].Name != "Cotton Kurti" ||
		snap.RestockAlerts[1].Name != "Silk Saree" || snap.RestockAlerts[1].Stock != "0" ||
		snap.RestockAlerts[1].Sold30d != 3 {
		t.Errorf("restock_alerts = %+v, want [Kurti(3,4), Silk(0,3)]", snap.RestockAlerts)
	}
	if len(snap.NeverSold) != 1 || snap.NeverSold[0] != "Never Sold Vase" {
		t.Errorf("never_sold = %v, want [Never Sold Vase]", snap.NeverSold)
	}
	if snap.AbandonedCount != 1 || snap.AbandonedValuePaise != 150000 ||
		len(snap.AbandonedProducts) != 1 || snap.AbandonedProducts[0] != "Silk Saree" {
		t.Errorf("abandoned count/value/products = %d/%d/%v, want 1/150000/[Silk Saree]",
			snap.AbandonedCount, snap.AbandonedValuePaise, snap.AbandonedProducts)
	}

	// Customer pulse.
	if snap.NewCustomers7d != 1 {
		t.Errorf("new_customers_7d = %d, want 1", snap.NewCustomers7d)
	}
	if snap.RepeatRatePct != 50 {
		t.Errorf("repeat_rate_pct = %d, want 50 (1 of 2 buyers bought twice)", snap.RepeatRatePct)
	}
	if snap.RepeatBuyersCount != 1 {
		t.Errorf("repeat_buyers_count = %d, want 1 (Ravi has 2 paid orders)", snap.RepeatBuyersCount)
	}
	if snap.Enquiries7d != 1 || snap.NeedsReplyCount != 1 {
		t.Errorf("enquiries_7d/needs_reply = %d/%d, want 1/1", snap.Enquiries7d, snap.NeedsReplyCount)
	}

	// Top customers count PAID orders only (D3): Asha has 1 paid order + 1 abandoned
	// cart, so she must show 1 order and ₹3,500 spent — the abandoned cart is not a sale
	// and must not inflate her order count.
	var ashaOrders int
	var ashaSpent int64
	foundAsha := false
	for _, c := range snap.TopCustomers {
		if c.Name == "Asha" {
			foundAsha, ashaOrders, ashaSpent = true, c.Orders, c.SpentPaise
		}
	}
	if !foundAsha {
		t.Fatal("Asha should be among the top customers")
	}
	if ashaOrders != 1 || ashaSpent != 350000 {
		t.Errorf("Asha top-customer orders/spent = %d/%d, want 1/350000 (paid only; abandoned cart excluded)",
			ashaOrders, ashaSpent)
	}
	// Both customers bought within 30 days ⇒ nobody is at-risk (paid-only recency).
	if len(snap.AtRiskCustomers) != 0 {
		t.Errorf("at_risk_customers = %d, want 0 (both have recent paid orders)", len(snap.AtRiskCustomers))
	}

	// §7.2 PII: the snapshot reaches the browser (and is persisted in
	// business_briefs.metrics) — no top/at-risk customer brief may carry a raw phone.
	// Names + spend suffice for the agents; the send/audience path resolves phones
	// separately server-side.
	for _, c := range snap.TopCustomers {
		if c.Phone != "" {
			t.Errorf("top customer %q leaked a raw phone %q into the snapshot", c.Name, c.Phone)
		}
	}
	for _, c := range snap.AtRiskCustomers {
		if c.Phone != "" {
			t.Errorf("at-risk customer %q leaked a raw phone into the snapshot", c.Name)
		}
	}

	// Reviews pulse + campaign outcome.
	if snap.ReviewsAvg30d != 3.3 || snap.ReviewsCount30d != 5 || snap.ComplaintsCount != 2 {
		t.Errorf("reviews avg/count/complaints = %v/%d/%d, want 3.3/5/2",
			snap.ReviewsAvg30d, snap.ReviewsCount30d, snap.ComplaintsCount)
	}
	if snap.LastCampaign == nil || snap.LastCampaign.Name != "Diwali Promo" ||
		snap.LastCampaign.Sent != 10 || snap.LastCampaign.Delivered != 8 || snap.LastCampaign.Read != 5 ||
		snap.LastCampaign.Replied != 2 || snap.LastCampaign.Leads != 1 || snap.LastCampaign.Orders != 1 {
		t.Errorf("last_campaign = %+v, want Diwali Promo 10/8/5 replied2 leads1 orders1 (draft excluded)", snap.LastCampaign)
	}

	// Identity: assembled, mentions the business, ≤300 runes (+ellipsis).
	if snap.Identity == "" {
		t.Fatal("identity should be assembled at snapshot time")
	}
	if got := len([]rune(snap.Identity)); got > 301 {
		t.Errorf("identity length = %d runes, want ≤ 301", got)
	}
	for _, want := range []string{"itest-snap Boutique", "Meera", "Handloom sarees"} {
		if !strings.Contains(snap.Identity, want) {
			t.Errorf("identity %q should mention %q", snap.Identity, want)
		}
	}
	t.Logf("identity: %s", snap.Identity)
}
