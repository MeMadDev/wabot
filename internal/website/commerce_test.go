package website

import "testing"

func TestCommerceQuote(t *testing.T) {
	cm := Commerce{
		DeliveryFee:      5000,  // ₹50
		FreeDeliveryOver: 50000, // free over ₹500 (post-discount)
		MinOrder:         10000, // ₹100 minimum
		TaxPercent:       5,
		TaxLabel:         "GST",
		Coupons: []Coupon{
			{Code: "SAVE10", Percent: 10, Active: true},
			{Code: "FLAT100", Amount: 10000, MinOrder: 30000, Active: true},
			{Code: "OFF", Percent: 50, Active: false}, // inactive → ignored
		},
	}

	// Plain physical order under the free-delivery threshold: subtotal + 5% tax + delivery.
	b := cm.Quote(20000, "order", "")
	if b.Discount != 0 || b.Tax != 1000 || b.DeliveryFee != 5000 || b.Total != 26000 {
		t.Fatalf("plain: %+v", b)
	}

	// Percentage coupon: 10% off ₹200 = ₹20 discount; tax on ₹180 = ₹9; +delivery ₹50.
	b = cm.Quote(20000, "order", "save10")
	if b.Discount != 2000 || b.CouponCode != "SAVE10" || b.Tax != 900 || b.DeliveryFee != 5000 || b.Total != 23900 {
		t.Fatalf("coupon: %+v", b)
	}

	// Free delivery once the post-discount base clears the threshold (₹600 > ₹500).
	b = cm.Quote(60000, "order", "")
	if b.DeliveryFee != 0 {
		t.Fatalf("expected free delivery, got %+v", b)
	}

	// Services/bookings never carry a delivery fee.
	b = cm.Quote(20000, "booking", "")
	if b.DeliveryFee != 0 {
		t.Fatalf("booking should have no delivery: %+v", b)
	}

	// Coupon below its own minimum → rejected with a reason, no discount.
	b = cm.Quote(20000, "order", "flat100")
	if b.Discount != 0 || b.CouponError == "" {
		t.Fatalf("expected min-order rejection: %+v", b)
	}

	// Unknown / inactive codes report an error and apply nothing.
	if b = cm.Quote(20000, "order", "nope"); b.CouponError == "" || b.Discount != 0 {
		t.Fatalf("unknown coupon: %+v", b)
	}
	if b = cm.Quote(20000, "order", "off"); b.Discount != 0 {
		t.Fatalf("inactive coupon should not apply: %+v", b)
	}

	// Below-minimum cart is flagged (caller blocks checkout).
	if b = cm.Quote(5000, "order", ""); !b.BelowMin {
		t.Fatalf("expected BelowMin: %+v", b)
	}
}
