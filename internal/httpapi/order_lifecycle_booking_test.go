package httpapi

import (
	"context"
	"testing"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/marketing"
)

const bookingTrack = "https://track.example/AB12"

// lifecycleOrder is testOrder for a kind ("order" or "booking") carrying a
// tracking link, so a shipped product order shows its tracking line.
func lifecycleOrder(kind, status string) bot.Order {
	o := testOrder(status)
	o.Kind = kind
	o.TrackingURL = bookingTrack
	return o
}

// Every lifecycle event × {product, booking} × {English, Hinglish, Hindi} with
// our seeded copy: a booking is never told about shipping or delivery, and gets
// booking wording for every other stage; a product order is today's text byte
// for byte. want "" means suppressed: nothing sent, nothing claimed.
func TestOrderLifecycleBookingDefaults(t *testing.T) {
	const phone = "919876543210"
	cases := []struct {
		event, kind, msg, want string
	}{
		{marketing.EventOrderConfirmed, "order", msgEnglish, "Hi Asha, your order is confirmed ✅"},
		{marketing.EventOrderConfirmed, "order", msgHinglish, "Namaste Asha, aapka order confirm ho gaya hai ✅"},
		{marketing.EventOrderConfirmed, "order", msgHindi, "नमस्ते Asha, आपका ऑर्डर कन्फ़र्म हो गया है ✅"},
		{marketing.EventOrderConfirmed, "booking", msgEnglish, "Hi Asha, your booking is confirmed ✅"},
		{marketing.EventOrderConfirmed, "booking", msgHinglish, "Namaste Asha, aapki booking confirm ho gayi hai ✅"},
		{marketing.EventOrderConfirmed, "booking", msgHindi, "नमस्ते Asha, आपकी बुकिंग कन्फ़र्म हो गई है ✅"},

		{marketing.EventOrderShipped, "order", msgEnglish, "Hi Asha, your order is on its way 🚚\n" + bookingTrack},
		{marketing.EventOrderShipped, "order", msgHinglish, "Namaste Asha, aapka order raste mein hai 🚚\n" + bookingTrack},
		{marketing.EventOrderShipped, "order", msgHindi, "नमस्ते Asha, आपका ऑर्डर रास्ते में है 🚚\n" + bookingTrack},
		{marketing.EventOrderShipped, "booking", msgEnglish, ""},
		{marketing.EventOrderShipped, "booking", msgHinglish, ""},
		{marketing.EventOrderShipped, "booking", msgHindi, ""},

		{marketing.EventOrderOutForDelivery, "order", msgEnglish, "Hi Asha, your order is out for delivery today 🛵\n" + bookingTrack},
		{marketing.EventOrderOutForDelivery, "order", msgHinglish, "Namaste Asha, aapka order aaj delivery ke liye nikal gaya hai 🛵\n" + bookingTrack},
		{marketing.EventOrderOutForDelivery, "order", msgHindi, "नमस्ते Asha, आपका ऑर्डर आज डिलीवरी के लिए निकल गया है 🛵\n" + bookingTrack},
		{marketing.EventOrderOutForDelivery, "booking", msgEnglish, ""},
		{marketing.EventOrderOutForDelivery, "booking", msgHinglish, ""},
		{marketing.EventOrderOutForDelivery, "booking", msgHindi, ""},

		{marketing.EventOrderDelivered, "order", msgEnglish, "Hi Asha, your order has been delivered 🎉"},
		{marketing.EventOrderDelivered, "order", msgHinglish, "Namaste Asha, aapka order deliver ho gaya hai 🎉"},
		{marketing.EventOrderDelivered, "order", msgHindi, "नमस्ते Asha, आपका ऑर्डर डिलीवर हो गया है 🎉"},
		{marketing.EventOrderDelivered, "booking", msgEnglish, "Hi Asha, your booking is complete 🎉"},
		{marketing.EventOrderDelivered, "booking", msgHinglish, "Namaste Asha, aapki booking poori ho gayi hai 🎉"},
		{marketing.EventOrderDelivered, "booking", msgHindi, "नमस्ते Asha, आपकी बुकिंग पूरी हो गई है 🎉"},

		{marketing.EventOrderCancelled, "order", msgEnglish, "Hi Asha, your order ABC12345 has been cancelled. If this wasn't expected, reply here and we'll help."},
		{marketing.EventOrderCancelled, "order", msgHinglish, "Namaste Asha, aapka order ABC12345 cancel ho gaya hai. Agar aisa nahi hona tha, toh yahin reply kijiye, hum madad karenge."},
		{marketing.EventOrderCancelled, "order", msgHindi, "नमस्ते Asha, आपका ऑर्डर ABC12345 रद्द हो गया है। अगर ऐसा नहीं होना था, तो यहीं जवाब दें, हम मदद करेंगे।"},
		{marketing.EventOrderCancelled, "booking", msgEnglish, "Hi Asha, your booking ABC12345 has been cancelled. If this wasn't expected, reply here and we'll help."},
		{marketing.EventOrderCancelled, "booking", msgHinglish, "Namaste Asha, aapki booking ABC12345 cancel ho gayi hai. Agar aisa nahi hona tha, toh yahin reply kijiye, hum madad karenge."},
		{marketing.EventOrderCancelled, "booking", msgHindi, "नमस्ते Asha, आपकी बुकिंग ABC12345 रद्द हो गई है। अगर ऐसा नहीं होना था, तो यहीं जवाब दें, हम मदद करेंगे।"},
	}
	// Each case runs unsaved (the default) and with the editor's saved default
	// (the "order" English text it shows), with and without an approved template:
	// out of the window a suppressed booking stage must not send the template.
	saved := func(event string) *marketing.Automation {
		return &marketing.Automation{Event: event, Enabled: true, TemplateID: "tpl-1",
			FreeformBody: marketing.DefaultAutomationBody(event, "order")}
	}
	for _, c := range cases {
		for _, variant := range []string{"unsaved", "saved default"} {
			for _, inWindow := range []bool{true, false} {
				name := c.event + "/" + c.kind + "/" + c.msg + "/" + variant
				if !inWindow {
					name += "/out of window"
				}
				t.Run(name, func(t *testing.T) {
					f := newLifecycleFake()
					f.inWindow[phone] = inWindow
					if variant == "saved default" {
						_ = f.SaveMarketingAutomation("wsA", *saved(c.event))
					}
					tx := &fakeTransport{}
					langServer(t, f, map[string][]string{phone: {c.msg}}).
						deliverOrderLifecycle(context.Background(), "wsA", lifecycleOrder(c.kind, "x"), c.event, tx)

					if c.want == "" {
						if len(tx.to) != 0 || len(f.claims) != 0 {
							t.Fatalf("suppressed stage: sends %q / %d templates, claims %v", tx.freeforms, tx.templates, f.claims)
						}
						return
					}
					switch {
					case inWindow && (len(tx.freeforms) != 1 || tx.freeforms[0] != c.want || tx.templates != 0):
						t.Fatalf("got %q (+%d templates), want %q", tx.freeforms, tx.templates, c.want)
					case !inWindow && variant == "saved default" && (tx.templates != 1 || len(tx.freeforms) != 0):
						t.Fatalf("out of window with a template: got %d templates, %q", tx.templates, tx.freeforms)
					case !inWindow && variant == "unsaved" && len(tx.to) != 0:
						t.Fatalf("out of window, no template: sent %v", tx.to)
					}
				})
			}
		}
	}
}

// The owner's own words for a shipping stage are sent for a booking exactly
// as written (in the window), and its template out of the window: the owner
// chose them.
func TestOrderLifecycleBookingOwnerWords(t *testing.T) {
	const phone = "919876543210"
	own := "Hi {customer_name}, your stylist is on the way to your home 🚗"
	for _, event := range []string{marketing.EventOrderShipped, marketing.EventOrderOutForDelivery} {
		f := newLifecycleFake()
		f.inWindow[phone] = true
		_ = f.SaveMarketingAutomation("wsA", marketing.Automation{Event: event, Enabled: true, TemplateID: "tpl-1", FreeformBody: own})
		tx := &fakeTransport{}
		langServer(t, f, map[string][]string{phone: {msgHindi}}).
			deliverOrderLifecycle(context.Background(), "wsA", lifecycleOrder("booking", "x"), event, tx)
		if want := "Hi Asha, your stylist is on the way to your home 🚗"; len(tx.freeforms) != 1 || tx.freeforms[0] != want {
			t.Errorf("%s in window: got %q, want %q", event, tx.freeforms, want)
		}

		f.inWindow[phone] = false
		tx = &fakeTransport{}
		order := lifecycleOrder("booking", "x")
		order.ID = "other-booking"
		langServer(t, f, nil).deliverOrderLifecycle(context.Background(), "wsA", order, event, tx)
		if tx.templates != 1 || len(tx.freeforms) != 0 {
			t.Errorf("%s out of window: got %d templates, %q", event, tx.templates, tx.freeforms)
		}
	}
}

// Through the real transport (notifyCustomer → SystemReply): a suppressed
// booking stage makes no Graph call and records no outbound message, while the
// same stage for a product order does both (the control).
func TestOrderLifecycleBookingSuppressedWritesNothing(t *testing.T) {
	const phone = "919876543210"
	for _, event := range []string{marketing.EventOrderShipped, marketing.EventOrderOutForDelivery} {
		f := newLifecycleFake()
		f.inWindow[phone] = true
		s, conv, _, g := notifyServer(t, f)
		s.deliverOrderLifecycle(context.Background(), "wsA", lifecycleOrder("booking", "x"), event, serverLifecycleTransport{s})
		if len(g.to) != 0 || len(conv.History(langBot, phone)) != 0 || len(f.claims) != 0 {
			t.Errorf("%s booking: graph %v, history %v, claims %v", event, g.to, conv.History(langBot, phone), f.claims)
		}

		s.deliverOrderLifecycle(context.Background(), "wsA", lifecycleOrder("order", "x"), event, serverLifecycleTransport{s})
		if len(g.to) != 1 || len(conv.History(langBot, phone)) != 1 {
			t.Errorf("%s product: graph %v, history %v", event, g.to, conv.History(langBot, phone))
		}
	}
}
