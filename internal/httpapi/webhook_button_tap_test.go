package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/llm"
	"github.com/memaddev/wabot/internal/store"
	"github.com/memaddev/wabot/internal/whatsapp"
)

// A customer's tap on a template quick-reply button (a broadcast or reminder
// button) is their message: stored, answered, counted as needs-reply when a
// human owns the chat, and it reopens the 24-hour window. Before QA 968fc5c5
// the processor dropped every non-pet tap unrecorded.

const (
	tapPayload = "BOOK_NOW"
	tapText    = "Book now"
)

// buttonTapBody is the webhook Meta sends for a template quick-reply tap.
func buttonTapBody(phoneID, from, msgID string) []byte {
	return buttonTapBodyWith(phoneID, from, msgID, tapPayload, tapText)
}

func buttonTapBodyWith(phoneID, from, msgID, payload, text string) []byte {
	return []byte(`{"object":"whatsapp_business_account","entry":[{"id":"1","changes":[{"field":"messages","value":{
	  "metadata":{"phone_number_id":"` + phoneID + `"},
	  "contacts":[{"wa_id":"` + from + `","profile":{"name":"Asha"}}],
	  "messages":[{"from":"` + from + `","id":"` + msgID + `","type":"button",
	    "context":{"from":"` + phoneID + `","id":"wamid.template-out"},
	    "button":{"payload":"` + payload + `","text":"` + text + `"}}]}}]}]}`)
}

// heardLLM answers every turn with tapReply and keeps the last user message.
type heardLLM struct {
	mu    sync.Mutex
	calls int
	last  string
}

const tapReply = "Sure! Which day suits you?"

func (h *heardLLM) answer(userMessage string) (string, int, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.calls++
	h.last = userMessage
	return `{"messages":[{"type":"text","body":"` + tapReply + `"}]}`, 42, nil
}

func (h *heardLLM) Generate(_ context.Context, _ string, _ []llm.Message, userMessage string) (string, int, error) {
	return h.answer(userMessage)
}

func (h *heardLLM) GenerateJSON(_ context.Context, _ string, _ []llm.Message, userMessage string) (string, int, error) {
	return h.answer(userMessage)
}

// Offline, over the real router: the signed tap webhook reaches the reply
// engine with the button's label as the customer's text and is answered once,
// even when Meta retries it.
func TestWebhookTemplateButtonTapAnswered(t *testing.T) {
	heard := &heardLLM{}
	h := newE2E(t, &replyLLM{}, liveBot())
	h.srv.processor = bot.NewProcessor(h.srv.registry, heard, whatsapp.NewClient("global-token"),
		store.NewConversationStore(20), nil, nil, nil, nil, h.srv.log)
	body := buttonTapBody(e2ePhoneID, e2eCustomer, "wamid.tap1")
	for i := 0; i < 2; i++ {
		if code := h.post(t, body, sign(body)); code != http.StatusOK {
			t.Fatalf("webhook code = %d, want 200", code)
		}
		h.drain(t)
	}
	sends := h.graph.all()
	if len(sends) != 1 || sends[0].To != e2eCustomer || sends[0].Text != tapReply {
		t.Fatalf("a quick-reply tap got sends %+v, want one reply", sends)
	}
	if heard.calls != 1 || heard.last != tapText {
		t.Errorf("the reply engine was called %d times and heard %q, want once with the button label %q", heard.calls, heard.last, tapText)
	}
}

// With Postgres: the tap is stored as the customer's inbound message, so a chat
// past 24 hours is open again; on a chat a human owns, it goes to needs-reply
// and the bot stays silent.
func TestTemplateButtonTapReopensWindowDB(t *testing.T) {
	f := newTplFixture(t)
	reg, err := bot.LoadRegistry(f.pg)
	if err != nil {
		t.Fatal(err)
	}
	proc := bot.NewProcessor(reg, &heardLLM{}, whatsapp.NewClient("tok"), f.pg, nil, nil, f.pg, nil, f.s.log)
	proc.SetSendQuota(f.pg)
	f.s.processor = proc
	cfg, err := f.pg.GetInWorkspace(f.petBot, f.wsID)
	if err != nil {
		t.Fatal(err)
	}
	answered, owned := "919811100090", "919811100091"
	for _, waID := range []string{answered, owned} {
		if _, err := f.pg.Pool().Exec(context.Background(),
			`insert into messages (bot_id, wa_id, direction, body, channel, created_at)
			 values ($1, $2, 'in', 'hello', 'whatsapp', now() - interval '30 hours')`, f.petBot, waID); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.pg.SetPaused(f.petBot, owned, true); err != nil {
		t.Fatal(err)
	}
	inWindow := func(waID string) bool {
		t.Helper()
		w := modeDo(t, f.h, http.MethodGet, f.chat(waID)+"/templates", nil)
		var got inboxTemplates
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != http.StatusOK {
			t.Fatalf("templates %s = %d %s", waID, w.Code, w.Body)
		}
		return got.InWindow
	}
	if inWindow(answered) || inWindow(owned) {
		t.Fatal("a 30-hour-old chat reads as inside the window")
	}

	for _, waID := range []string{answered, owned} {
		msgs, err := whatsapp.ParseInbound(buttonTapBody(cfg.PhoneNumberID, waID, "wamid.tap-"+f.wsID+"-"+waID))
		if err != nil || len(msgs) != 1 {
			t.Fatalf("parse = %+v %v", msgs, err)
		}
		proc.Handle(context.Background(), msgs[0])
	}

	for _, waID := range []string{answered, owned} {
		if !inWindow(waID) {
			t.Errorf("%s: the tap did not reopen the 24-hour window", waID)
		}
		thread, err := f.pg.ConversationMessages(f.petBot, waID)
		if err != nil {
			t.Fatal(err)
		}
		if len(thread) < 2 || thread[1].Direction != "in" || thread[1].Body != tapText {
			t.Errorf("%s: thread = %+v, want the tap stored as an inbound %q", waID, thread, tapText)
		}
	}
	if n := f.graph.count(); n != 1 {
		t.Errorf("sends = %d, want 1 (the bot answers the open chat, stays silent on the owned one)", n)
	}
	if n := f.openEvents(t, owned); n != 1 {
		t.Errorf("owned chat open events = %d, want 1 (needs-reply)", n)
	}
}

// With Postgres, through Processor.Handle: a "Stop promotions" template tap
// (Meta's marketing opt-out button) opts the customer out of the number's mode
// like a typed STOP, with the mode's confirmation and no AI call; a normal
// button tap from another customer does not.
func TestTemplateStopTapOptsOutDB(t *testing.T) {
	f := newTplFixture(t)
	reg, err := bot.LoadRegistry(f.pg)
	if err != nil {
		t.Fatal(err)
	}
	heard := &heardLLM{}
	proc := bot.NewProcessor(reg, heard, whatsapp.NewClient("tok"), f.pg, nil, nil, f.pg, nil, f.s.log)
	proc.SetSendQuota(f.pg)
	cfg, err := f.pg.GetInWorkspace(f.petBot, f.wsID)
	if err != nil {
		t.Fatal(err)
	}
	stopper, shopper := "919811100092", "919811100093"
	for _, c := range []struct{ waID, payload, text string }{
		{stopper, "Stop promotions", "Stop promotions"},
		{shopper, tapPayload, tapText},
	} {
		msgs, err := whatsapp.ParseInbound(buttonTapBodyWith(cfg.PhoneNumberID, c.waID, "wamid.stop-"+f.wsID+"-"+c.waID, c.payload, c.text))
		if err != nil || len(msgs) != 1 {
			t.Fatalf("parse = %+v %v", msgs, err)
		}
		proc.Handle(context.Background(), msgs[0])
	}
	ctx := context.Background()
	if out, err := f.pg.OptedOutOfMode(ctx, f.wsID, bot.VerticalPetShop, stopper); err != nil || !out {
		t.Fatalf("stop tap: opted out of pets = %v (%v), want true", out, err)
	}
	if out, _ := f.pg.OptedOutOfMode(ctx, f.wsID, bot.VerticalNone, stopper); out {
		t.Error("a stop tap on the Pets number opted the customer out of Products")
	}
	if out, _ := f.pg.OptedOutOfMode(ctx, f.wsID, bot.VerticalPetShop, shopper); out {
		t.Error("a normal button tap opted the customer out")
	}
	if heard.calls != 1 || heard.last != tapText {
		t.Errorf("reply engine calls = %d (last %q), want one, for the normal tap only", heard.calls, heard.last)
	}
	thread, err := f.pg.ConversationMessages(f.petBot, stopper)
	if err != nil {
		t.Fatal(err)
	}
	last := thread[len(thread)-1]
	if last.Direction != "out" || !strings.HasPrefix(last.Body, "You're unsubscribed") || !strings.Contains(last.Body, "reminders") {
		t.Errorf("stop tap thread ends with %+v, want the Pets STOP confirmation", last)
	}
}
