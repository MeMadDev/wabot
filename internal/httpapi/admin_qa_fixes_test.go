package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/payment"
	"github.com/memaddev/wabot/internal/products"
)

// cancelRecorder is the fake Razorpay for admin revokes: it records every
// immediate cancel and fails them when err is set.
type cancelRecorder struct {
	fakeRazorpay
	mu     sync.Mutex
	err    error
	now    []string
	during func() // runs inside a cancel: a write that lands meanwhile
}

func (c *cancelRecorder) CancelSubscriptionNow(_ context.Context, id string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = append(c.now, id)
	if c.during != nil {
		c.during()
	}
	return c.err
}

func (c *cancelRecorder) cancelled() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.now...)
}

var _ payment.Provider = (*cancelRecorder)(nil)

func TestPublicPriceBookWithholdsUnpublishedPrices(t *testing.T) {
	book := []products.Product{
		{SKU: products.WhatsApp, Name: "WhatsApp AI", MonthlyPaise: 99900, QuarterlyPaise: 249900, AnnualPaise: 899900, Status: products.StatusLive},
		{SKU: products.Website, Name: "Website Builder", MonthlyPaise: 9900, AnnualPaise: 94800, Status: products.StatusHidden},
		{SKU: products.PetShop, Name: "Pet Shop", MonthlyPaise: 99900, QuarterlyPaise: 249900, AnnualPaise: 899900, Status: products.StatusComingSoon},
	}
	got := publicPriceBook(book)
	if len(got) != len(book) {
		t.Fatalf("rows: got %d, want %d (a hidden row keeps its status so the site can hide it)", len(got), len(book))
	}
	if got[0] != book[0] {
		t.Errorf("a live product's prices changed: %+v", got[0])
	}
	for _, p := range got[1:] {
		if p.MonthlyPaise != 0 || p.QuarterlyPaise != 0 || p.AnnualPaise != 0 {
			t.Errorf("%s: price published: %+v", p.SKU, p)
		}
	}
	if got[1].Status != products.StatusHidden || got[2].Status != products.StatusComingSoon {
		t.Errorf("statuses changed: %+v", got)
	}
	if book[2].MonthlyPaise != 99900 {
		t.Error("publicPriceBook mutated the price book it was given")
	}
}

type adminQAEnv struct {
	pg    *bot.PostgresStore
	s     *Server
	h     http.Handler
	admin string
	owner string
	ws    string
	rzp   *cancelRecorder
}

func newAdminQAEnv(t *testing.T) *adminQAEnv {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("set DATABASE_URL (local test Postgres) to run")
	}
	ctx := context.Background()
	pg, err := bot.NewPostgresStore(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pg.Close)
	if err := pg.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	w, err := pg.GetOrCreateWorkspace(randomTestUUID(t))
	if err != nil {
		t.Fatal(err)
	}
	az := newAdminAuthz(t)
	rzp := &cancelRecorder{}
	s := &Server{store: pg, keyFunc: az.keyFunc, billing: rzp, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	return &adminQAEnv{pg: pg, s: s, h: s.Router(), admin: az.token(t, map[string]any{"role": "admin"}),
		owner: az.token(t, map[string]any{"role": "user"}), ws: w.ID, rzp: rzp}
}

func (e *adminQAEnv) do(t *testing.T, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	return e.doAs(t, e.admin, method, path, body)
}

func (e *adminQAEnv) doAs(t *testing.T, token, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

func (e *adminQAEnv) entitlement(t *testing.T, sku products.SKU) *products.Entitlement {
	t.Helper()
	ents, err := e.pg.Entitlements(e.ws)
	if err != nil {
		t.Fatal(err)
	}
	for i := range ents {
		if ents[i].SKU == sku {
			return &ents[i]
		}
	}
	return nil
}

func (e *adminQAEnv) adjustments(t *testing.T) int {
	t.Helper()
	recs, err := e.pg.BillingHistory(e.ws)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, r := range recs {
		if r.SKU == string(products.WhatsApp) && r.Kind == "adjustment" {
			n++
		}
	}
	return n
}

func (e *adminQAEnv) linkAutopay(t *testing.T, subID string) {
	t.Helper()
	if err := e.pg.SetEntitlement(e.ws, products.Entitlement{
		SKU: products.WhatsApp, State: products.StateActive, Period: products.PeriodMonthly,
		RazorpaySubscriptionID: subID,
	}); err != nil {
		t.Fatal(err)
	}
}

// D3: revoking a product tied to autopay cancels the Razorpay subscription
// first; a failed or impossible cancel leaves the row untouched.
func TestAdminRevokeCancelsAutopay(t *testing.T) {
	e := newAdminQAEnv(t)
	path := "/api/admin/workspaces/" + e.ws + "/products/whatsapp"

	t.Run("razorpay refuses: 502, row kept", func(t *testing.T) {
		e.linkAutopay(t, "sub_qa_fail")
		e.rzp.err = errors.New("razorpay down")
		defer func() { e.rzp.err = nil }()
		rec := e.do(t, http.MethodPut, path, `{"state":"none"}`)
		if rec.Code != http.StatusBadGateway {
			t.Fatalf("got %d (%s), want 502", rec.Code, rec.Body)
		}
		if !strings.Contains(rec.Body.String(), "not changed") {
			t.Errorf("message does not say the product was kept: %s", rec.Body)
		}
		if got := e.entitlement(t, products.WhatsApp); got == nil || got.RazorpaySubscriptionID != "sub_qa_fail" || got.State != products.StateActive {
			t.Fatalf("row changed after a failed cancel: %+v", got)
		}
	})

	t.Run("no billing configured: 409, row kept", func(t *testing.T) {
		e.linkAutopay(t, "sub_qa_nobilling")
		e.s.billing = nil
		defer func() { e.s.billing = e.rzp }()
		before := len(e.rzp.cancelled())
		rec := e.do(t, http.MethodPut, path, `{"state":"none"}`)
		if rec.Code != http.StatusConflict {
			t.Fatalf("got %d (%s), want 409", rec.Code, rec.Body)
		}
		if got := e.entitlement(t, products.WhatsApp); got == nil || got.RazorpaySubscriptionID != "sub_qa_nobilling" {
			t.Fatalf("row changed with no billing client: %+v", got)
		}
		if len(e.rzp.cancelled()) != before {
			t.Error("a cancel was attempted with no billing client")
		}
	})

	t.Run("cancel succeeds: subscription cancelled now, row removed, audited", func(t *testing.T) {
		e.linkAutopay(t, "sub_qa_ok")
		before := e.adjustments(t)
		rec := e.do(t, http.MethodPut, path, `{"state":"none"}`)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("got %d (%s), want 204", rec.Code, rec.Body)
		}
		calls := e.rzp.cancelled()
		if len(calls) == 0 || calls[len(calls)-1] != "sub_qa_ok" {
			t.Fatalf("immediate cancel calls: %v, want the last one for sub_qa_ok", calls)
		}
		if got := e.entitlement(t, products.WhatsApp); got != nil {
			t.Fatalf("row still present after revoke: %+v", got)
		}
		if after := e.adjustments(t); after != before+1 {
			t.Errorf("adjustment rows: %d -> %d, want one more", before, after)
		}
	})

	t.Run("no subscription: removed without a Razorpay call", func(t *testing.T) {
		if err := e.pg.AdjustEntitlement(e.ws, products.Entitlement{SKU: products.WhatsApp, State: products.StateActive}); err != nil {
			t.Fatal(err)
		}
		e.s.billing = nil
		defer func() { e.s.billing = e.rzp }()
		before := len(e.rzp.cancelled())
		if rec := e.do(t, http.MethodPut, path, `{"state":"none"}`); rec.Code != http.StatusNoContent {
			t.Fatalf("got %d (%s), want 204", rec.Code, rec.Body)
		}
		if len(e.rzp.cancelled()) != before {
			t.Error("a Razorpay cancel ran for a row with no subscription")
		}
		if got := e.entitlement(t, products.WhatsApp); got != nil {
			t.Fatalf("row still present: %+v", got)
		}
	})
}

// D7: every admin route that names a workspace (or a task) answers 404
// {"error":"<kind> not found"} for an unknown or malformed id.
func TestAdminRoutesUnknownIDIs404(t *testing.T) {
	e := newAdminQAEnv(t)
	missing := "00000000-0000-4000-8000-00000000beef"
	for _, ws := range []string{missing, "not-a-uuid"} {
		for _, c := range []struct{ method, path, body string }{
			{http.MethodPost, "/api/admin/workspaces/" + ws + "/reset", ``},
			{http.MethodGet, "/api/admin/workspaces/" + ws + "/usage", ``},
			{http.MethodPost, "/api/admin/workspaces/" + ws + "/message-packs", `{"messages":100}`},
			{http.MethodGet, "/api/admin/reputation/" + ws, ``},
			{http.MethodPut, "/api/admin/reputation/" + ws, `{}`},
			{http.MethodGet, "/api/admin/workspaces/" + ws + "/billing", ``},
			{http.MethodGet, "/api/admin/workspaces/" + ws + "/products", ``},
		} {
			rec := e.do(t, c.method, c.path, c.body)
			if rec.Code != http.StatusNotFound {
				t.Errorf("%s %s: got %d (%s), want 404", c.method, c.path, rec.Code, rec.Body)
				continue
			}
			var body map[string]string
			_ = json.Unmarshal(rec.Body.Bytes(), &body)
			if body["error"] != "workspace not found" {
				t.Errorf("%s %s: body %s, want {\"error\":\"workspace not found\"}", c.method, c.path, rec.Body)
			}
		}
	}
	if recs, _ := e.pg.BillingHistory(missing); len(recs) != 0 {
		t.Errorf("billing rows written for an unknown workspace: %+v", recs)
	}

	// A real workspace still gets its normal answers.
	if rec := e.do(t, http.MethodGet, "/api/admin/workspaces/"+e.ws+"/usage", ``); rec.Code != http.StatusOK {
		t.Errorf("usage on a real workspace: got %d (%s), want 200", rec.Code, rec.Body)
	}
	if rec := e.do(t, http.MethodGet, "/api/admin/reputation/"+e.ws, ``); rec.Code != http.StatusOK {
		t.Errorf("reputation on a real workspace: got %d (%s), want 200", rec.Code, rec.Body)
	}

	for _, id := range []string{missing, "not-a-uuid"} {
		for _, method := range []string{http.MethodPut, http.MethodDelete} {
			rec := e.do(t, method, "/api/admin/tasks/"+id, `{"title":"qa"}`)
			if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"task not found"`) {
				t.Errorf("task %s %s: got %d (%s), want 404 task not found", method, id, rec.Code, rec.Body)
			}
			if strings.Contains(rec.Body.String(), "SQLSTATE") {
				t.Errorf("task %s %s leaked a DB error: %s", method, id, rec.Body)
			}
		}
	}
	if rec := e.do(t, http.MethodGet, "/api/admin/workspaces/"+e.ws+"/billing", ``); rec.Code != http.StatusOK {
		t.Errorf("billing on a real workspace: got %d (%s), want 200", rec.Code, rec.Body)
	}
	created, err := e.pg.CreateTask(context.Background(), bot.AdminTask{Title: "qa task", Category: "development", Status: "backlog", Priority: "medium"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.pg.DeleteTask(context.Background(), created.ID) })
	if rec := e.do(t, http.MethodPut, "/api/admin/tasks/"+created.ID, `{"title":"qa task renamed"}`); rec.Code != http.StatusNoContent {
		t.Errorf("task PUT on a real task: got %d (%s), want 204", rec.Code, rec.Body)
	}
}

// D6: /public/plans never publishes a hidden product's price (or the Pets
// price), and a product can't be made live with no price at all.
func TestPublicPlansAndLiveWithoutPrice(t *testing.T) {
	e := newAdminQAEnv(t)
	book, err := e.pg.Pricing()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, p := range book {
			_ = e.pg.SetPrice(p)
		}
		plansCacheMu.Lock()
		plansCache = nil
		plansCacheMu.Unlock()
	})

	if rec := e.do(t, http.MethodPut, "/api/admin/pricing/website", `{"name":"Website Builder","monthly_paise":9900,"annual_paise":94800,"status":"hidden"}`); rec.Code != http.StatusNoContent {
		t.Fatalf("hide website: got %d (%s)", rec.Code, rec.Body)
	}
	pub := httptest.NewRecorder()
	e.s.publicPlans(pub, httptest.NewRequest(http.MethodGet, "/public/plans", nil))
	if pub.Code != http.StatusOK {
		t.Fatalf("public plans: %d %s", pub.Code, pub.Body)
	}
	var out struct {
		Products []products.Product `json:"products"`
	}
	if err := json.Unmarshal(pub.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	seen := map[products.SKU]products.Product{}
	for _, p := range out.Products {
		seen[p.SKU] = p
	}
	// The Pets price is covered by TestPublicPriceBookWithholdsUnpublishedPrices.
	for _, sku := range []products.SKU{products.Website, products.PetShop} {
		p, ok := seen[sku]
		if !ok && sku == products.Website {
			t.Fatal("the hidden website row is missing: the site needs its status")
		}
		if p.MonthlyPaise != 0 || p.QuarterlyPaise != 0 || p.AnnualPaise != 0 {
			t.Errorf("%s price published on /public/plans: %+v", sku, p)
		}
	}
	if seen[products.Website].Status != products.StatusHidden {
		t.Errorf("website status on /public/plans: %+v, want hidden", seen[products.Website])
	}
	if wa := seen[products.WhatsApp]; wa.MonthlyPaise == 0 {
		t.Errorf("the live WhatsApp price went missing: %+v", wa)
	}

	rec := e.do(t, http.MethodPut, "/api/admin/pricing/reviews",
		`{"name":"Reviews","monthly_paise":0,"quarterly_paise":0,"annual_paise":0,"status":"live"}`)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "price") {
		t.Fatalf("live with no price: got %d (%s), want 400", rec.Code, rec.Body)
	}
	if rec := e.do(t, http.MethodPut, "/api/admin/pricing/reviews",
		`{"name":"Reviews","monthly_paise":0,"quarterly_paise":0,"annual_paise":0,"status":"coming_soon"}`); rec.Code != http.StatusNoContent {
		t.Errorf("coming soon with no price: got %d (%s), want 204", rec.Code, rec.Body)
	}
}

// Security #1: GET /api/plans hides the Pets price from an owner who does not
// hold pet_shop, shows it to one who does (any state), and to a platform admin.
func TestOwnerPlansWithholdPetsPrice(t *testing.T) {
	e := newAdminQAEnv(t)
	ownerWS, err := e.pg.GetOrCreateWorkspace("00000000-0000-4000-8000-000000000001")
	if err != nil {
		t.Fatal(err)
	}
	book, err := e.pg.Pricing()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = e.pg.RemoveEntitlement(ownerWS.ID, products.PetShop)
		for _, p := range book {
			_ = e.pg.SetPrice(p)
		}
	})
	pet := products.Product{SKU: products.PetShop, Name: "Pet Shop", MonthlyPaise: 99900, QuarterlyPaise: 249900, AnnualPaise: 899900, Status: products.StatusComingSoon}
	if err := e.pg.SetPrice(pet); err != nil {
		t.Fatal(err)
	}
	petPrice := func(token string) int64 {
		t.Helper()
		rec := e.doAs(t, token, http.MethodGet, "/api/plans", ``)
		if rec.Code != http.StatusOK {
			t.Fatalf("/api/plans: %d %s", rec.Code, rec.Body)
		}
		var out struct {
			Products []products.Product `json:"products"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		for _, p := range out.Products {
			if p.SKU == products.PetShop {
				return p.MonthlyPaise + p.QuarterlyPaise + p.AnnualPaise
			}
		}
		t.Fatal("pet_shop row missing from /api/plans")
		return 0
	}
	_ = e.pg.RemoveEntitlement(ownerWS.ID, products.PetShop)
	if got := petPrice(e.owner); got != 0 {
		t.Errorf("owner without pet_shop sees the Pets price (%d paise total)", got)
	}
	if got := petPrice(e.admin); got == 0 {
		t.Error("platform admin lost the Pets price")
	}
	if err := e.pg.AdjustEntitlement(ownerWS.ID, products.Entitlement{SKU: products.PetShop, State: products.StateCanceled}); err != nil {
		t.Fatal(err)
	}
	if got := petPrice(e.owner); got == 0 {
		t.Error("an owner holding pet_shop (canceled) can't see its own plan price")
	}
}

// N8: every admin state change on a row with a running autopay cancels it at
// Razorpay first, except keeping it active on the same monthly plan.
func TestAdminStateChangeCancelsAutopay(t *testing.T) {
	e := newAdminQAEnv(t)
	path := "/api/admin/workspaces/" + e.ws + "/products/whatsapp"
	t.Cleanup(func() { _ = e.pg.RemoveEntitlement(e.ws, products.WhatsApp) })

	for _, c := range []struct {
		body       string
		state      products.State
		wantCancel bool
	}{
		{`{"state":"test"}`, products.StateTest, true},
		{`{"state":"canceled"}`, products.StateCanceled, true},
		{`{"state":"past_due","period":"monthly"}`, products.StatePastDue, true},
		{`{"state":"test","period":"monthly"}`, products.StateTest, true},
		{`{"state":"canceled","period":"monthly"}`, products.StateCanceled, true},
		{`{"state":"active"}`, products.StateActive, true},
		{`{"state":"active","period":"quarterly"}`, products.StateActive, true},
		{`{"state":"active","period":"yearly"}`, products.StateActive, true},
		{`{"state":"active","period":"monthly"}`, products.StateActive, true}, // no end: a lifetime comp (security L3)
		{`{"state":"active","period":"monthly","current_period_end":"2030-01-01T00:00:00Z"}`, products.StateActive, false},
	} {
		t.Run(c.body, func(t *testing.T) {
			sub := "sub_n8_" + string(c.state)
			e.linkAutopay(t, sub)
			before := len(e.rzp.cancelled())
			if rec := e.do(t, http.MethodPut, path, c.body); rec.Code != http.StatusNoContent {
				t.Fatalf("got %d (%s), want 204", rec.Code, rec.Body)
			}
			calls := e.rzp.cancelled()[before:]
			got := e.entitlement(t, products.WhatsApp)
			if got == nil || got.State != c.state {
				t.Fatalf("row after write: %+v, want state %s", got, c.state)
			}
			if c.wantCancel {
				if len(calls) != 1 || calls[0] != sub {
					t.Errorf("immediate cancels: %v, want [%s]", calls, sub)
				}
				if got.RazorpaySubscriptionID != "" {
					t.Errorf("cancelled subscription still linked: %+v", *got)
				}
			} else {
				if len(calls) != 0 {
					t.Errorf("keeping the monthly autopay active cancelled it: %v", calls)
				}
				if got.RazorpaySubscriptionID != sub {
					t.Errorf("kept autopay lost its subscription: %+v", *got)
				}
			}
		})
	}

	t.Run("razorpay refuses: 502, row untouched", func(t *testing.T) {
		e.linkAutopay(t, "sub_n8_fail")
		e.rzp.err = errors.New("razorpay down")
		defer func() { e.rzp.err = nil }()
		if rec := e.do(t, http.MethodPut, path, `{"state":"canceled"}`); rec.Code != http.StatusBadGateway {
			t.Fatalf("got %d (%s), want 502", rec.Code, rec.Body)
		}
		if got := e.entitlement(t, products.WhatsApp); got == nil || got.State != products.StateActive || got.RazorpaySubscriptionID != "sub_n8_fail" {
			t.Fatalf("row changed after a failed cancel: %+v", got)
		}
	})

	t.Run("no billing client: 409, row untouched", func(t *testing.T) {
		e.linkAutopay(t, "sub_n8_nobilling")
		e.s.billing = nil
		defer func() { e.s.billing = e.rzp }()
		if rec := e.do(t, http.MethodPut, path, `{"state":"test"}`); rec.Code != http.StatusConflict {
			t.Fatalf("got %d (%s), want 409", rec.Code, rec.Body)
		}
		if got := e.entitlement(t, products.WhatsApp); got == nil || got.State != products.StateActive || got.RazorpaySubscriptionID != "sub_n8_nobilling" {
			t.Fatalf("row changed with no billing client: %+v", got)
		}
	})

	t.Run("autopay already set to end: no Razorpay call", func(t *testing.T) {
		if err := e.pg.SetEntitlement(e.ws, products.Entitlement{
			SKU: products.WhatsApp, State: products.StateActive, Period: products.PeriodMonthly,
			RazorpaySubscriptionID: "sub_n8_ending", CancelAtPeriodEnd: true,
		}); err != nil {
			t.Fatal(err)
		}
		e.s.billing = nil
		defer func() { e.s.billing = e.rzp }()
		if rec := e.do(t, http.MethodPut, path, `{"state":"active","period":"yearly"}`); rec.Code != http.StatusNoContent {
			t.Fatalf("got %d (%s), want 204", rec.Code, rec.Body)
		}
	})
}
