// Package delivery is a pluggable courier/logistics integration, selected by
// config — mirroring the swappable payment.Provider decision. Shiprocket ships
// now (login → create shipment → assign AWB → track, plus a push-webhook status
// map); other aggregators (NimbusPost, Delhivery) drop in behind the SAME
// interface, so the swap is config + one adapter, not a refactor.
//
// Two invariants every provider upholds:
//   - Everything is DETERMINISTIC — there is NO LLM anywhere on this path
//     (token-frugal). A courier status maps to our status via a static table.
//   - Money is paise (int64) internally, exactly as elsewhere in the codebase.
//     The ONLY rupees conversion is at the courier's wire boundary (its API wants
//     decimal rupees), isolated inside the adapter's request shaping.
package delivery

import "context"

// Credentials are one workspace's courier API-user login. WorkspaceID is the
// token-cache key (never sent to the courier); Email/Password are decrypted from
// delivery_accounts.credentials_enc at the call site.
type Credentials struct {
	WorkspaceID string
	Email       string
	Password    string
}

// Address is a party (buyer) on a shipment.
type Address struct {
	Name    string
	Address string
	City    string
	Pincode string
	State   string
	Country string
	Email   string
	Phone   string
}

// Item is one shipment line. PricePaise is in paise (our money unit); the adapter
// converts it to rupees only when shaping the courier request.
type Item struct {
	Name       string
	SKU        string
	Units      int
	PricePaise int64
}

// Package is the parcel's physical dimensions (cm) + weight (kg) the courier
// needs to rate a shipment. Zero fields fall back to the adapter's small-parcel
// defaults (a courier rejects a blank package).
type Package struct {
	Length  float64
	Breadth float64
	Height  float64
	Weight  float64
}

// ShipmentRequest is a courier-agnostic create-shipment order. OrderID is OUR
// order id — the channel reference the courier echoes back in webhooks so a
// status update maps to the right order. SubtotalPaise is the item subtotal.
type ShipmentRequest struct {
	OrderID        string
	OrderDate      string // "2006-01-02 15:04"
	PickupLocation string // the pickup nickname registered in the courier account
	Billing        Address
	Items          []Item
	PaymentMethod  string // "Prepaid" | "COD"
	SubtotalPaise  int64
	Package        Package
}

// ShipmentResult is the courier's created shipment (its own ids, not ours).
type ShipmentResult struct {
	ShipmentID string
	OrderID    string // the courier's order id
}

// AWBResult is the assigned tracking number + the booked courier.
type AWBResult struct {
	AWB         string
	CourierName string
}

// TrackResult is a polled shipment status (the push webhook is the primary path;
// Track is a fallback).
type TrackResult struct {
	AWB           string
	CurrentStatus string
	StatusCode    int
	CourierName   string
}

// Provider is the courier contract. Selected by DELIVERY_PROVIDER (default
// shiprocket). Every network method takes Credentials and manages its own auth
// token (cache + re-login on expiry/401) so callers never plumb a bearer token.
type Provider interface {
	// Name is the provider id stored on the order (e.g. "shiprocket").
	Name() string
	// Login authenticates and warms the per-workspace token cache, returning the
	// token. The owner's "test connection" check uses only the returned error.
	Login(ctx context.Context, creds Credentials) (string, error)
	// CreateShipment registers OUR order with the courier and returns its shipment
	// id. The amount is converted from paise to rupees at the wire.
	CreateShipment(ctx context.Context, creds Credentials, req ShipmentRequest) (ShipmentResult, error)
	// AssignAWB books a courier for a created shipment and returns the AWB +
	// courier name.
	AssignAWB(ctx context.Context, creds Credentials, shipmentID string) (AWBResult, error)
	// Track polls a shipment's current status by AWB (webhook is primary).
	Track(ctx context.Context, creds Credentials, awb string) (TrackResult, error)
	// MapStatus collapses a courier's granular status (matched PRIMARILY on the
	// normalized string, numeric code as a backup) to OUR order status and whether
	// the customer should be messaged. Deterministic + pure (no network). An
	// unknown status is a safe no-op ("", false) — never a wrong status write or a
	// misfired customer message.
	MapStatus(rawStatus string, code int) (ourStatus string, notifyCustomer bool)
}

// New returns the provider for id. Unknown ids fall back to Shiprocket (the only
// aggregator today), so a misconfiguration never breaks the ship path — it just
// uses the default adapter, which stays inert until a workspace connects real
// credentials.
func New(id string) Provider {
	switch id {
	default:
		return NewShiprocket()
	}
}
