package bot

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// Mode separation (S2a), DB-gated. The reply path and every per-bot write follow
// the BOT's mode, never the workspace's active one.

// modeWorkspace is a workspace switched to Pets that still owns its Products-mode
// hotel bot (the founder's test account), plus a Pets bot, each with a catalogue.
func modeWorkspace(t *testing.T, s *PostgresStore) (wsID string, hotel, pet BotConfig) {
	t.Helper()
	wsID, hotelID := knowledgeWorkspace(t, s, "hotel")
	var err error
	if hotel, err = s.GetInWorkspace(hotelID, wsID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveProductInWorkspace(wsID, VerticalNone, Product{Name: "Deluxe Room", Price: "₹3,499", Active: true}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetWorkspaceVertical(context.Background(), wsID, VerticalPetShop); err != nil {
		t.Fatal(err)
	}
	if _, err = s.SaveInWorkspace(BotConfig{ID: "itest-mode-pet-" + wsID[:8], Name: "Happy Paws", SystemPrompt: "x", Vertical: VerticalPetShop}, wsID); err != nil {
		t.Fatal(err)
	}
	if pet, err = s.GetInWorkspace("itest-mode-pet-"+wsID[:8], wsID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveProductInWorkspace(wsID, VerticalPetShop, Product{Name: "Dog Food 10 kg", Price: "₹3,200", Active: true}); err != nil {
		t.Fatal(err)
	}
	return wsID, hotel, pet
}

// Check 3: the hotel bot in a Pets workspace quotes hotel products with the
// generic rules; the Pets bot quotes pet products with the pet safety block.
func TestModeReplyFollowsBotMode(t *testing.T) {
	s := knowledgeTestStore(t)
	_, hotel, pet := modeWorkspace(t, s)

	reg, err := LoadRegistry(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		cfg              BotConfig
		want, notWant    string
		petBlock         bool
		registryVertical string
	}{
		{hotel, "Deluxe Room", "Dog Food", false, VerticalNone},
		{pet, "Dog Food", "Deluxe Room", true, VerticalPetShop},
	} {
		b := reg.ByID(c.cfg.ID)
		if b == nil || b.Vertical != c.registryVertical {
			t.Fatalf("registry bot %s = %+v, want vertical %q", c.cfg.ID, b, c.registryVertical)
		}
		capture := &promptCapture{response: `{"messages":[{"type":"text","body":"ok"}]}`}
		p := &Processor{llm: capture, log: quietLogger(), products: s}
		replyForTest(p, context.Background(), b, "what do you have?", false, nil)
		if len(capture.systems) != 1 {
			t.Fatalf("%s: llm calls = %d", c.cfg.ID, len(capture.systems))
		}
		sys := capture.systems[0]
		if !strings.Contains(sys, c.want) || strings.Contains(sys, c.notWant) {
			t.Errorf("%s: catalogue in prompt wrong (want %q, not %q)", c.cfg.ID, c.want, c.notWant)
		}
		if got := strings.Contains(sys, "PET HEALTH"); got != c.petBlock {
			t.Errorf("%s: pet block present = %v, want %v", c.cfg.ID, got, c.petBlock)
		}
	}
}

// A bot's mode is stamped once: an update naming another vertical is refused
// (ErrBotIDTaken, nothing written), and the workspace switching mode never
// moves it either.
func TestModeBotVerticalImmutable(t *testing.T) {
	s := knowledgeTestStore(t)
	wsID, hotel, pet := modeWorkspace(t, s)
	moved := hotel
	moved.Vertical = VerticalPetShop
	moved.Name = "Moved"
	if _, err := s.SaveInWorkspace(moved, wsID); !errors.Is(err, ErrBotIDTaken) {
		t.Fatalf("update naming another mode: err = %v, want ErrBotIDTaken", err)
	}
	hotel.Name = "Lake View Hotel"
	if _, err := s.SaveInWorkspace(hotel, wsID); err != nil {
		t.Fatal(err)
	}
	if err := s.SetWorkspaceVertical(context.Background(), wsID, VerticalNone); err != nil {
		t.Fatal(err)
	}
	gen, _ := s.ListByWorkspace(wsID, VerticalNone)
	pets, _ := s.ListByWorkspace(wsID, VerticalPetShop)
	if len(gen) != 1 || gen[0].ID != hotel.ID || gen[0].Name != "Lake View Hotel" || len(pets) != 1 || pets[0].ID != pet.ID {
		t.Fatalf("Products bots = %+v, Pets bots = %+v", gen, pets)
	}
}

// Check 4 (store half): each mode's number is resolved only from that mode's bot.
func TestModeMarketingCredsPerMode(t *testing.T) {
	s := knowledgeTestStore(t)
	wsID, hotel, pet := modeWorkspace(t, s)
	hotel.PhoneNumberID = "pn-hotel-" + wsID[:8]
	if _, err := s.SaveInWorkspace(hotel, wsID); err != nil {
		t.Fatal(err)
	}
	if _, _, _, ok := s.MarketingCreds(wsID, VerticalPetShop); ok {
		t.Fatal("Pets mode must not borrow the Products number")
	}
	if pnid, _, _, ok := s.MarketingCreds(wsID, VerticalNone); !ok || pnid != hotel.PhoneNumberID {
		t.Fatalf("Products creds = %q %v", pnid, ok)
	}
	pet.PhoneNumberID = "pn-pet-" + wsID[:8]
	if _, err := s.SaveInWorkspace(pet, wsID); err != nil {
		t.Fatal(err)
	}
	if err := s.SetMarketingWABA(wsID, VerticalPetShop, "waba-pet"); err != nil {
		t.Fatal(err)
	}
	pnid, _, waba, ok := s.MarketingCreds(wsID, VerticalPetShop)
	if !ok || pnid != pet.PhoneNumberID || waba != "waba-pet" {
		t.Fatalf("Pets creds = %q %q %v", pnid, waba, ok)
	}
	if _, _, waba, _ := s.MarketingCreds(wsID, VerticalNone); waba != "" {
		t.Fatalf("the Pets WABA leaked onto the Products bot: %q", waba)
	}
}

// An inbound message tags the customer with the bot's mode, not the active one.
func TestModeInboundTagsProfileWithBotMode(t *testing.T) {
	s := knowledgeTestStore(t)
	wsID, hotel, pet := modeWorkspace(t, s)
	p := &Processor{log: quietLogger(), profiles: s}
	p.resolveCustomerName(hotel.toBot(), Inbound{SenderID: "919811100001", SenderName: "Asha"}, ChannelWhatsApp)
	p.resolveCustomerName(pet.toBot(), Inbound{SenderID: "919811100002", SenderName: "Ravi"}, ChannelWhatsApp)
	got := map[string]string{}
	rows, err := s.pool.Query(context.Background(), `
		select cp.phone_normalized, string_agg(v.vertical, ',' order by v.vertical)
		  from customer_profile_verticals v join customer_profiles cp on cp.id = v.customer_profile_id
		 where v.workspace_id = $1 group by 1`, wsID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var phone, modes string
		if err := rows.Scan(&phone, &modes); err != nil {
			t.Fatal(err)
		}
		got[phone] = modes
	}
	if got["919811100001"] != VerticalNone || got["919811100002"] != VerticalPetShop || len(got) != 2 {
		t.Fatalf("memberships = %q", got)
	}
}

// Check 6: one workspace allowance. Replies from both modes' numbers resolve to
// the same workspace and count in the same monthly usage; neither mode's number is
// gated by the active mode.
func TestModeQuotaSharedAcrossModes(t *testing.T) {
	s := knowledgeTestStore(t)
	wsID, hotel, pet := modeWorkspace(t, s)
	hotel.PhoneNumberID, pet.PhoneNumberID = "pn-hq-"+wsID[:8], "pn-pq-"+wsID[:8]
	for _, b := range []BotConfig{hotel, pet} {
		if _, err := s.SaveInWorkspace(b, wsID); err != nil {
			t.Fatal(err)
		}
	}
	reg, err := LoadRegistry(s)
	if err != nil {
		t.Fatal(err)
	}
	p := &Processor{registry: reg, log: quietLogger()}
	p.SetSendQuota(s)
	before, err := s.WhatsAppAllowance(wsID)
	if err != nil {
		t.Fatal(err)
	}
	for _, pnid := range []string{hotel.PhoneNumberID, pet.PhoneNumberID} {
		b := reg.Lookup(pnid)
		if b == nil || p.workspaceOf(b.ID) != wsID {
			t.Fatalf("number %s does not route to the workspace", pnid)
		}
		if p.CheckWhatsAppSend(wsID, 1) != p.CheckWhatsAppSend(p.workspaceOf(b.ID), 1) {
			t.Fatal("the send gate differs by mode")
		}
		p.RecordWhatsAppSends(p.workspaceOf(b.ID), 1)
	}
	after, _ := s.WhatsAppAllowance(wsID)
	if after.Used-before.Used != 2 {
		t.Fatalf("usage moved by %d, want 2 (one per number, one allowance)", after.Used-before.Used)
	}
}
