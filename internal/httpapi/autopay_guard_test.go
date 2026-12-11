package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/products"
)

// The autopay guard lives in the store: no AdjustEntitlement caller can unlink a
// running subscription without cancelling it at Razorpay first.
func TestAdjustEntitlementRefusesToDropRunningAutopay(t *testing.T) {
	e := newAdminQAEnv(t)
	for _, next := range []products.Entitlement{
		{SKU: products.WhatsApp, State: products.StateActive},
		{SKU: products.WhatsApp, State: products.StateActive, Period: "yearly", CurrentPeriodEnd: "2030-01-01T00:00:00Z"},
		{SKU: products.WhatsApp, State: products.StateCanceled, Period: products.PeriodMonthly},
		{SKU: products.WhatsApp, State: products.StateActive, Period: products.PeriodTrial, CurrentPeriodEnd: "2030-01-01T00:00:00Z"},
	} {
		e.linkAutopay(t, "sub_guard")
		if err := e.pg.AdjustEntitlement(e.ws, next); !errors.Is(err, products.ErrAutopayRunning) {
			t.Fatalf("%+v over a running autopay: err=%v, want ErrAutopayRunning", next, err)
		}
		if got := e.entitlement(t, products.WhatsApp); got == nil || got.RazorpaySubscriptionID != "sub_guard" ||
			got.State != products.StateActive || got.Period != products.PeriodMonthly {
			t.Fatalf("a refused adjust changed the row: %+v", got)
		}
	}
	// Keeping it active and monthly keeps the link.
	if err := e.pg.AdjustEntitlement(e.ws, products.Entitlement{SKU: products.WhatsApp, State: products.StateActive,
		Period: products.PeriodMonthly, CurrentPeriodEnd: "2030-02-01T00:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	if got := e.entitlement(t, products.WhatsApp); got == nil || got.RazorpaySubscriptionID != "sub_guard" || got.CurrentPeriodEnd == "" {
		t.Fatalf("monthly-over-monthly adjust: %+v", got)
	}
}

// A Pets trial over a lapsed Pets row whose subscription still runs cancels it
// at Razorpay first; with no billing client nothing is written.
func TestPetTrialCancelsRunningAutopayFirst(t *testing.T) {
	e := newAdminQAEnv(t)
	path := "/api/admin/workspaces/" + e.ws + "/pet/trial"
	lapsed := func(sub string) {
		t.Helper()
		if err := e.pg.SetEntitlement(e.ws, products.Entitlement{SKU: products.PetShop, State: products.StateCanceled,
			Period: products.PeriodMonthly, RazorpaySubscriptionID: sub}); err != nil {
			t.Fatal(err)
		}
	}

	lapsed("sub_pets_nobilling")
	e.s.billing = nil
	rec := e.do(t, http.MethodPost, path, `{"days":15}`)
	e.s.billing = e.rzp
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"code":"autopay_running"`) {
		t.Fatalf("no billing client: got %d (%s), want 409 autopay_running", rec.Code, rec.Body)
	}
	if got := e.entitlement(t, products.PetShop); got == nil || got.RazorpaySubscriptionID != "sub_pets_nobilling" || got.State != products.StateCanceled {
		t.Fatalf("row changed with no billing client: %+v", got)
	}

	lapsed("sub_pets_fail")
	e.rzp.err = errors.New("razorpay down")
	rec = e.do(t, http.MethodPost, path, `{"days":15}`)
	e.rzp.err = nil
	if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), `"code":"autopay_running"`) {
		t.Fatalf("razorpay refuses: got %d (%s), want 502 autopay_running", rec.Code, rec.Body)
	}
	if got := e.entitlement(t, products.PetShop); got == nil || got.RazorpaySubscriptionID != "sub_pets_fail" || got.Period != products.PeriodMonthly {
		t.Fatalf("row changed after a failed cancel: %+v", got)
	}

	lapsed("sub_pets_ok")
	if rec := e.do(t, http.MethodPost, path, `{"days":15}`); rec.Code != http.StatusOK {
		t.Fatalf("trial over a running autopay: got %d (%s), want 200", rec.Code, rec.Body)
	}
	if calls := e.rzp.cancelled(); len(calls) == 0 || calls[len(calls)-1] != "sub_pets_ok" {
		t.Fatalf("immediate cancel calls: %v, want the last one for sub_pets_ok", calls)
	}
	if !ledgerHasRef(t, e, products.PetShop, "sub_pets_ok") {
		t.Fatal("the cancelled subscription is not in the billing ledger")
	}
	if got := e.entitlement(t, products.PetShop); got == nil || got.RazorpaySubscriptionID != "" ||
		got.State != products.StateActive || got.Period != products.PeriodTrial {
		t.Fatalf("row after the trial: %+v", got)
	}
}

// H1/H2: no checkout while the product still bills monthly (a second charge),
// or is live with no end date (an admin lifetime grant).
func TestCheckoutRefusedOverAutopayOrLifetime(t *testing.T) {
	e := newBillingEnv(t)
	for _, c := range []struct {
		name   string
		row    *products.Entitlement
		period string
		want   int
		msg    string
	}{
		{"monthly over running monthly", &products.Entitlement{State: products.StateActive, Period: products.PeriodMonthly,
			CurrentPeriodEnd: "2030-01-01T00:00:00Z", RazorpaySubscriptionID: "sub_run"}, "monthly", http.StatusConflict, msgAlreadyOnAutopay},
		{"yearly over running monthly", &products.Entitlement{State: products.StateActive, Period: products.PeriodMonthly,
			CurrentPeriodEnd: "2030-01-01T00:00:00Z", RazorpaySubscriptionID: "sub_run"}, "yearly", http.StatusConflict, msgAlreadyOnAutopay},
		{"lifetime grant", &products.Entitlement{State: products.StateActive}, "yearly", http.StatusConflict, msgOpenEndedGrant},
		{"monthly ending at the cycle end", &products.Entitlement{State: products.StateActive, Period: products.PeriodMonthly,
			CurrentPeriodEnd: time.Now().AddDate(0, 0, 20).UTC().Format(time.RFC3339), RazorpaySubscriptionID: "sub_ending", CancelAtPeriodEnd: true}, "yearly", http.StatusOK, ""},
		{"lapsed yearly", &products.Entitlement{State: products.StateCanceled, Period: "yearly", CurrentPeriodEnd: "2020-01-01T00:00:00Z"}, "monthly", http.StatusOK, ""},
		{"no row", nil, "monthly", http.StatusOK, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			ws, err := e.pg.GetOrCreateWorkspace(randomTestUUID(t))
			if err != nil {
				t.Fatal(err)
			}
			if c.row != nil {
				c.row.SKU = products.WhatsApp
				if err := e.pg.SetEntitlement(ws.ID, *c.row); err != nil {
					t.Fatal(err)
				}
			}
			w := call(t, e.s.billingCheckout, ws.ID, map[string]string{"sku": "whatsapp", "period": c.period})
			if w.Code != c.want {
				t.Fatalf("got %d (%s), want %d", w.Code, w.Body, c.want)
			}
			if c.msg != "" && decode(t, w)["error"] != c.msg {
				t.Fatalf("body %s, want %q", w.Body, c.msg)
			}
		})
	}
}

// The Go rule (products.KeepsAutopay) and the store's SQL guard agree on every
// case: a write over a running monthly autopay keeps it only when it stays
// active, monthly and dated.
func TestKeepsAutopayMatchesSQLGuard(t *testing.T) {
	e := newAdminQAEnv(t)
	const end = "2030-02-01T00:00:00Z"
	monthlyRow := products.Entitlement{SKU: products.WhatsApp, State: products.StateActive, Period: products.PeriodMonthly,
		CurrentPeriodEnd: "2030-01-01T00:00:00Z", RazorpaySubscriptionID: "sub_rule"}
	yearlyRow := monthlyRow
	yearlyRow.Period = "yearly"
	for _, c := range []struct {
		name string
		cur  products.Entitlement
		next products.Entitlement
		want bool
	}{
		{"active monthly dated", monthlyRow, products.Entitlement{State: products.StateActive, Period: products.PeriodMonthly, CurrentPeriodEnd: end}, true},
		{"active monthly no end (lifetime)", monthlyRow, products.Entitlement{State: products.StateActive, Period: products.PeriodMonthly}, false},
		{"active monthly unreadable end", monthlyRow, products.Entitlement{State: products.StateActive, Period: products.PeriodMonthly, CurrentPeriodEnd: "soon"}, false},
		{"lifetime", monthlyRow, products.Entitlement{State: products.StateActive}, false},
		{"yearly", monthlyRow, products.Entitlement{State: products.StateActive, Period: "yearly", CurrentPeriodEnd: end}, false},
		{"trial", monthlyRow, products.Entitlement{State: products.StateActive, Period: products.PeriodTrial, CurrentPeriodEnd: end}, false},
		{"canceled monthly", monthlyRow, products.Entitlement{State: products.StateCanceled, Period: products.PeriodMonthly, CurrentPeriodEnd: end}, false},
		{"past_due monthly", monthlyRow, products.Entitlement{State: products.StatePastDue, Period: products.PeriodMonthly, CurrentPeriodEnd: end}, false},
		{"monthly over a non-monthly row", yearlyRow, products.Entitlement{State: products.StateActive, Period: products.PeriodMonthly, CurrentPeriodEnd: end}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			if err := e.pg.SetEntitlement(e.ws, c.cur); err != nil {
				t.Fatal(err)
			}
			c.next.SKU = products.WhatsApp
			goKeeps := products.KeepsAutopay(c.cur, c.next)
			err := e.pg.AdjustEntitlement(e.ws, c.next)
			if err != nil && !errors.Is(err, products.ErrAutopayRunning) {
				t.Fatal(err)
			}
			sqlKeeps := err == nil
			if goKeeps != c.want || sqlKeeps != c.want {
				t.Fatalf("Go rule keeps=%v, SQL guard keeps=%v, want %v", goKeeps, sqlKeeps, c.want)
			}
			got := e.entitlement(t, products.WhatsApp)
			if c.want && got.RazorpaySubscriptionID != "sub_rule" {
				t.Fatalf("a kept write dropped the link: %+v", got)
			}
			if !c.want && (got.RazorpaySubscriptionID != "sub_rule" || got.Period != c.cur.Period || got.State != c.cur.State) {
				t.Fatalf("a refused write changed the row: %+v", got)
			}
		})
	}
}

// R1 at the store: the compare-and-set writes refuse a row whose subscription
// is not the one the caller read (and cancelled).
func TestEntitlementCompareAndSet(t *testing.T) {
	e := newAdminQAEnv(t)
	e.linkAutopay(t, "sub_new")
	unlinked := products.Entitlement{SKU: products.WhatsApp, State: products.StateActive}
	if err := e.pg.SetEntitlementIf(e.ws, unlinked, "sub_old"); !errors.Is(err, products.ErrAutopayRunning) {
		t.Fatalf("set over another subscription: err=%v, want ErrAutopayRunning", err)
	}
	if err := e.pg.RemoveEntitlementIf(e.ws, products.WhatsApp, "sub_old"); !errors.Is(err, products.ErrAutopayRunning) {
		t.Fatalf("remove over another subscription: err=%v, want ErrAutopayRunning", err)
	}
	if got := e.entitlement(t, products.WhatsApp); got == nil || got.RazorpaySubscriptionID != "sub_new" || got.Period != products.PeriodMonthly {
		t.Fatalf("a refused CAS changed the row: %+v", got)
	}
	if err := e.pg.SetEntitlementIf(e.ws, unlinked, "sub_new"); err != nil {
		t.Fatalf("set over the expected subscription: %v", err)
	}
	if got := e.entitlement(t, products.WhatsApp); got == nil || got.RazorpaySubscriptionID != "" || got.Period != "" {
		t.Fatalf("CAS set did not write: %+v", got)
	}
	if err := e.pg.RemoveEntitlementIf(e.ws, products.WhatsApp, "sub_new"); err != nil {
		t.Fatalf("remove an unlinked row: %v", err)
	}
	if got := e.entitlement(t, products.WhatsApp); got != nil {
		t.Fatalf("row still present: %+v", got)
	}
	if err := e.pg.RemoveEntitlementIf(e.ws, products.WhatsApp, ""); err != nil {
		t.Fatalf("remove a missing row: %v", err)
	}
	if err := e.pg.RemoveEntitlementIf("00000000-0000-4000-8000-00000000beef", products.WhatsApp, ""); !errors.Is(err, products.ErrWorkspaceNotFound) {
		t.Fatalf("unknown workspace: err=%v", err)
	}
}

func ledgerHasRef(t *testing.T, e *adminQAEnv, sku products.SKU, ref string) bool {
	t.Helper()
	var ok bool
	if err := petPool(t).QueryRow(context.Background(),
		`select exists (select 1 from billing_events where workspace_id=$1 and sku=$2 and kind=$3 and razorpay_ref=$4)`,
		e.ws, string(sku), products.KindAdjustment, ref).Scan(&ok); err != nil {
		t.Fatal(err)
	}
	return ok
}

// L1: the cancel went through but the trial still could not start: the answer
// says the subscription was cancelled, and the ledger has it.
func TestPetTrialSaysWhenAutopayWasCancelledButTrialRefused(t *testing.T) {
	e := newAdminQAEnv(t)
	if err := e.pg.SetEntitlement(e.ws, products.Entitlement{SKU: products.PetShop, State: products.StateCanceled,
		Period: products.PeriodMonthly, RazorpaySubscriptionID: "sub_pets_then_linked"}); err != nil {
		t.Fatal(err)
	}
	// A new subscription lands while Razorpay cancels the old one.
	e.rzp.during = func() {
		_ = e.pg.SetEntitlement(e.ws, products.Entitlement{SKU: products.PetShop, State: products.StateCanceled,
			Period: products.PeriodMonthly, RazorpaySubscriptionID: "sub_pets_newer"})
	}
	defer func() { e.rzp.during = nil }()
	rec := e.do(t, http.MethodPost, "/api/admin/workspaces/"+e.ws+"/pet/trial", `{"days":15}`)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"code":"autopay_cancelled"`) ||
		!strings.Contains(rec.Body.String(), "was cancelled") {
		t.Fatalf("got %d (%s), want 409 autopay_cancelled saying it was cancelled", rec.Code, rec.Body)
	}
	if !ledgerHasRef(t, e, products.PetShop, "sub_pets_then_linked") {
		t.Fatal("the cancelled subscription is not in the billing ledger")
	}
	if got := e.entitlement(t, products.PetShop); got == nil || got.RazorpaySubscriptionID != "sub_pets_newer" {
		t.Fatalf("the newer subscription was overwritten: %+v", got)
	}
}

// L1 on the product grant: the cancel went through but a newer subscription
// blocked the write: the answer says the subscription was cancelled.
func TestAdminGrantSaysWhenAutopayWasCancelledButNotChanged(t *testing.T) {
	e := newAdminQAEnv(t)
	e.linkAutopay(t, "sub_grant_old")
	e.rzp.during = func() {
		_ = e.pg.SetEntitlement(e.ws, products.Entitlement{SKU: products.WhatsApp, State: products.StateActive,
			Period: products.PeriodMonthly, RazorpaySubscriptionID: "sub_grant_newer"})
	}
	defer func() { e.rzp.during = nil }()
	rec := e.do(t, http.MethodPut, "/api/admin/workspaces/"+e.ws+"/products/whatsapp", `{"state":"none"}`)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"code":"autopay_cancelled"`) {
		t.Fatalf("got %d (%s), want 409 autopay_cancelled", rec.Code, rec.Body)
	}
	if !ledgerHasRef(t, e, products.WhatsApp, "sub_grant_old") {
		t.Fatal("the cancelled subscription is not in the billing ledger")
	}
	if got := e.entitlement(t, products.WhatsApp); got == nil || got.RazorpaySubscriptionID != "sub_grant_newer" {
		t.Fatalf("the newer subscription was removed: %+v", got)
	}
}

// N1: a subscription Razorpay ended itself (mandate revoked, or completed)
// unlinks the row, so the owner can buy again; a halted one (past_due, still
// running) stays refused until the owner cancels it.
func TestCheckoutAfterRazorpayEndedTheSubscription(t *testing.T) {
	e := newBillingEnv(t)
	read := func(ws string) products.Entitlement {
		t.Helper()
		got, err := products.EntitlementFor(e.pg, ws, products.WhatsApp)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	checkout := func(ws, period string) int {
		t.Helper()
		return call(t, e.s.billingCheckout, ws, map[string]string{"sku": "whatsapp", "period": period}).Code
	}
	linked := func(t *testing.T, sub string) string {
		t.Helper()
		ws, err := e.pg.GetOrCreateWorkspace(randomTestUUID(t))
		if err != nil {
			t.Fatal(err)
		}
		if err := e.pg.SetEntitlement(ws.ID, products.Entitlement{SKU: products.WhatsApp, State: products.StateActive,
			Period: products.PeriodMonthly, CurrentPeriodEnd: "2030-01-01T00:00:00Z", RazorpaySubscriptionID: sub}); err != nil {
			t.Fatal(err)
		}
		return ws.ID
	}
	for _, event := range []string{"subscription.cancelled", "subscription.completed"} {
		t.Run(event, func(t *testing.T) {
			ws := linked(t, "sub_ended")
			if got := checkout(ws, "monthly"); got != http.StatusConflict {
				t.Fatalf("checkout while the autopay runs = %d, want 409", got)
			}
			if rec := postSubscriptionEvent(e.pg, ws, event, "sub_ended", 3); rec.Code != http.StatusOK {
				t.Fatalf("%s = %d %s", event, rec.Code, rec.Body)
			}
			if got := read(ws); got.State != products.StateCanceled || got.RazorpaySubscriptionID != "" ||
				got.Period != products.PeriodMonthly || got.CurrentPeriodEnd == "" {
				t.Fatalf("row after %s = %+v, want canceled, unlinked, period and end kept", event, got)
			}
			for _, period := range []string{"monthly", "yearly"} {
				if got := checkout(ws, period); got != http.StatusOK {
					t.Fatalf("%s checkout after %s = %d, want 200", period, event, got)
				}
			}
		})
	}
	t.Run("halted: past_due and still running stays refused", func(t *testing.T) {
		ws := linked(t, "sub_halted")
		if rec := postSubscriptionEvent(e.pg, ws, "subscription.halted", "sub_halted", 3); rec.Code != http.StatusOK {
			t.Fatalf("halted = %d %s", rec.Code, rec.Body)
		}
		if got := read(ws); got.State != products.StatePastDue || got.RazorpaySubscriptionID != "sub_halted" {
			t.Fatalf("row after halted = %+v", got)
		}
		if got := checkout(ws, "yearly"); got != http.StatusConflict {
			t.Fatalf("checkout on a halted autopay = %d, want 409", got)
		}
	})
	t.Run("a canceled row still carrying an id (written before unlinking) never blocks", func(t *testing.T) {
		ws := linked(t, "sub_legacy")
		if err := e.pg.SetEntitlement(ws, products.Entitlement{SKU: products.WhatsApp, State: products.StateCanceled,
			Period: products.PeriodMonthly, CurrentPeriodEnd: "2026-01-01T00:00:00Z", RazorpaySubscriptionID: "sub_legacy"}); err != nil {
			t.Fatal(err)
		}
		if got := checkout(ws, "monthly"); got != http.StatusOK {
			t.Fatalf("checkout on a canceled row = %d, want 200", got)
		}
	})
}

// N4: unlinking after a cancel writes only the link columns, so a renewal that
// landed during the Razorpay call is kept.
func TestCancelRunningKeepsAConcurrentRenewal(t *testing.T) {
	e := newAdminQAEnv(t)
	if err := e.pg.SetEntitlement(e.ws, products.Entitlement{SKU: products.WhatsApp, State: products.StatePastDue,
		Period: products.PeriodMonthly, CurrentPeriodEnd: "2026-01-01T00:00:00Z", RazorpaySubscriptionID: "sub_renewing"}); err != nil {
		t.Fatal(err)
	}
	e.rzp.during = func() {
		if rec := postSubscriptionEvent(e.pg, e.ws, "subscription.charged", "sub_renewing", 4); rec.Code != http.StatusOK {
			t.Errorf("charged = %d %s", rec.Code, rec.Body)
		}
	}
	defer func() { e.rzp.during = nil }()
	sub, err := products.AutopayGuard{Store: e.pg, Billing: e.rzp}.CancelRunning(context.Background(), e.ws, products.WhatsApp)
	if err != nil || sub != "sub_renewing" {
		t.Fatalf("CancelRunning: sub=%q err=%v", sub, err)
	}
	got := e.entitlement(t, products.WhatsApp)
	end, _ := time.Parse(time.RFC3339, got.CurrentPeriodEnd)
	if got.State != products.StateActive || !end.Equal(time.Unix(4102444800, 0)) ||
		got.RazorpaySubscriptionID != "" || got.CancelAtPeriodEnd {
		t.Fatalf("row = %+v, want the renewal kept (active, end 2100) and the link cleared", got)
	}
}

// N5: the webhook's state write matches the subscription id strictly: it never
// touches a row with no subscription (a fresh admin grant) or another one.
func TestSetSubscriptionStateIsStrict(t *testing.T) {
	e := newAdminQAEnv(t)
	grant := products.Entitlement{SKU: products.WhatsApp, State: products.StateActive}
	for _, row := range []products.Entitlement{grant, {SKU: products.WhatsApp, State: products.StateActive,
		Period: products.PeriodMonthly, CurrentPeriodEnd: "2030-01-01T00:00:00Z", RazorpaySubscriptionID: "sub_other"}} {
		if err := e.pg.SetEntitlement(e.ws, row); err != nil {
			t.Fatal(err)
		}
		for _, sub := range []string{"sub_x", ""} {
			if err := e.pg.SetSubscriptionState(e.ws, products.WhatsApp, sub, products.StateCanceled, true); !errors.Is(err, products.ErrAutopayRunning) {
				t.Fatalf("row %+v, sub %q: err=%v, want ErrAutopayRunning", row, sub, err)
			}
			if got := e.entitlement(t, products.WhatsApp); got == nil || got.State != row.State || got.RazorpaySubscriptionID != row.RazorpaySubscriptionID {
				t.Fatalf("row %+v changed to %+v", row, got)
			}
		}
	}
}
