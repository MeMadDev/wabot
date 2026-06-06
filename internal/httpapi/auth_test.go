package httpapi

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestRequireAuth(t *testing.T) {
	priv, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	other, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)

	keyFunc := func(*jwt.Token) (any, error) { return &priv.PublicKey, nil }

	sign := func(key *ecdsa.PrivateKey, aud string, exp time.Time) string {
		tok := jwt.NewWithClaims(jwt.SigningMethodES256, jwt.MapClaims{
			"aud": aud, "sub": "u1", "exp": exp.Unix(),
		})
		s, _ := tok.SignedString(key)
		return s
	}

	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	future, past := time.Now().Add(time.Hour), time.Now().Add(-time.Hour)

	cases := []struct {
		name   string
		kf     jwt.Keyfunc
		method string
		auth   string
		want   int
	}{
		{"open when no keyfunc", nil, "GET", "", http.StatusOK},
		{"missing token", keyFunc, "GET", "", http.StatusUnauthorized},
		{"valid ES256", keyFunc, "GET", "Bearer " + sign(priv, "authenticated", future), http.StatusOK},
		{"expired", keyFunc, "GET", "Bearer " + sign(priv, "authenticated", past), http.StatusUnauthorized},
		{"wrong audience", keyFunc, "GET", "Bearer " + sign(priv, "anon", future), http.StatusUnauthorized},
		{"signed by wrong key", keyFunc, "GET", "Bearer " + sign(other, "authenticated", future), http.StatusUnauthorized},
		{"preflight passes", keyFunc, "OPTIONS", "", http.StatusOK},
	}

	for _, c := range cases {
		s := &Server{keyFunc: c.kf, log: quiet}
		req := httptest.NewRequest(c.method, "/api/bots", nil)
		if c.auth != "" {
			req.Header.Set("Authorization", c.auth)
		}
		rec := httptest.NewRecorder()
		s.requireAuth(ok).ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s: got %d, want %d", c.name, rec.Code, c.want)
		}
	}
}

// TestAppMetadataAdminExtraction verifies that requireAuth correctly reads
// app_metadata.role == "admin" from the Supabase JWT and exposes it via
// isAdminFromCtx. This is how admin users are identified — no env var needed.
// To grant admin in production: Supabase dashboard → Auth → Users → select
// user → Edit app_metadata → add {"role": "admin"}.
func TestAppMetadataAdminExtraction(t *testing.T) {
	priv, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	keyFunc := func(*jwt.Token) (any, error) { return &priv.PublicKey, nil }
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	future := time.Now().Add(time.Hour)

	signWithMeta := func(email string, appMeta map[string]any) string {
		claims := jwt.MapClaims{
			"aud":          "authenticated",
			"sub":          "u1",
			"exp":          future.Unix(),
			"email":        email,
			"app_metadata": appMeta,
		}
		tok := jwt.NewWithClaims(jwt.SigningMethodES256, claims)
		s, _ := tok.SignedString(priv)
		return s
	}

	cases := []struct {
		name      string
		appMeta   map[string]any
		wantAdmin bool
		wantEmail string
	}{
		{
			name:      "no role in app_metadata → not admin",
			appMeta:   map[string]any{"provider": "email"},
			wantAdmin: false,
			wantEmail: "user@example.com",
		},
		{
			name:      "role=admin in app_metadata → is admin",
			appMeta:   map[string]any{"provider": "email", "role": "admin"},
			wantAdmin: true,
			wantEmail: "admin@example.com",
		},
		{
			name:      "is_admin=true in app_metadata → is admin",
			appMeta:   map[string]any{"is_admin": true},
			wantAdmin: true,
			wantEmail: "admin2@example.com",
		},
		{
			name:      "role=user → not admin",
			appMeta:   map[string]any{"role": "user"},
			wantAdmin: false,
			wantEmail: "user2@example.com",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var gotAdmin bool
			var gotEmail string

			// handler reads the values extracted by requireAuth into context
			inner := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				gotAdmin = isAdminFromCtx(r.Context())
				gotEmail = emailFromCtx(r.Context())
			})

			s := &Server{keyFunc: keyFunc, log: quiet}
			req := httptest.NewRequest("GET", "/api/admin/me", nil)
			req.Header.Set("Authorization", "Bearer "+signWithMeta(c.wantEmail, c.appMeta))
			rec := httptest.NewRecorder()
			s.requireAuth(inner).ServeHTTP(rec, req)

			if gotAdmin != c.wantAdmin {
				t.Errorf("is_admin: got %v, want %v", gotAdmin, c.wantAdmin)
			}
			if gotEmail != c.wantEmail {
				t.Errorf("email: got %q, want %q", gotEmail, c.wantEmail)
			}
		})
	}
}
