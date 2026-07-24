package delivery

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func testCreds() Credentials {
	return Credentials{WorkspaceID: "wsA", Email: "api@shop.in", Password: "secret"}
}

func sampleRequest() ShipmentRequest {
	return ShipmentRequest{
		OrderID:        "order-uuid-123",
		OrderDate:      "2026-07-25 10:00",
		PickupLocation: "Primary",
		Billing:        Address{Name: "Asha Verma", Address: "12 MG Road", Pincode: "560001", Phone: "919876543210"},
		Items: []Item{
			{Name: "Blue Kurta", SKU: "42", Units: 2, PricePaise: 179900},
			{Name: "Scarf", Units: 1, PricePaise: 49950},
		},
		PaymentMethod: "Prepaid",
		SubtotalPaise: 409750,
	}
}

// TestBuildAdhocOrder pins the create-shipment request shaping: our order id is the
// channel order_id, paise become decimal rupees, blank SKU falls back to the name,
// and a blank package gets small-parcel defaults.
func TestBuildAdhocOrder(t *testing.T) {
	body := buildAdhocOrder(sampleRequest())

	if body["order_id"] != "order-uuid-123" {
		t.Errorf("order_id = %v, want our order uuid", body["order_id"])
	}
	if body["sub_total"] != 4097.50 {
		t.Errorf("sub_total = %v, want 4097.50 rupees (from 409750 paise)", body["sub_total"])
	}
	if body["payment_method"] != "Prepaid" {
		t.Errorf("payment_method = %v", body["payment_method"])
	}
	if body["billing_country"] != "India" {
		t.Errorf("billing_country = %v, want India default", body["billing_country"])
	}
	// Package defaults applied for a zero-value package.
	if body["weight"] != defaultWeightKG || body["length"] != defaultLengthCM {
		t.Errorf("package defaults not applied: weight=%v length=%v", body["weight"], body["length"])
	}

	items, ok := body["order_items"].([]map[string]any)
	if !ok || len(items) != 2 {
		t.Fatalf("order_items shape wrong: %#v", body["order_items"])
	}
	if items[0]["selling_price"] != 1799.0 {
		t.Errorf("item[0] selling_price = %v, want 1799.0 rupees (from 179900 paise)", items[0]["selling_price"])
	}
	if items[0]["units"] != 2 {
		t.Errorf("item[0] units = %v, want 2", items[0]["units"])
	}
	if items[1]["sku"] != "Scarf" {
		t.Errorf("item[1] sku = %v, want name fallback 'Scarf'", items[1]["sku"])
	}
}

// TestBuildAdhocOrderZeroUnits floors sub-1 units at 1.
func TestBuildAdhocOrderZeroUnits(t *testing.T) {
	body := buildAdhocOrder(ShipmentRequest{Items: []Item{{Name: "X", Units: 0, PricePaise: 100}}})
	items := body["order_items"].([]map[string]any)
	if items[0]["units"] != 1 {
		t.Errorf("units = %v, want floored to 1", items[0]["units"])
	}
}

// newShiprocketWithServer points the adapter at a test server (baseURL is
// unexported → same-package test).
func newShiprocketWithServer(url string) *Shiprocket {
	c := NewShiprocket()
	c.baseURL = url
	return c
}

func TestLoginAndCache(t *testing.T) {
	var logins int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/auth/login" {
			atomic.AddInt32(&logins, 1)
			_ = json.NewEncoder(w).Encode(map[string]string{"token": "tok-123"})
			return
		}
		http.Error(w, "not found", http.StatusNotFound)
	}))
	defer srv.Close()

	c := newShiprocketWithServer(srv.URL)
	tok, err := c.Login(context.Background(), testCreds())
	if err != nil || tok != "tok-123" {
		t.Fatalf("Login = %q, %v", tok, err)
	}
	// A second Login for the same workspace must hit the cache (no new /auth/login).
	if _, err := c.Login(context.Background(), testCreds()); err != nil {
		t.Fatalf("cached Login: %v", err)
	}
	if got := atomic.LoadInt32(&logins); got != 1 {
		t.Errorf("logins = %d, want 1 (cached)", got)
	}
}

func TestLoginMissingCreds(t *testing.T) {
	c := NewShiprocket()
	if _, err := c.Login(context.Background(), Credentials{WorkspaceID: "wsA"}); err == nil {
		t.Fatal("want error for missing credentials")
	}
}

func TestCreateShipmentAndAssignAWB(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth/login":
			_ = json.NewEncoder(w).Encode(map[string]string{"token": "tok-123"})
		case "/orders/create/adhoc":
			if r.Header.Get("Authorization") != "Bearer tok-123" {
				http.Error(w, "no auth", http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"order_id": 555, "shipment_id": 999})
		case "/courier/assign/awb":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"response": map[string]any{"data": map[string]any{"awb_code": "AWB777", "courier_name": "Delhivery"}},
			})
		default:
			http.Error(w, "not found", http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := newShiprocketWithServer(srv.URL)
	ship, err := c.CreateShipment(context.Background(), testCreds(), sampleRequest())
	if err != nil {
		t.Fatalf("CreateShipment: %v", err)
	}
	if ship.ShipmentID != "999" {
		t.Errorf("shipment_id = %q, want 999", ship.ShipmentID)
	}
	awb, err := c.AssignAWB(context.Background(), testCreds(), ship.ShipmentID)
	if err != nil {
		t.Fatalf("AssignAWB: %v", err)
	}
	if awb.AWB != "AWB777" || awb.CourierName != "Delhivery" {
		t.Errorf("AWB result = %+v", awb)
	}
}

// TestReloginOn401 proves a stale token triggers a transparent single re-login.
func TestReloginOn401(t *testing.T) {
	var logins int32
	c := NewShiprocket()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth/login":
			n := atomic.AddInt32(&logins, 1)
			_ = json.NewEncoder(w).Encode(map[string]string{"token": tokenFor(n)})
		case "/orders/create/adhoc":
			// Reject the first token, accept the second (fresh) one.
			if r.Header.Get("Authorization") == "Bearer "+tokenFor(1) {
				http.Error(w, "expired", http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"order_id": 1, "shipment_id": 2})
		}
	}))
	defer srv.Close()
	c.baseURL = srv.URL

	// Pre-seed the cache with the (soon-stale) first token.
	if _, err := c.Login(context.Background(), testCreds()); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CreateShipment(context.Background(), testCreds(), sampleRequest()); err != nil {
		t.Fatalf("CreateShipment after 401 re-login: %v", err)
	}
	if got := atomic.LoadInt32(&logins); got != 2 {
		t.Errorf("logins = %d, want 2 (initial + one re-login)", got)
	}
}

func tokenFor(n int32) string {
	if n == 1 {
		return "stale"
	}
	return "fresh"
}

func TestCreateShipmentNoShipmentID(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/auth/login" {
			_ = json.NewEncoder(w).Encode(map[string]string{"token": "t"})
			return
		}
		// Courier returned an error shape with no shipment_id.
		_ = json.NewEncoder(w).Encode(map[string]any{"message": "invalid pincode"})
	}))
	defer srv.Close()
	c := newShiprocketWithServer(srv.URL)
	if _, err := c.CreateShipment(context.Background(), testCreds(), sampleRequest()); err == nil {
		t.Fatal("want error when courier returns no shipment id")
	}
}

func TestTrack(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/auth/login" {
			_ = json.NewEncoder(w).Encode(map[string]string{"token": "t"})
			return
		}
		if r.URL.Path != "/courier/track/awb/AWB777" {
			http.Error(w, "wrong path", http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tracking_data": map[string]any{
				"shipment_status": 7,
				"shipment_track": []map[string]any{
					{"awb_code": "AWB777", "current_status": "Delivered", "courier_name": "Delhivery"},
				},
			},
		})
	}))
	defer srv.Close()
	c := newShiprocketWithServer(srv.URL)
	res, err := c.Track(context.Background(), testCreds(), "AWB777")
	if err != nil {
		t.Fatalf("Track: %v", err)
	}
	if res.CurrentStatus != "Delivered" || res.StatusCode != 7 || res.AWB != "AWB777" {
		t.Errorf("Track result = %+v", res)
	}
}
