package delivery

import "testing"

func TestMapStatus(t *testing.T) {
	sr := NewShiprocket()
	cases := []struct {
		name       string
		raw        string
		code       int
		wantStatus string
		wantNotify bool
	}{
		// Shipped bucket.
		{"shipped", "Shipped", 0, statusShipped, true},
		{"picked up", "Picked Up", 0, statusShipped, true},
		{"in transit", "In Transit", 0, statusShipped, true},
		{"in-transit hyphen", "In-Transit", 0, statusShipped, true},
		{"dispatched", "Dispatched", 0, statusShipped, true},
		{"case insensitive shipped", "SHIPPED", 0, statusShipped, true},
		// Out for delivery.
		{"out for delivery", "Out For Delivery", 0, statusOutForDelivery, true},
		{"ofd abbrev", "OFD", 0, statusOutForDelivery, true},
		// Delivered.
		{"delivered", "Delivered", 0, statusDelivered, true},
		{"delivered code 7 backup on unknown string", "Some New State", 7, statusDelivered, true},
		{"delivered code 7 backup on empty string", "", 7, statusDelivered, true},
		// Returned / failure bucket — owner-only, never notify.
		{"rto", "RTO Initiated", 0, statusReturned, false},
		{"return", "Return In Transit", 0, statusReturned, false},
		{"undelivered (contains 'delivered')", "Undelivered", 0, statusReturned, false},
		{"cancelled", "Cancelled", 0, statusReturned, false},
		{"lost", "Lost", 0, statusReturned, false},
		{"damaged", "Damaged", 0, statusReturned, false},
		{"undelivered wins over code 7", "Undelivered", 7, statusReturned, false},
		// Transient issues must NOT freeze the order as Returned.
		{"exception is transient (no status change)", "Exception", 0, "", false},
		{"delivery issue is transient", "Delivery Issue Reported", 0, "", false},
		// Pre-ship — no change, no notify.
		{"awb assigned", "AWB Assigned", 0, "", false},
		{"pickup scheduled", "Pickup Scheduled", 0, "", false},
		{"pickup generated", "Pickup Generated", 0, "", false},
		{"manifest generated", "Manifest Generated", 0, "", false},
		// Unknown — safe no-op.
		{"unknown string", "Weather Delay", 0, "", false},
		{"empty", "", 0, "", false},
		{"unknown code (not 7)", "Mystery", 42, "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			gotStatus, gotNotify := sr.MapStatus(c.raw, c.code)
			if gotStatus != c.wantStatus || gotNotify != c.wantNotify {
				t.Errorf("MapStatus(%q,%d) = (%q,%v), want (%q,%v)",
					c.raw, c.code, gotStatus, gotNotify, c.wantStatus, c.wantNotify)
			}
		})
	}
}
