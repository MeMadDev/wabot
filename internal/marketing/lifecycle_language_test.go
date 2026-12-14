package marketing

import (
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/memaddev/wabot/internal/langdetect"
	"github.com/memaddev/wabot/internal/outbound"
)

var tokenRE = regexp.MustCompile(`\{[a-z_]+\}`)

// Every stage has a Hinglish and a Hindi line per noun, carrying exactly the
// English tokens on the same line numbers (so a droppable link line drops the
// same way), and the rendered message fits a WhatsApp text. A booking has no
// line in any language for shipped and out for delivery.
func TestDefaultAutomationBodyInEveryLanguage(t *testing.T) {
	events := []string{EventOrderConfirmed, EventOrderShipped, EventOrderOutForDelivery, EventOrderDelivered, EventOrderCancelled}
	for _, ev := range events {
		for _, noun := range []string{"order", "booking"} {
			en := DefaultAutomationBody(ev, noun)
			if noun == "booking" && (ev == EventOrderShipped || ev == EventOrderOutForDelivery) {
				for _, lang := range []langdetect.Lang{langdetect.English, langdetect.Hinglish, langdetect.Hindi, langdetect.Marathi} {
					if got := DefaultAutomationBodyIn(ev, noun, lang); got != "" || en != "" {
						t.Errorf("%s/booking %v = %q (English %q), want none", ev, lang, got, en)
					}
				}
				continue
			}
			if got := DefaultAutomationBodyIn(ev, noun, langdetect.English); got != en {
				t.Errorf("%s/%s English = %q, want the English default %q", ev, noun, got, en)
			}
			for _, lang := range []langdetect.Lang{langdetect.Hinglish, langdetect.Hindi} {
				got := DefaultAutomationBodyIn(ev, noun, lang)
				if got == "" || got == en {
					t.Errorf("%s/%s %v = %q, want a translated line", ev, noun, lang, got)
					continue
				}
				if !slices.Equal(tokensByLine(got), tokensByLine(en)) {
					t.Errorf("%s/%s %v tokens by line %v, English %v", ev, noun, lang, tokensByLine(got), tokensByLine(en))
				}
				if n := utf8.RuneCountInString(RenderLifecycleBody(got, fullTokens())); n > outbound.MaxTextBody {
					t.Errorf("%s/%s %v renders %d characters", ev, noun, lang, n)
				}
			}
		}
	}
}

func tokensByLine(body string) []string {
	var out []string
	for i, line := range strings.Split(body, "\n") {
		for _, tok := range tokenRE.FindAllString(line, -1) {
			out = append(out, string(rune('0'+i))+tok)
		}
	}
	return out
}

// Exact lines per language and the fallback chain: Marathi reads Hindi, Tamil
// and Unknown read English; a booking takes the feminine Hindi line.
func TestDefaultAutomationBodyInFallback(t *testing.T) {
	bare := map[string]string{TokenCustomerName: "Asha", TokenOrderNumber: "AB12", TokenTrackingLink: "", TokenReviewLink: ""}
	cases := []struct {
		name, event, noun string
		lang              langdetect.Lang
		want              string
	}{
		{"hinglish order", EventOrderConfirmed, "order", langdetect.Hinglish, "Namaste Asha, aapka order confirm ho gaya hai ✅"},
		{"hindi order", EventOrderConfirmed, "order", langdetect.Hindi, "नमस्ते Asha, आपका ऑर्डर कन्फ़र्म हो गया है ✅"},
		{"hindi booking", EventOrderConfirmed, "booking", langdetect.Hindi, "नमस्ते Asha, आपकी बुकिंग कन्फ़र्म हो गई है ✅"},
		{"marathi reads hindi", EventOrderConfirmed, "order", langdetect.Marathi, "नमस्ते Asha, आपका ऑर्डर कन्फ़र्म हो गया है ✅"},
		{"tamil reads english", EventOrderConfirmed, "order", langdetect.Tamil, "Hi Asha, your order is confirmed ✅"},
		{"unknown reads english", EventOrderConfirmed, "order", langdetect.Unknown, "Hi Asha, your order is confirmed ✅"},
		{"empty noun is order", EventOrderConfirmed, "", langdetect.Hindi, "नमस्ते Asha, आपका ऑर्डर कन्फ़र्म हो गया है ✅"},
		{"hindi shipped drops tracking", EventOrderShipped, "order", langdetect.Hindi, "नमस्ते Asha, आपका ऑर्डर रास्ते में है 🚚"},
		{"hinglish delivered drops review", EventOrderDelivered, "order", langdetect.Hinglish, "Namaste Asha, aapka order deliver ho gaya hai 🎉"},
		{"hindi cancelled", EventOrderCancelled, "booking", langdetect.Hindi, "नमस्ते Asha, आपकी बुकिंग AB12 रद्द हो गई है। अगर ऐसा नहीं होना था, तो यहीं जवाब दें, हम मदद करेंगे।"},
	}
	for _, c := range cases {
		if got := RenderLifecycleBody(DefaultAutomationBodyIn(c.event, c.noun, c.lang), bare); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
	if got := DefaultAutomationBodyIn("order_review", "order", langdetect.Hindi); got != "" {
		t.Errorf("unknown event = %q, want empty", got)
	}
}

// A stored body is ours when empty or byte-equal (trimmed) to the English
// default for either noun; any other text is the owner's.
func TestIsDefaultAutomationBody(t *testing.T) {
	cases := []struct {
		name, event, body string
		want              bool
	}{
		{"empty", EventOrderShipped, "", true},
		{"blank", EventOrderShipped, "  \n ", true},
		{"saved default", EventOrderShipped, DefaultAutomationBody(EventOrderShipped, "order"), true},
		{"saved default, padded", EventOrderShipped, " " + DefaultAutomationBody(EventOrderShipped, "order") + "\n", true},
		{"booking default", EventOrderDelivered, DefaultAutomationBody(EventOrderDelivered, "booking"), true},
		{"order default on a booking stage", EventOrderDelivered, DefaultAutomationBody(EventOrderDelivered, "order"), true},
		{"another stage's default", EventOrderShipped, DefaultAutomationBody(EventOrderConfirmed, "order"), false},
		{"one character changed", EventOrderShipped, DefaultAutomationBody(EventOrderShipped, "order") + "!", false},
		{"owner words", EventOrderShipped, "Your parcel left the shop, {customer_name}", false},
		{"owner hindi", EventOrderShipped, "नमस्ते {customer_name}, आपका ऑर्डर रास्ते में है 🚚\n{tracking_link}", false},
	}
	for _, c := range cases {
		if got := IsDefaultAutomationBody(c.event, c.body); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
