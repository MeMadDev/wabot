package bot

import (
	"context"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/langdetect"
	"github.com/memaddev/wabot/internal/outbound"
)

// Founder ruling 2026-12-10 (no DB): a STOP stops only the receiving number's
// mode, and START to that number lifts only that mode's STOP.

func keywordProcessor(t *testing.T) (*Processor, *fakeOptOut, *[]outbound.Message, InboundSender) {
	t.Helper()
	optOut := newFakeOptOut()
	p := quietProcessor(newFakeConvos())
	p.optOut = optOut
	p.llm = panicProvider{t}
	sent := &[]outbound.Message{}
	send := func(_ context.Context, m outbound.Message) (string, error) {
		*sent = append(*sent, m)
		return "out", nil
	}
	return p, optOut, sent, send
}

func modeBot(vertical string) *Bot {
	b := testBot()
	b.WorkspaceID = "ws-1"
	b.Vertical = vertical
	return b
}

func TestStopIsPerMode(t *testing.T) {
	p, optOut, sent, send := keywordProcessor(t)
	ctx := context.Background()
	p.HandleInbound(ctx, modeBot(VerticalPetShop), Inbound{SenderID: "+91 98765 43210", Body: "STOP", MessageID: "a"}, ChannelWhatsApp, send)
	if len(optOut.optOuts) != 1 || optOut.optOuts[0] != (optOutRow{"ws-1", "919876543210", VerticalPetShop}) {
		t.Fatalf("Pets STOP rows = %+v, want one pet_shop row", optOut.optOuts)
	}
	if on, _ := optOut.OptedOutOfMode(ctx, "ws-1", VerticalNone, "919876543210"); on {
		t.Fatal("a STOP to the Pets number opted the customer out of Products")
	}
	// The same customer's STOP to the Products number is a fresh opt-out, confirmed.
	p.HandleInbound(ctx, modeBot(VerticalNone), Inbound{SenderID: "919876543210", Body: "stop", MessageID: "b"}, ChannelWhatsApp, send)
	if len(optOut.optOuts) != 2 || optOut.optOuts[1].vertical != VerticalNone || len(*sent) != 2 {
		t.Fatalf("Products STOP rows = %+v, sends = %d", optOut.optOuts, len(*sent))
	}
}

func TestStartClearsOnlyThatMode(t *testing.T) {
	p, optOut, sent, send := keywordProcessor(t)
	ctx := context.Background()
	optOut.modes[optOut.modeKey("ws-1", VerticalPetShop, "919876543210")] = true
	optOut.modes[optOut.modeKey("ws-1", VerticalNone, "919876543210")] = true
	p.HandleInbound(ctx, modeBot(VerticalPetShop), Inbound{SenderID: "919876543210", Body: "Start", MessageID: "c"}, ChannelWhatsApp, send)
	if optOut.modes[optOut.modeKey("ws-1", VerticalPetShop, "919876543210")] {
		t.Fatal("START to the Pets number left the Pets STOP")
	}
	if !optOut.modes[optOut.modeKey("ws-1", VerticalNone, "919876543210")] {
		t.Fatal("START to the Pets number cleared the Products STOP")
	}
	if len(*sent) != 1 || (*sent)[0].Body != optInConfirm[langdetect.English] {
		t.Fatalf("sends = %+v, want one opt-in confirmation", *sent)
	}
}

// START from someone who is not opted out of the mode (a new customer) is a
// normal message: not handled here, nothing sent.
func TestStartWithoutOptOutFallsThrough(t *testing.T) {
	p, _, sent, send := keywordProcessor(t)
	for _, in := range []Inbound{
		{SenderID: "919800000000", Body: "subscribe", MessageID: "e"},
		{SenderID: "919800000000", Body: "start", MessageID: "f", Interactive: true},
	} {
		if p.handleStartKeyword(context.Background(), modeBot(VerticalPetShop), in, ChannelWhatsApp, send) {
			t.Fatalf("%+v handled as START, want fall-through", in)
		}
	}
	if len(*sent) != 0 {
		t.Fatalf("sends = %+v, want none", *sent)
	}
}

// D3: START from a legacy all-mode opt-out (with or without a STOP for the
// mode as well) gets the fixed "ask the shop" line, never "you're subscribed",
// and never an AI reply (panicProvider).
func TestStartWhileLegacyBlocks(t *testing.T) {
	for _, modeStop := range []bool{false, true} {
		p, optOut, sent, send := keywordProcessor(t)
		optOut.status[optOut.key("ws-1", "919876543210")] = "opted_out"
		if modeStop {
			optOut.modes[optOut.modeKey("ws-1", VerticalPetShop, "919876543210")] = true
		}
		if !p.handleStartKeyword(context.Background(), modeBot(VerticalPetShop), Inbound{SenderID: "919876543210", Body: "start", MessageID: "g"}, ChannelWhatsApp, send) {
			t.Fatalf("modeStop=%v: legacy START fell through to a normal reply", modeStop)
		}
		if len(*sent) != 1 || (*sent)[0].Body != optInLegacyBlocked[langdetect.English] {
			t.Fatalf("modeStop=%v: sends = %+v, want the legacy line", modeStop, *sent)
		}
		if optOut.status[optOut.key("ws-1", "919876543210")] != "opted_out" {
			t.Fatalf("modeStop=%v: START lifted the legacy opt-out", modeStop)
		}
	}
}

// D4: the STOP acknowledgement names what that mode's STOP stops.
func TestStopConfirmIsModeAware(t *testing.T) {
	for _, c := range []struct{ vertical, want string }{
		{VerticalNone, optOutConfirmProducts[langdetect.English]},
		{VerticalPetShop, optOutConfirmPets[langdetect.English]},
	} {
		p, _, sent, send := keywordProcessor(t)
		p.HandleInbound(context.Background(), modeBot(c.vertical), Inbound{SenderID: "919876543210", Body: "STOP", MessageID: "s"}, ChannelWhatsApp, send)
		if len(*sent) != 1 || (*sent)[0].Body != c.want {
			t.Fatalf("mode %q: sends = %+v, want %q", c.vertical, *sent, c.want)
		}
	}
	if !strings.Contains(optOutConfirmPets[langdetect.English], "bills") || !strings.Contains(optOutConfirmPets[langdetect.English], "reminders") ||
		strings.Contains(optOutConfirmProducts[langdetect.English], "bills") || strings.Contains(optOutConfirmProducts[langdetect.English], "reminders") {
		t.Fatal("STOP copy does not match what each mode's STOP suppresses")
	}
}

// S5: STOP/START logs carry only the last 4 digits of the sender.
func TestPhoneTail(t *testing.T) {
	for in, want := range map[string]string{"+91 98765 43210": "…3210", "919876543210": "…3210", "12": "…", "": "…"} {
		if got := phoneTail(in); got != want {
			t.Errorf("phoneTail(%q) = %q, want %q", in, got, want)
		}
	}
}
