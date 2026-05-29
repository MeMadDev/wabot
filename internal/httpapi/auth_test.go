package httpapi

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func signToken(secret, aud string, exp time.Time) string {
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"aud": aud,
		"sub": "user-123",
		"exp": exp.Unix(),
	})
	s, _ := t.SignedString([]byte(secret))
	return s
}

func TestRequireAuth(t *testing.T) {
	const secret = "test-secret"
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))

	cases := []struct {
		name       string
		secret     string
		method     string
		authHeader string
		want       int
	}{
		{"open when no secret", "", "GET", "", http.StatusOK},
		{"missing token", secret, "GET", "", http.StatusUnauthorized},
		{"valid token", secret, "GET", "Bearer " + signToken(secret, "authenticated", time.Now().Add(time.Hour)), http.StatusOK},
		{"wrong secret", secret, "GET", "Bearer " + signToken("other", "authenticated", time.Now().Add(time.Hour)), http.StatusUnauthorized},
		{"expired", secret, "GET", "Bearer " + signToken(secret, "authenticated", time.Now().Add(-time.Hour)), http.StatusUnauthorized},
		{"wrong audience", secret, "GET", "Bearer " + signToken(secret, "anon", time.Now().Add(time.Hour)), http.StatusUnauthorized},
		{"preflight passes", secret, "OPTIONS", "", http.StatusOK},
	}

	for _, c := range cases {
		s := &Server{jwtSecret: c.secret, log: quiet}
		req := httptest.NewRequest(c.method, "/api/bots", nil)
		if c.authHeader != "" {
			req.Header.Set("Authorization", c.authHeader)
		}
		rec := httptest.NewRecorder()
		s.requireAuth(ok).ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s: got %d, want %d", c.name, rec.Code, c.want)
		}
	}
}
