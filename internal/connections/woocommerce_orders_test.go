package connections

import (
	"testing"
	"time"
)

func TestWooOrder_ToExternalOrder(t *testing.T) {
	raw := []byte(`[{
		"id": 812,
		"status": "processing",
		"currency": "INR",
		"total": "1,799.00",
		"date_modified_gmt": "2026-07-30T11:22:33",
		"billing": {
			"first_name": "Asha", "last_name": "Rao",
			"email": "asha@example.com", "phone": "+91 98765 43210",
			"address_1": "12 MG Road", "address_2": "Flat 4",
			"city": "Pune", "state": "MH", "postcode": "411001"
		},
		"line_items": [
			{"name": "Blue <b>Kurta</b>", "quantity": 2, "price": 799.5},
			{"name": "Dupatta", "quantity": 1, "price": 200}
		]
	}]`)
	wos, err := decodeOrders(raw)
	if err != nil || len(wos) != 1 {
		t.Fatalf("decodeOrders: got %d err=%v", len(wos), err)
	}
	eo := wos[0].toExternalOrder()

	if eo.ExternalID != "812" {
		t.Errorf("ExternalID = %q, want 812", eo.ExternalID)
	}
	if eo.Status != "confirmed" {
		t.Errorf("Status = %q, want confirmed (processing→confirmed)", eo.Status)
	}
	if eo.ExternalStatus != "processing" {
		t.Errorf("ExternalStatus = %q, want raw processing", eo.ExternalStatus)
	}
	if eo.PaymentStatus != "paid" {
		t.Errorf("PaymentStatus = %q, want paid", eo.PaymentStatus)
	}
	if eo.BuyerName != "Asha Rao" {
		t.Errorf("BuyerName = %q, want Asha Rao", eo.BuyerName)
	}
	if eo.BuyerEmail != "asha@example.com" {
		t.Errorf("BuyerEmail = %q", eo.BuyerEmail)
	}
	if eo.BuyerPhone != "+91 98765 43210" {
		t.Errorf("BuyerPhone = %q (normalization happens in ResolveProfile)", eo.BuyerPhone)
	}
	if eo.BuyerAddress != "12 MG Road, Flat 4, Pune, MH, 411001" {
		t.Errorf("BuyerAddress = %q", eo.BuyerAddress)
	}
	// "1,799.00" → paise.
	if eo.Amount != 179900 {
		t.Errorf("Amount = %d, want 179900 paise", eo.Amount)
	}
	if len(eo.Items) != 2 {
		t.Fatalf("Items = %d, want 2", len(eo.Items))
	}
	if eo.Items[0].Name != "Blue Kurta" {
		t.Errorf("item name = %q, want HTML-stripped", eo.Items[0].Name)
	}
	if eo.Items[0].Qty != 2 || eo.Items[0].UnitAmount != 79950 {
		t.Errorf("item[0] = qty %d unit %d, want qty 2 unit 79950", eo.Items[0].Qty, eo.Items[0].UnitAmount)
	}
	want := time.Date(2026, 7, 30, 11, 22, 33, 0, time.UTC)
	if !eo.ModifiedAt.Equal(want) {
		t.Errorf("ModifiedAt = %v, want %v (parsed as GMT)", eo.ModifiedAt, want)
	}
}

func TestMapWooStatus(t *testing.T) {
	cases := []struct{ woo, status, pay string }{
		{"processing", "confirmed", "paid"},
		{"completed", "delivered", "paid"},
		{"cancelled", "cancelled", "unpaid"},
		{"refunded", "cancelled", "refunded"},
		{"failed", "cancelled", "failed"},
		{"on-hold", "pending", "unpaid"},
		{"pending", "pending", "unpaid"},
		{"PROCESSING", "confirmed", "paid"}, // case-insensitive
		{"weird-future-status", "pending", "unpaid"}, // unknown never lands as delivered/cancelled
		{"", "pending", "unpaid"},
	}
	for _, c := range cases {
		if got := mapWooStatus(c.woo); got != c.status {
			t.Errorf("mapWooStatus(%q) = %q, want %q", c.woo, got, c.status)
		}
		if got := mapWooPaymentStatus(c.woo); got != c.pay {
			t.Errorf("mapWooPaymentStatus(%q) = %q, want %q", c.woo, got, c.pay)
		}
	}
	// Every mapped fulfilment status must be a valid SmartSeller status.
	valid := map[string]bool{"pending": true, "confirmed": true, "packed": true, "shipped": true,
		"out_for_delivery": true, "delivered": true, "returned": true, "cancelled": true}
	for _, c := range cases {
		if !valid[mapWooStatus(c.woo)] {
			t.Errorf("mapWooStatus(%q) produced a non-SmartSeller status %q", c.woo, mapWooStatus(c.woo))
		}
	}
}

func TestIsSkippableWooStatus(t *testing.T) {
	skip := []string{"checkout-draft", "draft", "auto-draft", "trash", "CHECKOUT-DRAFT", " trash "}
	keep := []string{"processing", "completed", "pending", "on-hold", "cancelled", "refunded", "failed", ""}
	for _, s := range skip {
		if !isSkippableWooStatus(s) {
			t.Errorf("isSkippableWooStatus(%q) = false, want true (draft/trash must be skipped)", s)
		}
	}
	for _, s := range keep {
		if isSkippableWooStatus(s) {
			t.Errorf("isSkippableWooStatus(%q) = true, want false (real order must be kept)", s)
		}
	}
}

func TestOrderCursorRoundTrip(t *testing.T) {
	since := time.Date(2026, 7, 30, 11, 22, 33, 0, time.UTC)
	// OrderSyncCursor pins the lower bound at page 1.
	gotSince, gotPage := decodeOrderCursor(OrderSyncCursor(since))
	if !gotSince.Equal(since) || gotPage != 1 {
		t.Errorf("round-trip = (%v, %d), want (%v, 1)", gotSince, gotPage, since)
	}
	// Encoded page advances, since preserved.
	gotSince, gotPage = decodeOrderCursor(encodeOrderCursor(since, 3))
	if !gotSince.Equal(since) || gotPage != 3 {
		t.Errorf("page-3 cursor = (%v, %d), want (%v, 3)", gotSince, gotPage, since)
	}
	// Zero time => no lower bound.
	gotSince, gotPage = decodeOrderCursor(OrderSyncCursor(time.Time{}))
	if !gotSince.IsZero() || gotPage != 1 {
		t.Errorf("zero-since cursor = (%v, %d), want (zero, 1)", gotSince, gotPage)
	}
	// Garbled cursor => safe default (no bound, page 1).
	gotSince, gotPage = decodeOrderCursor("not-a-cursor")
	if !gotSince.IsZero() || gotPage != 1 {
		t.Errorf("garbled cursor = (%v, %d), want (zero, 1)", gotSince, gotPage)
	}
}

func TestDecodeOrders_RejectsNonArray(t *testing.T) {
	for _, body := range []string{
		`{"code":"woocommerce_rest_authentication_error"}`,
		"<!doctype html><html></html>",
		"",
	} {
		if _, err := decodeOrders([]byte(body)); err == nil {
			t.Errorf("decodeOrders(%q) = nil error, want rejection", body)
		}
	}
	if _, err := decodeOrders([]byte(`[]`)); err != nil {
		t.Errorf("empty array (no new orders): unexpected error %v", err)
	}
}
