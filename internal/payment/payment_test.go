package payment

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestDummyCreateIntent(t *testing.T) {
	in, err := Dummy{}.CreateIntent(context.Background(), Order{Ref: "abc", Amount: 50000, Currency: "INR"})
	if err != nil {
		t.Fatal(err)
	}
	if in.Provider != "dummy" || in.Ref != "abc" || in.Amount != 50000 {
		t.Errorf("unexpected intent: %+v", in)
	}
}

func TestDummyVerify(t *testing.T) {
	ok, _ := Dummy{}.Verify(context.Background(), "abc", map[string]any{"outcome": "success"})
	if !ok.Paid {
		t.Error("success outcome should be paid")
	}
	fail, _ := Dummy{}.Verify(context.Background(), "abc", map[string]any{"outcome": "fail"})
	if fail.Paid {
		t.Error("fail outcome should not be paid")
	}
	// Default (no outcome) is treated as success.
	def, _ := Dummy{}.Verify(context.Background(), "abc", nil)
	if !def.Paid {
		t.Error("default should be paid")
	}
}

func TestNewFallsBackToDummy(t *testing.T) {
	if New("nonexistent").Name() != "dummy" {
		t.Error("unknown provider should fall back to dummy")
	}
}

func TestDummyCreateSubscription(t *testing.T) {
	in, err := Dummy{}.CreateSubscription(context.Background(), Subscription{Ref: "sub1", AmountPaise: 99900, Currency: "INR"})
	if err != nil {
		t.Fatal(err)
	}
	if in.Provider != "dummy" || in.Ref != "sub1" || in.Amount != 99900 {
		t.Errorf("unexpected intent: %+v", in)
	}
}

func TestDummyVerifySubscription(t *testing.T) {
	ok, _ := Dummy{}.VerifySubscription(context.Background(), map[string]any{"outcome": "success"})
	if !ok.Paid {
		t.Error("success outcome should be paid")
	}
	fail, _ := Dummy{}.VerifySubscription(context.Background(), map[string]any{"outcome": "fail"})
	if fail.Paid {
		t.Error("fail outcome should not be paid")
	}
}

// The subscription signature is HMAC(payment_id|subscription_id) — the OPPOSITE
// field order from a one-time order (order_id|payment_id). Guard that ordering.
func TestRazorpayVerifySubscriptionSignature(t *testing.T) {
	const secret = "test_secret"
	rp := NewRazorpay("rzp_test_key", secret)
	paymentID, subID := "pay_123", "sub_ABC"
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(paymentID + "|" + subID))
	sig := hex.EncodeToString(mac.Sum(nil))

	ok, _ := rp.VerifySubscription(context.Background(), map[string]any{
		"razorpay_payment_id": paymentID, "razorpay_subscription_id": subID, "razorpay_signature": sig,
	})
	if !ok.Paid {
		t.Error("a correctly-signed subscription payment should verify")
	}
	// The order-style ordering (subID|paymentID) must NOT verify.
	mac2 := hmac.New(sha256.New, []byte(secret))
	mac2.Write([]byte(subID + "|" + paymentID))
	bad, _ := rp.VerifySubscription(context.Background(), map[string]any{
		"razorpay_payment_id": paymentID, "razorpay_subscription_id": subID,
		"razorpay_signature": hex.EncodeToString(mac2.Sum(nil)),
	})
	if bad.Paid {
		t.Error("wrong signature field order must not verify")
	}
}
