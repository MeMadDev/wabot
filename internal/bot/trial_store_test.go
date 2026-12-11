package bot

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/products"
	"github.com/memaddev/wabot/internal/trial"
)

func entitlementOf(t *testing.T, s *PostgresStore, ws string, sku products.SKU) products.Entitlement {
	t.Helper()
	ents, err := s.Entitlements(ws)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		if e.SKU == sku {
			return e
		}
	}
	return products.Entitlement{}
}

// A free trial ends straight in canceled (never past_due) and keeps its period
// and end date; every other lapse still goes active → past_due → canceled.
func TestProcessLapsesTrialRule(t *testing.T) {
	s := knowledgeTestStore(t)
	past := time.Now().Add(-2 * time.Hour).UTC().Truncate(time.Second).Format(time.RFC3339)
	longPast := time.Now().AddDate(0, 0, -30).UTC().Format(time.RFC3339)
	future := time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
	set := func(sku products.SKU, period, end string) string {
		t.Helper()
		ws, _ := knowledgeWorkspace(t, s, "lapse")
		if err := s.SetEntitlement(ws, products.Entitlement{SKU: sku, State: products.StateActive, Period: period,
			CurrentPeriodEnd: end, RazorpaySubscriptionID: "sub_keep"}); err != nil {
			t.Fatal(err)
		}
		return ws
	}
	trialEnded := set(products.PetShop, products.PeriodTrial, past)
	trialRunning := set(products.PetShop, products.PeriodTrial, future)
	paidEnded := set(products.WhatsApp, "monthly", past)
	paidLongEnded := set(products.WhatsApp, "yearly", longPast)
	lifetime := set(products.WhatsApp, "", "")
	lifetimeTrialPeriod := set(products.PetShop, products.PeriodTrial, "")

	for i := 0; i < 2; i++ { // a second sweep changes nothing
		if err := s.ProcessLapses(7); err != nil {
			t.Fatal(err)
		}
		for _, c := range []struct {
			name, ws string
			sku      products.SKU
			want     products.State
		}{
			{"ended trial", trialEnded, products.PetShop, products.StateCanceled},
			{"running trial", trialRunning, products.PetShop, products.StateActive},
			{"paid, just ended", paidEnded, products.WhatsApp, products.StatePastDue},
			{"paid, past grace", paidLongEnded, products.WhatsApp, products.StateCanceled},
			{"lifetime", lifetime, products.WhatsApp, products.StateActive},
			{"trial without an end", lifetimeTrialPeriod, products.PetShop, products.StateActive},
		} {
			if got := entitlementOf(t, s, c.ws, c.sku).State; got != c.want {
				t.Errorf("sweep %d, %s: state %q, want %q", i+1, c.name, got, c.want)
			}
		}
	}
	got := entitlementOf(t, s, trialEnded, products.PetShop)
	if end, _ := time.Parse(time.RFC3339, got.CurrentPeriodEnd); got.Period != products.PeriodTrial ||
		got.RazorpaySubscriptionID != "sub_keep" || end.UTC().Format(time.RFC3339) != past {
		t.Errorf("ended trial row lost its facts: %+v", got)
	}
}

// One price: a live pet_shop row is a live WhatsApp plan (and nothing else);
// All-Access never grants pet_shop; a workspace without pet_shop is unchanged.
func TestPetShopTrialCoversWhatsApp(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	p := NewProcessor(nil, nil, nil, nil, nil, nil, nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	p.SetSendQuota(s)
	entitled := func(ws string, sku products.SKU) bool {
		t.Helper()
		ok, err := s.EntitledTo(ws, sku)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	unlivened := func(botID string) bool {
		t.Helper()
		ids, err := s.UnlivenedConnectedBots()
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range ids {
			if id == botID {
				return true
			}
		}
		return false
	}
	connect := func(ws, botID string) {
		t.Helper()
		if _, err := s.pool.Exec(ctx, `update bots set phone_number_id=$2 where id=$1`, botID, "pn-"+ws[:8]); err != nil {
			t.Fatal(err)
		}
	}

	// No pet_shop row: exactly the old behaviour.
	plain, plainBot := knowledgeWorkspace(t, s, "plain")
	connect(plain, plainBot)
	if !errors.Is(p.CheckWhatsAppSend(plain, 1), ErrWhatsAppNotLive) || entitled(plain, products.WhatsApp) || !unlivened(plainBot) {
		t.Fatal("a workspace with no plan must not be WhatsApp-live")
	}
	if err := s.SetEntitlement(plain, products.Entitlement{SKU: products.AllAccess, State: products.StateActive}); err != nil {
		t.Fatal(err)
	}
	if p.CheckWhatsAppSend(plain, 1) != nil || !entitled(plain, products.WhatsApp) || !entitled(plain, products.Website) || unlivened(plainBot) {
		t.Fatal("All-Access must still make the pillars live")
	}
	if entitled(plain, products.PetShop) {
		t.Fatal("All-Access must not grant pet_shop")
	}

	// Only a pet_shop trial row.
	shop, shopBot := knowledgeWorkspace(t, s, "shop")
	connect(shop, shopBot)
	if !errors.Is(p.CheckWhatsAppSend(shop, 1), ErrWhatsAppNotLive) {
		t.Fatal("not live before the trial")
	}
	grant, err := s.StartTrial(ctx, shop, products.PetShop, trial.EndsAt(time.Now(), 15), 15, VerticalPetShop, "admin-1")
	if err != nil {
		t.Fatal(err)
	}
	if grant.OwnWhatsApp || grant.Vertical != VerticalPetShop {
		t.Fatalf("grant = %+v", grant)
	}
	if err := p.CheckWhatsAppSend(shop, 1); err != nil {
		t.Fatalf("a pet_shop trial must pass the WhatsApp send gate: %v", err)
	}
	if !entitled(shop, products.WhatsApp) || !entitled(shop, products.PetShop) || unlivened(shopBot) {
		t.Fatal("a pet_shop trial must make WhatsApp + pet tools live")
	}
	if entitled(shop, products.Website) || entitled(shop, products.Reviews) {
		t.Fatal("pet_shop must cover WhatsApp only")
	}
	if ents, _ := s.Entitlements(shop); len(ents) != 1 {
		t.Fatalf("the trial must be one row, got %+v", ents)
	}
	if a, _ := s.WhatsAppAllowance(shop); a.Limit() != IncludedMonthlyMessages {
		t.Fatalf("trial quota = %d, want the standard allowance", a.Limit())
	}

	// The trial runs out: one sweep, and sends stop.
	if _, err := s.pool.Exec(ctx, `update workspace_products set current_period_end = now() - interval '1 minute'
		where workspace_id=$1`, shop); err != nil {
		t.Fatal(err)
	}
	if err := s.ProcessLapses(7); err != nil {
		t.Fatal(err)
	}
	if got := entitlementOf(t, s, shop, products.PetShop); got.State != products.StateCanceled || got.Period != products.PeriodTrial {
		t.Fatalf("after the sweep: %+v", got)
	}
	if !errors.Is(p.CheckWhatsAppSend(shop, 1), ErrWhatsAppNotLive) || entitled(shop, products.WhatsApp) || !unlivened(shopBot) {
		t.Fatal("after the trial ends, WhatsApp sends must stop")
	}
}

func TestTrialStore(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	sku := string(products.PetShop)
	ws, _ := knowledgeWorkspace(t, s, "trial")
	req := trial.Request{WorkspaceID: ws, SKU: sku, ShopName: "Happy Paws", City: "Noida", WhatsAppPhone: "919820012345",
		Note: "two counters", RequestedBy: "user-1"}

	if _, found, err := s.LatestTrialRequest(ctx, ws, sku); err != nil || found {
		t.Fatalf("no request yet: found=%v err=%v", found, err)
	}
	for _, id := range []string{"not-a-uuid", "00000000-0000-4000-8000-00000000dead"} {
		bad := req
		bad.WorkspaceID = id
		if _, err := s.CreateTrialRequest(ctx, bad); !errors.Is(err, trial.ErrNotFound) {
			t.Errorf("workspace %q: err = %v, want ErrNotFound", id, err)
		}
	}
	first, err := s.CreateTrialRequest(ctx, req)
	if err != nil || first.Status != trial.StatusOpen || first.ShopName != "Happy Paws" || first.CreatedAt.IsZero() {
		t.Fatalf("create = %+v, %v", first, err)
	}
	if open, err := s.CreateTrialRequest(ctx, req); !errors.Is(err, trial.ErrRequestOpen) || open.ID != first.ID {
		t.Fatalf("second create = %+v, %v; want the open request", open, err)
	}
	for _, id := range []string{"not-a-uuid", "00000000-0000-4000-8000-00000000dead"} {
		if err := s.DeclineTrialRequest(ctx, id, "admin-1"); !errors.Is(err, trial.ErrNotFound) {
			t.Errorf("decline %q: err = %v, want ErrNotFound", id, err)
		}
	}
	if err := s.DeclineTrialRequest(ctx, first.ID, "admin-1"); err != nil {
		t.Fatal(err)
	}
	if err := s.DeclineTrialRequest(ctx, first.ID, "admin-1"); !errors.Is(err, trial.ErrNotFound) {
		t.Fatalf("declining twice: %v", err)
	}
	// Answered today: the owner may ask again at once, and only once while it is open.
	second, err := s.CreateTrialRequest(ctx, req)
	if err != nil || second.ID == first.ID || second.Status != trial.StatusOpen {
		t.Fatalf("a new request the day the first was declined = %+v, %v", second, err)
	}
	if open, err := s.CreateTrialRequest(ctx, req); !errors.Is(err, trial.ErrRequestOpen) || open.ID != second.ID {
		t.Fatalf("asking again while the new one is open = %+v, %v; want ErrRequestOpen", open, err)
	}

	// A paid WhatsApp row sits next to the trial and must come out byte-identical.
	paid := products.Entitlement{SKU: products.WhatsApp, State: products.StateActive, Period: "monthly",
		CurrentPeriodEnd:       time.Now().Add(72 * time.Hour).UTC().Truncate(time.Second).Format(time.RFC3339),
		RazorpaySubscriptionID: "sub_paid", RazorpayOrderID: "order_paid", CancelAtPeriodEnd: true}
	if err := s.SetEntitlement(ws, paid); err != nil {
		t.Fatal(err)
	}
	paidBefore := entitlementOf(t, s, ws, products.WhatsApp)

	for _, id := range []string{"not-a-uuid", "00000000-0000-4000-8000-00000000dead"} {
		if _, err := s.StartTrial(ctx, id, products.PetShop, time.Now(), 15, VerticalPetShop, "admin-1"); !errors.Is(err, trial.ErrNotFound) {
			t.Errorf("start on %q: err = %v, want ErrNotFound", id, err)
		}
		if err := s.EndTrial(ctx, id, products.PetShop); !errors.Is(err, trial.ErrNotFound) {
			t.Errorf("end on %q: err = %v, want ErrNotFound", id, err)
		}
	}
	end := trial.EndsAt(time.Now(), 15)
	grant, err := s.StartTrial(ctx, ws, products.PetShop, end, 15, VerticalPetShop, "admin-1")
	if err != nil || !grant.OwnWhatsApp || grant.Vertical != VerticalPetShop {
		t.Fatalf("start = %+v, %v", grant, err)
	}
	got := entitlementOf(t, s, ws, products.PetShop)
	if gotEnd, _ := time.Parse(time.RFC3339, got.CurrentPeriodEnd); got.State != products.StateActive ||
		got.Period != products.PeriodTrial || !gotEnd.Equal(end) {
		t.Fatalf("trial row = %+v, want active/trial/%s", got, end)
	}
	if after := entitlementOf(t, s, ws, products.WhatsApp); after != paidBefore {
		t.Fatalf("the paid WhatsApp row changed:\n before %+v\n after  %+v", paidBefore, after)
	}
	var status, by string
	var days *int
	if err := s.pool.QueryRow(ctx, `select status, trial_days, resolved_by from trial_requests where id=$1`, second.ID).
		Scan(&status, &days, &by); err != nil || status != trial.StatusApproved || days == nil || *days != 15 || by != "admin-1" {
		t.Fatalf("request after the grant: %s %v %q %v", status, days, by, err)
	}
	if w, _ := s.GetWorkspace(ws); w.Vertical != VerticalPetShop {
		t.Fatalf("vertical = %q", w.Vertical)
	}

	// Extend: the end is replaced.
	longer := trial.EndsAt(time.Now(), 30)
	if _, err := s.StartTrial(ctx, ws, products.PetShop, longer, 30, VerticalPetShop, "admin-1"); err != nil {
		t.Fatal(err)
	}
	if gotEnd, _ := time.Parse(time.RFC3339, entitlementOf(t, s, ws, products.PetShop).CurrentPeriodEnd); !gotEnd.Equal(longer) {
		t.Fatalf("extended end = %s, want %s", gotEnd, longer)
	}

	// End now, twice (the second is a no-op that keeps the end date).
	if err := s.EndTrial(ctx, ws, products.PetShop); err != nil {
		t.Fatal(err)
	}
	ended := entitlementOf(t, s, ws, products.PetShop)
	if endedAt, _ := time.Parse(time.RFC3339, ended.CurrentPeriodEnd); ended.State != products.StateCanceled ||
		ended.Period != products.PeriodTrial || time.Since(endedAt) > time.Minute {
		t.Fatalf("ended trial = %+v", ended)
	}
	if err := s.EndTrial(ctx, ws, products.PetShop); err != nil {
		t.Fatal(err)
	}
	if again := entitlementOf(t, s, ws, products.PetShop); again != ended {
		t.Fatalf("ending twice changed the row: %+v → %+v", ended, again)
	}
	if after := entitlementOf(t, s, ws, products.WhatsApp); after != paidBefore {
		t.Fatalf("ending the trial changed the paid WhatsApp row: %+v", after)
	}
	recs, err := s.BillingHistory(ws)
	if err != nil {
		t.Fatal(err)
	}
	adjustments := 0
	for _, r := range recs {
		if r.SKU == sku && r.Kind == "adjustment" && r.Period == products.PeriodTrial {
			adjustments++
		}
	}
	if adjustments != 3 { // start, extend, end — not the no-op
		t.Fatalf("trial ledger rows = %d, want 3 (%+v)", adjustments, recs)
	}

	// A lifetime / paid pet_shop row is never turned into a trial, nor ended as one.
	lifetime, _ := knowledgeWorkspace(t, s, "lifetime")
	if err := s.SetEntitlement(lifetime, products.Entitlement{SKU: products.PetShop, State: products.StateActive}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.StartTrial(ctx, lifetime, products.PetShop, end, 15, "", "admin-1"); !errors.Is(err, trial.ErrPaidPlan) {
		t.Fatalf("trial over a lifetime grant: err = %v, want ErrPaidPlan", err)
	}
	if err := s.EndTrial(ctx, lifetime, products.PetShop); !errors.Is(err, trial.ErrPaidPlan) {
		t.Fatalf("ending a lifetime grant: err = %v, want ErrPaidPlan", err)
	}
	if got := entitlementOf(t, s, lifetime, products.PetShop); got.State != products.StateActive || got.Period != "" {
		t.Fatalf("lifetime grant changed: %+v", got)
	}
	if w, _ := s.GetWorkspace(lifetime); w.Vertical != VerticalNone {
		t.Fatalf("vertical set without pet mode: %q", w.Vertical)
	}

	// Another vertical is never overwritten, and nothing is written. Skips while
	// pet_shop is the only vertical the schema accepts.
	t.Run("vertical conflict", func(t *testing.T) {
		other, _ := knowledgeWorkspace(t, s, "other")
		if _, err := s.pool.Exec(ctx, `update workspaces set vertical='clinic' where id=$1`, other); err != nil {
			t.Skipf("cannot seed another vertical: %v", err)
		}
		if _, err := s.StartTrial(ctx, other, products.PetShop, end, 15, VerticalPetShop, "admin-1"); !errors.Is(err, trial.ErrVerticalConflict) {
			t.Fatalf("other vertical: err = %v, want ErrVerticalConflict", err)
		}
		if ents, _ := s.Entitlements(other); len(ents) != 0 {
			t.Fatalf("a refused trial wrote entitlements: %+v", ents)
		}
	})
}

// OwnWhatsApp follows liveEntitlementSQL: a WhatsApp free trial past its end
// (state still active, ProcessLapses not yet run) is not a plan of the
// workspace's own; a running one is.
func TestStartTrialOwnWhatsAppIgnoresEndedTrial(t *testing.T) {
	s := knowledgeTestStore(t)
	ctx := context.Background()
	for _, c := range []struct {
		name string
		end  string
		want bool
	}{
		{"ended", "now() - interval '1 minute'", false},
		{"running", "now() + interval '1 day'", true},
	} {
		ws, _ := knowledgeWorkspace(t, s, "own-"+c.name)
		if err := s.SetEntitlement(ws, products.Entitlement{SKU: products.WhatsApp, State: products.StateActive}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.pool.Exec(ctx, `update workspace_products set period=$2, current_period_end=`+c.end+`
			where workspace_id=$1 and sku='whatsapp'`, ws, products.PeriodTrial); err != nil {
			t.Fatal(err)
		}
		grant, err := s.StartTrial(ctx, ws, products.PetShop, trial.EndsAt(time.Now(), 15), 15, VerticalPetShop, "admin-1")
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if grant.OwnWhatsApp != c.want {
			t.Errorf("%s WhatsApp trial: OwnWhatsApp = %v, want %v", c.name, grant.OwnWhatsApp, c.want)
		}
	}
}
