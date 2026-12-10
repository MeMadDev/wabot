package httpapi

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/products"
)

// adminAuthz signs ES256 Supabase-shaped tokens against a stub keyFunc, so the
// tests drive the real Router (requireAuth → requirePlatformAdmin → handler).
type adminAuthz struct {
	priv *ecdsa.PrivateKey
}

func newAdminAuthz(t *testing.T) adminAuthz {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return adminAuthz{priv: priv}
}

func (a adminAuthz) keyFunc(*jwt.Token) (any, error) { return &a.priv.PublicKey, nil }

func (a adminAuthz) token(t *testing.T, appMeta map[string]any) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.MapClaims{
		"aud": "authenticated", "sub": "00000000-0000-4000-8000-000000000001",
		"email": "someone@example.com", "exp": time.Now().Add(time.Hour).Unix(),
		"app_metadata": appMeta,
	})
	s, err := tok.SignedString(a.priv)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func adminPut(t *testing.T, h http.Handler, path, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPut, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// The admin entitlement/vertical writes are the "make this workspace live" lever:
// only a platform admin (app_metadata.role=admin) may reach them.
func TestAdminWorkspaceWritesRequirePlatformAdmin(t *testing.T) {
	az := newAdminAuthz(t)
	s := &Server{keyFunc: az.keyFunc, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	h := s.Router()
	ws := "00000000-0000-4000-8000-0000000000aa"
	routes := []struct{ path, body string }{
		{"/api/admin/workspaces/" + ws + "/vertical", `{"vertical":"pet_shop"}`},
		{"/api/admin/workspaces/" + ws + "/products/pet_shop", `{"state":"active"}`},
	}
	user := az.token(t, map[string]any{"role": "user"})
	admin := az.token(t, map[string]any{"role": "admin"})
	for _, rt := range routes {
		if rec := adminPut(t, h, rt.path, "", rt.body); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s no token: got %d, want 401", rt.path, rec.Code)
		}
		if rec := adminPut(t, h, rt.path, user, rt.body); rec.Code != http.StatusForbidden {
			t.Errorf("%s non-admin: got %d, want 403", rt.path, rec.Code)
		}
		// No store here: an admin gets past the gate to the handler's 503.
		if rec := adminPut(t, h, rt.path, admin, rt.body); rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s admin without store: got %d, want 503 (handler reached)", rt.path, rec.Code)
		}
	}
}

// The free-trial admin routes (grant, end, decline, the request inbox) are the
// same lever: 401 without a token, 403 for a signed-in non-admin.
func TestAdminTrialRoutesRequirePlatformAdmin(t *testing.T) {
	az := newAdminAuthz(t)
	s := &Server{keyFunc: az.keyFunc, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	h := s.Router()
	ws := "00000000-0000-4000-8000-0000000000aa"
	call := func(method, path, token, body string) int {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	user := az.token(t, map[string]any{"role": "user"})
	spoofed := az.token(t, map[string]any{"role": "Admin", "is_admin": "true"})
	admin := az.token(t, map[string]any{"role": "admin"})
	for _, rt := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/admin/trial-requests?status=open", ""},
		{http.MethodPost, "/api/admin/trial-requests/" + ws + "/decline", ""},
		{http.MethodPost, "/api/admin/workspaces/" + ws + "/pet/trial", `{"days":15,"pet_mode":true}`},
		{http.MethodDelete, "/api/admin/workspaces/" + ws + "/pet/trial", ""},
	} {
		if code := call(rt.method, rt.path, "", rt.body); code != http.StatusUnauthorized {
			t.Errorf("%s %s no token: got %d, want 401", rt.method, rt.path, code)
		}
		for name, tok := range map[string]string{"non-admin": user, "look-alike role": spoofed} {
			if code := call(rt.method, rt.path, tok, rt.body); code != http.StatusForbidden {
				t.Errorf("%s %s %s: got %d, want 403", rt.method, rt.path, name, code)
			}
		}
		// No store here: an admin gets past the gate to the handler's 503.
		if code := call(rt.method, rt.path, admin, rt.body); code != http.StatusServiceUnavailable {
			t.Errorf("%s %s admin without store: got %d, want 503 (handler reached)", rt.method, rt.path, code)
		}
	}
}

// Same routes over a real Postgres: admin → 204, non-admin → 403 with no write;
// an unknown/non-uuid workspace → 404 without leaking the DB error; an admin
// adjustment keeps the Razorpay linkage + pending cancel.
//
//	DATABASE_URL=... go test -run TestAdminWorkspaceWritesPostgres ./internal/httpapi/ -v
func TestAdminWorkspaceWritesPostgres(t *testing.T) {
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
	owner := make([]byte, 16)
	_, _ = rand.Read(owner)
	owner[6], owner[8] = owner[6]&0x0f|0x40, owner[8]&0x3f|0x80
	w, err := pg.GetOrCreateWorkspace(fmt.Sprintf("%x-%x-%x-%x-%x", owner[0:4], owner[4:6], owner[6:8], owner[8:10], owner[10:]))
	if err != nil {
		t.Fatal(err)
	}
	ws := w.ID
	t.Cleanup(func() {
		_ = pg.RemoveEntitlement(ws, products.PetShop)
		_ = pg.RemoveEntitlement(ws, products.WhatsApp)
		_ = pg.SetWorkspaceVertical(ctx, ws, bot.VerticalNone)
	})

	az := newAdminAuthz(t)
	s := &Server{store: pg, keyFunc: az.keyFunc, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	h := s.Router()
	user := az.token(t, map[string]any{"role": "user"})
	admin := az.token(t, map[string]any{"role": "admin"})

	vertical := "/api/admin/workspaces/" + ws + "/vertical"
	petShop := "/api/admin/workspaces/" + ws + "/products/pet_shop"

	if rec := adminPut(t, h, vertical, user, `{"vertical":"pet_shop"}`); rec.Code != http.StatusForbidden {
		t.Fatalf("vertical non-admin: got %d, want 403", rec.Code)
	}
	if rec := adminPut(t, h, petShop, user, `{"state":"active"}`); rec.Code != http.StatusForbidden {
		t.Fatalf("pet_shop non-admin: got %d, want 403", rec.Code)
	}
	if ents, _ := pg.Entitlements(ws); len(ents) != 0 {
		t.Fatalf("non-admin request wrote entitlements: %+v", ents)
	}
	if rec := adminPut(t, h, vertical, admin, `{"vertical":"pet_shop"}`); rec.Code != http.StatusNoContent {
		t.Fatalf("vertical admin: got %d (%s), want 204", rec.Code, rec.Body)
	}
	if rec := adminPut(t, h, petShop, admin, `{"state":"active"}`); rec.Code != http.StatusNoContent {
		t.Fatalf("pet_shop admin: got %d (%s), want 204", rec.Code, rec.Body)
	}
	if ok, err := pg.EntitledTo(ws, products.PetShop); err != nil || !ok {
		t.Fatalf("pet_shop not entitled after admin grant: ok=%v err=%v", ok, err)
	}

	t.Run("admin adjustment unlinks a cancelled autopay, keeps the order id", func(t *testing.T) {
		if err := pg.SetEntitlement(ws, products.Entitlement{
			SKU: products.WhatsApp, State: products.StateActive, Period: "monthly",
			CurrentPeriodEnd:       time.Now().Add(24 * time.Hour).UTC().Format(time.RFC3339),
			RazorpaySubscriptionID: "sub_test", RazorpayOrderID: "order_test", CancelAtPeriodEnd: true,
		}); err != nil {
			t.Fatal(err)
		}
		path := "/api/admin/workspaces/" + ws + "/products/whatsapp"
		if rec := adminPut(t, h, path, admin, `{"state":"past_due","period":"yearly"}`); rec.Code != http.StatusNoContent {
			t.Fatalf("adjust: got %d (%s), want 204", rec.Code, rec.Body)
		}
		ents, err := pg.Entitlements(ws)
		if err != nil {
			t.Fatal(err)
		}
		var got *products.Entitlement
		for i := range ents {
			if ents[i].SKU == products.WhatsApp {
				got = &ents[i]
			}
		}
		if got == nil {
			t.Fatal("whatsapp entitlement missing after adjustment")
		}
		if got.State != products.StatePastDue || got.Period != "yearly" || got.CurrentPeriodEnd != "" {
			t.Errorf("adjusted fields not applied: %+v", *got)
		}
		// A yearly grant over a cancelled autopay must not stay linked to the old
		// subscription, whose completed event would cancel it (security audit M1).
		if got.RazorpaySubscriptionID != "" || got.CancelAtPeriodEnd || got.RazorpayOrderID != "order_test" {
			t.Errorf("admin adjustment linkage: %+v, want subscription unlinked and order id kept", *got)
		}
	})

	t.Run("admin grant period must be a known term", func(t *testing.T) {
		path := "/api/admin/workspaces/" + ws + "/products/whatsapp"
		before, _ := pg.Entitlements(ws)
		for _, body := range []string{`{"state":"active","period":"trial"}`, `{"state":"active","period":"weekly"}`, `{"state":"active","period":"Monthly"}`} {
			if rec := adminPut(t, h, path, admin, body); rec.Code != http.StatusBadRequest {
				t.Errorf("%s: got %d, want 400", body, rec.Code)
			}
		}
		if after, _ := pg.Entitlements(ws); fmt.Sprint(after) != fmt.Sprint(before) {
			t.Errorf("a rejected period wrote the row: %+v", after)
		}
		for _, period := range []string{"", "monthly", "quarterly", "yearly"} {
			if rec := adminPut(t, h, path, admin, `{"state":"active","period":"`+period+`"}`); rec.Code != http.StatusNoContent {
				t.Errorf("period %q: got %d (%s), want 204", period, rec.Code, rec.Body)
			}
		}
	})

	t.Run("unknown workspace is 404 with no DB error text", func(t *testing.T) {
		missing := "00000000-0000-4000-8000-00000000dead"
		for _, c := range []struct{ path, body string }{
			{"/api/admin/workspaces/not-a-uuid/products/pet_shop", `{"state":"active"}`},
			{"/api/admin/workspaces/" + missing + "/products/pet_shop", `{"state":"active"}`},
			{"/api/admin/workspaces/not-a-uuid/products/pet_shop", `{"state":"none"}`},
			{"/api/admin/workspaces/" + missing + "/products/pet_shop", `{"state":"none"}`},
		} {
			rec := adminPut(t, h, c.path, admin, c.body)
			if rec.Code != http.StatusNotFound {
				t.Errorf("%s %s: got %d, want 404", c.path, c.body, rec.Code)
			}
			if b := rec.Body.String(); strings.Contains(b, "SQLSTATE") || strings.Contains(b, "violates") {
				t.Errorf("%s leaked a DB error: %s", c.path, b)
			}
		}
		if recs, _ := pg.BillingHistory(missing); len(recs) != 0 {
			t.Errorf("billing rows written for an unknown workspace: %+v", recs)
		}
	})

	t.Run("revoke on a real workspace", func(t *testing.T) {
		if rec := adminPut(t, h, petShop, admin, `{"state":"none"}`); rec.Code != http.StatusNoContent {
			t.Fatalf("revoke: got %d (%s), want 204", rec.Code, rec.Body)
		}
		if ok, _ := pg.EntitledTo(ws, products.PetShop); ok {
			t.Error("pet_shop still entitled after revoke")
		}
	})
}
