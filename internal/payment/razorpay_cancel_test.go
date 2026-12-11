package payment

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTrip func(*http.Request) *http.Response

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r), nil }

func respond(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}
}

// fakeRazorpayAPI answers cancel with cancelCode and a subscription fetch with
// status; it records the cancel_at_cycle_end flag it was sent.
func fakeRazorpayAPI(cancelCode int, status string, flag *float64) Razorpay {
	return Razorpay{keyID: "k", keySecret: "s", httpc: &http.Client{Transport: roundTrip(func(r *http.Request) *http.Response {
		switch {
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/subscriptions/sub_1/cancel"):
			var body map[string]float64
			_ = json.NewDecoder(r.Body).Decode(&body)
			*flag = body["cancel_at_cycle_end"]
			return respond(cancelCode, `{"error":{"description":"refused"}}`)
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/subscriptions/sub_1"):
			return respond(http.StatusOK, `{"id":"sub_1","status":"`+status+`"}`)
		}
		return respond(http.StatusNotFound, `{}`)
	})}}
}

func TestRazorpayCancelSubscriptionNow(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name       string
		cancelCode int
		status     string
		wantErr    bool
	}{
		{"cancelled now", http.StatusOK, "cancelled", false},
		{"already cancelled", http.StatusBadRequest, "cancelled", false},
		{"already completed", http.StatusBadRequest, "completed", false},
		{"refused while active", http.StatusBadRequest, "active", true},
		{"razorpay down", http.StatusInternalServerError, "active", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			flag := -1.0
			err := fakeRazorpayAPI(c.cancelCode, c.status, &flag).CancelSubscriptionNow(ctx, "sub_1")
			if (err != nil) != c.wantErr {
				t.Fatalf("err = %v, want error %v", err, c.wantErr)
			}
			if flag != 0 {
				t.Errorf("cancel_at_cycle_end = %v, want 0 (immediate)", flag)
			}
		})
	}
	flag := -1.0
	if err := fakeRazorpayAPI(http.StatusOK, "active", &flag).CancelSubscription(ctx, "sub_1"); err != nil || flag != 1 {
		t.Errorf("owner cancel: err=%v cancel_at_cycle_end=%v, want nil and 1", err, flag)
	}
}
