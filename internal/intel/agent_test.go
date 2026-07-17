package intel

import "testing"

// fullSnapshot returns a Snapshot with every v2 field populated, for asserting the
// scope mapping (BRAIN_V2_PLAN §3.1).
func fullSnapshot() Snapshot {
	return Snapshot{
		Identity:            "Glow Salon — beauty services in Noida",
		GrowthGoals:         "more repeat visits",
		Revenue7dPaise:      100,
		RevenuePrev7dPaise:  200,
		Revenue30dPaise:     300,
		Orders7d:            1,
		OrdersPrev7d:        2,
		OrdersTotal:         3,
		OrdersPaid:          2,
		CustomersTotal:      9,
		WinBackCount:        4,
		DormantCount:        5,
		AbandonedCount:      1,
		NeedsReplyCount:     2,
		HotLeadsCount:       1,
		ComplaintsCount:     1,
		OptedInAudience:     20,
		TopProducts7d:       []ProductBrief{{Name: "Facial", Qty: 2, RevenuePaise: 100}},
		TopProducts30d:      []ProductBrief{{Name: "Facial", Qty: 6, RevenuePaise: 300}},
		DecliningProducts:   []ProductBrief{{Name: "Pedicure", Qty: 0, RevenuePaise: 0}},
		RestockAlerts:       []StockBrief{{Name: "Serum", Stock: "0", Sold30d: 6}},
		NeverSold:           []string{"Wax kit"},
		AbandonedValuePaise: 4200,
		AbandonedProducts:   []string{"Facial"},
		AOV30dPaise:         150,
		RepeatRatePct:       40,
		NewCustomers7d:      2,
		Enquiries7d:         3,
		ReviewsAvg30d:       4.5,
		ReviewsCount30d:     7,
		LastCampaign:        &CampaignBrief{Name: "Diwali promo", Sent: 10, Delivered: 8, Read: 5},
		UpcomingFestivals:   []Festival{{Name: "Diwali", Date: "2026-11-08", DaysAway: 14}},
		TopCustomers:        []CustomerBrief{{Phone: "919812345678", Name: "Asha"}},
		AtRiskCustomers:     []CustomerBrief{{Phone: "919812345679", Name: "Ravi"}},
	}
}

func TestScopeSnapshotV2(t *testing.T) {
	s := fullSnapshot()

	// The headline block (identity + WoW trend + festivals + reviews pulse) reaches
	// EVERY scope — the anti-scope-blindness rule.
	for _, scope := range []string{"customers", "orders", "marketing"} {
		got := scopeSnapshot(scope, s)
		if got.Identity != s.Identity {
			t.Errorf("%s: identity missing from the headline block", scope)
		}
		if got.RevenuePrev7dPaise != 200 || got.Orders7d != 1 || got.OrdersPrev7d != 2 {
			t.Errorf("%s: WoW trend fields missing from the headline block", scope)
		}
		if len(got.UpcomingFestivals) != 1 {
			t.Errorf("%s: festivals missing from the headline block", scope)
		}
		// D1: the reviews pulse must reach EVERY scope, or a scope-blind orders/marketing
		// agent recommends request_review while inventing "no new reviews in the last month".
		if got.ReviewsAvg30d != 4.5 || got.ReviewsCount30d != 7 {
			t.Errorf("%s: reviews pulse missing from the headline block", scope)
		}
	}

	t.Run("customers gets its inbox + repeat fields, not product intel or campaigns", func(t *testing.T) {
		got := scopeSnapshot("customers", s)
		if got.Enquiries7d != 3 || got.NewCustomers7d != 2 || got.RepeatRatePct != 40 {
			t.Error("enquiries / new customers / repeat rate should map to customers")
		}
		if got.NeedsReplyCount != 2 || got.HotLeadsCount != 1 {
			t.Error("needs-reply + hot-leads counts should map to the customers scope")
		}
		if got.TopProducts7d != nil || got.RestockAlerts != nil || got.AbandonedValuePaise != 0 {
			t.Error("product intel must NOT leak into the customers scope")
		}
		if got.LastCampaign != nil {
			t.Error("last_campaign must NOT leak into the customers scope")
		}
	})

	t.Run("orders gets product intel + abandoned value, not campaigns", func(t *testing.T) {
		got := scopeSnapshot("orders", s)
		if len(got.TopProducts7d) != 1 || len(got.TopProducts30d) != 1 ||
			len(got.DecliningProducts) != 1 || len(got.RestockAlerts) != 1 || len(got.NeverSold) != 1 {
			t.Error("product intelligence should map to the orders scope")
		}
		if got.AbandonedValuePaise != 4200 || len(got.AbandonedProducts) != 1 || got.AbandonedCount != 1 {
			t.Error("abandoned value should map to the orders scope")
		}
		if got.AOV30dPaise != 150 {
			t.Error("AOV should map to the orders scope")
		}
		if got.LastCampaign != nil {
			t.Error("campaigns must NOT leak into the orders scope")
		}
	})

	t.Run("marketing gets last_campaign + product intel + audience", func(t *testing.T) {
		got := scopeSnapshot("marketing", s)
		if got.LastCampaign == nil || got.LastCampaign.Name != "Diwali promo" {
			t.Error("last_campaign should map to the marketing scope")
		}
		if len(got.TopProducts30d) != 1 || got.AbandonedValuePaise != 4200 {
			t.Error("product intel + abandoned value should ALSO map to marketing")
		}
		if got.OptedInAudience != 20 || got.WinBackCount != 4 || got.DormantCount != 5 {
			t.Error("audience counts should map to the marketing scope")
		}
		if got.NeedsReplyCount != 0 || got.HotLeadsCount != 0 {
			t.Error("inbox counts must NOT leak into the marketing scope")
		}
	})

	t.Run("all returns everything", func(t *testing.T) {
		got := scopeSnapshot("all", s)
		if got.LastCampaign == nil || got.ReviewsCount30d != 7 || len(got.RestockAlerts) != 1 {
			t.Error("the all scope must return the full snapshot")
		}
	})

	t.Run("multi-scope union", func(t *testing.T) {
		got := scopeSnapshot("customers,orders", s)
		if got.ReviewsCount30d != 7 || len(got.TopProducts7d) != 1 {
			t.Error("a multi-scope agent should see the union of its scopes")
		}
	})
}
