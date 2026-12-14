package marketing

import (
	"fmt"
	"strings"

	"github.com/memaddev/wabot/internal/langdetect"
)

// Order-lifecycle free-form messaging (WhatsApp pillar B2). The in-window body is
// deterministic {token} substitution — NEVER an LLM call, and every money value is
// pre-formatted to a ₹ string by the caller before it lands here. The out-of-window
// path uses the approved template ({{n}} variables) instead; see Automation.

// Lifecycle body tokens. Code resolves each to a pre-formatted value; the LLM is
// never involved. TokenTrackingLink and TokenReviewLink are "droppable": when their
// resolved value is empty, the whole line containing the token is removed (so an
// unshipped order's tracking line, or a review ask with reviews turned off, simply
// disappears rather than printing a dangling label).
const (
	TokenCustomerName = "customer_name"
	TokenOrderNumber  = "order_number"
	TokenAmount       = "amount"
	TokenTrackingLink = "tracking_link"
	TokenStoreName    = "store_name"
	TokenReviewLink   = "review_link"
)

// OrderNumber is the short order reference customers see (lifecycle messages,
// counter-bill receipts): the order id's first 8 characters, upper-cased.
func OrderNumber(orderID string) string {
	if len(orderID) > 8 {
		orderID = orderID[:8]
	}
	return strings.ToUpper(orderID)
}

// droppableTokens map to true when an empty value should drop the whole line.
var droppableTokens = map[string]bool{TokenTrackingLink: true, TokenReviewLink: true}

// RenderLifecycleBody substitutes {token} values into a lifecycle message body.
// Deterministic, zero-LLM. A droppable token (tracking_link / review_link) with an
// empty value removes its entire line before substitution, so the line only appears
// when there is a real link; every other {token} is replaced in place and any unknown
// token is left untouched. values must contain a key for every droppable token
// (even empty) so the drop check is reliable. The result is trimmed.
func RenderLifecycleBody(body string, values map[string]string) string {
	lines := strings.Split(body, "\n")
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		if lineDropped(line, values) {
			continue
		}
		for tok, val := range values {
			line = strings.ReplaceAll(line, "{"+tok+"}", val)
		}
		kept = append(kept, line)
	}
	return strings.TrimSpace(strings.Join(kept, "\n"))
}

// lineDropped reports whether a line references a droppable token whose value is empty.
func lineDropped(line string, values map[string]string) bool {
	for tok := range droppableTokens {
		if values[tok] == "" && strings.Contains(line, "{"+tok+"}") {
			return true
		}
	}
	return false
}

// DefaultAutomationBody is the seeded lifecycle copy for an event when the owner has
// not written their own (Automation.FreeformBody empty). It preserves the wording of
// the original hard-coded status messages so behaviour never regresses for owners who
// never open the editor. noun is "order" or "booking" (see the settings default =
// "order"); the delivered body's review-ask line drops when {review_link} is empty.
// A booking has no default for a stage that means nothing for an appointment
// (SkippedForBooking), so nothing is sent for it unless the owner wrote their own.
func DefaultAutomationBody(event, noun string) string {
	if noun == "" {
		noun = "order"
	}
	if noun == "booking" && SkippedForBooking(event) {
		return ""
	}
	switch event {
	case EventOrderConfirmed:
		return fmt.Sprintf("Hi {customer_name}, your %s is confirmed ✅", noun)
	case EventOrderShipped:
		return fmt.Sprintf("Hi {customer_name}, your %s is on its way 🚚\n{tracking_link}", noun)
	case EventOrderOutForDelivery:
		return fmt.Sprintf("Hi {customer_name}, your %s is out for delivery today 🛵\n{tracking_link}", noun)
	case EventOrderDelivered:
		if noun == "booking" {
			return "Hi {customer_name}, your booking is complete 🎉\n\n" + reviewAskEnglish
		}
		return fmt.Sprintf("Hi {customer_name}, your %s has been delivered 🎉\n\n%s", noun, reviewAskEnglish)
	case EventOrderCancelled:
		return fmt.Sprintf("Hi {customer_name}, your %s {order_number} has been cancelled. If this wasn't expected, reply here and we'll help.", noun)
	}
	return ""
}

// reviewAskEnglish closes the delivered (or completed booking) message; its line
// drops when {review_link} is empty.
const reviewAskEnglish = "Enjoyed it? Tap to rate us — it takes 10 seconds: {review_link}"

// SkippedForBooking reports whether a lifecycle stage has no meaning for an
// appointment (shipped, out for delivery): a booking gets no seeded message for
// it, only the owner's own words when they wrote some (decisions LOG 2026-12-14).
func SkippedForBooking(event string) bool {
	return event == EventOrderShipped || event == EventOrderOutForDelivery
}

// defaultBodyCopy holds the Hinglish and Hindi seeded copy per event, one line for
// an order and one for a booking (Hindi nouns differ in gender: "आपका ऑर्डर",
// "आपकी बुकिंग"). English comes from DefaultAutomationBody, so its wording stays
// the single source. Tokens and the droppable {tracking_link} / {review_link}
// lines are the same as in English. Shipped and out for delivery have no booking
// line (SkippedForBooking).
var defaultBodyCopy = map[string]struct{ order, booking langdetect.Copy }{
	EventOrderConfirmed: {
		order: langdetect.Copy{
			langdetect.Hinglish: "Namaste {customer_name}, aapka order confirm ho gaya hai ✅",
			langdetect.Hindi:    "नमस्ते {customer_name}, आपका ऑर्डर कन्फ़र्म हो गया है ✅",
		},
		booking: langdetect.Copy{
			langdetect.Hinglish: "Namaste {customer_name}, aapki booking confirm ho gayi hai ✅",
			langdetect.Hindi:    "नमस्ते {customer_name}, आपकी बुकिंग कन्फ़र्म हो गई है ✅",
		},
	},
	EventOrderShipped: {
		order: langdetect.Copy{
			langdetect.Hinglish: "Namaste {customer_name}, aapka order raste mein hai 🚚\n{tracking_link}",
			langdetect.Hindi:    "नमस्ते {customer_name}, आपका ऑर्डर रास्ते में है 🚚\n{tracking_link}",
		},
	},
	EventOrderOutForDelivery: {
		order: langdetect.Copy{
			langdetect.Hinglish: "Namaste {customer_name}, aapka order aaj delivery ke liye nikal gaya hai 🛵\n{tracking_link}",
			langdetect.Hindi:    "नमस्ते {customer_name}, आपका ऑर्डर आज डिलीवरी के लिए निकल गया है 🛵\n{tracking_link}",
		},
	},
	EventOrderDelivered: {
		order: langdetect.Copy{
			langdetect.Hinglish: "Namaste {customer_name}, aapka order deliver ho gaya hai 🎉\n\nPasand aaya? Rating dene ke liye tap kijiye — bas 10 second lagenge: {review_link}",
			langdetect.Hindi:    "नमस्ते {customer_name}, आपका ऑर्डर डिलीवर हो गया है 🎉\n\nपसंद आया? रेटिंग देने के लिए टैप करें — सिर्फ़ 10 सेकंड लगेंगे: {review_link}",
		},
		booking: langdetect.Copy{
			langdetect.Hinglish: "Namaste {customer_name}, aapki booking poori ho gayi hai 🎉\n\nPasand aaya? Rating dene ke liye tap kijiye — bas 10 second lagenge: {review_link}",
			langdetect.Hindi:    "नमस्ते {customer_name}, आपकी बुकिंग पूरी हो गई है 🎉\n\nपसंद आया? रेटिंग देने के लिए टैप करें — सिर्फ़ 10 सेकंड लगेंगे: {review_link}",
		},
	},
	EventOrderCancelled: {
		order: langdetect.Copy{
			langdetect.Hinglish: "Namaste {customer_name}, aapka order {order_number} cancel ho gaya hai. Agar aisa nahi hona tha, toh yahin reply kijiye, hum madad karenge.",
			langdetect.Hindi:    "नमस्ते {customer_name}, आपका ऑर्डर {order_number} रद्द हो गया है। अगर ऐसा नहीं होना था, तो यहीं जवाब दें, हम मदद करेंगे।",
		},
		booking: langdetect.Copy{
			langdetect.Hinglish: "Namaste {customer_name}, aapki booking {order_number} cancel ho gayi hai. Agar aisa nahi hona tha, toh yahin reply kijiye, hum madad karenge.",
			langdetect.Hindi:    "नमस्ते {customer_name}, आपकी बुकिंग {order_number} रद्द हो गई है। अगर ऐसा नहीं होना था, तो यहीं जवाब दें, हम मदद करेंगे।",
		},
	},
}

// orderPaidCopy is the payment confirmation, one line for an order and one for
// a booking (the shape of defaultBodyCopy, English included: it has no other
// home). Arguments: greeting name, amount.
var orderPaidCopy = struct{ order, booking langdetect.Copy }{
	order: langdetect.Copy{
		langdetect.English:  "✅ Hi %s, we've received your order and payment of %s. Thank you! We'll keep you posted here on WhatsApp.",
		langdetect.Hinglish: "✅ Namaste %s, aapka order aur %s ka payment humein mil gaya hai. Thank you! Aage ki update hum yahin WhatsApp par denge.",
		langdetect.Hindi:    "✅ नमस्ते %s, आपका ऑर्डर और %s का भुगतान हमें मिल गया है। धन्यवाद! आगे की जानकारी हम यहीं WhatsApp पर देंगे।",
	},
	booking: langdetect.Copy{
		langdetect.English:  "✅ Hi %s, we've received your booking and payment of %s. Thank you! We'll keep you posted here on WhatsApp.",
		langdetect.Hinglish: "✅ Namaste %s, aapki booking aur %s ka payment humein mil gaya hai. Thank you! Aage ki update hum yahin WhatsApp par denge.",
		langdetect.Hindi:    "✅ नमस्ते %s, आपकी बुकिंग और %s का भुगतान हमें मिल गया है। धन्यवाद! आगे की जानकारी हम यहीं WhatsApp पर देंगे।",
	},
}

// OrderPaidMessage is the payment confirmation for noun ("order" or "booking")
// in lang, greeting name with the amount already formatted (a ₹ string).
func OrderPaidMessage(noun, name, amount string, lang langdetect.Lang) string {
	c := orderPaidCopy.order
	if noun == "booking" {
		c = orderPaidCopy.booking
	}
	return fmt.Sprintf(c.In(lang), name, amount)
}

// DefaultAutomationBodyIn is the seeded copy for an event in the customer's
// language: English (DefaultAutomationBody) unless a Hinglish or Hindi line
// exists; Marathi reads the Hindi line, every other language reads English.
func DefaultAutomationBodyIn(event, noun string, lang langdetect.Lang) string {
	en := DefaultAutomationBody(event, noun)
	c, ok := defaultBodyCopy[event]
	if !ok || en == "" {
		return en
	}
	tr := c.order
	if noun == "booking" {
		tr = c.booking
	}
	return langdetect.Copy{
		langdetect.English:  en,
		langdetect.Hinglish: tr[langdetect.Hinglish],
		langdetect.Hindi:    tr[langdetect.Hindi],
	}.In(lang)
}

// IsDefaultAutomationBody reports whether a stored free-form body is our seeded
// copy rather than the owner's own words: empty, or byte-equal (after trimming)
// to the English default for either noun. The editor shows the default and
// saves what it shows, so toggling a stage or attaching a template stores the
// default unedited; such a stage still follows the customer's language.
func IsDefaultAutomationBody(event, body string) bool {
	body = strings.TrimSpace(body)
	return body == "" || body == DefaultAutomationBody(event, "order") || body == DefaultAutomationBody(event, "booking")
}

// OrderNotificationLedger is the exactly-once guard for order-lifecycle messages
// (the order_notifications table). ClaimOrderNotification records that (orderID,
// event) is being sent and returns true ONLY the first time — a re-fired courier
// webhook or a re-saved order status returns false, so the caller skips the duplicate
// send. Postgres-backed; unavailable in file mode.
type OrderNotificationLedger interface {
	ClaimOrderNotification(orderID, event string) (bool, error)
}
