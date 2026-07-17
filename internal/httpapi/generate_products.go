package httpapi

import (
	"fmt"
	"strings"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/importer"
)

// logoImageThreshold: when this many mapped products share an IDENTICAL image
// URL, it is the store's logo/placeholder scraped onto every card, not a product
// photo (live-confirmed: one real store gave all 24 products its logo) — drop it
// from every row rather than import a catalogue of logos.
const logoImageThreshold = 3

// generateBotResp is the FROZEN /api/bots/generate contract (products-singleton):
// the draft config marshals flat; extracted products never ride the config — the
// Products page owns all catalogue writes, so they land in an import-preview job
// the UI hands to the review flow.
type generateBotResp struct {
	bot.BotConfig
	FoundProducts *foundProducts `json:"found_products,omitempty"`
}

// foundProducts points the UI at the seeded import-review job.
type foundProducts struct {
	JobID string   `json:"job_id"`
	Count int      `json:"count"`
	Names []string `json:"names"` // first 5
}

// buildGenerateResp wraps a generated config in the response envelope: found
// products are mapped and seeded as an import preview (found_products omitted on
// any failure — generation never fails because of the offer), and the config's
// products are ALWAYS stripped so no caller can treat them as a write path.
func (s *Server) buildGenerateResp(wsID, sourceURL string, cfg bot.BotConfig) generateBotResp {
	resp := generateBotResp{BotConfig: cfg}
	resp.Products = nil
	if len(cfg.Products) == 0 || s.importsvc == nil || wsID == "" {
		return resp
	}
	// ND2: a content site maps to no real products — offer nothing, no warning.
	rows := mapGeneratedProducts(cfg.Products)
	if len(rows) == 0 {
		return resp
	}
	job, err := s.importsvc.SeedPreview(wsID, sourceURL, rows)
	if err != nil {
		s.log.Warn("bot generate: seeding the import preview failed", "workspace", wsID, "error", err)
		return resp
	}
	fp := &foundProducts{JobID: job.ID, Count: job.Total, Names: make([]string, 0, 5)}
	for i := 0; i < len(job.Preview) && i < 5; i++ {
		fp.Names = append(fp.Names, job.Preview[i].Name)
	}
	resp.FoundProducts = fp
	return resp
}

// mapGeneratedProducts converts the products the bot-generation LLM extracted
// from a business site into the importer's intermediate rows. Money is parsed by
// the deterministic importer.ParseMoney — NEVER an LLM; a ₹-less price string
// leaves the currency undetected so the import's currency gate blocks confirm
// until the owner decides. Kind is left empty (defaults to product).
func mapGeneratedProducts(prods []bot.Product) []importer.ImportedProduct {
	rows := make([]importer.ImportedProduct, 0, len(prods))
	usedKeys := make(map[string]bool, len(prods))
	commerce := false // ND2: at least one genuine commerce signal in the batch
	for _, p := range prods {
		name := strings.TrimSpace(p.Name)
		if name == "" {
			continue
		}
		row := importer.ImportedProduct{
			Name:        name,
			Description: p.Description,
			Category:    p.Category,
		}
		if price := strings.TrimSpace(p.Price); price != "" {
			if paise, err := importer.ParseMoney(price); err == nil && paise > 0 {
				row.PricePaise = paise
				commerce = true
			} else {
				row.Warnings = append(row.Warnings, importer.Warning{Code: importer.WarnPrice,
					Message: fmt.Sprintf("could not read price %q — imports as price-on-request", importer.SanitizeLabel(price))})
			}
			if strings.Contains(price, "₹") {
				row.Currency = "INR"
			}
		}
		if img := strings.TrimSpace(p.ImageURL); strings.HasPrefix(strings.ToLower(img), "https://") {
			row.ImageURLs = []string{img}
		}
		// ND1: LLM extractions routinely give every product the SAME buy_url (the
		// homepage). One shared provenance key collapses the whole catalogue to one
		// row on upsert (23 lost, imported still reports the full count), so the key
		// is de-duplicated within the batch: a repeated buy_url falls back to the
		// name slug, then a numeric suffix — every row keeps a DISTINCT key.
		buy := strings.TrimSpace(p.BuyURL)
		if buy != "" {
			row.SourceURL = buy
			commerce = true
		}
		row.SourceID = uniqueSourceID(usedKeys, buy, bot.Slugify(name), name)
		rows = append(rows, row)
	}
	// ND2: a content site (a blog) yields nav/section links as "products" — every
	// row priceless and with no product buy_url. Offer nothing rather than junk; a
	// single price or real buy_url anywhere means offer the batch normally.
	if !commerce {
		return nil
	}
	stripSharedImage(rows)
	return rows
}

// uniqueSourceID returns a re-import key not yet used in the batch: the preferred
// candidates (buy_url, then the name slug, then the raw name) in order, else the
// first non-empty candidate suffixed -2, -3, … Records the chosen key in used.
func uniqueSourceID(used map[string]bool, candidates ...string) string {
	base := ""
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if base == "" {
			base = c
		}
		if !used[c] {
			used[c] = true
			return c
		}
	}
	for n := 2; ; n++ {
		cand := fmt.Sprintf("%s-%d", base, n)
		if !used[cand] {
			used[cand] = true
			return cand
		}
	}
}

// stripSharedImage removes any image URL that logoImageThreshold+ rows share.
func stripSharedImage(rows []importer.ImportedProduct) {
	seen := make(map[string]int, len(rows))
	for _, r := range rows {
		for _, u := range r.ImageURLs {
			seen[u]++
		}
	}
	for i := range rows {
		kept := rows[i].ImageURLs[:0]
		for _, u := range rows[i].ImageURLs {
			if seen[u] < logoImageThreshold {
				kept = append(kept, u)
			}
		}
		if len(kept) == 0 {
			rows[i].ImageURLs = nil
		} else {
			rows[i].ImageURLs = kept
		}
	}
}
