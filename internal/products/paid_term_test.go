package products

import (
	"context"
	"errors"
	"testing"
	"time"
)

// a one-time term starts where the time already paid ends: a running
// one-time term, or a monthly cycle the owner set to cancel at its end. A
// monthly purchase, a running autopay, a cycle cancelled now (its refund is
// owed), a trial, a grant with no end, a past_due or ended row, another
// product or an unknown term start from the payment; the same order applied
// again keeps the end it has.
func TestExtendPaidTerm(t *testing.T) {
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	ts := func(t time.Time) string { return t.Format(time.RFC3339) }
	paidEnd := time.Date(2027, 3, 11, 10, 0, 0, 0, time.UTC)
	fromNow := ts(now.AddDate(1, 0, 0))
	yearly := Entitlement{SKU: WhatsApp, State: StateActive, Period: "yearly", CurrentPeriodEnd: fromNow}
	monthly := Entitlement{SKU: WhatsApp, State: StateActive, Period: PeriodMonthly, CurrentPeriodEnd: ts(now.AddDate(0, 1, 0)), RazorpaySubscriptionID: "sub_m"}
	row := func(state State, period, end string, sub string, cancel bool) Entitlement {
		return Entitlement{SKU: WhatsApp, State: state, Period: period, CurrentPeriodEnd: end,
			RazorpaySubscriptionID: sub, CancelAtPeriodEnd: cancel}
	}
	for _, c := range []struct {
		name string
		cur  Entitlement
		next Entitlement
		want string
	}{
		{"year after a paid quarter", row(StateActive, "quarterly", ts(paidEnd), "", false), yearly, ts(paidEnd.AddDate(1, 0, 0))},
		{"year after a paid year", row(StateActive, "yearly", ts(paidEnd), "", false), yearly, ts(paidEnd.AddDate(1, 0, 0))},
		{"quarter after a paid year", row(StateActive, "yearly", ts(paidEnd), "", false),
			Entitlement{SKU: WhatsApp, State: StateActive, Period: "quarterly", CurrentPeriodEnd: ts(now.AddDate(0, 3, 0))}, ts(paidEnd.AddDate(0, 3, 0))},
		{"year after a monthly cycle set to cancel", row(StateActive, PeriodMonthly, ts(paidEnd), "sub_1", true), yearly, ts(paidEnd.AddDate(1, 0, 0))},
		{"year after a monthly cycle cancelled now", row(StateActive, PeriodMonthly, ts(paidEnd), "", false), yearly, fromNow},
		{"the same order again never extends twice", Entitlement{SKU: WhatsApp, State: StateActive, Period: "yearly",
			CurrentPeriodEnd: ts(paidEnd.AddDate(1, 0, 0)), RazorpayOrderID: "order_y"},
			Entitlement{SKU: WhatsApp, State: StateActive, Period: "yearly", CurrentPeriodEnd: fromNow, RazorpayOrderID: "order_y"},
			ts(paidEnd.AddDate(1, 0, 0))},
		{"another order is added after the paid end", Entitlement{SKU: WhatsApp, State: StateActive, Period: "yearly",
			CurrentPeriodEnd: ts(paidEnd), RazorpayOrderID: "order_y"},
			Entitlement{SKU: WhatsApp, State: StateActive, Period: "yearly", CurrentPeriodEnd: fromNow, RazorpayOrderID: "order_z"},
			ts(paidEnd.AddDate(1, 0, 0))},
		{"year over a running autopay", row(StateActive, PeriodMonthly, ts(paidEnd), "sub_1", false), yearly, fromNow},
		{"year over a past_due monthly", row(StatePastDue, PeriodMonthly, ts(paidEnd), "", true), yearly, fromNow},
		{"year over a trial", row(StateActive, PeriodTrial, ts(paidEnd), "", false), yearly, fromNow},
		{"year over a grant with no end", row(StateActive, "", "", "", false), yearly, fromNow},
		{"year over an ended year", row(StateActive, "yearly", ts(now.Add(-time.Hour)), "", false), yearly, fromNow},
		{"year over a lapsed quarter", row(StateCanceled, "quarterly", ts(paidEnd), "", false), yearly, fromNow},
		{"year over another product", Entitlement{SKU: AllAccess, State: StateActive, Period: "yearly", CurrentPeriodEnd: ts(paidEnd)}, yearly, fromNow},
		{"monthly is never moved", row(StateActive, "yearly", ts(paidEnd), "", false), monthly, monthly.CurrentPeriodEnd},
		{"a new subscription after a cancelled one keeps its cycle", row(StateActive, PeriodMonthly, ts(paidEnd), "sub_1", true), monthly, monthly.CurrentPeriodEnd},
		{"an unknown term is never moved", row(StateActive, "yearly", ts(paidEnd), "", false),
			Entitlement{SKU: WhatsApp, State: StateActive, Period: "weekly", CurrentPeriodEnd: fromNow}, fromNow},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := ExtendPaidTerm(c.cur, c.next, now); got.CurrentPeriodEnd != c.want {
				t.Fatalf("end = %s, want %s", got.CurrentPeriodEnd, c.want)
			}
		})
	}
}

// a one-time term may end at most PaidAheadMonths after now; a monthly plan
// or an unknown term is never capped.
func TestBeyondPaidAhead(t *testing.T) {
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	limit := now.AddDate(0, PaidAheadMonths, 0)
	term := func(period string, end time.Time) Entitlement {
		return Entitlement{SKU: WhatsApp, State: StateActive, Period: period, CurrentPeriodEnd: end.Format(time.RFC3339)}
	}
	for _, c := range []struct {
		name string
		next Entitlement
		want bool
	}{
		{"a year from now", term("yearly", now.AddDate(1, 0, 0)), false},
		{"ends exactly at the cap", term("yearly", limit), false},
		{"a second past the cap", term("yearly", limit.Add(time.Second)), true},
		{"a quarter past the cap", term("quarterly", limit.AddDate(0, 3, 0)), true},
		{"monthly is never capped", term(PeriodMonthly, limit.AddDate(1, 0, 0)), false},
		{"an unknown term is never capped", term("weekly", limit.AddDate(1, 0, 0)), false},
		{"no end", Entitlement{SKU: WhatsApp, State: StateActive, Period: "yearly"}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := BeyondPaidAhead(c.next, now); got != c.want {
				t.Fatalf("BeyondPaidAhead = %v, want %v", got, c.want)
			}
		})
	}
}

// a payment that, added after the time already paid, would end beyond the
// cap is refused with nothing written; one that ends inside it is written.
func TestPaidSetRefusesBeyondTheCap(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	yearly := func(end time.Time, order string) Entitlement {
		return Entitlement{SKU: WhatsApp, State: StateActive, Period: "yearly", CurrentPeriodEnd: end.Format(time.RFC3339), RazorpayOrderID: order}
	}
	bought := yearly(now.AddDate(1, 0, 0), "order_new")

	paidEnd := now.AddDate(0, 15, 0)
	st := &memStore{rows: map[SKU]Entitlement{WhatsApp: yearly(paidEnd, "order_old")}}
	if _, err := (AutopayGuard{Store: st, Billing: &canceller{}}).PaidSet(context.Background(), "ws", bought); !errors.Is(err, ErrPaidAheadCap) || len(st.writes) != 0 {
		t.Fatalf("err=%v writes=%v, want ErrPaidAheadCap and nothing written", err, st.writes)
	}

	paidEnd = now.AddDate(0, 11, 0)
	st = &memStore{rows: map[SKU]Entitlement{WhatsApp: yearly(paidEnd, "order_old")}}
	if _, err := (AutopayGuard{Store: st, Billing: &canceller{}}).PaidSet(context.Background(), "ws", bought); err != nil {
		t.Fatal(err)
	}
	if want := yearly(paidEnd.AddDate(1, 0, 0), "order_new"); st.rows[WhatsApp] != want {
		t.Fatalf("row = %+v, want %+v", st.rows[WhatsApp], want)
	}
}

// the same paid order applied again (no once-only gate, as in file mode)
// leaves the row as it is: it is not extended a second time and not refused
// as a duplicate.
func TestPaidSetSameOrderTwiceExtendsOnce(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	quarterEnd := now.AddDate(0, 3, 0)
	st := &memStore{rows: map[SKU]Entitlement{WhatsApp: {SKU: WhatsApp, State: StateActive, Period: "quarterly",
		CurrentPeriodEnd: quarterEnd.Format(time.RFC3339), RazorpayOrderID: "order_q"}}}
	bought := Entitlement{SKU: WhatsApp, State: StateActive, Period: "yearly",
		CurrentPeriodEnd: now.AddDate(1, 0, 0).Format(time.RFC3339), RazorpayOrderID: "order_y"}
	g := AutopayGuard{Store: st, Billing: &canceller{}}
	if _, err := g.PaidSet(context.Background(), "ws", bought); err != nil {
		t.Fatal(err)
	}
	want := st.rows[WhatsApp]
	if want.CurrentPeriodEnd != quarterEnd.AddDate(1, 0, 0).Format(time.RFC3339) {
		t.Fatalf("first apply: row = %+v, want the year after the quarter", want)
	}
	for range 2 {
		if _, err := g.PaidSet(context.Background(), "ws", bought); err != nil {
			t.Fatalf("re-apply: %v, want the row kept", err)
		}
		if st.rows[WhatsApp] != want {
			t.Fatalf("re-apply changed the row: %+v, want %+v", st.rows[WhatsApp], want)
		}
	}
}
