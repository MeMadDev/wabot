package payment

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/memaddev/wabot/internal/textcap"
)

// razorpayAPI is the base of every Razorpay REST call.
const razorpayAPI = "https://api.razorpay.com/v1"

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
	orderID, err := r.postID(ctx, razorpayAPI+"/orders", body, "create order")
	if err != nil {
		return Intent{}, err
	}
	return Intent{
		Provider: "razorpay",
		Ref:      o.Ref,
		Amount:   o.Amount,
		Currency: cur,
		Params: map[string]any{
			"key_id":            r.keyID,
			"razorpay_order_id": orderID,
		},
	}, nil
}

// CreateSubscription sets up recurring autopay: it creates a monthly Plan (the
// per-cycle price) then a Subscription against it, and returns the params Checkout
// needs (the public key id + the subscription id). The per-cycle AMOUNT is ours,
// never the client's. `Notes` are echoed back in subscription.* webhooks so they
// map to (workspace, sku). Requires Subscriptions enabled on the Razorpay account.
func (r Razorpay) CreateSubscription(ctx context.Context, sub Subscription) (Intent, error) {
	cur := sub.Currency
	if cur == "" {
		cur = "INR"
	}
	planName := sub.PlanName
	if planName == "" {
		planName = "SmartSeller"
	}
	planBody, _ := json.Marshal(map[string]any{
		"period":   "monthly",
		"interval": 1,
		"item": map[string]any{
			"name":     planName,
			"amount":   sub.AmountPaise,
			"currency": cur,
		},
	})
	planID, err := r.postID(ctx, razorpayAPI+"/plans", planBody, "create plan")
	if err != nil {
		return Intent{}, err
	}
	total := sub.TotalCount
	if total <= 0 {
		total = 120 // ~10 years of monthly cycles ≈ ongoing; customer can cancel anytime
	}
	subBody, _ := json.Marshal(map[string]any{
		"plan_id":         planID,
		"total_count":     total,
		"customer_notify": 1,
		"notes":           sub.Notes,
	})
	subID, err := r.postID(ctx, razorpayAPI+"/subscriptions", subBody, "create subscription")
	if err != nil {
		return Intent{}, err
	}
	return Intent{
		Provider: "razorpay",
		Ref:      sub.Ref,
		Amount:   sub.AmountPaise,
		Currency: cur,
		Params: map[string]any{
			"key_id":                   r.keyID,
			"razorpay_subscription_id": subID,
		},
	}, nil
}

// VerifySubscription confirms the first subscription payment from the Checkout
// callback. For subscriptions Razorpay signs HMAC(razorpay_payment_id|razorpay_
// subscription_id) — note the field order differs from one-time orders.
func (r Razorpay) VerifySubscription(_ context.Context, payload map[string]any) (Result, error) {
	paymentID, _ := payload["razorpay_payment_id"].(string)
	subID, _ := payload["razorpay_subscription_id"].(string)
	sig, _ := payload["razorpay_signature"].(string)
	if paymentID == "" || subID == "" || sig == "" {
		return Result{Paid: false, Ref: subID, Message: "missing payment details"}, nil
	}
	if !validSignature(paymentID+"|"+subID, sig, r.keySecret) {
		return Result{Paid: false, Ref: subID, Message: "payment could not be verified"}, nil
	}
	return Result{Paid: true, Ref: subID}, nil
}

// CancelSubscription cancels the subscription at the end of its current paid
// cycle (cancel_at_cycle_end: 1), so the customer keeps the period they've paid
// for. Razorpay fires subscription.cancelled/completed when it actually ends.
func (r Razorpay) CancelSubscription(ctx context.Context, subscriptionID string) error {
	return r.cancelSubscription(ctx, subscriptionID, true)
}

// CancelSubscriptionNow cancels the subscription immediately (cancel_at_cycle_end:
// 0). When Razorpay refuses, the subscription is read back: one that has already
// ended is not an error, so an admin revoke can be retried.
func (r Razorpay) CancelSubscriptionNow(ctx context.Context, subscriptionID string) error {
	err := r.cancelSubscription(ctx, subscriptionID, false)
	if err == nil {
		return nil
	}
	if status, serr := r.subscriptionStatus(ctx, subscriptionID); serr == nil && subscriptionEnded(status) {
		return nil
	}
	return err
}

func (r Razorpay) cancelSubscription(ctx context.Context, subscriptionID string, atCycleEnd bool) error {
	flag := 0
	if atCycleEnd {
		flag = 1
	}
	body, _ := json.Marshal(map[string]any{"cancel_at_cycle_end": flag})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, subscriptionURL(subscriptionID)+"/cancel", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.SetBasicAuth(r.keyID, r.keySecret)
	req.Header.Set("Content-Type", "application/json")
	resp, err := r.httpc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("razorpay cancel subscription failed (%d): %s", resp.StatusCode, snippet(raw))
	}
	return nil
}

// subscriptionStatus reads a subscription's Razorpay status
// (created|authenticated|active|pending|halted|cancelled|completed|expired).
func (r Razorpay) subscriptionStatus(ctx context.Context, subscriptionID string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, subscriptionURL(subscriptionID), nil)
	if err != nil {
		return "", err
	}
	req.SetBasicAuth(r.keyID, r.keySecret)
	resp, err := r.httpc.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode/100 != 2 {
		return "", fmt.Errorf("razorpay fetch subscription failed (%d): %s", resp.StatusCode, snippet(raw))
	}
	var out struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.Status == "" {
		return "", errors.New("razorpay: unexpected fetch subscription response")
	}
	return out.Status, nil
}

// subscriptionEnded reports whether a Razorpay subscription status is final:
// no further charge can be taken on it.
func subscriptionEnded(status string) bool {
	switch status {
	case "cancelled", "completed", "expired":
		return true
	}
	return false
}

func subscriptionURL(subscriptionID string) string {
	return razorpayAPI + "/subscriptions/" + url.PathEscape(subscriptionID)
}

// postID POSTs a JSON body to a Razorpay endpoint (basic auth) and returns the
// created entity's id. Shared by order/plan/subscription creation.
func (r Razorpay) postID(ctx context.Context, url string, body []byte, what string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.SetBasicAuth(r.keyID, r.keySecret)
	req.Header.Set("Content-Type", "application/json")
	resp, err := r.httpc.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode/100 != 2 {
		return "", fmt.Errorf("razorpay %s failed (%d): %s", what, resp.StatusCode, snippet(raw))
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.ID == "" {
		return "", fmt.Errorf("razorpay: unexpected %s response", what)
	}
	return out.ID, nil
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, razorpayAPI+"/payments?count=1", nil)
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

// maxErrSnippetBytes caps how much of a Razorpay error body goes into our error.
const maxErrSnippetBytes = 300

func snippet(b []byte) string { return textcap.Bytes(string(b), maxErrSnippetBytes) }
