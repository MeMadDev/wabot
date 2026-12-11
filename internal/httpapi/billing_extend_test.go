package httpapi

import (
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/products"
)

// sameInstant: got (an RFC3339 period end) is want.
func sameInstant(got string, want time.Time) bool {
	t, err := time.Parse(time.RFC3339, got)
	return err == nil && t.Equal(want)
}

// whatsappEnd is the period end of ws's whatsapp row.
func whatsappEnd(t *testing.T, e *adminQAEnv, ws string) time.Time {
	t.Helper()
	ents, err := e.pg.Entitlements(ws)
	if err != nil {
		t.Fatal(err)
	}
	for _, ent := range ents {
		if ent.SKU == products.WhatsApp {
			end, err := time.Parse(time.RFC3339, ent.CurrentPeriodEnd)
			if err != nil {
				t.Fatalf("row %+v: %v", ent, err)
			}
			return end
		}
	}
	t.Fatalf("no whatsapp row in %s", ws)
	return time.Time{}
}

// payQuarter opens and pays a quarterly plan on ws; it returns the paid end.
func payQuarter(t *testing.T, e *adminQAEnv, ws string) time.Time {
	t.Helper()
	q := checkoutFor(t, e, ws, "whatsapp", "quarterly")
	if v := call(t, e.s.billingVerify, ws, verifyBody(q, false)); v.Code != http.StatusOK {
		t.Fatalf("quarterly verify = %d %s", v.Code, v.Body)
	}
	return whatsappEnd(t, e, ws)
}

// the QA case: a quarterly and a yearly checkout open, the quarter
// paid, then the year. The year starts where the paid quarter ends, by verify
// or by the order.paid webhook; both purchases are in the ledger, no refund is
// owed, and every replay of either payment changes nothing.
func TestPaidTermExtendsFromItsEnd(t *testing.T) {
	for _, via := range []string{"verify", "webhook"} {
		t.Run(via, func(t *testing.T) {
			e, _ := paidConflictEnv(t)
			q := checkoutID(t, e, "whatsapp", "quarterly")
			y := checkoutID(t, e, "whatsapp", "yearly")
			if v := call(t, e.s.billingVerify, e.ws, verifyBody(q, false)); v.Code != http.StatusOK {
				t.Fatalf("quarterly verify = %d %s", v.Code, v.Body)
			}
			quarterEnd := whatsappEnd(t, e, e.ws)
			if until := time.Until(quarterEnd); until < 80*24*time.Hour || until > 95*24*time.Hour {
				t.Fatalf("quarter ends %s, want about 3 months from now", quarterEnd)
			}
			pay := func() int {
				if via == "webhook" {
					return postOrderPaid(e.s, e.ws, y, "yearly").Code
				}
				return call(t, e.s.billingVerify, e.ws, verifyBody(y, false)).Code
			}
			if code := pay(); code != http.StatusOK {
				t.Fatalf("yearly %s = %d", via, code)
			}
			want := quarterEnd.AddDate(1, 0, 0)
			row := *e.entitlement(t, products.WhatsApp)
			if !sameInstant(row.CurrentPeriodEnd, want) || row.Period != "yearly" || row.RazorpayOrderID != y {
				t.Fatalf("row = %+v, want yearly %s ending %s", row, y, want)
			}
			for _, replay := range []func() int{
				pay,
				func() int { return call(t, e.s.billingVerify, e.ws, verifyBody(y, false)).Code },
				func() int { return postOrderPaid(e.s, e.ws, y, "yearly").Code },
				func() int { return postOrderPaid(e.s, e.ws, q, "quarterly").Code },
			} {
				if code := replay(); code != http.StatusOK {
					t.Fatalf("replay = %d, want 200", code)
				}
				if got := *e.entitlement(t, products.WhatsApp); got != row {
					t.Fatalf("a replay changed the row: %+v, want %+v", got, row)
				}
			}
			if n, _ := ledgerRows(t, e.ws, products.KindPurchase, ""); n != 2 {
				t.Fatalf("purchase rows = %d, want 2", n)
			}
			if n, _ := ledgerRows(t, e.ws, products.KindRefundOwed, ""); n != 0 {
				t.Fatalf("refund_owed rows = %d, want 0", n)
			}
		})
	}
}

// one yearly payment delivered many times at once (verifies and
// webhooks) extends the paid quarter once.
func TestParallelDeliveriesExtendOnce(t *testing.T) {
	e, _ := paidConflictEnv(t)
	quarterEnd := payQuarter(t, e, e.ws)
	y := checkoutID(t, e, "whatsapp", "yearly")
	const n = 6
	codes := make([]int, 2*n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Go(func() { <-start; codes[i] = call(t, e.s.billingVerify, e.ws, verifyBody(y, false)).Code })
		wg.Go(func() { <-start; codes[n+i] = postOrderPaid(e.s, e.ws, y, "yearly").Code })
	}
	close(start)
	wg.Wait()
	for i, c := range codes {
		if c != http.StatusOK {
			t.Errorf("delivery %d = %d, want 200", i, c)
		}
	}
	if got, want := whatsappEnd(t, e, e.ws), quarterEnd.AddDate(1, 0, 0); !got.Equal(want) {
		t.Fatalf("end = %s, want %s (extended once)", got, want)
	}
	if n, _ := ledgerRows(t, e.ws, products.KindPurchase, ""); n != 2 {
		t.Fatalf("purchase rows = %d, want 2", n)
	}
}

// two quarterly checkouts paid at the same time over a paid quarter: the
// payments are decided one after the other. When the older checkout is
// decided first both apply, each added after the time already paid; when the
// newer one is, the older is superseded and its refund owed. Either way every
// payment is applied or owed, and no paid time is lost or counted twice.
func TestParallelTermsNeverLosePaidTime(t *testing.T) {
	e, _ := paidConflictEnv(t)
	const runs = 8
	for i := range runs {
		ws := parallelPair(t, e, "quarterly")
		applied, refunds := appliedAndOwed(t, ws.id)
		if applied < 1 || applied+refunds != 2 {
			t.Fatalf("run %d: %d quarters applied, %d refunds owed, want every payment applied or owed", i, applied, refunds)
		}
		if got, want := whatsappEnd(t, e, ws.id), ws.quarterEnd.AddDate(0, 3*applied, 0); !got.Equal(want) {
			t.Fatalf("run %d: end = %s, want %s (%d quarters after the quarter)", i, got, want, applied)
		}
	}
}

// two yearly checkouts paid at the same time over a paid quarter: the first
// decided applies and the second never does, superseded when it is the older
// checkout, beyond the paid-ahead cap (27 months out) when it is the newer, so
// exactly one refund is owed. TestPaymentBeyondThePaidAheadCapIsRefundOwed
// pins the cap order alone.
func TestParallelYearsStopAtThePaidAheadCap(t *testing.T) {
	e, _ := paidConflictEnv(t)
	const runs = 8
	for i := range runs {
		ws := parallelPair(t, e, "yearly")
		if applied, refunds := appliedAndOwed(t, ws.id); applied != 1 || refunds != 1 {
			t.Fatalf("run %d: %d years applied, %d refunds owed, want 1 and 1", i, applied, refunds)
		}
		if got, want := whatsappEnd(t, e, ws.id), ws.quarterEnd.AddDate(1, 0, 0); !got.Equal(want) {
			t.Fatalf("run %d: end = %s, want %s (one year after the quarter)", i, got, want)
		}
	}
}

// pairWorkspace is a fresh workspace with a paid quarter.
type pairWorkspace struct {
	id         string
	quarterEnd time.Time
}

// parallelPair pays a quarter on a new workspace, opens two checkouts for
// period and verifies both at the same time.
func parallelPair(t *testing.T, e *adminQAEnv, period string) pairWorkspace {
	t.Helper()
	w, err := e.pg.GetOrCreateWorkspace(randomTestUUID(t))
	if err != nil {
		t.Fatal(err)
	}
	quarterEnd := payQuarter(t, e, w.ID)
	ids := []string{checkoutFor(t, e, w.ID, "whatsapp", period), checkoutFor(t, e, w.ID, "whatsapp", period)}
	var wg sync.WaitGroup
	start := make(chan struct{})
	for _, id := range ids {
		wg.Go(func() { <-start; call(t, e.s.billingVerify, w.ID, verifyBody(id, false)) })
	}
	close(start)
	wg.Wait()
	return pairWorkspace{id: w.ID, quarterEnd: quarterEnd}
}

// appliedAndOwed counts ws's payments applied after its first quarter, and
// the refunds owed.
func appliedAndOwed(t *testing.T, ws string) (applied, refunds int) {
	t.Helper()
	purchases, _ := ledgerRows(t, ws, products.KindPurchase, "")
	refunds, _ = ledgerRows(t, ws, products.KindRefundOwed, "")
	return purchases - 1, refunds
}

// a yearly plan bought after the owner cancelled monthly autopay starts
// at the end of the cycle already paid; nothing is cancelled at Razorpay, and
// the old subscription's later cancelled event leaves the year alone.
func TestYearAfterCancelledMonthlyStartsAtCycleEnd(t *testing.T) {
	e, _ := paidConflictEnv(t)
	sub := "sub_cycle_" + e.ws[:8]
	cycleEnd := time.Now().Add(20 * 24 * time.Hour).UTC().Truncate(time.Second)
	if err := e.pg.SetEntitlement(e.ws, products.Entitlement{SKU: products.WhatsApp, State: products.StateActive,
		Period: products.PeriodMonthly, CurrentPeriodEnd: cycleEnd.Format(time.RFC3339),
		RazorpaySubscriptionID: sub, CancelAtPeriodEnd: true}); err != nil {
		t.Fatal(err)
	}
	y := checkoutID(t, e, "whatsapp", "yearly")
	if v := call(t, e.s.billingVerify, e.ws, verifyBody(y, false)); v.Code != http.StatusOK {
		t.Fatalf("yearly verify = %d %s", v.Code, v.Body)
	}
	want := cycleEnd.AddDate(1, 0, 0)
	if got := whatsappEnd(t, e, e.ws); !got.Equal(want) {
		t.Fatalf("end = %s, want the cycle end + a year = %s", got, want)
	}
	if calls := e.rzp.cancelled(); len(calls) != 0 {
		t.Fatalf("cancel calls = %v, want none (the autopay already ends at the cycle end)", calls)
	}
	row := *e.entitlement(t, products.WhatsApp)
	if rec := postSubscriptionEventVia(e.s, e.ws, "subscription.cancelled", sub, 1); rec.Code != http.StatusOK {
		t.Fatalf("old subscription cancelled event = %d", rec.Code)
	}
	if got := *e.entitlement(t, products.WhatsApp); got != row {
		t.Fatalf("the old subscription's event changed the year: %+v", got)
	}
}
