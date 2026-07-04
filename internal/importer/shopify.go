package importer

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Shopify URL import — the verified-trivial path (research §2/§4.1): the public,
// zero-auth /products.json endpoint, paginated ?limit=250&page=N until an empty
// page. Money/variants/images map per research §6.

const (
	shopifyPageLimit = 250 // endpoint max
	maxPages         = 25  // hard cap (research pipeline design)
	maxProducts      = 2000
	politeInterval   = 500 * time.Millisecond // ≤2 req/s
)

// Wire types for /products.json (field inventory verified live, research §2).
type shopifyProduct struct {
	ID          int64            `json:"id"`
	Title       string           `json:"title"`
	Handle      string           `json:"handle"`
	BodyHTML    string           `json:"body_html"`
	ProductType string           `json:"product_type"`
	Tags        json.RawMessage  `json:"tags"` // array on products.json; string on some surfaces
	Variants    []shopifyVariant `json:"variants"`
	Images      []shopifyImage   `json:"images"`
	Options     []shopifyOption  `json:"options"`
}

type shopifyVariant struct {
	Title          string  `json:"title"`
	Option1        *string `json:"option1"`
	Option2        *string `json:"option2"`
	Option3        *string `json:"option3"`
	Price          string  `json:"price"`
	CompareAtPrice *string `json:"compare_at_price"`
	Available      bool    `json:"available"`
}

type shopifyImage struct {
	Src      string `json:"src"`
	Position int    `json:"position"`
}

type shopifyOption struct {
	Name     string   `json:"name"`
	Position int      `json:"position"`
	Values   []string `json:"values"`
}

// shopifyFetcher paginates a store's catalogue politely through the SafeClient.
type shopifyFetcher struct {
	client   *SafeClient
	origin   string
	interval time.Duration  // politeness gap between pages (0 in tests)
	onPage   func(page int) // checkpoint callback (may be nil)
}

// fetchAll pulls every page until empty, capped at maxPages/maxProducts. It
// starts with the honest UA and downgrades to a browser UA for the whole run
// after one challenge/non-JSON response (research §7 risk 1).
func (f *shopifyFetcher) fetchAll(ctx context.Context) ([]shopifyProduct, []Warning, error) {
	var all []shopifyProduct
	var warnings []Warning
	ua := importerUA
	for page := 1; page <= maxPages; page++ {
		if page > 1 && f.interval > 0 {
			select {
			case <-time.After(f.interval):
			case <-ctx.Done():
				return nil, nil, ctx.Err()
			}
		}
		prods, ok := fetchProductsPage(ctx, f.client, f.origin, shopifyPageLimit, page, ua)
		if !ok && ua == importerUA {
			ua = browserUA // one retry with a browser UA, then stick with it
			prods, ok = fetchProductsPage(ctx, f.client, f.origin, shopifyPageLimit, page, ua)
		}
		if !ok {
			if page == 1 {
				return nil, nil, fmt.Errorf("could not read the store's product feed (it may be password-protected or behind a bot wall) — upload your export CSV instead")
			}
			// Mid-run failure: keep what we have, warn.
			warnings = append(warnings, Warning{Code: WarnProductCap,
				Message: fmt.Sprintf("stopped at page %d — the store stopped responding; imported what was fetched", page)})
			break
		}
		if len(prods) == 0 {
			break // empty page = done (verified behavior)
		}
		all = append(all, prods...)
		if f.onPage != nil {
			f.onPage(page)
		}
		if len(all) >= maxProducts {
			all = all[:maxProducts]
			warnings = append(warnings, Warning{Code: WarnProductCap, Count: maxProducts,
				Message: fmt.Sprintf("catalogue capped at %d products", maxProducts)})
			break
		}
		if len(prods) < shopifyPageLimit {
			break // short page = last page
		}
	}
	return all, warnings, nil
}

// normalizeShopify maps one Shopify product into the intermediate struct
// (research §6 field mapping). Deterministic; per-row issues become warnings.
func normalizeShopify(origin string, sp shopifyProduct) ImportedProduct {
	// name/category are sanitized (HTML/angle brackets/control chars stripped,
	// length-capped) — they render into the storefront JSON-LD, so untrusted
	// source text must never carry markup through (stored-XSS defense at ingest).
	p := ImportedProduct{
		Name:     sanitizeText(sp.Title, maxNameRunes),
		Category: sanitizeText(sp.ProductType, maxCategoryRunes),
		Kind:     "product",
		SourceID: strconv.FormatInt(sp.ID, 10),
	}
	if sp.Handle != "" {
		p.SourceURL = origin + "/products/" + sp.Handle
	}
	if p.SourceID == "0" { // defensive: no id → fall back to the handle
		p.SourceID = sp.Handle
	}
	if p.Category == "" {
		p.Category = sanitizeText(firstTag(sp.Tags), maxCategoryRunes)
	}

	var truncated bool
	p.Description, truncated = HTMLToText(sp.BodyHTML, descriptionCapRunes)
	if truncated {
		p.Warnings = append(p.Warnings, Warning{Code: WarnTruncated, Message: "description shortened to fit the catalogue"})
	}

	// Money + variants (deterministic — never AI). Axis names are sanitized so
	// the squashed group name / warnings can't carry markup either.
	axes := make([]string, 3)
	for _, o := range sp.Options {
		if o.Position >= 1 && o.Position <= 3 {
			axes[o.Position-1] = sanitizeText(o.Name, maxLabelRunes)
		}
	}
	vars := make([]rawVariant, 0, len(sp.Variants))
	for _, v := range sp.Variants {
		rv := rawVariant{Available: v.Available}
		rv.Opts[0], rv.Opts[1], rv.Opts[2] = deref(v.Option1), deref(v.Option2), deref(v.Option3)
		paise, err := ParseMoney(v.Price)
		if err != nil {
			p.Warnings = append(p.Warnings, Warning{Code: WarnPrice, Message: fmt.Sprintf("could not read price %q", v.Price)})
		}
		rv.PricePaise = paise
		if v.CompareAtPrice != nil {
			if mrp, err := ParseMoney(*v.CompareAtPrice); err == nil {
				rv.MRPPaise = mrp
			}
		}
		vars = append(vars, rv)
	}
	sq := squashVariants(axes, vars)
	p.PricePaise = sq.BasePricePaise
	p.MRPPaise = sq.BaseMRPPaise
	p.Stock = sq.Stock
	p.Variants = sq.Group
	p.Warnings = append(p.Warnings, sq.Warnings...)

	// Images ordered by position; ask the Shopify CDN for a resized rendition
	// (verified: 6.28MB original → 292KB at width=800; we fetch width=1024).
	imgs := append([]shopifyImage(nil), sp.Images...)
	for i := 1; i < len(imgs); i++ { // insertion sort — lists are tiny, keeps order stable
		for j := i; j > 0 && imgs[j].Position < imgs[j-1].Position; j-- {
			imgs[j], imgs[j-1] = imgs[j-1], imgs[j]
		}
	}
	for _, im := range imgs {
		if im.Src == "" {
			continue
		}
		if len(p.ImageURLs) >= maxImagesPerProduct {
			break
		}
		p.ImageURLs = append(p.ImageURLs, withWidthParam(im.Src, imageMaxDim))
	}
	return p
}

// deref returns *s or "".
func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// firstTag returns the first non-empty tag whether tags came as a JSON array
// (products.json) or a comma string (other Shopify surfaces).
func firstTag(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var arr []string
	if err := json.Unmarshal(raw, &arr); err == nil {
		for _, t := range arr {
			if t = strings.TrimSpace(t); t != "" {
				return t
			}
		}
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		for _, t := range strings.Split(s, ",") {
			if t = strings.TrimSpace(t); t != "" {
				return t
			}
		}
	}
	return ""
}

// withWidthParam appends the CDN resize parameter (?width=N or &width=N).
func withWidthParam(src string, width int) string {
	sep := "?"
	if strings.Contains(src, "?") {
		sep = "&"
	}
	return fmt.Sprintf("%s%swidth=%d", src, sep, width)
}

// --- currency detection (research §7 risk 2) ---
// products.json has NO currency field; prices are bare strings. Fetch ONE
// product page and read JSON-LD/OG priceCurrency (present on all IN stores
// tested). "" = undetected — both non-INR and undetected block the import
// behind an explicit user decision. Never auto-convert FX.

var (
	reJSONLDCurrency = regexp.MustCompile(`(?i)"pricecurrency"\s*:\s*"([A-Za-z]{3})"`)
	reOGCurrencyPC   = regexp.MustCompile(`(?is)<meta[^>]+property=["'](?:og:|product:)price:currency["'][^>]+content=["']([A-Za-z]{3})["']`)
	reOGCurrencyCP   = regexp.MustCompile(`(?is)<meta[^>]+content=["']([A-Za-z]{3})["'][^>]+property=["'](?:og:|product:)price:currency["']`)
)

// detectCurrency fetches productURL and extracts the ISO currency code, or ""
// when undetected/unreachable.
func detectCurrency(ctx context.Context, c *SafeClient, productURL string) string {
	if productURL == "" {
		return ""
	}
	status, body, _, err := c.Get(ctx, productURL, browserUA)
	if err != nil || status != 200 {
		return ""
	}
	html := string(body)
	for _, re := range []*regexp.Regexp{reJSONLDCurrency, reOGCurrencyPC, reOGCurrencyCP} {
		if m := re.FindStringSubmatch(html); m != nil {
			return strings.ToUpper(m[1])
		}
	}
	return ""
}
