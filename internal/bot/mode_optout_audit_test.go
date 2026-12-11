package bot

import (
	"context"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/consent"
	"github.com/memaddev/wabot/internal/marketing"
)

// S2b review fixes, DB-gated: the opt-out audit trail (0064), the first-STOP
// contact row, atomic mode tagging, and merge carrying opt-outs.

type auditRow struct{ vertical, action, source, actor, reason, botID string }

func optOutEvents(t *testing.T, s *PostgresStore, ws, phone string) []auditRow {
	t.Helper()
	rows, err := s.pool.Query(context.Background(), `
		select vertical, action, source, coalesce(actor_user_id, ''), coalesce(reason, ''), coalesce(bot_id, '')
		  from contact_optout_events where workspace_id=$1 and phone=$2 order by id`, ws, phone)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []auditRow
	for rows.Next() {
		var r auditRow
		if err := rows.Scan(&r.vertical, &r.action, &r.source, &r.actor, &r.reason, &r.botID); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

func memberships(t *testing.T, s *PostgresStore, ws, phone string) string {
	t.Helper()
	var v string
	if err := s.pool.QueryRow(context.Background(), `
		select coalesce(string_agg(quote_literal(m.vertical), ',' order by m.vertical), '')
		  from customer_profiles cp join customer_profile_verticals m on m.customer_profile_id = cp.id
		 where cp.workspace_id=$1 and cp.phone_normalized=$2`, ws, phone).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

// A2: STOP and START each append one event with the bot, only when they changed
// something; a staff re-subscribe names the actor and reason; a legacy split
// adds one event per mode that got a split row, recording the revoke it lifted.
func TestOptOutAuditTrail(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	ws, _ := verticalFixture(t, s, "919811000201")
	botID := "itest-kb-pets-" + ws[:8]
	const phone = "919811000201"
	for i := 0; i < 2; i++ {
		if _, err := s.RecordModeOptOut(ctx, ws, VerticalPetShop, phone, botID); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 2; i++ {
		if _, err := s.ClearModeOptOut(ctx, ws, VerticalPetShop, phone, botID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.RecordModeOptOut(ctx, ws, VerticalPetShop, phone, botID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ResubscribeInMode(ctx, ws, VerticalPetShop, phone, "staff-1", "  asked at the counter "); err != nil {
		t.Fatal(err)
	}
	got := optOutEvents(t, s, ws, phone)
	want := []auditRow{
		{VerticalPetShop, optOutEventStop, marketing.OptOutSourceStopKeyword, "", "", botID},
		{VerticalPetShop, optOutEventStart, marketing.OptOutSourceStartKeyword, "", "", botID},
		{VerticalPetShop, optOutEventStop, marketing.OptOutSourceStopKeyword, "", "", botID},
		{VerticalPetShop, optOutEventStaffResubscribe, marketing.SourceManual, "staff-1", "asked at the counter", ""},
	}
	if len(got) != len(want) {
		t.Fatalf("events = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("event %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	if _, err := s.ResubscribeInMode(ctx, ws, VerticalPetShop, phone, "", ""); err == nil {
		t.Error("a re-subscribe with no staff user was accepted")
	}
	if _, err := s.pool.Exec(ctx, `delete from contact_optout_events where workspace_id=$1`, ws); err == nil {
		t.Error("the audit trail accepted a DELETE")
	}

	// Legacy split: the contact flag and the whatsapp consent revoke are lifted.
	ws2, pid2 := verticalFixture(t, s, "919811000202")
	if _, err := s.UpsertMarketingContact(ws2, VerticalNone, marketing.Contact{Phone: "919811000202",
		OptInStatus: marketing.OptedOut, OptInSource: marketing.SourceWhatsApp}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.SetConsent(ctx, consent.Consent{WorkspaceID: ws2, CustomerProfileID: pid2,
		Category: consent.CategoryWhatsApp, Status: consent.StatusRevoked, Source: consent.SourceStopKeyword}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ResubscribeInMode(ctx, ws2, VerticalNone, "919811000202", "staff-2", "owner asked"); err != nil {
		t.Fatal(err)
	}
	ev := optOutEvents(t, s, ws2, "919811000202")
	if len(ev) != 2 || ev[0].action != optOutEventLegacySplit || ev[0].vertical != VerticalPetShop || ev[0].actor != "staff-2" ||
		!strings.Contains(ev[0].reason, "marketing contact opted_out") ||
		!strings.Contains(ev[0].reason, "whatsapp consent revoked (source "+string(consent.SourceStopKeyword)) ||
		ev[1].action != optOutEventStaffResubscribe || ev[1].vertical != VerticalNone {
		t.Fatalf("legacy split events = %+v", ev)
	}

	// D1: a re-subscribe that changes nothing (already back on, or never opted
	// out) succeeds and appends no event.
	if res, err := s.ResubscribeInMode(ctx, ws2, VerticalNone, "919811000202", "staff-2", "again"); err != nil || res != (ResubscribeResult{}) {
		t.Fatalf("repeat re-subscribe = %+v, %v", res, err)
	}
	if ev := optOutEvents(t, s, ws2, "919811000202"); len(ev) != 2 {
		t.Fatalf("a no-op re-subscribe appended events: %+v", ev)
	}
	if res, err := s.ResubscribeInMode(ctx, ws2, VerticalPetShop, "919811000299", "staff-2", "never stopped"); err != nil || res != (ResubscribeResult{}) {
		t.Fatalf("never-opted-out re-subscribe = %+v, %v", res, err)
	}
	if ev := optOutEvents(t, s, ws2, "919811000299"); len(ev) != 0 {
		t.Fatalf("a never-opted-out re-subscribe appended events: %+v", ev)
	}
}

// B8: a STOP that is the sender's first message makes them a contact of the
// mode, so that mode's Contacts screen lists them as opted out; the other
// mode does not list them.
func TestFirstStopListsContactInMode(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	ws, _ := verticalFixture(t, s, "919811000301")
	const phone = "919811000399"
	if _, err := s.RecordModeOptOut(ctx, ws, VerticalPetShop, phone, ""); err != nil {
		t.Fatal(err)
	}
	find := func(vertical string) *marketing.Contact {
		cs, err := s.ListMarketingContacts(ws, vertical)
		if err != nil {
			t.Fatal(err)
		}
		for i := range cs {
			if cs[i].Phone == phone {
				return &cs[i]
			}
		}
		return nil
	}
	c := find(VerticalPetShop)
	if c == nil || c.OptInStatus != marketing.OptedOut || c.OptInSource != marketing.SourceWhatsApp {
		t.Fatalf("Pets contact after first STOP = %+v", c)
	}
	if find(VerticalNone) != nil {
		t.Fatal("a Pets STOP listed the sender in Products")
	}
	var status string
	if err := s.pool.QueryRow(ctx, `select opt_in_status from marketing_contacts where workspace_id=$1 and phone=$2`, ws, phone).Scan(&status); err != nil || status != string(marketing.OptInUnknown) {
		t.Fatalf("stored contact status = %q, %v; want unknown (the per-mode row is the opt-out)", status, err)
	}
}

// A4 + B5: a profile created by a mode's path is tagged with that mode only, in
// the same transaction; a profile that existed untagged (implicitly Products)
// keeps Products when it first gets another mode.
func TestResolveProfileInModeTags(t *testing.T) {
	s := knowledgeTestStore(t)
	ws, _ := verticalFixture(t, s, "919811000401")
	if _, err := s.ResolveProfileInMode(ws, "919811000402", "", "New", "whatsapp", VerticalPetShop); err != nil {
		t.Fatal(err)
	}
	if got := memberships(t, s, ws, "919811000402"); got != "'pet_shop'" {
		t.Fatalf("new Pets profile memberships = %s, want only pet_shop", got)
	}
	if _, err := s.ResolveProfile(ws, "919811000403", "", "Old", "instagram"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ResolveProfileInMode(ws, "919811000403", "", "Old", "whatsapp", VerticalPetShop); err != nil {
		t.Fatal(err)
	}
	if got := memberships(t, s, ws, "919811000403"); got != "'','pet_shop'" {
		t.Fatalf("untagged profile memberships = %s, want Products kept plus pet_shop", got)
	}
}

// A3: merging carries the merged phone's opt-outs (per-mode STOPs and a legacy
// flag on its contact row) to the kept phone.
func TestMergeCarriesOptOuts(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	ws, _ := verticalFixture(t, s, "919811000501")
	if _, err := s.ResolveProfileInMode(ws, "919811000502", "", "Dup", "whatsapp", VerticalPetShop); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RecordModeOptOut(ctx, ws, VerticalPetShop, "919811000502", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.MergeProfiles(ws, "919811000501", "919811000502"); err != nil {
		t.Fatal(err)
	}
	assertOptedOut(t, s, "after merging a Pets STOP", ws, "919811000501", []optOutCase{
		{"pets reminder", VerticalPetShop, VerticalPetShop, true},
		{"products broadcast", VerticalNone, VerticalNone, false},
	})

	ws2, _ := verticalFixture(t, s, "919811000511")
	if _, err := s.UpsertMarketingContact(ws2, VerticalNone, marketing.Contact{Phone: "919811000512",
		OptInStatus: marketing.OptedOut, OptInSource: marketing.SourceWhatsApp}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.MergeProfiles(ws2, "919811000511", "919811000512"); err != nil {
		t.Fatal(err)
	}
	assertOptedOut(t, s, "after merging a legacy opt-out", ws2, "919811000511", []optOutCase{
		{"pets reminder", VerticalPetShop, VerticalPetShop, true},
		{"products broadcast", VerticalNone, VerticalNone, true},
	})
}

// A STOP to one mode never writes the shared contact row when it is already
// linked: its updated_at (shown on the other mode's Contacts) stays put.
func TestStopLeavesLinkedContactUntouched(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	ws, _ := verticalFixture(t, s, "919811000501")
	const phone = "919811000502"
	if _, err := s.UpsertMarketingContact(ws, VerticalNone, marketing.Contact{Phone: phone, Name: "Asha gen",
		OptInStatus: marketing.OptedIn, OptInSource: marketing.SourceManual}); err != nil {
		t.Fatal(err)
	}
	stamp := func() (string, bool) {
		var at string
		var linked bool
		if err := s.pool.QueryRow(ctx, `select updated_at::text, customer_profile_id is not null from marketing_contacts
			 where workspace_id=$1 and phone=$2`, ws, phone).Scan(&at, &linked); err != nil {
			t.Fatal(err)
		}
		return at, linked
	}
	before, linked := stamp()
	if !linked {
		t.Fatal("fixture contact is not linked to a profile")
	}
	if _, err := s.RecordModeOptOut(ctx, ws, VerticalPetShop, phone, ""); err != nil {
		t.Fatal(err)
	}
	if after, _ := stamp(); after != before {
		t.Fatalf("a Pets STOP rewrote the Products contact: updated_at %s -> %s", before, after)
	}
}
