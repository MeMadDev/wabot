package httpapi

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Without Postgres (no importer.Store behind bot.Store) the import endpoints
// must degrade to 503, never panic — the same graceful file-mode contract the
// other Postgres-only features follow.
func TestImportEndpointsRequirePostgres(t *testing.T) {
	s := &Server{log: slog.New(slog.NewTextHandler(io.Discard, nil))} // importsvc nil

	r := httptest.NewRequest(http.MethodPost, "/api/import", strings.NewReader(`{"url":"https://x.example"}`))
	w := httptest.NewRecorder()
	s.createImport(w, r)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("createImport without postgres = %d, want 503", w.Code)
	}

	w = httptest.NewRecorder()
	s.getImport(w, httptest.NewRequest(http.MethodGet, "/api/import/abc", nil))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("getImport without postgres = %d, want 503", w.Code)
	}

	w = httptest.NewRecorder()
	s.confirmImport(w, httptest.NewRequest(http.MethodPost, "/api/import/abc/confirm", strings.NewReader(`{}`)))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("confirmImport without postgres = %d, want 503", w.Code)
	}
}
