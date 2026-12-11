package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/importer"
)

// POST /api/products/bulk — insert N owner-FINAL products into the workspace
// catalogue in one call. This is the catalogue-scan review's commit ("add these
// to my catalogue"), deliberately writing through the SAME store path as a
// manual single add (bot.ProductStore.SaveProductInWorkspace) so a scanned
// product is byte-identical to a hand-typed one: price stays the owner's
// display STRING (never converted to paise here), no provenance columns, same
// defaults. NOT the price book (products.go) and NOT the import upsert
// (paise-based, provenance-keyed) — see the scan pipeline note in
// internal/importer/scan.go.
//
// Validation is ALL-OR-NOTHING: any invalid row rejects the whole batch with
// per-row errors — no partial silent drops. Auth: requireWorkspace (admin.go).

// bulkProductsRL throttles the batch commit per workspace (scan-review commits
// aren't frequent; this bounds abuse of the multi-write path).
var bulkProductsRL = newRateLimiter(20, time.Minute)

const (
	maxBulkProducts = 200
	// maxBulkBody: 200 rows × (1000-rune description + short fields) sits well
	// under 1MB; the cap stops an unbounded body before JSON decode.
	maxBulkBody = 1 << 20
)

// Per-field caps are single-sourced from importer so this write path and the
// scan mapper (internal/importer/scan.go mapScanItems) can't drift.
const (
	maxBulkNameRunes        = importer.MaxProductNameRunes
	maxBulkPriceRunes       = importer.MaxProductPriceRunes
	maxBulkCategoryRunes    = importer.MaxProductCategoryRunes
	maxBulkDescriptionRunes = importer.MaxProductDescRunes
)

// maxAINotesRunes caps the private ai_notes field on BOTH product write paths
// (single-save in admin.go and bulk here), matching the editor's "/600" counter.
// It is fed to the AI prompt (trimmed further there), never shown to a customer.
const maxAINotesRunes = 600

// maxUnitRunes caps the optional pricing unit ("per night") on both write paths.
const maxUnitRunes = 30

// bulkRowError pinpoints one invalid row for the review UI.
type bulkRowError struct {
	Index int    `json:"index"` // position in the submitted products array
	Error string `json:"error"`
}

func (s *Server) bulkSaveProducts(w http.ResponseWriter, r *http.Request) {
	ps, ok := s.store.(bot.ProductStore)
	if !ok {
		writeErr(w, http.StatusNotImplemented, errorString("products require postgres"))
		return
	}
	wsID := workspaceFromCtx(r.Context())
	if wsID == "" {
		writeErr(w, http.StatusBadRequest, errors.New("no workspace"))
		return
	}
	if !bulkProductsRL.allow(wsID) {
		writeErr(w, http.StatusTooManyRequests, errors.New("too many product batches — try again in a minute"))
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxBulkBody)
	var body struct {
		Products []bot.Product `json:"products"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if len(body.Products) == 0 {
		writeErr(w, http.StatusBadRequest, errors.New("no products to add"))
		return
	}
	if len(body.Products) > maxBulkProducts {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("at most %d products per batch", maxBulkProducts))
		return
	}

	// Sanitize + normalize every row, THEN validate — write nothing until the
	// whole batch is clean (all-or-nothing). Sanitizing here (not only at scan
	// ingest) is defense-in-depth: a hand-crafted bulk POST can't stash markup in
	// a stored field that a future unescaped render might execute.
	var rowErrs []bulkRowError
	for i := range body.Products {
		p := &body.Products[i]
		p.ID = 0 // bulk is insert-only — an id here must not update another row
		// Only the connector sync (connections.go) sets the external identity.
		p.ExternalSource, p.ExternalID = "", ""
		p.Name = stripUnsafeField(p.Name)
		p.Price = stripUnsafeField(p.Price)
		p.Category = stripUnsafeField(p.Category)
		p.Description = stripUnsafeField(p.Description)
		p.AINotes = stripUnsafeField(p.AINotes)
		p.Unit = stripUnsafeField(p.Unit)
		p.Kind = bot.NormalizeKind(p.Kind)
		p.Active = true
		if msg := validateBulkRow(*p); msg != "" {
			rowErrs = append(rowErrs, bulkRowError{Index: i, Error: msg})
		}
	}
	if len(rowErrs) > 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": "some rows are invalid — fix them and retry",
			"rows":  rowErrs,
		})
		return
	}

	saved := make([]bot.Product, 0, len(body.Products))
	for _, p := range body.Products {
		sp, err := ps.SaveProductInWorkspace(wsID, modeFromCtx(r.Context()), p)
		if err != nil {
			// Infra failure mid-batch (validation already passed). The client reads
			// only `error` on a non-2xx, so the progress lives IN the message (the
			// count that landed) — no unreachable fields.
			s.log.Error("bulk product save failed", "ws", wsID, "saved", len(saved), "error", err)
			writeErr(w, http.StatusInternalServerError,
				errorString(fmt.Sprintf("saving failed after adding %d of %d products — the rest were not saved", len(saved), len(body.Products))))
			return
		}
		saved = append(saved, sp)
	}
	writeJSON(w, http.StatusOK, map[string]any{"products": saved, "count": len(saved)})
}

// stripUnsafeField removes angle brackets and control characters (keeping tab/
// newline for multi-line descriptions) and trims surrounding whitespace. A
// legitimate name/price/category/description carries none of these, so it never
// alters real content — in particular it can NEVER change a price into a
// different number (no fabrication risk); it only closes a stored-XSS vector.
func stripUnsafeField(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '<' || r == '>' || (r < 0x20 && r != '\t' && r != '\n') {
			return -1
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}

// validateBulkRow returns "" when the row is acceptable, else the reason.
// Price is an OPTIONAL free-form display string (same contract as a manual
// add — "From ₹2500" is valid), only bounded in length; it is never parsed or
// converted here.
func validateBulkRow(p bot.Product) string {
	switch {
	case p.Name == "":
		return "name is required"
	case utf8.RuneCountInString(p.Name) > maxBulkNameRunes:
		return fmt.Sprintf("name is too long (max %d characters)", maxBulkNameRunes)
	case utf8.RuneCountInString(p.Price) > maxBulkPriceRunes:
		return fmt.Sprintf("price is too long (max %d characters)", maxBulkPriceRunes)
	case utf8.RuneCountInString(p.Category) > maxBulkCategoryRunes:
		return fmt.Sprintf("category is too long (max %d characters)", maxBulkCategoryRunes)
	case utf8.RuneCountInString(p.Description) > maxBulkDescriptionRunes:
		return fmt.Sprintf("description is too long (max %d characters)", maxBulkDescriptionRunes)
	// ai_notes shares one cap with the single-save path (scan/import leave it empty in v1).
	case utf8.RuneCountInString(p.AINotes) > maxAINotesRunes:
		return fmt.Sprintf("AI notes are too long (max %d characters)", maxAINotesRunes)
	case utf8.RuneCountInString(p.Unit) > maxUnitRunes:
		return fmt.Sprintf("unit is too long (max %d characters)", maxUnitRunes)
	}
	return ""
}
