package bot

import (
	"context"
	"encoding/json"
	"os"
	"sort"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/intel"
)

// Live-gated store tests for the Brain's S3 execution + outcome attribution
// (BRAIN_V2_PLAN §5.2/§5.3). They exercise the real SQL — complaint-suppression in
// each promo audience, the tag/opt-in bridge, the read-only opted-in count, the
// 7-day attribution window + outcome shape, the reconcile step, NULL-tolerant
// feedback, and the 0022 draft/outcome column split. Gated on DATABASE_URL (skipped
// in the offline CI default), following the intel_store_test.go pattern.
//
//	DATABASE_URL=… go test -run 'Live' ./internal/bot/ -v

func openExecStore(t *testing.T) (*PostgresStore, context.Context) {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL to run the live Brain execution-store tests")
	}
	ctx := context.Background()
	s, err := NewPostgresStore(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err := s.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	return s, ctx
}

// execWS creates a throwaway workspace and registers its teardown (cascades to all
// child rows). A fresh workspace per subtest keeps the disjoint capability audiences
// from cross-contaminating membership assertions.
func execWS(t *testing.T, s *PostgresStore, ctx context.Context) string {
	t.Helper()
	var wsID string
	if err := s.pool.QueryRow(ctx,
		`insert into workspaces (owner_id, name, growth_goals)
		 values (gen_random_uuid(),'itest-exec','grow') returning id`).Scan(&wsID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.pool.Exec(ctx, `delete from workspaces where id=$1`, wsID) })
	return wsID
}

func insertProfile(t *testing.T, s *PostgresStore, ctx context.Context, wsID, phone, name string) string {
	t.Helper()
	var pid string
	if err := s.pool.QueryRow(ctx,
		`insert into customer_profiles (workspace_id, phone_normalized, name) values ($1,$2,$3) returning id`,
		wsID, phone, name).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	return pid
}

func insertOrder(t *testing.T, s *PostgresStore, ctx context.Context, wsID, pid string, amountPaise int64, payStatus string, daysAgo int) {
	t.Helper()
	if _, err := s.pool.Exec(ctx,
		`insert into orders (workspace_id, source, customer_profile_id, amount, status, payment_status, created_at)
		 values ($1,'web',$2,$3,'confirmed',$4, now()-make_interval(days => $5))`,
		wsID, pid, amountPaise, payStatus, daysAgo); err != nil {
		t.Fatal(err)
	}
}

func insertComplaint(t *testing.T, s *PostgresStore, ctx context.Context, wsID, pid string) {
	t.Helper()
	if _, err := s.pool.Exec(ctx,
		`insert into reputation_responses (workspace_id, rating, route, customer_profile_id, handled)
		 values ($1, 2, 'feedback', $2, false)`, wsID, pid); err != nil {
		t.Fatal(err)
	}
}

func insertContact(t *testing.T, s *PostgresStore, ctx context.Context, wsID, phone, name, optIn string) {
	t.Helper()
	if _, err := s.pool.Exec(ctx,
		`insert into marketing_contacts (workspace_id, phone, name, opt_in_status) values ($1,$2,$3,$4)`,
		wsID, phone, name, optIn); err != nil {
		t.Fatal(err)
	}
}

// TestResolveAudienceComplaintSuppressionLive proves EVERY promo lane suppresses a
// customer with an open low-rating/feedback row (BRAIN_V2_PLAN §5.2 — never pitch an
// unhappy customer), the clean equivalent stays in. One fresh workspace per lane.
func TestResolveAudienceComplaintSuppressionLive(t *testing.T) {
	s, ctx := openExecStore(t)

	has := func(wsID, cap, phone string) bool {
		aud, err := s.ResolveAudience(wsID, cap)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range aud {
			if c.Phone == phone {
				return true
			}
		}
		return false
	}
	// assertSuppressed seeds a clean + a complained profile that BOTH satisfy the
	// lane's base predicate (via seed) and asserts only the clean one resolves.
	assertSuppressed := func(t *testing.T, cap, cleanPhone, badPhone string, seed func(wsID, pid, phone string)) {
		wsID := execWS(t, s, ctx)
		cleanPID := insertProfile(t, s, ctx, wsID, cleanPhone, "Clean")
		seed(wsID, cleanPID, cleanPhone)
		badPID := insertProfile(t, s, ctx, wsID, badPhone, "Unhappy")
		seed(wsID, badPID, badPhone)
		insertComplaint(t, s, ctx, wsID, badPID)
		if !has(wsID, cap, cleanPhone) {
			t.Errorf("%s: clean candidate %s must be included", cap, cleanPhone)
		}
		if has(wsID, cap, badPhone) {
			t.Errorf("%s: complained customer %s must be suppressed", cap, badPhone)
		}
	}

	t.Run("winback_whatsapp", func(t *testing.T) {
		// paid >30d ago, nothing in the last 30d
		assertSuppressed(t, "winback_whatsapp", "919800000101", "919800000102",
			func(wsID, pid, _ string) { insertOrder(t, s, ctx, wsID, pid, 250000, "paid", 40) })
	})
	t.Run("abandoned_cart_nudge", func(t *testing.T) {
		assertSuppressed(t, "abandoned_cart_nudge", "919800000201", "919800000202",
			func(wsID, pid, _ string) { insertOrder(t, s, ctx, wsID, pid, 180000, "unpaid", 1) })
	})
	t.Run("recommend_upsell", func(t *testing.T) {
		// paid within 14d
		assertSuppressed(t, "recommend_upsell", "919800000401", "919800000402",
			func(wsID, pid, _ string) { insertOrder(t, s, ctx, wsID, pid, 120000, "paid", 5) })
	})
	t.Run("request_review", func(t *testing.T) {
		// paid within 30d
		assertSuppressed(t, "request_review", "919800000501", "919800000502",
			func(wsID, pid, _ string) { insertOrder(t, s, ctx, wsID, pid, 90000, "paid", 10) })
	})
	t.Run("launch_campaign", func(t *testing.T) {
		// launch_campaign's audience is opted-in marketing_contacts; the suppression
		// matches a complained customer_profile by phone. Both are opted-in contacts;
		// only the bad one also has a complained profile at its phone.
		wsID := execWS(t, s, ctx)
		insertContact(t, s, ctx, wsID, "919800000301", "Clean", "opted_in")
		insertContact(t, s, ctx, wsID, "919800000302", "Unhappy", "opted_in")
		badPID := insertProfile(t, s, ctx, wsID, "919800000302", "Unhappy")
		insertComplaint(t, s, ctx, wsID, badPID)
		if !has(wsID, "launch_campaign", "919800000301") {
			t.Error("launch_campaign: clean opted-in contact must be included")
		}
		if has(wsID, "launch_campaign", "919800000302") {
			t.Error("launch_campaign: contact with a complained profile must be suppressed")
		}
	})
}

// TestTagAudienceContactsLive proves the spine→marketing bridge: tag only matches
// contacts that exist in the workspace, returns matched vs opted-in counts, and is
// idempotent (the tag never duplicates on re-run). Also covers CountOptedInAmong,
// the read-only mirror the draft response surfaces.
func TestTagAudienceContactsLive(t *testing.T) {
	s, ctx := openExecStore(t)
	wsID := execWS(t, s, ctx)

	insertContact(t, s, ctx, wsID, "919811110001", "A", "opted_in")
	insertContact(t, s, ctx, wsID, "919811110002", "B", "unknown")
	insertContact(t, s, ctx, wsID, "919811110003", "C", "opted_in")
	// 099 is NOT a contact — it must not be counted as matched.
	phones := []string{"919811110001", "919811110002", "919811110003", "919811110099"}

	matched, optedIn, err := s.TagAudienceContacts(wsID, phones, "brain-abc12345")
	if err != nil {
		t.Fatal(err)
	}
	if matched != 3 {
		t.Errorf("matched = %d, want 3 (three contacts present of four phones)", matched)
	}
	if optedIn != 2 {
		t.Errorf("opted_in = %d, want 2 (A and C)", optedIn)
	}

	// Idempotent: re-tag returns the same counts and the tag appears exactly once.
	m2, o2, err := s.TagAudienceContacts(wsID, phones, "brain-abc12345")
	if err != nil {
		t.Fatal(err)
	}
	if m2 != 3 || o2 != 2 {
		t.Errorf("re-tag counts = %d/%d, want 3/2", m2, o2)
	}
	var tagCount int
	if err := s.pool.QueryRow(ctx,
		`select count(*) from marketing_contacts, jsonb_array_elements_text(tags) t
		  where workspace_id=$1 and phone='919811110001' and t.value='brain-abc12345'`, wsID).Scan(&tagCount); err != nil {
		t.Fatal(err)
	}
	if tagCount != 1 {
		t.Errorf("tag appears %d times on A, want 1 (idempotent, no duplicate)", tagCount)
	}

	// CountOptedInAmong mirrors the opted-in slice without any mutation.
	n, err := s.CountOptedInAmong(wsID, phones)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Errorf("CountOptedInAmong = %d, want 2", n)
	}
	if n0, _ := s.CountOptedInAmong(wsID, nil); n0 != 0 {
		t.Errorf("CountOptedInAmong(nil) = %d, want 0", n0)
	}
	// Empty phones tag to a no-op (never a full-table update).
	if m, o, _ := s.TagAudienceContacts(wsID, nil, "x"); m != 0 || o != 0 {
		t.Errorf("empty tag = %d/%d, want 0/0", m, o)
	}
}

// TestComputeOutcomesWindowLive proves the 7-day attribution window AND the
// returned≤sent basis: returned/revenue count only within the cohort we actually
// messaged (the opted-in recipients), so a returned set can never exceed sent. Three
// buyers, all with an in/out-of-window paid order:
//   - p1: in-window (day 6) + opted-in  → COUNTS
//   - p2: out-of-window (day 8) + opted-in → excluded by the window
//   - p3: in-window (day 6) but NOT opted-in → excluded by the opt-in restriction
//     (this is the discriminator: without the fix, returned would be 2 and could
//     exceed sent, inflating the proof strip + the learning weight)
//
// sent = audience.opted_in_count; final flips true once the window has closed.
func TestComputeOutcomesWindowLive(t *testing.T) {
	s, ctx := openExecStore(t)
	wsID := execWS(t, s, ctx)

	p1, p2, p3 := "919822220001", "919822220002", "919822220003"
	prof1 := insertProfile(t, s, ctx, wsID, p1, "In-window opted-in")
	prof2 := insertProfile(t, s, ctx, wsID, p2, "Out-of-window")
	prof3 := insertProfile(t, s, ctx, wsID, p3, "In-window NOT opted-in")
	// send anchor = 10 days ago → window is [10d ago, 3d ago].
	insertOrder(t, s, ctx, wsID, prof1, 150000, "paid", 4) // sent+6d = 4d ago → COUNTS
	insertOrder(t, s, ctx, wsID, prof2, 999900, "paid", 2) // sent+8d = 2d ago → EXCLUDED (window)
	insertOrder(t, s, ctx, wsID, prof3, 500000, "paid", 4) // sent+6d, in-window → EXCLUDED (not opted-in)
	// Only p1 and p2 are opted-in marketing contacts — the cohort we actually messaged.
	insertContact(t, s, ctx, wsID, p1, "In-window opted-in", "opted_in")
	insertContact(t, s, ctx, wsID, p2, "Out-of-window", "opted_in")
	// p3 has NO opted-in contact, so its in-window order is not attributable.

	sentAt := time.Now().UTC().Add(-10 * 24 * time.Hour)
	aud, _ := json.Marshal(map[string]any{
		"phones": []string{p1, p2, p3}, "count": 3, "opted_in_count": 5, "sent_at": sentAt,
	})
	var recID string
	if err := s.pool.QueryRow(ctx,
		`insert into recommendations (workspace_id, capability_id, status, created_at, acted_at, audience, outcome)
		 values ($1,'winback_whatsapp','executed', now()-make_interval(days=>10), now()-make_interval(days=>10), $2::jsonb, '{}'::jsonb)
		 returning id`, wsID, aud).Scan(&recID); err != nil {
		t.Fatal(err)
	}

	if err := s.ComputeOutcomes(wsID); err != nil {
		t.Fatal(err)
	}
	var sent, returned, revenue int64
	var final bool
	if err := s.pool.QueryRow(ctx,
		`select (outcome->>'sent')::int, (outcome->>'returned')::int,
		        (outcome->>'revenue_paise')::bigint, (outcome->>'final')::bool
		   from recommendations where id=$1`, recID).Scan(&sent, &returned, &revenue, &final); err != nil {
		t.Fatal(err)
	}
	if sent != 5 {
		t.Errorf("sent = %d, want 5 (= audience.opted_in_count)", sent)
	}
	if returned != 1 {
		t.Errorf("returned = %d, want 1 (only the in-window opted-in buyer; day-8 out of window, p3 not opted-in)", returned)
	}
	if returned > sent {
		t.Errorf("returned (%d) must never exceed sent (%d)", returned, sent)
	}
	if revenue != 150000 {
		t.Errorf("revenue_paise = %d, want 150000 (only the in-window opted-in buyer)", revenue)
	}
	if !final {
		t.Error("final should be true: the send anchor is >7 days old (window closed)")
	}
}

// TestLinkRecommendationCampaignAtomicLive proves the atomic-link guarantee: the first
// link claims the campaign; a second link (simulating the losing side of a concurrent
// double-click, which created its OWN draft campaign) does NOT overwrite the linkage —
// it returns the first campaign_id, the rec still points at the first campaign, and the
// second (orphan) draft campaign is cleaned up. Exactly one campaign survives.
func TestLinkRecommendationCampaignAtomicLive(t *testing.T) {
	s, ctx := openExecStore(t)
	wsID := execWS(t, s, ctx)

	draftCampaign := func() string {
		var id string
		if err := s.pool.QueryRow(ctx,
			`insert into marketing_campaigns (workspace_id, name, status) values ($1,'brain draft','draft') returning id`,
			wsID).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	campA, campB := draftCampaign(), draftCampaign()

	var recID string
	if err := s.pool.QueryRow(ctx,
		`insert into recommendations (workspace_id, capability_id, status) values ($1,'winback_whatsapp','approved') returning id`,
		wsID).Scan(&recID); err != nil {
		t.Fatal(err)
	}

	// First link wins and returns its own campaign_id.
	got, err := s.LinkRecommendationCampaign(wsID, recID, intel.RecAudience{Count: 1, OptedInCount: 1, CampaignID: campA})
	if err != nil {
		t.Fatal(err)
	}
	if got != campA {
		t.Errorf("first link returned %q, want the claimed campaign %q", got, campA)
	}

	// Second (losing) link: conditional update matches 0 rows → rec keeps campA; the
	// caller is handed campA back to reuse, and campB (the orphan draft) is deleted.
	got2, err := s.LinkRecommendationCampaign(wsID, recID, intel.RecAudience{Count: 1, OptedInCount: 1, CampaignID: campB})
	if err != nil {
		t.Fatal(err)
	}
	if got2 != campA {
		t.Errorf("losing link returned %q, want the existing %q (never the second campaign)", got2, campA)
	}

	var linked string
	if err := s.pool.QueryRow(ctx,
		`select coalesce(audience->>'campaign_id','') from recommendations where id=$1`, recID).Scan(&linked); err != nil {
		t.Fatal(err)
	}
	if linked != campA {
		t.Errorf("rec.audience.campaign_id = %q, want %q (linkage never overwritten)", linked, campA)
	}
	// campA survives, campB (orphan) is gone → exactly one campaign remains.
	if n := countRows(t, s, ctx, `select count(*) from marketing_campaigns where id=$1`, campA); n != 1 {
		t.Errorf("campA rows = %d, want 1 (the linked campaign survives)", n)
	}
	if n := countRows(t, s, ctx, `select count(*) from marketing_campaigns where id=$1`, campB); n != 0 {
		t.Errorf("campB rows = %d, want 0 (the orphan draft is cleaned up)", n)
	}
}

// TestOutcomeProofExcludesCrossSellLive proves the S5 proof strip ignores cross-sell
// recs: a billing-lane click is an owner upgrade, not customer work, so it must never
// inflate actions_7d or the returned/revenue totals.
func TestOutcomeProofExcludesCrossSellLive(t *testing.T) {
	s, ctx := openExecStore(t)
	wsID := execWS(t, s, ctx)

	exec := func(cap string, outcome string) {
		if _, err := s.pool.Exec(ctx,
			`insert into recommendations (workspace_id, capability_id, title, status, outcome, acted_at)
			 values ($1,$2,'x','executed',$3::jsonb, now())`, wsID, cap, outcome); err != nil {
			t.Fatal(err)
		}
	}
	exec("winback_whatsapp", `{"returned":3,"revenue_paise":250000}`) // a real action, counts
	exec("crosssell_website", `{}`)                                   // a cross-sell click, excluded

	p, err := s.OutcomeProof(wsID)
	if err != nil {
		t.Fatal(err)
	}
	if p.Actions7d != 1 {
		t.Errorf("actions_7d = %d, want 1 (cross-sell excluded)", p.Actions7d)
	}
	if p.CustomersReturned != 3 || p.RevenuePaise != 250000 {
		t.Errorf("proof totals = %d returned / %d paise, want 3 / 250000", p.CustomersReturned, p.RevenuePaise)
	}
}

// countRows scans a single count(*) query.
func countRows(t *testing.T, s *PostgresStore, ctx context.Context, q string, args ...any) int {
	t.Helper()
	var n int
	if err := s.pool.QueryRow(ctx, q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestComputeOutcomesReconcileLive proves step (1): an approved rec whose linked
// campaign has left draft flips to executed and freezes sent_at from the campaign's
// updated_at (single source).
func TestComputeOutcomesReconcileLive(t *testing.T) {
	s, ctx := openExecStore(t)
	wsID := execWS(t, s, ctx)

	var campID string
	if err := s.pool.QueryRow(ctx,
		`insert into marketing_campaigns (workspace_id, name, status) values ($1,'c','sending') returning id`,
		wsID).Scan(&campID); err != nil {
		t.Fatal(err)
	}
	aud, _ := json.Marshal(map[string]any{"phones": []string{}, "count": 0, "opted_in_count": 0, "campaign_id": campID})
	var recID string
	if err := s.pool.QueryRow(ctx,
		`insert into recommendations (workspace_id, capability_id, status, created_at, audience, outcome)
		 values ($1,'winback_whatsapp','approved', now(), $2::jsonb, '{}'::jsonb) returning id`,
		wsID, aud).Scan(&recID); err != nil {
		t.Fatal(err)
	}

	if err := s.ComputeOutcomes(wsID); err != nil {
		t.Fatal(err)
	}
	var status, sentAt string
	if err := s.pool.QueryRow(ctx,
		`select status, coalesce(audience->>'sent_at','') from recommendations where id=$1`, recID).
		Scan(&status, &sentAt); err != nil {
		t.Fatal(err)
	}
	if status != "executed" {
		t.Errorf("status = %q, want executed (campaign left draft)", status)
	}
	if sentAt == "" {
		t.Error("sent_at should be frozen from the campaign's updated_at")
	}
}

// TestComputeOutcomesReconcileFreezesActualCohortLive proves the learning-loop cohort
// freeze: at reconcile the frozen audience.phones + opted_in_count are OVERWRITTEN from
// the campaign's ACTUAL sends (a dynamic-segment campaign resolves fresh at send, so the
// draft-time cohort we linked can diverge), counting only phones that reached sent /
// delivered / read, distinct — and it happens exactly once (guarded on status=approved).
func TestComputeOutcomesReconcileFreezesActualCohortLive(t *testing.T) {
	s, ctx := openExecStore(t)
	wsID := execWS(t, s, ctx)

	var campID string
	if err := s.pool.QueryRow(ctx,
		`insert into marketing_campaigns (workspace_id, name, status) values ($1,'dynamic seg','sending') returning id`,
		wsID).Scan(&campID); err != nil {
		t.Fatal(err)
	}
	send := func(phone, status string) {
		if _, err := s.pool.Exec(ctx,
			`insert into marketing_campaign_sends (campaign_id, workspace_id, phone, status) values ($1,$2,$3,$4)`,
			campID, wsID, phone, status); err != nil {
			t.Fatal(err)
		}
	}
	sentA, sentB := "919833330001", "919833330002"
	send(sentA, "sent")
	send(sentA, "delivered")        // same phone twice → distinct collapses it
	send(sentB, "read")
	send("919833330009", "failed")  // never actually reached → excluded

	// Linked at DRAFT time with a DIVERGENT cohort (a phone that was never actually sent
	// to, and a wrong opted-in count) — the segment resolved fresh at send.
	aud, _ := json.Marshal(map[string]any{
		"phones": []string{"919800000000"}, "count": 1, "opted_in_count": 1, "campaign_id": campID,
	})
	var recID string
	if err := s.pool.QueryRow(ctx,
		`insert into recommendations (workspace_id, capability_id, status, audience, outcome)
		 values ($1,'launch_campaign','approved',$2::jsonb,'{}'::jsonb) returning id`,
		wsID, aud).Scan(&recID); err != nil {
		t.Fatal(err)
	}

	readCohort := func() (status, sentAt string, phones []string, optedIn int) {
		var phonesJSON string
		if err := s.pool.QueryRow(ctx,
			`select status, coalesce(audience->>'sent_at',''),
			        coalesce(audience->'phones','[]')::text,
			        coalesce((audience->>'opted_in_count')::int,0)
			   from recommendations where id=$1`, recID).Scan(&status, &sentAt, &phonesJSON, &optedIn); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(phonesJSON), &phones); err != nil {
			t.Fatal(err)
		}
		sort.Strings(phones)
		return
	}

	if err := s.ComputeOutcomes(wsID); err != nil {
		t.Fatal(err)
	}
	status, sentAt, phones, optedIn := readCohort()
	if status != "executed" {
		t.Errorf("status = %q, want executed", status)
	}
	if sentAt == "" {
		t.Error("sent_at should be frozen from the campaign's updated_at")
	}
	if optedIn != 2 {
		t.Errorf("opted_in_count = %d, want 2 (the two actually-reached phones)", optedIn)
	}
	if len(phones) != 2 || phones[0] != sentA || phones[1] != sentB {
		t.Errorf("frozen cohort = %v, want the actual sends [%s %s] (draft-time cohort discarded)", phones, sentA, sentB)
	}

	// Idempotent: a second run must NOT re-freeze (reconcile is guarded on status=approved).
	if err := s.ComputeOutcomes(wsID); err != nil {
		t.Fatal(err)
	}
	status2, sentAt2, phones2, optedIn2 := readCohort()
	if status2 != "executed" || sentAt2 != sentAt || optedIn2 != 2 || len(phones2) != 2 {
		t.Errorf("second run changed the frozen cohort: status=%q sent_at=%q opted_in=%d phones=%v",
			status2, sentAt2, optedIn2, phones2)
	}
}

// TestCapabilityFeedbackNullTolerantLive proves the learning-signal aggregate tolerates
// legacy/empty outcome blobs: a rec whose outcome predates the sent/returned keys (the
// old {draft_message,…} stash) contributes 0 and never cast-errors; approve/dismiss
// counts and the send-history sums are correct.
func TestCapabilityFeedbackNullTolerantLive(t *testing.T) {
	s, ctx := openExecStore(t)
	wsID := execWS(t, s, ctx)

	ins := func(cap, status, outcome string) {
		if _, err := s.pool.Exec(ctx,
			`insert into recommendations (workspace_id, capability_id, status, outcome) values ($1,$2,$3,$4::jsonb)`,
			wsID, cap, status, outcome); err != nil {
			t.Fatal(err)
		}
	}
	// approved + executed both count as "approved"; the legacy blob has NO sent/returned.
	ins("winback_whatsapp", "approved", `{"draft_message":"hi","audience_count":3}`) // legacy → 0
	ins("winback_whatsapp", "executed", `{"sent":10,"returned":4}`)                  // real send history
	ins("winback_whatsapp", "dismissed", `{}`)                                       // empty → 0

	fb, err := s.CapabilityFeedback(wsID)
	if err != nil {
		t.Fatalf("CapabilityFeedback must not cast-error on legacy blobs: %v", err)
	}
	f := fb["winback_whatsapp"]
	if f.Approved != 2 {
		t.Errorf("approved = %d, want 2 (approved + executed)", f.Approved)
	}
	if f.Dismissed != 1 {
		t.Errorf("dismissed = %d, want 1", f.Dismissed)
	}
	if f.Sent != 10 {
		t.Errorf("sent = %d, want 10 (legacy/empty blobs contribute 0)", f.Sent)
	}
	if f.Returned != 4 {
		t.Errorf("returned = %d, want 4", f.Returned)
	}
}

// TestSaveRecommendationDraftColumnLive proves the 0022 split: the drafted message
// lands in the dedicated `draft` column and `outcome` stays the empty object (it is
// now measured-results-only, never a draft stash), with status flipped to approved.
func TestSaveRecommendationDraftColumnLive(t *testing.T) {
	s, ctx := openExecStore(t)
	wsID := execWS(t, s, ctx)

	var recID string
	if err := s.pool.QueryRow(ctx,
		`insert into recommendations (workspace_id, capability_id, status) values ($1,'winback_whatsapp','suggested') returning id`,
		wsID).Scan(&recID); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveRecommendationDraft(wsID, recID, "Hi there, we miss you!"); err != nil {
		t.Fatal(err)
	}
	var draftMsg, outcomeText, status string
	if err := s.pool.QueryRow(ctx,
		`select coalesce(draft->>'message',''), outcome::text, status from recommendations where id=$1`, recID).
		Scan(&draftMsg, &outcomeText, &status); err != nil {
		t.Fatal(err)
	}
	if draftMsg != "Hi there, we miss you!" {
		t.Errorf("draft.message = %q, want the drafted text", draftMsg)
	}
	if outcomeText != "{}" {
		t.Errorf("outcome = %q, want {} (draft must NOT be written to outcome)", outcomeText)
	}
	if status != "approved" {
		t.Errorf("status = %q, want approved", status)
	}
}

// TestRecentRecommendationHistoryLive proves the agent-memory read (BRAIN_V2_PLAN §6):
// newest-first ordering, the `limit`, and the compact outcome summary — a sent action
// renders "sent, N came back · ₹X" (rupees pre-formatted by code), an unsent one renders
// "" so the agent prompt falls back to the status word.
func TestRecentRecommendationHistoryLive(t *testing.T) {
	s, ctx := openExecStore(t)
	wsID := execWS(t, s, ctx)

	insHist := func(title, cap, status string, createdDaysAgo int, outcome string) {
		if _, err := s.pool.Exec(ctx,
			`insert into recommendations (workspace_id, title, capability_id, status, created_at, outcome)
			 values ($1,$2,$3,$4, now()-make_interval(days=>$5), $6::jsonb)`,
			wsID, title, cap, status, createdDaysAgo, outcome); err != nil {
			t.Fatal(err)
		}
	}
	insHist("Win back quiet regulars", "winback_whatsapp", "executed", 0, `{"sent":42,"replied":9,"leads":6,"returned":3,"revenue_paise":240000}`)
	insHist("Ask for reviews", "request_review", "dismissed", 1, `{}`)
	insHist("Nudge unfinished orders", "abandoned_cart_nudge", "suggested", 2, `{}`)

	hist, err := s.RecentRecommendationHistory(wsID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(hist) != 3 {
		t.Fatalf("expected 3 history rows, got %d", len(hist))
	}
	// Newest first.
	if hist[0].Title != "Win back quiet regulars" || hist[2].Title != "Nudge unfinished orders" {
		t.Errorf("history not newest-first: %+v", hist)
	}
	// The sent action's outcome summary — the full engagement line, rupees pre-formatted
	// (240000 paise → ₹2,400).
	if want := "sent to 42, 9 replied, 6 leads, 3 came back · ₹2,400"; hist[0].Outcome != want {
		t.Errorf("outcome summary = %q, want %q", hist[0].Outcome, want)
	}
	// The dismissed action has no measurable outcome ⇒ empty (renderer shows the status).
	if hist[1].Outcome != "" || hist[1].Status != "dismissed" {
		t.Errorf("dismissed row: outcome=%q status=%q, want empty outcome + dismissed", hist[1].Outcome, hist[1].Status)
	}
	// The `limit` truncates to the newest N.
	top2, err := s.RecentRecommendationHistory(wsID, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(top2) != 2 || top2[1].Title != "Ask for reviews" {
		t.Errorf("limit=2 should return the 2 newest, got %+v", top2)
	}
}

// TestRecentDismissalsWindowLive proves the ≥14-day dismissal window feed (BRAIN_V2_PLAN
// §6): dismissals inside the window are counted per capability; a dismissal 15 days ago
// (outside the window) does NOT count; non-dismissed statuses never count.
func TestRecentDismissalsWindowLive(t *testing.T) {
	s, ctx := openExecStore(t)
	wsID := execWS(t, s, ctx)

	insDismiss := func(cap, status string, actedDaysAgo int) {
		if _, err := s.pool.Exec(ctx,
			`insert into recommendations (workspace_id, capability_id, status, acted_at)
			 values ($1,$2,$3, now()-make_interval(days=>$4))`,
			wsID, cap, status, actedDaysAgo); err != nil {
			t.Fatal(err)
		}
	}
	insDismiss("request_review", "dismissed", 2)   // in window
	insDismiss("request_review", "dismissed", 5)   // in window → count 2
	insDismiss("winback_whatsapp", "dismissed", 1) // in window → count 1
	insDismiss("launch_campaign", "dismissed", 15) // OUTSIDE the 14-day window → excluded
	insDismiss("recommend_upsell", "approved", 1)  // not a dismissal → excluded

	since := time.Now().Add(-14 * 24 * time.Hour)
	got, err := s.RecentDismissals(wsID, since)
	if err != nil {
		t.Fatal(err)
	}
	if got["request_review"] != 2 {
		t.Errorf("request_review dismissals = %d, want 2 (both in window)", got["request_review"])
	}
	if got["winback_whatsapp"] != 1 {
		t.Errorf("winback_whatsapp dismissals = %d, want 1", got["winback_whatsapp"])
	}
	if _, ok := got["launch_campaign"]; ok {
		t.Errorf("a dismissal 15 days ago must fall outside the 14-day window, got %d", got["launch_campaign"])
	}
	if _, ok := got["recommend_upsell"]; ok {
		t.Error("an approved (non-dismissed) rec must not count as a dismissal")
	}
}
