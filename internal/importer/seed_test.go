package importer

import (
	"fmt"
	"strings"
	"testing"
)

// The happy path: rows land directly in preview_ready with source "botgen", the
// job never occupies the workspace's active slot, and confirm → import upserts
// keyed (workspace, botgen, source id) like every other source.
func TestSeedPreviewLandsPreviewReady(t *testing.T) {
	store := newMemStore()
	svc := testService(t, store, nil)

	job, err := svc.SeedPreview("ws1", "https://shop.example", []ImportedProduct{
		{Name: "Kurti", PricePaise: 129900, Currency: "INR", SourceID: "kurti"},
		{Name: "Diya", SourceID: "diya"}, // priceless — must not trip the currency gate
	})
	if err != nil {
		t.Fatalf("SeedPreview: %v", err)
	}
	if job.Status != StatusPreviewReady || job.Source != PlatformBotGen || job.Total != 2 {
		t.Fatalf("job: %+v", job)
	}
	if job.SourceURL != "https://shop.example" {
		t.Errorf("source url = %q", job.SourceURL)
	}
	if job.HasWarning(WarnCurrency) {
		t.Fatalf("all-INR/priceless rows must not carry a currency warning: %+v", job.Warnings)
	}
	// preview_ready is not an active status — the seeded offer can't lock the
	// workspace's job slot (an ignored offer must never block a real import).
	if _, active, _ := store.ActiveImportJob("ws1"); active {
		t.Fatal("seeded preview counts as active — it would block the next import")
	}

	if _, err := svc.Confirm("ws1", job.ID, ConfirmRequest{}); err != nil {
		t.Fatalf("Confirm: %v", err)
	}
	done := waitStatus(t, store, "ws1", job.ID, StatusDone)
	if done.Imported != 2 || done.Failed != 0 {
		t.Fatalf("done counters: %+v", done)
	}
	if _, ok := store.product("ws1", PlatformBotGen, "kurti"); !ok {
		t.Fatal("kurti not upserted under the botgen source key")
	}
}

// A PRICED row without INR leaves the job currency undetected: the warning is
// present and confirm blocks until the explicit keep decision.
func TestSeedPreviewCurrencyGate(t *testing.T) {
	store := newMemStore()
	svc := testService(t, store, nil)

	job, err := svc.SeedPreview("ws1", "", []ImportedProduct{
		{Name: "Kurti", PricePaise: 129900, Currency: "INR", SourceID: "kurti"},
		{Name: "Mystery", PricePaise: 249900, SourceID: "mystery"}, // priced, currency unknown
	})
	if err != nil {
		t.Fatalf("SeedPreview: %v", err)
	}
	if !job.HasWarning(WarnCurrency) {
		t.Fatalf("expected a currency warning, got %+v", job.Warnings)
	}
	if _, err := svc.Confirm("ws1", job.ID, ConfirmRequest{}); err != ErrCurrencyDecision {
		t.Fatalf("confirm without decision: %v, want ErrCurrencyDecision", err)
	}
	if _, err := svc.Confirm("ws1", job.ID, ConfirmRequest{CurrencyDecision: CurrencyKeep}); err != nil {
		t.Fatalf("confirm with keep: %v", err)
	}
	waitStatus(t, store, "ws1", job.ID, StatusDone)
}

// Row count is capped at the per-job product cap with the standard warning.
func TestSeedPreviewCap(t *testing.T) {
	store := newMemStore()
	svc := testService(t, store, nil)

	rows := make([]ImportedProduct, maxProducts+1)
	for i := range rows {
		rows[i] = ImportedProduct{Name: fmt.Sprintf("P%d", i), SourceID: fmt.Sprintf("p%d", i)}
	}
	job, err := svc.SeedPreview("ws1", "", rows)
	if err != nil {
		t.Fatalf("SeedPreview: %v", err)
	}
	if job.Total != maxProducts || len(job.Preview) != maxProducts {
		t.Fatalf("cap not applied: total=%d preview=%d", job.Total, len(job.Preview))
	}
	if !job.HasWarning(WarnProductCap) {
		t.Fatalf("expected the product-cap warning, got %+v", job.Warnings)
	}
}

// Empty input — nothing given, or nothing surviving sanitization — is an error,
// never an empty preview job.
func TestSeedPreviewEmptyInput(t *testing.T) {
	svc := testService(t, newMemStore(), nil)
	if _, err := svc.SeedPreview("ws1", "", nil); err == nil {
		t.Fatal("nil input accepted")
	}
	if _, err := svc.SeedPreview("ws1", "", []ImportedProduct{{Name: "   "}}); err == nil {
		t.Fatal("blank-name-only input accepted")
	}
}

// Seeded rows get the same ingest sanitization as fetched sources: markup is
// stripped from text fields, hostile/relative URLs collapse to nothing, and
// overlong descriptions are truncated with the standard warning.
func TestSeedPreviewSanitizesRows(t *testing.T) {
	store := newMemStore()
	svc := testService(t, store, nil)

	job, err := svc.SeedPreview("ws1", "javascript:alert(1)", []ImportedProduct{{
		Name:        "</script><script>x</script>Kurti",
		Description: strings.Repeat("a", descriptionCapRunes+50),
		ImageURLs:   []string{"javascript:alert(1)", "https://cdn.example/a.jpg"},
		SourceID:    "kurti",
		SourceURL:   "javascript:alert(1)",
	}})
	if err != nil {
		t.Fatalf("SeedPreview: %v", err)
	}
	p := job.Preview[0]
	if strings.ContainsAny(p.Name, "<>") {
		t.Errorf("name kept markup: %q", p.Name)
	}
	if len(p.ImageURLs) != 1 || p.ImageURLs[0] != "https://cdn.example/a.jpg" {
		t.Errorf("hostile image URL survived: %v", p.ImageURLs)
	}
	if p.SourceURL != "" || job.SourceURL != "" {
		t.Errorf("hostile source URLs survived: row=%q job=%q", p.SourceURL, job.SourceURL)
	}
	if len([]rune(p.Description)) > descriptionCapRunes {
		t.Errorf("description over the cap: %d runes", len([]rune(p.Description)))
	}
	hasTrunc := false
	for _, w := range p.Warnings {
		hasTrunc = hasTrunc || w.Code == WarnTruncated
	}
	if !hasTrunc {
		t.Errorf("truncation not surfaced: %+v", p.Warnings)
	}
}
