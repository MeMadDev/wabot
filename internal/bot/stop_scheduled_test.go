package bot

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/outbound"
)

// fakeRevokingOptOut is a fakeOptOut that also implements the optional pet-shop
// STOP hook (scheduledOptOutRevoker), like PostgresStore.
type fakeRevokingOptOut struct {
	*fakeOptOut
	revoked []optOutRow
	err     error
}

func (f *fakeRevokingOptOut) RevokeOnWhatsAppOptOut(_ context.Context, ws, vertical, phone string) (int, error) {
	f.revoked = append(f.revoked, optOutRow{ws: ws, phone: phone, vertical: vertical})
	return 2, f.err
}

func stopHarness(t *testing.T, store *fakeRevokingOptOut) (*Processor, *Bot, *[]outbound.Message, *fakeConvos) {
	convos := newFakeConvos()
	p := quietProcessor(convos)
	p.optOut = store
	p.llm = panicProvider{t}
	b := testBot()
	b.WorkspaceID = "ws-1"
	var sent []outbound.Message
	return p, b, &sent, convos
}

func TestStop_RevokesScheduledAndKeepsExistingBehaviour(t *testing.T) {
	for _, revokeErr := range []error{nil, errors.New("db down")} {
		store := &fakeRevokingOptOut{fakeOptOut: newFakeOptOut(), err: revokeErr}
		p, b, sent, convos := stopHarness(t, store)
		send := func(_ context.Context, m outbound.Message) (string, error) {
			*sent = append(*sent, m)
			return "out-1", nil
		}
		p.HandleInbound(context.Background(), b, Inbound{
			SenderID: "+91 98765 43210", SenderName: "Asha", Body: "band karo", MessageID: "in-1",
		}, ChannelWhatsApp, send)

		// Existing STOP behaviour, unchanged whether or not the hook errors.
		if len(store.optOuts) != 1 || store.optOuts[0].phone != "919876543210" {
			t.Fatalf("opt-outs = %+v", store.optOuts)
		}
		if len(*sent) != 1 || !strings.Contains((*sent)[0].Body, "unsubscribed") || len(convos.outbound) != 1 {
			t.Fatalf("want exactly one confirm, got %+v", *sent)
		}
		// The hook ran once with the workspace + normalized phone.
		if len(store.revoked) != 1 || store.revoked[0] != (optOutRow{ws: "ws-1", phone: "919876543210"}) {
			t.Fatalf("revoked = %+v", store.revoked)
		}
	}
}

// An already opted-out contact is still not re-written or re-confirmed, but the
// hook runs (a reminders consent granted since must still be revoked).
func TestStop_AlreadyOptedOutStillRevokes(t *testing.T) {
	store := &fakeRevokingOptOut{fakeOptOut: newFakeOptOut()}
	store.status["ws-1|919876543210"] = "opted_out"
	p, b, _, _ := stopHarness(t, store)
	sends := 0
	send := func(context.Context, outbound.Message) (string, error) { sends++; return "x", nil }
	p.HandleInbound(context.Background(), b, Inbound{SenderID: "919876543210", Body: "stop", MessageID: "in-2"}, ChannelWhatsApp, send)
	if len(store.optOuts) != 0 || sends != 0 {
		t.Fatalf("writes %d / sends %d, want 0/0", len(store.optOuts), sends)
	}
	if len(store.revoked) != 1 {
		t.Fatalf("revoked = %+v, want 1 call", store.revoked)
	}
}

// When the opt-out itself can't be recorded (fall through to the AI), or the
// message isn't a STOP, the hook never runs.
func TestStop_HookSkippedWhenNoOptOut(t *testing.T) {
	stop := Inbound{SenderID: "919876543210", Body: "stop"}
	send := func(context.Context, outbound.Message) (string, error) { return "x", nil }

	store := &fakeRevokingOptOut{fakeOptOut: newFakeOptOut()}
	store.writeErr = errors.New("db down")
	p, b, _, _ := stopHarness(t, store)
	if p.handleStopKeyword(context.Background(), b, stop, ChannelWhatsApp, send) {
		t.Fatal("handled=true on write error")
	}
	if len(store.revoked) != 0 {
		t.Fatal("hook ran although no opt-out was recorded")
	}

	store = &fakeRevokingOptOut{fakeOptOut: newFakeOptOut()}
	p, b, _, _ = stopHarness(t, store)
	for _, in := range []Inbound{
		{SenderID: "919876543210", Body: "please don't stop my order"},
		{SenderID: "919876543210", Body: "Cancel", Interactive: true},
	} {
		if p.handleStopKeyword(context.Background(), b, in, ChannelWhatsApp, send) {
			t.Fatalf("%q handled as STOP", in.Body)
		}
	}
	if len(store.revoked) != 0 {
		t.Fatal("hook ran for a non-STOP message")
	}
}
