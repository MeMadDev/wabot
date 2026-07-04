package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The website write handlers wrap the request body in a MaxBytesReader so an authed
// user can't exhaust memory with a huge POST before the 256KB config cap runs. These
// tests exercise the shared decodeWebsiteBody helper directly.

func TestDecodeWebsiteBody_RejectsOversized(t *testing.T) {
	// A body well past the limit must be rejected with 413 (not decoded into memory).
	big := strings.Repeat("a", 4096)
	r := httptest.NewRequest(http.MethodPost, "/api/website", strings.NewReader(`{"x":"`+big+`"}`))
	w := httptest.NewRecorder()
	var dst map[string]any
	if ok := decodeWebsiteBody(w, r, 512, &dst); ok {
		t.Fatal("expected oversized body to be rejected")
	}
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("want 413 on overflow, got %d", w.Code)
	}
}

func TestDecodeWebsiteBody_RejectsMalformed(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/api/website", strings.NewReader(`{not json`))
	w := httptest.NewRecorder()
	var dst map[string]any
	if ok := decodeWebsiteBody(w, r, 1<<20, &dst); ok {
		t.Fatal("expected malformed body to be rejected")
	}
	if w.Code != http.StatusBadRequest {
		t.Errorf("want 400 on malformed body, got %d", w.Code)
	}
}

func TestDecodeWebsiteBody_AcceptsWithinLimit(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/api/website", strings.NewReader(`{"slug":"myshop"}`))
	w := httptest.NewRecorder()
	var dst map[string]any
	if ok := decodeWebsiteBody(w, r, 512, &dst); !ok {
		t.Fatalf("small valid body should decode, got status %d", w.Code)
	}
	if dst["slug"] != "myshop" {
		t.Errorf("decoded wrong value: %v", dst["slug"])
	}
}

// TestDraftBodyCapAboveConfigCap guards the invariant that the transport cap sits
// ABOVE the 256KB config cap, so a legitimate max-size config isn't rejected at the
// reader before Validate can return the friendly size-cap error.
func TestDraftBodyCapAboveConfigCap(t *testing.T) {
	if maxDraftBodyBytes <= 256*1024 {
		t.Errorf("maxDraftBodyBytes (%d) must exceed the 256KB config cap", maxDraftBodyBytes)
	}
}
