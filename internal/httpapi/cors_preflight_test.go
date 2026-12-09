package httpapi

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/golang-jwt/jwt/v5"
)

var routeParam = regexp.MustCompile(`\{[^}]+\}`)

// preflightSurfaces are the browser-facing routers and the request headers the
// web app sends to each (web/lib/api.ts: req() → /api, pubJSON() → /public).
var preflightSurfaces = map[string]string{
	"/api":    "authorization, content-type",
	"/public": "content-type, x-customer-token",
}

// TestPreflightEveryRoute walks the real router and preflights every /api and
// /public route. A chi subrouter (r.Route / r.Mount) swallows OPTIONS for its
// whole prefix, so a route registered inside one answers 405 unless the
// preflight is handled above the routing — browsers then block the real call.
func TestPreflightEveryRoute(t *testing.T) {
	const origin = "https://app.smartseller.in"
	s := &Server{
		allowOrigins: parseOrigins(origin),
		// A configured verifier makes every unauthenticated non-preflight a 401,
		// so a 204 proves the preflight is answered without credentials.
		keyFunc: func(*jwt.Token) (any, error) { return nil, errors.New("preflight must not be verified") },
	}
	h := s.Router()

	type route struct{ method, path string }
	var routes []route
	err := chi.Walk(h.(chi.Routes), func(method, pattern string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if method == http.MethodOptions {
			return nil
		}
		path := strings.TrimSuffix(routeParam.ReplaceAllString(pattern, "x1"), "*")
		routes = append(routes, route{method, path})
		return nil
	})
	if err != nil {
		t.Fatalf("walk: %v", err)
	}

	checked := map[string]int{}
	for _, rt := range routes {
		surface, _, _ := strings.Cut(strings.TrimPrefix(rt.path, "/"), "/")
		surface = "/" + surface
		reqHeaders, ok := preflightSurfaces[surface]
		if !ok {
			continue
		}
		checked[surface]++
		req := httptest.NewRequest(http.MethodOptions, rt.path, nil)
		req.Header.Set("Origin", origin)
		req.Header.Set("Access-Control-Request-Method", rt.method)
		req.Header.Set("Access-Control-Request-Headers", reqHeaders)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code < 200 || rec.Code > 299 {
			t.Errorf("OPTIONS %s (for %s) = %d, want 2xx", rt.path, rt.method, rec.Code)
			continue
		}
		hdr := rec.Header()
		if got := hdr.Get("Access-Control-Allow-Origin"); got != origin && got != "*" {
			t.Errorf("OPTIONS %s: Allow-Origin = %q", rt.path, got)
		}
		if !headerListHas(hdr.Get("Access-Control-Allow-Methods"), rt.method) {
			t.Errorf("OPTIONS %s: Allow-Methods %q lacks %s", rt.path, hdr.Get("Access-Control-Allow-Methods"), rt.method)
		}
		for _, want := range strings.Split(reqHeaders, ",") {
			if !headerListHas(hdr.Get("Access-Control-Allow-Headers"), want) {
				t.Errorf("OPTIONS %s: Allow-Headers %q lacks %s", rt.path, hdr.Get("Access-Control-Allow-Headers"), strings.TrimSpace(want))
			}
		}
	}

	for surface := range preflightSurfaces {
		if checked[surface] == 0 {
			t.Errorf("no routes walked under %s — the walk is not covering it", surface)
		}
	}
	for _, must := range []route{
		{http.MethodGet, "/api/pet/status"},
		{http.MethodPost, "/api/pet/bills"},
		{http.MethodGet, "/api/admin/workspaces"},
		{http.MethodPost, "/public/chat/x1"},
	} {
		if !slices.Contains(routes, must) {
			t.Errorf("walk missed %s %s", must.method, must.path)
		}
	}
}

func headerListHas(list, want string) bool {
	want = strings.TrimSpace(want)
	for _, v := range strings.Split(list, ",") {
		if strings.EqualFold(strings.TrimSpace(v), want) {
			return true
		}
	}
	return false
}
