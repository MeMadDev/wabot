package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/marketing"
)

// textsByRecipient maps each recipient to the free-form texts sent to it.
func textsByRecipient(t *testing.T, g *graphSends) map[string][]string {
	t.Helper()
	g.mu.Lock()
	defer g.mu.Unlock()
	out := map[string][]string{}
	for _, raw := range g.sends {
		var b struct {
			To   string `json:"to"`
			Text struct {
				Body string `json:"body"`
			} `json:"text"`
		}
		if err := json.Unmarshal([]byte(raw), &b); err != nil {
			t.Fatal(err)
		}
		out[b.To] = append(out[b.To], b.Text.Body)
	}
	return out
}

// End to end on Postgres: the customer's turns are read from messages for the
// order's connected bot, the payment confirmation and an unedited order update
// go out in that language, and the owner's own words go out byte for byte.
func TestOrderMessagesLanguageDB(t *testing.T) {
	f := newSendFixture(t)
	botID := "itest-cb-" + f.ws[:8]
	seed := func(waID string, msgs ...string) {
		for i, m := range msgs {
			if !f.pg.RecordInbound(botID, waID, m, fmt.Sprintf("wamid.lang-%s-%d-%s", waID, i, f.ws[:8]), bot.ChannelWhatsApp, "") {
				t.Fatalf("inbound %q not recorded", m)
			}
		}
	}
	const (
		hindi, hinglish, marathi, tamil, silent = "919811100051", "919811100052", "919811100053", "919811100054", "919811100055"
	)
	seed(hindi, msgHindi, "ok")
	seed(hinglish, msgHinglish)
	seed(marathi, msgMarathi)
	seed(tamil, msgTamil)
	newOrder := func(phone, kind string) bot.Order {
		o, err := f.pg.CreateOrder(bot.Order{WorkspaceID: f.ws, Source: "web", Kind: kind, CustomerName: "Asha Verma",
			CustomerPhone: phone, Amount: 179900, Subtotal: 179900})
		if err != nil {
			t.Fatal(err)
		}
		return o
	}

	for _, phone := range []string{hindi, hinglish, marathi, tamil, silent} {
		f.s.finalizePaidOrder(newOrder(phone, "order"))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := f.s.Drain(ctx); err != nil {
		t.Fatal(err)
	}
	en := "✅ Hi Asha, we've received your order and payment of ₹1,799. Thank you! We'll keep you posted here on WhatsApp."
	hi := "✅ नमस्ते Asha, आपका ऑर्डर और ₹1,799 का भुगतान हमें मिल गया है। धन्यवाद! आगे की जानकारी हम यहीं WhatsApp पर देंगे।"
	paid := map[string]string{
		hindi:    hi,
		hinglish: "✅ Namaste Asha, aapka order aur ₹1,799 ka payment humein mil gaya hai. Thank you! Aage ki update hum yahin WhatsApp par denge.",
		marathi:  hi,
		tamil:    en,
		silent:   en,
	}
	got := textsByRecipient(t, f.g)
	for phone, want := range paid {
		if len(got[phone]) != 1 || got[phone][0] != want {
			t.Errorf("order paid to %s = %q, want %q", phone, got[phone], want)
		}
		// An automatic message is not a staff take-over: the AI keeps answering.
		if st, err := f.pg.IsPaused(botID, phone); err != nil || st.Paused {
			t.Errorf("after the order-paid message to %s: paused %v, err %v", phone, st.Paused, err)
		}
	}

	// Order updates, in the 24 h window of the Hindi customer.
	owner := "Parcel {order_number} left the shop, {customer_name} 📦"
	if err := f.pg.SaveMarketingAutomation(f.ws, marketing.Automation{Event: marketing.EventOrderShipped, Enabled: true, FreeformBody: owner}); err != nil {
		t.Fatal(err)
	}
	unedited := marketing.DefaultAutomationBody(marketing.EventOrderDelivered, "order")
	if err := f.pg.SaveMarketingAutomation(f.ws, marketing.Automation{Event: marketing.EventOrderDelivered, Enabled: true, FreeformBody: unedited}); err != nil {
		t.Fatal(err)
	}
	o := newOrder(hindi, "booking")
	for _, ev := range []string{marketing.EventOrderConfirmed, marketing.EventOrderShipped, marketing.EventOrderDelivered} {
		f.s.sendOrderLifecycleMessage(context.Background(), f.ws, o, ev)
	}
	want := []string{
		hi,
		"नमस्ते Asha, आपकी बुकिंग कन्फ़र्म हो गई है ✅",
		"Parcel " + marketing.OrderNumber(o.ID) + " left the shop, Asha 📦",
		"नमस्ते Asha, आपकी बुकिंग पूरी हो गई है 🎉",
	}
	got = textsByRecipient(t, f.g)
	if fmt.Sprint(got[hindi]) != fmt.Sprint(want) {
		t.Fatalf("texts to the Hindi customer =\n%q\nwant\n%q", got[hindi], want)
	}
}
