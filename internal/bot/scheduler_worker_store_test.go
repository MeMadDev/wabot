package bot

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/consent"
	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/products"
	"github.com/memaddev/wabot/internal/scheduler"
	"github.com/memaddev/wabot/internal/subjects"
)

// DB-gated tests for the scheduler worker's persistence (pet shop slice 1b) and
// one end-to-end worker tick against real Postgres. LOCAL test Postgres only.

// claimOne enqueues a due row for (ws, profile) and claims it to 'sending'.
func claimOne(t *testing.T, s *PostgresStore, ws, pid, category, key string) scheduler.Message {
	t.Helper()
	ctx := context.Background()
	m, err := s.EnqueueScheduled(ctx, scheduler.Message{WorkspaceID: ws, CustomerProfileID: pid,
		Kind: "refill_due", Category: category, DueAt: time.Now().Add(-time.Minute), DedupeKey: key})
	if err != nil {
		t.Fatal(err)
	}
	claimed, err := s.ClaimDueScheduled(ctx, time.Now(), 500)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range claimed {
		if c.ID == m.ID {
			return c
		}
	}
	t.Fatalf("row %s not claimed", m.ID)
	return scheduler.Message{}
}

func TestSendWindowStore(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	ws, _ := verticalFixture(t, s, "919811000001")

	w, err := s.GetSendWindow(ctx, ws)
	if err != nil || w.OpenMinute != scheduler.DefaultOpenMinute || w.CloseMinute != scheduler.DefaultCloseMinute || w.ClosedDay != nil {
		t.Fatalf("default window = %+v, %v", w, err)
	}
	tue := time.Tuesday
	if err := s.SetSendWindow(ctx, ws, scheduler.SendWindow{OpenMinute: 540, CloseMinute: 1260, ClosedDay: &tue}); err != nil {
		t.Fatal(err)
	}
	w, _ = s.GetSendWindow(ctx, ws)
	if w.OpenMinute != 540 || w.CloseMinute != 1260 || w.ClosedDay == nil || *w.ClosedDay != time.Tuesday {
		t.Fatalf("saved window = %+v", w)
	}
	if err := s.SetSendWindow(ctx, ws, scheduler.SendWindow{OpenMinute: 600, CloseMinute: 1200}); err != nil {
		t.Fatal(err)
	}
	if w, _ = s.GetSendWindow(ctx, ws); w.ClosedDay != nil {
		t.Fatalf("closed day not cleared: %+v", w)
	}
	if err := s.SetSendWindow(ctx, ws, scheduler.SendWindow{OpenMinute: 1200, CloseMinute: 600}); !errors.Is(err, scheduler.ErrInvalidWindow) {
		t.Fatalf("inverted window err = %v", err)
	}
	if err := s.SetSendWindow(ctx, "00000000-0000-0000-0000-000000000000", scheduler.DefaultSendWindow()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown workspace err = %v", err)
	}
}

func TestMarkScheduledCancelledAndSentRecently(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	ws, pid := verticalFixture(t, s, "919811000002")

	m := claimOne(t, s, ws, pid, consent.CategoryReminders, "k-cancel")
	if err := s.MarkScheduledCancelled(ctx, ws, m.ID, scheduler.ReasonOptedOut); err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetScheduled(ctx, ws, m.ID)
	if got.Status != scheduler.StatusCancelled || got.LastError != scheduler.ReasonOptedOut || got.Attempts != 0 {
		t.Fatalf("cancelled row = %+v", got)
	}
	if err := s.MarkScheduledCancelled(ctx, ws, m.ID, "again"); !errors.Is(err, scheduler.ErrNotFound) {
		t.Fatalf("second cancel err = %v, want ErrNotFound (not sending)", err)
	}

	since := time.Now().Add(-time.Hour)
	if dup, err := s.SentScheduledRecently(ctx, ws, pid, "k-sent", since); err != nil || dup {
		t.Fatalf("before send: %v %v", dup, err)
	}
	m = claimOne(t, s, ws, pid, consent.CategoryReminders, "k-sent")
	if err := s.MarkScheduledSent(ctx, ws, m.ID, "wamid.recent"); err != nil {
		t.Fatal(err)
	}
	if dup, _ := s.SentScheduledRecently(ctx, ws, pid, "k-sent", since); !dup {
		t.Fatal("sent row not seen as recent")
	}
	if dup, _ := s.SentScheduledRecently(ctx, ws, pid, "k-sent", time.Now().Add(time.Minute)); dup {
		t.Fatal("window bound ignored")
	}
	other, err := s.ResolveProfile(ws, "919811000012", "", "Other", "whatsapp")
	if err != nil {
		t.Fatal(err)
	}
	if dup, _ := s.SentScheduledRecently(ctx, ws, other.ID, "k-sent", since); dup {
		t.Fatal("another customer's send counted as a duplicate")
	}
}

func TestRecordScheduledFailure(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	ws, pid := verticalFixture(t, s, "919811000003")
	const limit = "(#131049) This message was not delivered to maintain healthy ecosystem engagement."

	if ok, err := s.RecordScheduledFailure(ctx, "wamid.unknown", limit); err != nil || ok {
		t.Fatalf("unknown wamid: %v %v", ok, err)
	}

	// First 131049 → deferred 24 h, wamid cleared; the attempt stays counted.
	m := claimOne(t, s, ws, pid, consent.CategoryReminders, "k-131049")
	if err := s.MarkScheduledSent(ctx, ws, m.ID, "wamid.a"); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.RecordScheduledFailure(ctx, "wamid.a", limit); err != nil || !ok {
		t.Fatalf("first failure: %v %v", ok, err)
	}
	got, _ := s.GetScheduled(ctx, ws, m.ID)
	if got.Status != scheduler.StatusDeferred || got.WAMessageID != "" || got.Attempts != 1 ||
		got.LastError != scheduler.ReasonPerUserLimit || got.DueAt.Before(time.Now().Add(23*time.Hour)) {
		t.Fatalf("after first 131049 = %+v", got)
	}

	// Retry (forced due now) is sent again; a second 131049 → failed for good.
	if _, err := s.pool.Exec(ctx, `update scheduled_messages set due_at=now() - interval '1 minute' where id=$1`, m.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ClaimDueScheduled(ctx, time.Now(), 500); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkScheduledSent(ctx, ws, m.ID, "wamid.b"); err != nil {
		t.Fatal(err)
	}
	_, _ = s.RecordScheduledFailure(ctx, "wamid.b", limit)
	got, _ = s.GetScheduled(ctx, ws, m.ID)
	if got.Status != scheduler.StatusFailed || got.LastError != scheduler.ReasonPerUserLimitTwice {
		t.Fatalf("after second 131049 = %+v", got)
	}

	// Any other delivery failure → failed, no retry.
	m = claimOne(t, s, ws, pid, consent.CategoryReminders, "")
	_ = s.MarkScheduledSent(ctx, ws, m.ID, "wamid.c")
	_, _ = s.RecordScheduledFailure(ctx, "wamid.c", "(#131026) Message undeliverable")
	if got, _ = s.GetScheduled(ctx, ws, m.ID); got.Status != scheduler.StatusFailed || got.LastError != scheduler.ReasonDeliveryFailed {
		t.Fatalf("other failure = %+v", got)
	}

	// A newer open row with the same dedupe key wins: the 131049 row fails instead
	// of re-opening (which would also violate the open-dedupe unique index).
	m = claimOne(t, s, ws, pid, consent.CategoryReminders, "k-replaced")
	_ = s.MarkScheduledSent(ctx, ws, m.ID, "wamid.d")
	if _, err := s.EnqueueScheduled(ctx, scheduler.Message{WorkspaceID: ws, CustomerProfileID: pid,
		Kind: "refill_due", Category: consent.CategoryReminders, DueAt: time.Now().Add(time.Hour), DedupeKey: "k-replaced"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RecordScheduledFailure(ctx, "wamid.d", limit); err != nil {
		t.Fatal(err)
	}
	if got, _ = s.GetScheduled(ctx, ws, m.ID); got.Status != scheduler.StatusFailed {
		t.Fatalf("superseded 131049 row = %+v, want failed", got)
	}
}

func TestRevokeOnWhatsAppOptOut(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()

	// A STOP to a Products-mode number: a no-op for reminders, no consent row
	// written, even in a Pets workspace.
	ws, pid := verticalFixture(t, s, "919811000005")
	if err := s.SetWorkspaceVertical(ctx, ws, VerticalPetShop); err != nil {
		t.Fatal(err)
	}
	if n, err := s.RevokeOnWhatsAppOptOut(ctx, ws, VerticalNone, "919811000005"); err != nil || n != 0 {
		t.Fatalf("products-number STOP: %d %v", n, err)
	}
	if _, found, _ := s.GetConsent(ctx, ws, pid, consent.CategoryReminders); found {
		t.Fatal("consent row written for a STOP to a Products number")
	}
	if n, err := s.RevokeOnWhatsAppOptOut(ctx, ws, VerticalPetShop, "919999999999"); err != nil || n != 0 {
		t.Fatalf("unknown phone: %d %v", n, err)
	}
	if _, _, err := s.SetConsent(ctx, consent.Consent{WorkspaceID: ws, CustomerProfileID: pid,
		Category: consent.CategoryReminders, Status: consent.StatusGranted, Source: consent.SourceCustomerTap}); err != nil {
		t.Fatal(err)
	}
	for _, cat := range []string{consent.CategoryReminders, consent.CategoryReceipt} {
		if _, err := s.EnqueueScheduled(ctx, scheduler.Message{WorkspaceID: ws, CustomerProfileID: pid,
			Kind: "k", Category: cat, DueAt: time.Now().Add(time.Hour)}); err != nil {
			t.Fatal(err)
		}
	}
	n, err := s.RevokeOnWhatsAppOptOut(ctx, ws, VerticalPetShop, "919811000005")
	if err != nil || n != 2 {
		t.Fatalf("revoke: %d %v, want 2 cancelled", n, err)
	}
	c, _, _ := s.GetConsent(ctx, ws, pid, consent.CategoryReminders)
	if c.Status != consent.StatusRevoked || c.Source != consent.SourceStopKeyword {
		t.Fatalf("consent = %+v", c)
	}
	if _, found, _ := s.GetConsent(ctx, ws, pid, consent.CategoryWhatsApp); found {
		t.Fatal("a workspace-wide whatsapp revoke was written; a STOP is per mode now")
	}
	rows, _ := s.ListScheduledByCustomer(ctx, ws, pid, 10)
	for _, r := range rows {
		if r.Status != scheduler.StatusCancelled {
			t.Fatalf("row still open after opt-out: %+v", r)
		}
	}
	// Idempotent: a second STOP is fine.
	if _, err := s.RevokeOnWhatsAppOptOut(ctx, ws, VerticalPetShop, "919811000005"); err != nil {
		t.Fatal(err)
	}

	// The receiving bot's mode decides, not the workspace's: a Products-mode
	// workspace's STOP to its Pets number still cancels the Pets reminders.
	plain, plainPID := verticalFixture(t, s, "919811000004")
	if _, err := s.EnqueueScheduled(ctx, scheduler.Message{WorkspaceID: plain, CustomerProfileID: plainPID,
		Kind: "k", Category: consent.CategoryReminders, DueAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if n, err := s.RevokeOnWhatsAppOptOut(ctx, plain, VerticalPetShop, "919811000004"); err != nil || n != 1 {
		t.Fatalf("products-mode workspace, Pets number: %d %v, want 1 cancelled", n, err)
	}
}

type recordingSender struct{ to, modes []string }

func (r *recordingSender) Send(_ context.Context, o scheduler.Outgoing) (string, error) {
	r.to = append(r.to, o.To)
	r.modes = append(r.modes, o.Vertical)
	return "wamid.e2e", nil
}

type openQuota struct{ n int }

func (q *openQuota) CheckWhatsAppSend(string, int) error { return nil }
func (q *openQuota) RecordWhatsAppSends(_ string, n int) { q.n += n }

// One real tick: a consented reminder in a pet workspace is sent (even after the
// owner switched to Products); one for an opted-out customer and one in a
// workspace without the pet service are cancelled.
func TestWorkerTickEndToEnd(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()

	ws, pid := verticalFixture(t, s, "919811000006")
	if err := s.SetWorkspaceVertical(ctx, ws, VerticalPetShop); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSendWindow(ctx, ws, scheduler.SendWindow{OpenMinute: 0, CloseMinute: 1440}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetEntitlement(ws, products.Entitlement{SKU: products.PetShop, State: products.StateActive}); err != nil {
		t.Fatal(err)
	}
	stopped, err := s.ResolveProfile(ws, "919811000007", "", "Ravi", "whatsapp")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{pid, stopped.ID} {
		if _, _, err := s.SetConsent(ctx, consent.Consent{WorkspaceID: ws, CustomerProfileID: p,
			Category: consent.CategoryReminders, Status: consent.StatusGranted, Source: consent.SourceCustomerTap}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.UpsertMarketingContact(ws, VerticalPetShop, marketing.Contact{Phone: "919811000007", Name: "Ravi",
		OptInStatus: marketing.OptedOut, OptInSource: marketing.SourceWhatsApp}); err != nil { // legacy all-mode STOP
		t.Fatal(err)
	}
	plain, plainPID := verticalFixture(t, s, "919811000008")
	if _, _, err := s.SetConsent(ctx, consent.Consent{WorkspaceID: plain, CustomerProfileID: plainPID,
		Category: consent.CategoryReminders, Status: consent.StatusGranted, Source: consent.SourceCustomerTap}); err != nil {
		t.Fatal(err)
	}

	enqueue := func(ws, pid string) string {
		m, err := s.EnqueueScheduled(ctx, scheduler.Message{WorkspaceID: ws, CustomerProfileID: pid,
			Kind: "refill_due", Category: consent.CategoryReminders, TemplateKey: "pet_refill_due",
			DueAt: time.Now().Add(-time.Minute)})
		if err != nil {
			t.Fatal(err)
		}
		return m.ID
	}
	okID, stopID, plainID := enqueue(ws, pid), enqueue(ws, stopped.ID), enqueue(plain, plainPID)
	// The owner switches to Products before the tick: the Pets rows still go out
	// (the worker reads each row's own mode, never the active one).
	if err := s.SetWorkspaceVertical(ctx, ws, VerticalNone); err != nil {
		t.Fatal(err)
	}

	sender, quota := &recordingSender{}, &openQuota{}
	w := scheduler.NewWorker(s, NewSchedulerEnv(s), quota, sender,
		slog.New(slog.NewTextHandler(io.Discard, nil)), VerticalPetShop)
	w.Tick(ctx)

	check := func(ws, id string, want scheduler.Status, reason string) {
		t.Helper()
		got, err := s.GetScheduled(ctx, ws, id)
		if err != nil || got.Status != want || got.LastError != reason {
			t.Fatalf("row %s = %+v (%v), want %s/%q", id, got, err, want, reason)
		}
	}
	check(ws, okID, scheduler.StatusSent, "")
	check(ws, stopID, scheduler.StatusCancelled, scheduler.ReasonOptedOut)
	check(plain, plainID, scheduler.StatusCancelled, scheduler.ReasonNotEntitled)
	if len(sender.to) != 1 || sender.to[0] != "919811000006" || quota.n != 1 {
		t.Fatalf("sent to %v, quota %d", sender.to, quota.n)
	}
	if sender.modes[0] != VerticalPetShop {
		t.Fatalf("sent with mode %q, want the row's own pet_shop", sender.modes[0])
	}
}

// Dedupe is per customer: the same key for two customers keeps two open rows, and
// an enqueue for one never overwrites the other's.
func TestScheduledDedupeIsPerCustomer(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	ws, p1 := verticalFixture(t, s, "919811000020")
	p2, err := s.ResolveProfile(ws, "919811000021", "", "Ravi", "whatsapp")
	if err != nil {
		t.Fatal(err)
	}
	due := time.Now().Add(time.Hour)
	enqueue := func(pid, payload string) scheduler.Message {
		m, err := s.EnqueueScheduled(ctx, scheduler.Message{WorkspaceID: ws, CustomerProfileID: pid, Kind: "refill_due",
			Category: consent.CategoryReminders, DueAt: due, DedupeKey: "refill:food", Payload: []byte(payload)})
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	a := enqueue(p1, `{"who":"p1"}`)
	b := enqueue(p2.ID, `{"who":"p2"}`)
	if a.ID == b.ID {
		t.Fatal("customer 2's enqueue overwrote customer 1's reminder")
	}
	a2 := enqueue(p1, `{"who":"p1-again"}`)
	if a2.ID != a.ID {
		t.Fatal("same customer + key did not replace in place")
	}
	if got, _ := s.GetScheduled(ctx, ws, b.ID); got.CustomerProfileID != p2.ID || string(got.Payload) != `{"who": "p2"}` {
		t.Fatalf("customer 2's row changed: %+v", got)
	}
}

// Deferring a claimed row whose key a newer open row (same customer) now holds
// cancels it as superseded instead of violating the open-dedupe index.
func TestMarkDeferredSuperseded(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	ws, pid := verticalFixture(t, s, "919811000022")
	a := claimOne(t, s, ws, pid, consent.CategoryReminders, "k-sup")
	b, err := s.EnqueueScheduled(ctx, scheduler.Message{WorkspaceID: ws, CustomerProfileID: pid, Kind: "refill_due",
		Category: consent.CategoryReminders, DueAt: time.Now().Add(time.Hour), DedupeKey: "k-sup"})
	if err != nil || b.ID == a.ID {
		t.Fatalf("enqueue B: %+v %v", b, err)
	}
	if err := s.MarkScheduledDeferred(ctx, ws, a.ID, time.Now().Add(time.Hour), scheduler.ReasonOutsideWindow, false); err != nil {
		t.Fatalf("defer A: %v", err)
	}
	if got, _ := s.GetScheduled(ctx, ws, a.ID); got.Status != scheduler.StatusCancelled || got.LastError != scheduler.ReasonSuperseded {
		t.Fatalf("A = %+v, want cancelled/superseded", got)
	}
	if got, _ := s.GetScheduled(ctx, ws, b.ID); got.Status != scheduler.StatusPending {
		t.Fatalf("B = %+v, want pending", got)
	}

	// Without a competitor the defer re-opens the row; attempts follow the flag.
	c := claimOne(t, s, ws, pid, consent.CategoryReminders, "k-alone")
	if err := s.MarkScheduledDeferred(ctx, ws, c.ID, time.Now().Add(time.Hour), scheduler.ReasonOutsideWindow, false); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetScheduled(ctx, ws, c.ID); got.Status != scheduler.StatusDeferred || got.Attempts != 0 {
		t.Fatalf("C = %+v, want deferred with 0 attempts", got)
	}
}

// Only real Meta calls count as attempts.
func TestMarkFailedAttemptFlag(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	ws, pid := verticalFixture(t, s, "919811000023")
	m := claimOne(t, s, ws, pid, consent.CategoryReminders, "")
	if err := s.MarkScheduledFailed(ctx, ws, m.ID, scheduler.ReasonQuotaBlocked, false); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetScheduled(ctx, ws, m.ID); got.Status != scheduler.StatusFailed || got.Attempts != 0 {
		t.Fatalf("pre-send failure = %+v, want 0 attempts", got)
	}
	m = claimOne(t, s, ws, pid, consent.CategoryReminders, "")
	_ = s.MarkScheduledFailed(ctx, ws, m.ID, scheduler.ReasonSendFailed, true)
	if got, _ := s.GetScheduled(ctx, ws, m.ID); got.Attempts != 1 {
		t.Fatalf("send failure = %+v, want 1 attempt", got)
	}
}

// Merging two profiles that each hold an open row with the same key keeps the
// kept profile's row and cancels the merged one (per-customer dedupe would
// otherwise make the merge fail).
func TestMergeProfilesResolvesDedupeCollision(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	const keepPhone, mergePhone = "919811000024", "919811000025"
	ws, keepID := verticalFixture(t, s, keepPhone)
	mp, err := s.ResolveProfile(ws, mergePhone, "", "Old", "whatsapp")
	if err != nil {
		t.Fatal(err)
	}
	pet, err := s.CreateSubject(ctx, ws, subjects.Subject{CustomerProfileID: mp.ID, Name: "Bruno"})
	if err != nil {
		t.Fatal(err)
	}
	due := time.Now().Add(time.Hour)
	kept, err := s.EnqueueScheduled(ctx, scheduler.Message{WorkspaceID: ws, CustomerProfileID: keepID,
		Kind: "refill_due", Category: consent.CategoryReminders, DueAt: due, DedupeKey: "both"})
	if err != nil {
		t.Fatal(err)
	}
	merged, err := s.EnqueueScheduled(ctx, scheduler.Message{WorkspaceID: ws, CustomerProfileID: mp.ID, SubjectID: pet.ID,
		Kind: "refill_due", Category: consent.CategoryReminders, DueAt: due, DedupeKey: "both"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.MergeProfiles(ws, keepPhone, mergePhone); err != nil {
		t.Fatalf("merge: %v", err)
	}
	if got, _ := s.GetScheduled(ctx, ws, kept.ID); got.Status != scheduler.StatusPending {
		t.Fatalf("kept row = %+v", got)
	}
	got, _ := s.GetScheduled(ctx, ws, merged.ID)
	if got.Status != scheduler.StatusCancelled || got.LastError != scheduler.ReasonSuperseded || got.CustomerProfileID != keepID {
		t.Fatalf("merged row = %+v, want cancelled/superseded on the kept profile", got)
	}
}
