package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/bot"
)

// deliveryFake backs the courier webhook offline: it implements bot.Store (via the
// embedded fakeStore), bot.OrderStore, and bot.DeliveryShipmentStore. It resolves
// ONE token → workspace and ONE AWB → order, and records the status it was asked
// to write so a test can prove exactly what changed.
type deliveryFake struct {
	*fakeStore
	order        bot.Order
	awbMatch     string                  // the AWB that maps to `order`
	token        string                  // the one valid webhook token
	tokenWS      string                  // its workspace
	creds        bot.DeliveryCredentials // returned by GetDeliveryCredentials
	credsOK      bool                    // whether a delivery account is connected
	updatedTo    string                  // captured UpdateOrderStatus status
	updateCalled bool
}

// bot.DeliveryShipmentStore — SetOrderShipment mutates the stored order so a ship
// retry (GetOrderInWorkspace) sees the persisted shipment_id.
func (f *deliveryFake) SetOrderShipment(_, provider, shipmentID, awb, trackingURL string) error {
	f.order.DeliveryProvider = provider
	f.order.ShipmentID = shipmentID
	f.order.AWB = awb
	f.order.TrackingURL = trackingURL
	return nil
}

// bot.DeliveryAccountStore
func (f *deliveryFake) GetDeliveryAccount(string) (bot.DeliveryAccount, error) {
	return bot.DeliveryAccount{Provider: "shiprocket", Connected: f.credsOK, Enabled: f.creds.Enabled}, nil
}
func (f *deliveryFake) GetDeliveryCredentials(string) (bot.DeliveryCredentials, bool) {
	return f.creds, f.credsOK
}
func (f *deliveryFake) SaveDeliveryAccount(string, bot.DeliveryAccountInput) error { return nil }
func (f *deliveryFake) DeleteDeliveryAccount(string) error                         { return nil }
func (f *deliveryFake) GetOrderByAWB(awb string) (bot.Order, bool) {
	if awb != "" && awb == f.awbMatch {
		return f.order, true
	}
	return bot.Order{}, false
}
func (f *deliveryFake) GetWorkspaceByWebhookToken(token string) (string, bool) {
	if token != "" && token == f.token {
		return f.tokenWS, true
	}
	return "", false
}
func (f *deliveryFake) GetDeliveryWebhookToken(string) (string, error) { return f.token, nil }
func (f *deliveryFake) SetDeliveryWebhookToken(string, string) error   { return nil }

// bot.OrderStore
func (f *deliveryFake) CreateOrder(o bot.Order) (bot.Order, error)                { return o, nil }
func (f *deliveryFake) GetOrder(string) (bot.Order, error)                        { return f.order, nil }
func (f *deliveryFake) MarkOrderPaid(string, string, string) (bool, error)        { return false, nil }
func (f *deliveryFake) MarkOrderPaymentFailed(string) error                       { return nil }
func (f *deliveryFake) ListOrdersByWorkspace(string, string) ([]bot.Order, error) { return nil, nil }
func (f *deliveryFake) ListOrdersByCustomer(string, string) ([]bot.Order, error) {
	return nil, nil
}
func (f *deliveryFake) GetOrderInWorkspace(_, id string) (bot.Order, error) { return f.order, nil }
func (f *deliveryFake) UpdateOrderStatus(_, _, status string) (bot.Order, error) {
	f.updateCalled = true
	f.updatedTo = status
	o := f.order
	o.Status = status
	return o, nil
}

func newDeliveryFake(order bot.Order) *deliveryFake {
	return &deliveryFake{
		fakeStore: &fakeStore{},
		order:     order,
		awbMatch:  "AWB777",
		token:     "valid-token",
		tokenWS:   order.WorkspaceID,
	}
}

func deliveryServer(f *deliveryFake) *Server {
	return &Server{store: f, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
}

func webhookOrder(status string) bot.Order {
	return bot.Order{
		ID: "abc12345order", WorkspaceID: "wsA", Kind: "order", Status: status,
		CustomerName: "Asha Verma", CustomerPhone: "919876543210", Amount: 179900,
		AWB: "AWB777", TrackingURL: "https://shiprocket.co/tracking/AWB777",
	}
}

// TestDeliverDeliveryStatus covers the webhook core: AWB→order mapping, workspace
// ownership, status mapping, idempotency, and the notify decision.
func TestDeliverDeliveryStatus(t *testing.T) {
	t.Run("delivered updates status and messages the customer", func(t *testing.T) {
		f := newDeliveryFake(webhookOrder("shipped"))
		tx := &fakeTransport{}
		deliveryServer(f).deliverDeliveryStatus(context.Background(), "wsA", "AWB777", "Delivered", 0, tx)
		if f.updatedTo != "delivered" {
			t.Errorf("status written = %q, want delivered", f.updatedTo)
		}
		if len(tx.freeforms) != 1 {
			t.Fatalf("want 1 customer message, got %d", len(tx.freeforms))
		}
		if !strings.Contains(tx.freeforms[0], "delivered") {
			t.Errorf("message wrong: %q", tx.freeforms[0])
		}
	})

	t.Run("returned updates status but never messages the customer", func(t *testing.T) {
		f := newDeliveryFake(webhookOrder("out_for_delivery"))
		tx := &fakeTransport{}
		deliveryServer(f).deliverDeliveryStatus(context.Background(), "wsA", "AWB777", "RTO Initiated", 0, tx)
		if f.updatedTo != "returned" {
			t.Errorf("status written = %q, want returned", f.updatedTo)
		}
		if len(tx.freeforms) != 0 || tx.templates != 0 {
			t.Errorf("returned must NOT message the customer, got %d/%d", len(tx.freeforms), tx.templates)
		}
	})

	t.Run("same status is a no-op (idempotent re-delivery)", func(t *testing.T) {
		f := newDeliveryFake(webhookOrder("delivered"))
		tx := &fakeTransport{}
		deliveryServer(f).deliverDeliveryStatus(context.Background(), "wsA", "AWB777", "Delivered", 7, tx)
		if f.updateCalled {
			t.Error("must not re-write an already-delivered order")
		}
		if len(tx.freeforms) != 0 {
			t.Error("must not re-message on a redundant status")
		}
	})

	t.Run("reordered callback cannot regress a delivered order", func(t *testing.T) {
		f := newDeliveryFake(webhookOrder("delivered")) // terminal
		tx := &fakeTransport{}
		// A stale out-for-delivery arrives after delivered.
		deliveryServer(f).deliverDeliveryStatus(context.Background(), "wsA", "AWB777", "Out For Delivery", 0, tx)
		if f.updateCalled || len(tx.freeforms) != 0 {
			t.Error("a non-forward transition off a terminal state must change nothing")
		}
	})

	t.Run("reordered callback cannot regress shipped→earlier", func(t *testing.T) {
		f := newDeliveryFake(webhookOrder("out_for_delivery"))
		tx := &fakeTransport{}
		// A late "In Transit" (→shipped) arrives after out_for_delivery.
		deliveryServer(f).deliverDeliveryStatus(context.Background(), "wsA", "AWB777", "In Transit", 0, tx)
		if f.updateCalled || len(tx.freeforms) != 0 {
			t.Error("a backward transition must change nothing")
		}
	})

	t.Run("unknown status is a safe no-op", func(t *testing.T) {
		f := newDeliveryFake(webhookOrder("shipped"))
		tx := &fakeTransport{}
		deliveryServer(f).deliverDeliveryStatus(context.Background(), "wsA", "AWB777", "Weather Delay", 0, tx)
		if f.updateCalled || len(tx.freeforms) != 0 {
			t.Error("unknown status must change nothing")
		}
	})

	t.Run("workspace mismatch is rejected (defence in depth)", func(t *testing.T) {
		f := newDeliveryFake(webhookOrder("shipped")) // order in wsA
		tx := &fakeTransport{}
		deliveryServer(f).deliverDeliveryStatus(context.Background(), "wsOTHER", "AWB777", "Delivered", 0, tx)
		if f.updateCalled || len(tx.freeforms) != 0 {
			t.Error("a token whose workspace does not own the order must change nothing")
		}
	})

	t.Run("unmatched AWB is a no-op", func(t *testing.T) {
		f := newDeliveryFake(webhookOrder("shipped"))
		tx := &fakeTransport{}
		deliveryServer(f).deliverDeliveryStatus(context.Background(), "wsA", "AWBUNKNOWN", "Delivered", 0, tx)
		if f.updateCalled || len(tx.freeforms) != 0 {
			t.Error("no matching order must change nothing")
		}
	})
}

// TestShiprocketWebhookHTTP covers the HTTP surface: token auth + lenient parsing.
func TestShiprocketWebhookHTTP(t *testing.T) {
	post := func(f *deliveryFake, header, body string) *httptest.ResponseRecorder {
		s := deliveryServer(f)
		req := httptest.NewRequest(http.MethodPost, deliveryWebhookPath, strings.NewReader(body))
		req.RemoteAddr = "203.0.113.9:5555"
		if header != "" {
			req.Header.Set(shiprocketTokenHeader, header)
		}
		rec := httptest.NewRecorder()
		s.shiprocketWebhook(rec, req)
		return rec
	}

	t.Run("bad token is rejected 401", func(t *testing.T) {
		rec := post(newDeliveryFake(webhookOrder("shipped")), "wrong-token", `{"awb":"AWB777","current_status":"Delivered"}`)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("code = %d, want 401", rec.Code)
		}
	})

	t.Run("blank token is rejected 401", func(t *testing.T) {
		rec := post(newDeliveryFake(webhookOrder("shipped")), "", `{"awb":"AWB777","current_status":"Delivered"}`)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("code = %d, want 401", rec.Code)
		}
	})

	t.Run("garbage body is ACKed 200 (lenient, no panic)", func(t *testing.T) {
		rec := post(newDeliveryFake(webhookOrder("shipped")), "valid-token", `{not json at all%%%`)
		if rec.Code != http.StatusOK {
			t.Errorf("code = %d, want 200", rec.Code)
		}
	})

	t.Run("valid token with missing fields is ACKed 200 (no send, no panic)", func(t *testing.T) {
		rec := post(newDeliveryFake(webhookOrder("shipped")), "valid-token", `{}`)
		if rec.Code != http.StatusOK {
			t.Errorf("code = %d, want 200", rec.Code)
		}
	})

	t.Run("token in body (no header) authenticates", func(t *testing.T) {
		rec := post(newDeliveryFake(webhookOrder("shipped")), "", `{"token":"valid-token","awb":"AWBNONE"}`)
		if rec.Code != http.StatusOK {
			t.Errorf("code = %d, want 200", rec.Code)
		}
	})

	t.Run("file mode (no shipment store) is inert 404", func(t *testing.T) {
		s := &Server{store: &fakeStore{}, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
		req := httptest.NewRequest(http.MethodPost, deliveryWebhookPath, strings.NewReader(`{}`))
		req.RemoteAddr = "203.0.113.9:5555"
		rec := httptest.NewRecorder()
		s.shiprocketWebhook(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("code = %d, want 404", rec.Code)
		}
	})
}
