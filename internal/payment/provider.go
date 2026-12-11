// Package payment is a pluggable payment gateway, selected by config — mirroring
// the swappable llm.Provider decision. A DummyProvider ships now (a sandbox pay
// screen that exercises the full server-confirm flow with fake money); real
// gateways (Razorpay/Paytm/UPI) drop in later behind the SAME interface, so the
// swap is config + one adapter, not a refactor.
//
// Security invariants every provider must uphold (the dummy simulates them so the
// real swap changes nothing):
//   - the AMOUNT is computed server-side from the catalogue, never client-posted;
//   - a payment is only marked paid after server-side Verify (never a client flag);
//   - order create + confirm are idempotent (dedupe on the payment ref).
package payment

import "context"

// Order is the minimal view a provider needs to start/verify a payment.
type Order struct {
	Ref      string            // our order ref (also the idempotency key)
	Amount   int64             // minor units (paise) — integer money, never floats
	Currency string            // e.g. "INR"
	Customer string            // display name (for the gateway's records)
	Notes    map[string]string // provider "notes" echoed back in webhooks (e.g. workspace_id/sku/period)
}

// Subscription is the minimal view a provider needs to start a recurring
// (autopay) plan. AmountPaise is the charge PER cycle (monthly); TotalCount is
// how many cycles to bill before the mandate ends (a large number ≈ "ongoing,
// cancel anytime"). Used by the SmartSeller monthly plan; the yearly plan stays
// a one-time Order.
type Subscription struct {
	Ref         string            // our ref (idempotency key)
	AmountPaise int64             // minor units charged each cycle — server-set, never client-posted
	Currency    string            // e.g. "INR"
	Customer    string            // display name
	PlanName    string            // human label for the gateway's plan/item
	TotalCount  int               // number of monthly billing cycles
	Notes       map[string]string // echoed back in subscription webhooks (workspace_id/sku/period)
}

// Intent is what the storefront needs to render the pay screen. Params carries
// provider-specific fields (e.g. a Razorpay order id + public key); for the
// dummy provider it is empty and the storefront renders a mock pay screen.
type Intent struct {
	Provider string         `json:"provider"`
	Ref      string         `json:"ref"`
	Amount   int64          `json:"amount"`
	Currency string         `json:"currency"`
	Params   map[string]any `json:"params,omitempty"`
}

// Result is the outcome of a server-side payment verification.
type Result struct {
	Paid    bool
	Ref     string
	Message string // human-readable note on failure
}

// Provider is the gateway contract. Selected by PAYMENT_PROVIDER (default dummy).
type Provider interface {
	// Name is the provider id stored on the order (e.g. "dummy", "razorpay").
	Name() string
	// CreateIntent starts a payment for an order and returns the pay-screen data.
	CreateIntent(ctx context.Context, o Order) (Intent, error)
	// Verify confirms a payment result (from the gateway callback/redirect) and
	// returns the outcome. NEVER trust a client-reported "paid" — this is the
	// authoritative check.
	Verify(ctx context.Context, ref string, payload map[string]any) (Result, error)
	// CreateSubscription starts a recurring autopay plan and returns the pay-screen
	// data (a subscription id + public key). The per-cycle AMOUNT is server-set,
	// never client-posted, exactly like CreateIntent.
	CreateSubscription(ctx context.Context, sub Subscription) (Intent, error)
	// VerifySubscription confirms the first subscription payment from the Checkout
	// callback. Like Verify it trusts only the cryptographic signature — for
	// subscriptions that is HMAC(razorpay_payment_id|razorpay_subscription_id).
	VerifySubscription(ctx context.Context, payload map[string]any) (Result, error)
	// CancelSubscription cancels a recurring subscription at the END of the current
	// paid cycle (the customer keeps the period they've already paid for). The
	// subscription.cancelled/completed webhook fires when it actually ends.
	CancelSubscription(ctx context.Context, subscriptionID string) error
	// CancelSubscriptionNow cancels a recurring subscription immediately: no
	// further charge is taken. A subscription that has already ended (cancelled,
	// completed or expired) counts as cancelled, so a retry is safe.
	CancelSubscriptionNow(ctx context.Context, subscriptionID string) error
}

// New returns the provider for the given id. Unknown ids fall back to the dummy
// so a misconfiguration never breaks checkout (it just uses the sandbox).
func New(id string) Provider {
	switch id {
	// case "razorpay": return NewRazorpay(...)  // added when we go live (OQ-10)
	default:
		return Dummy{}
	}
}
