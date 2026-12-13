package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/langdetect"
	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/outbound"
	"github.com/memaddev/wabot/internal/store"
)

// Sample customer messages, one per language under test.
const (
	msgEnglish  = "What is the price of the blue kurta?"
	msgHinglish = "kitne ka hai bhai"
	msgHindi    = "कितना है?"
	msgMarathi  = "मला किंमत सांगा, किती आहे?"
	msgTamil    = "விலை என்ன?"
)

// capStore lists every bot as public (the file store does not keep the flag)
// and every bot is past its daily cap.
type capStore struct{ *bot.FileStore }

func (c capStore) List() ([]bot.BotConfig, error) {
	cfgs, err := c.FileStore.List()
	for i := range cfgs {
		cfgs[i].PublicEnabled = true
	}
	return cfgs, err
}

var _ bot.PublicUsageStore = capStore{}

func (capStore) ReservePublicSlot(string) (int, error) { return bot.PublicDailyMessageCap + 1, nil }
func (capStore) AddPublicTokens(string, int)           {}

// Over the cap, the widget visitor gets the cap line in their message's
// language (no LLM call: the server has no processor); Marathi reads Hindi,
// Tamil reads English, and English is today's line byte for byte.
func TestPublicCapReplyLanguage(t *testing.T) {
	fs := bot.NewFileStore(t.TempDir())
	const id = "cap-lang-bot"
	if _, err := fs.Save(bot.BotConfig{ID: id, Name: "Shop", SystemPrompt: "x"}); err != nil {
		t.Fatal(err)
	}
	reg, err := bot.LoadRegistry(capStore{fs})
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{store: capStore{fs}, registry: reg, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	r := chi.NewRouter()
	s.publicRoutes(r)

	english := "Sorry, this assistant is taking a break (daily limit reached). Please try again later. 🙏"
	hindi := "माफ़ कीजिए, यह असिस्टेंट अभी ब्रेक पर है (आज की लिमिट पूरी हो गई)। कृपया थोड़ी देर बाद फिर कोशिश करें। 🙏"
	cases := []struct{ text, want string }{
		{msgEnglish, english},
		{msgHinglish, "Sorry, yeh assistant abhi break par hai (aaj ki limit poori ho gayi). Thodi der baad phir try kijiye. 🙏"},
		{msgHindi, hindi},
		{msgMarathi, hindi},
		{msgTamil, english},
		{"2", english},
	}
	for _, c := range cases {
		raw, _ := json.Marshal(map[string]string{"text": c.text})
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/chat/"+id, bytes.NewReader(raw)))
		var got struct {
			Messages []struct{ Text string } `json:"messages"`
		}
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &got) != nil || len(got.Messages) != 1 {
			t.Fatalf("%q: %d %s", c.text, w.Code, w.Body)
		}
		if got.Messages[0].Text != c.want {
			t.Errorf("%q: got %q, want %q", c.text, got.Messages[0].Text, c.want)
		}
	}
}

// The payment confirmation per language and noun. English is the pre-change
// sentence byte for byte; a missing name greets "there" / "ji" / "जी".
func TestOrderPaidMessageLanguage(t *testing.T) {
	order := bot.Order{Kind: "order", CustomerName: "Asha Verma", Amount: 179900}
	booking := bot.Order{Kind: "booking", CustomerName: "Asha Verma", Amount: 50000}
	noName := bot.Order{Kind: "order", Amount: 179900}
	enOrder := "✅ Hi Asha, we've received your order and payment of ₹1,799. Thank you! We'll keep you posted here on WhatsApp."
	hiOrder := "✅ नमस्ते Asha, आपका ऑर्डर और ₹1,799 का भुगतान हमें मिल गया है। धन्यवाद! आगे की जानकारी हम यहीं WhatsApp पर देंगे।"
	cases := []struct {
		name string
		o    bot.Order
		lang langdetect.Lang
		want string
	}{
		{"english", order, langdetect.English, enOrder},
		{"unknown", order, langdetect.Unknown, enOrder},
		{"tamil", order, langdetect.Tamil, enOrder},
		{"english booking", booking, langdetect.English, "✅ Hi Asha, we've received your booking and payment of ₹500. Thank you! We'll keep you posted here on WhatsApp."},
		{"english no name", noName, langdetect.English, "✅ Hi there, we've received your order and payment of ₹1,799. Thank you! We'll keep you posted here on WhatsApp."},
		{"hinglish", order, langdetect.Hinglish, "✅ Namaste Asha, aapka order aur ₹1,799 ka payment humein mil gaya hai. Thank you! Aage ki update hum yahin WhatsApp par denge."},
		{"hinglish booking", booking, langdetect.Hinglish, "✅ Namaste Asha, aapki booking aur ₹500 ka payment humein mil gaya hai. Thank you! Aage ki update hum yahin WhatsApp par denge."},
		{"hinglish no name", noName, langdetect.Hinglish, "✅ Namaste ji, aapka order aur ₹1,799 ka payment humein mil gaya hai. Thank you! Aage ki update hum yahin WhatsApp par denge."},
		{"hindi", order, langdetect.Hindi, hiOrder},
		{"marathi", order, langdetect.Marathi, hiOrder},
		{"hindi booking", booking, langdetect.Hindi, "✅ नमस्ते Asha, आपकी बुकिंग और ₹500 का भुगतान हमें मिल गया है। धन्यवाद! आगे की जानकारी हम यहीं WhatsApp पर देंगे।"},
		{"hindi no name", noName, langdetect.Hindi, "✅ नमस्ते जी, आपका ऑर्डर और ₹1,799 का भुगतान हमें मिल गया है। धन्यवाद! आगे की जानकारी हम यहीं WhatsApp पर देंगे।"},
	}
	for _, c := range cases {
		got := orderPaidMessage(c.o, c.lang)
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
		if utf8.RuneCountInString(got) > outbound.MaxTextBody {
			t.Errorf("%s: %d characters", c.name, utf8.RuneCountInString(got))
		}
	}
}

// langFake is a lifecycleFake with a connected Products bot, so the server can
// read the customer's history from that bot's conversation.
type langFake struct {
	*lifecycleFake
	bots []bot.BotConfig
}

func (f langFake) ListByWorkspace(string, string) ([]bot.BotConfig, error) { return f.bots, nil }

const langBot = "lang-bot"

// langServer seeds each wa_id's customer turns, oldest first, on the connected
// bot, plus one bot turn so only the customer's turns can decide.
func langServer(t *testing.T, f *lifecycleFake, turns map[string][]string) *Server {
	t.Helper()
	conv := store.NewConversationStore(12)
	for waID, msgs := range turns {
		for i, m := range msgs {
			conv.RecordInbound(langBot, waID, m, waID+string(rune('a'+i)), bot.ChannelWhatsApp, "")
			conv.RecordOutbound(langBot, waID, "नमस्ते, ₹760 है", "", bot.ChannelWhatsApp)
		}
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return &Server{
		store:     langFake{f, []bot.BotConfig{{ID: "no-number"}, {ID: langBot, PhoneNumberID: "pn1"}}},
		processor: bot.NewProcessor(nil, nil, nil, conv, nil, nil, nil, nil, log),
		log:       log,
	}
}

// The language comes from the connected bot's history for the normalized phone;
// "ok" after Hindi stays Hindi; no processor, no number or no history is Unknown.
func TestServerCustomerLanguage(t *testing.T) {
	const phone = "919876543210"
	s := langServer(t, newLifecycleFake(), map[string][]string{phone: {msgHindi, "ok"}})
	for _, typed := range []string{phone, "98765 43210", "+91 98765-43210"} {
		if got := s.customerLanguage(s.connectedBot("wsA", bot.VerticalNone), typed); got != langdetect.Hindi {
			t.Errorf("%q: got %v, want Hindi", typed, got)
		}
	}
	if got := s.customerLanguage(s.connectedBot("wsA", bot.VerticalNone), "919800000000"); got != langdetect.Unknown {
		t.Errorf("no history: got %v", got)
	}
	if got := s.customerLanguage(s.connectedBot("wsA", bot.VerticalNone), "12-34"); got != langdetect.Unknown {
		t.Errorf("unusable phone: got %v", got)
	}
	noNumber := langServer(t, newLifecycleFake(), map[string][]string{phone: {msgHindi}})
	noNumber.store = langFake{newLifecycleFake(), []bot.BotConfig{{ID: langBot}}}
	if got := noNumber.customerLanguage(noNumber.connectedBot("wsA", bot.VerticalNone), phone); got != langdetect.Unknown {
		t.Errorf("no connected bot: got %v", got)
	}
	if got := (&Server{store: s.store}).customerLanguage(s.connectedBot("wsA", bot.VerticalNone), phone); got != langdetect.Unknown {
		t.Errorf("no processor: got %v", got)
	}
}

// An order update follows the customer's language only when the stage carries
// our seeded copy (never saved, or saved unedited from the editor); the owner's
// own words go out byte for byte, and the out-of-window template path is unchanged.
func TestDeliverOrderLifecycleLanguage(t *testing.T) {
	const phone = "919876543210"
	ownerBody := "Order {order_number} confirmed, {customer_name}! Paid {amount}."
	cases := []struct {
		name    string
		history []string
		saved   *marketing.Automation
		order   func(bot.Order) bot.Order
		want    string
	}{
		{name: "english", history: []string{msgEnglish}, want: "Hi Asha, your order is confirmed ✅"},
		{name: "no history", want: "Hi Asha, your order is confirmed ✅"},
		{name: "hinglish", history: []string{msgHinglish}, want: "Namaste Asha, aapka order confirm ho gaya hai ✅"},
		{name: "hindi", history: []string{msgHindi}, want: "नमस्ते Asha, आपका ऑर्डर कन्फ़र्म हो गया है ✅"},
		{name: "ok after hindi", history: []string{msgHindi, "ok"}, want: "नमस्ते Asha, आपका ऑर्डर कन्फ़र्म हो गया है ✅"},
		{name: "marathi", history: []string{msgMarathi}, want: "नमस्ते Asha, आपका ऑर्डर कन्फ़र्म हो गया है ✅"},
		{name: "tamil", history: []string{msgTamil}, want: "Hi Asha, your order is confirmed ✅"},
		{name: "hindi booking", history: []string{msgHindi},
			order: func(o bot.Order) bot.Order { o.Kind = "booking"; return o },
			want:  "नमस्ते Asha, आपकी बुकिंग कन्फ़र्म हो गई है ✅"},
		{name: "hindi no name", history: []string{msgHindi},
			order: func(o bot.Order) bot.Order { o.CustomerName = ""; return o },
			want:  "नमस्ते जी, आपका ऑर्डर कन्फ़र्म हो गया है ✅"},
		{name: "saved unedited default", history: []string{msgHindi},
			saved: &marketing.Automation{Enabled: true, FreeformBody: marketing.DefaultAutomationBody(marketing.EventOrderConfirmed, "order")},
			want:  "नमस्ते Asha, आपका ऑर्डर कन्फ़र्म हो गया है ✅"},
		{name: "owner words", history: []string{msgHindi},
			saved: &marketing.Automation{Enabled: true, FreeformBody: ownerBody},
			want:  "Order ABC12345 confirmed, Asha! Paid ₹1,799."},
		{name: "owner words, no name", history: []string{msgHindi},
			saved: &marketing.Automation{Enabled: true, FreeformBody: ownerBody},
			order: func(o bot.Order) bot.Order { o.CustomerName = ""; return o },
			want:  "Order ABC12345 confirmed, there! Paid ₹1,799."},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newLifecycleFake()
			f.inWindow[phone] = true
			if c.saved != nil {
				a := *c.saved
				a.Event = marketing.EventOrderConfirmed
				_ = f.SaveMarketingAutomation("wsA", a)
			}
			order := testOrder("confirmed")
			if c.order != nil {
				order = c.order(order)
			}
			tx := &fakeTransport{}
			langServer(t, f, map[string][]string{phone: c.history}).
				deliverOrderLifecycle(context.Background(), "wsA", order, marketing.EventOrderConfirmed, tx)
			if len(tx.freeforms) != 1 || tx.freeforms[0] != c.want {
				t.Fatalf("got %q, want %q", tx.freeforms, c.want)
			}
		})
	}

	t.Run("out of window sends the template whatever the language", func(t *testing.T) {
		f := newLifecycleFake()
		_ = f.SaveMarketingAutomation("wsA", marketing.Automation{Event: marketing.EventOrderShipped, Enabled: true, TemplateID: "tpl-1"})
		tx := &fakeTransport{}
		langServer(t, f, map[string][]string{phone: {msgHindi}}).
			deliverOrderLifecycle(context.Background(), "wsA", testOrder("shipped"), marketing.EventOrderShipped, tx)
		if len(tx.freeforms) != 0 || tx.templates != 1 {
			t.Fatalf("want 0 free-form + 1 template, got %d/%d", len(tx.freeforms), tx.templates)
		}
	})
}
