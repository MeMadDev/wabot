package httpapi

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/products"
)

// webhookEntStore is an in-memory products.Store for the billing webhook.
type webhookEntStore struct {
	bot.Store
	ents     map[products.SKU]products.Entitlement
	ledger   []products.BillingEvent
	entErr   error // when set, Entitlements fails (a DB outage)
	stateErr error // when set, SetSubscriptionState fails (a DB outage)
}

func (f *webhookEntStore) SeedPricing([]products.Product) error                   { return nil }
func (f *webhookEntStore) Pricing() ([]products.Product, error)                   { return nil, nil }
func (f *webhookEntStore) SetPrice(products.Product) error                        { return nil }
func (f *webhookEntStore) SeedTestEntitlements(string, []products.SKU) error      { return nil }
func (f *webhookEntStore) AdjustEntitlement(string, products.Entitlement) error   { return nil }
func (f *webhookEntStore) RemoveEntitlement(string, products.SKU) error           { return nil }
func (f *webhookEntStore) RemoveEntitlementIf(string, products.SKU, string) error { return nil }
func (f *webhookEntStore) SetEntitlementIf(_ string, e products.Entitlement, expectSub string) error {
	if cur, ok := f.ents[e.SKU]; ok && cur.RazorpaySubscriptionID != "" && cur.RazorpaySubscriptionID != expectSub {
		return products.ErrAutopayRunning
	}
	f.ents[e.SKU] = e
	return nil
}
func (f *webhookEntStore) SetEntitlementLinked(_ string, e products.Entitlement, subID string) error {
	if subID == "" || f.ents[e.SKU].RazorpaySubscriptionID != subID {
		return products.ErrAutopayRunning
	}
	f.ents[e.SKU] = e
	return nil
}
func (f *webhookEntStore) EntitledTo(string, products.SKU) (bool, error)           { return false, nil }
func (f *webhookEntStore) BillingHistory(string) ([]products.BillingRecord, error) { return nil, nil }
func (f *webhookEntStore) Entitlements(string) ([]products.Entitlement, error) {
	if f.entErr != nil {
		return nil, f.entErr
	}
	var out []products.Entitlement
	for _, e := range f.ents {
		out = append(out, e)
	}
	return out, nil
}
func (f *webhookEntStore) SetEntitlement(_ string, e products.Entitlement) error {
	f.ents[e.SKU] = e
	return nil
}
func (f *webhookEntStore) SetSubscriptionState(_ string, sku products.SKU, subID string, state products.State, unlink bool) error {
	if f.stateErr != nil {
		return f.stateErr
	}
	e, ok := f.ents[sku]
	if !ok || subID == "" || e.RazorpaySubscriptionID != subID {
		return products.ErrAutopayRunning
	}
	if state != "" {
		e.State = state
	}
	if unlink {
		e.RazorpaySubscriptionID, e.CancelAtPeriodEnd = "", false
	}
	f.ents[sku] = e
	return nil
}
func (f *webhookEntStore) LogBilling(_ string, ev products.BillingEvent) error {
	f.ledger = append(f.ledger, ev)
	return nil
}

// A subscription event may only change the entitlement row linked to that
// subscription: a late event of an old subscription must not flip a trial, an
// admin grant or a row that moved to a new plan. A first charge is a fresh
// purchase and still links the row.
const webhookTestWS = "00000000-0000-4000-8000-0000000000aa"

// postSubscriptionEvent sends a signed Razorpay subscription event for the
// workspace's whatsapp row to the billing webhook.
func postSubscriptionEvent(store bot.Store, ws, event, subID string, paidCount int) *httptest.ResponseRecorder {
	return postSubscriptionEventVia(&Server{store: store, log: slog.New(slog.NewTextHandler(io.Discard, nil))}, ws, event, subID, paidCount)
}

// postSubscriptionEventVia is postSubscriptionEvent through s (its billing
// client and logger); it sets the test webhook secret on s.
func postSubscriptionEventVia(s *Server, ws, event, subID string, paidCount int) *httptest.ResponseRecorder {
	const secret = "whsec_test"
	s.billingWebhookSecret = secret
	body := fmt.Sprintf(`{"event":%q,"payload":{"payment":{"entity":{"id":"pay_1","amount":99900}},
		"subscription":{"entity":{"id":%q,"notes":{"workspace_id":%q,"sku":"whatsapp"},"current_end":4102444800,"paid_count":%d}}}}`,
		event, subID, ws, paidCount)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))
	req := httptest.NewRequest(http.MethodPost, "/public/billing/webhook", strings.NewReader(body))
	req.Header.Set("X-Razorpay-Signature", hex.EncodeToString(mac.Sum(nil)))
	rec := httptest.NewRecorder()
	s.billingWebhook(rec, req)
	return rec
}

// A failed ownership lookup must not ack a subscription event: Razorpay only
// retries on a non-2xx, and an acked halt or cancel would be lost for good.
func TestBillingWebhookRetriesWhenOwnershipLookupFails(t *testing.T) {
	linked := products.Entitlement{SKU: products.WhatsApp, State: products.StateActive, Period: "monthly",
		CurrentPeriodEnd: "2027-01-01T00:00:00Z", RazorpaySubscriptionID: "sub_new"}
	for _, event := range []string{"subscription.halted", "subscription.pending", "subscription.cancelled",
		"subscription.completed", "subscription.charged", "subscription.activated"} {
		store := &webhookEntStore{ents: map[products.SKU]products.Entitlement{products.WhatsApp: linked}, entErr: errors.New("db down")}
		if rec := postSubscriptionEvent(store, webhookTestWS, event, "sub_new", 2); rec.Code != http.StatusInternalServerError {
			t.Errorf("%s with a failed lookup = %d, want 500 so Razorpay retries", event, rec.Code)
		}
		if got := store.ents[products.WhatsApp]; got != linked {
			t.Errorf("%s with a failed lookup changed the row: %+v", event, got)
		}
		// The retry, once the DB is back, applies the event.
		store.entErr = nil
		if rec := postSubscriptionEvent(store, webhookTestWS, event, "sub_new", 2); rec.Code != http.StatusOK {
			t.Errorf("%s retry = %d, want 200", event, rec.Code)
		}
	}
}

func TestBillingWebhookIgnoresOtherSubscriptions(t *testing.T) {
	send := func(t *testing.T, store *webhookEntStore, event, subID string, paidCount int) {
		t.Helper()
		if rec := postSubscriptionEvent(store, webhookTestWS, event, subID, paidCount); rec.Code != http.StatusOK {
			t.Fatalf("%s for %s = %d %s, want 200 (acked)", event, subID, rec.Code, rec.Body)
		}
	}
	rows := map[string]products.Entitlement{
		"free trial":         {SKU: products.WhatsApp, State: products.StateActive, Period: products.PeriodTrial, CurrentPeriodEnd: "2027-01-01T00:00:00Z"},
		"admin lifetime":     {SKU: products.WhatsApp, State: products.StateActive},
		"newer subscription": {SKU: products.WhatsApp, State: products.StateActive, Period: "monthly", CurrentPeriodEnd: "2027-01-01T00:00:00Z", RazorpaySubscriptionID: "sub_new"},
	}
	staleEvents := []struct {
		event     string
		paidCount int
	}{
		{"subscription.charged", 7}, {"subscription.activated", 0}, {"subscription.authenticated", 0},
		{"subscription.halted", 3}, {"subscription.pending", 3}, {"subscription.cancelled", 3}, {"subscription.completed", 3},
	}
	for name, row := range rows {
		for _, ev := range staleEvents {
			store := &webhookEntStore{ents: map[products.SKU]products.Entitlement{products.WhatsApp: row}}
			send(t, store, ev.event, "sub_old", ev.paidCount)
			if got := store.ents[products.WhatsApp]; got != row || len(store.ledger) != 0 {
				t.Errorf("%s: a stale %s changed the row: %+v (ledger %+v)", name, ev.event, got, store.ledger)
			}
		}
	}
	t.Run("no row is never created by a stale event", func(t *testing.T) {
		for _, ev := range staleEvents {
			store := &webhookEntStore{ents: map[products.SKU]products.Entitlement{}}
			send(t, store, ev.event, "sub_old", ev.paidCount)
			if len(store.ents) != 0 {
				t.Errorf("a stale %s created a row: %+v", ev.event, store.ents)
			}
		}
	})

	t.Run("the linked subscription still drives its row", func(t *testing.T) {
		linked := rows["newer subscription"]
		store := &webhookEntStore{ents: map[products.SKU]products.Entitlement{products.WhatsApp: linked}}
		send(t, store, "subscription.charged", "sub_new", 2)
		if got := store.ents[products.WhatsApp]; got.State != products.StateActive || got.RazorpaySubscriptionID != "sub_new" ||
			got.CurrentPeriodEnd == linked.CurrentPeriodEnd || len(store.ledger) != 1 || store.ledger[0].Kind != "renewal" {
			t.Fatalf("renewal of the linked subscription: %+v (ledger %+v)", got, store.ledger)
		}
		send(t, store, "subscription.halted", "sub_new", 2)
		if got := store.ents[products.WhatsApp]; got.State != products.StatePastDue {
			t.Fatalf("halted on the linked subscription: %+v", got)
		}
		send(t, store, "subscription.cancelled", "sub_new", 2)
		if got := store.ents[products.WhatsApp]; got.State != products.StateCanceled {
			t.Fatalf("cancelled on the linked subscription: %+v", got)
		}
	})

	t.Run("a non-monthly row is never driven by a subscription", func(t *testing.T) {
		// A grant that kept an old subscription id (written before unlinking existed).
		comp := products.Entitlement{SKU: products.WhatsApp, State: products.StateActive, RazorpaySubscriptionID: "sub_new"}
		for _, ev := range staleEvents {
			store := &webhookEntStore{ents: map[products.SKU]products.Entitlement{products.WhatsApp: comp}}
			send(t, store, ev.event, "sub_new", ev.paidCount)
			if got := store.ents[products.WhatsApp]; got != comp {
				t.Errorf("%s changed a non-monthly row: %+v", ev.event, got)
			}
		}
	})

	t.Run("a first charge is a purchase and links the row", func(t *testing.T) {
		for name, row := range rows {
			store := &webhookEntStore{ents: map[products.SKU]products.Entitlement{products.WhatsApp: row}}
			if name == "newer subscription" {
				// Another subscription still runs and no billing client can cancel
				// it: nothing is written and Razorpay retries (TestFirstChargeCancelsOtherRunningSubscription).
				if rec := postSubscriptionEvent(store, webhookTestWS, "subscription.charged", "sub_bought", 1); rec.Code != http.StatusInternalServerError {
					t.Errorf("first charge over a running subscription with no billing client = %d, want 500", rec.Code)
				}
				if got := store.ents[products.WhatsApp]; got != row {
					t.Errorf("first charge with no billing client changed the row: %+v", got)
				}
				continue
			}
			send(t, store, "subscription.charged", "sub_bought", 1)
			got := store.ents[products.WhatsApp]
			if name == "admin lifetime" {
				if got != row || len(store.ledger) != 0 {
					t.Errorf("a first charge replaced the live grant with no end date: %+v", got)
				}
				continue
			}
			if got.State != products.StateActive || got.Period != "monthly" || got.RazorpaySubscriptionID != "sub_bought" {
				t.Errorf("%s: first charge did not yield a paid row: %+v", name, got)
			}
		}
		lapsedComp := products.Entitlement{SKU: products.WhatsApp, State: products.StateCanceled}
		store := &webhookEntStore{ents: map[products.SKU]products.Entitlement{products.WhatsApp: lapsedComp}}
		send(t, store, "subscription.charged", "sub_bought", 1)
		if got := store.ents[products.WhatsApp]; got.State != products.StateActive || got.RazorpaySubscriptionID != "sub_bought" {
			t.Errorf("first charge over an ended grant: %+v", got)
		}
		store = &webhookEntStore{ents: map[products.SKU]products.Entitlement{}}
		send(t, store, "subscription.charged", "sub_bought", 1)
		if got := store.ents[products.WhatsApp]; got.RazorpaySubscriptionID != "sub_bought" {
			t.Errorf("first charge with no row: %+v", got)
		}
	})
}

// An admin comp over a cancelled autopay survives the old subscription's later
// events: AdjustEntitlement unlinks the subscription.
func TestBillingWebhookAdminCompSurvivesOldSubscription(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL (local test Postgres) to run")
	}
	ctx := context.Background()
	pg, err := bot.NewPostgresStore(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pg.Close()
	if err := pg.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	read := func(ws string) products.Entitlement {
		t.Helper()
		ents, err := pg.Entitlements(ws)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range ents {
			if e.SKU == products.WhatsApp {
				return e
			}
		}
		return products.Entitlement{}
	}
	for _, comp := range []products.Entitlement{
		{SKU: products.WhatsApp, State: products.StateActive},
		{SKU: products.WhatsApp, State: products.StateActive, Period: "yearly", CurrentPeriodEnd: "2030-01-01T00:00:00Z"},
		{SKU: products.WhatsApp, State: products.StateActive, Period: products.PeriodMonthly, CurrentPeriodEnd: "2030-01-01T00:00:00Z"},
	} {
		ws, _ := pg.GetOrCreateWorkspace(randomTestUUID(t))
		if err := pg.SetEntitlement(ws.ID, products.Entitlement{SKU: products.WhatsApp, State: products.StateActive,
			Period: products.PeriodMonthly, CurrentPeriodEnd: "2027-01-01T00:00:00Z",
			RazorpaySubscriptionID: "sub_cancelled", CancelAtPeriodEnd: true}); err != nil {
			t.Fatal(err)
		}
		if err := pg.AdjustEntitlement(ws.ID, comp); err != nil {
			t.Fatal(err)
		}
		if got := read(ws.ID); got.RazorpaySubscriptionID != "" || got.CancelAtPeriodEnd {
			t.Fatalf("period %q: the comp kept the old subscription link: %+v", comp.Period, got)
		}
		for _, ev := range []string{"subscription.completed", "subscription.cancelled", "subscription.halted", "subscription.pending", "subscription.charged"} {
			if rec := postSubscriptionEvent(pg, ws.ID, ev, "sub_cancelled", 5); rec.Code != http.StatusOK {
				t.Fatalf("%s = %d %s", ev, rec.Code, rec.Body)
			}
			if got := read(ws.ID); got.State != products.StateActive || got.Period != comp.Period {
				t.Fatalf("period %q: the old subscription's %s changed the comp: %+v", comp.Period, ev, got)
			}
		}
	}

	// A running autopay row keeps its link through an admin adjustment.
	ws, _ := pg.GetOrCreateWorkspace(randomTestUUID(t))
	if err := pg.SetEntitlement(ws.ID, products.Entitlement{SKU: products.WhatsApp, State: products.StateActive,
		Period: products.PeriodMonthly, CurrentPeriodEnd: "2027-01-01T00:00:00Z", RazorpaySubscriptionID: "sub_live"}); err != nil {
		t.Fatal(err)
	}
	if err := pg.AdjustEntitlement(ws.ID, products.Entitlement{SKU: products.WhatsApp, State: products.StateActive,
		Period: products.PeriodMonthly, CurrentPeriodEnd: "2027-02-01T00:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	if got := read(ws.ID); got.RazorpaySubscriptionID != "sub_live" {
		t.Fatalf("a running autopay lost its link: %+v", got)
	}
	if rec := postSubscriptionEvent(pg, ws.ID, "subscription.cancelled", "sub_live", 2); rec.Code != http.StatusOK || read(ws.ID).State != products.StateCanceled {
		t.Fatalf("the linked subscription's cancel did not apply: %d %+v", rec.Code, read(ws.ID))
	}
}

// A failed state write on a halt, a pending mandate or an end answers 500 so
// Razorpay retries; a row that moved off the subscription is still acked.
func TestBillingWebhookRetriesWhenStateWriteFails(t *testing.T) {
	linked := products.Entitlement{SKU: products.WhatsApp, State: products.StateActive, Period: "monthly",
		CurrentPeriodEnd: "2027-01-01T00:00:00Z", RazorpaySubscriptionID: "sub_new"}
	for _, event := range []string{"subscription.halted", "subscription.pending", "subscription.cancelled", "subscription.completed"} {
		store := &webhookEntStore{ents: map[products.SKU]products.Entitlement{products.WhatsApp: linked}, stateErr: errors.New("db down")}
		if rec := postSubscriptionEvent(store, webhookTestWS, event, "sub_new", 2); rec.Code != http.StatusInternalServerError {
			t.Errorf("%s with a failed write = %d, want 500 so Razorpay retries", event, rec.Code)
		}
		store = &webhookEntStore{ents: map[products.SKU]products.Entitlement{products.WhatsApp: linked}, stateErr: products.ErrAutopayRunning}
		if rec := postSubscriptionEvent(store, webhookTestWS, event, "sub_new", 2); rec.Code != http.StatusOK {
			t.Errorf("%s on a row that moved = %d, want 200", event, rec.Code)
		}
	}
}
