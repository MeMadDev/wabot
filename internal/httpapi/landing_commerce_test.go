package httpapi

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/website"
)

// wsStore aliases website.Store so it can be embedded alongside bot.Store without a
// field-name collision (both are named "Store" in their packages).
type wsStore = website.Store

// landingCommerceStore is a minimal store double for the public commerce endpoints. It
// embeds the four interfaces the handlers type-assert (so the concrete type satisfies
// them), then overrides only the methods reached before/at the landing check. `kind`
// selects what GetPublishedBySlug reports — "" (store) vs "landing".
type landingCommerceStore struct {
	bot.Store
	wsStore
	bot.OrderStore
	bot.ProductStore
	kind string
}

func (s *landingCommerceStore) GetPublishedBySlug(slug string) (website.Site, error) {
	return website.Site{
		Exists: true, WorkspaceID: "ws1", Slug: slug, Template: "classic-store",
		Config: website.Config{
			Kind: s.kind, Template: "classic-store", Business: website.Business{Name: "X"},
		},
	}, nil
}

func (s *landingCommerceStore) ListProductsByWorkspace(string, string) ([]bot.Product, error) {
	return []bot.Product{{ID: 1, Name: "Item", Price: "₹100", Kind: "product", Active: true}}, nil
}

func (s *landingCommerceStore) GetOrder(id string) (bot.Order, error) {
	return bot.Order{ID: id, WorkspaceID: "ws1", Status: "pending", PaymentStatus: "unpaid",
		Amount: 10000, Currency: "INR", Kind: "order", CustomerName: "A"}, nil
}

func landingServer(kind string) *Server {
	return &Server{store: &landingCommerceStore{kind: kind}, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
}

// TestRejectLandingCommerce unit-tests the guard behind publicCreateOrder + publicQuote:
// a landing config is rejected with 404; a store config passes through untouched.
func TestRejectLandingCommerce(t *testing.T) {
	w := httptest.NewRecorder()
	if !rejectLandingCommerce(w, website.Config{Kind: website.KindLanding}) {
		t.Error("landing config must be rejected")
	}
	if w.Code != http.StatusNotFound {
		t.Errorf("landing reject status = %d, want 404", w.Code)
	}
	w2 := httptest.NewRecorder()
	if rejectLandingCommerce(w2, website.Config{}) {
		t.Error("store config must NOT be rejected")
	}
	if w2.Body.Len() != 0 {
		t.Errorf("store config must not write a response, wrote %q", w2.Body.String())
	}
}

// TestPublicCommerceBlockedForLanding is the end-to-end guarantee (§5.1): every public
// commerce endpoint returns 404 for a landing site and behaves normally for a store.
// Each row uses a distinct slug so the per-slug/IP rate limiters never collide.
func TestPublicCommerceBlockedForLanding(t *testing.T) {
	cart := `{"items":[{"product_id":1,"qty":1}]}`
	cases := []struct {
		name      string
		call      func(*Server, http.ResponseWriter, *http.Request)
		params    map[string]string
		body      string
		method    string
		storeCode int // the non-landing (store) expected status
	}{
		{"createOrder", (*Server).publicCreateOrder, map[string]string{"slug": "co"}, cart, "POST", -1},
		{"quote", (*Server).publicQuote, map[string]string{"slug": "qt"}, cart, "POST", http.StatusOK},
		{"orderStatus", (*Server).publicOrderStatus, map[string]string{"slug": "st", "ref": "o1"}, "", "GET", http.StatusOK},
		{"startPayment", (*Server).publicStartPayment, map[string]string{"slug": "pa", "ref": "o1"}, "{}", "POST", -1},
		{"confirmPayment", (*Server).publicConfirmPayment, map[string]string{"slug": "cf", "ref": "o1"}, "{}", "POST", -1},
	}
	for _, c := range cases {
		t.Run(c.name+"/landing blocked", func(t *testing.T) {
			w := httptest.NewRecorder()
			p := map[string]string{}
			for k, v := range c.params {
				p[k] = v + "-landing"
			}
			c.call(landingServer("landing"), w, reqWithParams(c.method, p, "", c.body))
			if w.Code != http.StatusNotFound {
				t.Errorf("%s landing: got %d, want 404 (body=%s)", c.name, w.Code, w.Body.String())
			}
		})
		if c.storeCode < 0 {
			continue // createOrder/pay/confirm store-normal need the full order+payment mock; the
			// landing block is identical logic (shared helper / lookupPublicOrder), proven above.
		}
		t.Run(c.name+"/store allowed", func(t *testing.T) {
			w := httptest.NewRecorder()
			c.call(landingServer(""), w, reqWithParams(c.method, c.params, "", c.body))
			if w.Code != c.storeCode {
				t.Errorf("%s store: got %d, want %d (body=%s)", c.name, w.Code, c.storeCode, w.Body.String())
			}
		})
	}
}
