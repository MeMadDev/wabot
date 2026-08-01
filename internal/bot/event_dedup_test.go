package bot

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"
)

// TestFlagEnquiryDedupLive proves one-open-enquiry-per-contact against a real
// Postgres (the fix for the live "3 enquiries from one contact" bug): repeat
// enquiry Flags for the same (bot, wa) merge into a SINGLE open row — newest note
// wins, intent keeps the highest seen, created_at is bumped so it resurfaces — a
// Flag AFTER the thread is handled starts a fresh row, orders never dedupe,
// campaign_id is kept/adopted sensibly, and different contacts/bots never merge.
// Throwaway workspace/bots (cascade-deleted) — never the live bot.
//
//	DATABASE_URL=... go test -run TestFlagEnquiryDedupLive ./internal/bot/ -v
func TestFlagEnquiryDedupLive(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL to run the live enquiry-dedup test")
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
		`insert into workspaces (owner_id, name) values (gen_random_uuid(), 'itest-dedup') returning id`).Scan(&wsID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.pool.Exec(ctx, `delete from workspaces where id=$1`, wsID) })

	newBot := func() string {
		id := fmt.Sprintf("itest-dedup-bot-%d", time.Now().UnixNano())
		if _, err := s.pool.Exec(ctx,
			`insert into bots (id, name, workspace_id) values ($1, 'itest', $2)`, id, wsID); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.pool.Exec(ctx, `delete from bots where id=$1`, id) })
		return id
	}

	type row struct {
		summary, intent string
		created         time.Time
	}
	openEnquiries := func(bot, wa string) []row {
		rs, err := s.pool.Query(ctx,
			`select summary, intent, created_at from events
			 where bot_id=$1 and wa_id=$2 and kind='enquiry' and status='new'
			 order by created_at desc`, bot, wa)
		if err != nil {
			t.Fatal(err)
		}
		defer rs.Close()
		var out []row
		for rs.Next() {
			var r row
			if err := rs.Scan(&r.summary, &r.intent, &r.created); err != nil {
				t.Fatal(err)
			}
			out = append(out, r)
		}
		return out
	}

	t.Run("low→high→low merges into one bumped hot row", func(t *testing.T) {
		bot := newBot()
		const contact = "919800000001"
		s.Flag(bot, contact, "enquiry", "note-low", "low", "")
		first := openEnquiries(bot, contact)
		if len(first) != 1 {
			t.Fatalf("after first flag: open enquiries = %d, want 1", len(first))
		}
		t0 := first[0].created

		s.Flag(bot, contact, "enquiry", "note-high", "high", "")
		s.Flag(bot, contact, "enquiry", "note-last", "low", "")

		got := openEnquiries(bot, contact)
		if len(got) != 1 {
			t.Fatalf("open enquiries = %d, want exactly 1 (deduped)", len(got))
		}
		if got[0].summary != "note-last" {
			t.Errorf("summary = %q, want the newest note %q", got[0].summary, "note-last")
		}
		if got[0].intent != "high" {
			t.Errorf("intent = %q, want the highest seen %q", got[0].intent, "high")
		}
		if !got[0].created.After(t0) {
			t.Errorf("created_at not bumped: %v is not after %v", got[0].created, t0)
		}
	})

	t.Run("a new enquiry after the thread is handled starts a fresh row", func(t *testing.T) {
		bot := newBot()
		const contact = "919800000002"
		s.Flag(bot, contact, "enquiry", "first", "low", "")
		s.SetHandled(bot, contact)
		if got := openEnquiries(bot, contact); len(got) != 0 {
			t.Fatalf("open enquiries after SetHandled = %d, want 0", len(got))
		}
		s.Flag(bot, contact, "enquiry", "brand-new", "medium", "")
		got := openEnquiries(bot, contact)
		if len(got) != 1 || got[0].summary != "brand-new" {
			t.Fatalf("after handled: open rows = %+v, want one fresh 'brand-new'", got)
		}
		var total int
		if err := s.pool.QueryRow(ctx,
			`select count(*) from events where bot_id=$1 and wa_id=$2 and kind='enquiry'`, bot, contact).Scan(&total); err != nil {
			t.Fatal(err)
		}
		if total != 2 {
			t.Errorf("total enquiry rows = %d, want 2 (handled + fresh)", total)
		}
	})

	t.Run("orders never dedupe", func(t *testing.T) {
		bot := newBot()
		const contact = "919800000003"
		s.Flag(bot, contact, "order", "order-1", "high", "")
		s.Flag(bot, contact, "order", "order-2", "high", "")
		var n int
		if err := s.pool.QueryRow(ctx,
			`select count(*) from events where bot_id=$1 and wa_id=$2 and kind='order' and status='new'`, bot, contact).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 2 {
			t.Errorf("open order events = %d, want 2 (orders are distinct transactions)", n)
		}
	})

	t.Run("campaign_id kept when present, adopted only when none", func(t *testing.T) {
		bot := newBot()
		const contact = "919800000004"
		var camp string
		if err := s.pool.QueryRow(ctx,
			`insert into marketing_campaigns (workspace_id, name) values ($1, 'itest-dedup-camp') returning id::text`,
			wsID).Scan(&camp); err != nil {
			t.Fatal(err)
		}
		campOf := func() string {
			var c string
			if err := s.pool.QueryRow(ctx,
				`select coalesce(campaign_id::text,'') from events
				 where bot_id=$1 and wa_id=$2 and kind='enquiry' and status='new'`, bot, contact).Scan(&c); err != nil {
				t.Fatal(err)
			}
			return c
		}
		s.Flag(bot, contact, "enquiry", "n1", "low", "")       // starts with no campaign
		s.Flag(bot, contact, "enquiry", "n2", "low", camp)     // merge adopts it (row had none)
		if got := campOf(); got != camp {
			t.Errorf("adopt: campaign = %q, want %q", got, camp)
		}
		s.Flag(bot, contact, "enquiry", "n3", "low", "")       // empty must not wipe it
		if got := campOf(); got != camp {
			t.Errorf("keep: campaign = %q, want %q", got, camp)
		}
	})

	t.Run("cross-contact and cross-bot never merge", func(t *testing.T) {
		b1, b2 := newBot(), newBot()
		s.Flag(b1, "919800000005", "enquiry", "c1", "low", "")
		s.Flag(b1, "919800000006", "enquiry", "c2", "low", "") // different contact, same bot
		s.Flag(b2, "919800000005", "enquiry", "c3", "low", "") // same contact, different bot
		if got := openEnquiries(b1, "919800000005"); len(got) != 1 || got[0].summary != "c1" {
			t.Errorf("b1/contact-5 = %+v, want one 'c1'", got)
		}
		if got := openEnquiries(b1, "919800000006"); len(got) != 1 || got[0].summary != "c2" {
			t.Errorf("b1/contact-6 = %+v, want one 'c2'", got)
		}
		if got := openEnquiries(b2, "919800000005"); len(got) != 1 || got[0].summary != "c3" {
			t.Errorf("b2/contact-5 = %+v, want one 'c3'", got)
		}
	})
}
