package products

import (
	"context"
	"errors"
	"testing"
	"time"
)

// memStore is a one-workspace Store that records the write path taken. Its
// AdjustEntitlement and *If methods follow the Postgres guards.
type memStore struct {
	rows   map[SKU]Entitlement
	writes []string
	ledger []BillingEvent
}

func (m *memStore) SeedPricing([]Product) error                    { return nil }
func (m *memStore) Pricing() ([]Product, error)                    { return nil, nil }
func (m *memStore) SetPrice(Product) error                         { return nil }
func (m *memStore) SeedTestEntitlements(string, []SKU) error       { return nil }
func (m *memStore) EntitledTo(string, SKU) (bool, error)           { return false, nil }
func (m *memStore) BillingHistory(string) ([]BillingRecord, error) { return nil, nil }
func (m *memStore) LogBilling(_ string, ev BillingEvent) error {
	m.ledger = append(m.ledger, ev)
	return nil
}
func (m *memStore) Entitlements(string) ([]Entitlement, error) {
	var out []Entitlement
	for _, e := range m.rows {
		out = append(out, e)
	}
	return out, nil
}
func (m *memStore) SetEntitlement(_ string, e Entitlement) error {
	m.writes = append(m.writes, "set")
	m.rows[e.SKU] = e
	return nil
}
func (m *memStore) casOK(sku SKU, expect string) bool {
	sub := m.rows[sku].RazorpaySubscriptionID
	return sub == "" || sub == expect
}
func (m *memStore) SetEntitlementIf(_ string, e Entitlement, expect string) error {
	m.writes = append(m.writes, "set")
	if !m.casOK(e.SKU, expect) {
		return ErrAutopayRunning
	}
	m.rows[e.SKU] = e
	return nil
}
func (m *memStore) AdjustEntitlement(_ string, e Entitlement) error {
	m.writes = append(m.writes, "adjust")
	cur := m.rows[e.SKU]
	if RunningSubscription(cur) != "" && !KeepsAutopay(cur, e) {
		return ErrAutopayRunning
	}
	if e.Period == PeriodMonthly && !cur.CancelAtPeriodEnd {
		e.RazorpaySubscriptionID = cur.RazorpaySubscriptionID
	}
	m.rows[e.SKU] = e
	return nil
}
func (m *memStore) RemoveEntitlement(_ string, sku SKU) error {
	m.writes = append(m.writes, "remove")
	delete(m.rows, sku)
	return nil
}
func (m *memStore) SetSubscriptionState(_ string, sku SKU, subID string, state State, unlink bool) error {
	m.writes = append(m.writes, "link")
	e, ok := m.rows[sku]
	if !ok || subID == "" || e.RazorpaySubscriptionID != subID {
		return ErrAutopayRunning
	}
	if state != "" {
		e.State = state
	}
	if unlink {
		e.RazorpaySubscriptionID, e.CancelAtPeriodEnd = "", false
	}
	m.rows[sku] = e
	return nil
}
func (m *memStore) SetEntitlementLinked(_ string, e Entitlement, subID string) error {
	m.writes = append(m.writes, "linked")
	if subID == "" || m.rows[e.SKU].RazorpaySubscriptionID != subID {
		return ErrAutopayRunning
	}
	m.rows[e.SKU] = e
	return nil
}
func (m *memStore) RemoveEntitlementIf(_ string, sku SKU, expect string) error {
	m.writes = append(m.writes, "remove")
	if !m.casOK(sku, expect) {
		return ErrAutopayRunning
	}
	delete(m.rows, sku)
	return nil
}

var _ Store = (*memStore)(nil)

type canceller struct {
	err    error
	calls  []string
	during func() // runs inside the cancel: a concurrent write
}

func (c *canceller) CancelSubscriptionNow(_ context.Context, id string) error {
	c.calls = append(c.calls, id)
	if c.during != nil {
		c.during()
	}
	return c.err
}

func autopayRow() Entitlement {
	return Entitlement{SKU: WhatsApp, State: StateActive, Period: PeriodMonthly, RazorpaySubscriptionID: "sub_1", RazorpayOrderID: "ord_1"}
}

func TestAdminSetAutopayGuard(t *testing.T) {
	ctx := context.Background()
	lifetime := &Entitlement{SKU: WhatsApp, State: StateActive}
	monthlyNoEnd := &Entitlement{SKU: WhatsApp, State: StateActive, Period: PeriodMonthly}
	monthly := &Entitlement{SKU: WhatsApp, State: StateActive, Period: PeriodMonthly, CurrentPeriodEnd: "2030-01-01T00:00:00Z"}
	canceled := &Entitlement{SKU: WhatsApp, State: StateCanceled, Period: PeriodMonthly}
	endingRow := autopayRow()
	endingRow.CancelAtPeriodEnd = true
	for _, c := range []struct {
		name       string
		row        *Entitlement
		next       *Entitlement
		billing    bool
		cancelErr  error
		wantErr    error
		wantCancel bool
		wantWrite  string
		wantSub    string // subscription left on the row
	}{
		{"revoke cancels first", ptr(autopayRow()), nil, true, nil, nil, true, "remove", ""},
		{"lifetime comp cancels and unlinks", ptr(autopayRow()), lifetime, true, nil, nil, true, "set", ""},
		{"monthly with no end is a lifetime comp", ptr(autopayRow()), monthlyNoEnd, true, nil, nil, true, "set", ""},
		{"canceled state cancels and unlinks", ptr(autopayRow()), canceled, true, nil, nil, true, "set", ""},
		{"dated monthly over monthly keeps autopay", ptr(autopayRow()), monthly, true, nil, nil, false, "adjust", "sub_1"},
		{"no billing client: refused, untouched", ptr(autopayRow()), lifetime, false, nil, ErrNoBillingClient, false, "", "sub_1"},
		{"gateway refuses: refused, untouched", ptr(autopayRow()), nil, true, errors.New("down"), ErrAutopayCancel, true, "", "sub_1"},
		{"cancel at period end: no call", ptr(endingRow), lifetime, false, nil, nil, false, "adjust", ""},
		{"no row: plain grant", nil, lifetime, false, nil, nil, false, "adjust", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			st := &memStore{rows: map[SKU]Entitlement{}}
			if c.row != nil {
				st.rows[WhatsApp] = *c.row
			}
			g := AutopayGuard{Store: st}
			rz := &canceller{err: c.cancelErr}
			if c.billing {
				g.Billing = rz
			}
			sub, err := g.AdminSet(ctx, "ws", WhatsApp, c.next)
			if !errors.Is(err, c.wantErr) || (c.wantErr == nil) != (err == nil) {
				t.Fatalf("err = %v, want %v", err, c.wantErr)
			}
			if got := len(rz.calls) > 0; got != c.wantCancel {
				t.Fatalf("cancel calls = %v, want called=%v", rz.calls, c.wantCancel)
			}
			wantWrites := 0
			if c.wantWrite != "" {
				wantWrites = 1
			}
			if len(st.writes) != wantWrites || (wantWrites == 1 && st.writes[0] != c.wantWrite) {
				t.Fatalf("writes = %v, want %q", st.writes, c.wantWrite)
			}
			if got := st.rows[WhatsApp].RazorpaySubscriptionID; (c.next != nil || c.wantErr != nil) && got != c.wantSub {
				t.Fatalf("subscription on the row = %q, want %q", got, c.wantSub)
			}
			if c.wantErr != nil {
				if len(st.ledger) != 0 {
					t.Fatalf("a refused write logged %+v", st.ledger)
				}
				return
			}
			if len(st.ledger) != 1 || st.ledger[0].Kind != KindAdjustment {
				t.Fatalf("ledger = %+v, want one adjustment", st.ledger)
			}
			if c.wantCancel && (sub != "sub_1" || st.ledger[0].RazorpayRef != "sub_1") {
				t.Fatalf("cancelled sub = %q, ledger ref = %q, want sub_1", sub, st.ledger[0].RazorpayRef)
			}
		})
	}
}

// A subscription linked between the read and the write (a checkout that
// landed meanwhile) is never overwritten or deleted.
func TestAdminSetIsCompareAndSet(t *testing.T) {
	for _, next := range []*Entitlement{nil, {SKU: WhatsApp, State: StateActive}} {
		st := &memStore{rows: map[SKU]Entitlement{WhatsApp: autopayRow()}}
		rz := &canceller{during: func() {
			e := st.rows[WhatsApp]
			e.RazorpaySubscriptionID = "sub_new"
			st.rows[WhatsApp] = e
		}}
		sub, err := AutopayGuard{Store: st, Billing: rz}.AdminSet(context.Background(), "ws", WhatsApp, next)
		if !errors.Is(err, ErrAutopayRunning) || sub != "sub_1" {
			t.Fatalf("next %+v: sub=%q err=%v, want sub_1 + ErrAutopayRunning", next, sub, err)
		}
		if got := st.rows[WhatsApp].RazorpaySubscriptionID; got != "sub_new" {
			t.Fatalf("next %+v: the new subscription was overwritten: %q", next, got)
		}
		if len(st.ledger) != 1 || st.ledger[0].RazorpayRef != "sub_1" {
			t.Fatalf("the cancel is not in the ledger: %+v", st.ledger)
		}
	}
	st := &memStore{rows: map[SKU]Entitlement{WhatsApp: autopayRow()}}
	rz := &canceller{during: func() {
		e := st.rows[WhatsApp]
		e.RazorpaySubscriptionID = "sub_new"
		st.rows[WhatsApp] = e
	}}
	if _, err := (AutopayGuard{Store: st, Billing: rz}).CancelRunning(context.Background(), "ws", WhatsApp); !errors.Is(err, ErrAutopayRunning) {
		t.Fatalf("CancelRunning over a new link: err=%v, want ErrAutopayRunning", err)
	}
}

func TestCancelRunningUnlinksAndKeepsState(t *testing.T) {
	row := autopayRow()
	row.State, row.CurrentPeriodEnd = StateCanceled, "2027-01-01T00:00:00Z"
	st := &memStore{rows: map[SKU]Entitlement{WhatsApp: row}}
	rz := &canceller{}
	sub, err := AutopayGuard{Store: st, Billing: rz}.CancelRunning(context.Background(), "ws", WhatsApp)
	if err != nil || sub != "sub_1" || len(rz.calls) != 1 {
		t.Fatalf("sub=%q err=%v calls=%v", sub, err, rz.calls)
	}
	got := st.rows[WhatsApp]
	if got.RazorpaySubscriptionID != "" || got.State != StateCanceled || got.CurrentPeriodEnd != row.CurrentPeriodEnd || got.RazorpayOrderID != "ord_1" {
		t.Fatalf("row after cancel = %+v", got)
	}
	if len(st.ledger) != 1 || st.ledger[0].RazorpayRef != "sub_1" || st.ledger[0].Kind != KindAdjustment {
		t.Fatalf("ledger = %+v, want one adjustment for sub_1", st.ledger)
	}
	// Nothing running: no gateway call, nothing written.
	st.writes = nil
	if sub, err := (AutopayGuard{Store: st}).CancelRunning(context.Background(), "ws", WhatsApp); sub != "" || err != nil || len(st.writes) != 0 {
		t.Fatalf("second cancel: sub=%q err=%v writes=%v", sub, err, st.writes)
	}
}

func ptr(e Entitlement) *Entitlement { return &e }

// casFlaky refuses the first fails compare-and-set writes, as if the row moved.
type casFlaky struct {
	*memStore
	fails, tries int
}

func (c *casFlaky) SetEntitlementIf(ws string, e Entitlement, expect string) error {
	c.tries++
	if c.tries <= c.fails {
		return ErrAutopayRunning
	}
	return c.memStore.SetEntitlementIf(ws, e, expect)
}

func paidMonthly(sku SKU, sub string) Entitlement {
	return Entitlement{SKU: sku, State: StateActive, Period: PeriodMonthly, CurrentPeriodEnd: "2030-01-01T00:00:00Z", RazorpaySubscriptionID: sub}
}

// PaidSet re-reads and retries when the compare-and-set loses, and gives up
// with ErrAutopayRunning after paidSetAttempts.
func TestPaidSetRetriesThenGivesUp(t *testing.T) {
	retry := &casFlaky{memStore: &memStore{rows: map[SKU]Entitlement{}}, fails: paidSetAttempts - 1}
	if _, err := (AutopayGuard{Store: retry, Billing: &canceller{}}).PaidSet(context.Background(), "ws", paidMonthly(WhatsApp, "sub_new")); err != nil {
		t.Fatalf("retry path: %v", err)
	}
	if retry.tries != paidSetAttempts || retry.rows[WhatsApp].RazorpaySubscriptionID != "sub_new" {
		t.Fatalf("tries=%d row=%+v, want %d tries and the row written", retry.tries, retry.rows[WhatsApp], paidSetAttempts)
	}
	never := &casFlaky{memStore: &memStore{rows: map[SKU]Entitlement{}}, fails: 1 << 30}
	_, err := (AutopayGuard{Store: never, Billing: &canceller{}}).PaidSet(context.Background(), "ws", paidMonthly(WhatsApp, "sub_new"))
	if !errors.Is(err, ErrAutopayRunning) || never.tries != paidSetAttempts {
		t.Fatalf("exhaustion: err=%v tries=%d, want ErrAutopayRunning after %d", err, never.tries, paidSetAttempts)
	}
	if _, ok := never.rows[WhatsApp]; ok {
		t.Fatal("exhaustion wrote a row")
	}
}

// Across a bundle: a pillar bought while All-Access still bills is refused
// (nothing cancelled or written); All-Access bought while a pillar bills
// cancels the pillar's autopay and unlinks its row.
func TestPaidSetAcrossBundle(t *testing.T) {
	st := &memStore{rows: map[SKU]Entitlement{AllAccess: paidMonthly(AllAccess, "sub_bundle")}}
	c := &canceller{}
	if _, err := (AutopayGuard{Store: st, Billing: c}).PaidSet(context.Background(), "ws", paidMonthly(WhatsApp, "sub_pillar")); !errors.Is(err, ErrCoveredByRunning) {
		t.Fatalf("pillar under a billing bundle: err=%v, want ErrCoveredByRunning", err)
	}
	if len(c.calls) != 0 || len(st.writes) != 0 {
		t.Fatalf("a refused purchase cancelled %v or wrote %v", c.calls, st.writes)
	}

	st = &memStore{rows: map[SKU]Entitlement{WhatsApp: paidMonthly(WhatsApp, "sub_pillar")}}
	c = &canceller{}
	cancelled, err := (AutopayGuard{Store: st, Billing: c}).PaidSet(context.Background(), "ws", paidMonthly(AllAccess, "sub_bundle"))
	if err != nil || len(cancelled) != 1 || cancelled[0] != "sub_pillar" || len(c.calls) != 1 {
		t.Fatalf("bundle over a billing pillar: cancelled=%v calls=%v err=%v", cancelled, c.calls, err)
	}
	if st.rows[WhatsApp].RazorpaySubscriptionID != "" || st.rows[AllAccess].RazorpaySubscriptionID != "sub_bundle" {
		t.Fatalf("rows = %+v", st.rows)
	}
	if len(st.ledger) != 1 || st.ledger[0].RazorpayRef != "sub_pillar" || st.ledger[0].Kind != KindAdjustment {
		t.Fatalf("ledger = %+v, want one adjustment for sub_pillar", st.ledger)
	}
}

// a monthly purchase over a live one-time plan still paid is refused with
// nothing written; a one-time term over it is written, counted from the paid
// end; anything over a plan that has ended is written as bought.
func TestPaidSetKeepsALongerPaidTerm(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	at := func(d time.Duration) string { return now.Add(d).Format(time.RFC3339) }
	yearEnd := now.Add(300 * 24 * time.Hour)
	year := Entitlement{SKU: WhatsApp, State: StateActive, Period: "yearly", CurrentPeriodEnd: yearEnd.Format(time.RFC3339)}
	quarter := func(end string) Entitlement {
		return Entitlement{SKU: WhatsApp, State: StateActive, Period: "quarterly", CurrentPeriodEnd: end}
	}
	afterYear := quarter(yearEnd.AddDate(0, 3, 0).Format(time.RFC3339))
	for _, c := range []struct {
		name    string
		cur     Entitlement
		next    Entitlement
		refused bool
		want    Entitlement
	}{
		{"monthly over a paid year", year, paidMonthly(WhatsApp, "sub_m"), true, Entitlement{}},
		{"quarter over a paid year starts at its end", year, quarter(at(90 * 24 * time.Hour)), false, afterYear},
		{"monthly over an ended year", Entitlement{SKU: WhatsApp, State: StateActive, Period: "yearly", CurrentPeriodEnd: at(-time.Hour)}, paidMonthly(WhatsApp, "sub_m"), false, paidMonthly(WhatsApp, "sub_m")},
		{"monthly over a lapsed year", Entitlement{SKU: WhatsApp, State: StateCanceled, Period: "yearly", CurrentPeriodEnd: at(time.Hour)}, paidMonthly(WhatsApp, "sub_m"), false, paidMonthly(WhatsApp, "sub_m")},
		{"monthly over a trial", Entitlement{SKU: WhatsApp, State: StateActive, Period: PeriodTrial, CurrentPeriodEnd: at(time.Hour)}, paidMonthly(WhatsApp, "sub_m"), false, paidMonthly(WhatsApp, "sub_m")},
	} {
		t.Run(c.name, func(t *testing.T) {
			st := &memStore{rows: map[SKU]Entitlement{WhatsApp: c.cur}}
			_, err := (AutopayGuard{Store: st, Billing: &canceller{}}).PaidSet(context.Background(), "ws", c.next)
			if c.refused {
				if !errors.Is(err, ErrPaidTermHeld) || len(st.writes) != 0 {
					t.Fatalf("err=%v writes=%v, want ErrPaidTermHeld and nothing written", err, st.writes)
				}
				return
			}
			if err != nil || st.rows[WhatsApp] != c.want {
				t.Fatalf("err=%v row=%+v, want %+v", err, st.rows[WhatsApp], c.want)
			}
		})
	}
}

// A purchase of the subscription the row already carries keeps the owner's
// cancel-at-cycle-end flag.
func TestPaidSetKeepsTheCancelFlagOfItsOwnSubscription(t *testing.T) {
	cur := paidMonthly(WhatsApp, "sub_same")
	cur.CancelAtPeriodEnd = true
	st := &memStore{rows: map[SKU]Entitlement{WhatsApp: cur}}
	if _, err := (AutopayGuard{Store: st, Billing: &canceller{}}).PaidSet(context.Background(), "ws", paidMonthly(WhatsApp, "sub_same")); err != nil {
		t.Fatal(err)
	}
	if !st.rows[WhatsApp].CancelAtPeriodEnd {
		t.Fatalf("row = %+v, want the cancel flag kept", st.rows[WhatsApp])
	}
	st = &memStore{rows: map[SKU]Entitlement{WhatsApp: cur}}
	if _, err := (AutopayGuard{Store: st, Billing: &canceller{}}).PaidSet(context.Background(), "ws", paidMonthly(WhatsApp, "sub_other")); err != nil {
		t.Fatal(err)
	}
	if st.rows[WhatsApp].CancelAtPeriodEnd {
		t.Fatalf("a new subscription inherited the old one's cancel flag: %+v", st.rows[WhatsApp])
	}
}
