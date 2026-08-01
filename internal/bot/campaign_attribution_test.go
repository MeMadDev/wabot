package bot

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/outbound"
)

// attribConvos is fakeConvos plus the CampaignAttributor seam — the offline
// stand-in for the Postgres store on the attribution path. Plain fakeConvos
// deliberately does NOT implement the seam (that's the file-mode case). resolve
// mimics the best-effort contract: it returns only a string — an internal
// failure surfaces as "" and never as an error.
type attribConvos struct {
	*fakeConvos
	resolve  func(ws, phone string) string
	resolved []string // "ws|phone" per resolver hit — proves eligibility gating
}

func (a *attribConvos) ResolveCampaignAttribution(ws, phone string) string {
	a.resolved = append(a.resolved, ws+"|"+phone)
	if a.resolve == nil {
		return ""
	}
	return a.resolve(ws, phone)
}

func newAttribConvos(campaignID string) *attribConvos {
	return &attribConvos{
		fakeConvos: newFakeConvos(),
		resolve:    func(string, string) string { return campaignID },
	}
}

// attribBot is a workspace-scoped bot (attribution requires a workspace).
func attribBot() *Bot {
	b := testBot()
	b.ID = "bot-1"
	b.WorkspaceID = "ws-1"
	return b
}

var attribIn = Inbound{SenderID: "919876543210", Body: "hello", MessageID: "in-1"}

func okSend(_ context.Context, _ outbound.Message) (string, error) { return "out-1", nil }

// An eligible WhatsApp inbound is stamped with the resolved campaign, using the
// STOP handler's exact phone normalization for the lookup key.
func TestCampaignAttribution_StampsInbound(t *testing.T) {
	convos := newAttribConvos("camp-1")
	p := quietProcessor(convos)
	p.llm = panicProvider{t} // "hello" is a template — attribution must not add LLM calls

	p.HandleInbound(context.Background(), attribBot(), attribIn, ChannelWhatsApp, okSend)

	if len(convos.inbound) != 1 || convos.inbound[0].campaignID != "camp-1" {
		t.Fatalf("inbound = %+v, want one row stamped camp-1", convos.inbound)
	}
	if len(convos.resolved) != 1 || convos.resolved[0] != "ws-1|919876543210" {
		t.Errorf("resolved = %v, want one lookup for ws-1|919876543210 (normalized phone)", convos.resolved)
	}
}

// The notify split stamps BOTH enquiry and order events — the general mechanism
// the leads count reads from.
func TestCampaignAttribution_NotifyEventsStamped(t *testing.T) {
	convos := newAttribConvos("camp-2")
	p := quietProcessor(convos)
	p.llm = &scriptedProvider{responses: []string{
		`{"messages":[` +
			`{"type":"notify","kind":"enquiry","intent":"high","note":"Wants 20 blue kurtas urgently"},` +
			`{"type":"notify","kind":"order","note":"Order confirmed for 20 blue kurtas"},` +
			`{"type":"text","body":"Great, noted!"}]}`,
	}}

	in := Inbound{SenderID: "919876543210", Body: "I want 20 blue kurtas", MessageID: "in-n1"}
	p.HandleInbound(context.Background(), attribBot(), in, ChannelWhatsApp, okSend)

	if len(convos.flags) != 2 {
		t.Fatalf("flags = %+v, want the enquiry AND the order event", convos.flags)
	}
	for _, f := range convos.flags {
		if f.campaignID != "camp-2" {
			t.Errorf("flag %q campaignID = %q, want camp-2", f.kind, f.campaignID)
		}
	}
	if convos.flags[0].kind != "enquiry" || convos.flags[0].intent != "high" {
		t.Errorf("first flag = %+v, want enquiry with intent high (the lead signal)", convos.flags[0])
	}
}

// An interactive tap counts as a reply — even when its button TITLE is a STOP
// keyword ("Cancel"): the STOP exclusion applies only to whole free-text messages.
func TestCampaignAttribution_InteractiveTapAttributed(t *testing.T) {
	convos := newAttribConvos("camp-3")
	p := quietProcessor(convos)
	p.llm = &scriptedProvider{responses: []string{`{"messages":[{"type":"text","body":"Cancelled."}]}`}}

	in := Inbound{SenderID: "919876543210", Body: "Cancel", MessageID: "in-t1", Interactive: true}
	p.HandleInbound(context.Background(), attribBot(), in, ChannelWhatsApp, okSend)

	if len(convos.inbound) != 1 || convos.inbound[0].campaignID != "camp-3" {
		t.Fatalf("inbound = %+v, want the tap stamped camp-3", convos.inbound)
	}
}

// A whole-message STOP is never engagement: no lookup, no stamp — even when the
// opt-out write fails and the message falls through to a normal reply.
func TestCampaignAttribution_StopExcluded(t *testing.T) {
	t.Run("clean STOP", func(t *testing.T) {
		convos := newAttribConvos("camp-4")
		optOut := newFakeOptOut()
		p := quietProcessor(convos)
		p.optOut = optOut
		p.llm = panicProvider{t}

		p.HandleInbound(context.Background(), attribBot(), Inbound{
			SenderID: "919876543210", Body: "STOP", MessageID: "in-s1",
		}, ChannelWhatsApp, okSend)

		if len(convos.resolved) != 0 {
			t.Errorf("resolver called %d times on STOP, want 0 (zero queries)", len(convos.resolved))
		}
		if len(convos.inbound) != 1 || convos.inbound[0].campaignID != "" {
			t.Fatalf("inbound = %+v, want recorded WITHOUT a campaign stamp", convos.inbound)
		}
	})

	t.Run("opt-out write fails and falls through — still not attributed", func(t *testing.T) {
		convos := newAttribConvos("camp-4")
		optOut := newFakeOptOut()
		optOut.writeErr = fmt.Errorf("db down")
		p := quietProcessor(convos)
		p.optOut = optOut
		p.llm = &scriptedProvider{responses: []string{`{"messages":[{"type":"text","body":"How can I help?"}]}`}}

		p.HandleInbound(context.Background(), attribBot(), Inbound{
			SenderID: "919876543210", Body: "stop", MessageID: "in-s2",
		}, ChannelWhatsApp, okSend)

		if len(convos.resolved) != 0 {
			t.Errorf("resolver called on a STOP whose opt-out failed, want 0 (a bare STOP is never engagement)")
		}
		if len(convos.inbound) != 1 || convos.inbound[0].campaignID != "" {
			t.Fatalf("inbound = %+v, want recorded without a stamp", convos.inbound)
		}
	})
}

// Non-WhatsApp channels, workspace-less bots, and unparseable senders never pay
// a lookup and never stamp.
func TestCampaignAttribution_IneligibleZeroLookups(t *testing.T) {
	noWorkspace := testBot()
	noWorkspace.ID = "bot-1"

	cases := []struct {
		name    string
		bot     *Bot
		in      Inbound
		channel string
	}{
		{"web channel", attribBot(), Inbound{SenderID: "919876543210", Body: "hello", MessageID: "w1"}, "web"},
		{"instagram channel", attribBot(), Inbound{SenderID: "17890000001", Body: "hello", MessageID: "w2"}, ChannelInstagram},
		{"workspace-less bot", noWorkspace, Inbound{SenderID: "919876543210", Body: "hello", MessageID: "w3"}, ChannelWhatsApp},
		{"unparseable sender", attribBot(), Inbound{SenderID: "web:sess", Body: "hello", MessageID: "w4"}, ChannelWhatsApp},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			convos := newAttribConvos("camp-5")
			p := quietProcessor(convos)
			p.llm = panicProvider{t} // "hello" matches the template
			p.HandleInbound(context.Background(), c.bot, c.in, c.channel, okSend)
			if len(convos.resolved) != 0 {
				t.Errorf("resolver called %d times, want 0", len(convos.resolved))
			}
			if len(convos.inbound) != 1 || convos.inbound[0].campaignID != "" {
				t.Errorf("inbound = %+v, want recorded without a stamp", convos.inbound)
			}
		})
	}
}

// File mode: a ConvoLog without the CampaignAttributor seam is a clean no-op —
// no panic, no stamp, the reply flows normally.
func TestCampaignAttribution_FileModeNoop(t *testing.T) {
	convos := newFakeConvos() // no ResolveCampaignAttribution method
	p := quietProcessor(convos)
	p.llm = panicProvider{t}

	var sent []outbound.Message
	send := func(_ context.Context, m outbound.Message) (string, error) {
		sent = append(sent, m)
		return "out-1", nil
	}
	p.HandleInbound(context.Background(), attribBot(), attribIn, ChannelWhatsApp, send)

	if len(sent) != 1 {
		t.Fatalf("sent = %+v, want the normal template reply", sent)
	}
	if len(convos.inbound) != 1 || convos.inbound[0].campaignID != "" {
		t.Errorf("inbound = %+v, want recorded without a stamp", convos.inbound)
	}
}

// A Meta retry pays one extra resolver lookup but can never double-stamp: the
// dedup rejects the second insert outright.
func TestCampaignAttribution_RetryNoDoubleStamp(t *testing.T) {
	convos := newAttribConvos("camp-6")
	p := quietProcessor(convos)
	sends := 0
	send := func(context.Context, outbound.Message) (string, error) { sends++; return "x", nil }

	p.HandleInbound(context.Background(), attribBot(), attribIn, ChannelWhatsApp, send)
	p.HandleInbound(context.Background(), attribBot(), attribIn, ChannelWhatsApp, send) // retry

	if len(convos.inbound) != 1 || convos.inbound[0].campaignID != "camp-6" {
		t.Fatalf("inbound = %+v, want exactly one stamped row (retry deduped)", convos.inbound)
	}
	if sends != 1 {
		t.Errorf("send called %d times, want 1", sends)
	}
}

// A message consumed by the pause gate still counts as a reply: the inbound AND
// the staff flag carry the stamp (intent "" → Replied, not a Lead).
func TestCampaignAttribution_PausedThreadStamped(t *testing.T) {
	convos := newAttribConvos("camp-7")
	p := quietProcessor(convos)
	p.llm = panicProvider{t}
	convos.paused[pauseKey("bot-1", "919876543210")] = true
	convos.pausedAt[pauseKey("bot-1", "919876543210")] = time.Now()

	p.HandleInbound(context.Background(), attribBot(), Inbound{
		SenderID: "919876543210", Body: "is it ready?", MessageID: "in-p1",
	}, ChannelWhatsApp, okSend)

	if len(convos.inbound) != 1 || convos.inbound[0].campaignID != "camp-7" {
		t.Fatalf("inbound = %+v, want stamped camp-7", convos.inbound)
	}
	if len(convos.flags) != 1 || convos.flags[0].campaignID != "camp-7" || convos.flags[0].intent != "" {
		t.Fatalf("flags = %+v, want one stamped flag with empty intent (Replied, not Lead)", convos.flags)
	}
}

// A media message (consumed by the media gate) is likewise stamped end to end.
func TestCampaignAttribution_MediaStamped(t *testing.T) {
	convos := newAttribConvos("camp-8")
	p := quietProcessor(convos)
	p.llm = panicProvider{t}

	p.HandleInbound(context.Background(), attribBot(), Inbound{
		SenderID: "919876543210", Body: "[photo]", MessageID: "in-m1", MediaKind: "photo",
	}, ChannelWhatsApp, okSend)

	if len(convos.inbound) != 1 || convos.inbound[0].campaignID != "camp-8" {
		t.Fatalf("inbound = %+v, want stamped camp-8", convos.inbound)
	}
	if len(convos.flags) != 1 || convos.flags[0].campaignID != "camp-8" {
		t.Fatalf("flags = %+v, want the media flag stamped", convos.flags)
	}
}

// Best-effort contract: a degraded resolver (internal error → "") must never
// block the reply — the customer still gets the answer, just unattributed.
func TestCampaignAttribution_DegradedResolver_ReplyProceeds(t *testing.T) {
	convos := &attribConvos{
		fakeConvos: newFakeConvos(),
		resolve:    func(string, string) string { return "" }, // resolver swallowed an error
	}
	p := quietProcessor(convos)
	p.llm = panicProvider{t}

	var sent []outbound.Message
	send := func(_ context.Context, m outbound.Message) (string, error) {
		sent = append(sent, m)
		return "out-1", nil
	}
	p.HandleInbound(context.Background(), attribBot(), attribIn, ChannelWhatsApp, send)

	if len(sent) != 1 || sent[0].Body != "hi!" {
		t.Fatalf("sent = %+v, want the normal template reply despite the degraded resolver", sent)
	}
	if len(convos.inbound) != 1 || convos.inbound[0].campaignID != "" {
		t.Errorf("inbound = %+v, want recorded unattributed", convos.inbound)
	}
}

// PublicReply (web widget) is never attributed.
func TestCampaignAttribution_PublicReplyNever(t *testing.T) {
	convos := newAttribConvos("camp-9")
	p := quietProcessor(convos)
	p.llm = &scriptedProvider{responses: []string{`{"messages":[{"type":"text","body":"Hi!"}]}`}}

	p.PublicReply(context.Background(), attribBot(), "sess-1", "hello there")

	if len(convos.resolved) != 0 {
		t.Errorf("resolver called %d times from the public path, want 0", len(convos.resolved))
	}
	if len(convos.inbound) != 1 || convos.inbound[0].campaignID != "" {
		t.Errorf("inbound = %+v, want recorded without a stamp", convos.inbound)
	}
}

// ── Live Postgres attribution (skipped without DATABASE_URL) ─────────────────

// TestPostgresCampaignAttributionLive proves the SQL-level founder decisions
// against a real Postgres: the 72h window (in/out), last-touch (newest send
// wins), the reached-status filter, distinct-contact counting, and the leads
// intent filter. Self-contained: throwaway workspace/bot/campaigns, cleaned up
// via the workspace cascade.
//
//	DATABASE_URL=... go test -run TestPostgresCampaignAttributionLive ./internal/bot/ -v
func TestPostgresCampaignAttributionLive(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL to run the live Postgres attribution test")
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

	var wsID string
	if err := s.pool.QueryRow(ctx,
		`insert into workspaces (owner_id, name) values (gen_random_uuid(), 'itest-attrib') returning id`).Scan(&wsID); err != nil {
		t.Fatal(err)
	}
	defer s.pool.Exec(ctx, `delete from workspaces where id=$1`, wsID)
	botID := fmt.Sprintf("itest-attrib-%d", time.Now().UnixNano())
	if _, err := s.pool.Exec(ctx,
		`insert into bots (id, name, workspace_id) values ($1, 'itest', $2)`, botID, wsID); err != nil {
		t.Fatal(err)
	}

	mkCampaign := func(name string) string {
		var id string
		if err := s.pool.QueryRow(ctx,
			`insert into marketing_campaigns (workspace_id, name) values ($1, $2) returning id::text`,
			wsID, name).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	mkSend := func(campaignID, phone, status string, ago time.Duration) {
		if _, err := s.pool.Exec(ctx,
			`insert into marketing_campaign_sends (campaign_id, workspace_id, phone, status, created_at)
			 values ($1,$2,$3,$4, now()-$5::interval)`,
			campaignID, wsID, phone, status, fmt.Sprintf("%d seconds", int(ago.Seconds()))); err != nil {
			t.Fatal(err)
		}
	}

	campOld := mkCampaign("older")
	campNew := mkCampaign("newer")
	const phone = "919000000042"

	// Outside the 72h window → no attribution.
	mkSend(campOld, phone, "delivered", 73*time.Hour)
	if got := s.ResolveCampaignAttribution(wsID, phone); got != "" {
		t.Errorf("73h-old send attributed %q, want none (outside the window)", got)
	}
	// Inside the window → attributed.
	mkSend(campOld, phone, "delivered", 71*time.Hour)
	if got := s.ResolveCampaignAttribution(wsID, phone); got != campOld {
		t.Errorf("71h-old send: got %q, want %q", got, campOld)
	}
	// Last-touch: a newer send from another campaign wins.
	mkSend(campNew, phone, "sent", time.Hour)
	if got := s.ResolveCampaignAttribution(wsID, phone); got != campNew {
		t.Errorf("last-touch: got %q, want the newer campaign %q", got, campNew)
	}
	// A queued/failed send never attributes — the newest REACHED send still wins.
	mkSend(campOld, phone, "failed", time.Minute)
	mkSend(campOld, phone, "queued", time.Minute)
	if got := s.ResolveCampaignAttribution(wsID, phone); got != campNew {
		t.Errorf("status filter: got %q, want %q (failed/queued must not attribute)", got, campNew)
	}
	// Unknown phone / empty phone → "".
	if got := s.ResolveCampaignAttribution(wsID, "919111111111"); got != "" {
		t.Errorf("unknown phone attributed %q, want none", got)
	}
	if got := s.ResolveCampaignAttribution(wsID, ""); got != "" {
		t.Errorf("empty phone attributed %q, want none (no query)", got)
	}

	// Counts: one contact with 3 stamped messages = replied 1; leads honour the
	// intent filter ('' and 'none' excluded, low/medium/high included, distinct).
	wamid := func() string { return fmt.Sprintf("itest-attrib-%d", time.Now().UnixNano()) }
	s.RecordInbound(botID, phone, "hi", wamid(), "whatsapp", campNew)
	s.RecordInbound(botID, phone, "price?", wamid(), "whatsapp", campNew)
	s.RecordInbound(botID, phone, "ok", wamid(), "whatsapp", campNew)
	s.RecordInbound(botID, "919222222222", "hello", wamid(), "whatsapp", campNew)
	s.RecordInbound(botID, "919333333333", "unattributed", wamid(), "whatsapp", "")

	s.Flag(botID, phone, "enquiry", "wants kurtas", "high", campNew)
	s.Flag(botID, phone, "enquiry", "asked again", "medium", campNew) // same contact — merges into the open enquiry, still one distinct lead
	s.Flag(botID, "919222222222", "enquiry", "just browsing", "none", campNew)
	s.Flag(botID, "919222222222", "enquiry", "paused-thread note", "", campNew)
	s.Flag(botID, "919333333333", "order", "an order, not an enquiry", "high", campNew)

	replied, leads, err := s.CampaignAttributionCounts(campNew)
	if err != nil {
		t.Fatal(err)
	}
	if replied != 2 {
		t.Errorf("replied = %d, want 2 (distinct contacts; 3 messages from one contact count once)", replied)
	}
	if leads != 1 {
		t.Errorf("leads = %d, want 1 (only the low/medium/high enquiry contact)", leads)
	}
}
