package importer

import (
	"errors"
	"fmt"
)

// SeedPreview lands externally-mapped rows (the bot-generation extract) directly
// in a preview_ready job, so found products enter the catalogue ONLY through the
// same review → confirm → import surface every other source uses. Nothing runs
// after this call — no fetch, no goroutine, no LLM enhancement — so the
// workspace's single job slot is NOT acquired here; Confirm re-acquires it and
// 409s if another job is mid-flight.
//
// Rows are sanitized at ingest exactly like fetched sources: they originate from
// an LLM reading an arbitrary website, which is as untrusted as the site itself
// (names/categories later render into storefront JSON-LD — see sanitizeText).
func (s *Service) SeedPreview(workspaceID, sourceURL string, products []ImportedProduct) (Job, error) {
	rows := make([]ImportedProduct, 0, len(products))
	for _, p := range products {
		if p = sanitizeSeedRow(p); p.Name != "" {
			rows = append(rows, p)
		}
	}
	if len(rows) == 0 {
		return Job{}, errors.New("no products to preview")
	}

	var warnings []Warning
	if len(rows) > maxProducts {
		rows = rows[:maxProducts]
		warnings = append(warnings, Warning{Code: WarnProductCap, Count: maxProducts,
			Message: fmt.Sprintf("catalogue capped at %d products", maxProducts)})
	}
	// Currency gate (research §7 risk 2): only PRICED rows carry currency risk —
	// a row without a parsed price imports as price-on-request, so it cannot vote
	// the job into the undetected bucket.
	currency := "INR"
	for _, p := range rows {
		if p.PricePaise > 0 && p.Currency != "INR" {
			currency = ""
			break
		}
	}
	if w, ok := currencyWarning(currency); ok {
		warnings = append(warnings, w)
	}

	// preview_ready from birth: the job never counts as active (pending/fetching/
	// importing), so an abandoned preview can't lock the workspace's job slot.
	job, err := s.store.CreateImportJob(workspaceID, Job{
		WorkspaceID: workspaceID, Source: PlatformBotGen,
		SourceURL: sanitizeURL(sourceURL), Status: StatusPreviewReady,
	})
	if err != nil {
		return Job{}, err
	}
	job.Total = len(rows)
	job.Warnings = warnings
	job.Preview = rows
	if err := s.store.UpdateImportJob(job); err != nil {
		return Job{}, err
	}
	return job, nil
}

// sanitizeSeedRow applies the pipeline's standard ingest sanitization to one
// externally-built row (mirrors normalizeExtracted for fetched pages). A row
// whose name sanitizes to "" is dropped by the caller.
func sanitizeSeedRow(p ImportedProduct) ImportedProduct {
	p.Name = sanitizeText(p.Name, maxNameRunes)
	if p.Name == "" {
		return p
	}
	p.Category = sanitizeText(p.Category, maxCategoryRunes)
	desc, truncated := HTMLToText(p.Description, descriptionCapRunes)
	p.Description = desc
	if truncated {
		p.Warnings = append(p.Warnings, Warning{Code: WarnTruncated, Message: "description shortened to fit the catalogue"})
	}
	imgs := p.ImageURLs
	p.ImageURLs = nil
	for _, src := range imgs {
		if len(p.ImageURLs) >= maxImagesPerProduct {
			break
		}
		if u := sanitizeURL(src); u != "" {
			p.ImageURLs = append(p.ImageURLs, u)
		}
	}
	p.SourceID = sanitizeText(p.SourceID, maxURLLen)
	p.SourceURL = sanitizeURL(p.SourceURL)
	return p
}
