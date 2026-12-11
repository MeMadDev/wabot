package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/customer"
	"github.com/memaddev/wabot/internal/payment"
	"github.com/memaddev/wabot/internal/reputation"
	"github.com/memaddev/wabot/internal/website"
)

// leakText is what a raw pgx error looks like; none of it may reach a body.
const leakText = `ERROR: relation "secret_table" does not exist (SQLSTATE 42P01)`

var errLeak = errors.New(leakText)

// failingStore fails every admin and reputation call with a raw DB error.
type failingStore struct{ bot.Store }

func (failingStore) ListAuthUsers(context.Context) ([]bot.AuthUser, error) { return nil, errLeak }
func (failingStore) UpdateAuthUserPlan(context.Context, string, string, string) error {
	return errLeak
}
func (failingStore) ListAdminWorkspaces(context.Context) ([]bot.AdminWorkspaceDetail, error) {
	return nil, errLeak
}
func (failingStore) ResetWorkspace(context.Context, string) error { return errLeak }
func (failingStore) DeleteOrphanWorkspaces(context.Context) (bot.OrphanCleanupResult, error) {
	return bot.OrphanCleanupResult{}, errLeak
}
func (failingStore) SetWorkspaceVertical(context.Context, string, string) error { return errLeak }

func (failingStore) GetReputationConfig(string) (reputation.Config, error) {
	return reputation.Config{}, errLeak
}
func (failingStore) SaveReputationConfig(string, reputation.ConfigInput) error { return errLeak }
func (failingStore) IncrementReputationScans(string) error                     { return errLeak }
func (failingStore) CreateReputationResponse(string, reputation.Response) (reputation.Response, error) {
	return reputation.Response{}, errLeak
}
func (failingStore) ListReputationResponses(string, string, int) ([]reputation.Response, error) {
	return nil, errLeak
}
func (failingStore) AggregateReputation(string) (reputation.Aggregate, error) {
	return reputation.Aggregate{}, errLeak
}
func (failingStore) SetReputationApproved(string, string, bool) error { return errLeak }
func (failingStore) SetReputationHandled(string, string, bool) error  { return errLeak }
func (failingStore) ApprovedReviews(string, int) ([]reputation.Response, error) {
	return nil, errLeak
}

var _ reputation.Store = failingStore{}

// A failed DB call on the admin and owner reputation paths answers a generic
// 500 and logs the cause; the raw error text never reaches the body.
func TestDBErrorsNeverReach500Bodies(t *testing.T) {
	var logs bytes.Buffer
	s := &Server{store: failingStore{}, log: slog.New(slog.NewTextHandler(&logs, nil))}
	for _, c := range []struct {
		name    string
		handler http.HandlerFunc
		body    string
		params  map[string]string
	}{
		{"list users", s.platformListUsers, ``, nil},
		{"update plan", s.platformUpdatePlan, `{"plan":"pro"}`, map[string]string{"uid": "u1"}},
		{"list workspaces", s.platformListWorkspaces, ``, nil},
		{"reset workspace", s.adminResetWorkspace, ``, map[string]string{"wsID": "ws-1"}},
		{"orphan cleanup", s.adminCleanupOrphanWorkspaces, ``, nil},
		{"set vertical", s.adminSetWorkspaceVertical, `{"vertical":"pet_shop"}`, map[string]string{"wsID": "ws-1"}},
		{"reputation config", s.getReputationConfig, ``, nil},
		{"save reputation config", s.putReputationConfig, `{"connector":"manual"}`, nil},
		{"list reputation", s.listReputation, ``, nil},
		{"approve review", s.setReputationApproved, `{"value":true}`, map[string]string{"id": "r1"}},
		{"handle feedback", s.setReputationHandled, `{"value":true}`, map[string]string{"id": "r1"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			logs.Reset()
			rctx := chi.NewRouteContext()
			for k, v := range c.params {
				rctx.URLParams.Add(k, v)
			}
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(c.body))
			ctx := context.WithValue(req.Context(), chi.RouteCtxKey, rctx)
			ctx = context.WithValue(ctx, ctxKeyWorkspace, "ws-1")
			rec := httptest.NewRecorder()
			c.handler(rec, req.WithContext(ctx))
			if rec.Code != http.StatusInternalServerError {
				t.Fatalf("got %d (%s), want 500", rec.Code, rec.Body)
			}
			if b := rec.Body.String(); strings.Contains(b, "SQLSTATE") || strings.Contains(b, "secret_table") {
				t.Fatalf("500 body leaks the DB error: %s", b)
			}
			if !strings.Contains(logs.String(), "secret_table") {
				t.Errorf("the DB error was not logged: %s", logs.String())
			}
		})
	}
}

// rzpLeak is a raw Razorpay error body carrying a key id; none of it may reach a body.
const rzpLeak = `razorpay 401: {"error":{"code":"BAD_REQUEST_ERROR","description":"Authentication failed"}} key rzp_live_LEAKKEY`

// publicLeakStore serves one published store, one order in it and one product,
// and fails every write and list a public route makes with a raw DB error. The
// embedded nil *bot.PostgresStore gives it the interfaces; every method a test
// reaches is overridden here.
type publicLeakStore struct{ *bot.PostgresStore }

const leakWS = "ws-leak"

func (publicLeakStore) GetPublishedBySlug(string) (website.Site, error) {
	return website.Site{WorkspaceID: leakWS, Slug: "shop", Published: true, Exists: true}, nil
}
func (publicLeakStore) GetOrder(id string) (bot.Order, error) {
	return bot.Order{ID: id, WorkspaceID: leakWS, Amount: 50000, Currency: "INR"}, nil
}
func (publicLeakStore) ListProductsByWorkspace(string, string) ([]bot.Product, error) {
	return []bot.Product{{ID: 7}}, nil
}
func (publicLeakStore) GetPaymentCredentials(string) (bot.PaymentCredentials, bool) {
	return bot.PaymentCredentials{}, false // the platform gateway (leakyGateway) takes the call
}
func (publicLeakStore) MarkOrderPaymentFailed(string) error { return nil }
func (publicLeakStore) CreateReview(string, bot.Review) (bot.Review, error) {
	return bot.Review{}, errLeak
}
func (publicLeakStore) ListReviews(string, int64) ([]bot.Review, error) { return nil, errLeak }
func (publicLeakStore) CreateCustomer(string, string, string, string, string) (customer.Customer, error) {
	return customer.Customer{}, errLeak
}
func (publicLeakStore) GetEditable(string) (website.EditableSite, error) {
	return website.EditableSite{}, errLeak
}

// leakyGateway fails every call with a raw gateway body.
type leakyGateway struct{ fakeRazorpay }

func (*leakyGateway) CreateIntent(context.Context, payment.Order) (payment.Intent, error) {
	return payment.Intent{}, errors.New(rzpLeak)
}
func (*leakyGateway) Verify(context.Context, string, map[string]any) (payment.Result, error) {
	return payment.Result{}, errors.New(rzpLeak)
}

// Public routes first: a failed DB or gateway call answers a generic 5xx and
// logs the cause; neither the SQLSTATE nor the merchant's Razorpay error body
// reaches an anonymous shopper.
func TestPublicErrorsNeverReach5xxBodies(t *testing.T) {
	var logs bytes.Buffer
	restore := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	defer slog.SetDefault(restore)
	s := &Server{store: publicLeakStore{}, payments: &leakyGateway{}, customerSessions: customer.NewSessions("test-secret"),
		log: slog.New(slog.NewTextHandler(&logs, nil))}
	for _, c := range []struct {
		name    string
		handler http.HandlerFunc
		body    string
		params  map[string]string
		query   string
		want    int
		leak    string
	}{
		{"start payment (orders.go)", s.publicStartPayment, ``, map[string]string{"slug": "shop", "ref": "ord-1"}, "", http.StatusBadGateway, "rzp_live_LEAKKEY"},
		{"confirm payment (orders.go)", s.publicConfirmPayment, `{}`, map[string]string{"slug": "shop", "ref": "ord-1"}, "", http.StatusBadGateway, "rzp_live_LEAKKEY"},
		{"create review (reviews.go)", s.publicCreateReview, `{"product_id":7,"rating":5}`, map[string]string{"slug": "shop"}, "", http.StatusInternalServerError, "secret_table"},
		{"list reviews (reviews.go)", s.publicListReviews, ``, map[string]string{"slug": "shop"}, "?product_id=7", http.StatusInternalServerError, "secret_table"},
		{"customer signup (customers.go)", s.customerSignup, `{"email":"a@example.com","password":"longenough1"}`, map[string]string{"slug": "shop"}, "", http.StatusInternalServerError, "secret_table"},
		{"owner website (website.go)", s.getWebsite, ``, nil, "", http.StatusInternalServerError, "secret_table"},
	} {
		t.Run(c.name, func(t *testing.T) {
			logs.Reset()
			rctx := chi.NewRouteContext()
			for k, v := range c.params {
				rctx.URLParams.Add(k, v)
			}
			req := httptest.NewRequest(http.MethodPost, "/"+c.query, strings.NewReader(c.body))
			req.RemoteAddr = "203.0.113.9:1234"
			ctx := context.WithValue(req.Context(), chi.RouteCtxKey, rctx)
			ctx = context.WithValue(ctx, ctxKeyWorkspace, leakWS)
			rec := httptest.NewRecorder()
			c.handler(rec, req.WithContext(ctx))
			if rec.Code != c.want {
				t.Fatalf("got %d (%s), want %d", rec.Code, rec.Body, c.want)
			}
			b := rec.Body.String()
			for _, leak := range []string{c.leak, "SQLSTATE", "BAD_REQUEST_ERROR"} {
				if strings.Contains(b, leak) {
					t.Fatalf("5xx body leaks %q: %s", leak, b)
				}
			}
			if !strings.Contains(logs.String(), c.leak) {
				t.Errorf("the cause was not logged: %s", logs.String())
			}
		})
	}
}

// writeErr keeps a fixed 5xx message (errorString) word for word and replaces
// anything else, wrapped fixed messages included, with a generic one.
func TestWriteErrSanitises5xx(t *testing.T) {
	restore := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	defer slog.SetDefault(restore)
	for _, c := range []struct {
		status int
		err    error
		want   string
	}{
		{http.StatusInternalServerError, errorString("couldn't save — please try again"), "couldn't save — please try again"},
		{http.StatusServiceUnavailable, errPaymentsOff, string(errPaymentsOff)},
		{http.StatusInternalServerError, errLeak, msgServerError},
		{http.StatusServiceUnavailable, errLeak, msgServerError},
		{http.StatusBadGateway, errors.New(rzpLeak), msgUpstreamError},
		{http.StatusGatewayTimeout, errors.New(rzpLeak), msgUpstreamError},
		{http.StatusInternalServerError, fmt.Errorf("%w: %v", errorString("fixed"), errLeak), msgServerError},
		{http.StatusBadRequest, errors.New("name is required"), "name is required"},
	} {
		rec := httptest.NewRecorder()
		writeErr(rec, c.status, c.err)
		if got := decode(t, rec)["error"]; rec.Code != c.status || got != c.want {
			t.Errorf("writeErr(%d, %q) = %d %q, want %q", c.status, c.err, rec.Code, got, c.want)
		}
	}
}

// Ask-AI: a failed log query shows the admin Postgres's own message for a
// mistake in the query, never the SQLSTATE; anything else is a fixed line.
func TestAdminLogsAskQueryErrorSanitised(t *testing.T) {
	for _, c := range []struct {
		err     error
		want    string
		mustNot string
	}{
		{&pgconn.PgError{Code: "42703", Message: `column "nope" does not exist`}, `column "nope" does not exist`, "42703"},
		{&pgconn.PgError{Code: "57014", Message: "canceling statement due to statement timeout"}, "it took too long", "57014"},
		{&pgconn.PgError{Code: "42501", Message: "permission denied for table bots"}, "it reads data outside the log tables", "bots"},
		{&pgconn.PgError{Code: "XX000", Message: "internal error at secret_table"}, "the database could not run it", "secret_table"},
		{errLeak, "the database could not run it", "secret_table"},
	} {
		store := &askFakeStore{err: c.err}
		w := askReq(newAskServer(store, &askFakeLLM{sql: "select count(*) from request_logs"}), "owner-sanitise-"+c.want)
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		answer, _ := out["answer"].(string)
		if w.Code != http.StatusOK || !strings.Contains(answer, c.want) || strings.Contains(answer, c.mustNot) ||
			strings.Contains(answer, "SQLSTATE") {
			t.Errorf("err %v: %d answer %q, want it to name %q without %q", c.err, w.Code, answer, c.want, c.mustNot)
		}
	}
}
