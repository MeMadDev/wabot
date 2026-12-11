package importer

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/memaddev/wabot/internal/llm"
	"github.com/memaddev/wabot/internal/safego"
	"github.com/memaddev/wabot/internal/storage"
)

// Service orchestrates import jobs: detect → async fetch+normalize →
// preview_ready → confirm (deselect/overrides/currency decision) → async
// re-host + idempotent upsert → done. One job runs per workspace at a time
// (in-process flag + DB check, so a restart can't double-run and a crash can't
// lock a workspace forever — stale jobs age out via staleAfter).
type Service struct {
	store    Store
	uploads  storage.Uploader
	provider llm.Provider // optional — nil disables enhancement, nothing else
	log      *slog.Logger

	mu      sync.Mutex
	running map[string]bool        // workspaceID → a job goroutine is live in this process
	budgets map[string]*byteBudget // workspaceID → the ONE download budget shared by its job's fetch + import phases

	// Process-wide guards (open signup means per-workspace limits aren't enough):
	// jobSem caps total concurrent import job goroutines; decodeSem caps total
	// concurrent image decodes across ALL workspaces (bounds the pixel-bomb
	// blast radius even if every guard below it is somehow bypassed).
	jobSem    chan struct{}
	decodeSem chan struct{}

	// scanInFlight is the total bytes held by live scan-upload jobs, capped at
	// maxScanInFlightBytes. Unlike jobSem (running-job count) this bounds MEMORY:
	// a scan goroutine holds its ~15MB blobs until it completes, so without this
	// enough concurrent uploads across workspaces could OOM the shared instance.
	scanMu       sync.Mutex
	scanInFlight int64

	// test hooks (same-package tests only)
	politeness time.Duration
	allowHosts map[string]bool
}

// Job-level limits. Page/products caps live in shopify.go; image caps in images.go.
const (
	detectTimeout = 15 * time.Second
	fetchTimeout  = 5 * time.Minute
	importTimeout = 30 * time.Minute
	maxPageBytes  = 10 << 20  // per products.json response (plan cap)
	jobByteCap    = 300 << 20 // ONE per-job download budget (pages + images), shared across both phases
	maxURLLen     = 2048

	// Process-wide concurrency caps (shared 512 MB Render instance hosts the
	// live bot too). maxConcurrentImageDecodes × maxImagePixels × 4 B bounds
	// peak decode memory (~4 × 100 MB ≈ 400 MB worst case).
	maxConcurrentJobs         = 4
	maxConcurrentImageDecodes = 4
)

// New builds the import service. provider may be nil (LLM disabled).
func New(store Store, uploads storage.Uploader, provider llm.Provider, log *slog.Logger) *Service {
	return &Service{
		store:      store,
		uploads:    uploads,
		provider:   provider,
		log:        log,
		running:    make(map[string]bool),
		budgets:    make(map[string]*byteBudget),
		jobSem:     make(chan struct{}, maxConcurrentJobs),
		decodeSem:  make(chan struct{}, maxConcurrentImageDecodes),
		politeness: politeInterval,
	}
}

// StaleAfter is how long a pending/fetching/importing job may go without an
// update before it stops counting as active (crashed process can't lock a
// workspace forever). Exported for the store implementation so the SQL
// interval and the Go constant can't drift.
const StaleAfter = 15 * time.Minute

func (s *Service) newClient(budget *byteBudget) *SafeClient {
	c := NewSafeClient(maxPageBytes, budget)
	c.allowHosts = s.allowHosts
	return c
}

// acquire reserves the workspace's single job slot; ErrJobRunning when busy.
func (s *Service) acquire(workspaceID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running[workspaceID] {
		return ErrJobRunning
	}
	if _, active, err := s.store.ActiveImportJob(workspaceID); err != nil {
		return err
	} else if active {
		return ErrJobRunning
	}
	s.running[workspaceID] = true
	return nil
}

func (s *Service) release(workspaceID string) {
	s.mu.Lock()
	delete(s.running, workspaceID)
	s.mu.Unlock()
}

// StartURL detects the platform behind rawURL synchronously (two cheap probes —
// an unsupported site fails fast with a clear message) and starts the async
// fetch job. ctx bounds only the detection; the fetch runs in the background.
func (s *Service) StartURL(ctx context.Context, workspaceID, rawURL string) (Job, error) {
	if len(rawURL) > maxURLLen {
		return Job{}, ErrInvalidURL
	}
	u, err := parseOrigin(rawURL)
	if err != nil {
		return Job{}, err
	}
	if err := validateURLAllowing(u, s.allowHosts); err != nil {
		return Job{}, err
	}
	origin := u.Scheme + "://" + u.Host
	dctx, cancel := context.WithTimeout(ctx, detectTimeout)
	defer cancel()
	platform, err := Detect(dctx, s.newClient(nil), origin)
	if err != nil {
		return Job{}, err
	}
	if err := s.acquire(workspaceID); err != nil {
		return Job{}, err
	}
	job, err := s.store.CreateImportJob(workspaceID, Job{
		WorkspaceID: workspaceID, Source: platform, SourceURL: origin, Status: StatusPending,
	})
	if err != nil {
		s.release(workspaceID)
		return Job{}, err
	}
	s.setBudget(workspaceID) // fresh shared budget for this job's fetch + import
	// job is passed by value: the caller keeps using its own copy.
	go func(job Job) {
		defer safego.Recover(s.log, "import fetch")
		s.runFetch(job)
	}(job)
	return job, nil
}

// StartCSV parses an uploaded export synchronously (bounded at 5MB — fast) and
// lands the job directly in preview_ready. The async phase is the import itself.
func (s *Service) StartCSV(workspaceID string, data []byte) (Job, error) {
	products, currency, warnings, err := ParseCatalogueUpload(data)
	if err != nil {
		return Job{}, err
	}
	if err := s.acquire(workspaceID); err != nil {
		return Job{}, err
	}
	defer s.release(workspaceID) // no goroutine holds the slot between preview and confirm
	job, err := s.store.CreateImportJob(workspaceID, Job{
		WorkspaceID: workspaceID, Source: PlatformCSV, Status: StatusPending,
	})
	if err != nil {
		return Job{}, err
	}
	s.setBudget(workspaceID) // fresh shared budget for this job's import (image re-host)
	// Currency gate — Shopify/Wix/Dukaan exports carry no currency (assume INR);
	// GMC feeds DO (g:price "499.00 INR"), so a non-INR feed blocks at confirm too.
	for i := range products {
		products[i].Currency = currency
	}
	if w, ok := currencyWarning(currency); ok {
		warnings = append(warnings, w)
	}
	s.enhance(products)
	job.Status = StatusPreviewReady
	job.Total = len(products)
	job.Warnings = warnings
	job.Preview = products
	if err := s.store.UpdateImportJob(job); err != nil {
		return Job{}, err
	}
	return job, nil
}

// Get returns the workspace's job. The preview payload is included only while
// the job is awaiting confirmation (keeps polling responses light afterwards).
func (s *Service) Get(workspaceID, id string) (Job, error) {
	job, err := s.store.GetImportJob(workspaceID, id)
	if err != nil {
		return Job{}, err
	}
	if job.Status != StatusPreviewReady {
		job.Preview = nil
		job.Candidates = nil
	}
	job.Skipped = SkippedFromWarnings(job.Warnings)
	return job, nil
}

// ConfirmRequest is the user's preview decision (per-row deselect, category
// edits, and the explicit currency call when the source isn't INR).
type ConfirmRequest struct {
	// SelectedIDs are source_ids to import; nil/absent = import everything.
	SelectedIDs []string `json:"selected_ids"`
	// CategoryOverrides maps source_id → category for per-row edits.
	CategoryOverrides map[string]string `json:"category_overrides"`
	// BulkCategory, when set, applies to every imported row (after per-row overrides).
	BulkCategory string `json:"bulk_category"`
	// CurrencyDecision must be CurrencyKeep when the job carries a currency
	// warning: numerals import as-is in ₹, never FX-converted.
	CurrencyDecision string `json:"currency_decision"`
}

// Confirm applies the user's selection to the stored preview and starts the
// import phase. Blocks (409 at the API) until the currency decision is explicit.
func (s *Service) Confirm(workspaceID, id string, req ConfirmRequest) (Job, error) {
	job, err := s.store.GetImportJob(workspaceID, id)
	if err != nil {
		return Job{}, err
	}
	// Scan jobs don't use this URL/CSV confirm path — the owner commits reviewed
	// candidates through POST /api/products/bulk. Fail honestly rather than treat
	// a scan job's (empty) Preview as "nothing selected".
	if job.Source == PlatformScan {
		return Job{}, ErrNotPreviewReady
	}
	if job.Status != StatusPreviewReady {
		return Job{}, ErrNotPreviewReady
	}
	if job.HasWarning(WarnCurrency) && req.CurrencyDecision != CurrencyKeep {
		return Job{}, ErrCurrencyDecision
	}

	selected := job.Preview
	if req.SelectedIDs != nil {
		want := make(map[string]bool, len(req.SelectedIDs))
		for _, sid := range req.SelectedIDs {
			want[sid] = true
		}
		selected = make([]ImportedProduct, 0, len(want))
		for _, p := range job.Preview {
			if want[p.SourceID] {
				selected = append(selected, p)
			}
		}
	}
	if len(selected) == 0 {
		return Job{}, ErrNothingSelected
	}
	for i := range selected {
		if c, ok := req.CategoryOverrides[selected[i].SourceID]; ok {
			selected[i].Category = strings.TrimSpace(c)
		}
		if req.BulkCategory != "" {
			selected[i].Category = strings.TrimSpace(req.BulkCategory)
		}
	}

	if err := s.acquire(workspaceID); err != nil {
		return Job{}, err
	}
	job.Preview = selected
	job.Total = len(selected)
	job.Imported, job.Failed = 0, 0
	job.Status = StatusImporting
	if err := s.store.UpdateImportJob(job); err != nil {
		s.release(workspaceID)
		return Job{}, err
	}
	// job is passed by value: job.Preview is cleared below for the response.
	go func(job Job) {
		defer safego.Recover(s.log, "import products")
		s.runImport(job)
	}(job)
	job.Preview = nil // response mirrors Get: no preview outside preview_ready
	return job, nil
}

// runFetch is the async fetch+normalize phase for URL imports.
func (s *Service) runFetch(job Job) {
	defer s.release(job.WorkspaceID)
	// Process-wide job cap (open signup): queue behind at most maxConcurrentJobs.
	s.jobSem <- struct{}{}
	defer func() { <-s.jobSem }()

	ctx, cancel := context.WithTimeout(context.Background(), fetchTimeout)
	defer cancel()

	job.Status = StatusFetching
	if err := s.store.UpdateImportJob(job); err != nil {
		s.log.Error("import: mark fetching failed", "job", job.ID, "error", err)
		s.dropBudget(job.WorkspaceID)
		return
	}

	client := s.newClient(s.budgetFor(job.WorkspaceID)) // shared budget: fetch draws from the job's ONE cap
	onPage := func(page int) {
		job.Checkpoint = page
		_ = s.store.UpdateImportJob(job) // checkpoint is best-effort diagnostics
	}
	products, currency, warnings, err := s.fetchCatalogue(ctx, job, client, onPage)
	if err != nil {
		s.fail(job, err)
		return
	}
	if len(products) == 0 {
		s.fail(job, fmt.Errorf("the store has no public products to import"))
		return
	}

	// Currency gate (research §7 risk 2), applied uniformly across every source:
	// non-INR or undetected requires an explicit user decision at confirm time.
	for i := range products {
		products[i].Currency = currency
	}
	if w, ok := currencyWarning(currency); ok {
		warnings = append(warnings, w)
	}

	s.enhance(products)

	job.Status = StatusPreviewReady
	job.Total = len(products)
	job.Warnings = warnings
	job.Preview = products
	if err := s.store.UpdateImportJob(job); err != nil {
		s.log.Error("import: store preview failed", "job", job.ID, "error", err)
	}
}

// runImport is the async re-host + upsert phase after confirmation.
func (s *Service) runImport(job Job) {
	defer s.release(job.WorkspaceID)
	defer s.dropBudget(job.WorkspaceID) // job is terminal after this phase
	// Process-wide job cap (open signup): queue behind at most maxConcurrentJobs.
	s.jobSem <- struct{}{}
	defer func() { <-s.jobSem }()

	ctx, cancel := context.WithTimeout(context.Background(), importTimeout)
	defer cancel()

	// Same shared budget object the fetch phase used — a job's total download
	// (pages + images) is capped ONCE, not once per phase. decodeSem bounds
	// concurrent image decodes process-wide.
	re := newRehoster(s.newClient(s.budgetFor(job.WorkspaceID)), s.uploads, s.decodeSem)

	// The preview column has served its purpose — updates from here on write it
	// as NULL (keeps the row and the every-10-rows progress writes light).
	rows := job.Preview
	job.Preview = nil

	for i := range rows {
		p := &rows[i]
		re.product(ctx, job.WorkspaceID, p) // failures downgrade to warnings
		if p.SourceID == "" {
			job.Warnings = append(job.Warnings, Warning{Code: WarnUnkeyedRow,
				Message: fmt.Sprintf("%q has no stable source id — re-importing may duplicate it", p.Name)})
		}
		switch err := s.store.UpsertImportedProduct(job.WorkspaceID, job.ID, job.Source, *p); {
		case errors.Is(err, ErrInOtherMode): // counted as skipped by Get, from this warning
			job.Warnings = append(job.Warnings, Warning{Code: WarnInOtherMode,
				Message: fmt.Sprintf("%q is already imported in your other mode, so it was skipped", p.Name)})
		case err != nil:
			job.Failed++
			job.Warnings = append(job.Warnings, Warning{Code: WarnRowFailed, Message: fmt.Sprintf("%q could not be saved", p.Name)})
			s.log.Warn("import: upsert failed", "job", job.ID, "source_id", p.SourceID, "error", err)
		default:
			job.Imported++
		}
		if (i+1)%10 == 0 {
			_ = s.store.UpdateImportJob(job) // progress for polling
		}
	}
	job.Status = StatusDone
	if err := s.store.UpdateImportJob(job); err != nil {
		s.log.Error("import: mark done failed", "job", job.ID, "error", err)
	}
}

// enhance runs the optional LLM pass (category/kind); never fails the job.
func (s *Service) enhance(products []ImportedProduct) {
	if s.provider == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := enhanceCatalogue(ctx, s.provider, products); err != nil {
		s.log.Warn("import: catalogue enhancement skipped", "error", err)
	}
}

// fail marks the job failed with a user-readable reason and frees its budget.
func (s *Service) fail(job Job, err error) {
	s.dropBudget(job.WorkspaceID)
	job.Status = StatusFailed
	job.Error = err.Error()
	if uerr := s.store.UpdateImportJob(job); uerr != nil {
		s.log.Error("import: mark failed failed", "job", job.ID, "error", uerr)
	}
}
