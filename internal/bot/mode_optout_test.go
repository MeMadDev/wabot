package bot

import (
	"context"
	"testing"

	"github.com/memaddev/wabot/internal/consent"
	"github.com/memaddev/wabot/internal/marketing"
)

// Founder ruling 2026-12-10, DB-gated: every send gate reads the per-mode STOP
// for its own mode, and the legacy all-mode flag for every mode.

type optOutCase struct {
	name         string
	data, sender string
	want         bool
}

func assertOptedOut(t *testing.T, s *PostgresStore, label, ws, phone string, cases []optOutCase) {
	t.Helper()
	ctx := context.Background()
	env := NewSchedulerEnv(s)
	for _, c := range cases {
		got, err := s.optedOutOfModes(ctx, ws, phone, c.data, c.sender)
		if err != nil || got != c.want {
			t.Errorf("%s: %s optedOutOfModes = %v, %v, want %v", label, c.name, got, err, c.want)
		}
		if c.data == c.sender {
			if got, err := env.OptedOut(ctx, ws, c.data, phone); err != nil || got != c.want {
				t.Errorf("%s: %s scheduler OptedOut = %v, %v, want %v", label, c.name, got, err, c.want)
			}
		}
	}
}

func TestModeOptOutGates(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()

	// A STOP to the Pets number blocks Pets reminders, not a Products broadcast.
	ws, _ := verticalFixture(t, s, "919811000101")
	if ok, err := s.RecordModeOptOut(ctx, ws, VerticalPetShop, "919811000101", ""); err != nil || !ok {
		t.Fatalf("record = %v, %v", ok, err)
	}
	if ok, _ := s.RecordModeOptOut(ctx, ws, VerticalPetShop, "919811000101", ""); ok {
		t.Fatal("a second STOP inserted again")
	}
	assertOptedOut(t, s, "Pets STOP", ws, "919811000101", []optOutCase{
		{"pets reminder", VerticalPetShop, VerticalPetShop, true},
		{"products broadcast", VerticalNone, VerticalNone, false},
		{"products data on the Pets number", VerticalNone, VerticalPetShop, true},
	})

	// A STOP to the Products number blocks a Products broadcast; Pets reminders still go.
	ws2, _ := verticalFixture(t, s, "919811000102")
	if _, err := s.RecordModeOptOut(ctx, ws2, VerticalNone, "919811000102", ""); err != nil {
		t.Fatal(err)
	}
	assertOptedOut(t, s, "Products STOP", ws2, "919811000102", []optOutCase{
		{"pets reminder", VerticalPetShop, VerticalPetShop, false},
		{"products broadcast", VerticalNone, VerticalNone, true},
	})

	// Legacy flags (before 0062) block every mode: the contact row and the consent revoke.
	ws3, _ := verticalFixture(t, s, "919811000103")
	if _, err := s.UpsertMarketingContact(ws3, VerticalNone, marketing.Contact{Phone: "919811000103",
		OptInStatus: marketing.OptedOut, OptInSource: marketing.SourceWhatsApp}); err != nil {
		t.Fatal(err)
	}
	all := []optOutCase{
		{"pets reminder", VerticalPetShop, VerticalPetShop, true},
		{"products broadcast", VerticalNone, VerticalNone, true},
	}
	assertOptedOut(t, s, "legacy contact flag", ws3, "919811000103", all)
	ws4, pid4 := verticalFixture(t, s, "919811000104")
	if _, _, err := s.SetConsent(ctx, consent.Consent{WorkspaceID: ws4, CustomerProfileID: pid4,
		Category: consent.CategoryWhatsApp, Status: consent.StatusRevoked, Source: consent.SourceStopKeyword}); err != nil {
		t.Fatal(err)
	}
	assertOptedOut(t, s, "legacy whatsapp revoke", ws4, "919811000104", all)
}

// Staff re-subscribe: clears the active mode's STOP; a legacy all-mode opt-out
// is narrowed to the other modes (they stay opted out), never simply erased.
func TestResubscribeInMode(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()

	ws, _ := verticalFixture(t, s, "919811000111")
	for _, v := range []string{VerticalPetShop, VerticalNone} {
		if _, err := s.RecordModeOptOut(ctx, ws, v, "919811000111", ""); err != nil {
			t.Fatal(err)
		}
	}
	res, err := s.ResubscribeInMode(ctx, ws, VerticalPetShop, "919811000111", "staff-1", "asked at the counter")
	if err != nil || res != (ResubscribeResult{ModeCleared: true}) {
		t.Fatalf("mode re-subscribe = %+v, %v", res, err)
	}
	assertOptedOut(t, s, "after Pets re-subscribe", ws, "919811000111", []optOutCase{
		{"pets reminder", VerticalPetShop, VerticalPetShop, false},
		{"products broadcast", VerticalNone, VerticalNone, true},
	})

	ws2, pid2 := verticalFixture(t, s, "919811000112")
	if _, err := s.UpsertMarketingContact(ws2, VerticalNone, marketing.Contact{Phone: "919811000112",
		OptInStatus: marketing.OptedOut, OptInSource: marketing.SourceWhatsApp}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.SetConsent(ctx, consent.Consent{WorkspaceID: ws2, CustomerProfileID: pid2,
		Category: consent.CategoryWhatsApp, Status: consent.StatusRevoked, Source: consent.SourceStopKeyword}); err != nil {
		t.Fatal(err)
	}
	res, err = s.ResubscribeInMode(ctx, ws2, VerticalNone, "919811000112", "staff-1", "")
	if err != nil || res != (ResubscribeResult{LegacySplit: true}) {
		t.Fatalf("legacy re-subscribe = %+v, %v", res, err)
	}
	assertOptedOut(t, s, "after Products re-subscribe of a legacy opt-out", ws2, "919811000112", []optOutCase{
		{"pets reminder", VerticalPetShop, VerticalPetShop, true},
		{"products broadcast", VerticalNone, VerticalNone, false},
	})
	if res, err := s.ResubscribeInMode(ctx, ws2, VerticalNone, "919811000112", "staff-1", ""); err != nil || res != (ResubscribeResult{}) {
		t.Fatalf("second re-subscribe = %+v, %v, want a no-op", res, err)
	}
}
