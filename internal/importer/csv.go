package importer

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// CSV core — the universal fallback ("upload your export"). Header-map-driven so
// one parser covers BOTH Shopify generations (research §4.2), and Wix/Dukaan/GMC
// maps can be added as synonym rows later (S7). Rows are grouped by handle: the
// first row carries the product fields + first image; same-handle rows add
// variants and/or images. CSV is the one source with real inventory counts.

// MaxCSVBytes caps an uploaded export — the ONE size limit, also enforced by
// the HTTP handler's MaxBytesReader.
const MaxCSVBytes = 5 << 20 // 5 MB

// csvColumns maps our logical fields to header synonyms (lowercased, trimmed).
// First synonym match wins. New-generation Shopify headers first, legacy second.
var csvColumns = map[string][]string{
	"handle":      {"url handle", "handle"},
	"title":       {"title"},
	"description": {"description", "body (html)"},
	"category":    {"product category"},
	"type":        {"type", "custom product type"},
	"tags":        {"tags"},
	"status":      {"status"},
	"opt1name":    {"option1 name"},
	"opt1value":   {"option1 value"},
	"opt2name":    {"option2 name"},
	"opt2value":   {"option2 value"},
	"opt3name":    {"option3 name"},
	"opt3value":   {"option3 value"},
	"price":       {"price", "variant price"},
	"mrp":         {"compare-at price", "variant compare at price"},
	"qty":         {"inventory quantity", "variant inventory qty"},
	"image":       {"product image url", "image src"},
	"imagepos":    {"image position"},
}

// ParseShopifyCSV parses an export (either header generation) into normalized
// products. Returned warnings are job-level; per-row issues ride on the rows.
func ParseShopifyCSV(data []byte) ([]ImportedProduct, []Warning, error) {
	if len(data) > MaxCSVBytes {
		return nil, nil, fmt.Errorf("%w: exceeds the %dMB limit", ErrInvalidCSV, MaxCSVBytes>>20)
	}
	r := csv.NewReader(bytes.NewReader(stripBOM(data)))
	r.FieldsPerRecord = -1 // merchant exports are ragged
	r.LazyQuotes = true

	header, err := r.Read()
	if err != nil {
		return nil, nil, fmt.Errorf("%w: could not read the header: %v", ErrInvalidCSV, err)
	}
	col := mapHeader(header)
	if col["handle"] < 0 || col["title"] < 0 || col["price"] < 0 {
		return nil, nil, fmt.Errorf("%w: this doesn't look like a Shopify product export (need Handle/Title/Price columns) — export from Shopify Admin → Products → Export", ErrInvalidCSV)
	}

	type group struct {
		first   []string
		axes    [3]string
		vars    []rawVariant
		images  map[int]string // position → url (position 0 = unspecified, appended in order)
		imgSeq  []string       // unspecified-position images, in file order
		statusW bool
	}
	groups := map[string]*group{}
	var order []string

	cell := func(rec []string, name string) string {
		i := col[name]
		if i < 0 || i >= len(rec) {
			return ""
		}
		return strings.TrimSpace(rec[i])
	}

	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, fmt.Errorf("%w: could not parse row: %v", ErrInvalidCSV, err)
		}
		handle := cell(rec, "handle")
		if handle == "" {
			continue
		}
		g := groups[handle]
		if g == nil {
			g = &group{images: map[int]string{}}
			groups[handle] = g
			order = append(order, handle)
		}
		if g.first == nil && cell(rec, "title") != "" {
			g.first = rec
		}
		// Option axis names appear on the first row that carries them. Sanitize at
		// the source (matching the Shopify path) so both the squashed group-name
		// label AND the variant-squash warning text that embeds these names are
		// bracket-free (no field reaches the DB with markup intact).
		for i, name := range []string{"opt1name", "opt2name", "opt3name"} {
			if g.axes[i] == "" {
				g.axes[i] = sanitizeText(cell(rec, name), maxLabelRunes)
			}
		}
		// A row is a variant when it has any option value or a price.
		o1, o2, o3 := cell(rec, "opt1value"), cell(rec, "opt2value"), cell(rec, "opt3value")
		priceRaw := cell(rec, "price")
		if o1 != "" || o2 != "" || o3 != "" || priceRaw != "" {
			rv := rawVariant{Available: true}
			rv.Opts[0], rv.Opts[1], rv.Opts[2] = o1, o2, o3
			if paise, err := ParseMoney(priceRaw); err == nil {
				rv.PricePaise = paise
			}
			if mrp, err := ParseMoney(cell(rec, "mrp")); err == nil {
				rv.MRPPaise = mrp
			}
			if q := cell(rec, "qty"); q != "" {
				if n, err := strconv.Atoi(q); err == nil {
					rv.HasQty, rv.Qty = true, n
					rv.Available = n > 0
				}
			}
			g.vars = append(g.vars, rv)
		}
		// A row can also (or only) carry an image.
		if img := cell(rec, "image"); img != "" {
			if pos, err := strconv.Atoi(cell(rec, "imagepos")); err == nil && pos > 0 {
				if _, taken := g.images[pos]; !taken {
					g.images[pos] = img
				}
			} else {
				g.imgSeq = append(g.imgSeq, img)
			}
		}
		if st := strings.ToLower(cell(rec, "status")); st != "" && st != "active" {
			g.statusW = true
		}
	}

	var out []ImportedProduct
	var warnings []Warning
	for _, handle := range order {
		g := groups[handle]
		if g.first == nil {
			continue // image-only orphan rows with no product row
		}
		// name/category sanitized (markup/control chars stripped, capped) — they
		// render into the storefront JSON-LD (stored-XSS defense at ingest).
		p := ImportedProduct{
			Name:     sanitizeText(cell(g.first, "title"), maxNameRunes),
			Kind:     "product",
			SourceID: handle,
		}
		// HTMLToText already strips tags + residual angle brackets from the body.
		desc, truncated := HTMLToText(cell(g.first, "description"), descriptionCapRunes)
		p.Description = desc
		if truncated {
			p.Warnings = append(p.Warnings, Warning{Code: WarnTruncated, Message: "description shortened to fit the catalogue"})
		}
		p.Category = sanitizeText(csvCategory(cell(g.first, "category"), cell(g.first, "type"), cell(g.first, "tags")), maxCategoryRunes)
		if g.statusW {
			p.Warnings = append(p.Warnings, Warning{Code: WarnRowStatus, Message: "not active on the source store (draft/archived)"})
		}

		sq := squashVariants(g.axes[:], g.vars)
		p.PricePaise = sq.BasePricePaise
		p.MRPPaise = sq.BaseMRPPaise
		p.Stock = sq.Stock
		p.Variants = sq.Group
		p.Warnings = append(p.Warnings, sq.Warnings...)
		if p.PricePaise == 0 && len(g.vars) > 0 {
			p.Warnings = append(p.Warnings, Warning{Code: WarnPrice, Message: "no readable price — imports as price-on-request"})
		}

		// Positioned images first (sorted), then unpositioned in file order.
		for pos := 1; pos <= len(g.images)+len(g.imgSeq) && len(p.ImageURLs) < maxImagesPerProduct; pos++ {
			if url, ok := g.images[pos]; ok {
				p.ImageURLs = append(p.ImageURLs, url)
			}
		}
		for _, url := range g.imgSeq {
			if len(p.ImageURLs) >= maxImagesPerProduct {
				break
			}
			p.ImageURLs = append(p.ImageURLs, url)
		}
		// Fallback name = the handle, but a handle is untrusted source text too
		// (a hostile CSV can put markup in the Handle column) — it MUST go through
		// sanitizeText, or a markup-only title lets raw <> reach Name (audit).
		if p.Name == "" {
			p.Name = sanitizeText(handle, maxNameRunes)
		}
		out = append(out, p)
	}
	if len(out) > maxProducts {
		out = out[:maxProducts]
		warnings = append(warnings, Warning{Code: WarnProductCap, Count: maxProducts,
			Message: fmt.Sprintf("catalogue capped at %d products", maxProducts)})
	}
	if len(out) == 0 {
		return nil, nil, fmt.Errorf("%w: no products found", ErrInvalidCSV)
	}
	return out, warnings, nil
}

// mapHeader resolves each logical field to its column index (-1 = absent).
func mapHeader(header []string) map[string]int {
	norm := make([]string, len(header))
	for i, h := range header {
		norm[i] = strings.ToLower(strings.Join(strings.Fields(h), " "))
	}
	col := map[string]int{}
	for field, synonyms := range csvColumns {
		col[field] = -1
		for _, syn := range synonyms {
			for i, h := range norm {
				if h == syn {
					col[field] = i
					break
				}
			}
			if col[field] >= 0 {
				break
			}
		}
	}
	return col
}

// csvCategory picks the best short category label: the LAST segment of the new
// generation's taxonomy path ("Apparel & Accessories > Clothing" → "Clothing"),
// else the legacy Type, else the first tag. The caller runs the result through
// sanitizeText (markup/XSS neutralization) — this only chooses the source.
func csvCategory(taxonomy, typ, tags string) string {
	if taxonomy != "" {
		parts := strings.Split(taxonomy, ">")
		return strings.TrimSpace(parts[len(parts)-1])
	}
	if typ != "" {
		return typ
	}
	for _, t := range strings.Split(tags, ",") {
		if t = strings.TrimSpace(t); t != "" {
			return t
		}
	}
	return ""
}

// CSV formula-injection note: cells are TREATED as data (all text fields go
// through sanitizeText for markup/XSS neutralization, and numeric fields through
// ParseMoney/Atoi which are injection-proof). We deliberately do NOT strip or
// mutate a leading =/+/-/@ at import — deleting it mangles legitimate values
// ("-20% Off", "+GST"), and prefixing a guard character belongs only at a
// CSV-EXPORT sink (none exists today; this program never writes CSV). If an
// export is added later, prefix the guard there, non-destructively.

// stripBOM drops a UTF-8 byte-order mark (Excel exports carry one).
func stripBOM(b []byte) []byte {
	return bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
}
