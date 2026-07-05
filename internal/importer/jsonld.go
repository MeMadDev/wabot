package importer

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
)

// JSON-LD Product extraction (research §4.8 / §7 "JSON-LD shape chaos"). The
// deterministic first tier of the generic cascade. It is intentionally tolerant:
// case-insensitive keys/types (Wix emits capitalized "Offers"), @graph wrappers,
// arrays of nodes, offers as object OR array OR AggregateOffer. It returns RAW
// strings only — the caller sanitizes name/category (sanitizeText) and the
// description (HTMLToText) before anything is stored, so a `<script>` smuggled
// into a JSON-LD "name" is neutralized on the same ingest path as every other
// source. Money is NEVER taken from AI here — priceRaw is parsed by ParseMoney.

// reLDJSON captures the body of every <script type="application/ld+json"> block.
var reLDJSON = regexp.MustCompile(`(?is)<script[^>]+type\s*=\s*["']application/ld\+json["'][^>]*>(.*?)</script>`)

// extracted is the raw (unsanitized) product fields lifted from a page by ANY
// tier of the generic cascade — JSON-LD, OpenGraph, or Gemini. The caller
// (normalizeExtracted) sanitizes every field before storage.
type extracted struct {
	Name        string
	Description string
	Category    string
	Images      []string
	SKU         string
	PriceRaw    string // fed to ParseMoney — never trusted as a number directly
	Currency    string
}

// extractJSONLDProduct scans every ld+json block for the first Product node and
// returns its fields. ok=false when no Product node with a usable name is found.
func extractJSONLDProduct(html string) (extracted, bool) {
	for _, m := range reLDJSON.FindAllStringSubmatch(html, -1) {
		raw := strings.TrimSpace(m[1])
		if raw == "" {
			continue
		}
		var node any
		if json.Unmarshal([]byte(raw), &node) != nil {
			continue // malformed block — skip, try the next
		}
		if p, ok := findProduct(node, 0); ok {
			return p, true
		}
	}
	return extracted{}, false
}

// findProduct walks arbitrary JSON-LD (maps, slices, @graph) for a Product node,
// depth-bounded so a pathological nested document can't blow the stack.
func findProduct(node any, depth int) (extracted, bool) {
	if depth > 12 {
		return extracted{}, false
	}
	switch v := node.(type) {
	case []any:
		for _, item := range v {
			if p, ok := findProduct(item, depth+1); ok {
				return p, true
			}
		}
	case map[string]any:
		if graph := ciGet(v, "@graph"); graph != nil {
			if p, ok := findProduct(graph, depth+1); ok {
				return p, true
			}
		}
		if isType(v, "product") {
			if p, ok := buildLDProduct(v); ok {
				return p, true
			}
		}
		// Descend into nested objects (some sites nest the Product under mainEntity).
		for _, val := range v {
			switch val.(type) {
			case map[string]any, []any:
				if p, ok := findProduct(val, depth+1); ok {
					return p, true
				}
			}
		}
	}
	return extracted{}, false
}

// buildLDProduct lifts fields from a confirmed Product node. ok=false without a name.
func buildLDProduct(m map[string]any) (extracted, bool) {
	p := extracted{
		Name:        asString(ciGet(m, "name")),
		Description: asString(ciGet(m, "description")),
		Category:    asString(ciGet(m, "category")),
		SKU:         asString(ciGet(m, "sku")),
		Images:      asStringSlice(ciGet(m, "image")),
	}
	if strings.TrimSpace(p.Name) == "" {
		return extracted{}, false
	}
	p.PriceRaw, p.Currency = extractOffer(ciGet(m, "offers"))
	return p, true
}

// extractOffer pulls the (lowest) price + currency from offers in any shape:
// a single Offer object, an array of Offers, or an AggregateOffer (low/price).
func extractOffer(offers any) (priceRaw, currency string) {
	switch v := offers.(type) {
	case []any:
		best := int64(-1)
		for _, item := range v {
			pr, cur := extractOffer(item)
			if pr == "" {
				continue
			}
			if paise, err := ParseMoney(pr); err == nil && (best < 0 || paise < best) {
				best, priceRaw, currency = paise, pr, cur
			}
		}
	case map[string]any:
		// AggregateOffer uses lowPrice/price; a plain Offer uses price.
		for _, key := range []string{"price", "lowPrice", "highPrice"} {
			if s := asString(ciGet(v, key)); s != "" {
				priceRaw = s
				break
			}
		}
		currency = asString(ciGet(v, "priceCurrency"))
		if nested := ciGet(v, "priceSpecification"); priceRaw == "" && nested != nil {
			return extractOffer(nested)
		}
	}
	return priceRaw, currency
}

// ciGet does a case-insensitive key lookup (Wix emits "Offers"; schema.org keys
// are conventionally camelCase but real pages are inconsistent).
func ciGet(m map[string]any, key string) any {
	if v, ok := m[key]; ok {
		return v
	}
	for k, v := range m {
		if strings.EqualFold(k, key) {
			return v
		}
	}
	return nil
}

// isType reports whether a node's @type contains want (case-insensitive). @type
// may be a string or an array of strings.
func isType(m map[string]any, want string) bool {
	t := ciGet(m, "@type")
	switch v := t.(type) {
	case string:
		return strings.EqualFold(v, want)
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok && strings.EqualFold(s, want) {
				return true
			}
		}
	}
	return false
}

// asString renders a JSON-LD scalar (string or number) as a string; anything
// else (object/array/null) → "".
func asString(v any) string {
	switch s := v.(type) {
	case string:
		return s
	case float64:
		return strconv.FormatFloat(s, 'f', -1, 64)
	case json.Number:
		return s.String()
	}
	return ""
}

// asStringSlice normalizes an "image" value: a string, an array of
// strings/ImageObjects, or a single ImageObject ({"url": …}).
func asStringSlice(v any) []string {
	switch val := v.(type) {
	case string:
		if val != "" {
			return []string{val}
		}
	case []any:
		var out []string
		for _, item := range val {
			if s := imageURLOf(item); s != "" {
				out = append(out, s)
			}
		}
		return out
	case map[string]any:
		if s := imageURLOf(val); s != "" {
			return []string{s}
		}
	}
	return nil
}

// imageURLOf resolves an image entry that may be a bare URL string or an
// ImageObject with a "url"/"contentUrl" field.
func imageURLOf(v any) string {
	switch item := v.(type) {
	case string:
		return item
	case map[string]any:
		if u := asString(ciGet(item, "url")); u != "" {
			return u
		}
		return asString(ciGet(item, "contentUrl"))
	}
	return ""
}
