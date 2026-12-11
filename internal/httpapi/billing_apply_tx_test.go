package httpapi

import (
	"context"
	"errors"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/products"
)

// smallPoolEnv is a paidConflictEnv whose store has a pool of conns connections.
func smallPoolEnv(t *testing.T, conns string) *adminQAEnv {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL (local test Postgres) to run")
	}
	t.Setenv("DATABASE_URL", url+"&pool_max_conns="+conns)
	e, _ := paidConflictEnv(t)
	return e
}

func liveBundle(t *testing.T, e *adminQAEnv) {
	t.Helper()
	for _, p := range products.Defaults {
		if p.SKU == products.AllAccess {
			p.Status = products.StatusLive
			if err := e.pg.SetPrice(p); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func checkoutFor(t *testing.T, e *adminQAEnv, ws, sku, period string) string {
	t.Helper()
	co := call(t, e.s.billingCheckout, ws, map[string]string{"sku": sku, "period": period})
	if co.Code != http.StatusOK {
		t.Fatalf("checkout %s %s = %d %s", sku, period, co.Code, co.Body)
	}
	out := decode(t, co)
	if id, _ := out["razorpay_subscription_id"].(string); id != "" {
		return id
	}
	id, _ := out["razorpay_order_id"].(string)
	return id
}

func ledgerRows(t *testing.T, ws, kind, ref string) (n int, amount int64) {
	t.Helper()
	if err := petPool(t).QueryRow(context.Background(),
		`select count(*), coalesce(sum(amount_paise), 0)::bigint from billing_events
		  where workspace_id=$1 and kind=$2 and ($3 = '' or razorpay_ref=$3)`, ws, kind, ref).Scan(&n, &amount); err != nil {
		t.Fatal(err)
	}
	return n, amount
}

func intentOutcome(t *testing.T, id string) string {
	t.Helper()
	var out *string
	if err := petPool(t).QueryRow(context.Background(),
		`select outcome from billing_intents where razorpay_id=$1`, id).Scan(&out); err != nil {
		t.Fatal(err)
	}
	if out == nil {
		return ""
	}
	return *out
}

// verifies of six workspaces at once, each cancelling a running
// subscription at a slow gateway, on a pool of three: every apply runs on its
// one transaction, so all finish and another tenant's read is not starved.
func TestParallelVerifiesDoNotWedgeTheSmallPool(t *testing.T) {
	e := smallPoolEnv(t, "3")
	const n = 6
	wss, ids := make([]string, n), make([]string, n)
	for i := range n {
		w, err := e.pg.GetOrCreateWorkspace(randomTestUUID(t))
		if err != nil {
			t.Fatal(err)
		}
		wss[i] = w.ID
		ids[i] = checkoutFor(t, e, w.ID, "whatsapp", "yearly")
		if err := e.pg.SetEntitlement(w.ID, products.Entitlement{SKU: products.WhatsApp, State: products.StateActive,
			Period: products.PeriodMonthly, CurrentPeriodEnd: "2030-01-01T00:00:00Z",
			RazorpaySubscriptionID: "sub_old_" + w.ID[:8]}); err != nil {
			t.Fatal(err)
		}
	}
	e.rzp.during = func() { time.Sleep(150 * time.Millisecond) }
	other, err := e.pg.GetOrCreateWorkspace(randomTestUUID(t))
	if err != nil {
		t.Fatal(err)
	}
	codes := make([]int, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	t0 := time.Now()
	for i := range n {
		wg.Go(func() {
			<-start
			codes[i] = call(t, e.s.billingVerify, wss[i], verifyBody(ids[i], false)).Code
		})
	}
	var otherDur time.Duration
	var otherErr error
	wg.Go(func() {
		<-start
		time.Sleep(100 * time.Millisecond) // the verifies hold every connection by now
		t1 := time.Now()
		_, otherErr = e.pg.Entitlements(other.ID)
		otherDur = time.Since(t1)
	})
	close(start)
	wg.Wait()
	elapsed := time.Since(t0)
	t.Logf("6 verifies on a pool of 3: codes=%v elapsed=%s; unrelated tenant read %s", codes, elapsed.Round(time.Millisecond), otherDur.Round(time.Millisecond))
	for i, c := range codes {
		if c != http.StatusOK {
			t.Errorf("verify %d = %d, want 200", i, c)
		}
	}
	if elapsed > 5*time.Second {
		t.Errorf("verifies took %s: the pool wedged", elapsed)
	}
	if otherErr != nil || otherDur > 2*time.Second {
		t.Errorf("unrelated tenant read = %s err=%v", otherDur, otherErr)
	}
	for i := range n {
		if r, _ := ledgerRows(t, wss[i], products.KindPurchase, ""); r != 1 {
			t.Errorf("workspace %d purchase rows = %d, want 1", i, r)
		}
	}
}

// Below the process gate (another instance): applies of one workspace's
// plans run one at a time under the advisory lock, though the pool (9: three
// apply slots) would let three run.
func TestApplyPlanIntentOnceSerializesTheWorkspace(t *testing.T) {
	e := smallPoolEnv(t, "9")
	const n = 6
	ids := make([]string, n)
	for i := range n {
		ids[i] = checkoutFor(t, e, e.ws, "whatsapp", "yearly")
	}
	var inside, most atomic.Int32
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_, errs[i] = e.pg.ApplyPlanIntentOnce(ctx, ids[i], func(tx bot.PlanApplyStore) (string, error) {
				now := inside.Add(1)
				for m := most.Load(); now > m && !most.CompareAndSwap(m, now); m = most.Load() {
				}
				defer inside.Add(-1)
				if _, err := tx.Entitlements(e.ws); err != nil {
					return "", err
				}
				time.Sleep(50 * time.Millisecond)
				return bot.IntentDiscarded, nil
			})
		})
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("apply %d: %v", i, err)
		}
	}
	if m := most.Load(); m != 1 {
		t.Fatalf("applies of one workspace ran %d at once, want 1", m)
	}
}

// a bundle and a pillar paid at once never leave two autopays.
func TestBundleAndPillarPaidAtOnceLeaveOneAutopay(t *testing.T) {
	e, _ := paidConflictEnv(t)
	liveBundle(t, e)
	const runs = 30
	for i := range runs {
		w, err := e.pg.GetOrCreateWorkspace(randomTestUUID(t))
		if err != nil {
			t.Fatal(err)
		}
		pillar := checkoutFor(t, e, w.ID, "whatsapp", "monthly")
		bundle := checkoutFor(t, e, w.ID, "all_access", "monthly")
		var wg sync.WaitGroup
		start := make(chan struct{})
		for _, id := range []string{pillar, bundle} {
			wg.Go(func() {
				<-start
				call(t, e.s.billingVerify, w.ID, verifyBody(id, true))
			})
		}
		close(start)
		wg.Wait()
		running := 0
		ents, err := e.pg.Entitlements(w.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, ent := range ents {
			if products.Live(ent.State) && products.RunningSubscription(ent) != "" {
				running++
			}
		}
		if running != 1 {
			t.Fatalf("run %d: %d running autopays, want 1: %+v", i, running, ents)
		}
	}
}

// a monthly checkout opened before a yearly plan was paid, and paid after
// it, is discarded: the year stays, the monthly autopay is stopped, and the
// refund owed is a ledger row (amount + payment id). (A quarterly one is
// added after the year: TestPaidTermExtendsFromItsEnd.)
func TestMonthlyCheckoutPaidAfterYearIsDiscarded(t *testing.T) {
	e, _ := paidConflictEnv(t)
	year := checkoutID(t, e, "whatsapp", "yearly")
	stale := checkoutID(t, e, "whatsapp", products.PeriodMonthly)
	if v := call(t, e.s.billingVerify, e.ws, verifyBody(year, false)); v.Code != http.StatusOK {
		t.Fatalf("yearly verify = %d %s", v.Code, v.Body)
	}
	yearRow := *e.entitlement(t, products.WhatsApp)
	v := call(t, e.s.billingVerify, e.ws, verifyBody(stale, true))
	if v.Code != http.StatusConflict || decode(t, v)["error"] != msgPlanPaidTerm {
		t.Fatalf("stale monthly verify = %d %s, want 409 paid term", v.Code, v.Body)
	}
	if got := *e.entitlement(t, products.WhatsApp); got != yearRow {
		t.Fatalf("row = %+v, want the year %+v", got, yearRow)
	}
	if calls := e.rzp.cancelled(); len(calls) != 1 || calls[0] != stale {
		t.Fatalf("cancel calls = %v, want only %s", calls, stale)
	}
	in, _ := e.pg.BillingIntent(stale)
	if n, amount := ledgerRows(t, e.ws, products.KindRefundOwed, "pay_"+stale); n != 1 || amount != in.AmountPaise {
		t.Fatalf("refund_owed rows = %d amount %d, want 1 of %d", n, amount, in.AmountPaise)
	}
	if got := intentOutcome(t, stale); got != bot.IntentDiscarded {
		t.Fatalf("stale outcome = %q", got)
	}
	if n, _ := ledgerRows(t, e.ws, products.KindPurchase, ""); n != 1 {
		t.Fatalf("purchase rows = %d, want 1 (the year)", n)
	}
}

// an apply that fails after its writes leaves nothing (no row
// change, no purchase row, no stamp); the retry applies once; later
// redeliveries keep the owner's cancel flag and never re-grant a revoke.
func TestFailedApplyRollsBackAndRetryAppliesOnce(t *testing.T) {
	e, _ := paidConflictEnv(t)
	sub := checkoutID(t, e, "whatsapp", "monthly")
	e.linkRunning(t, products.WhatsApp, "sub_A")
	in, err := e.pg.BillingIntent(sub)
	if err != nil {
		t.Fatal(err)
	}
	p := paidPlan{in: in, paymentRef: "pay_1", end: time.Now().AddDate(0, 1, 0)}
	crash := errors.New("crash after the writes")
	ran, err := e.pg.ApplyPlanIntentOnce(context.Background(), sub, func(tx bot.PlanApplyStore) (string, error) {
		if out, err := e.s.applyPlanFirstTime(context.Background(), tx, tx, p); err != nil || out != planApplied {
			t.Fatalf("apply in tx: %v %v", out, err)
		}
		return "", crash
	})
	if ran || !errors.Is(err, crash) {
		t.Fatalf("ApplyPlanIntentOnce = %v %v", ran, err)
	}
	if got := e.entitlement(t, products.WhatsApp); got.RazorpaySubscriptionID != "sub_A" {
		t.Fatalf("a rolled-back apply changed the row: %+v", got)
	}
	if n, _ := ledgerRows(t, e.ws, products.KindPurchase, ""); n != 0 {
		t.Fatalf("a rolled-back apply left %d purchase rows", n)
	}
	if got := intentOutcome(t, sub); got != "" {
		t.Fatalf("a rolled-back apply stamped %q", got)
	}
	for range 2 { // Razorpay retries, then redelivers
		if rec := postSubscriptionEventVia(e.s, e.ws, "subscription.charged", sub, 1); rec.Code != http.StatusOK {
			t.Fatalf("retry = %d %s", rec.Code, rec.Body)
		}
	}
	if n, _ := ledgerRows(t, e.ws, products.KindPurchase, ""); n != 1 {
		t.Fatalf("purchase rows = %d, want 1", n)
	}
	if got := e.entitlement(t, products.WhatsApp); got.RazorpaySubscriptionID != sub {
		t.Fatalf("retry did not link %s: %+v", sub, got)
	}
	if rec := call(t, e.s.billingCancel, e.ws, map[string]string{"sku": "whatsapp"}); rec.Code != http.StatusOK {
		t.Fatalf("owner cancel = %d %s", rec.Code, rec.Body)
	}
	if rec := postSubscriptionEventVia(e.s, e.ws, "subscription.charged", sub, 1); rec.Code != http.StatusOK {
		t.Fatalf("redelivery = %d", rec.Code)
	}
	if got := e.entitlement(t, products.WhatsApp); !got.CancelAtPeriodEnd {
		t.Fatalf("a redelivered first charge cleared the cancel flag: %+v", got)
	}
	if _, err := e.s.autopayGuard(e.pg).AdminSet(context.Background(), e.ws, products.WhatsApp, nil); err != nil {
		t.Fatal(err)
	}
	if rec := call(t, e.s.billingVerify, e.ws, verifyBody(sub, true)); rec.Code != http.StatusOK {
		t.Fatalf("replayed verify = %d", rec.Code)
	}
	if got := e.entitlement(t, products.WhatsApp); got != nil {
		t.Fatalf("a replay re-granted a revoked plan: %+v", got)
	}
}

// A checkout applied by a build before 0069 (purchase in the ledger, intent
// never stamped) is a replay: nothing is written again.
func TestPurchaseInLedgerBeforeStampIsAReplay(t *testing.T) {
	e, _ := paidConflictEnv(t)
	order := checkoutID(t, e, "whatsapp", "yearly")
	if err := e.pg.LogBilling(e.ws, products.BillingEvent{SKU: products.WhatsApp, Kind: products.KindPurchase,
		AmountPaise: 1, Period: "yearly", RazorpayRef: "pay_" + order}); err != nil {
		t.Fatal(err)
	}
	if v := call(t, e.s.billingVerify, e.ws, verifyBody(order, false)); v.Code != http.StatusOK || decode(t, v)["applied"] != false {
		t.Fatalf("verify = %d %s, want 200 not applied", v.Code, v.Body)
	}
	if got := e.entitlement(t, products.WhatsApp); got != nil {
		t.Fatalf("an already-recorded purchase was written again: %+v", got)
	}
	if got := intentOutcome(t, order); got != bot.IntentApplied {
		t.Fatalf("outcome = %q, want applied", got)
	}
}

// a newer checkout that was discarded (covered by a billing bundle)
// does not supersede an older one paid once the bundle stops billing.
func TestDiscardedCheckoutDoesNotSupersede(t *testing.T) {
	e, _ := paidConflictEnv(t)
	liveBundle(t, e)
	bundle := checkoutID(t, e, "all_access", "monthly")
	older := checkoutID(t, e, "whatsapp", "yearly")
	newer := checkoutID(t, e, "whatsapp", "monthly")
	if v := call(t, e.s.billingVerify, e.ws, verifyBody(bundle, true)); v.Code != http.StatusOK {
		t.Fatalf("bundle verify = %d %s", v.Code, v.Body)
	}
	if v := call(t, e.s.billingVerify, e.ws, verifyBody(newer, true)); v.Code != http.StatusConflict {
		t.Fatalf("covered verify = %d %s, want 409", v.Code, v.Body)
	}
	if rec := call(t, e.s.billingCancel, e.ws, map[string]string{"sku": "all_access"}); rec.Code != http.StatusOK {
		t.Fatalf("bundle cancel = %d %s", rec.Code, rec.Body)
	}
	if v := call(t, e.s.billingVerify, e.ws, verifyBody(older, false)); v.Code != http.StatusOK {
		t.Fatalf("older yearly verify = %d %s, want 200 (the newer one was discarded)", v.Code, v.Body)
	}
	if got := e.entitlement(t, products.WhatsApp); got == nil || got.RazorpayOrderID != older {
		t.Fatalf("row = %+v, want the yearly %s", got, older)
	}
}

// a late renewal or activation of a subscription the owner set to end
// keeps cancel_at_period_end.
func TestLateSubscriptionEventKeepsCancelFlag(t *testing.T) {
	for _, ev := range []string{"subscription.charged", "subscription.activated"} {
		t.Run(ev, func(t *testing.T) {
			e, _ := paidConflictEnv(t)
			sub := checkoutID(t, e, "whatsapp", "monthly")
			if v := call(t, e.s.billingVerify, e.ws, verifyBody(sub, true)); v.Code != http.StatusOK {
				t.Fatalf("verify = %d", v.Code)
			}
			if rec := call(t, e.s.billingCancel, e.ws, map[string]string{"sku": "whatsapp"}); rec.Code != http.StatusOK {
				t.Fatalf("cancel = %d", rec.Code)
			}
			if rec := postSubscriptionEventVia(e.s, e.ws, ev, sub, 2); rec.Code != http.StatusOK {
				t.Fatalf("%s = %d", ev, rec.Code)
			}
			if got := e.entitlement(t, products.WhatsApp); !got.CancelAtPeriodEnd || got.RazorpaySubscriptionID != sub {
				t.Fatalf("row = %+v, want still ending at the cycle end", got)
			}
		})
	}
}

// The verify route is rate limited per workspace.
func TestVerifyRateLimitedPerWorkspace(t *testing.T) {
	e, _ := paidConflictEnv(t)
	body := verifyBody("order_none", false)
	got429 := false
	for range 12 {
		if call(t, e.s.billingVerify, e.ws, body).Code == http.StatusTooManyRequests {
			got429 = true
		}
	}
	if !got429 {
		t.Fatal("12 verifies in a minute were never limited")
	}
	other, _ := e.pg.GetOrCreateWorkspace(randomTestUUID(t))
	if c := call(t, e.s.billingVerify, other.ID, body).Code; c == http.StatusTooManyRequests {
		t.Fatal("another workspace was limited")
	}
}

// keyedGate: one holder per key; a waiter gives up with its context.
func TestKeyedGate(t *testing.T) {
	g := keyedGate{held: map[string]chan struct{}{}}
	unlock, err := g.lock(context.Background(), "a")
	if err != nil {
		t.Fatal(err)
	}
	if u, err := g.lock(context.Background(), "b"); err != nil {
		t.Fatal(err)
	} else {
		u()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := g.lock(ctx, "a"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("second holder of a: err=%v, want deadline", err)
	}
	go func() { time.Sleep(10 * time.Millisecond); unlock() }()
	u, err := g.lock(context.Background(), "a")
	if err != nil {
		t.Fatal(err)
	}
	u()
}

// Checkout and apply answer the paid-term rule the same way: a plan the
// checkout refuses over a live paid term is refused at apply too (and the
// payment discarded), and one it allows applies.
func TestPaidTermRuleSameAtCheckoutAndApply(t *testing.T) {
	e, _ := paidConflictEnv(t)
	now := time.Now()
	paid := func(period string, left time.Duration) products.Entitlement {
		return products.Entitlement{SKU: products.WhatsApp, State: products.StateActive, Period: period,
			CurrentPeriodEnd: now.Add(left).UTC().Format(time.RFC3339)}
	}
	day := 24 * time.Hour
	for _, c := range []struct {
		name    string
		held    products.Entitlement
		buy     string
		refused bool
	}{
		{"monthly over a paid year", paid("yearly", 300*day), products.PeriodMonthly, true},
		{"quarter over a paid year", paid("yearly", 300*day), "quarterly", false},
		{"quarter over a year ending soon", paid("yearly", 30*day), "quarterly", false},
		{"year over a paid year", paid("yearly", 300*day), "yearly", false},
		{"year over a paid quarter", paid("quarterly", 60*day), "yearly", false},
		{"monthly over an ended year", paid("yearly", -day), products.PeriodMonthly, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, err := e.pg.GetOrCreateWorkspace(randomTestUUID(t))
			if err != nil {
				t.Fatal(err)
			}
			if err := e.pg.SetEntitlement(w.ID, c.held); err != nil {
				t.Fatal(err)
			}
			co := call(t, e.s.billingCheckout, w.ID, map[string]string{"sku": "whatsapp", "period": c.buy})
			if refused := co.Code == http.StatusConflict; refused != c.refused || (!refused && co.Code != http.StatusOK) {
				t.Fatalf("checkout = %d %s, want refused=%v", co.Code, co.Body, c.refused)
			}
			// The same purchase paid on a checkout opened before the term was.
			id := "pt_" + w.ID[:8]
			if err := e.pg.SaveBillingIntent(bot.BillingIntent{RazorpayID: id, WorkspaceID: w.ID, Kind: bot.IntentKindPlan,
				SKU: string(products.WhatsApp), Period: c.buy, AmountPaise: 99900}); err != nil {
				t.Fatal(err)
			}
			v := call(t, e.s.billingVerify, w.ID, verifyBody(id, c.buy == products.PeriodMonthly))
			want := http.StatusOK
			if c.refused {
				want = http.StatusConflict
			}
			if v.Code != want || (c.refused && decode(t, v)["error"] != msgPlanPaidTerm) {
				t.Fatalf("apply = %d %s, want %d", v.Code, v.Body, want)
			}
			heldEnd, _ := time.Parse(time.RFC3339, c.held.CurrentPeriodEnd)
			if c.refused || c.buy == products.PeriodMonthly || !heldEnd.After(now) {
				return
			}
			ents, err := e.pg.Entitlements(w.ID)
			if err != nil || len(ents) != 1 {
				t.Fatalf("rows = %+v err=%v", ents, err)
			}
			if end, want := ents[0].CurrentPeriodEnd, heldEnd.AddDate(0, products.TermMonths[c.buy], 0); !sameInstant(end, want) {
				t.Fatalf("end = %s, want the paid end + the term = %s", end, want)
			}
		})
	}
}

// cycleEndHook runs during the owner's cancel-at-cycle-end call to Razorpay.
type cycleEndHook struct {
	*cancelRecorder
	during func()
}

func (h *cycleEndHook) CancelSubscription(context.Context, string) error {
	if f := h.during; f != nil {
		h.during = nil
		f()
	}
	return nil
}

// A newer paid plan applied while Razorpay is cancelling the old one at the
// cycle end keeps its row: the cancel writes only the flag, and only on the
// subscription it cancelled.
func TestOwnerCancelDoesNotOverwriteAPlanAppliedMeanwhile(t *testing.T) {
	e, _ := paidConflictEnv(t)
	a := checkoutID(t, e, "whatsapp", "monthly")
	b := checkoutID(t, e, "whatsapp", "monthly")
	if v := call(t, e.s.billingVerify, e.ws, verifyBody(a, true)); v.Code != http.StatusOK {
		t.Fatalf("verify a = %d", v.Code)
	}
	hook := &cycleEndHook{cancelRecorder: e.rzp}
	verifyB := 0
	hook.during = func() { verifyB = call(t, e.s.billingVerify, e.ws, verifyBody(b, true)).Code }
	e.s.billing = hook
	defer func() { e.s.billing = e.rzp }()
	c := call(t, e.s.billingCancel, e.ws, map[string]string{"sku": "whatsapp"})
	got := e.entitlement(t, products.WhatsApp)
	if verifyB != http.StatusOK || got.RazorpaySubscriptionID != b || got.CancelAtPeriodEnd {
		t.Fatalf("verify b = %d, row = %+v, want b linked and still renewing", verifyB, got)
	}
	if c.Code != http.StatusConflict || decode(t, c)["error"] != msgPlanChangedDuringCancel {
		t.Fatalf("cancel = %d %s, want 409 plan changed", c.Code, c.Body)
	}
	// With nothing in between, the cancel sets only the flag.
	if c := call(t, e.s.billingCancel, e.ws, map[string]string{"sku": "whatsapp"}); c.Code != http.StatusOK {
		t.Fatalf("cancel b = %d %s", c.Code, c.Body)
	}
	if got := e.entitlement(t, products.WhatsApp); !got.CancelAtPeriodEnd || got.RazorpaySubscriptionID != b {
		t.Fatalf("row = %+v, want b set to end", got)
	}
}

// slowGateway delays every immediate cancel, outside any test lock.
type slowGateway struct {
	*cancelRecorder
	delay time.Duration
}

func (g *slowGateway) CancelSubscriptionNow(ctx context.Context, id string) error {
	select {
	case <-time.After(g.delay):
	case <-ctx.Done():
		return ctx.Err()
	}
	return g.cancelRecorder.CancelSubscriptionNow(ctx, id)
}

// A slow gateway inside many workspaces' applies holds at most a share of the
// pool: another tenant's read still gets a connection at once.
func TestSlowGatewayLeavesPoolForOtherTenants(t *testing.T) {
	e := smallPoolEnv(t, "6")
	const n = 8
	wss, ids := make([]string, n), make([]string, n)
	for i := range n {
		w, err := e.pg.GetOrCreateWorkspace(randomTestUUID(t))
		if err != nil {
			t.Fatal(err)
		}
		wss[i], ids[i] = w.ID, checkoutFor(t, e, w.ID, "whatsapp", "yearly")
		e.ws = w.ID
		e.linkRunning(t, products.WhatsApp, "sub_slow_"+w.ID[:8])
	}
	e.s.billing = &slowGateway{cancelRecorder: e.rzp, delay: time.Second}
	defer func() { e.s.billing = e.rzp }()
	other, err := e.pg.GetOrCreateWorkspace(randomTestUUID(t))
	if err != nil {
		t.Fatal(err)
	}
	codes := make([]int, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Go(func() {
			<-start
			codes[i] = call(t, e.s.billingVerify, wss[i], verifyBody(ids[i], false)).Code
		})
	}
	var worst time.Duration
	wg.Go(func() {
		<-start
		time.Sleep(300 * time.Millisecond) // the applies are inside the gateway now
		for range 5 {
			t1 := time.Now()
			if _, err := e.pg.Entitlements(other.ID); err != nil {
				t.Errorf("other tenant: %v", err)
			}
			worst = max(worst, time.Since(t1))
			time.Sleep(200 * time.Millisecond)
		}
	})
	close(start)
	wg.Wait()
	t.Logf("8 applies, 1s gateway, pool 6: codes=%v; other tenant's slowest read %s", codes, worst.Round(time.Millisecond))
	for i, c := range codes {
		if c != http.StatusOK {
			t.Errorf("verify %d = %d", i, c)
		}
	}
	if worst > 300*time.Millisecond {
		t.Fatalf("another tenant waited %s for a connection", worst)
	}
}
