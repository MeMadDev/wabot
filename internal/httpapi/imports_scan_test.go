package httpapi

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/memaddev/wabot/internal/importer"
	"github.com/memaddev/wabot/internal/llm"
	"github.com/memaddev/wabot/internal/storage"
)

// scanJobStore is the minimal importer.Store for endpoint tests (jobs only).
type scanJobStore struct{ jobs map[string]importer.Job }

func newScanJobStore() *scanJobStore { return &scanJobStore{jobs: map[string]importer.Job{}} }

func (s *scanJobStore) CreateImportJob(ws string, j importer.Job) (importer.Job, error) {
	j.ID = "job-1"
	j.WorkspaceID = ws
	s.jobs[j.ID] = j
	return j, nil
}
func (s *scanJobStore) GetImportJob(ws, id string) (importer.Job, error) {
	j, ok := s.jobs[id]
	if !ok || j.WorkspaceID != ws {
		return importer.Job{}, importer.ErrJobNotFound
	}
	return j, nil
}
func (s *scanJobStore) UpdateImportJob(j importer.Job) error { s.jobs[j.ID] = j; return nil }
func (s *scanJobStore) ActiveImportJob(string) (importer.Job, bool, error) {
	return importer.Job{}, false, nil
}
func (s *scanJobStore) UpsertImportedProduct(string, string, importer.Platform, importer.ImportedProduct) error {
	return nil
}
func (s *scanJobStore) CatalogueNames(string) ([]string, error) { return nil, nil }

// endpointVision satisfies llm.Provider + llm.VisionProvider with a fixed reply.
type endpointVision struct{}

func (endpointVision) Generate(context.Context, string, []llm.Message, string) (string, int, error) {
	return "", 0, nil
}
func (endpointVision) GenerateJSON(context.Context, string, []llm.Message, string) (string, int, error) {
	return "", 0, nil
}
func (endpointVision) GenerateJSONFromMedia(context.Context, string, []llm.Blob, string) (string, int, error) {
	return `{"items":[{"name":"Idli","price":"₹40","section":"","description":"","kind":"product"}]}`, 5, nil
}

// scanServer builds a Server whose importsvc uses the given provider (nil = no
// vision → the endpoint must 501).
func scanServer(provider llm.Provider) *Server {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return &Server{
		importsvc: importer.New(newScanJobStore(), storage.Disabled{}, provider, log),
		log:       log,
	}
}

// multipartScan builds a multipart body with each blob under the "files" field.
func multipartScan(t *testing.T, wsID string, files ...[]byte) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for _, f := range files {
		fw, err := mw.CreateFormFile("files", "upload.bin")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fw.Write(f); err != nil {
			t.Fatal(err)
		}
	}
	mw.Close()
	r := httptest.NewRequest(http.MethodPost, "/api/import/scan", &buf)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	if wsID != "" {
		r = r.WithContext(context.WithValue(r.Context(), ctxKeyWorkspace, wsID))
	}
	return r
}

// tinyPNG is a real 1x1 PNG (sniffs image/png and decodes).
var tinyPNG = []byte{
	0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d,
	0x49, 0x48, 0x44, 0x52, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4, 0x89, 0x00, 0x00, 0x00,
	0x0d, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9c, 0x62, 0x00, 0x01, 0x00, 0x00,
	0x05, 0x00, 0x01, 0x0d, 0x0a, 0x2d, 0xb4, 0x00, 0x00, 0x00, 0x00, 0x49,
	0x45, 0x4e, 0x44, 0xae, 0x42, 0x60, 0x82,
}

func TestScanEndpointRequiresPostgres(t *testing.T) {
	s := &Server{log: slog.New(slog.NewTextHandler(io.Discard, nil))} // importsvc nil
	w := httptest.NewRecorder()
	s.createImportScan(w, multipartScan(t, "ws1", tinyPNG))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("without postgres = %d, want 503", w.Code)
	}
}

// TestScanEndpoint501WithoutVision: a deployment whose provider can't read
// media must refuse the upload up front — before rate limiting or parsing.
func TestScanEndpoint501WithoutVision(t *testing.T) {
	s := scanServer(nil)
	w := httptest.NewRecorder()
	s.createImportScan(w, multipartScan(t, "ws1", tinyPNG))
	if w.Code != http.StatusNotImplemented {
		t.Fatalf("non-vision provider = %d, want 501", w.Code)
	}
}

func TestScanEndpointGuardrails(t *testing.T) {
	pdf := append([]byte("%PDF-1.7 "), bytes.Repeat([]byte("x"), 64)...)

	t.Run("no workspace", func(t *testing.T) {
		w := httptest.NewRecorder()
		scanServer(endpointVision{}).createImportScan(w, multipartScan(t, "", tinyPNG))
		if w.Code != http.StatusBadRequest {
			t.Fatalf("= %d, want 400", w.Code)
		}
	})

	t.Run("no files", func(t *testing.T) {
		w := httptest.NewRecorder()
		scanServer(endpointVision{}).createImportScan(w, multipartScan(t, "ws1"))
		if w.Code != http.StatusBadRequest {
			t.Fatalf("= %d, want 400", w.Code)
		}
	})

	t.Run("too many files", func(t *testing.T) {
		files := make([][]byte, importer.ScanMaxFiles+1)
		for i := range files {
			files[i] = pdf
		}
		w := httptest.NewRecorder()
		scanServer(endpointVision{}).createImportScan(w, multipartScan(t, "ws1", files...))
		if w.Code != http.StatusBadRequest {
			t.Fatalf("%d files = %d, want 400", len(files), w.Code)
		}
	})

	t.Run("mime by content sniff, not extension", func(t *testing.T) {
		// Plain text — whatever the client claims, the sniffed type is rejected.
		w := httptest.NewRecorder()
		scanServer(endpointVision{}).createImportScan(w, multipartScan(t, "ws1", []byte("name,price\nidli,40")))
		if w.Code != http.StatusBadRequest {
			t.Fatalf("text file = %d, want 400", w.Code)
		}
	})

	t.Run("oversized image", func(t *testing.T) {
		big := append([]byte{0xFF, 0xD8, 0xFF, 0xE0}, bytes.Repeat([]byte("j"), importer.ScanMaxImageBytes+1)...)
		w := httptest.NewRecorder()
		scanServer(endpointVision{}).createImportScan(w, multipartScan(t, "ws1", big))
		if w.Code != http.StatusBadRequest {
			t.Fatalf("oversized image = %d, want 400", w.Code)
		}
	})

	t.Run("oversized total body", func(t *testing.T) {
		eight := append([]byte("%PDF-1.7 "), bytes.Repeat([]byte("x"), 8<<20)...)
		w := httptest.NewRecorder()
		scanServer(endpointVision{}).createImportScan(w, multipartScan(t, "ws1", eight, eight))
		if w.Code != http.StatusBadRequest {
			t.Fatalf("16MB upload = %d, want 400", w.Code)
		}
	})
}

// TestScanEndpointAcceptsAndRateLimits: a valid upload returns 202 with a scan
// job, and the per-workspace limiter closes the LLM cost hole.
func TestScanEndpointAcceptsAndRateLimits(t *testing.T) {
	s := scanServer(endpointVision{})
	w := httptest.NewRecorder()
	s.createImportScan(w, multipartScan(t, "ws-rl", tinyPNG))
	if w.Code != http.StatusAccepted {
		t.Fatalf("valid scan = %d, want 202 (%s)", w.Code, w.Body.String())
	}
	if !bytes.Contains(w.Body.Bytes(), []byte(`"source":"scan"`)) {
		t.Errorf("job source must be scan: %s", w.Body.String())
	}

	// Exhaust the window: requests count against the limiter even when invalid.
	for i := 0; i < 20; i++ {
		rec := httptest.NewRecorder()
		s.createImportScan(rec, multipartScan(t, "ws-rl", tinyPNG))
		if rec.Code == http.StatusTooManyRequests {
			return // limiter engaged
		}
	}
	t.Fatal("rate limiter never engaged after 20 scans in one window")
}
