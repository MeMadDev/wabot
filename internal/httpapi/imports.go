package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/importer"
	"github.com/memaddev/wabot/internal/llm"
)

// Product import — "bring your store with you" (WEBSITE_V4_PLAN S1). All routes
// are workspace-scoped inside requireWorkspace; importing is a catalogue write
// and is deliberately UNGATED (matches products CRUD — entitlement gates live on
// go-live actions, not on trying the product).
//
//	POST /api/import            {url} JSON, or multipart CSV (field "file") → 202 job
//	POST /api/import/scan       multipart photos/screenshots/PDFs (field "files", ≤5) → 202 job (candidates at preview_ready)
//	GET  /api/import/{id}       status + progress + warnings (+preview/candidates when preview_ready)
//	POST /api/import/{id}/confirm  {selected_ids?, category_overrides?, bulk_category?, currency_decision?} → 202 job
//
// Abuse guardrails: per-workspace job-creation rate limit here, plus the
// service's own max-1-concurrent-job per workspace; every outbound fetch goes
// through the SSRF-contained SafeClient (internal/importer/safeclient.go).
var importCreateRL = newRateLimiter(6, 10*time.Minute) // job creations per workspace

// importScanRL bounds the scan endpoint separately: each accepted upload buys a
// Gemini vision call, so this is the LLM-cost backstop (like repSuggestRL).
var importScanRL = newRateLimiter(15, time.Minute) // per workspace

// maxConfirmBody caps the confirm request body. selected_ids can hold up to the
// per-job product cap (~2000 ids) plus category overrides, so 256KB is generous;
// it stops an unbounded body from exhausting memory before JSON decode.
const maxConfirmBody = 256 << 10

// createImport starts an import job from a store URL (JSON body) or an uploaded
// export CSV (multipart). Returns 202 with the job for polling.
func (s *Server) createImport(w http.ResponseWriter, r *http.Request) {
	if s.importsvc == nil {
		writeErr(w, http.StatusServiceUnavailable, errorString("imports require Postgres — set DATABASE_URL"))
		return
	}
	wsID := workspaceFromCtx(r.Context())
	if wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("no workspace"))
		return
	}
	if !importCreateRL.allow(wsID) {
		writeErr(w, http.StatusTooManyRequests, errors.New("too many imports started — try again in a few minutes"))
		return
	}

	var job importer.Job
	var err error
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		job, err = s.createImportFromCSV(w, r, wsID)
	} else {
		var body struct {
			URL string `json:"url"`
		}
		if derr := json.NewDecoder(r.Body).Decode(&body); derr != nil || strings.TrimSpace(body.URL) == "" {
			writeErr(w, http.StatusBadRequest, errors.New("url is required (or upload a CSV file)"))
			return
		}
		job, err = s.importsvc.StartURL(r.Context(), wsID, strings.TrimSpace(body.URL))
	}
	if err != nil {
		writeImportErr(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, job)
}

// createImportFromCSV reads the multipart upload (bounded) and hands it to the
// service. The CSV path lands directly in preview_ready.
func (s *Server) createImportFromCSV(w http.ResponseWriter, r *http.Request, wsID string) (importer.Job, error) {
	r.Body = http.MaxBytesReader(w, r.Body, importer.MaxCSVBytes+(1<<16))
	if err := r.ParseMultipartForm(importer.MaxCSVBytes); err != nil {
		return importer.Job{}, fmt.Errorf("%w: file too large or invalid (max 5MB)", importer.ErrInvalidCSV)
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		return importer.Job{}, fmt.Errorf("%w: missing file", importer.ErrInvalidCSV)
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, importer.MaxCSVBytes+1))
	if err != nil {
		return importer.Job{}, err
	}
	if len(data) > importer.MaxCSVBytes {
		return importer.Job{}, fmt.Errorf("%w: exceeds the 5MB limit", importer.ErrInvalidCSV)
	}
	return s.importsvc.StartCSV(wsID, data)
}

// createImportScan starts a catalogue scan from uploaded price-list photos/
// screenshots/PDFs (multipart field "files", repeatable). Returns 202 with the
// job; candidates appear on GET /api/import/{id} at preview_ready and the owner
// commits their FINAL edited rows via POST /api/products/bulk. Guardrails are
// enforced HERE server-side: rate limit, an in-flight byte-budget semaphore,
// body cap, file count, per-file + total size caps, and a content-SNIFFED MIME
// allowlist (the client's declared Content-Type is never trusted). Upload bytes
// are transient — held in memory, handed to the job goroutine, released when the
// job ends; multipart spillover to disk is removed, and the vision call's bodies
// are exempted from obs body capture.
func (s *Server) createImportScan(w http.ResponseWriter, r *http.Request) {
	if s.importsvc == nil {
		writeErr(w, http.StatusServiceUnavailable, errorString("imports require Postgres — set DATABASE_URL"))
		return
	}
	wsID := workspaceFromCtx(r.Context())
	if wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("no workspace"))
		return
	}
	if !s.importsvc.VisionSupported() {
		writeErr(w, http.StatusNotImplemented, errorString(importer.ErrScanUnsupported.Error()))
		return
	}
	if !importScanRL.allow(wsID) {
		writeErr(w, http.StatusTooManyRequests, errors.New("too many scans — try again in a minute"))
		return
	}
	if !s.reserveAI(w, wsID, bot.AIImportScan) {
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, importer.ScanMaxTotalBytes+(1<<16))
	// maxMemory == the total cap: the whole (already body-capped) upload is kept
	// in RAM, so nothing spills to $TMPDIR. RemoveAll is defense-in-depth against
	// any stray temp file, honouring "uploads never touch disk".
	if err := r.ParseMultipartForm(importer.ScanMaxTotalBytes); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("upload too large or invalid (max %dMB total)", importer.ScanMaxTotalBytes>>20))
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	files := r.MultipartForm.File["files"]
	if len(files) == 0 {
		writeErr(w, http.StatusBadRequest, errors.New(`attach at least one photo, screenshot, or PDF (multipart field "files")`))
		return
	}
	if len(files) > importer.ScanMaxFiles {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("at most %d files per scan", importer.ScanMaxFiles))
		return
	}

	blobs := make([]llm.Blob, 0, len(files))
	total := 0
	for i, fh := range files {
		f, err := fh.Open()
		if err != nil {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("file %d could not be read", i+1))
			return
		}
		data, err := io.ReadAll(io.LimitReader(f, importer.ScanMaxPDFBytes+1))
		f.Close()
		if err != nil {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("file %d could not be read", i+1))
			return
		}
		// MIME by content sniff — never the client header (a renamed .exe must not
		// reach the LLM; a real image with a wrong extension still works).
		mime := http.DetectContentType(data)
		var fileCap int
		switch mime {
		case "application/pdf":
			fileCap = importer.ScanMaxPDFBytes
		case "image/jpeg", "image/png", "image/webp":
			fileCap = importer.ScanMaxImageBytes
		default:
			writeErr(w, http.StatusBadRequest, fmt.Errorf("file %d is not a supported type — upload JPG, PNG, WEBP, or PDF", i+1))
			return
		}
		if len(data) > fileCap {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("file %d exceeds the %dMB limit", i+1, fileCap>>20))
			return
		}
		total += len(data)
		if total > importer.ScanMaxTotalBytes {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("upload exceeds the %dMB total limit", importer.ScanMaxTotalBytes>>20))
			return
		}
		blobs = append(blobs, llm.Blob{MIME: mime, Bytes: data})
	}

	job, err := s.importsvc.StartScan(wsID, blobs)
	if err != nil {
		writeImportErr(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, job)
}

// getImport returns job status/progress (+ the preview while awaiting confirm).
func (s *Server) getImport(w http.ResponseWriter, r *http.Request) {
	if s.importsvc == nil {
		writeErr(w, http.StatusServiceUnavailable, errorString("imports require Postgres — set DATABASE_URL"))
		return
	}
	wsID := workspaceFromCtx(r.Context())
	if wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("no workspace"))
		return
	}
	job, err := s.importsvc.Get(wsID, chi.URLParam(r, "id"))
	if err != nil {
		writeImportErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, job)
}

// confirmImport applies the preview decision and starts the import phase.
func (s *Server) confirmImport(w http.ResponseWriter, r *http.Request) {
	if s.importsvc == nil {
		writeErr(w, http.StatusServiceUnavailable, errorString("imports require Postgres — set DATABASE_URL"))
		return
	}
	wsID := workspaceFromCtx(r.Context())
	if wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("no workspace"))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxConfirmBody)
	var req importer.ConfirmRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	job, err := s.importsvc.Confirm(wsID, chi.URLParam(r, "id"), req)
	if err != nil {
		writeImportErr(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, job)
}

// writeImportErr maps the importer's sentinel errors onto HTTP statuses.
func writeImportErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, importer.ErrJobNotFound):
		writeErr(w, http.StatusNotFound, err)
	case errors.Is(err, importer.ErrScanUnsupported):
		writeErr(w, http.StatusNotImplemented, errorString(importer.ErrScanUnsupported.Error()))
	case errors.Is(err, importer.ErrScanBusy):
		writeErr(w, http.StatusServiceUnavailable, errorString(importer.ErrScanBusy.Error()))
	case errors.Is(err, importer.ErrInvalidURL), errors.Is(err, importer.ErrInvalidCSV),
		errors.Is(err, importer.ErrInvalidScan), errors.Is(err, importer.ErrNothingSelected):
		writeErr(w, http.StatusBadRequest, err)
	case errors.Is(err, importer.ErrUnsupportedPlatform):
		writeErr(w, http.StatusUnprocessableEntity, err)
	case errors.Is(err, importer.ErrJobRunning), errors.Is(err, importer.ErrNotPreviewReady):
		writeErr(w, http.StatusConflict, err)
	case errors.Is(err, importer.ErrCurrencyDecision):
		writeJSON(w, http.StatusConflict, map[string]string{
			"error": err.Error(),
			"code":  importer.WarnCurrency, // the UI keys the currency dialog off this
		})
	default:
		writeErr(w, http.StatusBadGateway, err)
	}
}
