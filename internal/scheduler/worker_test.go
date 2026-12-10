package scheduler

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/consent"
)

const (
	wsPet   = "ws-pet"
	wsPlain = "ws-plain"
)

type mark struct {
	kind      string // sent | failed | deferred | cancelled
	wamid     string
	reason    string
	until     time.Time
	attempted bool
}

type fakeStore struct {
	mu        sync.Mutex
	rows      []Message
	claimErr  error
	reapedFor time.Duration
	marks     map[string][]mark
	panicOn   string // Mark* panics for this id
}

func (f *fakeStore) ClaimDueScheduled(_ context.Context, _ time.Time, limit int) ([]Message, error) {
	if f.claimErr != nil {
		return nil, f.claimErr
	}
	if len(f.rows) > limit {
		return f.rows[:limit], nil
	}
	return f.rows, nil
}

func (f *fakeStore) ReapStaleScheduled(_ context.Context, d time.Duration) (int, error) {
	f.reapedFor = d
	return 0, nil
}

func (f *fakeStore) add(id string, m mark) error {
	if id == f.panicOn {
		panic("store exploded")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.marks == nil {
		f.marks = map[string][]mark{}
	}
	f.marks[id] = append(f.marks[id], m)
	return nil
}

func (f *fakeStore) MarkScheduledSent(_ context.Context, _, id, wamid string) error {
	return f.add(id, mark{kind: "sent", wamid: wamid, attempted: true})
}
func (f *fakeStore) MarkScheduledFailed(_ context.Context, _, id, reason string, attempted bool) error {
	return f.add(id, mark{kind: "failed", reason: reason, attempted: attempted})
}
func (f *fakeStore) MarkScheduledDeferred(_ context.Context, _, id string, until time.Time, reason string, attempted bool) error {
	return f.add(id, mark{kind: "deferred", until: until, reason: reason, attempted: attempted})
}
func (f *fakeStore) MarkScheduledCancelled(_ context.Context, _, id, reason string) error {
	return f.add(id, mark{kind: "cancelled", reason: reason})
}

type fakeEnv struct {
	consents     map[string]consent.Status // profile|category; missing = never asked
	phones       map[string]string         // profile → phone
	optedOut     map[string]bool           // phone
	optOutLater  bool                      // the 2nd OptedOut call (pre-send re-check) says opted out
	optOutCalls  int
	inactive     map[string]bool // subject id
	windows      map[string]SendWindow
	recent       map[string]bool // profile|dedupe key
	failCheck    string          // name of the check that errors
	panicCheck   string          // name of the check that panics
	calls        []string
	notEntitled  map[string]bool // workspace
	entitledHits int
	voided       map[string]bool // message id
}

func (e *fakeEnv) hit(name string) error {
	e.calls = append(e.calls, name)
	if e.panicCheck == name {
		panic("env exploded: " + name)
	}
	if e.failCheck == name {
		return errors.New("db down")
	}
	return nil
}

func (e *fakeEnv) Consent(_ context.Context, _, pid, cat string) (consent.Status, bool, error) {
	st, ok := e.consents[pid+"|"+cat]
	return st, ok, e.hit("consent")
}
func (e *fakeEnv) CustomerPhone(_ context.Context, _, pid string) (string, error) {
	return e.phones[pid], e.hit("phone")
}
func (e *fakeEnv) OptedOut(_ context.Context, _, _, phone string) (bool, error) {
	e.optOutCalls++
	return e.optedOut[phone] || (e.optOutLater && e.optOutCalls > 1), e.hit("opt_out")
}
func (e *fakeEnv) SubjectActive(_ context.Context, _, id string) (bool, error) {
	return !e.inactive[id], e.hit("subject")
}
func (e *fakeEnv) Entitled(_ context.Context, ws, _ string) (bool, error) {
	e.entitledHits++
	return !e.notEntitled[ws], e.hit("entitlement")
}
func (e *fakeEnv) Voided(_ context.Context, m Message) (bool, error) {
	return e.voided[m.ID], e.hit("voided")
}
func (e *fakeEnv) SendWindow(_ context.Context, ws string) (SendWindow, error) {
	w, ok := e.windows[ws]
	if !ok {
		w = DefaultSendWindow()
	}
	return w, e.hit("send_window")
}
func (e *fakeEnv) SentRecently(_ context.Context, _, pid, key string, _ time.Time) (bool, error) {
	return e.recent[pid+"|"+key], e.hit("dedupe")
}

type fakeQuota struct {
	err      error
	checked  int
	recorded int
}

func (q *fakeQuota) CheckWhatsAppSend(string, int) error { q.checked++; return q.err }
func (q *fakeQuota) RecordWhatsAppSends(_ string, n int) { q.recorded += n }

type fakeSender struct {
	sent []Outgoing
	err  error
	pan  bool
}

func (s *fakeSender) Send(_ context.Context, o Outgoing) (string, error) {
	if s.pan {
		panic("sender exploded")
	}
	if s.err != nil {
		return "", s.err
	}
	s.sent = append(s.sent, o)
	return fmt.Sprintf("wamid.%d", len(s.sent)), nil
}

// noon IST on a Monday — inside the default window.
var noon = ist(2026, 12, 7, 12, 0)

type harness struct {
	store  *fakeStore
	env    *fakeEnv
	quota  *fakeQuota
	sender *fakeSender
	w      *Worker
	logs   *bytes.Buffer
}

func newHarness(rows ...Message) *harness {
	h := &harness{
		store: &fakeStore{rows: rows},
		env: &fakeEnv{
			consents: map[string]consent.Status{"p1|reminders": consent.StatusGranted},
			phones:   map[string]string{"p1": "919800000001"},
			optedOut: map[string]bool{},
			inactive: map[string]bool{},
			windows:  map[string]SendWindow{},
			recent:   map[string]bool{},
		},
		quota:  &fakeQuota{},
		sender: &fakeSender{},
		logs:   &bytes.Buffer{},
	}
	h.w = NewWorker(h.store, h.env, h.quota, h.sender, slog.New(slog.NewTextHandler(h.logs, nil)), "pet_shop")
	h.w.now = func() time.Time { return noon }
	return h
}

func reminder(id string) Message {
	return Message{ID: id, WorkspaceID: wsPet, Vertical: "pet_shop", CustomerProfileID: "p1", Kind: "refill_due",
		Category: consent.CategoryReminders, TemplateKey: "pet_refill_due",
		Payload: []byte(`{"body_params":["Asha"]}`), CreatedAt: noon.Add(-time.Hour)}
}

func receipt(id string) Message {
	m := reminder(id)
	m.Category, m.Kind, m.TemplateKey = consent.CategoryReceipt, "counter_receipt", "pet_receipt"
	return m
}

// only returns the single mark for id, failing unless there is exactly one.
func (h *harness) only(t *testing.T, id string) mark {
	t.Helper()
	ms := h.store.marks[id]
	if len(ms) != 1 {
		t.Fatalf("row %s: %d marks %+v, want exactly 1", id, len(ms), ms)
	}
	return ms[0]
}

func TestTickSendsWhenEveryCheckPasses(t *testing.T) {
	h := newHarness(reminder("r1"))
	h.w.Tick(context.Background())
	m := h.only(t, "r1")
	if m.kind != "sent" || m.wamid != "wamid.1" {
		t.Fatalf("mark = %+v", m)
	}
	if len(h.sender.sent) != 1 || h.sender.sent[0].To != "919800000001" || h.sender.sent[0].TemplateKey != "pet_refill_due" {
		t.Fatalf("sent = %+v", h.sender.sent)
	}
	if h.quota.recorded != 1 {
		t.Fatalf("quota recorded %d, want 1", h.quota.recorded)
	}
	if h.store.reapedFor != StaleAfter {
		t.Fatalf("reap window = %s", h.store.reapedFor)
	}
	// Vertical first (cheapest, cached); STOP re-checked right before the send.
	want := "entitlement voided consent phone opt_out send_window opt_out"
	if got := strings.Join(h.env.calls, " "); got != want {
		t.Fatalf("check order = %q, want %q", got, want)
	}
	if !strings.Contains(h.logs.String(), "scheduler tick") || !strings.Contains(h.logs.String(), "sent=1") {
		t.Fatalf("missing tick summary log: %s", h.logs)
	}
}

func TestTickSummaryOnlyWhenRowsProcessed(t *testing.T) {
	h := newHarness()
	h.w.Tick(context.Background())
	if strings.Contains(h.logs.String(), "scheduler tick") {
		t.Fatalf("empty tick logged a summary: %s", h.logs)
	}
}

func TestTickBlocksWithoutSending(t *testing.T) {
	cases := []struct {
		name   string
		msg    Message
		setup  func(h *harness)
		reason string
	}{
		{"reminders never asked", reminder("x"), func(h *harness) { delete(h.env.consents, "p1|reminders") }, ReasonNoConsent},
		{"reminders revoked", reminder("x"), func(h *harness) { h.env.consents["p1|reminders"] = consent.StatusRevoked }, ReasonNoConsent},
		{"receipt revoked explicitly", receipt("x"), func(h *harness) { h.env.consents["p1|receipt"] = consent.StatusRevoked }, ReasonNoConsent},
		{"no phone on profile", reminder("x"), func(h *harness) { delete(h.env.phones, "p1") }, ReasonNoPhone},
		{"whatsapp STOP blocks reminders", reminder("x"), func(h *harness) { h.env.optedOut["919800000001"] = true }, ReasonOptedOut},
		{"whatsapp STOP blocks receipts too", receipt("x"), func(h *harness) { h.env.optedOut["919800000001"] = true }, ReasonOptedOut},
		{"STOP arrives between checks and send", reminder("x"), func(h *harness) { h.env.optOutLater = true }, ReasonOptedOut},
		{"pet no longer active", func() Message { m := reminder("x"); m.SubjectID = "pet1"; return m }(),
			func(h *harness) { h.env.inactive["pet1"] = true }, ReasonSubjectInactive},
		{"row in a mode the worker does not send", func() Message { m := reminder("x"); m.Vertical = ""; return m }(),
			func(*harness) {}, ReasonVerticalOff},
		{"same customer + key sent within the hour", func() Message { m := reminder("x"); m.DedupeKey = "refill:food"; return m }(),
			func(h *harness) { h.env.recent["p1|refill:food"] = true }, ReasonDuplicate},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(c.msg)
			c.setup(h)
			h.w.Tick(context.Background())
			m := h.only(t, "x")
			if m.kind != "cancelled" || m.reason != c.reason {
				t.Fatalf("mark = %+v, want cancelled/%s", m, c.reason)
			}
			if len(h.sender.sent) != 0 || h.quota.recorded != 0 {
				t.Fatalf("sent %d / recorded %d, want nothing", len(h.sender.sent), h.quota.recorded)
			}
		})
	}
}

func TestDedupeIsPerCustomer(t *testing.T) {
	m := reminder("r1")
	m.DedupeKey = "refill:food"
	h := newHarness(m)
	h.env.recent["p2|refill:food"] = true // another customer's send with the same key
	h.w.Tick(context.Background())
	if got := h.only(t, "r1"); got.kind != "sent" {
		t.Fatalf("mark = %+v, want sent", got)
	}
}

func TestReceiptNeedsNoConsentRowAndIgnoresWindow(t *testing.T) {
	rc := receipt("rc")
	rc.CreatedAt = ist(2026, 12, 7, 21, 29)
	h := newHarness(rc)
	h.env.consents["p1|reminders"] = consent.StatusRevoked         // a reminders-only stop
	h.w.now = func() time.Time { return ist(2026, 12, 7, 21, 30) } // after hours
	h.w.Tick(context.Background())
	if got := h.only(t, "rc"); got.kind != "sent" {
		t.Fatalf("receipt mark = %+v, want sent", got)
	}
}

func TestSubjectCheckSkippedWithoutSubject(t *testing.T) {
	h := newHarness(reminder("r1"))
	h.env.panicCheck = "subject" // must never be reached
	h.w.Tick(context.Background())
	if got := h.only(t, "r1"); got.kind != "sent" {
		t.Fatalf("mark = %+v", got)
	}
}

func TestOutsideWindowDefersToNextSlot(t *testing.T) {
	monday := time.Monday
	cases := []struct {
		name string
		now  time.Time
		win  SendWindow
		want time.Time
	}{
		{"before opening", ist(2026, 12, 7, 7, 15), DefaultSendWindow(), ist(2026, 12, 7, 10, 0)},
		{"after closing", ist(2026, 12, 7, 20, 5), DefaultSendWindow(), ist(2026, 12, 8, 10, 0)},
		{"closed day", ist(2026, 12, 7, 12, 0), SendWindow{OpenMinute: 9 * 60, CloseMinute: 19 * 60, ClosedDay: &monday}, ist(2026, 12, 8, 9, 0)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(reminder("r1"))
			h.env.windows[wsPet] = c.win
			h.quota.err = errors.New("limit reached") // window is judged first
			h.w.now = func() time.Time { return c.now }
			h.w.Tick(context.Background())
			m := h.only(t, "r1")
			if m.kind != "deferred" || m.reason != ReasonOutsideWindow || m.attempted || !m.until.Equal(c.want) {
				t.Fatalf("mark = %+v, want deferred to %s (not attempted)", m, c.want)
			}
			if len(h.sender.sent) != 0 || h.quota.checked != 0 {
				t.Fatalf("sent %d, quota checked %d — want neither outside the window", len(h.sender.sent), h.quota.checked)
			}
		})
	}
}

func TestQuotaBlockedDefersThenGivesUp(t *testing.T) {
	h := newHarness(reminder("r1"))
	h.quota.err = errors.New("whatsapp not live")
	h.w.Tick(context.Background())
	if m := h.only(t, "r1"); m.kind != "deferred" || m.reason != ReasonQuotaBlocked || m.attempted || !m.until.Equal(noon.Add(QuotaRetryAfter)) {
		t.Fatalf("mark = %+v, want deferred 24h, not attempted", m)
	}

	old := reminder("r2")
	old.CreatedAt = noon.Add(-QuotaGiveUpAfter - time.Minute)
	h = newHarness(old)
	h.quota.err = errors.New("limit reached")
	h.w.Tick(context.Background())
	if m := h.only(t, "r2"); m.kind != "failed" || m.reason != ReasonQuotaBlocked || m.attempted {
		t.Fatalf("mark = %+v, want failed quota_blocked, not attempted", m)
	}
	if len(h.sender.sent) != 0 {
		t.Fatal("sent despite the plan gate")
	}
}

func TestPerUserLimitRetriesOnceThenFails(t *testing.T) {
	first := newHarness(reminder("r1"))
	first.sender.err = fmt.Errorf("%w: boom", ErrPerUserLimit)
	first.w.Tick(context.Background())
	m := first.only(t, "r1")
	if m.kind != "deferred" || !m.attempted || m.reason != ReasonPerUserLimit || !m.until.Equal(noon.Add(PerUserLimitRetry)) {
		t.Fatalf("first 131049 mark = %+v, want deferred 24h attempted", m)
	}

	retry := reminder("r1")
	retry.Attempts = 1 // the deferred retry comes back with its attempt counted
	second := newHarness(retry)
	second.sender.err = ErrPerUserLimit
	second.w.Tick(context.Background())
	if m := second.only(t, "r1"); m.kind != "failed" || m.reason != ReasonPerUserLimitTwice || !m.attempted {
		t.Fatalf("second 131049 mark = %+v, want failed attempted", m)
	}
	if first.quota.recorded+second.quota.recorded != 0 {
		t.Fatal("a rejected send must not count against the quota")
	}
}

// attempts counts real Meta calls only: errors raised before the call are not attempts.
func TestSendErrorsAndAttempts(t *testing.T) {
	cases := []struct {
		err       error
		reason    string
		attempted bool
	}{
		{context.DeadlineExceeded, ReasonSendFailed, true}, // unknown outcome → failed, never deferred
		{errors.New("meta 500"), ReasonSendFailed, true},
		{ErrNotConnected, ReasonNotConnected, false},
		{fmt.Errorf("x: %w", ErrTemplateUnavailable), ReasonTemplateUnavailable, false},
		{fmt.Errorf("x: %w", ErrBadPayload), ReasonBadPayload, false},
	}
	for _, c := range cases {
		h := newHarness(reminder("r1"))
		h.sender.err = c.err
		h.w.Tick(context.Background())
		if m := h.only(t, "r1"); m.kind != "failed" || m.reason != c.reason || m.attempted != c.attempted {
			t.Fatalf("%v: mark = %+v, want failed/%s attempted=%v", c.err, m, c.reason, c.attempted)
		}
	}

	h := newHarness(reminder("r1"))
	h.sender.err = fmt.Errorf("%w: db down", ErrTemplateLookup)
	h.w.Tick(context.Background())
	if m := h.only(t, "r1"); m.kind != "deferred" || m.reason != ReasonCheckFailed || m.attempted {
		t.Fatalf("template lookup error mark = %+v, want deferred check_failed", m)
	}
}

func TestLookupErrorDefersWithoutAttempt(t *testing.T) {
	for _, check := range []string{"entitlement", "consent", "phone", "opt_out", "subject", "dedupe", "send_window"} {
		t.Run(check, func(t *testing.T) {
			msg := reminder("r1")
			msg.SubjectID, msg.DedupeKey = "pet1", "k"
			h := newHarness(msg)
			h.env.failCheck = check
			h.w.Tick(context.Background())
			m := h.only(t, "r1")
			if m.kind != "deferred" || m.attempted || m.reason != ReasonCheckFailed || !m.until.Equal(noon.Add(CheckRetryAfter)) {
				t.Fatalf("mark = %+v", m)
			}
			if len(h.sender.sent) != 0 {
				t.Fatal("sent despite a failed check")
			}
		})
	}
}

func TestPanicsStillMarkEveryRowExactlyOnce(t *testing.T) {
	// A panicking check fails that row (never retried) and the batch continues.
	h := newHarness(reminder("r1"), reminder("r2"))
	h.env.panicCheck = "consent"
	h.w.Tick(context.Background())
	for _, id := range []string{"r1", "r2"} {
		if m := h.only(t, id); m.kind != "failed" || m.reason != ReasonInternal {
			t.Fatalf("%s mark = %+v", id, m)
		}
	}

	// A panicking sender: same.
	h = newHarness(reminder("r1"))
	h.sender.pan = true
	h.w.Tick(context.Background())
	if m := h.only(t, "r1"); m.kind != "failed" || m.reason != ReasonInternal {
		t.Fatalf("sender panic mark = %+v", m)
	}

	// A panicking Mark is contained; later rows are still processed.
	h = newHarness(reminder("r1"), reminder("r2"))
	h.store.panicOn = "r1"
	h.w.Tick(context.Background())
	if len(h.store.marks["r1"]) != 0 {
		t.Fatal("r1 mark should have panicked")
	}
	if m := h.only(t, "r2"); m.kind != "sent" {
		t.Fatalf("r2 mark = %+v", m)
	}
}

type senderFunc func(ctx context.Context, o Outgoing) (string, error)

func (f senderFunc) Send(ctx context.Context, o Outgoing) (string, error) { return f(ctx, o) }

func TestMixedBatchExactlyOneMarkPerRow(t *testing.T) {
	var rows []Message
	for i := 0; i < 8; i++ {
		rows = append(rows, reminder(fmt.Sprintf("r%d", i)))
	}
	rows[1].CustomerProfileID = "p-unknown"    // no consent → cancelled
	rows[2].Vertical = ""                      // not a mode this worker sends → cancelled
	rows[3].SubjectID = "gone"                 // inactive → cancelled
	rows[4].DedupeKey = "dup"                  // recent duplicate → cancelled
	rows[5].Category = consent.CategoryReceipt // receipt → sent
	rows[6].TemplateKey = "missing"            // sender error → failed
	h := newHarness(rows...)
	h.env.inactive["gone"] = true
	h.env.recent["p1|dup"] = true
	h.w.sender = senderFunc(func(ctx context.Context, o Outgoing) (string, error) {
		if o.TemplateKey == "missing" {
			return "", ErrTemplateUnavailable
		}
		return h.sender.Send(ctx, o)
	})
	h.w.Tick(context.Background())
	for _, r := range rows {
		h.only(t, r.ID)
	}
	if len(h.sender.sent) != 3 || h.quota.recorded != 3 { // r0, r5, r7
		t.Fatalf("sent %d / recorded %d, want 3/3", len(h.sender.sent), h.quota.recorded)
	}
	if h.env.entitledHits != 1 { // cached per workspace + mode per tick
		t.Fatalf("entitlement lookups = %d, want 1", h.env.entitledHits)
	}
}

// A pet workspace whose pet shop service is not live (never granted, or lapsed)
// never sends — receipts included — and the row is cancelled before Meta is called.
func TestTickCancelsWhenServiceNotLive(t *testing.T) {
	h := newHarness(reminder("r1"), receipt("r2"))
	h.env.notEntitled = map[string]bool{wsPet: true}
	h.w.Tick(context.Background())
	for _, id := range []string{"r1", "r2"} {
		if m := h.only(t, id); m.kind != "cancelled" || m.reason != ReasonNotEntitled || m.attempted {
			t.Fatalf("%s mark = %+v, want cancelled/%s", id, m, ReasonNotEntitled)
		}
	}
	if len(h.sender.sent) != 0 || h.quota.checked != 0 {
		t.Fatalf("sent %d / quota checks %d, want 0/0", len(h.sender.sent), h.quota.checked)
	}
}

// A receipt that couldn't go out within ReceiptMaxAge is dropped, never sent
// late — before any read; reminders keep the quota rule (7 days).
func TestTickCancelsStaleReceipt(t *testing.T) {
	old := receipt("r1")
	old.CreatedAt = noon.Add(-ReceiptMaxAge - time.Minute)
	fresh := receipt("r2")
	fresh.CreatedAt = noon.Add(-ReceiptMaxAge + time.Minute)
	oldReminder := reminder("r3")
	oldReminder.CreatedAt = noon.Add(-ReceiptMaxAge - time.Minute)
	h := newHarness(old, fresh, oldReminder)
	h.w.Tick(context.Background())
	if m := h.only(t, "r1"); m.kind != "cancelled" || m.reason != ReasonReceiptStale || m.attempted {
		t.Fatalf("stale receipt = %+v", m)
	}
	for _, id := range []string{"r2", "r3"} {
		if m := h.only(t, id); m.kind != "sent" {
			t.Fatalf("%s = %+v, want sent", id, m)
		}
	}
}

// A receipt whose bill was undone or cancelled (by any path — Undo, Orders) is
// cancelled at send time as bill_voided; other rows go out.
func TestTickCancelsVoidedReceipt(t *testing.T) {
	h := newHarness(receipt("r1"), receipt("r2"))
	h.env.voided = map[string]bool{"r1": true}
	h.w.Tick(context.Background())
	if m := h.only(t, "r1"); m.kind != "cancelled" || m.reason != ReasonBillVoided || m.attempted {
		t.Fatalf("voided receipt = %+v", m)
	}
	if m := h.only(t, "r2"); m.kind != "sent" {
		t.Fatalf("r2 = %+v, want sent", m)
	}
	if len(h.sender.sent) != 1 {
		t.Fatalf("sent %d, want 1", len(h.sender.sent))
	}
}

// A retry that would land past a receipt's MaxAge drops it now with the reason
// (quota blocked: cancelled, not attempted; Meta 131049: failed, attempt counted)
// instead of parking it "delayed" until it goes stale. Reminders still defer.
func TestReceiptRetryPastMaxAgeDropsNow(t *testing.T) {
	h := newHarness(receipt("q"), reminder("rq"))
	h.quota.err = errors.New("limit reached")
	h.w.Tick(context.Background())
	if m := h.only(t, "q"); m.kind != "cancelled" || m.reason != ReasonQuotaBlocked || m.attempted {
		t.Fatalf("quota-blocked receipt = %+v, want cancelled now", m)
	}
	if m := h.only(t, "rq"); m.kind != "deferred" || m.reason != ReasonQuotaBlocked {
		t.Fatalf("quota-blocked reminder = %+v, want deferred", m)
	}

	h = newHarness(receipt("p"))
	h.sender.err = fmt.Errorf("%w: boom", ErrPerUserLimit)
	h.w.Tick(context.Background())
	if m := h.only(t, "p"); m.kind != "failed" || m.reason != ReasonPerUserLimit || !m.attempted {
		t.Fatalf("131049 receipt = %+v, want failed now (attempted)", m)
	}

	// A short retry that still lands inside MaxAge is kept (check failed: 15 min).
	h = newHarness(receipt("c"))
	h.env.failCheck = "consent"
	h.w.Tick(context.Background())
	if m := h.only(t, "c"); m.kind != "deferred" || m.reason != ReasonCheckFailed {
		t.Fatalf("check-failed receipt = %+v, want deferred", m)
	}
	if got := NoRetryCategories(PerUserLimitRetry); len(got) != 1 || got[0] != consent.CategoryReceipt {
		t.Fatalf("no-retry categories = %v", got)
	}
	if got := NoRetryCategories(time.Minute); got == nil || len(got) != 0 {
		t.Fatalf("no-retry categories for a short retry = %#v, want an empty non-nil slice", got)
	}
}

func TestTickBudgetDefersRemainingRows(t *testing.T) {
	h := newHarness(reminder("r1"), reminder("r2"))
	calls := 0
	h.w.now = func() time.Time {
		calls++
		if calls <= 3 { // tick start, r1 budget check, r1 checks
			return noon
		}
		return noon.Add(TickBudget + time.Second)
	}
	h.w.Tick(context.Background())
	if m := h.only(t, "r1"); m.kind != "sent" {
		t.Fatalf("r1 = %+v", m)
	}
	if m := h.only(t, "r2"); m.kind != "deferred" || m.reason != ReasonTickBudget || m.attempted {
		t.Fatalf("r2 = %+v", m)
	}
	if len(h.sender.sent) != 1 {
		t.Fatalf("sent %d, want 1", len(h.sender.sent))
	}
}

func TestCancelledContextDefersUnsentRows(t *testing.T) {
	h := newHarness(reminder("r1"))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	h.w.Tick(ctx)
	if m := h.only(t, "r1"); m.kind != "deferred" || m.reason != ReasonTickBudget {
		t.Fatalf("mark = %+v", m)
	}
}

func TestClaimErrorMarksNothing(t *testing.T) {
	h := newHarness(reminder("r1"))
	h.store.claimErr = errors.New("db down")
	h.w.Tick(context.Background())
	if len(h.store.marks) != 0 || len(h.sender.sent) != 0 {
		t.Fatal("nothing should happen when the claim fails")
	}
}

func TestIsPerUserLimitReason(t *testing.T) {
	for _, s := range []string{"(#131049) This message was not delivered to maintain healthy ecosystem engagement.",
		"This message was not delivered to maintain Healthy Ecosystem Engagement"} {
		if !IsPerUserLimitReason(s) {
			t.Errorf("%q not detected", s)
		}
	}
	if IsPerUserLimitReason("(#131026) Message undeliverable") {
		t.Error("131026 is not the per-user limit")
	}
}

// The worker sends a row by its own mode, not the workspace's active one: a Pets
// reminder of a workspace the owner switched to Products still goes out, and the
// sender is told to use the Pets number.
func TestTickSendsByTheRowsMode(t *testing.T) {
	m := reminder("r1")
	m.WorkspaceID = wsPlain // a workspace whose active mode is Products
	h := newHarness(m)
	h.w.Tick(context.Background())
	if got := h.only(t, "r1"); got.kind != "sent" {
		t.Fatalf("mark = %+v, want sent", got)
	}
	if len(h.sender.sent) != 1 || h.sender.sent[0].Vertical != "pet_shop" {
		t.Fatalf("sent %+v, want one send from the pet_shop number", h.sender.sent)
	}
}
