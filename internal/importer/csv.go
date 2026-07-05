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

// csvColumns maps our logical fields to header synonyms (lowercased, spaces
// collapsed). First synonym match wins, so more-specific/newer headers lead. ONE
// map covers Shopify (old+new), Wix and Dukaan exports (research §4.2/§4.4/§4.5);
// Google Merchant feeds have their own semantics (currency-in-price, sale_price,
// item_group_id) and are parsed by gmc.go, not here.
var csvColumns = map[string][]string{
	"handle":      {"url handle", "handle", "handleid"},       // Wix: handleId groups a product's rows
	"title":       {"title", "name", "product name"},          // Wix/Dukaan: name
	"id":          {"id", "product id", "sku", "variant sku"}, // stable id fallback when there's no handle (Dukaan)
	"description": {"description", "body (html)"},
	"category":    {"product category", "collection", "category", "categories"}, // Wix: collection; Dukaan: category
	"type":        {"type", "custom product type"},
	"tags":        {"tags"},
	"status":      {"status", "visible", "published"}, // Wix: visible (true/false)
	"opt1name":    {"option1 name", "productoptionname1"},
	"opt1value":   {"option1 value", "productoptiondescription1"},
	"opt2name":    {"option2 name", "productoptionname2"},
	"opt2value":   {"option2 value", "productoptiondescription2"},
	"opt3name":    {"option3 name", "productoptionname3"},
	"opt3value":   {"option3 value", "productoptiondescription3"},
	// price = the BARE/ambiguous price column (Shopify: selling; Dukaan: the MRP,
	// when a discount column is also present). saleprice = the EXPLICIT selling
	// price. The selling price is resolved per row (csvRowMoney) so a Dukaan row
	// with Price=299 + Discounted Price=249 sells at ₹249 and shows ₹299 struck out
	// — the bare Price is NOT mistaken for the selling price (would OVERCHARGE).
	"price":     {"price", "variant price"},
	"saleprice": {"discounted price", "sale price", "selling price"},
	"mrp":       {"compare-at price", "variant compare at price", "mrp", "market price"},
	"qty":       {"inventory quantity", "variant inventory qty", "inventory", "quantity", "stock"},
	"image":     {"product image url", "image src", "productimageurl", "image url", "images"}, // Wix: productImageUrl (";"-joined)
	"imagepos":  {"image position"},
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
	if col["title"] < 0 || (col["price"] < 0 && col["saleprice"] < 0) {
		return nil, nil, fmt.Errorf("%w: this doesn't look like a product export (need at least a product name and a price column) — export from your platform's product list", ErrInvalidCSV)
	}
	// Handle-grouped formats (Shopify/Wix) merge same-handle rows into one product;
	// handle-less formats (Dukaan) treat each row as its own product.
	hasHandle := col["handle"] >= 0

	type group struct {
		first     []string
		axes      [3]string
		vars      []rawVariant
		images    map[int]string // position → url (position 0 = unspecified, appended in order)
		imgSeq    []string       // unspecified-position images, in file order
		statusW   bool
		synthetic bool // no source handle — SourceID falls back to an id column or ""
	}
	groups := map[string]*group{}
	var order []string
	rowNum := 0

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
		rowNum++
		handle := ""
		if hasHandle {
			handle = cell(rec, "handle")
		}
		synthetic := false
		if handle == "" {
			// A handle-less format (Dukaan), or a stray empty-handle row. Only a
			// row that carries a title can anchor a NEW product; a truly empty row
			// is skipped. Each such product is its own group (no variant merging).
			if cell(rec, "title") == "" {
				continue
			}
			handle = fmt.Sprintf("__row%d", rowNum)
			synthetic = true
		}
		g := groups[handle]
		if g == nil {
			g = &group{images: map[int]string{}, synthetic: synthetic}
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
		// A row is a variant when it has any option value or a price. sellingRaw is
		// the SELLING price (discount column wins over the bare Price); mrpRaw is the
		// strike-through — see csvRowMoney (the Dukaan overcharge fix).
		o1, o2, o3 := cell(rec, "opt1value"), cell(rec, "opt2value"), cell(rec, "opt3value")
		sellingRaw, mrpRaw := csvRowMoney(rec, cell)
		if o1 != "" || o2 != "" || o3 != "" || sellingRaw != "" {
			rv := rawVariant{Available: true}
			rv.Opts[0], rv.Opts[1], rv.Opts[2] = o1, o2, o3
			if paise, err := ParseMoney(sellingRaw); err == nil {
				rv.PricePaise = paise
			}
			if mrp, err := ParseMoney(mrpRaw); err == nil {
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
		// A row can also (or only) carry an image. Wix packs several image URLs
		// into one cell separated by ";" — split those into the sequence.
		if img := cell(rec, "image"); img != "" {
			switch {
			case strings.Contains(img, ";"):
				for _, u := range strings.Split(img, ";") {
					if u = strings.TrimSpace(u); u != "" {
						g.imgSeq = append(g.imgSeq, u)
					}
				}
			default:
				if pos, err := strconv.Atoi(cell(rec, "imagepos")); err == nil && pos > 0 {
					if _, taken := g.images[pos]; !taken {
						g.images[pos] = img
					}
				} else {
					g.imgSeq = append(g.imgSeq, img)
				}
			}
		}
		if isInactiveStatus(cell(rec, "status")) {
			g.statusW = true // draft/archived (Shopify) or not-visible (Wix/Dukaan)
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
		// SourceID is the stable re-import key: the real handle (Shopify/Wix) or,
		// for handle-less rows (Dukaan), an id/sku column — else "" (unkeyed, warned).
		sourceID := handle
		if g.synthetic {
			sourceID = sanitizeText(cell(g.first, "id"), maxCategoryRunes)
		}
		p := ImportedProduct{
			Name:     sanitizeText(cell(g.first, "title"), maxNameRunes),
			Kind:     "product",
			SourceID: sourceID,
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

		// Positioned images first (sorted), then unpositioned in file order. Every
		// URL goes through sanitizeURL at ingest — matching woocommerce/generic/gmc —
		// so no javascript:/data:/markup-bearing image src reaches the DB (a bad
		// value collapses to "" and is skipped).
		for pos := 1; pos <= len(g.images)+len(g.imgSeq) && len(p.ImageURLs) < maxImagesPerProduct; pos++ {
			if url, ok := g.images[pos]; ok {
				if u := sanitizeURL(url); u != "" {
					p.ImageURLs = append(p.ImageURLs, u)
				}
			}
		}
		for _, url := range g.imgSeq {
			if len(p.ImageURLs) >= maxImagesPerProduct {
				break
			}
			if u := sanitizeURL(url); u != "" {
				p.ImageURLs = append(p.ImageURLs, u)
			}
		}
		// Fallback name = the handle (or id column for handle-less rows), but both
		// are untrusted source text (a hostile CSV can put markup in the Handle/id
		// column) — they MUST go through sanitizeText, or a markup-only title lets
		// raw <> reach Name (audit). Never fall back to the synthetic "__rowN" key.
		if p.Name == "" {
			if g.synthetic {
				p.Name = sanitizeText(cell(g.first, "id"), maxNameRunes)
			} else {
				p.Name = sanitizeText(handle, maxNameRunes)
			}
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

// csvRowMoney resolves a row's SELLING price and strike-through MRP from the
// overlapping money columns, so a discount column is never mistaken for the MRP
// (and vice versa). The critical case (Dukaan): a row with Price=299 (the MRP)
// AND Discounted Price=249 (what the customer pays) MUST sell at ₹249 — reading
// the bare Price as the selling price OVERCHARGES, and onboarding auto-confirms
// without a per-row preview, so it would ship unreviewed. Rules:
//
//	selling = the discount/sale column when it has a value, else the bare Price.
//	mrp     = an explicit compare-at/market/MRP column, else — when a discount
//	          column supplied the selling price — the bare Price becomes the MRP.
func csvRowMoney(rec []string, cell func([]string, string) string) (selling, mrp string) {
	price := cell(rec, "price")
	sale := cell(rec, "saleprice")
	selling = sale
	if selling == "" {
		selling = price // no discount on this row → the bare Price is the selling price
	}
	mrp = cell(rec, "mrp")
	if mrp == "" && sale != "" {
		mrp = price // a discount applied → the bare Price is the strike-through MRP
	}
	return selling, mrp
}

// isInactiveStatus reports whether a status/visibility cell marks a product as
// NOT live — Shopify (draft/archived), Wix/Dukaan (false/no/hidden). Truthy or
// empty values (active/true/visible/published/"") are treated as live, so a
// visibility flag isn't mistaken for a draft warning across platforms.
func isInactiveStatus(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "draft", "archived", "inactive", "unpublished", "hidden", "false", "no", "0":
		return true
	}
	return false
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
