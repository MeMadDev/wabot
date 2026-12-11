package payment

import "context"

// Dummy is the sandbox provider. CreateIntent returns no gateway params, so the
// storefront renders a mock "Pay ₹X" screen with success/fail buttons. Verify
// reads the simulated outcome the screen posts — exercising the exact
// server-confirm path a real gateway uses, so swapping in Razorpay later changes
// nothing about the order flow. No real money moves.
type Dummy struct{}

// NewDummy returns the sandbox provider.
func NewDummy() Dummy { return Dummy{} }

func (Dummy) Name() string { return "dummy" }

func (Dummy) CreateIntent(_ context.Context, o Order) (Intent, error) {
	return Intent{
		Provider: "dummy",
		Ref:      o.Ref,
		Amount:   o.Amount,
		Currency: o.Currency,
	}, nil
}

// Verify treats the sandbox screen's posted outcome as the gateway result. The
// screen posts {"outcome":"success"} or {"outcome":"fail"}; anything other than
// an explicit "fail" is treated as success (so the happy path is the default).
func (Dummy) Verify(_ context.Context, ref string, payload map[string]any) (Result, error) {
	if outcome, _ := payload["outcome"].(string); outcome == "fail" {
		return Result{Paid: false, Ref: ref, Message: "payment failed"}, nil
	}
	return Result{Paid: true, Ref: ref}, nil
}

// CreateSubscription mirrors CreateIntent for the recurring (autopay) path — no
// gateway params, so the caller renders a mock screen. No real mandate is set up.
func (Dummy) CreateSubscription(_ context.Context, sub Subscription) (Intent, error) {
	return Intent{
		Provider: "dummy",
		Ref:      sub.Ref,
		Amount:   sub.AmountPaise,
		Currency: sub.Currency,
	}, nil
}

// VerifySubscription mirrors Verify for the subscription callback — the sandbox
// outcome stands in for the gateway signature check.
func (Dummy) VerifySubscription(_ context.Context, payload map[string]any) (Result, error) {
	if outcome, _ := payload["outcome"].(string); outcome == "fail" {
		return Result{Paid: false, Message: "payment failed"}, nil
	}
	return Result{Paid: true}, nil
}

// CancelSubscription is a no-op for the sandbox (no real mandate to cancel).
func (Dummy) CancelSubscription(_ context.Context, _ string) error { return nil }

// CancelSubscriptionNow is a no-op for the sandbox.
func (Dummy) CancelSubscriptionNow(_ context.Context, _ string) error { return nil }
