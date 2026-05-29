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

	// keyFunc mimics the JWKS lookup: returns our trusted public key.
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
