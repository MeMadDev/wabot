package bot

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/consent"
	"github.com/memaddev/wabot/internal/outbound"
	"github.com/memaddev/wabot/internal/petshop"
	"github.com/memaddev/wabot/internal/products"
	"github.com/memaddev/wabot/internal/scheduler"
	"github.com/memaddev/wabot/internal/whatsapp"
)

// fakePetProfiles is a ProfileResolver that also records pet consent taps.
type fakePetProfiles struct {
	handled bool
	err     error
	taps    []bool // granted per call
	phones  []string
	modes   []string
}

func (f *fakePetProfiles) ResolveProfile(wsID, rawPhone, _, _, _ string) (Profile, error) {
	return Profile{ID: "p1", WorkspaceID: wsID, Phone: rawPhone}, nil
}

func (f *fakePetProfiles) RecordPetConsentTap(_ context.Context, _, vertical, phone, _ string, granted bool) (bool, error) {
	f.modes = append(f.modes, vertical)
	f.taps = append(f.taps, granted)
	f.phones = append(f.phones, phone)
	return f.handled, f.err
}

func petTapHarness(t *testing.T, rec *fakePetProfiles) (*Processor, *Bot, *fakeConvos) {
	convos := newFakeConvos()
	p := quietProcessor(convos)
	p.profiles = rec
	p.llm = panicProvider{t}
	b := testBot()
	b.WorkspaceID = "ws-pet"
	b.Vertical = VerticalPetShop
	return p, b, convos
}

func TestPetConsentTapHandled(t *testing.T) {
	for _, c := range []struct {
		id      string
		granted bool
		reply   string
	}{
		{petshop.ButtonRemindYes, true, petshop.ConsentYesReply},
		{petshop.ButtonRemindNo, false, petshop.ConsentNoReply},
		{petshop.ButtonRemindStop, false, petshop.ConsentNoReply},
	} {
		rec := &fakePetProfiles{handled: true}
		p, b, convos := petTapHarness(t, rec)
		var sent []outbound.Message
		send := func(_ context.Context, m outbound.Message) (string, error) { sent = append(sent, m); return "out", nil }
		// The tap title is a common word ("Stop reminders"); the id decides.
		p.HandleInbound(context.Background(), b, Inbound{SenderID: "+91 98200 12345", Body: "Stop reminders",
			Interactive: true, InteractiveID: c.id, MessageID: "m-" + c.id, ReplyToID: "wamid.ask"}, ChannelWhatsApp, send)
		if len(rec.taps) != 1 || rec.taps[0] != c.granted || rec.phones[0] != "919820012345" {
			t.Fatalf("%s: taps %v phones %v", c.id, rec.taps, rec.phones)
		}
		if rec.modes[0] != VerticalPetShop { // the receiving bot's mode, not the workspace's
			t.Fatalf("%s: tap recorded with mode %q", c.id, rec.modes[0])
		}
		if len(sent) != 1 || sent[0].Body != c.reply || len(convos.outbound) != 1 {
			t.Fatalf("%s: sent %+v", c.id, sent)
		}
	}
}

// Messages outside the pet: namespace fall through untouched; every pet: tap is
// owned by the gate — one that can't be recorded (unknown id, not a pet shop
// customer, store error, file mode) is logged and dropped, never sent to the AI.
func TestPetConsentGateRouting(t *testing.T) {
	send := func(context.Context, outbound.Message) (string, error) { return "x", nil }
	cases := []struct {
		name    string
		rec     *fakePetProfiles
		in      Inbound
		chn     string
		handled bool
		taps    int
	}{
		{"catalogue cursor", &fakePetProfiles{handled: true}, Inbound{SenderID: "919820012345", Interactive: true, InteractiveID: "cat_more:10"}, ChannelWhatsApp, false, 0},
		{"typed text", &fakePetProfiles{handled: true}, Inbound{SenderID: "919820012345", Body: "yes remind me"}, ChannelWhatsApp, false, 0},
		{"instagram", &fakePetProfiles{handled: true}, Inbound{SenderID: "919820012345", Interactive: true, InteractiveID: petshop.ButtonRemindYes}, ChannelInstagram, false, 0},
		{"unknown pet id", &fakePetProfiles{handled: true}, Inbound{SenderID: "919820012345", Interactive: true, InteractiveID: "pet:grooming:x"}, ChannelWhatsApp, true, 0},
		{"not applied", &fakePetProfiles{handled: false}, Inbound{SenderID: "919820012345", Interactive: true, InteractiveID: petshop.ButtonRemindYes}, ChannelWhatsApp, true, 1},
		{"store error", &fakePetProfiles{handled: true, err: errors.New("db down")}, Inbound{SenderID: "919820012345", Interactive: true, InteractiveID: petshop.ButtonRemindStop}, ChannelWhatsApp, true, 1},
	}
	for _, c := range cases {
		p, b, convos := petTapHarness(t, c.rec)
		if got := p.petConsentGate(context.Background(), b, c.in, c.chn, send); got != c.handled {
			t.Errorf("%s: handled=%v, want %v", c.name, got, c.handled)
		}
		if len(c.rec.taps) != c.taps {
			t.Errorf("%s: recorder called %d times, want %d", c.name, len(c.rec.taps), c.taps)
		}
		if c.handled && c.taps == 1 && !c.rec.handled && len(convos.outbound) != 0 {
			t.Errorf("%s: acknowledged an unrecorded tap", c.name)
		}
	}
	// File mode (no spine store): the tap is still swallowed, never reaches the AI.
	p, b, _ := petTapHarness(t, &fakePetProfiles{handled: true})
	p.profiles = nil
	if !p.petConsentGate(context.Background(), b, Inbound{SenderID: "919820012345", Interactive: true, InteractiveID: petshop.ButtonRemindYes}, ChannelWhatsApp, send) {
		t.Fatal("a pet tap fell through with no store")
	}
}

// sentTo records an outbound message from the workspace's bot to phone with
// wamid, so a tap replying to it counts as a reply to our message.
func sentTo(t *testing.T, s *PostgresStore, wsID, phone, wamid string) {
	t.Helper()
	if _, err := s.pool.Exec(context.Background(), `
		insert into messages (bot_id, wa_id, direction, body, wa_message_id)
		select id, $2, 'out', 'Would you like reminders?', $3 from bots where workspace_id=$1 limit 1`,
		wsID, phone, wamid); err != nil {
		t.Fatal(err)
	}
}

// DB: the tap path against real Postgres — vertical-gated, customer-only re-grant.
func TestRecordPetConsentTap(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	ws, pid := verticalFixture(t, s, "919812000001")
	ask := "wamid.ask-" + ws[:8]
	sentTo(t, s, ws, "919812000001", ask)

	// A tap on a Products-mode bot: nothing recorded.
	if ok, err := s.RecordPetConsentTap(ctx, ws, VerticalNone, "919812000001", ask, true); err != nil || ok {
		t.Fatalf("products bot handled=%v err=%v", ok, err)
	}
	// A Pets bot without a granted pet_shop service (none, then canceled): still ignored.
	for _, st := range []products.State{"", products.StateCanceled} {
		if st != "" {
			if err := s.SetEntitlement(ws, products.Entitlement{SKU: products.PetShop, State: st}); err != nil {
				t.Fatal(err)
			}
		}
		if ok, err := s.RecordPetConsentTap(ctx, ws, VerticalPetShop, "919812000001", ask, true); err != nil || ok {
			t.Fatalf("pet mode, entitlement %q: handled=%v err=%v", st, ok, err)
		}
	}
	if _, found, _ := s.GetConsent(ctx, ws, pid, consent.CategoryReminders); found {
		t.Fatal("an ungranted pet shop recorded a consent tap")
	}
	if err := s.SetEntitlement(ws, products.Entitlement{SKU: products.PetShop, State: products.StateTest}); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.RecordPetConsentTap(ctx, ws, VerticalPetShop, "919800009999", ask, true); err != nil || ok {
		t.Fatalf("unknown customer handled=%v err=%v", ok, err)
	}
	if ok, err := s.RecordPetConsentTap(ctx, "00000000-0000-0000-0000-000000000000", VerticalPetShop, "919812000001", ask, true); err != nil || ok {
		t.Fatalf("unknown workspace handled=%v err=%v", ok, err)
	}

	// A forged/replayed tap — no reply context, or replying to a message we never
	// sent this customer — changes nothing.
	for _, reply := range []string{"", "wamid.someone-else"} {
		if ok, err := s.RecordPetConsentTap(ctx, ws, VerticalPetShop, "919812000001", reply, true); err != nil || ok {
			t.Fatalf("tap replying to %q handled=%v err=%v", reply, ok, err)
		}
	}
	if _, found, _ := s.GetConsent(ctx, ws, pid, consent.CategoryReminders); found {
		t.Fatal("a tap without our message recorded consent")
	}
	// The workspace's active mode is still Products: a tap on the Pets bot counts.
	if ok, err := s.RecordPetConsentTap(ctx, ws, VerticalPetShop, "919812000001", ask, true); err != nil || !ok {
		t.Fatalf("grant handled=%v err=%v", ok, err)
	}
	c, found, _ := s.GetConsent(ctx, ws, pid, consent.CategoryReminders)
	if !found || c.Status != consent.StatusGranted || c.Source != consent.SourceCustomerTap {
		t.Fatalf("after grant = %+v", c)
	}
	// "Stop reminders" revokes reminders only: open reminders cancelled, a queued receipt kept.
	rem := enq(t, s, scheduler.Message{WorkspaceID: ws, CustomerProfileID: pid, Kind: "refill_due",
		Category: consent.CategoryReminders, DueAt: time.Now().Add(48 * time.Hour)})
	rec := enq(t, s, scheduler.Message{WorkspaceID: ws, CustomerProfileID: pid, Kind: petshop.ReceiptKind,
		Category: consent.CategoryReceipt, DueAt: time.Now().Add(time.Hour)})
	if ok, err := s.RecordPetConsentTap(ctx, ws, VerticalPetShop, "919812000001", ask, false); err != nil || !ok {
		t.Fatalf("revoke handled=%v err=%v", ok, err)
	}
	if m, _ := s.GetScheduled(ctx, ws, rem.ID); m.Status != scheduler.StatusCancelled {
		t.Fatalf("reminder after stop = %s", m.Status)
	}
	if m, _ := s.GetScheduled(ctx, ws, rec.ID); m.Status != scheduler.StatusPending {
		t.Fatalf("receipt after stop = %s, want pending", m.Status)
	}
	// Staff can't override the customer's own stop.
	if _, _, err := s.SetConsent(ctx, consent.Consent{WorkspaceID: ws, CustomerProfileID: pid,
		Category: consent.CategoryReminders, Status: consent.StatusGranted, Source: consent.SourceCounterVerbal}); !errors.Is(err, consent.ErrLocked) {
		t.Fatalf("staff re-grant err = %v, want ErrLocked", err)
	}
	// A staff revoke over it is a no-op that keeps the customer's source, so a
	// later staff grant is still locked out (revoke-then-grant).
	out, _, err := s.SetConsent(ctx, consent.Consent{WorkspaceID: ws, CustomerProfileID: pid,
		Category: consent.CategoryReminders, Status: consent.StatusRevoked, Source: consent.SourceOwner})
	if err != nil || out.Source != consent.SourceCustomerTap || out.Status != consent.StatusRevoked {
		t.Fatalf("staff revoke over customer revoke = %+v, %v", out, err)
	}
	if _, _, err := s.SetConsent(ctx, consent.Consent{WorkspaceID: ws, CustomerProfileID: pid,
		Category: consent.CategoryReminders, Status: consent.StatusGranted, Source: consent.SourceCounterVerbal}); !errors.Is(err, consent.ErrLocked) {
		t.Fatalf("staff grant after staff revoke err = %v, want ErrLocked", err)
	}
	// The customer's own tap still re-grants.
	if ok, err := s.RecordPetConsentTap(ctx, ws, VerticalPetShop, "919812000001", ask, true); err != nil || !ok {
		t.Fatalf("customer re-grant handled=%v err=%v", ok, err)
	}
	if c, _, _ := s.GetConsent(ctx, ws, pid, consent.CategoryReminders); c.Status != consent.StatusGranted {
		t.Fatalf("after customer re-grant = %+v", c)
	}
}

// A template quick-reply tap is routed only when it carries a pet payload; any
// other one is dropped before the bot is even looked up (unchanged behaviour for
// every existing workspace — such taps were never parsed before).
func TestHandleDropsNonPetTemplateTaps(t *testing.T) {
	var logs strings.Builder
	p := quietProcessor(newFakeConvos())
	p.log = slog.New(slog.NewTextHandler(&logs, nil))
	p.registry = &Registry{byPhoneID: map[string]*Bot{}, byBotID: map[string]*Bot{}}
	tap := func(payload string) whatsapp.ParsedMessage {
		return whatsapp.ParsedMessage{PhoneNumberID: "PNID", From: "919820012345", Body: "Shop now", MessageID: "m-" + payload,
			Interactive: true, InteractiveID: payload, TemplateReply: true}
	}
	p.Handle(context.Background(), tap("Shop now"))
	if strings.Contains(logs.String(), "no bot for phone_number_id") {
		t.Fatal("a non-pet template tap reached bot routing")
	}
	p.Handle(context.Background(), tap(petshop.ButtonRemindStop))
	if !strings.Contains(logs.String(), "no bot for phone_number_id") {
		t.Fatal("a pet template tap was dropped")
	}
}
