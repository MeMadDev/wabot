package importer

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// WooCommerce URL import (research §4.3). The Store API
// (/wp-json/wc/store/v1/products) is public-by-default and unauthenticated, and
// — uniquely — returns prices ALREADY in minor units with an explicit
// currency_code. That makes it the best-quality price source of any platform, so
// money here is a pure integer scale by the advertised minor unit (never AI,
// never float). All fetches go through the same SafeClient (SSRF-contained) with
// the same page/product/byte caps as the Shopify path.

const (
	wooPageSize     = 100 // Store API per_page max
	wooProductsPath = "/wp-json/wc/store/v1/products"
	// maxVariationFetchesPerJob bounds the follow-up per-variation price fetches
	// for VARIABLE products across the whole job — beyond it, variable products
	// fall back to their price_range (min) and a variants warning, so a catalogue
	// of many multi-variant products can never explode the request count.
	maxVariationFetchesPerJob = 300
	maxVariationsPerProduct   = 30 // cap the follow-ups for one product (≈ maxVariantOptions)
)

// Store API wire types (fields verified live, research §4.3). Only the subset we
// map is declared; unknown fields are ignored by encoding/json.
type wooProduct struct {
	ID          int64             `json:"id"`
	Name        string            `json:"name"`
	Slug        string            `json:"slug"`
	Permalink   string            `json:"permalink"`
	Type        string            `json:"type"` // "simple" | "variable" | ...
	Description string            `json:"description"`
	ShortDesc   string            `json:"short_description"`
	SKU         string            `json:"sku"`
	Prices      wooPrices         `json:"prices"`
	Images      []wooImage        `json:"images"`
	Categories  []wooTerm         `json:"categories"`
	IsInStock   bool              `json:"is_in_stock"`
	Variations  []wooVariationRef `json:"variations"`
}

// wooPrices carries prices as MINOR-UNIT strings + the scale + the currency, so
// "195" with currency_minor_unit 2 = 19500 paise. price_range is present on
// variable products (min/max minor-unit strings).
type wooPrices struct {
	Price         string         `json:"price"`
	RegularPrice  string         `json:"regular_price"`
	SalePrice     string         `json:"sale_price"`
	CurrencyCode  string         `json:"currency_code"`
	CurrencyMinor int            `json:"currency_minor_unit"`
	PriceRange    *wooPriceRange `json:"price_range"`
}

type wooPriceRange struct {
	MinAmount string `json:"min_amount"`
	MaxAmount string `json:"max_amount"`
}

type wooImage struct {
	Src string `json:"src"`
}

type wooTerm struct {
	Name string `json:"name"`
}

type wooVariationRef struct {
	ID         int64          `json:"id"`
	Attributes []wooAttrValue `json:"attributes"`
}

type wooAttrValue struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// wooVariation is the per-variation follow-up shape (/products/{id}); it carries
// its own prices (minor units) and the concrete attribute selection.
type wooVariation struct {
	ID         int64          `json:"id"`
	Prices     wooPrices      `json:"prices"`
	IsInStock  bool           `json:"is_in_stock"`
	Attributes []wooAttrValue `json:"attributes"`
}

// probeWoo detects WooCommerce: GET the Store API products endpoint for one item.
// A JSON ARRAY response (the Store API returns a bare array, not an object) is the
// detector. A WAF/challenge page is non-JSON → not detected (the user is routed to
// the CSV fallback by the graceful "no supported platform" message).
func probeWoo(ctx context.Context, c *SafeClient, origin string) bool {
	u := origin + wooProductsPath + "?per_page=1"
	status, body, _, err := c.Get(ctx, u, importerUA)
	if err != nil || status != 200 {
		// One browser-UA retry for a WAF that fingerprints the honest UA.
		status, body, _, err = c.Get(ctx, u, browserUA)
		if err != nil || status != 200 {
			return false
		}
	}
	var arr []json.RawMessage
	return json.Unmarshal(body, &arr) == nil
}

// wooFetcher paginates a WooCommerce catalogue through the SafeClient.
type wooFetcher struct {
	client   *SafeClient
	origin   string
	interval time.Duration
	onPage   func(page int)
	varFetch int // per-job variation follow-up counter
}

// fetchAll pulls every page (per_page=100) until x-wp-totalpages (or a short/
// empty page), capped at maxPages/maxProducts. Returns normalized products +
// the detected currency + warnings. Non-JSON mid-run (a WAF that kicks in) stops
// gracefully with what was fetched.
func (f *wooFetcher) fetchAll(ctx context.Context) ([]ImportedProduct, string, []Warning, error) {
	var out []ImportedProduct
	var warnings []Warning
	currency := ""
	totalPages := 0
	ua := importerUA

	for page := 1; page <= maxPages; page++ {
		if page > 1 && f.interval > 0 {
			select {
			case <-time.After(f.interval):
			case <-ctx.Done():
				return nil, "", nil, ctx.Err()
			}
		}
		prods, header, ok := f.fetchPage(ctx, page, ua)
		if !ok && ua == importerUA {
			ua = browserUA
			prods, header, ok = f.fetchPage(ctx, page, ua)
		}
		if !ok {
			if page == 1 {
				return nil, "", nil, fmt.Errorf("could not read the store's product feed (it may be behind a bot wall) — upload your export CSV instead")
			}
			warnings = append(warnings, Warning{Code: WarnPartial,
				Message: fmt.Sprintf("stopped at page %d — the store stopped responding; imported what was fetched", page)})
			break
		}
		if totalPages == 0 {
			if tp := strings.TrimSpace(header.Get("x-wp-totalpages")); tp != "" {
				totalPages, _ = strconv.Atoi(tp)
			}
		}
		if len(prods) == 0 {
			break
		}
		for i := range prods {
			p := f.normalize(ctx, &prods[i])
			if currency == "" {
				currency = p.Currency
			}
			out = append(out, p)
			if len(out) >= maxProducts {
				break
			}
		}
		if f.onPage != nil {
			f.onPage(page)
		}
		if len(out) >= maxProducts {
			out = out[:maxProducts]
			warnings = append(warnings, Warning{Code: WarnProductCap, Count: maxProducts,
				Message: fmt.Sprintf("catalogue capped at %d products", maxProducts)})
			break
		}
		if len(prods) < wooPageSize || (totalPages > 0 && page >= totalPages) {
			break
		}
	}
	return out, currency, warnings, nil
}

// fetchPage GETs one products page and decodes the array. ok=false on any
// non-200, non-JSON (WAF/challenge), or transport error.
func (f *wooFetcher) fetchPage(ctx context.Context, page int, ua string) ([]wooProduct, http.Header, bool) {
	u := fmt.Sprintf("%s%s?per_page=%d&page=%d", f.origin, wooProductsPath, wooPageSize, page)
	status, body, header, _, err := f.client.GetWithHeader(ctx, u, ua)
	if err != nil || status != 200 {
		return nil, header, false
	}
	var prods []wooProduct
	if err := json.Unmarshal(body, &prods); err != nil {
		return nil, header, false
	}
	return prods, header, true
}

// normalize maps one Woo product into the intermediate struct. Money is a
// deterministic minor-unit scale (never AI/float); currency comes straight from
// the payload. Text fields are sanitized at ingest (stored-XSS defense).
func (f *wooFetcher) normalize(ctx context.Context, wp *wooProduct) ImportedProduct {
	p := ImportedProduct{
		Name:      sanitizeText(wp.Name, maxNameRunes),
		Kind:      "product",
		SourceID:  strconv.FormatInt(wp.ID, 10),
		SourceURL: sanitizeURL(wp.Permalink),
		Currency:  strings.ToUpper(strings.TrimSpace(wp.Prices.CurrencyCode)),
	}
	if p.SourceID == "0" {
		p.SourceID = sanitizeText(wp.Slug, maxCategoryRunes)
	}
	if len(wp.Categories) > 0 {
		p.Category = sanitizeText(wp.Categories[0].Name, maxCategoryRunes)
	}
	// Prefer the short description; fall back to the long one. HTMLToText strips
	// markup + residual angle brackets (JSON-LD safety) and caps length.
	body := wp.ShortDesc
	if strings.TrimSpace(body) == "" {
		body = wp.Description
	}
	var truncated bool
	p.Description, truncated = HTMLToText(body, descriptionCapRunes)
	if truncated {
		p.Warnings = append(p.Warnings, Warning{Code: WarnTruncated, Message: "description shortened to fit the catalogue"})
	}

	minor := wp.Prices.CurrencyMinor
	if base, ok := scaleMinor(wp.Prices.Price, minor); ok {
		p.PricePaise = base
	}
	if reg, ok := scaleMinor(wp.Prices.RegularPrice, minor); ok && reg > p.PricePaise {
		p.MRPPaise = reg
	}
	if !wp.IsInStock {
		p.Stock = "0"
	}

	if wp.Type == "variable" && len(wp.Variations) > 0 {
		f.applyVariations(ctx, wp, &p)
	}

	for _, im := range wp.Images {
		if strings.TrimSpace(im.Src) == "" {
			continue
		}
		if len(p.ImageURLs) >= maxImagesPerProduct {
			break
		}
		if u := sanitizeURL(im.Src); u != "" {
			p.ImageURLs = append(p.ImageURLs, u)
		}
	}
	return p
}

// applyVariations builds the option group for a variable product. Within the
// per-job follow-up budget it fetches each variation for its real price; beyond
// the budget (or on fetch failure) it falls back to the parent price_range and
// attribute labels, always with a variants warning.
func (f *wooFetcher) applyVariations(ctx context.Context, wp *wooProduct, p *ImportedProduct) {
	minor := wp.Prices.CurrencyMinor
	// Seed the base from price_range.min so a variable product is never priced 0.
	if wp.Prices.PriceRange != nil {
		if lo, ok := scaleMinor(wp.Prices.PriceRange.MinAmount, minor); ok && (p.PricePaise == 0 || lo < p.PricePaise) {
			p.PricePaise = lo
		}
	}
	axis := ""
	vars := make([]rawVariant, 0, len(wp.Variations))
	fetched := 0
	for i, vr := range wp.Variations {
		if i >= maxVariationsPerProduct {
			break
		}
		label, axisName := wooAttrLabel(vr.Attributes)
		if axis == "" {
			axis = axisName
		}
		rv := rawVariant{Available: true}
		rv.Opts[0] = label
		// Follow-up fetch for the variation's real price, within the job budget.
		if f.varFetch < maxVariationFetchesPerJob {
			f.varFetch++
			fetched++
			if f.interval > 0 {
				select {
				case <-time.After(f.interval):
				case <-ctx.Done():
					return
				}
			}
			if wv, ok := f.fetchVariation(ctx, wp.ID, vr.ID); ok {
				if price, ok := scaleMinor(wv.Prices.Price, wv.Prices.CurrencyMinor); ok {
					rv.PricePaise = price
				}
				if reg, ok := scaleMinor(wv.Prices.RegularPrice, wv.Prices.CurrencyMinor); ok {
					rv.MRPPaise = reg
				}
				rv.Available = wv.IsInStock
				if label == "" {
					rv.Opts[0], _ = wooAttrLabel(wv.Attributes)
				}
			}
		} else if p.PricePaise > 0 {
			rv.PricePaise = p.PricePaise // budget spent — attribute label at base price
		}
		vars = append(vars, rv)
	}
	sq := squashVariants([]string{sanitizeText(axis, maxLabelRunes), "", ""}, vars)
	if sq.BasePricePaise > 0 {
		p.PricePaise = sq.BasePricePaise
	}
	if sq.BaseMRPPaise > p.PricePaise {
		p.MRPPaise = sq.BaseMRPPaise
	}
	p.Variants = sq.Group
	p.Warnings = append(p.Warnings, sq.Warnings...)
	if fetched < len(wp.Variations) {
		p.Warnings = append(p.Warnings, Warning{Code: WarnVariants,
			Message: "some variant prices were not fetched (budget) — base price applied"})
	}
}

// fetchVariation GETs one variation's detail for its price. Best-effort: any
// failure returns ok=false and the caller falls back to the parent price.
func (f *wooFetcher) fetchVariation(ctx context.Context, productID, variationID int64) (wooVariation, bool) {
	u := fmt.Sprintf("%s%s/%d?variation=%d", f.origin, wooProductsPath, productID, variationID)
	status, body, _, err := f.client.Get(ctx, u, browserUA)
	if err != nil || status != 200 {
		return wooVariation{}, false
	}
	var wv wooVariation
	if err := json.Unmarshal(body, &wv); err != nil {
		return wooVariation{}, false
	}
	return wv, true
}

// wooAttrLabel joins a variation's attribute values into one option label and
// returns the first attribute name as the axis (best-effort; our catalogue has
// one option group). Values are sanitized (stored-XSS defense).
func wooAttrLabel(attrs []wooAttrValue) (label, axis string) {
	parts := make([]string, 0, len(attrs))
	for _, a := range attrs {
		if axis == "" {
			axis = a.Name
		}
		if v := strings.TrimSpace(a.Value); v != "" {
			parts = append(parts, v)
		}
	}
	return sanitizeText(strings.Join(parts, " / "), maxLabelRunes), axis
}

// scaleMinor converts a Woo minor-unit string ("195", minor 2) to integer paise
// deterministically: it multiplies by 10^(2-minor) so 2-dp currencies (INR/USD)
// pass through, 0-dp (JPY) scale up, 3-dp (KWD) scale down. ok=false on a
// non-integer / negative / out-of-range value. NEVER float math.
func scaleMinor(raw string, minor int) (int64, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, false
	}
	neg := strings.HasPrefix(raw, "-")
	n, err := strconv.ParseInt(strings.TrimPrefix(raw, "-"), 10, 64)
	if err != nil || neg {
		return 0, false
	}
	// Normalize to 2 decimal places (paise). minor is the source's decimal count.
	switch {
	case minor == 2:
		// already paise
	case minor < 2:
		for i := minor; i < 2; i++ {
			n *= 10
		}
	default: // minor > 2 — drop the extra precision (truncate toward zero)
		for i := 2; i < minor; i++ {
			n /= 10
		}
	}
	if n > maxRupees*100 {
		return 0, false
	}
	return n, true
}
