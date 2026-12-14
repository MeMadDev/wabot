package marketing

import "testing"

// fullTokens is a complete value map (every token present) so the drop check is
// reliable; individual tests blank out what they want to exercise.
func fullTokens() map[string]string {
	return map[string]string{
		TokenCustomerName: "Asha",
		TokenOrderNumber:  "AB12CD34",
		TokenAmount:       "₹1,799",
		TokenTrackingLink: "https://track/AB12",
		TokenStoreName:    "Noida Salon",
		TokenReviewLink:   "https://app/review/wsA",
	}
}

func TestRenderLifecycleBody(t *testing.T) {
	t.Run("substitutes known tokens, leaves unknown", func(t *testing.T) {
		got := RenderLifecycleBody("Hi {customer_name}, order {order_number} — {mystery}", fullTokens())
		want := "Hi Asha, order AB12CD34 — {mystery}"
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})

	t.Run("empty tracking_link drops its whole line", func(t *testing.T) {
		v := fullTokens()
		v[TokenTrackingLink] = ""
		got := RenderLifecycleBody("Your order is on its way 🚚\n{tracking_link}", v)
		if got != "Your order is on its way 🚚" {
			t.Errorf("tracking line not dropped: %q", got)
		}
	})

	t.Run("present tracking_link is substituted", func(t *testing.T) {
		got := RenderLifecycleBody("On its way 🚚\n{tracking_link}", fullTokens())
		if got != "On its way 🚚\nhttps://track/AB12" {
			t.Errorf("tracking link not substituted: %q", got)
		}
	})

	t.Run("empty review_link drops the review-ask line", func(t *testing.T) {
		v := fullTokens()
		v[TokenReviewLink] = ""
		got := RenderLifecycleBody("Delivered 🎉\n\nRate us: {review_link}", v)
		if got != "Delivered 🎉" {
			t.Errorf("review line not dropped / not trimmed: %q", got)
		}
	})
}

func TestDefaultAutomationBody(t *testing.T) {
	// Rendered with an empty tracking/review link so the droppable lines fall away —
	// this is exactly what an unshipped confirmed order or reviews-off delivery sees.
	bare := map[string]string{
		TokenCustomerName: "Asha", TokenOrderNumber: "AB12", TokenAmount: "₹500",
		TokenTrackingLink: "", TokenStoreName: "Shop", TokenReviewLink: "",
	}
	cases := map[string]struct{ event, noun, want string }{
		"confirmed order":   {EventOrderConfirmed, "order", "Hi Asha, your order is confirmed ✅"},
		"confirmed booking": {EventOrderConfirmed, "booking", "Hi Asha, your booking is confirmed ✅"},
		"shipped no track":  {EventOrderShipped, "order", "Hi Asha, your order is on its way 🚚"},
		"ofd no track":      {EventOrderOutForDelivery, "order", "Hi Asha, your order is out for delivery today 🛵"},
		"delivered no rev":  {EventOrderDelivered, "order", "Hi Asha, your order has been delivered 🎉"},
		"booking complete":  {EventOrderDelivered, "booking", "Hi Asha, your booking is complete 🎉"},
		"cancelled order":   {EventOrderCancelled, "order", "Hi Asha, your order AB12 has been cancelled. If this wasn't expected, reply here and we'll help."},
		"cancelled booking": {EventOrderCancelled, "booking", "Hi Asha, your booking AB12 has been cancelled. If this wasn't expected, reply here and we'll help."},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got := RenderLifecycleBody(DefaultAutomationBody(c.event, c.noun), bare)
			if got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}

	t.Run("delivered with a review link carries the ask", func(t *testing.T) {
		got := RenderLifecycleBody(DefaultAutomationBody(EventOrderDelivered, "order"), fullTokens())
		want := "Hi Asha, your order has been delivered 🎉\n\nEnjoyed it? Tap to rate us — it takes 10 seconds: https://app/review/wsA"
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})

	t.Run("a completed booking carries the review ask", func(t *testing.T) {
		got := RenderLifecycleBody(DefaultAutomationBody(EventOrderDelivered, "booking"), fullTokens())
		want := "Hi Asha, your booking is complete 🎉\n\nEnjoyed it? Tap to rate us — it takes 10 seconds: https://app/review/wsA"
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})

	t.Run("only shipping stages are skipped for a booking", func(t *testing.T) {
		for _, c := range []struct {
			event string
			skip  bool
		}{
			{EventOrderConfirmed, false}, {EventOrderShipped, true}, {EventOrderOutForDelivery, true},
			{EventOrderDelivered, false}, {EventOrderCancelled, false},
		} {
			if got := SkippedForBooking(c.event); got != c.skip {
				t.Errorf("%s: skipped = %v, want %v", c.event, got, c.skip)
			}
			if got := DefaultAutomationBody(c.event, "booking") == ""; got != c.skip {
				t.Errorf("%s: booking default empty = %v, want %v", c.event, got, c.skip)
			}
		}
	})

	t.Run("unknown event has no default", func(t *testing.T) {
		if DefaultAutomationBody("nope", "order") != "" {
			t.Error("unknown event should have no default body")
		}
	})
}
