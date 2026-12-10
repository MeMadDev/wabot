package bot

import (
	"context"
	"testing"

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
	if len(*sent) != 1 || (*sent)[0].Body != optInConfirm {
		t.Fatalf("sends = %+v, want one opt-in confirmation", *sent)
	}
}

// START from someone with no STOP for the mode (a new customer, or a legacy
// all-mode opt-out) is a normal message: not handled here, nothing sent.
func TestStartWithoutModeStopFallsThrough(t *testing.T) {
	p, optOut, sent, send := keywordProcessor(t)
	optOut.status[optOut.key("ws-1", "919876543210")] = "opted_out"
	for _, in := range []Inbound{
		{SenderID: "919876543210", Body: "start", MessageID: "d"},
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

// START that clears the mode's STOP while a legacy all-mode opt-out still
// blocks sends no "you're subscribed" (it would be untrue).
func TestStartNoAckWhileLegacyBlocks(t *testing.T) {
	p, optOut, sent, send := keywordProcessor(t)
	optOut.status[optOut.key("ws-1", "919876543210")] = "opted_out"
	optOut.modes[optOut.modeKey("ws-1", VerticalPetShop, "919876543210")] = true
	if p.handleStartKeyword(context.Background(), modeBot(VerticalPetShop), Inbound{SenderID: "919876543210", Body: "start", MessageID: "g"}, ChannelWhatsApp, send) {
		t.Fatal("START handled as re-subscribed while the legacy opt-out still blocks")
	}
	if len(*sent) != 0 {
		t.Fatalf("sends = %+v, want no confirmation", *sent)
	}
}
