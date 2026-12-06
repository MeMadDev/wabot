package httpapi

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestParseOrigins(t *testing.T) {
	cases := map[string][]string{
		"":                            nil,
		" , ,":                        nil,
		"https://app.smartseller.in":  {"https://app.smartseller.in"},
		"https://app.smartseller.in/": {"https://app.smartseller.in"},
		" https://app.smartseller.in/ , https://pets.smartseller.in ,": {
			"https://app.smartseller.in", "https://pets.smartseller.in",
		},
	}
	for in, want := range cases {
		if got := parseOrigins(in); !slices.Equal(got, want) {
			t.Errorf("parseOrigins(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCORSHeaders(t *testing.T) {
	const app, pets = "https://app.smartseller.in", "https://pets.smartseller.in"
	cases := []struct {
		name, env, reqOrigin, wantOrigin string
		wantVary                         bool
	}{
		{"empty is wildcard", "", app, "*", false},
		{"empty no origin", "", "", "*", false},
		{"single matching", app, app, app, false},
		{"single other origin still single", app, pets, app, false},
		{"single no origin", app, "", app, false},
		{"single trailing slash", app + "/", app, app, false},
		{"multi match first", app + "," + pets, app, app, true},
		{"multi match second", app + ", " + pets + "/", pets, pets, true},
		{"multi non-match falls back to first", app + "," + pets, "https://evil.example", app, true},
		{"multi no origin falls back to first", app + "," + pets, "", app, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := &Server{allowOrigins: parseOrigins(tc.env)}
			h := s.cors(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
			req := httptest.NewRequest(http.MethodOptions, "/api/bots", nil)
			if tc.reqOrigin != "" {
				req.Header.Set("Origin", tc.reqOrigin)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			hdr := rec.Header()
			if got := hdr.Get("Access-Control-Allow-Origin"); got != tc.wantOrigin {
				t.Errorf("Allow-Origin = %q, want %q", got, tc.wantOrigin)
			}
			if got := slices.Contains(hdr.Values("Vary"), "Origin"); got != tc.wantVary {
				t.Errorf("Vary: Origin present = %v, want %v", got, tc.wantVary)
			}
			if hdr.Get("Access-Control-Allow-Methods") != "GET, POST, PUT, DELETE, OPTIONS" ||
				hdr.Get("Access-Control-Allow-Headers") != "Content-Type, Authorization" ||
				hdr.Get("Access-Control-Max-Age") != "86400" {
				t.Errorf("unchanged CORS headers drifted: %v", hdr)
			}
		})
	}
}
