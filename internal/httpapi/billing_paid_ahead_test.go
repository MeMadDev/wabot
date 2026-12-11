package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/products"
)

// near: got is want within a minute (want is computed from the test's clock).
func near(got, want time.Time) bool {
	d := got.Sub(want)
	return d > -time.Minute && d < time.Minute
}

// an All-Access purchase cancels a pillar's running monthly autopay now (its
// cycle's refund is owed) and unlinks it; a yearly pillar plan bought after
// that starts from the payment, not after the refunded cycle (security P1).
func TestRefundedCycleIsNotCountedAsPaid(t *testing.T) {
	e, logs := paidConflictEnv(t)
	cycleEnd := time.Now().Add(20 * 24 * time.Hour).UTC().Truncate(time.Second)
	sub := "sub_P1_" + e.ws[:8]
	if err := e.pg.SetEntitlement(e.ws, products.Entitlement{SKU: products.WhatsApp, State: products.StateActive,
		Period: products.PeriodMonthly, CurrentPeriodEnd: cycleEnd.Format(time.RFC3339), RazorpaySubscriptionID: sub}); err != nil {
		t.Fatal(err)
	}
	aa := "order_AA_" + e.ws[:8]
	e.checkout(t, aa, products.AllAccess, "yearly")
	if v := call(t, e.s.billingVerify, e.ws, verifyBody(aa, false)); v.Code != http.StatusOK {
		t.Fatalf("All-Access verify = %d %s", v.Code, v.Body)
	}
	if calls := e.rzp.cancelled(); len(calls) != 1 || calls[0] != sub {
		t.Fatalf("cancel calls = %v, want the pillar's %s", calls, sub)
	}
	if !strings.Contains(logs.String(), "refund owed: cancelled a charged subscription") {
		t.Fatalf("no refund-owed log for the cancelled cycle:\n%s", logs)
	}
	if row := *e.entitlement(t, products.WhatsApp); row.RazorpaySubscriptionID != "" || row.CancelAtPeriodEnd {
		t.Fatalf("pillar row = %+v, want unlinked", row)
	}
	y := checkoutID(t, e, "whatsapp", "yearly")
	paidAt := time.Now()
	if v := call(t, e.s.billingVerify, e.ws, verifyBody(y, false)); v.Code != http.StatusOK {
		t.Fatalf("pillar yearly verify = %d %s", v.Code, v.Body)
	}
	if got, want := whatsappEnd(t, e, e.ws), paidAt.AddDate(1, 0, 0); !near(got, want) {
		t.Fatalf("pillar yearly ends %s, want a year from the payment %s (the refunded cycle ended %s)", got, want, cycleEnd)
	}
}

// a checkout that would end more than products.PaidAheadMonths from now is
// refused (409) with the date already paid until, in IST, and writes nothing;
// over 15 months paid a year (27) is refused, a quarter (18) is not.
func TestCheckoutRefusesBeyondThePaidAheadCap(t *testing.T) {
	e, _ := paidConflictEnv(t)
	payQuarter(t, e, e.ws)
	y := checkoutID(t, e, "whatsapp", "yearly")
	if v := call(t, e.s.billingVerify, e.ws, verifyBody(y, false)); v.Code != http.StatusOK {
		t.Fatalf("yearly verify = %d %s", v.Code, v.Body)
	}
	paidEnd := whatsappEnd(t, e, e.ws)
	before := *e.entitlement(t, products.WhatsApp)
	co := call(t, e.s.billingCheckout, e.ws, map[string]string{"sku": "whatsapp", "period": "yearly"})
	want := fmt.Sprintf(msgPaidAhead, istDate(paidEnd))
	if co.Code != http.StatusConflict || decode(t, co)["error"] != want {
		t.Fatalf("yearly checkout over 15 months paid = %d %s, want 409 %q", co.Code, co.Body, want)
	}
	if got := *e.entitlement(t, products.WhatsApp); got != before {
		t.Fatalf("a refused checkout changed the row: %+v", got)
	}
	if co := call(t, e.s.billingCheckout, e.ws, map[string]string{"sku": "whatsapp", "period": "quarterly"}); co.Code != http.StatusOK {
		t.Fatalf("quarterly checkout over 15 months paid = %d %s, want 200 (ends at 18)", co.Code, co.Body)
	}
}

// the date in the refusal is the date in India: a term ending at 20:00 UTC
// reads as the next day.
func TestPaidAheadDateIsIST(t *testing.T) {
	end := time.Date(2028, 3, 10, 20, 0, 0, 0, time.UTC)
	if got := istDate(end); got != "11 Mar 2028" {
		t.Fatalf("istDate = %q, want 11 Mar 2028", got)
	}
}

// an admin term far in the future (a comp to 2099) still counts as time
// paid, so a checkout on top of it is refused by the cap.
func TestCheckoutOverAFarAdminTermIsCapped(t *testing.T) {
	e, _ := paidConflictEnv(t)
	comp := time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := e.pg.SetEntitlement(e.ws, products.Entitlement{SKU: products.WhatsApp, State: products.StateActive,
		Period: "yearly", CurrentPeriodEnd: comp.Format(time.RFC3339)}); err != nil {
		t.Fatal(err)
	}
	co := call(t, e.s.billingCheckout, e.ws, map[string]string{"sku": "whatsapp", "period": "quarterly"})
	if want := fmt.Sprintf(msgPaidAhead, istDate(comp)); co.Code != http.StatusConflict || decode(t, co)["error"] != want {
		t.Fatalf("checkout over a 2099 term = %d %s, want 409 %q", co.Code, co.Body, want)
	}
}

// two yearly checkouts opened over a paid quarter (each allowed alone): the
// first payment applies; the second would end 27 months out, so it is not
// applied and its amount is owed back (verify answers 409, the webhook acks).
func TestPaymentBeyondThePaidAheadCapIsRefundOwed(t *testing.T) {
	for _, via := range []string{"verify", "webhook"} {
		t.Run(via, func(t *testing.T) {
			e, _ := paidConflictEnv(t)
			payQuarter(t, e, e.ws)
			y1 := checkoutID(t, e, "whatsapp", "yearly")
			y2 := checkoutID(t, e, "whatsapp", "yearly")
			if v := call(t, e.s.billingVerify, e.ws, verifyBody(y1, false)); v.Code != http.StatusOK {
				t.Fatalf("first yearly verify = %d %s", v.Code, v.Body)
			}
			row := *e.entitlement(t, products.WhatsApp)
			if via == "webhook" {
				if code := postOrderPaid(e.s, e.ws, y2, "yearly").Code; code != http.StatusOK {
					t.Fatalf("second yearly webhook = %d, want 200", code)
				}
			} else if v := call(t, e.s.billingVerify, e.ws, verifyBody(y2, false)); v.Code != http.StatusConflict || decode(t, v)["error"] != msgPlanPaidTerm {
				t.Fatalf("second yearly verify = %d %s, want 409 %q", v.Code, v.Body, msgPlanPaidTerm)
			}
			if got := *e.entitlement(t, products.WhatsApp); got != row {
				t.Fatalf("a capped payment changed the row: %+v, want %+v", got, row)
			}
			if n, amt := ledgerRows(t, e.ws, products.KindRefundOwed, ""); n != 1 || amt <= 0 {
				t.Fatalf("refund_owed rows = %d (%d paise), want 1 with the amount", n, amt)
			}
			if n, _ := ledgerRows(t, e.ws, products.KindPurchase, ""); n != 2 {
				t.Fatalf("purchase rows = %d, want 2 (the quarter and the first year)", n)
			}
		})
	}
}

// Every path that unlinks a subscription clears cancel_at_period_end with
// it, so PaidThrough (which counts a monthly cycle only while that flag is
// set) can never count a cycle cancelled now, whose refund is owed.
func TestUnlinkClearsCancelAtPeriodEnd(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name   string
		cancel bool // the row's cancel_at_period_end before the unlink
		unlink func(e *adminQAEnv, sub string) error
	}{
		{"SetSubscriptionState unlink, flag set", true, func(e *adminQAEnv, sub string) error {
			return e.pg.SetSubscriptionState(e.ws, products.WhatsApp, sub, "", true)
		}},
		{"SetSubscriptionState unlink with a state", true, func(e *adminQAEnv, sub string) error {
			return e.pg.SetSubscriptionState(e.ws, products.WhatsApp, sub, products.StateActive, true)
		}},
		{"CancelRunning", false, func(e *adminQAEnv, _ string) error {
			_, err := e.s.autopayGuard(e.pg).CancelRunning(ctx, e.ws, products.WhatsApp)
			return err
		}},
		{"cancelReplaced (All-Access bought over the pillar)", false, func(e *adminQAEnv, _ string) error {
			_, err := e.s.autopayGuard(e.pg).PaidSet(ctx, e.ws, products.Entitlement{SKU: products.AllAccess, State: products.StateActive,
				Period: "yearly", CurrentPeriodEnd: time.Now().AddDate(1, 0, 0).UTC().Format(time.RFC3339), RazorpayOrderID: "order_aa_" + e.ws[:8]})
			return err
		}},
		{"AdminSet over a running autopay", false, func(e *adminQAEnv, _ string) error {
			_, err := e.s.autopayGuard(e.pg).AdminSet(ctx, e.ws, products.WhatsApp, &products.Entitlement{SKU: products.WhatsApp,
				State: products.StateActive, Period: products.PeriodMonthly, CancelAtPeriodEnd: true})
			return err
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, _ := paidConflictEnv(t)
			sub := "sub_unlink_" + e.ws[:8]
			cycleEnd := time.Now().Add(20 * 24 * time.Hour).UTC().Truncate(time.Second)
			if err := e.pg.SetEntitlement(e.ws, products.Entitlement{SKU: products.WhatsApp, State: products.StateActive, Period: products.PeriodMonthly,
				CurrentPeriodEnd: cycleEnd.Format(time.RFC3339), RazorpaySubscriptionID: sub, CancelAtPeriodEnd: c.cancel}); err != nil {
				t.Fatal(err)
			}
			if err := c.unlink(e, sub); err != nil {
				t.Fatal(err)
			}
			row := *e.entitlement(t, products.WhatsApp)
			if row.RazorpaySubscriptionID != "" || row.CancelAtPeriodEnd {
				t.Fatalf("row after the unlink = %+v, want no subscription and no cancel-at-cycle-end", row)
			}
			if end, ok := products.PaidThrough(row, time.Now()); ok {
				t.Fatalf("PaidThrough counts the unlinked cycle until %s", end)
			}
		})
	}
}
