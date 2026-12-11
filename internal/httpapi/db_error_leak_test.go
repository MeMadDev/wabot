package httpapi

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/reputation"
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
