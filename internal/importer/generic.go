package importer

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/memaddev/wabot/internal/llm"
)

// Generic import cascade (research §4.8): for any site (and for Wix/Dukaan, which
// have no public product API). Per discovered product page the extractor tries,
// in order: (1) JSON-LD Product (deterministic), (2) OpenGraph product:price meta
// (deterministic), (3) ONLY if both fail, Gemini extraction of the page text.
// Money is ALWAYS deterministic — ParseMoney runs on whatever string the tier
// yields, even the AI's, so a price is never a hallucinated number. Every fetch
// (discovery, page, image) goes through the SafeClient; all fetched URLs are
// host-locked to the origin (SSRF defense — a hostile sitemap/page cannot pivot
// the crawl to another host).

// classifyGeneric fetches the homepage ONCE and decides Wix / Dukaan / generic /
// unsupported from platform fingerprints + product signals. Cheap enough for the
// synchronous detect step (one request). Wix/Dukaan are labels for provenance —
// all three are fetched by the same generic crawler.
func classifyGeneric(ctx context.Context, c *SafeClient, origin string) Platform {
	status, body, _, err := c.Get(ctx, origin, browserUA)
	if err != nil || status != 200 {
		return PlatformUnknown
	}
	html := string(body)
	low := strings.ToLower(html)
	switch {
	case strings.Contains(low, "wixstatic.com"):
		return PlatformWix
	case strings.Contains(low, "dukaan.b-cdn.net"), strings.Contains(low, "mydukaan.io"):
		return PlatformDukaan
	case hasProductSignal(html):
		return PlatformGeneric
	}
	return PlatformUnknown
}

// hasProductSignal reports whether a homepage looks like a store: an OG product
// price, a JSON-LD Product, or at least one product-shaped link. Keeps the
// generic path from crawling arbitrary non-commerce sites.
func hasProductSignal(html string) bool {
	meta := parseMetaTags(html)
	if firstNonEmpty(meta["product:price:amount"], meta["og:price:amount"]) != "" {
		return true
	}
	if _, ok := extractJSONLDProduct(html); ok {
		return true
	}
	return productURLPattern.MatchString(html)
}

// maxAIExtractions caps how many pages a single job may hand to Gemini (tier 3),
// well below maxGenericProducts (150). A hostile site with NO structured data on
// ANY page could otherwise burn the Gemini quota one call per page; past the cap
// we stop AI-extracting and skip the rest with a warning. Deterministic tiers 1–2
// (JSON-LD/OG) remain uncapped — they cost no tokens.
const maxAIExtractions = 25

// genericFetcher crawls a site's product pages through the SafeClient and
// extracts each via the JSON-LD → OG → Gemini cascade.
type genericFetcher struct {
	client   *SafeClient
	origin   string
	interval time.Duration
	provider llm.Provider // optional — nil disables the AI tier (tiers 1–2 still run)
	onPage   func(page int)
	aiUsed   int  // tier-3 (Gemini) extractions spent this job — capped at maxAIExtractions
	aiCapped bool // set once the AI budget is exhausted (surfaces a preview warning)
}

// fetchAll discovers product URLs then extracts each. Returns normalized
// products + the detected currency + warnings. Errors only when discovery finds
// nothing (→ the CSV-fallback message).
func (f *genericFetcher) fetchAll(ctx context.Context) ([]ImportedProduct, string, []Warning, error) {
	urls := discoverProductURLs(ctx, f.client, f.origin)
	if len(urls) == 0 {
		return nil, "", nil, fmt.Errorf("couldn't find product pages to import at that address — upload your export CSV instead")
	}

	var out []ImportedProduct
	var warnings []Warning
	currency := ""
	skipped := 0
	for i, u := range urls {
		if i > 0 && f.interval > 0 {
			select {
			case <-time.After(f.interval):
			case <-ctx.Done():
				warnings = append(warnings, Warning{Code: WarnPartial, Message: "import stopped early — imported what was reached"})
				return out, currency, warnings, nil
			}
		}
		p, ok := f.fetchOne(ctx, u)
		if !ok {
			skipped++
			continue
		}
		if currency == "" {
			currency = p.Currency
		}
		out = append(out, p)
		if f.onPage != nil {
			f.onPage(i + 1)
		}
		if len(out) >= maxGenericProducts {
			break
		}
	}
	if skipped > 0 {
		warnings = append(warnings, Warning{Code: WarnExtraction, Count: skipped,
			Message: fmt.Sprintf("%d page(s) had no readable product and were skipped", skipped)})
	}
	if f.aiCapped {
		warnings = append(warnings, Warning{Code: WarnPartial,
			Message: fmt.Sprintf("stopped AI extraction after %d pages — pages without structured data beyond that were skipped", maxAIExtractions)})
	}
	if len(out) == 0 {
		return nil, "", nil, fmt.Errorf("couldn't read product details from that store — upload your export CSV instead")
	}
	return out, currency, warnings, nil
}

// fetchOne fetches and extracts a single product page through the cascade.
func (f *genericFetcher) fetchOne(ctx context.Context, pageURL string) (ImportedProduct, bool) {
	status, body, _, err := f.client.Get(ctx, pageURL, browserUA)
	if err != nil || status != 200 {
		return ImportedProduct{}, false
	}
	html := string(body)

	// Tier 1 — JSON-LD (deterministic).
	if ex, ok := extractJSONLDProduct(html); ok {
		return normalizeExtracted(pageURL, ex, false), true
	}
	// Tier 2 — OpenGraph product meta (deterministic).
	if ex, ok := extractOGProduct(parseMetaTags(html)); ok {
		return normalizeExtracted(pageURL, ex, false), true
	}
	// Tier 3 — Gemini extraction (ONLY when structured data is absent), capped per
	// job so a no-structured-data site can't burn the quota. Money is still parsed
	// deterministically from whatever string the model returns.
	if f.provider != nil {
		if f.aiUsed >= maxAIExtractions {
			f.aiCapped = true
			return ImportedProduct{}, false
		}
		f.aiUsed++ // count the ATTEMPT — each call costs tokens regardless of outcome
		if ex, ok := f.extractWithAI(ctx, html); ok {
			return normalizeExtracted(pageURL, ex, true), true
		}
	}
	return ImportedProduct{}, false
}

// --- OpenGraph tier ---

var reMetaTag = regexp.MustCompile(`(?is)<meta\s+[^>]*?>`)
var reMetaAttr = regexp.MustCompile(`(?is)([a-zA-Z_][\w:-]*)\s*=\s*["']([^"']*)["']`)

// parseMetaTags collects <meta property|name=… content=…> pairs (first value
// wins), tolerant of attribute order. Keys are lower-cased.
func parseMetaTags(html string) map[string]string {
	out := map[string]string{}
	for _, tag := range reMetaTag.FindAllString(html, 500) {
		attrs := map[string]string{}
		for _, m := range reMetaAttr.FindAllStringSubmatch(tag, -1) {
			attrs[strings.ToLower(m[1])] = m[2]
		}
		key := attrs["property"]
		if key == "" {
			key = attrs["name"]
		}
		if key = strings.ToLower(key); key != "" {
			if _, exists := out[key]; !exists {
				out[key] = attrs["content"]
			}
		}
	}
	return out
}

// extractOGProduct builds a product from OG/product meta. It requires a price
// (product:price:amount / og:price:amount) — a title alone is on every page and
// is not a product signal, so a price-less page falls through to the AI tier.
func extractOGProduct(meta map[string]string) (extracted, bool) {
	price := firstNonEmpty(meta["product:price:amount"], meta["og:price:amount"])
	if strings.TrimSpace(price) == "" {
		return extracted{}, false
	}
	ex := extracted{
		Name:        firstNonEmpty(meta["og:title"], meta["twitter:title"]),
		Description: firstNonEmpty(meta["og:description"], meta["description"]),
		PriceRaw:    price,
		Currency:    firstNonEmpty(meta["product:price:currency"], meta["og:price:currency"]),
	}
	if img := firstNonEmpty(meta["og:image"], meta["og:image:secure_url"], meta["twitter:image"]); img != "" {
		ex.Images = []string{img}
	}
	if strings.TrimSpace(ex.Name) == "" {
		return extracted{}, false
	}
	return ex, true
}

// --- Gemini tier ---

const genericExtractPrompt = `You extract ONE product's fields from the text of an e-commerce product page.
Return STRICT JSON: {"name":"","price":"","currency":"","description":"","category":"","image_url":""}
Rules:
- price = the numeric SELLING price exactly as shown (digits, may include a currency symbol/commas); "" if none is visible.
- currency = the 3-letter ISO code (INR, USD, …) if visible, else "".
- description = a short plain-text product description, max 400 characters.
- category = a short product category if clear, else "".
- image_url = the main product image URL if one is clearly present, else "".
- If this is NOT a product page, return {"name":""}.
No prose, no extra keys.`

const maxAITextRunes = 6000 // page text handed to the model (token frugality — TOKENS.md)

// extractWithAI runs the LLM extraction on the page's visible text. It NEVER
// trusts the model's price as a number — the returned price string is re-parsed
// by ParseMoney downstream (deterministic money rule).
func (f *genericFetcher) extractWithAI(ctx context.Context, html string) (extracted, bool) {
	text := pageText(html, maxAITextRunes)
	if strings.TrimSpace(text) == "" {
		return extracted{}, false
	}
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	raw, _, err := f.provider.GenerateJSON(cctx, genericExtractPrompt, nil, text)
	if err != nil {
		return extracted{}, false
	}
	var got struct {
		Name        string `json:"name"`
		Price       string `json:"price"`
		Currency    string `json:"currency"`
		Description string `json:"description"`
		Category    string `json:"category"`
		ImageURL    string `json:"image_url"`
	}
	if json.Unmarshal([]byte(raw), &got) != nil || strings.TrimSpace(got.Name) == "" {
		return extracted{}, false
	}
	ex := extracted{
		Name:        got.Name,
		Description: got.Description,
		Category:    got.Category,
		PriceRaw:    got.Price,
		Currency:    got.Currency,
	}
	if got.ImageURL != "" {
		ex.Images = []string{got.ImageURL}
	}
	return ex, true
}

// reScriptStyle strips non-content blocks so the AI/text extraction never sees
// JS/CSS source (which would waste tokens and leak code into the prompt).
var reScriptStyle = []*regexp.Regexp{
	regexp.MustCompile(`(?is)<script[^>]*>.*?</script>`),
	regexp.MustCompile(`(?is)<style[^>]*>.*?</style>`),
	regexp.MustCompile(`(?is)<noscript[^>]*>.*?</noscript>`),
	regexp.MustCompile(`(?is)<svg[^>]*>.*?</svg>`),
}

// pageText reduces an HTML page to capped visible text (HTMLToText also drops
// residual angle brackets, so the model input carries no markup).
func pageText(html string, capRunes int) string {
	for _, re := range reScriptStyle {
		html = re.ReplaceAllString(html, " ")
	}
	text, _ := HTMLToText(html, capRunes)
	return text
}

// --- shared normalize ---

// normalizeExtracted maps an extracted record (from ANY tier) into the pipeline's
// intermediate struct with all the same ingest sanitization as the other sources:
// name/category through sanitizeText, description through HTMLToText, money through
// ParseMoney (deterministic), URLs through sanitizeURL. aiUsed adds a "verify"
// warning so the owner double-checks AI-sourced rows in the preview.
func normalizeExtracted(pageURL string, ex extracted, aiUsed bool) ImportedProduct {
	p := ImportedProduct{
		Name:      sanitizeText(ex.Name, maxNameRunes),
		Category:  sanitizeText(ex.Category, maxCategoryRunes),
		Kind:      "product",
		SourceURL: sanitizeURL(pageURL),
		Currency:  strings.ToUpper(strings.TrimSpace(ex.Currency)),
	}
	// Stable re-import key: the SKU if present, else the page URL.
	if sku := sanitizeText(ex.SKU, maxCategoryRunes); sku != "" {
		p.SourceID = sku
	} else {
		p.SourceID = sanitizeURL(pageURL)
	}
	desc, truncated := HTMLToText(ex.Description, descriptionCapRunes)
	p.Description = desc
	if truncated {
		p.Warnings = append(p.Warnings, Warning{Code: WarnTruncated, Message: "description shortened to fit the catalogue"})
	}
	if paise, err := ParseMoney(ex.PriceRaw); err == nil && paise > 0 {
		p.PricePaise = paise
	} else if strings.TrimSpace(ex.PriceRaw) != "" {
		p.Warnings = append(p.Warnings, Warning{Code: WarnPrice, Message: fmt.Sprintf("could not read price %q — imports as price-on-request", ex.PriceRaw)})
	}
	for _, src := range ex.Images {
		if len(p.ImageURLs) >= maxImagesPerProduct {
			break
		}
		if u := sanitizeURL(src); u != "" {
			p.ImageURLs = append(p.ImageURLs, u)
		}
	}
	if aiUsed {
		p.Warnings = append(p.Warnings, Warning{Code: WarnAIExtracted, Message: "details read by AI (no structured data on the page) — please verify"})
	}
	return p
}

// firstNonEmpty returns the first non-blank string.
func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
