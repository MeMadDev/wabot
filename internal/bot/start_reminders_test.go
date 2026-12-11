package bot

import (
	"context"
	"testing"

	"github.com/memaddev/wabot/internal/consent"
	"github.com/memaddev/wabot/internal/marketing"
)

// Founder 2026-12-11: the customer's START to the Pets number turns back on the
// reminders consent that their STOP turned off, and nothing else. DB-gated.

// customerStop is what the processor does for a STOP to a mode's number.
func customerStop(t *testing.T, s *PostgresStore, ws, vertical, phone, botID string) {
	t.Helper()
	ctx := context.Background()
	if _, err := s.RecordModeOptOut(ctx, ws, vertical, phone, botID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RevokeOnWhatsAppOptOut(ctx, ws, vertical, phone); err != nil {
		t.Fatal(err)
	}
}

func customerStart(t *testing.T, s *PostgresStore, ws, vertical, phone, botID string) {
	t.Helper()
	if removed, err := s.ClearModeOptOut(context.Background(), ws, vertical, phone, botID); err != nil || !removed {
		t.Fatalf("START: removed=%v err=%v", removed, err)
	}
}

func remindersConsent(t *testing.T, s *PostgresStore, ws, pid string) (consent.Consent, bool) {
	t.Helper()
	c, found, err := s.GetConsent(context.Background(), ws, pid, consent.CategoryReminders)
	if err != nil {
		t.Fatal(err)
	}
	return c, found
}

func grantReminders(t *testing.T, s *PostgresStore, ws, pid string, src consent.Source) {
	t.Helper()
	if _, _, err := s.SetConsent(context.Background(), consent.Consent{WorkspaceID: ws, CustomerProfileID: pid,
		Category: consent.CategoryReminders, Status: consent.StatusGranted, Source: src}); err != nil {
		t.Fatal(err)
	}
}

func TestStartRestoresRemindersTurnedOffByStop(t *testing.T) {
	s := knowledgeTestStore(t)
	const phone = "919811000401"
	ws, pid := verticalFixture(t, s, phone)
	botID := "itest-kb-pets-" + ws[:8]
	other, otherPID := verticalFixture(t, s, phone) // same phone, another workspace
	grantReminders(t, s, ws, pid, consent.SourceCounterVerbal)
	grantReminders(t, s, other, otherPID, consent.SourceCustomerTap)
	// The other workspace stops first: its revoke is older than this workspace's
	// STOP proof, so only the workspace scope keeps it off.
	customerStop(t, s, other, VerticalPetShop, phone, "")
	customerStop(t, s, ws, VerticalPetShop, phone, botID)

	if c, _ := remindersConsent(t, s, ws, pid); c.Status != consent.StatusRevoked || c.Source != consent.SourceStopKeyword {
		t.Fatalf("after STOP: %+v", c)
	}
	customerStart(t, s, ws, VerticalPetShop, phone, botID)

	c, _ := remindersConsent(t, s, ws, pid)
	if c.Status != consent.StatusGranted || c.Source != consent.SourceCustomerStart {
		t.Fatalf("after START: %+v, want granted by customer_start", c)
	}
	if ok, err := s.HasConsent(context.Background(), ws, pid, consent.CategoryReminders); err != nil || !ok {
		t.Fatalf("HasConsent after START = %v, %v", ok, err)
	}
	want := []auditRow{
		{VerticalPetShop, optOutEventStop, marketing.OptOutSourceStopKeyword, "", "", botID},
		{VerticalPetShop, optOutEventStop, optOutSourceCustomerStop, "", remindersRevokedByStop, ""},
		{VerticalPetShop, optOutEventStart, marketing.OptOutSourceStartKeyword, "", "", botID},
		{VerticalPetShop, optOutEventStart, optOutSourceCustomerStart, "", remindersRestoredByStart, botID},
	}
	got := optOutEvents(t, s, ws, phone)
	if len(got) != len(want) {
		t.Fatalf("events = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("event %d = %+v, want %+v", i, got[i], want[i])
		}
	}

	// Workspace-scoped: the other workspace's customer is still stopped.
	if c, _ := remindersConsent(t, s, other, otherPID); c.Status != consent.StatusRevoked || c.Source != consent.SourceStopKeyword {
		t.Fatalf("other workspace after START = %+v", c)
	}
	if out, err := s.OptedOutOfMode(context.Background(), other, VerticalPetShop, phone); err != nil || !out {
		t.Fatalf("other workspace opt-out after START = %v, %v", out, err)
	}

	// A second STOP / START cycle works the same way.
	customerStop(t, s, ws, VerticalPetShop, phone, botID)
	customerStart(t, s, ws, VerticalPetShop, phone, botID)
	if c, _ := remindersConsent(t, s, ws, pid); c.Status != consent.StatusGranted {
		t.Fatalf("second cycle: %+v", c)
	}
}

func TestStartNeverTurnsOnRemindersStopDidNotTurnOff(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()

	t.Run("never asked", func(t *testing.T) {
		const phone = "919811000411"
		ws, pid := verticalFixture(t, s, phone)
		customerStop(t, s, ws, VerticalPetShop, phone, "")
		if _, found := remindersConsent(t, s, ws, pid); found {
			t.Fatal("STOP wrote a reminders row for a never-asked customer")
		}
		customerStart(t, s, ws, VerticalPetShop, phone, "")
		if c, found := remindersConsent(t, s, ws, pid); found {
			t.Fatalf("never-asked customer after START: %+v, want no row (not asked)", c)
		}
	})

	t.Run("own stop reminders tap", func(t *testing.T) {
		const phone = "919811000412"
		ws, pid := verticalFixture(t, s, phone)
		grantReminders(t, s, ws, pid, consent.SourceCustomerTap)
		if _, _, err := s.SetConsent(ctx, consent.Consent{WorkspaceID: ws, CustomerProfileID: pid,
			Category: consent.CategoryReminders, Status: consent.StatusRevoked, Source: consent.SourceCustomerTap}); err != nil {
			t.Fatal(err)
		}
		customerStop(t, s, ws, VerticalPetShop, phone, "")
		customerStart(t, s, ws, VerticalPetShop, phone, "")
		if c, _ := remindersConsent(t, s, ws, pid); c.Status != consent.StatusRevoked || c.Source != consent.SourceCustomerTap {
			t.Fatalf("customer's own no after STOP+START = %+v", c)
		}
	})

	t.Run("stop_keyword row with no STOP proof", func(t *testing.T) {
		// Written before this rule: STOP also revoked never-asked customers.
		const phone = "919811000413"
		ws, pid := verticalFixture(t, s, phone)
		if _, _, err := s.SetConsent(ctx, consent.Consent{WorkspaceID: ws, CustomerProfileID: pid,
			Category: consent.CategoryReminders, Status: consent.StatusRevoked, Source: consent.SourceStopKeyword}); err != nil {
			t.Fatal(err)
		}
		customerStop(t, s, ws, VerticalPetShop, phone, "")
		customerStart(t, s, ws, VerticalPetShop, phone, "")
		if c, _ := remindersConsent(t, s, ws, pid); c.Status != consent.StatusRevoked {
			t.Fatalf("unproven stop_keyword row after START = %+v", c)
		}
	})

	t.Run("products-mode START", func(t *testing.T) {
		const phone = "919811000414"
		ws, pid := verticalFixture(t, s, phone)
		grantReminders(t, s, ws, pid, consent.SourceCustomerTap)
		customerStop(t, s, ws, VerticalPetShop, phone, "")
		customerStop(t, s, ws, VerticalNone, phone, "")
		customerStart(t, s, ws, VerticalNone, phone, "")
		if c, _ := remindersConsent(t, s, ws, pid); c.Status != consent.StatusRevoked {
			t.Fatalf("a START to the Products number turned Pets reminders on: %+v", c)
		}
		if out, err := s.OptedOutOfMode(ctx, ws, VerticalPetShop, phone); err != nil || !out {
			t.Fatalf("Pets opt-out after a Products START = %v, %v", out, err)
		}
	})

	t.Run("staff re-subscribe unchanged", func(t *testing.T) {
		const phone = "919811000415"
		ws, pid := verticalFixture(t, s, phone)
		grantReminders(t, s, ws, pid, consent.SourceCustomerTap)
		customerStop(t, s, ws, VerticalPetShop, phone, "")
		res, err := s.ResubscribeInMode(ctx, ws, VerticalPetShop, phone, "staff-1", "asked at the counter")
		if err != nil || !res.ModeCleared || res.OptedOut {
			t.Fatalf("staff re-subscribe = %+v, %v", res, err)
		}
		if c, _ := remindersConsent(t, s, ws, pid); c.Status != consent.StatusRevoked || c.Source != consent.SourceStopKeyword {
			t.Fatalf("staff re-subscribe changed reminders consent: %+v", c)
		}
	})
}
