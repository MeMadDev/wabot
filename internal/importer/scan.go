package importer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/memaddev/wabot/internal/imgutil"
	"github.com/memaddev/wabot/internal/llm"
	"github.com/memaddev/wabot/internal/obs"
	"github.com/memaddev/wabot/internal/safego"
)

// Catalogue scan — "photograph your price list" (wa-launch #4). The owner
// uploads photos/screenshots/PDFs of a menu or rate card; ONE batched Gemini
// vision call extracts candidate rows; the owner reviews/edits them in the UI
// and commits the FINAL values via POST /api/products/bulk (the manual-add
// write path — scanned products end up byte-identical to hand-typed ones).
//
// THE SACRED RULE: a price is never fabricated. The prompt forbids guessing;
// the code re-checks every price string with ParseMoney and BLANKS anything
// that doesn't deterministically read as a positive amount OR overflows the
// length bound (a truncated string could parse to a wrong number) — see
// mapScanItems. The model's price is only ever displayed; it is never
// converted, stored, or charged from here.
//
// Upload bytes are TRANSIENT: they live in this job's goroutine closure, are
// never written to disk, and never persisted (the DB stores only the extracted
// candidates). The vision request/response bodies are also exempted from the
// obs body-capture RoundTripper (llm.GenerateJSONFromMedia → WithoutBodyCapture),
// so the base64 upload never reaches outbound_logs.

// Scan upload limits — exported because the HTTP handler (the enforcement
// point for request-size/multipart guards) must share these exact numbers.
// Total stays well under Gemini's ~20MB inline-request cap after the ~4/3
// base64 inflation (15MB raw → ~20MB encoded, and images shrink further via
// the pre-send downscale).
const (
	ScanMaxFiles      = 5
	ScanMaxImageBytes = 5 << 20  // per image (jpeg/png/webp)
	ScanMaxPDFBytes   = 10 << 20 // per PDF
	ScanMaxTotalBytes = 15 << 20 // whole upload

	// maxScanInFlightBytes bounds the TOTAL upload bytes held by concurrent scan
	// jobs process-wide (≈4 max-size uploads). A new scan that would exceed it is
	// rejected (ErrScanBusy → 503) rather than queued, so memory can't pile up on
	// the shared 512MB instance regardless of how many workspaces upload at once.
	maxScanInFlightBytes = 60 << 20
)

const (
	// scanMaxItems caps extracted rows per job (a real SMB price list is far
	// smaller; the cap bounds the review payload and the DB row).
	scanMaxItems = 200
	// scanImageMaxDim: images are downscaled to this longest edge before base64
	// (payload/token frugality). 1600px keeps printed menu text readable for the
	// model — deliberately larger than the 1024px storefront thumbnail cap.
	scanImageMaxDim = 1600
	// scanTimeout bounds the whole extract phase: two vision attempts (90s HTTP
	// timeout each) + decode/mapping slack.
	scanTimeout = 4 * time.Minute

	maxSectionRunes = 60
)

// Catalogue field caps — the SINGLE home shared by the scan mapper (below) and
// the bulk product write (internal/httpapi validateBulkRow), so the two paths
// that land scanned/edited products into the catalogue can't drift. They alias
// the importer's ingest caps where one already exists.
const (
	MaxProductNameRunes     = maxNameRunes        // 200
	MaxProductPriceRunes    = 40                  // a display price like "From ₹2,500" fits comfortably
	MaxProductCategoryRunes = maxCategoryRunes    // 100
	MaxProductDescRunes     = descriptionCapRunes // 1000 (matches the product editor)
)

// scanSystemPrompt is the ONE extraction prompt. Kept lean (~200 tokens); the
// price rule is absolute — blank over guessed, always.
const scanSystemPrompt = `You extract a product/service price list from photos, screenshots, or PDF pages of a menu, rate card, or catalogue for a small Indian business.
Return STRICT JSON: {"items":[{"name":"","price":"","section":"","description":"","kind":""}]}
Rules:
- Extract EVERY distinct product or service listed. Section headings are NOT items.
- "price": the price EXACTLY as printed (currency symbol, commas, decimals allowed). If a price is missing, unclear, cut off, or unreadable, use "" — NEVER guess, estimate, or invent a price.
- "section": the heading the item appears under, exactly as printed; "" if none.
- "description": short text printed with the item; "" if none.
- "kind": "service" for bookable services (haircut, facial, consultation, class, repair); otherwise "product".
- No prose, no markdown, no extra keys.`

// scanUserMessage is the per-call instruction part sent alongside the media.
const scanUserMessage = "Extract every item with its printed price from these files."

// ScanCandidate is ONE extracted row awaiting the owner's review — the FROZEN
// shape the review UI renders and edits. Price is a display STRING exactly as
// printed ("" when unreadable — the owner fills it); nothing here is paise.
type ScanCandidate struct {
	ID              string `json:"id"` // job-unique synthetic id ("scan-1", …) — the row's select/edit key
	Name            string `json:"name"`
	Price           string `json:"price"`   // as printed; "" when missing/unreadable (see PriceUnreadable)
	Section         string `json:"section"` // menu/list heading as printed; "" if none
	Description     string `json:"description"`
	Kind            string `json:"kind"` // product | service
	PriceUnreadable bool   `json:"price_unreadable"`
	LowConfidence   bool   `json:"low_confidence"`
	Duplicate       bool   `json:"duplicate"` // name matches the catalogue or an earlier candidate (case-insensitive)
}

// scanItem is the model's raw row (untrusted; every field is re-validated).
type scanItem struct {
	Name        string `json:"name"`
	Price       string `json:"price"`
	Section     string `json:"section"`
	Description string `json:"description"`
	Kind        string `json:"kind"`
}

// VisionSupported reports whether the active LLM can read images/PDFs — the
// HTTP layer 501s before accepting an upload when it can't.
func (s *Service) VisionSupported() bool {
	_, ok := s.provider.(llm.VisionProvider)
	return ok
}

// StartScan creates the async extract job for an uploaded batch of price-list
// files. Mirrors StartURL: acquire the workspace's single job slot, create a
// pending job, run the extraction in a goroutine (the blobs live only in its
// closure — never persisted). Poll via Get; commit via POST /api/products/bulk.
func (s *Service) StartScan(workspaceID string, blobs []llm.Blob) (Job, error) {
	vp, ok := s.provider.(llm.VisionProvider)
	if !ok {
		return Job{}, ErrScanUnsupported
	}
	if len(blobs) == 0 || len(blobs) > ScanMaxFiles {
		return Job{}, fmt.Errorf("%w: between 1 and %d files", ErrInvalidScan, ScanMaxFiles)
	}
	var held int64
	for _, b := range blobs {
		held += int64(len(b.Bytes))
	}
	// Reserve the process-wide memory budget BEFORE spawning the goroutine, so an
	// upload that would push total in-flight bytes over the cap is rejected up
	// front (503) instead of piling onto the shared instance.
	if !s.reserveScanBytes(held) {
		return Job{}, ErrScanBusy
	}
	if err := s.acquire(workspaceID); err != nil {
		s.releaseScanBytes(held)
		return Job{}, err
	}
	job, err := s.store.CreateImportJob(workspaceID, Job{
		WorkspaceID: workspaceID, Source: PlatformScan, Status: StatusPending,
	})
	if err != nil {
		s.release(workspaceID)
		s.releaseScanBytes(held)
		return Job{}, err
	}
	// job is passed by value so the caller's copy can't race the worker.
	go func(job Job) {
		defer safego.Recover(s.log, "price-list scan")
		s.runExtract(job, vp, blobs, held)
	}(job)
	return job, nil
}

// reserveScanBytes admits n bytes into the process-wide scan budget, returning
// false when that would exceed maxScanInFlightBytes.
func (s *Service) reserveScanBytes(n int64) bool {
	s.scanMu.Lock()
	defer s.scanMu.Unlock()
	if s.scanInFlight+n > maxScanInFlightBytes {
		return false
	}
	s.scanInFlight += n
	return true
}

func (s *Service) releaseScanBytes(n int64) {
	s.scanMu.Lock()
	s.scanInFlight -= n
	s.scanMu.Unlock()
}

// runExtract is the async extract phase: downscale → ONE batched vision call
// (one retry on malformed JSON) → deterministic mapping → preview_ready.
// held is the byte budget reserved in StartScan, released when this returns.
func (s *Service) runExtract(job Job, vp llm.VisionProvider, blobs []llm.Blob, held int64) {
	defer s.releaseScanBytes(held)
	defer s.release(job.WorkspaceID)
	s.jobSem <- struct{}{}
	defer func() { <-s.jobSem }()

	ctx, cancel := context.WithTimeout(context.Background(), scanTimeout)
	defer cancel()
	// Attribute the vision call's tokens/cost to this workspace in the AI log.
	ctx = obs.WithAIMeta(ctx, obs.AIMeta{Purpose: "catalogue_scan", WorkspaceID: job.WorkspaceID})

	job.Status = StatusFetching
	if err := s.store.UpdateImportJob(job); err != nil {
		s.log.Error("scan: mark fetching failed", "job", job.ID, "error", err)
		return
	}

	media := s.prepareScanMedia(blobs, &job)
	if len(media) == 0 {
		s.fail(job, errors.New("none of the uploaded files could be read — try a clearer photo or a PDF"))
		return
	}

	items, err := extractScanItems(ctx, vp, media)
	if err != nil {
		s.fail(job, err)
		return
	}

	existing := map[string]bool{}
	if names, err := s.store.CatalogueNames(job.WorkspaceID); err != nil {
		// The duplicate flag degrades gracefully — never fail a finished extraction.
		s.log.Warn("scan: catalogue names unavailable, duplicate flags limited to the batch", "job", job.ID, "error", err)
	} else {
		for _, n := range names {
			existing[strings.ToLower(strings.TrimSpace(n))] = true
		}
	}

	cands, truncated := mapScanItems(items, existing)
	if truncated {
		job.Warnings = append(job.Warnings, Warning{Code: WarnProductCap, Count: scanMaxItems,
			Message: fmt.Sprintf("more than %d items found — showing the first %d", scanMaxItems, scanMaxItems)})
	}
	if len(cands) == 0 {
		s.fail(job, errors.New("no products or services could be read from the upload — try a clearer photo"))
		return
	}

	job.Status = StatusPreviewReady
	job.Total = len(cands)
	job.Candidates = cands
	if err := s.store.UpdateImportJob(job); err != nil {
		s.log.Error("scan: store candidates failed", "job", job.ID, "error", err)
	}
}

// prepareScanMedia downscales image blobs to scanImageMaxDim JPEG before the
// base64 upload (webp isn't stdlib-decodable and PDFs aren't images — both pass
// through untouched, already size-capped by the handler). Decodes ride the
// process-wide decodeSem like every other importer decode. A file that fails to
// decode is skipped with a warning — never a hard job failure while other files
// remain. The bytes are held only in memory for this call.
func (s *Service) prepareScanMedia(blobs []llm.Blob, job *Job) []llm.Blob {
	out := make([]llm.Blob, 0, len(blobs))
	for i, b := range blobs {
		switch b.MIME {
		case "image/jpeg", "image/png":
			s.decodeSem <- struct{}{}
			data, mime, err := imgutil.ToJPEGBounded(b.Bytes, scanImageMaxDim)
			<-s.decodeSem
			if err != nil {
				job.Warnings = append(job.Warnings, Warning{Code: WarnScanFile,
					Message: fmt.Sprintf("file %d could not be read and was skipped", i+1)})
				continue
			}
			out = append(out, llm.Blob{MIME: mime, Bytes: data})
		default: // application/pdf, image/webp
			out = append(out, b)
		}
	}
	return out
}

// extractScanItems runs the ONE batched vision call, with exactly one retry
// when the response isn't the strict JSON shape.
func extractScanItems(ctx context.Context, vp llm.VisionProvider, media []llm.Blob) ([]scanItem, error) {
	raw, _, err := vp.GenerateJSONFromMedia(ctx, scanSystemPrompt, media, scanUserMessage)
	if err != nil {
		return nil, err
	}
	items, perr := parseScanJSON(raw)
	if perr == nil {
		return items, nil
	}
	raw, _, err = vp.GenerateJSONFromMedia(ctx, scanSystemPrompt, media, scanUserMessage)
	if err != nil {
		return nil, err
	}
	if items, perr = parseScanJSON(raw); perr != nil {
		return nil, errors.New("the AI could not read this upload — try a clearer photo, or add products manually")
	}
	return items, nil
}

// parseScanJSON parses the strict {"items":[...]} shape. Markdown fences are
// tolerated (cheap insurance — JSON mode shouldn't emit them); anything else
// malformed is an error so the caller can retry once.
func parseScanJSON(raw string) ([]scanItem, error) {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "```json")
	raw = strings.TrimPrefix(raw, "```")
	raw = strings.TrimSuffix(raw, "```")
	var out struct {
		Items []scanItem `json:"items"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(raw)), &out); err != nil {
		return nil, err
	}
	if out.Items == nil {
		return nil, errors.New(`missing "items"`)
	}
	return out.Items, nil
}

// mapScanItems turns raw model rows into reviewed candidates — all
// DETERMINISTIC code. Price safety: the model's price string is sanitized then
// checked with ParseMoney purely as a READABILITY gate; a string that doesn't
// parse to a positive amount becomes "" + price_unreadable (blank over guessed
// — a zero price is not a price). The surviving string is stored as printed,
// never reformatted and never converted to paise here.
func mapScanItems(items []scanItem, existingNames map[string]bool) (cands []ScanCandidate, truncated bool) {
	seen := map[string]bool{}
	for _, it := range items {
		name := sanitizeText(it.Name, MaxProductNameRunes)
		if name == "" {
			continue
		}
		if len(cands) >= scanMaxItems {
			truncated = true
			break
		}
		c := ScanCandidate{
			ID:          fmt.Sprintf("scan-%d", len(cands)+1),
			Name:        name,
			Section:     sanitizeText(it.Section, maxSectionRunes),
			Description: sanitizeText(it.Description, MaxProductDescRunes),
			Kind:        normalizeScanKind(it.Kind),
		}
		// PRICE SAFETY: never cap-truncate a price — a chopped string ("₹1,2…")
		// could still ParseMoney to a positive but WRONG number. Sanitize
		// uncapped, then it's readable ONLY if it's within the length bound AND
		// ParseMoney reads a positive amount; otherwise blank + flag (the owner
		// fills it) — one branch, never a partial number.
		price := sanitizeText(it.Price, 0)
		paise, err := ParseMoney(price)
		if err != nil || paise <= 0 || utf8.RuneCountInString(price) > MaxProductPriceRunes {
			c.PriceUnreadable = true // blank stays blank — the owner fills it
		} else {
			c.Price = price
		}
		// low_confidence = "double-check this row": no readable price, or a name
		// too short to be a real item (likely an OCR fragment).
		c.LowConfidence = c.PriceUnreadable || utf8.RuneCountInString(name) < 3

		key := strings.ToLower(name)
		c.Duplicate = existingNames[key] || seen[key]
		seen[key] = true
		cands = append(cands, c)
	}
	return cands, truncated
}

func normalizeScanKind(k string) string {
	if strings.EqualFold(strings.TrimSpace(k), "service") {
		return "service"
	}
	return "product"
}
