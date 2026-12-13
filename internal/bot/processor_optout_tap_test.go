package bot

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/langdetect"
	"github.com/memaddev/wabot/internal/outbound"
	"github.com/memaddev/wabot/internal/petshop"
)

// A template quick-reply tap that reads as an opt-out ("Stop promotions",
// Meta's marketing opt-out button) opts the customer out of the receiving
// number's mode exactly like a typed STOP: one mode row, the mode's
// confirmation, never the AI (panicProvider).
func TestTemplateStopTapOptsOut(t *testing.T) {
	taps := []Inbound{
		{Body: "Stop promotions", InteractiveID: "Stop promotions"},
		{Body: "Not interested", InteractiveID: "STOP"},
		{Body: "STOP", InteractiveID: "btn_1"},
		{Body: "Unsubscribe", InteractiveID: "UNSUB_1"},
		{Body: "Opt out", InteractiveID: "x"},
		{Body: "band karo", InteractiveID: "x"},
		{Body: "No thanks", InteractiveID: "STOP_PROMOTIONS"},
	}
	for _, vertical := range []string{VerticalNone, VerticalPetShop} {
		for i, tap := range taps {
			p, optOut, sent, send := keywordProcessor(t)
			tap.SenderID, tap.MessageID = "919876543210", "tap"
			tap.Interactive, tap.TemplateReply = true, true
			p.HandleInbound(context.Background(), modeBot(vertical), tap, ChannelWhatsApp, send)
			if len(optOut.optOuts) != 1 || optOut.optOuts[0] != (optOutRow{"ws-1", "919876543210", vertical}) {
				t.Errorf("%q/%q mode %q: rows = %+v, want one row for the mode", tap.Body, tap.InteractiveID, vertical, optOut.optOuts)
			}
			if len(*sent) != 1 || (*sent)[0].Body != optOutConfirmIn(vertical, langdetect.Detect(tap.Body)) {
				t.Errorf("tap %d mode %q: sends = %+v, want the mode's STOP confirmation", i, vertical, *sent)
			}
		}
	}
}

// Taps that are not opt-outs fall through: a booking template's "Cancel", a
// normal button, a pet consent button (its own gate), and an ordinary
// interactive "Stop" (a list row title, not a template button).
func TestTemplateTapNotStop(t *testing.T) {
	for _, in := range []Inbound{
		{Body: "Cancel", InteractiveID: "CANCEL", TemplateReply: true},
		{Body: "Cancel", InteractiveID: "cancel_booking", TemplateReply: true},
		{Body: "Shop now", InteractiveID: "SHOP", TemplateReply: true},
		{Body: "Stop reminders", InteractiveID: petshop.ButtonRemindStop, TemplateReply: true},
		{Body: "Stop", InteractiveID: petshop.ButtonRemindStop, TemplateReply: true},
		{Body: "Stop", InteractiveID: "row_stop"},
	} {
		in.Interactive, in.SenderID, in.MessageID = true, "919876543210", "t"
		if isStopRequest(in) {
			t.Errorf("%+v read as STOP", in)
		}
		p, optOut, sent, send := keywordProcessor(t)
		if p.handleStopKeyword(context.Background(), modeBot(VerticalPetShop), in, ChannelWhatsApp, send) || len(optOut.optOuts) != 0 || len(*sent) != 0 {
			t.Errorf("%+v handled as STOP", in)
		}
	}
}

// An interactive tap titled with a STOP phrase of two words or more opts out
// ("Stop offers" on a campaign's interactive message); one-word titles and a
// decline on a list do not.
func TestInteractiveStopTitle(t *testing.T) {
	for body, want := range map[string]bool{
		"Stop offers": true, "Stop promotions": true, "Unsubscribe me": true, "Stop sending": true,
		"Stop": false, "Cancel": false, "Nahi chahiye": false, "Not interested": false,
	} {
		in := Inbound{Body: body, InteractiveID: "b1", Interactive: true, SenderID: "919876543210", MessageID: "t"}
		if got := isStopRequest(in); got != want {
			t.Errorf("interactive %q: stop = %v, want %v", body, got, want)
		}
	}
}

// fakeTouchOptOut is fakeOptOut with the campaign seam: last says whether the
// last outbound message to the contact was a campaign.
type fakeTouchOptOut struct {
	*fakeOptOut
	last bool
	err  error
}

func (f *fakeTouchOptOut) LastOutboundWasCampaign(context.Context, string, string, string) (bool, error) {
	return f.last, f.err
}

var _ campaignTouch = (*fakeTouchOptOut)(nil)

// A bare "nahi chahiye" opts out only as the answer to a campaign; after a
// bot reply (or with no seam, or on a lookup error) it is a normal message.
func TestDeclineOptsOutOnlyAfterCampaign(t *testing.T) {
	for _, c := range []struct {
		body       string
		last       bool
		err        error
		wantOptOut bool
	}{
		{"nahi chahiye", true, nil, true},
		{"नहीं चाहिए", true, nil, true},
		{"nahi chahiye", false, nil, false},
		{"nahi chahiye", true, errors.New("db down"), false},
		{"Cancel", true, nil, false},
	} {
		p, optOut, sent, _ := keywordProcessor(t)
		store := &fakeTouchOptOut{fakeOptOut: optOut, last: c.last, err: c.err}
		p.optOut = store
		send := func(_ context.Context, m outbound.Message) (string, error) {
			*sent = append(*sent, m)
			return "out", nil
		}
		in := Inbound{Body: c.body, SenderID: "919876543210", MessageID: "d"}
		got := p.handleStopKeyword(context.Background(), modeBot(VerticalNone), in, ChannelWhatsApp, send)
		if got != c.wantOptOut || (len(optOut.optOuts) == 1) != c.wantOptOut {
			t.Errorf("%q after campaign=%v err=%v: handled=%v rows=%d, want opt-out %v", c.body, c.last, c.err, got, len(optOut.optOuts), c.wantOptOut)
		}
		if c.wantOptOut && (len(*sent) != 1 || !strings.Contains((*sent)[0].Body, "START")) {
			t.Errorf("%q: confirmation %+v does not say how to restart", c.body, *sent)
		}
	}
}

// The STOP confirmation follows the customer's language and says how to
// restart.
func TestStopConfirmLanguage(t *testing.T) {
	for body, want := range map[string]string{
		"STOP": optOutConfirmProducts[langdetect.English], "stop karo": optOutConfirmProducts[langdetect.Hinglish], "बंद करो": optOutConfirmProducts[langdetect.Hindi],
	} {
		p, _, sent, send := keywordProcessor(t)
		p.HandleInbound(context.Background(), modeBot(VerticalNone), Inbound{SenderID: "919876543210", Body: body, MessageID: "s"}, ChannelWhatsApp, send)
		if len(*sent) != 1 || (*sent)[0].Body != want {
			t.Errorf("%q: sent %+v, want %q", body, *sent, want)
		}
	}
	for _, c := range []struct {
		vertical string
		lang     langdetect.Lang
		want     string
	}{
		{VerticalNone, langdetect.English, optOutConfirmProducts[langdetect.English]}, {VerticalPetShop, langdetect.English, optOutConfirmPets[langdetect.English]},
		{VerticalNone, langdetect.Hinglish, optOutConfirmProducts[langdetect.Hinglish]}, {VerticalPetShop, langdetect.Hinglish, optOutConfirmPets[langdetect.Hinglish]},
		{VerticalNone, langdetect.Hindi, optOutConfirmProducts[langdetect.Hindi]}, {VerticalPetShop, langdetect.Hindi, optOutConfirmPets[langdetect.Hindi]},
	} {
		if got := optOutConfirmIn(c.vertical, c.lang); got != c.want {
			t.Errorf("optOutConfirmIn(%q, %v) = %q, want %q", c.vertical, c.lang, got, c.want)
		}
	}
	for _, s := range []string{optOutConfirmProducts[langdetect.English], optOutConfirmPets[langdetect.English], optOutConfirmProducts[langdetect.Hinglish], optOutConfirmPets[langdetect.Hinglish], optOutConfirmProducts[langdetect.Hindi], optOutConfirmPets[langdetect.Hindi]} {
		if !strings.Contains(s, "START") {
			t.Errorf("confirmation %q does not say how to restart", s)
		}
	}
}

// LastOutboundWasCampaign on a real Postgres: a campaign send newer than the
// bot's last message counts; a bot reply after it, an old send (past 72h), a
// failed send or another workspace's send does not.
//
//	DATABASE_URL=... go test -run TestLastOutboundWasCampaignDB ./internal/bot/ -v
func TestLastOutboundWasCampaignDB(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL to run")
	}
	ctx := context.Background()
	s, err := NewPostgresStore(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	mkWS := func(name string) (ws, bot, campaign string) {
		if err := s.pool.QueryRow(ctx, `insert into workspaces (owner_id, name) values (gen_random_uuid(), $1) returning id`, name).Scan(&ws); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.pool.Exec(ctx, `delete from workspaces where id=$1`, ws) })
		bot = fmt.Sprintf("itest-decline-%d", time.Now().UnixNano())
		if _, err := s.pool.Exec(ctx, `insert into bots (id, name, workspace_id) values ($1, 'itest', $2)`, bot, ws); err != nil {
			t.Fatal(err)
		}
		if err := s.pool.QueryRow(ctx, `insert into marketing_campaigns (workspace_id, name) values ($1, 'c') returning id::text`, ws).Scan(&campaign); err != nil {
			t.Fatal(err)
		}
		return ws, bot, campaign
	}
	ws, bot, camp := mkWS("itest-decline")
	ws2, bot2, camp2 := mkWS("itest-decline-other")
	var petCamp string // a campaign of the other mode in the same workspace
	if err := s.pool.QueryRow(ctx, `insert into marketing_campaigns (workspace_id, name, vertical) values ($1, 'pets', 'pet_shop') returning id::text`, ws).Scan(&petCamp); err != nil {
		t.Fatal(err)
	}
	send := func(ws, camp, phone, status, ago string) {
		if _, err := s.pool.Exec(ctx, `insert into marketing_campaign_sends (campaign_id, workspace_id, phone, status, created_at)
			values ($1,$2,$3,$4, now() - $5::interval)`, camp, ws, phone, status, ago); err != nil {
			t.Fatal(err)
		}
	}
	reply := func(phone, ago string) {
		if _, err := s.pool.Exec(ctx, `insert into messages (bot_id, wa_id, direction, body, created_at) values ($1,$2,'out','hi', now() - $3::interval)`, bot, phone, ago); err != nil {
			t.Fatal(err)
		}
	}
	const fresh, replied, old, failed, other, mode = "919800000001", "919800000002", "919800000003", "919800000004", "919800000005", "919800000006"
	reply(fresh, "2 hours")
	send(ws, camp, fresh, "delivered", "1 hour")
	send(ws, camp, replied, "read", "2 hours")
	reply(replied, "1 hour")
	send(ws, camp, old, "read", "80 hours")
	send(ws, camp, failed, "failed", "1 hour")
	send(ws2, camp2, other, "read", "1 hour")
	send(ws, petCamp, mode, "read", "1 hour")
	for phone, want := range map[string]bool{fresh: true, replied: false, old: false, failed: false, other: false, mode: false} {
		got, err := s.LastOutboundWasCampaign(ctx, ws, bot, phone)
		if err != nil || got != want {
			t.Errorf("%s: got %v (err %v), want %v", phone, got, err, want)
		}
	}
	// the same phone, asked by workspace 2's bot: workspace 1's campaign is not its own
	if got, err := s.LastOutboundWasCampaign(ctx, ws2, bot2, fresh); err != nil || got {
		t.Errorf("workspace 2 saw workspace 1's campaign to the same phone: %v (err %v)", got, err)
	}
	if got, err := s.LastOutboundWasCampaign(ctx, ws2, bot2, other); err != nil || !got {
		t.Errorf("workspace 2's own campaign not seen: %v (err %v)", got, err)
	}
}

// A STOP on a workspace that is not live is still recorded; the ack the plan
// gate refuses is expected, so it is a warning, never an error in the logs.
func TestStopAckRefusedByGateIsAWarning(t *testing.T) {
	for _, gate := range []error{ErrWhatsAppNotLive, ErrMessageLimitReached} {
		p, optOut, _, _ := keywordProcessor(t)
		var logs strings.Builder
		p.log = slog.New(slog.NewTextHandler(&logs, nil))
		send := func(context.Context, outbound.Message) (string, error) { return "", gate }
		p.HandleInbound(context.Background(), modeBot(VerticalNone), Inbound{SenderID: "919876543210", Body: "STOP", MessageID: "g"}, ChannelWhatsApp, send)
		if len(optOut.optOuts) != 1 {
			t.Errorf("%v: opt-out not recorded: %+v", gate, optOut.optOuts)
		}
		if strings.Contains(logs.String(), "level=ERROR") || !strings.Contains(logs.String(), "level=WARN") {
			t.Errorf("%v: logs %s", gate, logs.String())
		}
	}
	p, _, _, _ := keywordProcessor(t)
	var logs strings.Builder
	p.log = slog.New(slog.NewTextHandler(&logs, nil))
	send := func(context.Context, outbound.Message) (string, error) { return "", errors.New("graph 500") }
	p.HandleInbound(context.Background(), modeBot(VerticalNone), Inbound{SenderID: "919876543210", Body: "STOP", MessageID: "h"}, ChannelWhatsApp, send)
	if !strings.Contains(logs.String(), "level=ERROR") {
		t.Errorf("a real send failure is not an error: %s", logs.String())
	}
}
