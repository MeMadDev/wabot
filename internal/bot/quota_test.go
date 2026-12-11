package bot

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/outbound"
)

func TestAllowanceCheck(t *testing.T) {
	live := Allowance{Live: true, Used: 9999, Included: IncludedMonthlyMessages}
	cases := []struct {
		name string
		a    Allowance
		n    int
		want error
	}{
		{"not live is refused", Allowance{Live: false, Included: IncludedMonthlyMessages}, 1, ErrWhatsAppNotLive},
		{"last included message allowed", live, 1, nil},
		{"one past the allowance refused", live, 2, ErrMessageLimitReached},
		{"exactly at limit refused", Allowance{Live: true, Used: 10000, Included: 10000}, 1, ErrMessageLimitReached},
		{"a pack extends the limit", Allowance{Live: true, Used: 10000, Included: 10000, Extra: 1000}, 1000, nil},
		{"broadcast bigger than what's left refused", Allowance{Live: true, Used: 9500, Included: 10000}, 501, ErrMessageLimitReached},
	}
	for _, c := range cases {
		if got := c.a.Check(c.n); !errors.Is(got, c.want) {
			t.Errorf("%s: Check(%d) = %v, want %v", c.name, c.n, got, c.want)
		}
	}
	if r := (Allowance{Used: 12000, Included: 10000, Extra: 1000}).Remaining(); r != 0 {
		t.Errorf("Remaining over the limit = %d, want 0 (never negative)", r)
	}
}

func TestAllowanceKillSwitch(t *testing.T) {
	EnforceWhatsAppPlan = false
	t.Cleanup(func() { EnforceWhatsAppPlan = true })
	if err := (Allowance{Live: false}).Check(1); err != nil {
		t.Fatalf("with the gate off, sends must be allowed: %v", err)
	}
}

// The allowance resets on the 1st of the month in India, not UTC.
func TestUsageMonthIsIST(t *testing.T) {
	cases := map[string]string{
		"2026-11-30T18:29:00Z": "2026-11", // 23:59 IST on the 30th
		"2026-11-30T18:31:00Z": "2026-12", // 00:01 IST on Dec 1
		"2026-12-31T19:00:00Z": "2027-01", // year rollover
	}
	for in, want := range cases {
		ts, _ := time.Parse(time.RFC3339, in)
		if got := usageMonth(ts).Format("2006-01"); got != want {
			t.Errorf("usageMonth(%s) = %s, want %s", in, got, want)
		}
	}
}

// fakeQuota is an in-memory SendQuota.
type fakeQuota struct {
	a        Allowance
	byWS     map[string]Allowance // per-workspace override of a
	err      error
	recorded int
	counted  []string // workspace of each RecordWhatsAppSends
}

func (f *fakeQuota) WhatsAppAllowance(wsID string) (Allowance, error) {
	if a, ok := f.byWS[wsID]; ok {
		return a, f.err
	}
	return f.a, f.err
}
func (f *fakeQuota) RecordWhatsAppSends(wsID string, n int) error {
	f.recorded += n
	f.a.Used += n
	f.counted = append(f.counted, wsID)
	return nil
}

func gatedProcessor(t *testing.T, q *fakeQuota) (*Processor, *fakeConvos) {
	t.Helper()
	convos := newFakeConvos()
	p := quietProcessor(convos)
	p.quota = q
	return p, convos
}

func countingSend(n *int) InboundSender {
	return func(context.Context, outbound.Message) (string, error) {
		*n++
		return "wamid.x", nil
	}
}

// Not live (unpaid, not granted): no real reply, no LLM spend, and the owner
// sees the message flagged with the reason.
func TestHandleInbound_NotLiveDoesNotReply(t *testing.T) {
	p, convos := gatedProcessor(t, &fakeQuota{a: Allowance{Live: false, Included: IncludedMonthlyMessages}})
	p.llm = panicProvider{t}
	b := testBotWithWorkspace("ws-1")
	sends := 0
	p.HandleInbound(context.Background(), b, Inbound{SenderID: "919800000001", Body: "price of kurta?", MessageID: "m1"}, ChannelWhatsApp, countingSend(&sends))
	if sends != 0 {
		t.Fatalf("not-live workspace sent %d real messages", sends)
	}
	if len(convos.inbound) != 1 {
		t.Fatalf("inbound must still be recorded for the owner, got %d", len(convos.inbound))
	}
	if len(convos.flags) != 1 || !strings.Contains(convos.flags[0].note, "isn't live") || !strings.Contains(convos.flags[0].note, "price of kurta") {
		t.Fatalf("want one needs-reply flag with the reason and the customer's words, got %+v", convos.flags)
	}
}

func TestHandleInbound_LimitReachedDoesNotReply(t *testing.T) {
	q := &fakeQuota{a: Allowance{Live: true, Used: 10000, Included: 10000}}
	p, convos := gatedProcessor(t, q)
	p.llm = panicProvider{t}
	sends := 0
	p.HandleInbound(context.Background(), testBotWithWorkspace("ws-1"), Inbound{SenderID: "919800000002", Body: "hello", MessageID: "m2"}, ChannelWhatsApp, countingSend(&sends))
	if sends != 0 || q.recorded != 0 {
		t.Fatalf("at the limit: sent %d, recorded %d — want 0/0", sends, q.recorded)
	}
	if len(convos.flags) != 1 || !strings.Contains(convos.flags[0].note, "used up") {
		t.Fatalf("want a 'used up' needs-reply flag, got %+v", convos.flags)
	}
}

// Live with messages left: the reply goes out and is counted exactly once.
func TestHandleInbound_LiveRepliesAndCounts(t *testing.T) {
	q := &fakeQuota{a: Allowance{Live: true, Used: 10, Included: 10000}}
	p, _ := gatedProcessor(t, q)
	sends := 0
	p.HandleInbound(context.Background(), testBotWithWorkspace("ws-1"), Inbound{SenderID: "919800000003", Body: "hello", MessageID: "m3"}, ChannelWhatsApp, countingSend(&sends))
	if sends != 1 || q.recorded != 1 {
		t.Fatalf("sent %d, recorded %d — want 1/1", sends, q.recorded)
	}
}

// The allowance holds inside one turn: with one message left, a two-message reply
// sends only the first.
func TestHandleInbound_StopsMidTurnAtLimit(t *testing.T) {
	q := &fakeQuota{a: Allowance{Live: true, Used: 9999, Included: 10000}}
	p, _ := gatedProcessor(t, q)
	p.llm = &scriptedProvider{responses: []string{`{"messages":[{"type":"text","body":"one"},{"type":"text","body":"two"}]}`}}
	sends := 0
	p.HandleInbound(context.Background(), testBotWithWorkspace("ws-1"), Inbound{SenderID: "919800000004", Body: "tell me everything", MessageID: "m4"}, ChannelWhatsApp, countingSend(&sends))
	if sends != 1 || q.recorded != 1 {
		t.Fatalf("sent %d, recorded %d — want 1/1 (limit hit mid-turn)", sends, q.recorded)
	}
}

// STOP is honoured even when the workspace isn't live: the opt-out is a legal
// duty, independent of the plan. (The confirmation itself isn't sent.)
func TestHandleInbound_StopOptsOutEvenWhenNotLive(t *testing.T) {
	p, _ := gatedProcessor(t, &fakeQuota{a: Allowance{Live: false}})
	oo := newFakeOptOut()
	p.optOut = oo
	p.llm = panicProvider{t}
	sends := 0
	p.HandleInbound(context.Background(), testBotWithWorkspace("ws-1"), Inbound{SenderID: "919800000005", Body: "STOP", MessageID: "m5"}, ChannelWhatsApp, countingSend(&sends))
	if len(oo.optOuts) != 1 {
		t.Fatalf("STOP must record an opt-out even when not live, got %d", len(oo.optOuts))
	}
	if sends != 0 {
		t.Fatalf("not-live workspace sent %d messages", sends)
	}
}

// A lookup failure must not silence a paying business: fail open.
func TestHandleInbound_QuotaErrorFailsOpen(t *testing.T) {
	q := &fakeQuota{err: errors.New("db down")}
	p, _ := gatedProcessor(t, q)
	sends := 0
	p.HandleInbound(context.Background(), testBotWithWorkspace("ws-1"), Inbound{SenderID: "919800000006", Body: "hello", MessageID: "m6"}, ChannelWhatsApp, countingSend(&sends))
	if sends != 1 {
		t.Fatalf("quota lookup error must fail open (reply), sent %d", sends)
	}
}

// Test chat / web widget are never metered — only real WhatsApp sends are.
func TestHandleInbound_WebChannelNotGated(t *testing.T) {
	p, _ := gatedProcessor(t, &fakeQuota{a: Allowance{Live: false}})
	sends := 0
	p.HandleInbound(context.Background(), testBotWithWorkspace("ws-1"), Inbound{SenderID: "web:abc", Body: "hello", MessageID: "m7"}, "web", countingSend(&sends))
	if sends != 1 {
		t.Fatalf("web channel must not be gated, sent %d", sends)
	}
}

// Staff replies hit the same gate before any Meta call.
func TestManualReplyGated(t *testing.T) {
	reg := &Registry{byBotID: map[string]*Bot{"b1": {ID: "b1", WorkspaceID: "ws-1"}}}
	for name, a := range map[string]Allowance{
		"not live":      {Live: false},
		"limit reached": {Live: true, Used: 10000, Included: 10000},
	} {
		p, _ := gatedProcessor(t, &fakeQuota{a: a})
		p.registry = reg // sender is nil: reaching SendAs would panic
		ctx := context.Background()
		for send, err := range map[string]error{
			"text":        p.ManualReply(ctx, SendFrom{WorkspaceID: "ws-1", BotID: "b1", PhoneNumberID: "pnid"}, "919800000007", "hi"),
			"media":       p.ManualReplyMedia(ctx, SendFrom{WorkspaceID: "ws-1", BotID: "b1", PhoneNumberID: "pnid"}, "919800000007", MediaKindImage, "https://x/a.jpg", "", 1, "image/jpeg", ""),
			"consent ask": p.SendConsentAsk(ctx, SendFrom{WorkspaceID: "ws-1", BotID: "b1", PhoneNumberID: "pnid"}, "919800000007", "Paws"),
		} {
			if !errors.Is(err, ErrWhatsAppNotLive) && !errors.Is(err, ErrMessageLimitReached) {
				t.Errorf("%s/%s = %v, want a gate error", name, send, err)
			}
		}
	}
}

// Every metered send refuses a bot with no WhatsApp number before the gate.
func TestMeteredSendsNeedNumber(t *testing.T) {
	p, _ := gatedProcessor(t, &fakeQuota{a: Allowance{Live: true, Included: 10}})
	ctx := context.Background()
	for send, err := range map[string]error{
		"text":        p.ManualReply(ctx, SendFrom{WorkspaceID: "ws-1", BotID: "b1"}, "919800000007", "hi"),
		"media":       p.ManualReplyMedia(ctx, SendFrom{WorkspaceID: "ws-1", BotID: "b1"}, "919800000007", MediaKindImage, "https://x/a.jpg", "", 1, "image/jpeg", ""),
		"consent ask": p.SendConsentAsk(ctx, SendFrom{WorkspaceID: "ws-1", BotID: "b1"}, "919800000007", "Paws"),
	} {
		if !errors.Is(err, ErrWhatsAppNotConnected) {
			t.Errorf("%s = %v, want ErrWhatsAppNotConnected", send, err)
		}
	}
}

// Staff sends gate and count the workspace the request resolved, never the
// registry's: a bot missing from the registry, or listed there with no
// workspace, is metered against the caller's workspace; one listed under
// another workspace is refused outright.
func TestStaffSendsMeterRequestWorkspace(t *testing.T) {
	ctx := context.Background()
	from := SendFrom{WorkspaceID: "ws-1", BotID: "b1", PhoneNumberID: "pn-1"}
	sends := map[string]func(*Processor) error{
		"text": func(p *Processor) error { return p.ManualReply(ctx, from, "919800000001", "hi") },
		"media": func(p *Processor) error {
			return p.ManualReplyMedia(ctx, from, "919800000001", MediaKindImage, "https://x/a.jpg", "", 1, "image/jpeg", "")
		},
		"consent ask": func(p *Processor) error { return p.SendConsentAsk(ctx, from, "919800000001", "Paws") },
	}
	registry := []struct {
		name  string
		entry *Bot
		want  error
	}{
		{"absent", nil, ErrWhatsAppNotLive},
		{"no workspace", &Bot{ID: "b1"}, ErrWhatsAppNotLive},
		{"other workspace", &Bot{ID: "b1", WorkspaceID: "ws-2"}, ErrSendWorkspaceMismatch},
	}
	for name, send := range sends {
		for _, reg := range registry {
			e := newTplEnv(t, Allowance{Live: false}) // ws-1, the request's, is not live
			e.quota.byWS = map[string]Allowance{"ws-2": liveAllowance}
			delete(e.p.registry.byBotID, "b1")
			if reg.entry != nil {
				e.p.registry.byBotID["b1"] = reg.entry
			}
			if err := send(e.p); !errors.Is(err, reg.want) {
				t.Errorf("%s, registry %s: err = %v, want %v", name, reg.name, err, reg.want)
			}
			e.assertNothingSent(t, name+"/"+reg.name)
		}
		e := newTplEnv(t, Allowance{Live: false})
		e.quota.byWS = map[string]Allowance{"ws-1": liveAllowance}
		e.p.registry.byBotID["b1"].WorkspaceID = ""
		if err := send(e.p); err != nil {
			t.Fatalf("%s from a live request workspace: %v", name, err)
		}
		if len(e.quota.counted) != 1 || e.quota.counted[0] != "ws-1" {
			t.Errorf("%s counted against %v, want [ws-1]", name, e.quota.counted)
		}
	}
}
