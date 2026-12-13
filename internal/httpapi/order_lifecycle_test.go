package httpapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/marketing"
)

// lifecycleFake backs deliverOrderLifecycle offline: the exactly-once ledger, opt-out,
// automation config, the 24h window check, and the connected-number creds — every
// store seam the router touches, each controllable per test.
type lifecycleFake struct {
	*fakeStore
	claims        map[string]bool                 // "orderID|event" already claimed (exactly-once)
	optedOut      map[string]bool                 // phone → opted out
	optOutErr     error                           // OptedOutOfMode fails
	autos         map[string]marketing.Automation // event → saved row (UpdatedAt set marks "saved")
	inWindow      map[string]bool                 // phone → inside the 24h window
	connected     bool
	phoneNumberID string
}

func newLifecycleFake() *lifecycleFake {
	return &lifecycleFake{
		fakeStore:     &fakeStore{},
		claims:        map[string]bool{},
		optedOut:      map[string]bool{},
		autos:         map[string]marketing.Automation{},
		inWindow:      map[string]bool{},
		connected:     true,
		phoneNumberID: "pn1",
	}
}

// marketing.OrderNotificationLedger
func (f *lifecycleFake) ClaimOrderNotification(orderID, event string) (bool, error) {
	key := orderID + "|" + event
	if f.claims[key] {
		return false, nil
	}
	f.claims[key] = true
	return true, nil
}

// marketing.OptOutStore
var _ marketing.OptOutStore = (*lifecycleFake)(nil)

func (f *lifecycleFake) OptedOutOfMode(_ context.Context, _, _, phone string) (bool, error) {
	return f.optedOut[phone], f.optOutErr
}
func (f *lifecycleFake) RecordModeOptOut(context.Context, string, string, string, string) (bool, error) {
	return true, nil
}
func (f *lifecycleFake) ClearModeOptOut(context.Context, string, string, string, string) (bool, error) {
	return false, nil
}

// marketing.AutomationStore
func (f *lifecycleFake) ListMarketingAutomations(string) ([]marketing.Automation, error) {
	out := make([]marketing.Automation, 0, len(f.autos))
	for _, a := range f.autos {
		out = append(out, a)
	}
	return out, nil
}
func (f *lifecycleFake) GetMarketingAutomation(wsID, event string) (marketing.Automation, error) {
	if a, ok := f.autos[event]; ok {
		return a, nil
	}
	return marketing.Automation{WorkspaceID: wsID, Event: event}, nil // no row (default on)
}
func (f *lifecycleFake) SaveMarketingAutomation(wsID string, a marketing.Automation) error {
	a.WorkspaceID = wsID
	a.UpdatedAt = "2026-07-24T00:00:00Z" // marks the row as saved
	f.autos[a.Event] = a
	return nil
}

// marketing.WindowStore
func (f *lifecycleFake) InWindowPhones(_, _ string, phones []string) (map[string]bool, error) {
	out := map[string]bool{}
	for _, p := range phones {
		if f.inWindow[p] {
			out[p] = true
		}
	}
	return out, nil
}

// marketing.Connection
func (f *lifecycleFake) MarketingCreds(string, string) (string, string, string, bool) {
	return f.phoneNumberID, "tok", "waba", f.connected
}
func (f *lifecycleFake) SetMarketingWABA(string, string, string) error { return nil }

// fakeTransport records which transport the router chose, so a test can prove exactly
// one (or zero) message went out and by which path.
type fakeTransport struct {
	freeforms []string
	templates int
	to        []string // recipient phone of every send, in order
}

func (t *fakeTransport) freeform(_ context.Context, _, _ string, _ *bot.BotConfig, phone, text string) {
	t.freeforms = append(t.freeforms, text)
	t.to = append(t.to, phone)
}
func (t *fakeTransport) template(_ context.Context, _ string, order bot.Order, _ marketing.Automation) {
	t.templates++
	t.to = append(t.to, order.CustomerPhone)
}

func lifecycleServer(f *lifecycleFake) *Server {
	return &Server{store: f, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
}

func testOrder(status string) bot.Order {
	return bot.Order{
		ID: "abc12345order", WorkspaceID: "wsA", Kind: "order", Status: status,
		CustomerName: "Asha Verma", CustomerPhone: "919876543210", Amount: 179900,
	}
}

func TestDeliverOrderLifecycle(t *testing.T) {
	const phone = "919876543210"

	t.Run("in-window sends exactly one free-form message", func(t *testing.T) {
		f := newLifecycleFake()
		f.inWindow[phone] = true
		tx := &fakeTransport{}
		lifecycleServer(f).deliverOrderLifecycle(context.Background(), "wsA", testOrder("confirmed"), marketing.EventOrderConfirmed, tx)
		if len(tx.freeforms) != 1 || tx.templates != 0 {
			t.Fatalf("want 1 free-form + 0 template, got %d/%d", len(tx.freeforms), tx.templates)
		}
		if !strings.Contains(tx.freeforms[0], "Asha") || !strings.Contains(tx.freeforms[0], "confirmed") {
			t.Errorf("free-form text wrong: %q", tx.freeforms[0])
		}
	})

	t.Run("out-of-window with an approved template sends the template", func(t *testing.T) {
		f := newLifecycleFake()
		// saved, enabled, template attached; phone NOT in window
		_ = f.SaveMarketingAutomation("wsA", marketing.Automation{Event: marketing.EventOrderShipped, Enabled: true, TemplateID: "tpl-1"})
		tx := &fakeTransport{}
		lifecycleServer(f).deliverOrderLifecycle(context.Background(), "wsA", testOrder("shipped"), marketing.EventOrderShipped, tx)
		if len(tx.freeforms) != 0 || tx.templates != 1 {
			t.Fatalf("want 0 free-form + 1 template, got %d/%d", len(tx.freeforms), tx.templates)
		}
	})

	t.Run("out-of-window with no approved template skips entirely", func(t *testing.T) {
		f := newLifecycleFake() // phone not in window, no automation row
		tx := &fakeTransport{}
		lifecycleServer(f).deliverOrderLifecycle(context.Background(), "wsA", testOrder("shipped"), marketing.EventOrderShipped, tx)
		if len(tx.freeforms) != 0 || tx.templates != 0 {
			t.Fatalf("out-of-window + no template must send nothing, got %d/%d", len(tx.freeforms), tx.templates)
		}
	})

	t.Run("second call for the same (order,event) sends nothing", func(t *testing.T) {
		f := newLifecycleFake()
		f.inWindow[phone] = true
		tx := &fakeTransport{}
		s := lifecycleServer(f)
		order := testOrder("confirmed")
		s.deliverOrderLifecycle(context.Background(), "wsA", order, marketing.EventOrderConfirmed, tx)
		s.deliverOrderLifecycle(context.Background(), "wsA", order, marketing.EventOrderConfirmed, tx)
		if len(tx.freeforms) != 1 {
			t.Fatalf("idempotency broken: want 1 total send, got %d", len(tx.freeforms))
		}
	})

	t.Run("opt-out suppresses the message", func(t *testing.T) {
		f := newLifecycleFake()
		f.inWindow[phone] = true
		f.optedOut[phone] = true
		tx := &fakeTransport{}
		lifecycleServer(f).deliverOrderLifecycle(context.Background(), "wsA", testOrder("confirmed"), marketing.EventOrderConfirmed, tx)
		if len(tx.freeforms) != 0 || tx.templates != 0 {
			t.Errorf("opted-out contact must get nothing, got %d/%d", len(tx.freeforms), tx.templates)
		}
	})

	t.Run("an opt-out lookup error sends nothing (fail closed)", func(t *testing.T) {
		f := newLifecycleFake()
		f.inWindow[phone] = true
		f.optOutErr = errors.New("db down")
		tx := &fakeTransport{}
		lifecycleServer(f).deliverOrderLifecycle(context.Background(), "wsA", testOrder("confirmed"), marketing.EventOrderConfirmed, tx)
		if len(tx.freeforms) != 0 || tx.templates != 0 {
			t.Errorf("opt-out lookup failed but a message went out, %d/%d", len(tx.freeforms), tx.templates)
		}
	})

	t.Run("a Pets order (counter bill) never sends an order update", func(t *testing.T) {
		f := newLifecycleFake()
		f.inWindow[phone] = true
		pet := testOrder("confirmed")
		pet.Vertical = bot.VerticalPetShop
		tx := &fakeTransport{}
		lifecycleServer(f).deliverOrderLifecycle(context.Background(), "wsA", pet, marketing.EventOrderConfirmed, tx)
		if len(tx.freeforms) != 0 || tx.templates != 0 {
			t.Errorf("Pets order got an order update, %d/%d", len(tx.freeforms), tx.templates)
		}
	})

	// The order phone as typed at a counter or a storefront form: opt-outs, the
	// window and both sends are keyed by the normalized wa_id.
	typed := testOrder("confirmed")
	typed.CustomerPhone = "98765 43210"

	t.Run("a typed phone honours the opt-out of its wa_id", func(t *testing.T) {
		f := newLifecycleFake()
		f.inWindow[phone] = true
		f.optedOut[phone] = true
		tx := &fakeTransport{}
		lifecycleServer(f).deliverOrderLifecycle(context.Background(), "wsA", typed, marketing.EventOrderConfirmed, tx)
		if len(tx.to) != 0 {
			t.Fatalf("opted-out contact (typed phone) must get nothing, got sends to %v", tx.to)
		}
	})

	t.Run("a typed phone in window gets the free-form at its wa_id", func(t *testing.T) {
		f := newLifecycleFake()
		f.inWindow[phone] = true
		tx := &fakeTransport{}
		lifecycleServer(f).deliverOrderLifecycle(context.Background(), "wsA", typed, marketing.EventOrderConfirmed, tx)
		if len(tx.freeforms) != 1 || tx.templates != 0 || tx.to[0] != phone {
			t.Fatalf("want 1 free-form to %s, got %d/%d to %v", phone, len(tx.freeforms), tx.templates, tx.to)
		}
	})

	t.Run("a typed phone out of window gets the template at its wa_id", func(t *testing.T) {
		f := newLifecycleFake()
		_ = f.SaveMarketingAutomation("wsA", marketing.Automation{Event: marketing.EventOrderConfirmed, Enabled: true, TemplateID: "tpl-1"})
		tx := &fakeTransport{}
		lifecycleServer(f).deliverOrderLifecycle(context.Background(), "wsA", typed, marketing.EventOrderConfirmed, tx)
		if tx.templates != 1 || tx.to[0] != phone {
			t.Fatalf("want 1 template to %s, got %d to %v", phone, tx.templates, tx.to)
		}
	})

	t.Run("an unusable phone sends nothing and claims nothing", func(t *testing.T) {
		f := newLifecycleFake()
		bad := testOrder("confirmed")
		bad.CustomerPhone = "12-34"
		tx := &fakeTransport{}
		lifecycleServer(f).deliverOrderLifecycle(context.Background(), "wsA", bad, marketing.EventOrderConfirmed, tx)
		if len(tx.to) != 0 || len(f.claims) != 0 {
			t.Fatalf("unusable phone: sends %v, claims %v", tx.to, f.claims)
		}
	})

	t.Run("an explicitly disabled stage sends nothing", func(t *testing.T) {
		f := newLifecycleFake()
		f.inWindow[phone] = true
		_ = f.SaveMarketingAutomation("wsA", marketing.Automation{Event: marketing.EventOrderConfirmed, Enabled: false})
		tx := &fakeTransport{}
		lifecycleServer(f).deliverOrderLifecycle(context.Background(), "wsA", testOrder("confirmed"), marketing.EventOrderConfirmed, tx)
		if len(tx.freeforms) != 0 || tx.templates != 0 {
			t.Errorf("disabled stage must send nothing, got %d/%d", len(tx.freeforms), tx.templates)
		}
	})

	t.Run("empty tracking_link drops the shipped tracking line", func(t *testing.T) {
		f := newLifecycleFake()
		f.inWindow[phone] = true
		tx := &fakeTransport{}
		lifecycleServer(f).deliverOrderLifecycle(context.Background(), "wsA", testOrder("shipped"), marketing.EventOrderShipped, tx)
		if len(tx.freeforms) != 1 {
			t.Fatalf("want 1 free-form, got %d", len(tx.freeforms))
		}
		if got := tx.freeforms[0]; got != "Hi Asha, your order is on its way 🚚" {
			t.Errorf("tracking line not dropped cleanly: %q", got)
		}
	})

	t.Run("owner free-form copy overrides the default", func(t *testing.T) {
		f := newLifecycleFake()
		f.inWindow[phone] = true
		_ = f.SaveMarketingAutomation("wsA", marketing.Automation{
			Event: marketing.EventOrderConfirmed, Enabled: true,
			FreeformBody: "Order {order_number} confirmed, {customer_name}! Paid {amount}.",
		})
		tx := &fakeTransport{}
		lifecycleServer(f).deliverOrderLifecycle(context.Background(), "wsA", testOrder("confirmed"), marketing.EventOrderConfirmed, tx)
		want := "Order ABC12345 confirmed, Asha! Paid ₹1,799."
		if len(tx.freeforms) != 1 || tx.freeforms[0] != want {
			t.Errorf("owner copy not used: got %v, want %q", tx.freeforms, want)
		}
	})

	t.Run("cancelled status sends exactly one cancellation message", func(t *testing.T) {
		f := newLifecycleFake()
		f.inWindow[phone] = true
		tx := &fakeTransport{}
		event := marketing.StatusToEvent("cancelled")
		if event != marketing.EventOrderCancelled {
			t.Fatalf("cancelled must map to order_cancelled, got %q", event)
		}
		lifecycleServer(f).deliverOrderLifecycle(context.Background(), "wsA", testOrder("cancelled"), event, tx)
		if len(tx.freeforms) != 1 || tx.templates != 0 {
			t.Fatalf("want 1 free-form + 0 template, got %d/%d", len(tx.freeforms), tx.templates)
		}
		if !strings.Contains(tx.freeforms[0], "cancelled") {
			t.Errorf("cancellation text wrong: %q", tx.freeforms[0])
		}
	})

	t.Run("no event is a no-op", func(t *testing.T) {
		f := newLifecycleFake()
		f.inWindow[phone] = true
		tx := &fakeTransport{}
		lifecycleServer(f).deliverOrderLifecycle(context.Background(), "wsA", testOrder("packed"), marketing.StatusToEvent("packed"), tx)
		if len(tx.freeforms) != 0 || tx.templates != 0 {
			t.Errorf("packed maps to no event and must send nothing, got %d/%d", len(tx.freeforms), tx.templates)
		}
	})
}

// The 24h-window check normalizes the order's phone: inbound rows carry WhatsApp's
// wa_id (91XXXXXXXXXX), so "98765 43210" / "+91 98765 43210" must match it.
func TestOrderContactInWindowNormalizesPhone(t *testing.T) {
	f := newLifecycleFake()
	f.inWindow["919876543210"] = true
	s := lifecycleServer(f)
	for _, raw := range []string{"919876543210", "9876543210", "+91 98765 43210", "098765 43210"} {
		if !s.orderContactInWindow("ws", "", raw) {
			t.Errorf("%q: not in window", raw)
		}
	}
	if s.orderContactInWindow("ws", "", "9876500000") || s.orderContactInWindow("ws", "", "12") {
		t.Fatal("an unknown / unusable phone counted as in window")
	}
}
