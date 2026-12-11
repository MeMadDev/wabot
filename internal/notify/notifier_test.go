package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/notify/webpush"
	"github.com/memaddev/wabot/internal/scheduler"
)

type fakeStore struct {
	mu         sync.Mutex
	settings   Settings
	subs       []Subscription
	rows       []Notification
	stopped    map[string]bool // ws|day
	failures   map[string]int
	disabled   map[string]bool
	success    map[string]int
	owners     int            // WorkspaceOwner calls
	inserts    map[string]int // InsertNotification calls per event
	summaryErr error
}

var _ Store = (*fakeStore)(nil)

func newFakeStore() *fakeStore {
	return &fakeStore{settings: DefaultSettings(), stopped: map[string]bool{}, inserts: map[string]int{},
		failures: map[string]int{}, disabled: map[string]bool{}, success: map[string]int{}}
}

func (f *fakeStore) WorkspaceOwner(_ context.Context, ws string) (string, error) {
	f.mu.Lock()
	f.owners++
	f.mu.Unlock()
	return "owner-" + ws, nil
}
func (f *fakeStore) GetSettings(_ context.Context, _ string) (Settings, error) {
	return f.settings, nil
}
func (f *fakeStore) InsertNotification(_ context.Context, n Notification) (string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.inserts[n.Event]++
	if n.Event == EventBotStopped {
		k := n.WorkspaceID + "|" + time.Now().In(scheduler.IST).Format("2006-01-02")
		if f.stopped[k] {
			return "", false, nil
		}
		f.stopped[k] = true
	}
	n.ID = fmt.Sprintf("n%d", len(f.rows)+1)
	f.rows = append(f.rows, n)
	return n.ID, true, nil
}
func (f *fakeStore) row(id string) *Notification {
	for i := range f.rows {
		if f.rows[i].ID == id {
			return &f.rows[i]
		}
	}
	return nil
}
func (f *fakeStore) SetDelivery(_ context.Context, id, reason string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	r := f.row(id)
	if reason == "" {
		now := time.Now()
		r.PushedAt, r.SuppressedReason = &now, ""
	} else {
		r.SuppressedReason = reason
	}
	return nil
}
func (f *fakeStore) LiveSubscriptions(_ context.Context, _ string) ([]Subscription, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []Subscription
	for _, s := range f.subs {
		if !f.disabled[s.ID] {
			out = append(out, s)
		}
	}
	return out, nil
}
func (f *fakeStore) MarkSendSuccess(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.success[id]++
	f.failures[id] = 0
	return nil
}
func (f *fakeStore) MarkSendFailure(_ context.Context, id string, gone bool) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failures[id]++
	if gone || f.failures[id] >= MaxFailures {
		f.disabled[id] = true
	}
	return f.disabled[id], nil
}
func (f *fakeStore) QuietPending(_ context.Context, _ time.Time) ([]Pending, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []Pending
	for _, r := range f.rows {
		if r.PushedAt == nil && r.SuppressedReason == ReasonQuiet {
			out = append(out, Pending{ID: r.ID, WorkspaceID: r.WorkspaceID, UserID: r.UserID})
		}
	}
	return out, nil
}
func (f *fakeStore) InsertSummary(_ context.Context, n Notification, ids []string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.summaryErr != nil {
		return "", f.summaryErr // the transaction rolled back: nothing written
	}
	now := time.Now()
	for _, id := range ids {
		f.row(id).PushedAt = &now
	}
	n.ID = fmt.Sprintf("n%d", len(f.rows)+1)
	f.rows = append(f.rows, n)
	return n.ID, nil
}
func (f *fakeStore) DeleteOlderThan(context.Context, time.Time) (int64, error) { return 0, nil }

type fakePusher struct {
	mu    sync.Mutex
	err   map[string]error // by endpoint
	sent  []Message
	delay time.Duration
	hang  bool            // every device waits for the context like an unresponsive push service
	hangs map[string]bool // only these endpoints hang
	late  int             // sends that started after the deadline (queued too long)
}

func (p *fakePusher) Send(ctx context.Context, sub webpush.Subscription, payload []byte, _ string) error {
	if ctx.Err() != nil {
		p.mu.Lock()
		p.late++
		p.mu.Unlock()
		return webpush.ErrRequestFailed // as webpush.Sender: the request never left
	}
	p.mu.Lock()
	hang := p.hang || p.hangs[sub.Endpoint]
	p.mu.Unlock()
	if hang {
		<-ctx.Done()
		return ctx.Err()
	}
	time.Sleep(p.delay)
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.err[sub.Endpoint]; err != nil {
		return err
	}
	var m Message
	_ = json.Unmarshal(payload, &m)
	p.sent = append(p.sent, m)
	return nil
}

type fakeResolver struct{}

func (fakeResolver) BotWorkspace(botID string) string {
	if botID == "unknown" {
		return ""
	}
	return "ws1"
}
func (fakeResolver) CustomerName(context.Context, string, string) string { return "Riya" }

func setup(t *testing.T, at time.Time) (*Notifier, *fakeStore, *fakePusher, *bytes.Buffer) {
	t.Helper()
	st := newFakeStore()
	st.subs = []Subscription{{ID: "d1", Endpoint: "https://fcm.googleapis.com/fcm/send/SECRET-ENDPOINT", P256dh: "k", Auth: "a"}}
	p := &fakePusher{err: map[string]error{}}
	var logs bytes.Buffer
	n := newNotifier(st, p, fakeResolver{}, slog.New(slog.NewJSONHandler(&logs, nil)))
	now := at
	n.now = func() time.Time { return now }
	return n, st, p, &logs
}

const customerText = "PRIVATE-CUSTOMER-TEXT can I book at 5"

func flag(kind, intent, wa string) Event {
	return Event{BotID: "b1", WaID: wa, Kind: kind, Intent: intent, Text: customerText, Source: SourceWhatsApp}
}

func TestHandleOrderPushesOnce(t *testing.T) {
	n, st, p, logs := setup(t, ist(11, 0))
	n.Handle(context.Background(), flag("order", "", "919800000001"))
	if len(st.rows) != 1 || st.rows[0].Event != EventOrder || st.rows[0].PushedAt == nil || st.rows[0].UserID != "owner-ws1" {
		t.Fatalf("rows = %+v", st.rows)
	}
	if len(p.sent) != 1 || p.sent[0].Title != "New order from Riya" || !strings.HasPrefix(p.sent[0].Body, "PRIVATE-CUSTOMER-TEXT") {
		t.Fatalf("sent = %+v", p.sent)
	}
	// Same chat again inside 2 minutes: row written, no second push.
	n.Handle(context.Background(), flag("enquiry", "", "919800000001"))
	if len(st.rows) != 2 || st.rows[1].SuppressedReason != ReasonThrottled || len(p.sent) != 1 {
		t.Fatalf("throttle: rows=%+v sent=%d", st.rows, len(p.sent))
	}
	// Logs carry event / workspace / status, never the text or the endpoint.
	out := logs.String()
	t.Logf("log sample:\n%s", out)
	if strings.Contains(out, "PRIVATE-CUSTOMER-TEXT") || strings.Contains(out, "SECRET-ENDPOINT") || strings.Contains(out, "Riya") {
		t.Fatal("log leaked personal data")
	}
	if !strings.Contains(out, `"msg":"notify: pushed"`) || !strings.Contains(out, `"event":"order"`) {
		t.Fatal("missing pushed log line")
	}
}

func TestHandleGoneDisablesDevice(t *testing.T) {
	n, st, p, _ := setup(t, ist(11, 0))
	st.subs = append(st.subs, Subscription{ID: "d2", Endpoint: "https://web.push.apple.com/dead", P256dh: "k", Auth: "a"})
	p.err["https://web.push.apple.com/dead"] = webpush.ErrGone
	n.Handle(context.Background(), flag("complaint", "", "919800000002"))
	if !st.disabled["d2"] || st.disabled["d1"] || st.success["d1"] != 1 {
		t.Fatalf("disabled=%v success=%v", st.disabled, st.success)
	}
	if st.rows[0].PushedAt == nil {
		t.Fatal("row should be pushed via the live device")
	}
	// Only the dead device: row records failed.
	p.err["https://fcm.googleapis.com/fcm/send/SECRET-ENDPOINT"] = webpush.ErrGone
	n.Handle(context.Background(), flag("complaint", "", "919800000003"))
	if st.rows[1].SuppressedReason != ReasonFailed || !st.disabled["d1"] {
		t.Fatalf("all gone: row=%+v disabled=%v", st.rows[1], st.disabled)
	}
	n.Handle(context.Background(), flag("complaint", "", "919800000004"))
	if st.rows[2].SuppressedReason != ReasonNoDevice {
		t.Fatalf("no device: %+v", st.rows[2])
	}
}

// Founder 2026-12-11: only a permanent error is charged to a device.
func TestDeviceFault(t *testing.T) {
	cases := []struct {
		name         string
		err          error
		gone, counts bool
	}{
		{"410", webpush.ErrGone, true, true},
		{"wrapped 404", fmt.Errorf("x: %w", webpush.ErrGone), true, true},
		{"endpoint not allowed", webpush.ErrEndpointNotAllowed, true, true},
		{"bad keys", webpush.ErrBadKeys, true, true},
		{"400", &webpush.StatusError{Code: 400}, false, true},
		{"401", &webpush.StatusError{Code: 401}, false, true},
		{"403 apple topic / vapid", &webpush.StatusError{Code: 403}, false, true},
		{"413 push service", &webpush.StatusError{Code: 413}, false, true},
		{"wrapped 403", fmt.Errorf("x: %w", &webpush.StatusError{Code: 403}), false, true},
		{"406 wns throttle", &webpush.StatusError{Code: 406}, false, false},
		{"408", &webpush.StatusError{Code: 408}, false, false},
		{"429", &webpush.StatusError{Code: 429}, false, false},
		{"418 unknown", &webpush.StatusError{Code: 418}, false, false},
		{"500", &webpush.StatusError{Code: 500}, false, false},
		{"502", &webpush.StatusError{Code: 502}, false, false},
		{"503", &webpush.StatusError{Code: 503}, false, false},
		{"504", &webpush.StatusError{Code: 504}, false, false},
		{"unreachable", webpush.ErrRequestFailed, false, false},
		{"deadline", context.DeadlineExceeded, false, false},
		{"wrapped deadline", fmt.Errorf("x: %w", context.DeadlineExceeded), false, false},
		{"shutdown", context.Canceled, false, false},
		{"payload too large (ours)", webpush.ErrTooLarge, false, false},
		{"bad vapid (ours)", webpush.ErrBadVAPID, false, false},
		{"other", errors.New("boom"), false, false},
	}
	for _, c := range cases {
		if g, k := deviceFault(c.err); g != c.gone || k != c.counts {
			t.Errorf("%s: deviceFault = gone %v counts %v, want %v %v", c.name, g, k, c.gone, c.counts)
		}
	}
}

func TestTransientFailuresNeverDisable(t *testing.T) {
	ep := "https://fcm.googleapis.com/fcm/send/SECRET-ENDPOINT"
	for name, err := range map[string]error{
		"429":         &webpush.StatusError{Code: 429},
		"500":         &webpush.StatusError{Code: 500},
		"503":         &webpush.StatusError{Code: 503},
		"unreachable": webpush.ErrRequestFailed,
		"timeout":     context.DeadlineExceeded,
		"shutdown":    context.Canceled,
	} {
		n, st, p, _ := setup(t, ist(11, 0))
		p.err[ep] = err
		for i := 0; i < MaxFailures+2; i++ {
			n.Handle(context.Background(), flag("order", "", fmt.Sprintf("91980000020%d", i)))
		}
		if st.failures["d1"] != 0 || st.disabled["d1"] {
			t.Errorf("%s charged the device: failures=%v disabled=%v", name, st.failures, st.disabled)
		}
		delete(p.err, ep) // the service recovers: the device still gets pushes
		n.Handle(context.Background(), flag("order", "", "919800000299"))
		if len(p.sent) != 1 {
			t.Errorf("%s: device not pushed after recovery (sent %d)", name, len(p.sent))
		}
	}
}

func TestPermanentFailuresDisableAfterThree(t *testing.T) {
	ep := "https://fcm.googleapis.com/fcm/send/SECRET-ENDPOINT"
	for _, code := range []int{400, 401, 403, 413} {
		n, st, p, _ := setup(t, ist(11, 0))
		p.err[ep] = &webpush.StatusError{Code: code}
		for i := 0; i < MaxFailures-1; i++ {
			n.Handle(context.Background(), flag("order", "", fmt.Sprintf("91980000010%d", i)))
		}
		if st.disabled["d1"] {
			t.Errorf("%d: disabled after %d failures", code, MaxFailures-1)
		}
		n.Handle(context.Background(), flag("order", "", "919800000109"))
		if !st.disabled["d1"] || st.failures["d1"] != MaxFailures {
			t.Errorf("%d: failures=%v disabled=%v", code, st.failures, st.disabled)
		}
	}
}

// Security re-audit: a hung push service must not charge the devices still
// queued behind it when the shared deadline expires. More devices hang than
// there are slots, so some are always tried only after the deadline, whatever
// order the group starts them in; the healthy ones may run early or late.
func TestHungServiceNeverChargesQueuedDevices(t *testing.T) {
	n, st, p, _ := setup(t, ist(11, 0))
	st.subs = nil
	p.hangs = map[string]bool{}
	for i := 0; i < MaxDevices; i++ {
		ep := fmt.Sprintf("https://fcm.googleapis.com/fcm/send/%d", i)
		st.subs = append(st.subs, Subscription{ID: fmt.Sprintf("d%d", i), Endpoint: ep})
		if i < sendParallel+2 {
			p.hangs[ep] = true
		}
	}
	n.sendWait = 50 * time.Millisecond
	events := MaxFailures + 1
	for i := 0; i < events; i++ {
		n.Handle(context.Background(), flag("order", "", fmt.Sprintf("91980000070%d", i)))
	}
	if p.late < 2*events {
		t.Fatalf("only %d sends started after the deadline; the queued path was not exercised", p.late)
	}
	for _, s := range st.subs {
		if st.failures[s.ID] != 0 || st.disabled[s.ID] {
			t.Fatalf("device %s charged: failures=%v disabled=%v", s.ID, st.failures, st.disabled)
		}
	}
}

// M1: devices are pushed in parallel under one deadline, so a device that
// hangs cannot hold the worker for devices × per-request timeout.
func TestFanOutParallelUnderOneDeadline(t *testing.T) {
	n, st, p, _ := setup(t, ist(11, 0))
	st.subs = nil
	for i := 0; i < MaxDevices; i++ {
		st.subs = append(st.subs, Subscription{ID: fmt.Sprintf("d%d", i), Endpoint: fmt.Sprintf("https://fcm.googleapis.com/fcm/send/%d", i)})
	}
	p.delay = 100 * time.Millisecond
	start := time.Now()
	n.Handle(context.Background(), flag("order", "", "919800000501"))
	if took := time.Since(start); took > 600*time.Millisecond || len(p.sent) != MaxDevices {
		t.Fatalf("10 devices × 100 ms took %v (sent %d): not parallel", took, len(p.sent))
	}
	p.hang, n.sendWait = true, 200*time.Millisecond
	start = time.Now()
	got, err := n.SendTest(context.Background(), "ws1")
	if took := time.Since(start); took > time.Second {
		t.Fatalf("hung devices held SendTest for %v", took)
	}
	if got != 0 || !errors.Is(err, ErrDevicesFailed) {
		t.Fatalf("hung SendTest = %d, %v", got, err)
	}
	if st.failures["d0"] != 0 {
		t.Fatalf("timeout charged the device: %v", st.failures)
	}
}

// D1: with "every message" on, the every_message push for a chat never holds
// back that chat's order / hot lead push a moment later.
func TestEveryMessageNeverThrottlesUrgent(t *testing.T) {
	n, st, p, _ := setup(t, ist(11, 0))
	st.settings.EveryMessage = true
	wa := "919800000601"
	n.Handle(context.Background(), Event{Key: EventEveryMessage, BotID: "b1", WaID: wa, Text: "hi", Source: SourceWhatsApp})
	n.Handle(context.Background(), flag("enquiry", "high", wa))
	if len(p.sent) != 2 || st.rows[1].Event != EventHotLead || st.rows[1].PushedAt == nil {
		t.Fatalf("hot lead after every_message: sent=%d rows=%+v", len(p.sent), st.rows)
	}
	// A later every_message for the same chat is still held by the urgent push.
	n.Handle(context.Background(), Event{Key: EventEveryMessage, BotID: "b1", WaID: wa, Text: "ok", Source: SourceWhatsApp})
	n.Handle(context.Background(), flag("order", "", wa))
	if len(p.sent) != 2 || st.rows[2].SuppressedReason != ReasonThrottled || st.rows[3].SuppressedReason != ReasonThrottled {
		t.Fatalf("after urgent: sent=%d rows=%+v", len(p.sent), st.rows)
	}
}

// n1: a stopped bot costs one bot_stopped insert per IST day, not one per
// customer message.
func TestBotStoppedDedupedInMemory(t *testing.T) {
	n, st, _, _ := setup(t, ist(11, 0))
	stop := Event{Key: EventBotStopped, BotID: "b1", StopReason: StopNotLive}
	n.Handle(context.Background(), stop)
	for i := 0; i < 5; i++ {
		if n.Enqueue(stop) {
			t.Fatal("bot_stopped enqueued again the same day")
		}
		n.Handle(context.Background(), stop)
	}
	if st.inserts[EventBotStopped] != 1 {
		t.Fatalf("bot_stopped inserts = %d, want 1", st.inserts[EventBotStopped])
	}
	n.now = func() time.Time { return ist(11, 0).Add(24 * time.Hour) }
	if !n.Enqueue(stop) {
		t.Fatal("next IST day must enqueue")
	}
}

func TestQuietHoursHoldThenSummary(t *testing.T) {
	n, st, p, _ := setup(t, ist(23, 30))
	n.Handle(context.Background(), flag("order", "", "919800000005"))
	n.Handle(context.Background(), flag("enquiry", "high", "919800000006"))
	n.Handle(context.Background(), Event{Key: EventBotStopped, BotID: "b1", StopReason: StopLimitReached})
	if len(p.sent) != 0 || len(st.rows) != 3 {
		t.Fatalf("quiet: sent=%d rows=%d", len(p.sent), len(st.rows))
	}
	for _, r := range st.rows {
		if r.SuppressedReason != ReasonQuiet {
			t.Fatalf("row not held: %+v", r)
		}
	}
	n.Tick(context.Background()) // still 23:30: nothing
	if len(p.sent) != 0 {
		t.Fatal("summary sent inside quiet hours")
	}
	n.now = func() time.Time { return ist(8, 1).Add(24 * time.Hour) }
	n.settings = map[string]cachedSettings{}
	n.Tick(context.Background())
	if len(p.sent) != 1 || p.sent[0].Title != "While you were away: 3 notifications" {
		t.Fatalf("summary = %+v", p.sent)
	}
	n.Tick(context.Background())
	if len(p.sent) != 1 {
		t.Fatal("summary sent twice")
	}
}

func TestBotStoppedOncePerDayAndPreference(t *testing.T) {
	n, st, p, _ := setup(t, ist(11, 0))
	for i := 0; i < 3; i++ {
		n.Handle(context.Background(), Event{Key: EventBotStopped, BotID: "b1", StopReason: StopNotLive})
	}
	if len(p.sent) != 1 || len(st.rows) != 1 || st.rows[0].URL != "/billing" || st.rows[0].WaID != "" {
		t.Fatalf("bot_stopped: sent=%d rows=%+v", len(p.sent), st.rows)
	}
	st.settings.Waiting = false
	st.settings.Preview = PreviewNameOnly
	n.InvalidateSettings("owner-ws1")
	n.Handle(context.Background(), flag("enquiry", "", "919800000007"))
	if st.rows[1].SuppressedReason != ReasonDisabled || len(p.sent) != 1 {
		t.Fatalf("disabled event: %+v", st.rows[1])
	}
	n.Handle(context.Background(), flag("order", "", "919800000008"))
	if strings.Contains(st.rows[2].Body, "PRIVATE") || strings.Contains(p.sent[1].Body, "PRIVATE") {
		t.Fatal("name-only preview leaked the message")
	}
	// every_message off (default): no row at all.
	n.Handle(context.Background(), Event{Key: EventEveryMessage, BotID: "b1", WaID: "9198", Source: SourceWhatsApp})
	if len(st.rows) != 3 {
		t.Fatal("every_message off must not write a row")
	}
}

func TestEnqueueNeverBlocksAndNilSafe(t *testing.T) {
	var nilN *Notifier
	if nilN.Enqueue(flag("order", "", "1")) || nilN.PublicKey() != "" {
		t.Fatal("nil notifier must be a no-op")
	}
	nilN.Run(context.Background())
	nilN.Tick(context.Background())
	n, _, _, _ := setup(t, ist(11, 0))
	if n.Enqueue(Event{Kind: "order", Source: SourceTest}) {
		t.Fatal("test chat must not enqueue")
	}
	start := time.Now()
	accepted := 0
	for i := 0; i < queueSize+50; i++ {
		if n.Enqueue(flag("order", "", "1")) {
			accepted++
		}
	}
	if accepted != queueSize || time.Since(start) > time.Second {
		t.Fatalf("accepted=%d in %v", accepted, time.Since(start))
	}
	if c, err := New(Config{Enabled: false}, nil, nil, nil); c != nil || err != nil {
		t.Fatal("disabled config must give a nil notifier")
	}
	if _, err := New(Config{Enabled: true}, nil, nil, nil); !errors.Is(err, ErrNotConfigured) || !errors.Is(err, webpush.ErrBadVAPID) {
		t.Fatalf("missing keys err = %v", err)
	}
}

func TestRunDrainsQueueAndSurvivesSlowPush(t *testing.T) {
	n, st, p, _ := setup(t, ist(11, 0))
	p.delay = 50 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { n.Run(ctx); close(done) }()
	start := time.Now()
	for i := 0; i < 5; i++ {
		n.Enqueue(flag("order", "", fmt.Sprintf("9198000002%02d", i)))
	}
	if time.Since(start) > time.Second {
		t.Fatal("Enqueue waited on the push")
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		st.mu.Lock()
		n := len(st.rows)
		st.mu.Unlock()
		if n == 5 || time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done
	if len(st.rows) != 5 {
		t.Fatalf("rows = %d", len(st.rows))
	}
}

func TestSendTest(t *testing.T) {
	n, st, p, _ := setup(t, ist(23, 0)) // quiet hours do not apply to a test
	got, err := n.SendTest(context.Background(), "ws1")
	if err != nil || got != 1 || len(p.sent) != 1 || len(st.rows) != 1 || st.rows[0].Event != EventTest || st.rows[0].PushedAt == nil {
		t.Fatalf("SendTest = %d, %v, rows %+v", got, err, st.rows)
	}
	// D2 + D3: every device refuses it: an error, and no "Notifications are on" row.
	p.err["https://fcm.googleapis.com/fcm/send/SECRET-ENDPOINT"] = &webpush.StatusError{Code: 400}
	if got, err := n.SendTest(context.Background(), "ws1"); got != 0 || !errors.Is(err, ErrDevicesFailed) {
		t.Fatalf("all failed = %d, %v", got, err)
	}
	st.subs = nil
	if _, err := n.SendTest(context.Background(), "ws1"); !errors.Is(err, ErrNoDevice) {
		t.Fatalf("no device err = %v", err)
	}
	if len(st.rows) != 1 {
		t.Fatalf("a test that reached no device wrote a bell row: %+v", st.rows)
	}
}

// M1: payload-side errors never charge the device; the row is marked failed.
func TestPayloadErrorsNeverDisableDevices(t *testing.T) {
	n, st, p, _ := setup(t, ist(11, 0))
	p.err["https://fcm.googleapis.com/fcm/send/SECRET-ENDPOINT"] = webpush.ErrTooLarge
	for i := 0; i < 5; i++ {
		n.Handle(context.Background(), Event{BotID: "b1", WaID: fmt.Sprintf("web:%d%s", i, strings.Repeat("A", 2000)), Kind: "enquiry", Source: SourceWeb})
	}
	if st.failures["d1"] != 0 || st.disabled["d1"] {
		t.Fatalf("device charged for payload error: %v %v", st.failures, st.disabled)
	}
	for _, r := range st.rows {
		if r.SuppressedReason != ReasonFailed || r.URL != "/" {
			t.Fatalf("row = %+v", r)
		}
	}
	var nilN *Notifier
	nilN.Handle(context.Background(), flag("order", "", "1"))
}

func TestSendTestDisabled(t *testing.T) {
	var nilN *Notifier
	if _, err := nilN.SendTest(context.Background(), "ws1"); !errors.Is(err, ErrDisabled) {
		t.Fatalf("nil SendTest err = %v", err)
	}
}

// A summary whose fold fails writes nothing, and the next tick sends exactly
// one summary for the same rows.
func TestSummaryFoldFailureNoRepeat(t *testing.T) {
	n, st, p, _ := setup(t, ist(23, 0))
	n.Handle(context.Background(), flag("order", "", "919800000301"))
	n.Handle(context.Background(), flag("order", "", "919800000302"))
	n.now = func() time.Time { return ist(9, 0).Add(24 * time.Hour) }
	n.settings = map[string]cachedSettings{}
	st.summaryErr = errors.New("db down")
	n.Tick(context.Background())
	if len(p.sent) != 0 || len(st.rows) != 2 {
		t.Fatalf("failed fold: sent=%d rows=%d", len(p.sent), len(st.rows))
	}
	st.summaryErr = nil
	n.Tick(context.Background())
	n.Tick(context.Background())
	if len(p.sent) != 1 || p.sent[0].Title != "While you were away: 2 notifications" || len(st.rows) != 3 {
		t.Fatalf("after recovery: sent=%+v rows=%d", p.sent, len(st.rows))
	}
}

// every_message events are dropped in Enqueue once the caches know the owner
// has it off, so they never take queue slots from orders; the owner lookup is cached.
func TestEnqueueDropsEveryMessageWhenOff(t *testing.T) {
	n, st, _, _ := setup(t, ist(11, 0))
	every := Event{Key: EventEveryMessage, BotID: "b1", WaID: "919800000401", Source: SourceWhatsApp}
	if !n.Enqueue(every) {
		t.Fatal("cold cache must enqueue")
	}
	n.Handle(context.Background(), <-n.queue) // worker fills owner + settings caches
	for i := 0; i < queueSize*2; i++ {
		if n.Enqueue(every) {
			t.Fatal("every_message enqueued while known off")
		}
	}
	if !n.Enqueue(flag("order", "", "919800000402")) {
		t.Fatal("order must still enqueue")
	}
	n.Handle(context.Background(), flag("order", "", "919800000403"))
	if st.owners != 1 {
		t.Fatalf("WorkspaceOwner called %d times, want 1 (cached)", st.owners)
	}
	st.settings.EveryMessage = true
	n.InvalidateSettings("owner-ws1")
	if !n.Enqueue(every) {
		t.Fatal("every_message must enqueue once turned on")
	}
}
