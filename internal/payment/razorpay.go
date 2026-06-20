package payment

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Razorpay is a per-merchant gateway adapter (Standard Checkout). It is built
// with the WORKSPACE's own key id + secret, so each shop's payments settle to
// their own Razorpay account. Server-side it: creates an order, then verifies the
// payment signature (client callback) and webhook signature — never trusting a
// client "paid" flag. Uses stdlib HTTP (no SDK), per project conventions.
type Razorpay struct {
	keyID     string
	keySecret string
	httpc     *http.Client
}

// NewRazorpay returns a provider configured with one merchant's credentials.
func NewRazorpay(keyID, keySecret string) Razorpay {
	return Razorpay{keyID: keyID, keySecret: keySecret, httpc: &http.Client{Timeout: 15 * time.Second}}
}

func (r Razorpay) Name() string { return "razorpay" }

// CreateIntent creates a Razorpay Order and returns the params the storefront
// Checkout needs (the public key id + the razorpay order id). The amount is in
// paise (our money unit); `receipt` is our order ref so webhooks map back to us.
func (r Razorpay) CreateIntent(ctx context.Context, o Order) (Intent, error) {
	cur := o.Currency
	if cur == "" {
		cur = "INR"
	}
	payload := map[string]any{
		"amount":          o.Amount,
		"currency":        cur,
		"receipt":         o.Ref,
		"payment_capture": 1,
	}
	if len(o.Notes) > 0 {
		payload["notes"] = o.Notes // echoed back in order.paid webhooks → maps the payment to us
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.razorpay.com/v1/orders", bytes.NewReader(body))
	if err != nil {
		return Intent{}, err
	}
	req.SetBasicAuth(r.keyID, r.keySecret)
	req.Header.Set("Content-Type", "application/json")
	resp, err := r.httpc.Do(req)
	if err != nil {
		return Intent{}, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode/100 != 2 {
		return Intent{}, fmt.Errorf("razorpay create order failed (%d): %s", resp.StatusCode, snippet(raw))
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.ID == "" {
		return Intent{}, fmt.Errorf("razorpay: unexpected create-order response")
	}
	return Intent{
		Provider: "razorpay",
		Ref:      o.Ref,
		Amount:   o.Amount,
		Currency: cur,
		Params: map[string]any{
			"key_id":            r.keyID,
			"razorpay_order_id": out.ID,
		},
	}, nil
}

// Verify confirms a payment from the Checkout success callback by checking the
// signature HMAC_SHA256(razorpay_order_id|razorpay_payment_id, key_secret). The
// caller passes our order ref (from the URL); we trust nothing in the payload but
// the cryptographic signature.
func (r Razorpay) Verify(ctx context.Context, ref string, payload map[string]any) (Result, error) {
	orderID, _ := payload["razorpay_order_id"].(string)
	paymentID, _ := payload["razorpay_payment_id"].(string)
	sig, _ := payload["razorpay_signature"].(string)
	if orderID == "" || paymentID == "" || sig == "" {
		return Result{Paid: false, Ref: ref, Message: "missing payment details"}, nil
	}
	if !validSignature(orderID+"|"+paymentID, sig, r.keySecret) {
		return Result{Paid: false, Ref: ref, Message: "payment could not be verified"}, nil
	}
	return Result{Paid: true, Ref: ref}, nil
}

// Validate checks the credentials by calling an auth-protected read endpoint
// (no order is created). A 2xx means the key id + secret are accepted.
func (r Razorpay) Validate(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.razorpay.com/v1/payments?count=1", nil)
	if err != nil {
		return err
	}
	req.SetBasicAuth(r.keyID, r.keySecret)
	resp, err := r.httpc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("razorpay rejected credentials (%d)", resp.StatusCode)
	}
	return nil
}

// VerifyWebhookSignature checks a Razorpay webhook body against the X-Razorpay-
// Signature header using the merchant's webhook secret. Used by the webhook
// handler to authenticate server-to-server payment confirmations.
func VerifyWebhookSignature(body []byte, signature, webhookSecret string) bool {
	if webhookSecret == "" || signature == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(webhookSecret))
	mac.Write(body)
	return hmac.Equal([]byte(hex.EncodeToString(mac.Sum(nil))), []byte(signature))
}

// validSignature checks an HMAC-SHA256 hex signature of msg keyed by secret.
func validSignature(msg, signature, secret string) bool {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(msg))
	return hmac.Equal([]byte(hex.EncodeToString(mac.Sum(nil))), []byte(signature))
}

func snippet(b []byte) string {
	if len(b) > 300 {
		return string(b[:300])
	}
	return string(b)
}
