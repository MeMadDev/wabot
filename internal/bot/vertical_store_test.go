package bot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/consent"
	"github.com/memaddev/wabot/internal/products"
	"github.com/memaddev/wabot/internal/scheduler"
	"github.com/memaddev/wabot/internal/subjects"
	"github.com/memaddev/wabot/internal/trial"
)

// DB-gated tests for migrations 0050/0051/0053/0054 (pet shop slice 1a). Skip
// unless DATABASE_URL points at a LOCAL test Postgres (see CLAUDE.md).

// verticalFixture: a fresh workspace + one customer profile (cleaned up by cascade).
func verticalFixture(t *testing.T, s *PostgresStore, phone string) (wsID, profileID string) {
	t.Helper()
	ws, _ := knowledgeWorkspace(t, s, "pets")
	p, err := s.ResolveProfile(ws, phone, "", "Asha", "whatsapp")
	if err != nil {
		t.Fatal(err)
	}
	return ws, p.ID
}

func TestVerticalMigrationsIdempotent(t *testing.T) {
	s := knowledgeTestStore(t) // Migrate() already ran (from empty when the DB is fresh)
	ctx := context.Background()
	for _, tbl := range []string{"subjects", "scheduled_messages", "contact_consents", "trial_requests"} {
		var ok bool
		if err := s.pool.QueryRow(ctx, `select to_regclass($1) is not null`, tbl).Scan(&ok); err != nil || !ok {
			t.Fatalf("table %s missing (err=%v)", tbl, err)
		}
	}
	// Re-running every migration file is a no-op (idempotent).
	if _, err := s.pool.Exec(ctx, `delete from schema_migrations where name >= '0050'`); err != nil {
		t.Fatal(err)
	}
	if err := s.Migrate(ctx); err != nil {
		t.Fatalf("re-run of 0050+ not idempotent: %v", err)
	}
}

func TestWorkspaceVertical(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	ws, _ := verticalFixture(t, s, "919800000001")
	if w, err := s.GetWorkspace(ws); err != nil || w.Vertical != VerticalNone {
		t.Fatalf("default vertical = %q, %v; want none", w.Vertical, err)
	}
	if err := s.SetWorkspaceVertical(ctx, ws, VerticalPetShop); err != nil {
		t.Fatal(err)
	}
	w, _ := s.GetWorkspace(ws)
	if w.Vertical != VerticalPetShop {
		t.Fatalf("vertical = %q", w.Vertical)
	}
	// UpdateWorkspace never writes the vertical.
	w.Vertical = VerticalNone
	if _, err := s.UpdateWorkspace(w); err != nil {
		t.Fatal(err)
	}
	if w2, _ := s.GetWorkspace(ws); w2.Vertical != VerticalPetShop {
		t.Fatalf("UpdateWorkspace changed vertical to %q", w2.Vertical)
	}
	if !IsKnownVertical(VerticalPetShop) || IsKnownVertical("clinic") {
		t.Fatal("IsKnownVertical")
	}
	if err := s.SetWorkspaceVertical(ctx, ws, "petshop"); !errors.Is(err, ErrUnknownVertical) {
		t.Fatalf("typo vertical err = %v", err)
	}
	// The DB check backs the Go allow-list.
	if _, err := s.pool.Exec(ctx, `update workspaces set vertical='petshop' where id=$1`, ws); err == nil {
		t.Fatal("db accepted unknown vertical")
	}
	if err := s.SetWorkspaceVertical(ctx, "00000000-0000-0000-0000-000000000000", ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing workspace err = %v", err)
	}
}

// AdoptWorkspaceVertical (self-serve "turn on pet mode"): set-if-empty, and only
// with no Products-mode data (founder ruling 2026-12-10).
func TestAdoptWorkspaceVertical(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	ws, _ := verticalFixture(t, s, "919800000009")
	for _, v := range []string{VerticalNone, "petshop", "clinic"} {
		if _, err := s.AdoptWorkspaceVertical(ctx, ws, v); !errors.Is(err, ErrUnknownVertical) {
			t.Errorf("adopt %q err = %v, want ErrUnknownVertical", v, err)
		}
	}
	for _, id := range []string{"00000000-0000-0000-0000-000000000000", "not-a-uuid"} {
		if _, err := s.AdoptWorkspaceVertical(ctx, id, VerticalPetShop); !errors.Is(err, ErrNotFound) {
			t.Errorf("adopt on workspace %q err = %v, want ErrNotFound", id, err)
		}
	}
	// The fixture's Products-mode bot is Products data: only the admin may switch.
	if got, err := s.AdoptWorkspaceVertical(ctx, ws, VerticalPetShop); !errors.Is(err, ErrHasProductsData) || got != "" {
		t.Fatalf("adopt with a Products bot = %q, %v, want ErrHasProductsData", got, err)
	}
	if w, _ := s.GetWorkspace(ws); w.Vertical != VerticalNone {
		t.Fatalf("a refused adopt stored %q", w.Vertical)
	}
	if _, err := s.pool.Exec(ctx, `update bots set vertical=$2 where workspace_id=$1`, ws, VerticalPetShop); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ { // '' → pet_shop, then a no-op
		if got, err := s.AdoptWorkspaceVertical(ctx, ws, VerticalPetShop); err != nil || got != VerticalPetShop {
			t.Fatalf("adopt #%d = %q, %v", i+1, got, err)
		}
		if w, _ := s.GetWorkspace(ws); w.Vertical != VerticalPetShop {
			t.Fatalf("adopt #%d stored %q", i+1, w.Vertical)
		}
	}
}

// The admin workspace list carries the vertical so the panel can show pet mode.
func TestListAdminWorkspacesVertical(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	authUsersStandIn(t, s)
	ws, _ := verticalFixture(t, s, "919800000040")
	w, err := s.GetWorkspace(ws)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, `insert into auth.users (id, email) values ($1, 'pets@example.test') on conflict do nothing`, w.OwnerID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = s.pool.Exec(context.Background(), `delete from auth.users where id=$1`, w.OwnerID) })

	vertical := func() string {
		t.Helper()
		list, err := s.ListAdminWorkspaces(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range list {
			if d.ID == ws {
				return d.Vertical
			}
		}
		t.Fatalf("workspace %s missing from admin list", ws)
		return ""
	}
	if v := vertical(); v != VerticalNone {
		t.Fatalf("default admin vertical = %q, want none", v)
	}
	if err := s.SetWorkspaceVertical(ctx, ws, VerticalPetShop); err != nil {
		t.Fatal(err)
	}
	if v := vertical(); v != VerticalPetShop {
		t.Fatalf("admin vertical = %q, want %q", v, VerticalPetShop)
	}
	if err := s.SetWorkspaceVertical(ctx, ws, VerticalNone); err != nil {
		t.Fatal(err)
	}
	if v := vertical(); v != VerticalNone {
		t.Fatalf("cleared admin vertical = %q, want none", v)
	}
}

func TestSubjectsCRUDAndTenancy(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	ws, prof := verticalFixture(t, s, "919800000002")
	ws2, prof2 := verticalFixture(t, s, "919800000003")

	pet, err := s.CreateSubject(ctx, ws, subjects.Subject{CustomerProfileID: prof, Name: " Bruno ", Species: "dog",
		Breed: "Labrador", Birthday: "2021-03-04", Attrs: json.RawMessage(`{"weight_kg":28}`)})
	if err != nil {
		t.Fatal(err)
	}
	if pet.Name != "Bruno" || pet.Kind != "pet" || pet.Status != subjects.StatusActive || pet.Birthday != "2021-03-04" {
		t.Fatalf("created %+v", pet)
	}
	// Cross-workspace: a profile of ws2 can't get a subject in ws, and ws2 can't read ws's pet.
	if _, err := s.CreateSubject(ctx, ws, subjects.Subject{CustomerProfileID: prof2, Name: "X"}); !errors.Is(err, subjects.ErrNotFound) {
		t.Fatalf("cross-ws create err = %v", err)
	}
	if _, err := s.GetSubject(ctx, ws2, pet.ID); !errors.Is(err, subjects.ErrNotFound) {
		t.Fatalf("cross-ws get err = %v", err)
	}
	if _, err := s.GetSubject(ctx, ws, "not-a-uuid"); !errors.Is(err, subjects.ErrNotFound) {
		t.Fatalf("bad uuid err = %v", err)
	}
	if _, err := s.CreateSubject(ctx, ws, subjects.Subject{CustomerProfileID: prof, Name: "Y", Birthday: "4/3/21"}); !errors.Is(err, subjects.ErrInvalid) {
		t.Fatalf("bad birthday err = %v", err)
	}
	pet.Breed, pet.Birthday = "Golden", ""
	up, err := s.UpdateSubject(ctx, ws, pet)
	if err != nil || up.Breed != "Golden" || up.Birthday != "" {
		t.Fatalf("update = %+v, %v", up, err)
	}
	if _, err := s.UpdateSubject(ctx, ws2, pet); !errors.Is(err, subjects.ErrNotFound) {
		t.Fatalf("cross-ws update err = %v", err)
	}
	if _, err := s.CreateSubject(ctx, ws, subjects.Subject{CustomerProfileID: prof, Name: "Mitthu", Species: "bird"}); err != nil {
		t.Fatal(err)
	}
	list, err := s.ListSubjectsByProfile(ctx, ws, prof)
	if err != nil || len(list) != 2 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if err := s.DeleteSubject(ctx, ws2, pet.ID); !errors.Is(err, subjects.ErrNotFound) {
		t.Fatalf("cross-ws delete err = %v", err)
	}
	if err := s.DeleteSubject(ctx, ws, pet.ID); err != nil {
		t.Fatal(err)
	}
}

func enq(t *testing.T, s *PostgresStore, m scheduler.Message) scheduler.Message {
	t.Helper()
	out, err := s.EnqueueScheduled(context.Background(), m)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestScheduledDedupeReplacesOpen(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	ws, prof := verticalFixture(t, s, "919800000004")
	due1 := time.Now().Add(10 * 24 * time.Hour).UTC().Truncate(time.Second)
	due2 := due1.Add(5 * 24 * time.Hour)
	base := scheduler.Message{WorkspaceID: ws, CustomerProfileID: prof, Kind: "refill_due",
		Category: "reminders", TemplateKey: "pet_refill", DedupeKey: "refill:p1"}

	a := base
	a.DueAt, a.Payload = due1, json.RawMessage(`{"product":"Royal Canin 3kg"}`)
	first := enq(t, s, a)
	b := base
	b.DueAt, b.Payload = due2, json.RawMessage(`{"product":"Royal Canin 10kg"}`)
	second := enq(t, s, b)
	if second.ID != first.ID || !second.DueAt.Equal(due2) || string(second.Payload) != `{"product": "Royal Canin 10kg"}` {
		t.Fatalf("dedupe did not replace in place: first=%+v second=%+v", first, second)
	}
	// A deferred row is still open → also replaced.
	if _, err := s.pool.Exec(ctx, `update scheduled_messages set status='deferred', attempts=1 where id=$1`, first.ID); err != nil {
		t.Fatal(err)
	}
	third := enq(t, s, a)
	if third.ID != first.ID || third.Status != scheduler.StatusPending || third.Attempts != 0 {
		t.Fatalf("deferred not replaced: %+v", third)
	}
	// Once closed (cancelled), the same key opens a fresh row.
	if err := s.CancelScheduled(ctx, ws, first.ID, "test"); err != nil {
		t.Fatal(err)
	}
	fourth := enq(t, s, a)
	if fourth.ID == first.ID {
		t.Fatal("closed row was reused")
	}
	// No key = no dedupe.
	c := base
	c.DedupeKey, c.DueAt = "", due1
	if x, y := enq(t, s, c), enq(t, s, c); x.ID == y.ID {
		t.Fatal("empty dedupe key deduped")
	}
	var open int
	_ = s.pool.QueryRow(ctx, `select count(*) from scheduled_messages where workspace_id=$1 and dedupe_key='refill:p1' and status in ('pending','deferred')`, ws).Scan(&open)
	if open != 1 {
		t.Fatalf("open rows for key = %d, want 1", open)
	}
	// Validation + tenancy.
	if _, err := s.EnqueueScheduled(ctx, scheduler.Message{WorkspaceID: ws, CustomerProfileID: prof, Kind: "k", Category: "c"}); !errors.Is(err, scheduler.ErrInvalid) {
		t.Fatalf("missing due_at err = %v", err)
	}
	bad := a
	bad.Payload = json.RawMessage(`[1]`)
	if _, err := s.EnqueueScheduled(ctx, bad); !errors.Is(err, scheduler.ErrInvalid) {
		t.Fatalf("array payload err = %v", err)
	}
	ws2, _ := verticalFixture(t, s, "919800000005")
	cross := a
	cross.WorkspaceID = ws2 // prof belongs to ws
	if _, err := s.EnqueueScheduled(ctx, cross); !errors.Is(err, scheduler.ErrNotFound) {
		t.Fatalf("cross-ws enqueue err = %v", err)
	}
}

func TestScheduledConcurrentClaim(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	// Isolate from rows other tests may leave due: only count ours.
	ws, prof := verticalFixture(t, s, "919800000006")
	past := time.Now().Add(-time.Minute)
	const n = 60
	ours := map[string]bool{}
	for i := 0; i < n; i++ {
		m := enq(t, s, scheduler.Message{WorkspaceID: ws, CustomerProfileID: prof, Kind: "k",
			Category: "reminders", DueAt: past.Add(time.Duration(i) * time.Millisecond),
			DedupeKey: fmt.Sprintf("k%d", i)})
		ours[m.ID] = true
	}
	future := enq(t, s, scheduler.Message{WorkspaceID: ws, CustomerProfileID: prof, Kind: "k",
		Category: "reminders", DueAt: time.Now().Add(time.Hour)})

	var mu sync.Mutex
	seen := map[string]int{}
	var wg sync.WaitGroup
	for w := 0; w < 6; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				batch, err := s.ClaimDueScheduled(ctx, time.Now(), 7)
				if err != nil {
					t.Error(err)
					return
				}
				if len(batch) == 0 {
					return
				}
				mu.Lock()
				for i, m := range batch {
					if m.Status != scheduler.StatusSending {
						t.Errorf("claimed row status %s", m.Status)
					}
					if i > 0 && m.DueAt.Before(batch[i-1].DueAt) {
						t.Errorf("batch not oldest-due first")
					}
					seen[m.ID]++
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	for id := range ours {
		if seen[id] != 1 {
			t.Fatalf("row %s claimed %d times, want exactly 1", id, seen[id])
		}
	}
	for id, c := range seen {
		if c != 1 {
			t.Fatalf("row %s claimed %d times", id, c)
		}
	}
	if seen[future.ID] != 0 {
		t.Fatal("future row was claimed")
	}

	// Outcomes: only from 'sending'; workspace-scoped.
	var ids []string
	for id := range ours {
		ids = append(ids, id)
	}
	if err := s.MarkScheduledSent(ctx, ws, ids[0], "wamid.X"); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkScheduledSent(ctx, ws, ids[0], "wamid.X"); !errors.Is(err, scheduler.ErrNotFound) {
		t.Fatalf("double MarkSent err = %v", err)
	}
	got, _ := s.GetScheduled(ctx, ws, ids[0])
	if got.Status != scheduler.StatusSent || got.Attempts != 1 || got.WAMessageID != "wamid.X" || got.SentAt == nil {
		t.Fatalf("sent row = %+v", got)
	}
	if err := s.MarkScheduledFailed(ctx, ws, ids[1], "131026", true); err != nil {
		t.Fatal(err)
	}
	until := time.Now().Add(24 * time.Hour)
	if err := s.MarkScheduledDeferred(ctx, ws, ids[2], until, "quiet hours", false); err != nil {
		t.Fatal(err)
	}
	d, _ := s.GetScheduled(ctx, ws, ids[2])
	if d.Status != scheduler.StatusDeferred || d.Attempts != 0 {
		t.Fatalf("deferred row = %+v", d)
	}
	ws2, _ := verticalFixture(t, s, "919800000007")
	if err := s.MarkScheduledFailed(ctx, ws2, ids[3], "x", true); !errors.Is(err, scheduler.ErrNotFound) {
		t.Fatalf("cross-ws mark err = %v", err)
	}
	// Stale 'sending' rows are failed, never re-sent.
	// The updated_at trigger overrides explicit sets on UPDATE; age it with the trigger disabled.
	if _, err := s.pool.Exec(ctx, `alter table scheduled_messages disable trigger scheduled_messages_set_updated_at;
		update scheduled_messages set updated_at=now()-interval '2 hours' where id='`+ids[3]+`';
		alter table scheduled_messages enable trigger scheduled_messages_set_updated_at;`); err != nil {
		t.Fatal(err)
	}
	if n, err := s.ReapStaleScheduled(ctx, time.Hour); err != nil || n < 1 {
		t.Fatalf("reap = %d, %v", n, err)
	}
	r, _ := s.GetScheduled(ctx, ws, ids[3])
	if r.Status != scheduler.StatusFailed {
		t.Fatalf("reaped row = %+v", r)
	}
}

func TestScheduledCancelBySubjectAndStatus(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	ws, prof := verticalFixture(t, s, "919800000008")
	bruno, _ := s.CreateSubject(ctx, ws, subjects.Subject{CustomerProfileID: prof, Name: "Bruno"})
	coco, _ := s.CreateSubject(ctx, ws, subjects.Subject{CustomerProfileID: prof, Name: "Coco"})
	due := time.Now().Add(time.Hour)
	mk := func(sub, key string) scheduler.Message {
		return enq(t, s, scheduler.Message{WorkspaceID: ws, CustomerProfileID: prof, SubjectID: sub,
			Kind: "refill_due", Category: "reminders", DueAt: due, DedupeKey: key})
	}
	b1, b2, c1 := mk(bruno.ID, "b1"), mk(bruno.ID, "b2"), mk(coco.ID, "c1")
	if b1.SubjectID != bruno.ID {
		t.Fatalf("subject not stored: %+v", b1)
	}
	// Cross-workspace cancel touches nothing.
	ws2, _ := verticalFixture(t, s, "919800000009")
	if n, err := s.CancelScheduledBySubject(ctx, ws2, bruno.ID, "x"); err != nil || n != 0 {
		t.Fatalf("cross-ws cancel = %d, %v", n, err)
	}
	if n, err := s.CancelScheduledBySubject(ctx, ws, bruno.ID, "owner"); err != nil || n != 2 {
		t.Fatalf("cancel by subject = %d, %v", n, err)
	}
	for _, id := range []string{b1.ID, b2.ID} {
		if m, _ := s.GetScheduled(ctx, ws, id); m.Status != scheduler.StatusCancelled || m.LastError != "owner" {
			t.Fatalf("bruno row not cancelled: %+v", m)
		}
	}
	if m, _ := s.GetScheduled(ctx, ws, c1.ID); m.Status != scheduler.StatusPending {
		t.Fatalf("other pet affected: %+v", m)
	}
	// "In memory" cancels that pet's open reminders in the same tx; others untouched.
	mk(coco.ID, "c2")
	if n, err := s.SetSubjectStatus(ctx, ws, coco.ID, subjects.StatusInMemory); err != nil || n != 2 {
		t.Fatalf("in_memory cancelled %d, %v; want 2", n, err)
	}
	if n, err := s.SetSubjectStatus(ctx, ws, coco.ID, subjects.Status("dead")); !errors.Is(err, subjects.ErrInvalid) || n != 0 {
		t.Fatalf("bad status err = %v", err)
	}
	// A subject from another workspace can't be attached to a message.
	other, _ := s.CreateSubject(ctx, ws2, subjects.Subject{CustomerProfileID: func() string {
		p, _ := s.ResolveProfile(ws2, "919800000010", "", "", "whatsapp")
		return p.ID
	}(), Name: "Other"})
	if _, err := s.EnqueueScheduled(ctx, scheduler.Message{WorkspaceID: ws, CustomerProfileID: prof,
		SubjectID: other.ID, Kind: "k", Category: "reminders", DueAt: due}); !errors.Is(err, scheduler.ErrNotFound) {
		t.Fatalf("cross-ws subject enqueue err = %v", err)
	}
	// Cancel by customer with a category filter.
	mk("", "r1")
	enq(t, s, scheduler.Message{WorkspaceID: ws, CustomerProfileID: prof, Kind: "bill", Category: "receipt", DueAt: due})
	if n, err := s.CancelScheduledByCustomer(ctx, ws, prof, VerticalPetShop, "reminders", "STOP"); err != nil || n != 1 {
		t.Fatalf("cancel by customer(reminders) = %d, %v; want 1 (r1; coco rows already cancelled)", n, err)
	}
	if n, err := s.CancelScheduledByCustomer(ctx, ws, prof, VerticalPetShop, "", "all"); err != nil || n != 1 {
		t.Fatalf("cancel by customer(all) = %d, %v; want 1 (receipt)", n, err)
	}
	list, err := s.ListScheduledByCustomer(ctx, ws, prof, 0)
	if err != nil || len(list) == 0 {
		t.Fatalf("list = %d, %v", len(list), err)
	}
}

func TestConsentUpsert(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	ws, prof := verticalFixture(t, s, "919800000011")
	if ok, err := s.HasConsent(ctx, ws, prof, consent.CategoryReminders); err != nil || ok {
		t.Fatalf("no row must mean not granted: %v %v", ok, err)
	}
	c := consent.Consent{WorkspaceID: ws, CustomerProfileID: prof, Category: consent.CategoryReminders,
		Status: consent.StatusGranted, Source: consent.SourceCounterVerbal, CapturedBy: "staff-1"}
	first, _, err := s.SetConsent(ctx, c)
	if err != nil || first.Source != consent.SourceCounterVerbal || first.CapturedBy != "staff-1" {
		t.Fatalf("first = %+v, %v", first, err)
	}
	c.Source, c.CapturedBy = consent.SourceCustomerTap, ""
	second, _, err := s.SetConsent(ctx, c)
	if err != nil || second.Source != consent.SourceCustomerTap || second.CapturedBy != "" || second.CapturedAt.Before(first.CapturedAt) {
		t.Fatalf("upsert = %+v, %v", second, err)
	}
	if ok, _ := s.HasConsent(ctx, ws, prof, consent.CategoryReminders); !ok {
		t.Fatal("granted consent not seen")
	}
	// Revoke cancels open reminders of that category only.
	due := time.Now().Add(time.Hour)
	rem := enq(t, s, scheduler.Message{WorkspaceID: ws, CustomerProfileID: prof, Kind: "refill_due", Category: "reminders", DueAt: due})
	rec := enq(t, s, scheduler.Message{WorkspaceID: ws, CustomerProfileID: prof, Kind: "bill", Category: "receipt", DueAt: due})
	c.Status, c.Source = consent.StatusRevoked, consent.SourceStopKeyword
	_, n, err := s.SetConsent(ctx, c)
	if err != nil || n != 1 {
		t.Fatalf("revoke cancelled %d, %v; want 1", n, err)
	}
	if m, _ := s.GetScheduled(ctx, ws, rem.ID); m.Status != scheduler.StatusCancelled {
		t.Fatalf("reminder not cancelled: %+v", m)
	}
	if m, _ := s.GetScheduled(ctx, ws, rec.ID); m.Status != scheduler.StatusPending {
		t.Fatalf("receipt affected: %+v", m)
	}
	if ok, _ := s.HasConsent(ctx, ws, prof, consent.CategoryReminders); ok {
		t.Fatal("revoked consent still granted")
	}
	list, err := s.ListConsents(ctx, ws, prof)
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %+v, %v", list, err)
	}
	// Tenancy + validation.
	ws2, _ := verticalFixture(t, s, "919800000012")
	cross := c
	cross.WorkspaceID = ws2
	if _, _, err := s.SetConsent(ctx, cross); !errors.Is(err, consent.ErrNotFound) {
		t.Fatalf("cross-ws consent err = %v", err)
	}
	if _, ok, _ := s.GetConsent(ctx, ws2, prof, consent.CategoryReminders); ok {
		t.Fatal("cross-ws consent read")
	}
	bad := c
	bad.Status = "maybe"
	if _, _, err := s.SetConsent(ctx, bad); !errors.Is(err, consent.ErrInvalid) {
		t.Fatalf("bad status err = %v", err)
	}
}

func TestConsentPrecedence(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	ws, prof := verticalFixture(t, s, "919800000020")
	set := func(st consent.Status, src consent.Source) error {
		_, _, err := s.SetConsent(ctx, consent.Consent{WorkspaceID: ws, CustomerProfileID: prof,
			Category: consent.CategoryReminders, Status: st, Source: src})
		return err
	}
	if err := set(consent.StatusGranted, consent.Source("whatsapp_api")); !errors.Is(err, consent.ErrInvalid) {
		t.Fatalf("unknown source err = %v", err)
	}
	for _, rev := range []consent.Source{consent.SourceStopKeyword, consent.SourceCustomerTap} {
		if err := set(consent.StatusRevoked, rev); err != nil {
			t.Fatal(err)
		}
		// Staff / owner can't override the customer's own revoke…
		for _, src := range []consent.Source{consent.SourceCounterVerbal, consent.SourceOwner} {
			if err := set(consent.StatusGranted, src); !errors.Is(err, consent.ErrLocked) {
				t.Fatalf("%s grant over %s revoke: err = %v, want ErrLocked", src, rev, err)
			}
		}
		c, _, _ := s.GetConsent(ctx, ws, prof, consent.CategoryReminders)
		if c.Status != consent.StatusRevoked || c.Source != rev {
			t.Fatalf("locked row changed: %+v", c)
		}
		// …only the customer's own tap can.
		if err := set(consent.StatusGranted, consent.SourceCustomerTap); err != nil {
			t.Fatalf("customer re-grant: %v", err)
		}
	}
	// An owner revoke is not customer-locked: a counter grant may follow.
	if err := set(consent.StatusRevoked, consent.SourceOwner); err != nil {
		t.Fatal(err)
	}
	if err := set(consent.StatusGranted, consent.SourceCounterVerbal); err != nil {
		t.Fatalf("grant over owner revoke: %v", err)
	}
}

func TestScheduledSubjectMustBelongToCustomer(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	ws, prof1 := verticalFixture(t, s, "919800000021")
	p2, err := s.ResolveProfile(ws, "919800000022", "", "Ravi", "whatsapp")
	if err != nil {
		t.Fatal(err)
	}
	pet, err := s.CreateSubject(ctx, ws, subjects.Subject{CustomerProfileID: prof1, Name: "Bruno"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.EnqueueScheduled(ctx, scheduler.Message{WorkspaceID: ws, CustomerProfileID: p2.ID,
		SubjectID: pet.ID, Kind: "refill_due", Category: "reminders", DueAt: time.Now().Add(time.Hour)})
	if !errors.Is(err, scheduler.ErrNotFound) {
		t.Fatalf("enqueue to customer 2 about customer 1's pet: err = %v, want ErrNotFound", err)
	}
}

func TestScheduledLastErrorCapped(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	ws, prof := verticalFixture(t, s, "919800000023")
	m := enq(t, s, scheduler.Message{WorkspaceID: ws, CustomerProfileID: prof, Kind: "k",
		Category: "reminders", DueAt: time.Now().Add(-time.Second), DedupeKey: "cap"})
	// Claim just ours: other tests' due rows may exist, so claim until ours shows up.
	for i := 0; i < 50; i++ {
		got, _ := s.GetScheduled(ctx, ws, m.ID)
		if got.Status == scheduler.StatusSending {
			break
		}
		if _, err := s.ClaimDueScheduled(ctx, time.Now(), 100); err != nil {
			t.Fatal(err)
		}
	}
	long := make([]rune, 500)
	for i := range long {
		long[i] = 'é'
	}
	if err := s.MarkScheduledFailed(ctx, ws, m.ID, "131000 "+string(long), true); err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetScheduled(ctx, ws, m.ID)
	if n := len([]rune(got.LastError)); n != maxLastError {
		t.Fatalf("last_error runes = %d, want %d", n, maxLastError)
	}
}

func TestMergeProfilesCarriesVerticalRows(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	const keepPhone, mergePhone = "919800000030", "919800000031"
	ws, keepID := verticalFixture(t, s, keepPhone)
	mp, err := s.ResolveProfile(ws, mergePhone, "", "Asha (old)", "whatsapp")
	if err != nil {
		t.Fatal(err)
	}
	// Kept profile: reminders GRANTED (customer tap). Merged profile: a pet, a
	// customer REVOKE, one pet-bound + one customer-level queued message.
	if _, _, err := s.SetConsent(ctx, consent.Consent{WorkspaceID: ws, CustomerProfileID: keepID,
		Category: consent.CategoryReminders, Status: consent.StatusGranted, Source: consent.SourceCustomerTap}); err != nil {
		t.Fatal(err)
	}
	pet, err := s.CreateSubject(ctx, ws, subjects.Subject{CustomerProfileID: mp.ID, Name: "Bruno"})
	if err != nil {
		t.Fatal(err)
	}
	due := time.Now().Add(time.Hour)
	withPet := enq(t, s, scheduler.Message{WorkspaceID: ws, CustomerProfileID: mp.ID, SubjectID: pet.ID,
		Kind: "refill_due", Category: "receipt", DueAt: due, DedupeKey: "m-pet"})
	noPet := enq(t, s, scheduler.Message{WorkspaceID: ws, CustomerProfileID: mp.ID,
		Kind: "bill", Category: "receipt", DueAt: due})
	if _, _, err := s.SetConsent(ctx, consent.Consent{WorkspaceID: ws, CustomerProfileID: mp.ID,
		Category: consent.CategoryReminders, Status: consent.StatusRevoked, Source: consent.SourceStopKeyword}); err != nil {
		t.Fatal(err)
	}
	// NO ACTION FK: a profile with pets can't be deleted out from under them.
	if _, err := s.pool.Exec(ctx, `delete from customer_profiles where id=$1`, mp.ID); err == nil {
		t.Fatal("deleting a profile with pets/consents/queued messages must fail")
	}

	if _, err := s.MergeProfiles(ws, keepPhone, mergePhone); err != nil {
		t.Fatalf("merge: %v", err)
	}
	if _, err := s.GetProfileByPhone(ws, mergePhone); err == nil {
		t.Fatal("merged profile still exists")
	}
	pets, err := s.ListSubjectsByProfile(ctx, ws, keepID)
	if err != nil || len(pets) != 1 || pets[0].ID != pet.ID {
		t.Fatalf("pets on kept profile = %+v, %v", pets, err)
	}
	for _, id := range []string{withPet.ID, noPet.ID} {
		m, err := s.GetScheduled(ctx, ws, id)
		if err != nil || m.CustomerProfileID != keepID || m.Status != scheduler.StatusPending {
			t.Fatalf("queued row not carried over: %+v, %v", m, err)
		}
	}
	c, ok, err := s.GetConsent(ctx, ws, keepID, consent.CategoryReminders)
	if err != nil || !ok || c.Status != consent.StatusRevoked || c.Source != consent.SourceStopKeyword {
		t.Fatalf("revoke must win over the kept profile's grant: %+v ok=%v err=%v", c, ok, err)
	}
	// The whole workspace still deletes (NO ACTION is checked after the cascade).
	if _, err := s.pool.Exec(ctx, `delete from workspaces where id=$1`, ws); err != nil {
		t.Fatalf("workspace delete blocked: %v", err)
	}
}

// authUsersStandIn gives a local test Postgres the few auth.users columns the
// admin queries read. auth.users is Supabase-owned: a real one (it has
// encrypted_password) is never touched — the test is skipped instead.
func authUsersStandIn(t *testing.T, s *PostgresStore) {
	t.Helper()
	ctx := context.Background()
	var real bool
	if err := s.pool.QueryRow(ctx, `select exists (select 1 from information_schema.columns
		where table_schema='auth' and table_name='users' and column_name='encrypted_password')`).Scan(&real); err != nil {
		t.Fatal(err)
	}
	if real {
		t.Skip("auth.users is a real Supabase schema; this test needs a local test Postgres")
	}
	if _, err := s.pool.Exec(ctx, `create schema if not exists auth;
		create table if not exists auth.users (id uuid primary key, email text);
		alter table auth.users add column if not exists created_at timestamptz not null default now();
		alter table auth.users add column if not exists last_sign_in_at timestamptz;
		alter table auth.users add column if not exists raw_user_meta_data jsonb not null default '{}'::jsonb`); err != nil {
		t.Fatal(err)
	}
}

func TestSignupVerticalAllowList(t *testing.T) {
	for raw, want := range map[string]string{"pet_shop": VerticalPetShop, "": "", "clinic": "", "PET_SHOP": "", "<script>": ""} {
		if got := signupVertical(raw); got != want {
			t.Errorf("signupVertical(%q) = %q, want %q", raw, got, want)
		}
	}
}

// The admin users list finds pet shops: the workspace's vertical, its pet tools
// state, and a pets-site signup that has no workspace yet.
func TestListAuthUsersPetColumns(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	authUsersStandIn(t, s)
	ws, _ := verticalFixture(t, s, "919800000041")
	plain, _ := verticalFixture(t, s, "919800000042")
	owner := func(wsID string) string {
		t.Helper()
		w, err := s.GetWorkspace(wsID)
		if err != nil {
			t.Fatal(err)
		}
		return w.OwnerID
	}
	const signedUp, spoofed = "7a1f0000-0000-4000-8000-0000000000a1", "7a1f0000-0000-4000-8000-0000000000a2"
	users := map[string]string{owner(ws): `{"vertical":"pet_shop"}`, owner(plain): `{}`,
		signedUp: `{"vertical":"pet_shop"}`, spoofed: `{"vertical":"clinic"}`}
	for id, meta := range users {
		if _, err := s.pool.Exec(ctx, `insert into auth.users (id, email, raw_user_meta_data) values ($1, $2, $3::jsonb)
			on conflict (id) do update set raw_user_meta_data = excluded.raw_user_meta_data`, id, id+"@example.test", meta); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		for id := range users {
			_, _ = s.pool.Exec(context.Background(), `delete from auth.users where id=$1`, id)
		}
	})
	if err := s.SetWorkspaceVertical(ctx, ws, VerticalPetShop); err != nil {
		t.Fatal(err)
	}
	for _, e := range []products.Entitlement{{SKU: products.PetShop, State: products.StateTest},
		{SKU: products.WhatsApp, State: products.StateActive}} {
		if err := s.SetEntitlement(ws, e); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SetEntitlement(plain, products.Entitlement{SKU: products.WhatsApp, State: products.StateActive}); err != nil {
		t.Fatal(err)
	}

	list, err := s.ListAuthUsers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	type row struct{ ws, vertical, petTools, signup string }
	got := map[string]row{}
	for _, u := range list {
		if _, ok := users[u.ID]; ok {
			if _, dup := got[u.ID]; dup {
				t.Fatalf("user %s listed twice (entitlement join fan-out)", u.ID)
			}
			got[u.ID] = row{u.WorkspaceID, u.Vertical, u.PetTools, u.SignupVertical}
		}
	}
	want := map[string]row{
		owner(ws):    {ws, VerticalPetShop, string(products.StateTest), VerticalPetShop},
		owner(plain): {plain, "", "", ""},
		signedUp:     {"", "", "", VerticalPetShop},
		spoofed:      {"", "", "", ""},
	}
	for id, w := range want {
		if got[id] != w {
			t.Errorf("user %s = %+v, want %+v", id, got[id], w)
		}
	}
	for _, u := range list {
		if _, ok := users[u.ID]; ok && (u.PetTrialEndsAt != "" || u.PetRequestAt != "") {
			t.Errorf("user %s has trial facts before any trial: %+v", u.ID, u)
		}
	}

	// A free trial and an open request (next to an older, declined one) show on
	// the row, and the request join never duplicates it.
	req := trial.Request{WorkspaceID: plain, SKU: string(products.PetShop), ShopName: "Paws", City: "Noida", WhatsAppPhone: "919820012345"}
	old, err := s.CreateTrialRequest(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeclineTrialRequest(ctx, old.ID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, `update trial_requests set created_at = now() - interval '2 days' where id=$1`, old.ID); err != nil {
		t.Fatal(err)
	}
	open, err := s.CreateTrialRequest(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	end := trial.EndsAt(time.Now(), 15)
	if _, err := s.StartTrial(ctx, ws, products.PetShop, end, 15, "", ""); err != nil {
		t.Fatal(err)
	}
	if list, err = s.ListAuthUsers(ctx); err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	for _, u := range list {
		seen[u.ID]++
		switch u.ID {
		case owner(ws):
			if ends, _ := time.Parse(time.RFC3339, u.PetTrialEndsAt); !ends.Equal(end) || u.PetRequestAt != "" || u.PetTools != string(products.StateActive) {
				t.Errorf("trial shop row = %+v, want trial end %s", u, end)
			}
		case owner(plain):
			if at, _ := time.Parse(time.RFC3339, u.PetRequestAt); !at.Equal(open.CreatedAt.Truncate(time.Second)) || u.PetTrialEndsAt != "" {
				t.Errorf("requesting shop row = %+v, want request at %s", u, open.CreatedAt)
			}
		}
	}
	for id := range users {
		if seen[id] != 1 {
			t.Errorf("user %s listed %d times", id, seen[id])
		}
	}
}

func TestPetPilotSummaryUnknownWorkspace(t *testing.T) {
	s := knowledgeTestStore(t)
	for _, id := range []string{"00000000-0000-4000-8000-00000000dead", "not-a-uuid", ""} {
		if _, err := s.PetPilotSummary(context.Background(), id, time.Now()); !errors.Is(err, ErrNotFound) {
			t.Errorf("summary of workspace %q err = %v, want ErrNotFound", id, err)
		}
	}
}
