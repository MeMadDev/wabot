package importer

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"strings"
	"sync"
	"testing"

	"github.com/memaddev/wabot/internal/llm"
	"github.com/memaddev/wabot/internal/storage"
)

// fakeVision is a scripted llm.Provider + llm.VisionProvider: each call to
// GenerateJSONFromMedia pops the next response. It records the media it was
// handed so tests can assert the downscale/passthrough behaviour.
type fakeVision struct {
	mu        sync.Mutex
	responses []string
	calls     int
	gotMedia  [][]llm.Blob
}

func (f *fakeVision) Generate(context.Context, string, []llm.Message, string) (string, int, error) {
	return "", 0, nil
}
func (f *fakeVision) GenerateJSON(context.Context, string, []llm.Message, string) (string, int, error) {
	return "", 0, nil
}
func (f *fakeVision) GenerateJSONFromMedia(_ context.Context, _ string, media []llm.Blob, _ string) (string, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gotMedia = append(f.gotMedia, media)
	i := f.calls
	f.calls++
	if i >= len(f.responses) {
		i = len(f.responses) - 1
	}
	return f.responses[i], 10, nil
}

func (f *fakeVision) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// textOnlyProvider satisfies llm.Provider but NOT llm.VisionProvider.
type textOnlyProvider struct{}

func (textOnlyProvider) Generate(context.Context, string, []llm.Message, string) (string, int, error) {
	return "", 0, nil
}
func (textOnlyProvider) GenerateJSON(context.Context, string, []llm.Message, string) (string, int, error) {
	return "", 0, nil
}

func scanService(store Store, p llm.Provider) *Service {
	return New(store, storage.Disabled{}, p, discardLogger())
}

func pdfBlob() llm.Blob { return llm.Blob{MIME: "application/pdf", Bytes: []byte("%PDF-1.7 x")} }

// TestScanMapsCandidates is the price-safety core: a readable price survives AS
// PRINTED; a missing, garbage, or zero price becomes BLANK + price_unreadable —
// never a fabricated number. Also pins section/kind mapping, empty-name drops,
// job-unique ids, and duplicate flags (vs the catalogue AND within the batch).
func TestScanMapsCandidates(t *testing.T) {
	store := newMemStore()
	store.names = []string{"Old Facial"} // existing catalogue product
	fv := &fakeVision{responses: []string{`{"items":[
		{"name":"Paneer Tikka","price":"₹249","section":"Starters","description":"Smoky cottage cheese","kind":"product"},
		{"name":"Hair Spa","price":"","section":"Hair Services","description":"","kind":"service"},
		{"name":"Mystery Dish","price":"N/A","section":"Starters","description":"","kind":"product"},
		{"name":"Free Sample","price":"0","section":"","description":"","kind":"product"},
		{"name":"","price":"₹99","section":"","description":"dropped — no name","kind":"product"},
		{"name":"old facial","price":"₹1,200","section":"Skin","description":"","kind":"service"},
		{"name":"Paneer Tikka","price":"₹299","section":"Chef Specials","description":"","kind":"product"},
		{"name":"Thali Deluxe","price":"₹1,299 available all day every single day of the month","section":"Meals","description":"","kind":"product"}
	]}`}}
	svc := scanService(store, fv)

	job, err := svc.StartScan("ws1", []llm.Blob{pdfBlob()})
	if err != nil {
		t.Fatalf("StartScan: %v", err)
	}
	done := waitStatus(t, store, "ws1", job.ID, StatusPreviewReady)

	c := done.Candidates
	if len(c) != 7 { // 8 items - 1 empty name
		t.Fatalf("want 7 candidates, got %d: %+v", len(c), c)
	}
	// Job-unique ids.
	seen := map[string]bool{}
	for _, x := range c {
		if x.ID == "" || seen[x.ID] {
			t.Errorf("candidate id not job-unique: %q", x.ID)
		}
		seen[x.ID] = true
	}
	// Readable price: kept EXACTLY as printed, flags clear.
	if c[0].Name != "Paneer Tikka" || c[0].Price != "₹249" || c[0].PriceUnreadable ||
		c[0].Section != "Starters" || c[0].Kind != "product" || c[0].LowConfidence || c[0].Duplicate {
		t.Errorf("normal item mapped wrong: %+v", c[0])
	}
	// Missing price: BLANK + flagged, never invented; kind=service honoured.
	if c[1].Price != "" || !c[1].PriceUnreadable || !c[1].LowConfidence || c[1].Kind != "service" {
		t.Errorf("missing-price item must be blank+flagged: %+v", c[1])
	}
	// Unparseable price ("N/A") → blank + flagged.
	if c[2].Price != "" || !c[2].PriceUnreadable {
		t.Errorf("garbage price must be blank+flagged: %+v", c[2])
	}
	// Zero price is not a price → blank + flagged.
	if c[3].Price != "" || !c[3].PriceUnreadable {
		t.Errorf("zero price must be blank+flagged: %+v", c[3])
	}
	// Duplicate vs the existing catalogue (case-insensitive).
	if !c[4].Duplicate {
		t.Errorf("catalogue duplicate not flagged: %+v", c[4])
	}
	// Duplicate within the batch (Paneer Tikka again).
	if !c[5].Duplicate {
		t.Errorf("in-batch duplicate not flagged: %+v", c[5])
	}
	// PRICE TRUNCATION GUARD (the sacred rule): a >maxPriceRunes price must be
	// BLANKED, never truncated into a parseable-but-wrong number. "₹1,299 …" would
	// ParseMoney to 1299 if chopped — it must instead be blank + flagged.
	if c[6].Name != "Thali Deluxe" || c[6].Price != "" || !c[6].PriceUnreadable {
		t.Errorf("over-length price must be blank+flagged, never truncated to a number: %+v", c[6])
	}
	if done.Total != 7 {
		t.Errorf("total = %d, want 7", done.Total)
	}
	if fv.callCount() != 1 {
		t.Errorf("one clean extraction must cost exactly 1 vision call, got %d", fv.callCount())
	}

	// Get() hides candidates outside preview_ready.
	got, err := svc.Get("ws1", job.ID)
	if err != nil || len(got.Candidates) == 0 {
		t.Fatalf("Get at preview_ready must include candidates (err=%v)", err)
	}
}

// TestScanRetryOnMalformedJSON: one retry, then success — and a fenced response
// is tolerated without burning the retry.
func TestScanRetryOnMalformedJSON(t *testing.T) {
	store := newMemStore()
	fv := &fakeVision{responses: []string{
		"sorry, here is the list you asked for",
		"```json\n{\"items\":[{\"name\":\"Dosa\",\"price\":\"₹80\",\"section\":\"\",\"description\":\"\",\"kind\":\"product\"}]}\n```",
	}}
	svc := scanService(store, fv)
	job, err := svc.StartScan("ws1", []llm.Blob{pdfBlob()})
	if err != nil {
		t.Fatalf("StartScan: %v", err)
	}
	done := waitStatus(t, store, "ws1", job.ID, StatusPreviewReady)
	if fv.callCount() != 2 {
		t.Errorf("want exactly 2 calls (one retry), got %d", fv.callCount())
	}
	if len(done.Candidates) != 1 || done.Candidates[0].Price != "₹80" {
		t.Errorf("retry result wrong: %+v", done.Candidates)
	}
}

// TestScanMalformedTwiceFailsClean: retry exhausted → the job fails with a
// user-readable error, exactly 2 calls, no candidates.
func TestScanMalformedTwiceFailsClean(t *testing.T) {
	store := newMemStore()
	fv := &fakeVision{responses: []string{"not json", "still not json"}}
	svc := scanService(store, fv)
	job, err := svc.StartScan("ws1", []llm.Blob{pdfBlob()})
	if err != nil {
		t.Fatalf("StartScan: %v", err)
	}
	failed := waitStatus(t, store, "ws1", job.ID, StatusFailed)
	if fv.callCount() != 2 {
		t.Errorf("want exactly 2 calls, got %d", fv.callCount())
	}
	if failed.Error == "" || len(failed.Candidates) != 0 {
		t.Errorf("failed job must carry a reason and no candidates: %+v", failed)
	}
}

// TestScanItemCapAndSectionTruncation: the item cap holds with a warning, and a
// runaway section string is truncated.
func TestScanItemCapAndSectionTruncation(t *testing.T) {
	var b strings.Builder
	b.WriteString(`{"items":[`)
	for i := 0; i < scanMaxItems+10; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"name":"Item %d","price":"₹10","section":%q,"description":"","kind":"product"}`,
			i, strings.Repeat("Very Long Section ", 10))
	}
	b.WriteString(`]}`)

	store := newMemStore()
	svc := scanService(store, &fakeVision{responses: []string{b.String()}})
	job, err := svc.StartScan("ws1", []llm.Blob{pdfBlob()})
	if err != nil {
		t.Fatalf("StartScan: %v", err)
	}
	done := waitStatus(t, store, "ws1", job.ID, StatusPreviewReady)
	if len(done.Candidates) != scanMaxItems {
		t.Fatalf("cap: want %d candidates, got %d", scanMaxItems, len(done.Candidates))
	}
	if !done.HasWarning(WarnProductCap) {
		t.Error("truncation must surface a product_cap warning")
	}
	if n := len([]rune(done.Candidates[0].Section)); n > maxSectionRunes {
		t.Errorf("section not truncated: %d runes", n)
	}
}

// TestScanNonVisionProvider: a text-only provider must refuse cleanly (the API
// maps ErrScanUnsupported to 501) and never create a job.
func TestScanNonVisionProvider(t *testing.T) {
	store := newMemStore()
	svc := scanService(store, textOnlyProvider{})
	if svc.VisionSupported() {
		t.Error("text-only provider must not report vision support")
	}
	if _, err := svc.StartScan("ws1", []llm.Blob{pdfBlob()}); err != ErrScanUnsupported {
		t.Fatalf("want ErrScanUnsupported, got %v", err)
	}
	if len(store.jobs) != 0 {
		t.Error("no job row may be created when vision is unsupported")
	}
}

// TestScanPrepareMedia: images are downscaled to JPEG before the vision call
// (payload frugality), PDFs pass through untouched, and an undecodable "image"
// is skipped with a warning instead of failing the job.
func TestScanPrepareMedia(t *testing.T) {
	// A 2000px JPEG must shrink; also serves as decode-path coverage.
	img := image.NewRGBA(image.Rect(0, 0, 2000, 1400))
	for y := 0; y < 1400; y += 20 {
		for x := 0; x < 2000; x++ {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 99, 255})
		}
	}
	var jb bytes.Buffer
	if err := jpeg.Encode(&jb, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}

	store := newMemStore()
	fv := &fakeVision{responses: []string{`{"items":[{"name":"X","price":"₹5","section":"","description":"","kind":"product"}]}`}}
	svc := scanService(store, fv)
	job, err := svc.StartScan("ws1", []llm.Blob{
		{MIME: "image/jpeg", Bytes: jb.Bytes()},
		pdfBlob(),
		{MIME: "image/png", Bytes: []byte("garbage that sniffed as png")},
	})
	if err != nil {
		t.Fatalf("StartScan: %v", err)
	}
	done := waitStatus(t, store, "ws1", job.ID, StatusPreviewReady)

	if len(fv.gotMedia) == 0 {
		t.Fatal("vision never called")
	}
	media := fv.gotMedia[0]
	if len(media) != 2 { // garbage image dropped
		t.Fatalf("want 2 media parts (jpeg + pdf), got %d", len(media))
	}
	if media[0].MIME != "image/jpeg" || len(media[0].Bytes) >= jb.Len() {
		t.Errorf("image not downscaled before send: %d → %d bytes", jb.Len(), len(media[0].Bytes))
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(media[0].Bytes))
	if err != nil || cfg.Width > scanImageMaxDim || cfg.Height > scanImageMaxDim {
		t.Errorf("downscaled image exceeds %dpx: %dx%d (err=%v)", scanImageMaxDim, cfg.Width, cfg.Height, err)
	}
	if media[1].MIME != "application/pdf" || !bytes.HasPrefix(media[1].Bytes, []byte("%PDF")) {
		t.Errorf("pdf must pass through untouched: %+v", media[1].MIME)
	}
	if !done.HasWarning(WarnScanFile) {
		t.Error("undecodable file must surface a scan_file warning")
	}
}

// TestScanRejectsBadBlobCounts: 0 files and too many files are refused before a
// job exists.
func TestScanRejectsBadBlobCounts(t *testing.T) {
	svc := scanService(newMemStore(), &fakeVision{responses: []string{"{}"}})
	if _, err := svc.StartScan("ws1", nil); err == nil {
		t.Error("0 files must be rejected")
	}
	many := make([]llm.Blob, ScanMaxFiles+1)
	for i := range many {
		many[i] = pdfBlob()
	}
	if _, err := svc.StartScan("ws1", many); err == nil {
		t.Error("too many files must be rejected")
	}
}

// TestScanByteBudget: when the process-wide scan memory budget is full, a new
// scan is rejected (503/ErrScanBusy) and no job row is created — the OOM guard
// on the shared instance. Releasing the budget lets the next scan through.
func TestScanByteBudget(t *testing.T) {
	store := newMemStore()
	svc := scanService(store, &fakeVision{responses: []string{`{"items":[{"name":"X","price":"₹5"}]}`}})

	// Saturate the budget, then even a tiny upload must be turned away.
	if !svc.reserveScanBytes(maxScanInFlightBytes) {
		t.Fatal("could not reserve the full budget")
	}
	if _, err := svc.StartScan("ws1", []llm.Blob{pdfBlob()}); err != ErrScanBusy {
		t.Fatalf("full budget must reject with ErrScanBusy, got %v", err)
	}
	if len(store.jobs) != 0 {
		t.Errorf("no job may be created when the budget is full, got %d", len(store.jobs))
	}

	// Free the budget → a scan proceeds.
	svc.releaseScanBytes(maxScanInFlightBytes)
	if _, err := svc.StartScan("ws1", []llm.Blob{pdfBlob()}); err != nil {
		t.Fatalf("scan after release should succeed, got %v", err)
	}
}
