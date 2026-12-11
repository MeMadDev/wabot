// Package importer is the product-import pipeline — "bring your store with you"
// (WEBSITE_V4_PLAN S1, PRODUCT_IMPORT_RESEARCH §5). A merchant pastes their
// existing store URL (Shopify v1) or uploads their export CSV; the pipeline
// detects the platform, fetches + normalizes the catalogue deterministically
// (money is NEVER parsed by AI), re-hosts images, previews for confirmation,
// and idempotently upserts into the workspace catalogue.
//
// Like internal/reputation, this is a LEAF package: it imports llm + storage,
// never internal/bot. Persistence goes through the Store interface, implemented
// by bot.PostgresStore (internal/bot/import_store.go).
package importer

import "errors"

// Platform identifies a detected source platform. Open set — adding a platform
// is a new constant + a detect probe + a fetcher, no migration (import_jobs.source
// is Go-validated by design).
type Platform string

const (
	PlatformShopify     Platform = "shopify"
	PlatformWooCommerce Platform = "woocommerce"
	PlatformWix         Platform = "wix"     // no product API — fetched via the generic cascade
	PlatformDukaan      Platform = "dukaan"  // no product API — fetched via the generic cascade
	PlatformGeneric     Platform = "generic" // any site: JSON-LD → OG → Gemini cascade
	PlatformCSV         Platform = "csv"
	PlatformScan        Platform = "scan"   // photo/screenshot/PDF price-list extract (scan.go)
	PlatformBotGen      Platform = "botgen" // products the bot-generation LLM found on a business site (SeedPreview)
	PlatformUnknown     Platform = ""
)

// genericCascade reports whether a detected platform is fetched by the generic
// crawler (sitemap/link crawl → JSON-LD → OG → Gemini). Wix and Dukaan have no
// public product API, so they ride the same path; only the source label differs
// (kept for provenance / re-import keying).
func genericCascade(p Platform) bool {
	switch p {
	case PlatformWix, PlatformDukaan, PlatformGeneric:
		return true
	}
	return false
}

// Job statuses — a CLOSED state machine mirrored by the import_jobs CHECK
// constraint (migration 0016). Do not add values without a migration.
const (
	StatusPending      = "pending"
	StatusFetching     = "fetching"
	StatusPreviewReady = "preview_ready"
	StatusImporting    = "importing"
	StatusDone         = "done"
	StatusFailed       = "failed"
)

// Warning codes surfaced to the preview UI (job-level and per-row).
const (
	WarnCurrency    = "currency"     // non-INR / undetected currency — blocks confirm without a decision
	WarnVariants    = "variants"     // multi-option variants squashed to one group
	WarnTruncated   = "truncated"    // description cut at the cap
	WarnProductCap  = "product_cap"  // source had more products than the job cap
	WarnImages      = "images"       // one or more images failed to re-host
	WarnPrice       = "price"        // a price failed deterministic parsing (row imports without one)
	WarnRowFailed   = "row_failed"   // a row errored during upsert (others continue)
	WarnInOtherMode = "other_mode"   // row already imported into the workspace's other mode — skipped, not failed
	WarnRowStatus   = "row_status"   // CSV row not "active" on the source platform
	WarnUnkeyedRow  = "unkeyed_row"  // row lacks a stable source id — re-import may duplicate it
	WarnImageBudget = "image_budget" // job image/byte budget exhausted — remaining images skipped
	WarnExtraction  = "extraction"   // a generic page yielded no product (no JSON-LD/OG/AI result) — skipped
	WarnPartial     = "partial"      // fetch stopped early (page budget/timeout) — imported what was reached
	WarnAIExtracted = "ai_extracted" // a page's fields came from AI extraction (no structured data) — verify
	WarnScanFile    = "scan_file"    // an uploaded scan file could not be read (skipped; others continue)
)

// SkippedFromWarnings counts the rows a job skipped on purpose (one
// WarnInOtherMode warning each).
func SkippedFromWarnings(ws []Warning) int {
	n := 0
	for _, w := range ws {
		if w.Code == WarnInOtherMode {
			n++
		}
	}
	return n
}

// CurrencyKeep is the explicit user decision to import non-INR numerals as-is
// (₹135 stays 135 — never FX-converted; research §7 risk 2).
const CurrencyKeep = "keep"

// Warning is one human-readable issue found during fetch/normalize/import.
type Warning struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Value   string `json:"value,omitempty"` // e.g. the detected currency code
	Count   int    `json:"count,omitempty"`
}

// VariantGroup mirrors the catalogue's single option group (bot.Product.Variants
// shape) without importing bot. Prices are paise here; the store formats display
// text at write time.
type VariantGroup struct {
	Name    string    `json:"name,omitempty"`
	Options []Variant `json:"options,omitempty"`
}

// Variant is one selectable option. PricePaise 0 = no override (base price applies).
type Variant struct {
	Label      string `json:"label"`
	PricePaise int64  `json:"price_paise,omitempty"`
	Stock      string `json:"stock,omitempty"` // "" untracked | "0" sold out | "N" count
}

// ImportedProduct is the one intermediate struct every source maps into
// (research §5). Money is integer paise, parsed deterministically. Display
// formatting (₹1,799) happens only at product-write time in the store.
type ImportedProduct struct {
	Name        string       `json:"name"`
	PricePaise  int64        `json:"price_paise"`
	MRPPaise    int64        `json:"mrp_paise,omitempty"`
	Description string       `json:"description,omitempty"`
	Category    string       `json:"category,omitempty"`
	ImageURLs   []string     `json:"image_urls,omitempty"`
	Stock       string       `json:"stock,omitempty"` // "" untracked | "0" sold out | "N" count
	Variants    VariantGroup `json:"variants,omitempty"`
	Kind        string       `json:"kind,omitempty"`     // product | service
	Currency    string       `json:"currency,omitempty"` // detected ISO code; "" = undetected
	SourceID    string       `json:"source_id"`
	SourceURL   string       `json:"source_url,omitempty"`
	Warnings    []Warning    `json:"warnings,omitempty"` // per-row (variant squash, truncation, …)
}

// Job is one import run: async fetch → preview → confirm → idempotent upsert.
// Preview is only populated on reads while status == preview_ready.
type Job struct {
	ID          string            `json:"id"`
	WorkspaceID string            `json:"-"`
	Source      Platform          `json:"source"`
	SourceURL   string            `json:"source_url,omitempty"`
	Status      string            `json:"status"`
	Total       int               `json:"total"`
	Imported    int               `json:"imported"`
	Failed      int               `json:"failed"`
	Skipped     int               `json:"skipped"` // rows left alone on purpose; set only by Service.Get (SkippedFromWarnings), no column
	Warnings    []Warning         `json:"warnings"`
	Checkpoint  int               `json:"-"` // last fully-fetched source page (diagnostics/resume)
	Preview     []ImportedProduct `json:"preview,omitempty"`
	// Candidates is the scan pipeline's preview (source == PlatformScan): rows the
	// owner reviews/edits in the UI before committing via POST /api/products/bulk.
	// Like Preview, only populated on reads while status == preview_ready.
	Candidates []ScanCandidate `json:"candidates,omitempty"`
	Error      string          `json:"error,omitempty"`
	CreatedAt  string          `json:"created_at,omitempty"`
	UpdatedAt  string          `json:"updated_at,omitempty"`
}

// HasWarning reports whether the job carries a warning with the given code.
func (j Job) HasWarning(code string) bool {
	for _, w := range j.Warnings {
		if w.Code == code {
			return true
		}
	}
	return false
}

// Store is the persistence surface the pipeline needs. Implemented by
// bot.PostgresStore; absent in file/dev mode (the API then reports 503).
type Store interface {
	CreateImportJob(workspaceID string, j Job) (Job, error)
	// GetImportJob is workspace-scoped: an id outside the workspace returns
	// ErrJobNotFound (fail closed — no cross-workspace reads).
	GetImportJob(workspaceID, id string) (Job, error)
	UpdateImportJob(j Job) error
	// ActiveImportJob returns the workspace's live (pending|fetching|importing,
	// non-stale) job if any — the per-workspace max-1-concurrent-job guard.
	ActiveImportJob(workspaceID string) (Job, bool, error)
	// UpsertImportedProduct writes one product of job jobID into the catalogue
	// of the job's mode, keyed (workspace_id, source_platform, source_id) so
	// re-imports update instead of duplicating. It must write
	// source_platform+source_id together or neither, and must never delete rows.
	// A source row already imported into the workspace's other mode is left
	// alone: ErrInOtherMode.
	UpsertImportedProduct(workspaceID, jobID string, source Platform, p ImportedProduct) error
	// CatalogueNames returns the workspace's existing product names — the scan
	// preview folds them case-insensitively to flag duplicate candidates.
	CatalogueNames(workspaceID string) ([]string, error)
}

// Sentinel errors the API layer maps to HTTP statuses.
var (
	ErrJobNotFound         = errors.New("import job not found")
	ErrJobRunning          = errors.New("an import is already running for this workspace")
	ErrUnsupportedPlatform = errors.New("could not detect a supported store platform at that URL — upload your product export CSV instead")
	ErrInvalidURL          = errors.New("invalid store URL")
	ErrInvalidCSV          = errors.New("invalid CSV")
	ErrNotPreviewReady     = errors.New("job is not awaiting confirmation")
	ErrCurrencyDecision    = errors.New("we couldn't confirm the source's prices are in ₹ — confirm the currency decision to proceed")
	ErrNothingSelected     = errors.New("no products selected to import")
	ErrInOtherMode         = errors.New("already imported in your other mode")
	// ErrScanUnsupported → HTTP 501: the active LLM provider cannot read
	// images/PDFs (no llm.VisionProvider).
	ErrScanUnsupported = errors.New("reading photos and PDFs is not available on this deployment")
	ErrInvalidScan     = errors.New("invalid scan upload")
	// ErrScanBusy → HTTP 503: the process-wide scan memory budget is full; the
	// caller should retry shortly (bounds RAM on the shared instance).
	ErrScanBusy = errors.New("too many scans in progress right now — try again in a moment")
)
