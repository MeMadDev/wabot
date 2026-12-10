package bot

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/marketing"
)

// TestResolveSegmentPhonesLive exercises each dynamic segment's membership against a
// real Postgres spine: for every segment it seeds a matching and a non-matching
// customer (including the complaint-suppression and the tag-vs-segment paths through
// ListOptedInContacts), then asserts the resolved audiences. Gated on DATABASE_URL.
//
//	DATABASE_URL=… go test -run TestResolveSegmentPhonesLive ./internal/bot/ -v
func TestResolveSegmentPhonesLive(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL to run the live segment resolution test")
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
		`insert into workspaces (owner_id, name) values (gen_random_uuid(), 'itest-segments') returning id`).Scan(&wsID); err != nil {
		t.Fatal(err)
	}
	defer s.pool.Exec(ctx, `delete from workspaces where id=$1`, wsID)

	botID := fmt.Sprintf("itest-seg-%d", time.Now().UnixNano())
	if _, err := s.pool.Exec(ctx,
		`insert into bots (id, name, workspace_id) values ($1,'itest',$2)`, botID, wsID); err != nil {
		t.Fatal(err)
	}

	// ── seed helpers ─────────────────────────────────────────────────────────
	profile := func(phone, name string) string {
		var id string
		if err := s.pool.QueryRow(ctx,
			`insert into customer_profiles (workspace_id, phone_normalized, name) values ($1,$2,$3) returning id`,
			wsID, phone, name).Scan(&id); err != nil {
			t.Fatalf("insert profile %s: %v", phone, err)
		}
		return id
	}
	paidOrder := func(pid, ago string) {
		if _, err := s.pool.Exec(ctx, fmt.Sprintf(
			`insert into orders (workspace_id, customer_profile_id, amount, status, payment_status, created_at)
			 values ($1,$2,100000,'confirmed','paid', now()-interval '%s')`, ago), wsID, pid); err != nil {
			t.Fatalf("insert paid order: %v", err)
		}
	}
	enquiry := func(waID, intent, ago string) {
		if _, err := s.pool.Exec(ctx, fmt.Sprintf(
			`insert into events (bot_id, wa_id, kind, intent, created_at)
			 values ($1,$2,'enquiry',$3, now()-interval '%s')`, ago), botID, waID, intent); err != nil {
			t.Fatalf("insert event: %v", err)
		}
	}
	complaint := func(pid string) {
		if _, err := s.pool.Exec(ctx,
			`insert into reputation_responses (workspace_id, rating, route, handled, customer_profile_id)
			 values ($1, 2, 'feedback', false, $2)`, wsID, pid); err != nil {
			t.Fatalf("insert complaint: %v", err)
		}
	}
	optedInContact := func(phone string, tagsJSON string) {
		if _, err := s.pool.Exec(ctx,
			`insert into marketing_contacts (workspace_id, phone, opt_in_status, tags)
			 values ($1,$2,'opted_in',$3::jsonb)`, wsID, phone, tagsJSON); err != nil {
			t.Fatalf("insert contact %s: %v", phone, err)
		}
	}

	const (
		pLapsed     = "919000000001" // paid 40d ago, nothing since → lapsed + repeat-of-1
		pRecent     = "919000000002" // paid 5d ago → recent
		pRepeat     = "919000000003" // two paid orders → repeat
		pHot        = "919000000004" // buying-intent enquiry 4d ago, no order → warm lead
		pComplaint  = "919000000005" // would be lapsed, but has an open complaint → suppressed
		pHotOrdered = "919000000006" // enquiry 4d ago BUT paid after it → not a warm lead
		pHotFresh   = "919000000007" // enquiry only 1h ago (< 72h) → too fresh
	)

	idLapsed := profile(pLapsed, "Lapsed")
	paidOrder(idLapsed, "40 days")
	idRecent := profile(pRecent, "Recent")
	paidOrder(idRecent, "5 days")
	idRepeat := profile(pRepeat, "Repeat")
	paidOrder(idRepeat, "20 days")
	paidOrder(idRepeat, "9 days")
	profile(pHot, "Hot")
	enquiry(pHot, "high", "4 days")
	idComplaint := profile(pComplaint, "Complainer")
	paidOrder(idComplaint, "40 days")
	complaint(idComplaint)
	idHotOrdered := profile(pHotOrdered, "HotOrdered")
	enquiry(pHotOrdered, "high", "4 days")
	paidOrder(idHotOrdered, "2 days") // order created AFTER the enquiry
	profile(pHotFresh, "HotFresh")
	enquiry(pHotFresh, "high", "1 hours")

	// ── segment membership ───────────────────────────────────────────────────
	cases := []struct {
		segment marketing.SegmentID
		in      []string // must be present
		out     []string // must be absent
	}{
		{marketing.SegmentLapsedBuyers30d, []string{pLapsed}, []string{pRecent, pRepeat, pComplaint}},
		{marketing.SegmentRecentBuyers14d, []string{pRecent, pRepeat}, []string{pLapsed, pComplaint}},
		{marketing.SegmentRepeatBuyers, []string{pRepeat}, []string{pLapsed, pRecent}},
		{marketing.SegmentHighIntentNoOrder72h, []string{pHot}, []string{pHotOrdered, pHotFresh, pLapsed}},
	}
	for _, c := range cases {
		phones, err := s.ResolveSegmentPhones(wsID, VerticalNone, string(c.segment))
		if err != nil {
			t.Fatalf("resolve %s: %v", c.segment, err)
		}
		set := make(map[string]bool, len(phones))
		for _, p := range phones {
			set[p] = true
		}
		for _, want := range c.in {
			if !set[want] {
				t.Errorf("segment %s missing %s (got %v)", c.segment, want, phones)
			}
		}
		for _, no := range c.out {
			if set[no] {
				t.Errorf("segment %s wrongly includes %s (got %v)", c.segment, no, phones)
			}
		}
	}

	// Unknown segment is an error, not an empty audience.
	if _, err := s.ResolveSegmentPhones(wsID, VerticalNone, "not_a_segment"); err == nil {
		t.Error("ResolveSegmentPhones(unknown) = nil error, want an error")
	}

	// ── ListOptedInContacts: tag-only vs segment ─────────────────────────────
	optedInContact(pLapsed, `["vip"]`)
	optedInContact(pRecent, `["vip"]`)
	optedInContact(pRepeat, `[]`)

	all, err := s.ListOptedInContacts(wsID, VerticalNone, marketing.AudienceFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 {
		t.Errorf("no filter = %d contacts, want 3 (every opted-in)", len(all))
	}

	tagged, err := s.ListOptedInContacts(wsID, VerticalNone, marketing.AudienceFilter{Tags: []string{"vip"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(tagged) != 2 {
		t.Errorf("tag=vip = %d contacts, want 2 (tag filter unchanged)", len(tagged))
	}

	// Segment filtering intersects opted-in contacts with the segment: only pLapsed is
	// both opted-in AND a lapsed buyer (pRecent/pRepeat are opted-in but not lapsed).
	seg, err := s.ListOptedInContacts(wsID, VerticalNone, marketing.AudienceFilter{Segment: string(marketing.SegmentLapsedBuyers30d)})
	if err != nil {
		t.Fatal(err)
	}
	if len(seg) != 1 || seg[0].Phone != pLapsed {
		t.Errorf("segment=lapsed = %+v, want exactly the lapsed opted-in contact %s", seg, pLapsed)
	}
}
