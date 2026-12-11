package importer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/storage"
)

// memStore is the in-memory importer.Store for offline job-flow tests. The
// byKey map mirrors what the SQL partial-unique upsert guarantees, so the tests
// prove the SERVICE feeds stable keys (the DB clause is pinned in import_store.go).
type memStore struct {
	mu      sync.Mutex
	seq     int
	jobs    map[string]Job
	upserts int
	byKey   map[string]ImportedProduct
	unkeyed []ImportedProduct
	names   []string        // existing catalogue names (CatalogueNames — the scan dupe flag)
	other   map[string]bool // source ids already imported into the other mode (ErrInOtherMode)
	broken  map[string]bool // source ids whose upsert fails
}

func newMemStore() *memStore {
	return &memStore{jobs: map[string]Job{}, byKey: map[string]ImportedProduct{}}
}

func (m *memStore) CatalogueNames(string) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.names, nil
}

func (m *memStore) CreateImportJob(ws string, j Job) (Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.seq++
	j.ID = fmt.Sprintf("job-%d", m.seq)
	j.WorkspaceID = ws
	m.jobs[j.ID] = j
	return j, nil
}

func (m *memStore) GetImportJob(ws, id string) (Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobs[id]
	if !ok || j.WorkspaceID != ws {
		return Job{}, ErrJobNotFound
	}
	return j, nil
}

func (m *memStore) UpdateImportJob(j Job) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.jobs[j.ID]; !ok {
		return ErrJobNotFound
	}
	m.jobs[j.ID] = j
	return nil
}

func (m *memStore) ActiveImportJob(ws string) (Job, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, j := range m.jobs {
		if j.WorkspaceID != ws {
			continue
		}
		switch j.Status {
		case StatusPending, StatusFetching, StatusImporting:
			return j, true, nil
		}
	}
	return Job{}, false, nil
}

func (m *memStore) UpsertImportedProduct(ws, _ string, source Platform, p ImportedProduct) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.upserts++
	if m.other[p.SourceID] {
		return ErrInOtherMode
	}
	if m.broken[p.SourceID] {
		return errors.New("boom")
	}
	if p.SourceID == "" {
		m.unkeyed = append(m.unkeyed, p)
		return nil
	}
	m.byKey[ws+"|"+string(source)+"|"+p.SourceID] = p
	return nil
}

func (m *memStore) catalogueSize() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.byKey) + len(m.unkeyed)
}

func (m *memStore) product(ws string, source Platform, sourceID string) (ImportedProduct, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.byKey[ws+"|"+string(source)+"|"+sourceID]
	return p, ok
}

// storeServer simulates a small Shopify store: 2 products on page 1, empty page
// 2, and a product page carrying the given currency in JSON-LD.
func storeServer(t *testing.T, currency string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/products.json"):
			page, _ := strconv.Atoi(r.URL.Query().Get("page"))
			if page > 1 {
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, `{"products":[]}`)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"products":[
			  {"id":11,"title":"Kurti","handle":"kurti","body_html":"<p>Nice</p>","product_type":"Kurtis",
			   "variants":[{"option1":"Default Title","price":"1,299.00","available":true}],
			   "options":[{"name":"Title","position":1,"values":["Default Title"]}]},
			  {"id":22,"title":"Diya","handle":"diya","body_html":"","product_type":"Decor",
			   "variants":[{"option1":"Default Title","price":"249.00","available":true}],
			   "options":[{"name":"Title","position":1,"values":["Default Title"]}]}
			]}`)
		case strings.HasPrefix(r.URL.Path, "/products/"):
			fmt.Fprintf(w, `<html><script type="application/ld+json">{"offers":{"priceCurrency":%q}}</script></html>`, currency)
		default:
			fmt.Fprint(w, "<html>home</html>")
		}
	}))
}

func discardLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func testService(t *testing.T, store Store, srv *httptest.Server) *Service {
	t.Helper()
	svc := New(store, storage.Disabled{}, nil, discardLogger())
	svc.politeness = 0
	if srv != nil {
		u, _ := url.Parse(srv.URL)
		svc.allowHosts = map[string]bool{u.Host: true}
	}
	return svc
}

func waitStatus(t *testing.T, store Store, ws, id, want string) Job {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		j, err := store.GetImportJob(ws, id)
		if err != nil {
			t.Fatalf("get job: %v", err)
		}
		if j.Status == want {
			return j
		}
		if j.Status == StatusFailed && want != StatusFailed {
			t.Fatalf("job failed: %s", j.Error)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("job never reached %q", want)
	return Job{}
}

// The full URL happy path: detect → fetch → preview (INR, no currency gate) →
// confirm with a deselection + category override → import → done, with the
// upsert keyed by (workspace, platform, source id).
func TestURLImportFlow(t *testing.T) {
	srv := storeServer(t, "INR")
	defer srv.Close()
	store := newMemStore()
	svc := testService(t, store, srv)

	job, err := svc.StartURL(context.Background(), "ws1", srv.URL)
	if err != nil {
		t.Fatalf("StartURL: %v", err)
	}
	j := waitStatus(t, store, "ws1", job.ID, StatusPreviewReady)
	if j.Total != 2 || len(j.Preview) != 2 {
		t.Fatalf("preview: total=%d len=%d", j.Total, len(j.Preview))
	}
	if j.HasWarning(WarnCurrency) {
		t.Fatalf("INR store must not carry a currency warning: %+v", j.Warnings)
	}
	if j.Preview[0].PricePaise != 129900 {
		t.Fatalf("preview price = %d", j.Preview[0].PricePaise)
	}

	// Confirm only the kurti, with a category edit.
	_, err = svc.Confirm("ws1", job.ID, ConfirmRequest{
		SelectedIDs:       []string{"11"},
		CategoryOverrides: map[string]string{"11": "Ethnic Wear"},
	})
	if err != nil {
		t.Fatalf("Confirm: %v", err)
	}
	done := waitStatus(t, store, "ws1", job.ID, StatusDone)
	if done.Imported != 1 || done.Failed != 0 {
		t.Fatalf("done counters: %+v", done)
	}
	if store.catalogueSize() != 1 {
		t.Fatalf("catalogue = %d, want only the selected row", store.catalogueSize())
	}
	p, ok := store.product("ws1", PlatformShopify, "11")
	if !ok || p.Category != "Ethnic Wear" {
		t.Fatalf("upserted product: %+v (ok=%v)", p, ok)
	}
	// Get() after completion returns no preview payload.
	got, err := svc.Get("ws1", job.ID)
	if err != nil || got.Preview != nil {
		t.Fatalf("post-done Get: %+v, %v", got, err)
	}
}

// A row already imported into the other mode is reported as skipped, not as a
// failure; a real save error still counts as failed.
func TestOtherModeRowIsSkippedNotFailed(t *testing.T) {
	srv := storeServer(t, "INR")
	defer srv.Close()
	store := newMemStore()
	store.other = map[string]bool{"11": true}
	svc := testService(t, store, srv)
	job, err := svc.StartURL(context.Background(), "ws1", srv.URL)
	if err != nil {
		t.Fatalf("StartURL: %v", err)
	}
	waitStatus(t, store, "ws1", job.ID, StatusPreviewReady)
	store.mu.Lock()
	store.broken = map[string]bool{"22": true}
	store.mu.Unlock()
	if _, err := svc.Confirm("ws1", job.ID, ConfirmRequest{}); err != nil {
		t.Fatalf("Confirm: %v", err)
	}
	waitStatus(t, store, "ws1", job.ID, StatusDone)
	done, err := svc.Get("ws1", job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if done.Imported != 0 || done.Skipped != 1 || done.Failed != 1 {
		t.Fatalf("counters = imported %d skipped %d failed %d, want 0/1/1", done.Imported, done.Skipped, done.Failed)
	}
	if !done.HasWarning(WarnInOtherMode) || !done.HasWarning(WarnRowFailed) {
		t.Fatalf("warnings = %+v", done.Warnings)
	}
}

// Re-importing the same store must UPDATE, not duplicate (research §7 risk 5).
func TestReImportIsIdempotent(t *testing.T) {
	srv := storeServer(t, "INR")
	defer srv.Close()
	store := newMemStore()
	svc := testService(t, store, srv)

	runOnce := func() {
		job, err := svc.StartURL(context.Background(), "ws1", srv.URL)
		if err != nil {
			t.Fatalf("StartURL: %v", err)
		}
		waitStatus(t, store, "ws1", job.ID, StatusPreviewReady)
		if _, err := svc.Confirm("ws1", job.ID, ConfirmRequest{}); err != nil {
			t.Fatalf("Confirm: %v", err)
		}
		waitStatus(t, store, "ws1", job.ID, StatusDone)
	}
	runOnce()
	runOnce()
	if store.catalogueSize() != 2 {
		t.Fatalf("catalogue after re-import = %d, want 2 (updated, not duplicated)", store.catalogueSize())
	}
	if store.upserts != 4 {
		t.Fatalf("upsert calls = %d, want 4 (2 rows × 2 runs)", store.upserts)
	}
}

// Non-INR (and undetected) currency blocks confirm until the explicit decision.
func TestCurrencyBlocksConfirm(t *testing.T) {
	for _, currency := range []string{"USD", ""} {
		srv := storeServer(t, currency)
		store := newMemStore()
		svc := testService(t, store, srv)

		job, err := svc.StartURL(context.Background(), "ws1", srv.URL)
		if err != nil {
			t.Fatalf("StartURL: %v", err)
		}
		j := waitStatus(t, store, "ws1", job.ID, StatusPreviewReady)
		if !j.HasWarning(WarnCurrency) {
			t.Fatalf("currency %q: expected a currency warning, got %+v", currency, j.Warnings)
		}
		if _, err := svc.Confirm("ws1", job.ID, ConfirmRequest{}); err != ErrCurrencyDecision {
			t.Fatalf("confirm without decision: %v, want ErrCurrencyDecision", err)
		}
		if _, err := svc.Confirm("ws1", job.ID, ConfirmRequest{CurrencyDecision: CurrencyKeep}); err != nil {
			t.Fatalf("confirm with keep: %v", err)
		}
		waitStatus(t, store, "ws1", job.ID, StatusDone)
		srv.Close()
	}
}

// One job per workspace: a live job blocks a second start; other workspaces
// are unaffected.
func TestOneJobPerWorkspace(t *testing.T) {
	srv := storeServer(t, "INR")
	defer srv.Close()
	store := newMemStore()
	// Pre-seed a live job for ws1 (as if another process/goroutine owns it).
	_, _ = store.CreateImportJob("ws1", Job{Status: StatusFetching, Source: PlatformShopify})
	svc := testService(t, store, srv)

	if _, err := svc.StartURL(context.Background(), "ws1", srv.URL); err != ErrJobRunning {
		t.Fatalf("second job for ws1: %v, want ErrJobRunning", err)
	}
	ws2Job, err := svc.StartURL(context.Background(), "ws2", srv.URL)
	if err != nil {
		t.Fatalf("ws2 must be independent: %v", err)
	}
	waitStatus(t, store, "ws2", ws2Job.ID, StatusPreviewReady) // let the goroutine finish before teardown
}

// Confirm on the wrong state / bad selections fail cleanly.
func TestConfirmValidation(t *testing.T) {
	store := newMemStore()
	svc := testService(t, store, nil)

	job, _ := store.CreateImportJob("ws1", Job{Status: StatusDone})
	if _, err := svc.Confirm("ws1", job.ID, ConfirmRequest{}); err != ErrNotPreviewReady {
		t.Fatalf("confirm done job: %v", err)
	}

	job2, _ := store.CreateImportJob("ws1", Job{Status: StatusPreviewReady})
	job2.Preview = []ImportedProduct{{Name: "X", SourceID: "1"}}
	_ = store.UpdateImportJob(job2)
	if _, err := svc.Confirm("ws1", job2.ID, ConfirmRequest{SelectedIDs: []string{}}); err != ErrNothingSelected {
		t.Fatalf("empty selection: %v", err)
	}
	// Cross-workspace read fails closed.
	if _, err := svc.Get("ws-other", job2.ID); err != ErrJobNotFound {
		t.Fatalf("cross-workspace get: %v", err)
	}
}

// The CSV path lands straight in preview_ready and imports with source "csv"
// keyed by handle.
func TestCSVImportFlow(t *testing.T) {
	store := newMemStore()
	svc := testService(t, store, nil)

	job, err := svc.StartCSV("ws1", []byte(legacyCSV))
	if err != nil {
		t.Fatalf("StartCSV: %v", err)
	}
	if job.Status != StatusPreviewReady || job.Total != 2 {
		t.Fatalf("csv job: %+v", job)
	}
	if _, err := svc.Confirm("ws1", job.ID, ConfirmRequest{BulkCategory: "Boutique"}); err != nil {
		t.Fatalf("Confirm: %v", err)
	}
	waitStatus(t, store, "ws1", job.ID, StatusDone)
	p, ok := store.product("ws1", PlatformCSV, "block-print-kurti")
	if !ok {
		t.Fatal("kurti not upserted by handle")
	}
	if p.Category != "Boutique" {
		t.Fatalf("bulk category not applied: %q", p.Category)
	}
}

// StartURL length/URL guards.
func TestStartURLRejectsBadInput(t *testing.T) {
	svc := testService(t, newMemStore(), nil)
	if _, err := svc.StartURL(context.Background(), "ws1", "http://127.0.0.1/shop"); err == nil {
		t.Fatal("loopback URL accepted")
	}
	if _, err := svc.StartURL(context.Background(), "ws1", "https://x.com/"+strings.Repeat("a", maxURLLen)); err != ErrInvalidURL {
		t.Fatalf("overlong URL: %v", err)
	}
}

// The importing phase must clear the stored preview (progress rows stay light)
// — pinned because the store round-trips the whole struct.
func TestImportClearsPreview(t *testing.T) {
	store := newMemStore()
	svc := testService(t, store, nil)
	job, _ := store.CreateImportJob("ws1", Job{Status: StatusPreviewReady, Source: PlatformCSV})
	job.Preview = []ImportedProduct{{Name: "A", SourceID: "a"}, {Name: "B", SourceID: "b"}}
	_ = store.UpdateImportJob(job)

	if _, err := svc.Confirm("ws1", job.ID, ConfirmRequest{}); err != nil {
		t.Fatalf("Confirm: %v", err)
	}
	done := waitStatus(t, store, "ws1", job.ID, StatusDone)
	if done.Preview != nil {
		t.Fatalf("preview retained after done: %d rows", len(done.Preview))
	}
	if done.Imported != 2 {
		t.Fatalf("imported = %d", done.Imported)
	}
}

// Job JSON is the API contract — pin the field names the frontend builds against.
func TestJobJSONShape(t *testing.T) {
	j := Job{ID: "x", Source: PlatformShopify, Status: StatusPreviewReady, Total: 1,
		Warnings: []Warning{{Code: WarnCurrency, Message: "m", Value: "USD"}},
		Preview:  []ImportedProduct{{Name: "P", PricePaise: 12300, SourceID: "1"}},
	}
	b, err := json.Marshal(j)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, key := range []string{`"id"`, `"source"`, `"status"`, `"total"`, `"imported"`, `"failed"`,
		`"warnings"`, `"preview"`, `"price_paise"`, `"source_id"`, `"code"`, `"value"`} {
		if !strings.Contains(s, key) {
			t.Errorf("job JSON missing %s: %s", key, s)
		}
	}
	if strings.Contains(s, "workspace") || strings.Contains(s, "checkpoint") {
		t.Errorf("internal fields leaked into the API shape: %s", s)
	}
}
