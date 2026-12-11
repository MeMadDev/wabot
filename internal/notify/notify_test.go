package notify

import (
	"strings"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/notify/webpush"
	"github.com/memaddev/wabot/internal/scheduler"
)

func TestClassify(t *testing.T) {
	cases := []struct {
		name string
		e    Event
		want string
	}{
		{"order", Event{Kind: "order", Source: SourceWhatsApp}, EventOrder},
		{"order beats high intent", Event{Kind: "order", Intent: "high"}, EventOrder},
		{"complaint", Event{Kind: "complaint", Intent: "high"}, EventComplaint},
		{"complaint case", Event{Kind: " Complaint "}, EventComplaint},
		{"hot lead", Event{Kind: "enquiry", Intent: "high"}, EventHotLead},
		{"medium enquiry waits", Event{Kind: "enquiry", Intent: "medium"}, EventWaiting},
		{"unanswered / media / fallback", Event{Kind: "enquiry"}, EventWaiting},
		{"unknown kind is enquiry", Event{Kind: "weird"}, EventWaiting},
		{"web widget notifies", Event{Kind: "enquiry", Source: SourceWeb}, EventWaiting},
		{"test chat never", Event{Kind: "order", Source: SourceTest}, ""},
		{"test chat bot_stopped never", Event{Key: EventBotStopped, Source: SourceTest}, ""},
		{"bot stopped", Event{Key: EventBotStopped}, EventBotStopped},
		{"every message", Event{Key: EventEveryMessage}, EventEveryMessage},
		{"summary not enqueueable", Event{Key: EventSummary}, ""},
		{"junk key", Event{Key: "x"}, ""},
	}
	for _, c := range cases {
		if got := Classify(c.e); got != c.want {
			t.Errorf("%s: Classify = %q, want %q", c.name, got, c.want)
		}
	}
	if SourceFromPeer("web:abc") != SourceWeb || SourceFromPeer("ig:178414") != SourceInstagram || SourceFromPeer("919812345678") != SourceWhatsApp {
		t.Error("SourceFromPeer")
	}
}

func ist(h, m int) time.Time { return time.Date(2026, 12, 11, h, m, 0, 0, scheduler.IST) }

func TestQuietHoursAcrossMidnightIST(t *testing.T) {
	s := DefaultSettings() // 22:00-08:00 IST
	for _, c := range []struct {
		at   time.Time
		want bool
	}{
		{ist(21, 59), false},
		{ist(22, 0), true},
		{ist(23, 59), true},
		{ist(0, 0), true},
		{ist(3, 30), true},
		{ist(7, 59), true},
		{ist(8, 0), false},
		{ist(12, 0), false},
		// UTC instants: 16:30 UTC = 22:00 IST; 02:29 UTC = 07:59 IST.
		{time.Date(2026, 12, 11, 16, 30, 0, 0, time.UTC), true},
		{time.Date(2026, 12, 11, 16, 29, 0, 0, time.UTC), false},
		{time.Date(2026, 12, 12, 2, 29, 0, 0, time.UTC), true},
		{time.Date(2026, 12, 12, 2, 30, 0, 0, time.UTC), false},
	} {
		if got := s.InQuiet(c.at); got != c.want {
			t.Errorf("InQuiet(%s) = %v, want %v", c.at.Format(time.RFC3339), got, c.want)
		}
	}
	day := Settings{QuietEnabled: true, QuietStart: 13 * 60, QuietEnd: 14 * 60}
	if !day.InQuiet(ist(13, 30)) || day.InQuiet(ist(14, 0)) || day.InQuiet(ist(12, 59)) {
		t.Error("same-day window")
	}
	off := DefaultSettings()
	off.QuietEnabled = false
	if off.InQuiet(ist(23, 0)) {
		t.Error("disabled window must not hold")
	}
	empty := Settings{QuietEnabled: true, QuietStart: 600, QuietEnd: 600}
	if empty.InQuiet(ist(10, 0)) {
		t.Error("start == end is empty")
	}
}

func TestSettingsDefaultsAndValidate(t *testing.T) {
	d := DefaultSettings()
	for _, ev := range []string{EventWaiting, EventHotLead, EventOrder, EventComplaint, EventBotStopped} {
		if !d.Wants(ev) {
			t.Errorf("default %s should be on", ev)
		}
	}
	if d.Wants(EventEveryMessage) || d.Preview != PreviewFull || !d.QuietEnabled || d.QuietStart != 1320 || d.QuietEnd != 480 {
		t.Errorf("defaults = %+v", d)
	}
	if d.Validate() != nil {
		t.Error("defaults must validate")
	}
	for _, bad := range []Settings{
		{Preview: "everything"},
		{Preview: PreviewFull, QuietStart: -1},
		{Preview: PreviewFull, QuietEnd: 1440},
	} {
		if bad.Validate() == nil {
			t.Errorf("Validate(%+v) = nil", bad)
		}
	}
}

func TestThrottle(t *testing.T) {
	th := NewThrottle()
	t0 := ist(10, 0)
	if !th.Allow(t0, "ws", "u", "bot\x00chat1", true) {
		t.Fatal("first push must go")
	}
	if th.Allow(t0.Add(90*time.Second), "ws", "u", "bot\x00chat1", true) {
		t.Fatal("same chat inside 2 min must be held")
	}
	if !th.Allow(t0.Add(90*time.Second), "ws", "u", "bot\x00chat2", true) {
		t.Fatal("another chat must go")
	}
	if !th.Allow(t0.Add(2*time.Minute), "ws", "u", "bot\x00chat1", true) {
		t.Fatal("same chat after 2 min must go")
	}
	// Fill the workspace cap (3 used so far).
	for i := 3; i < WorkspaceCap; i++ {
		if !th.Allow(t0.Add(3*time.Minute), "ws", "u", "c"+string(rune('a'+i)), true) {
			t.Fatalf("push %d under cap refused", i)
		}
	}
	for i := 0; i < 12; i++ {
		if th.Allow(t0.Add(4*time.Minute), "ws", "u", "x"+string(rune('a'+i)), true) {
			t.Fatal("over cap must be held")
		}
	}
	if !th.Allow(t0.Add(4*time.Minute), "other", "u2", "z", true) {
		t.Fatal("cap is per workspace")
	}
	due := th.DueOverflows(t0.Add(5 * time.Minute))
	if len(due) != 1 || due[0].Count != 12 || due[0].WorkspaceID != "ws" || due[0].UserID != "u" {
		t.Fatalf("overflow = %+v", due)
	}
	th.Allow(t0.Add(6*time.Minute), "ws", "u", "late", true)
	if got := th.DueOverflows(t0.Add(10 * time.Minute)); len(got) != 0 {
		t.Fatalf("overflow inside 15 min = %+v", got)
	}
	if got := th.DueOverflows(t0.Add(20 * time.Minute)); len(got) != 1 || got[0].Count != 1 {
		t.Fatalf("overflow after 15 min = %+v", got)
	}
	// Window slides: an hour later the cap is free again.
	if !th.Allow(t0.Add(64*time.Minute), "ws", "u", "fresh", true) {
		t.Fatal("cap must reset after the window")
	}
	th.Sweep(t0.Add(3 * time.Hour))
	if len(th.lastChat) != 0 || len(th.sent) != 0 || len(th.overflow) != 0 {
		t.Fatalf("sweep left state: %d %d %d", len(th.lastChat), len(th.sent), len(th.overflow))
	}
}

func TestRender(t *testing.T) {
	e := Event{BotID: "noida-salon", WaID: "919812345678", Kind: "enquiry",
		Text: "Do you have a slot at 5?\nAlso the price", Note: "staff note"}
	m := Render(EventWaiting, e, "Riya", PreviewFull)
	if m.Title != "Riya is waiting for a reply" || m.Body != "Do you have a slot at 5?" ||
		m.URL != "/bots/noida-salon/chats?wa=919812345678" || m.Tag != chatTag("noida-salon", "919812345678") || len(m.Tag) != 17 {
		t.Fatalf("full = %+v", m)
	}
	m = Render(EventOrder, e, "Riya", PreviewNameOnly)
	if m.Title != "New order from Riya" || strings.Contains(m.Body, "slot") {
		t.Fatalf("name only leaked text: %+v", m)
	}
	m = Render(EventHotLead, e, "", PreviewNameOnly)
	if m.Title != "Hot lead: a customer" {
		t.Fatalf("unknown name, name-only = %q", m.Title)
	}
	m = Render(EventComplaint, e, "", PreviewFull)
	if m.Title != "Complaint from +919812345678" {
		t.Fatalf("unknown name, full = %q", m.Title)
	}
	// D4: "every message" fires before the chat's profile exists; it never
	// shows the raw number.
	if m := Render(EventEveryMessage, e, "", PreviewFull); m.Title != "New message from a customer" {
		t.Fatalf("every_message, unknown name = %q", m.Title)
	}
	if m := Render(EventEveryMessage, e, "Riya", PreviewFull); m.Title != "New message from Riya" {
		t.Fatalf("every_message, named = %q", m.Title)
	}
	// m2: a website visitor is unauthenticated: never their raw text on the lock screen.
	for _, ev := range []string{EventWaiting, EventEveryMessage, EventOrder} {
		m = Render(ev, Event{BotID: "b", WaID: "web:s1", Text: "VISITOR-TEXT call me", Note: "VISITOR-NOTE"}, "", PreviewFull)
		if m.Body != "Tap to open the chat" || m.URL != "/bots/b/chats?wa=web%3As1" {
			t.Fatalf("web %s = %+v", ev, m)
		}
	}
	if m.Title != "New order from a website visitor" {
		t.Fatalf("web title = %q", m.Title)
	}
	if m := Render(EventWaiting, Event{BotID: "b", WaID: "ig:1784"}, "", PreviewFull); m.Title != "An Instagram customer is waiting for a reply" {
		t.Fatalf("instagram = %q", m.Title)
	}
	// Every event's title, for a named customer and for a website visitor: a
	// neutral name is lowercase mid-sentence and capitalised at the start.
	for _, c := range []struct{ event, named, visitor string }{
		{EventOrder, "New order from Riya", "New order from a website visitor"},
		{EventHotLead, "Hot lead: Riya", "Hot lead: a website visitor"},
		{EventComplaint, "Complaint from Riya", "Complaint from a website visitor"},
		{EventEveryMessage, "New message from Riya", "New message from a website visitor"},
		{EventWaiting, "Riya is waiting for a reply", "A website visitor is waiting for a reply"},
	} {
		if got := Render(c.event, Event{BotID: "b", WaID: "web:s1"}, "Riya", PreviewFull).Title; got != c.named {
			t.Errorf("%s named = %q, want %q", c.event, got, c.named)
		}
		if got := Render(c.event, Event{BotID: "b", WaID: "web:s1"}, "", PreviewFull).Title; got != c.visitor {
			t.Errorf("%s visitor = %q, want %q", c.event, got, c.visitor)
		}
	}
	if m := Render(EventWaiting, e, "", PreviewNameOnly); m.Title != "A customer is waiting for a reply" {
		t.Fatalf("waiting, unknown name = %q", m.Title)
	}
	if m := Render(EventWaiting, e, "riya", PreviewNameOnly); m.Title != "riya is waiting for a reply" {
		t.Fatalf("a customer's own name must stay as written: %q", m.Title)
	}
	long := Render(EventWaiting, Event{Text: strings.Repeat("क", 500)}, strings.Repeat("N", 100), PreviewFull)
	if len([]rune(long.Body)) > previewRunes || len([]rune(long.Title)) > 200 {
		t.Fatalf("not clipped: %d %d", len([]rune(long.Body)), len([]rune(long.Title)))
	}
	if b := RenderBotStopped(StopLimitReached); b.URL != "/billing" || !strings.Contains(b.Body, "messages used up") {
		t.Fatalf("bot stopped = %+v", b)
	}
	if RenderSummary(1).Title != "While you were away: 1 notification" || RenderOverflow(12).Title != "12 more customers are waiting" {
		t.Fatal("summary / overflow copy")
	}
	if u := ChatURL("a/b", "x&y"); u != "/bots/a%2Fb/chats?wa=x%26y" {
		t.Fatalf("ChatURL escaping = %q", u)
	}
}

// M1: a visitor-supplied ~2000-char widget session id cannot push the payload
// past one encrypted push, and the deep link / tag stay bounded.
func TestRenderBoundsVisitorInput(t *testing.T) {
	wa := "web:" + strings.Repeat("A", 2000)
	m := Render(EventWaiting, Event{BotID: "b1", WaID: wa, Text: strings.Repeat("\u0915", 5000)}, strings.Repeat("N", 5000), PreviewFull)
	if m.URL != "/" || len(m.Tag) != 17 {
		t.Fatalf("unbounded url/tag: url=%d tag=%d", len(m.URL), len(m.Tag))
	}
	b, err := m.Payload()
	if err != nil || len(b) > webpush.MaxPlaintext {
		t.Fatalf("payload %d bytes, err %v", len(b), err)
	}
	if ChatURL(strings.Repeat("b", 65), "1") != "/" {
		t.Fatal("long bot id must drop the deep link")
	}
	// Payload shortens an oversized hand-built message instead of failing.
	big := Message{Title: strings.Repeat("T", 3000), Body: strings.Repeat("\u0915", 3000), URL: "/" + strings.Repeat("u", 3000), Tag: "x"}
	b, err = big.Payload()
	if err != nil || len(b) > webpush.MaxPlaintext {
		t.Fatalf("fit: %d bytes, err %v", len(b), err)
	}
}

func TestStripControls(t *testing.T) {
	in := "Hi\u202e\x00\x1b[31m there\ufeff \u0915\u094d\u200d\u0937 \U0001F468\u200d\U0001F469"
	got := firstLine(in)
	for _, bad := range []string{"\u202e", "\x00", "\x1b", "\ufeff"} {
		if strings.Contains(got, bad) {
			t.Fatalf("%q kept %q", got, bad)
		}
	}
	if !strings.Contains(got, "\u200d") || !strings.HasPrefix(got, "Hi[31m there") {
		t.Fatalf("stripped too much: %q", got)
	}
	if clip("\u202eab", 1) != "" || clip("abc", 2) != "\u2026" && clip("abc", 2) != "a\u2026" {
		t.Fatalf("clip edge: %q %q", clip("\u202eab", 1), clip("abc", 2))
	}
}
