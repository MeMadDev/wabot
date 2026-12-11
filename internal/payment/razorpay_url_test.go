package payment

import (
	"context"
	"net/http"
	"sync"
	"testing"
)

// Every Razorpay call goes to the one API base.
func TestRazorpayCallsUseOneBase(t *testing.T) {
	var mu sync.Mutex
	var urls []string
	rz := Razorpay{keyID: "k", keySecret: "s", httpc: &http.Client{Transport: roundTrip(func(r *http.Request) *http.Response {
		mu.Lock()
		urls = append(urls, r.URL.String())
		mu.Unlock()
		return respond(http.StatusOK, `{"id":"x_1","status":"active"}`)
	})}}
	ctx := context.Background()
	if _, err := rz.CreateIntent(ctx, Order{Ref: "o1", Amount: 100}); err != nil {
		t.Fatal(err)
	}
	if _, err := rz.CreateSubscription(ctx, Subscription{Ref: "s1", AmountPaise: 100, PlanName: "p", TotalCount: 1}); err != nil {
		t.Fatal(err)
	}
	if err := rz.CancelSubscription(ctx, "sub_1"); err != nil {
		t.Fatal(err)
	}
	if err := rz.Validate(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := rz.subscriptionStatus(ctx, "sub_1"); err != nil {
		t.Fatal(err)
	}
	want := []string{"/orders", "/plans", "/subscriptions", "/subscriptions/sub_1/cancel", "/payments?count=1", "/subscriptions/sub_1"}
	if len(urls) != len(want) {
		t.Fatalf("calls = %v, want %d", urls, len(want))
	}
	for i, u := range urls {
		if u != razorpayAPI+want[i] {
			t.Errorf("call %d = %q, want %q", i, u, razorpayAPI+want[i])
		}
	}
}
