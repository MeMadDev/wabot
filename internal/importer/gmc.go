package importer

import (
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
)

// Google Merchant Center feed import (research §4.7). A GMC feed is XML (RSS 2.0
// with the g: namespace) or a delimited file (TSV/CSV). Unlike the Shopify-style
// exports, GMC has its OWN money semantics that make a dedicated parser cleaner
// than forcing it through the header-map engine:
//   - g:price is "499.00 INR" — the currency is INLINE (deterministic, no page
//     fetch needed); a non-INR feed blocks at confirm like every other source.
//   - g:sale_price is the actual selling price; g:price is then the strike-through
//     MRP (the inverse of Shopify's price/compare-at).
//   - g:item_group_id groups variant items into one product.
// Money is still parsed by ParseMoney (deterministic) — never trusted as a number.

// ParseCatalogueUpload is the upload dispatcher: it sniffs the bytes and routes to
// the GMC XML parser, the GMC delimited parser, or the Shopify/Wix/Dukaan
// header-map parser (ParseShopifyCSV). It returns the detected currency ("INR"
// when a format carries none, so those imports are NOT gated).
func ParseCatalogueUpload(data []byte) ([]ImportedProduct, string, []Warning, error) {
	if len(data) > MaxCSVBytes {
		return nil, "", nil, fmt.Errorf("%w: exceeds the %dMB limit", ErrInvalidCSV, MaxCSVBytes>>20)
	}
	trimmed := bytes.TrimSpace(stripBOM(data))
	if looksLikeXML(trimmed) {
		return parseGMCXML(trimmed)
	}
	comma := detectDelimiter(trimmed)
	if isGMCHeader(trimmed, comma) {
		return parseGMCDelimited(data, comma)
	}
	// Fall back to the Shopify/Wix/Dukaan header-map parser (currency-less → INR).
	products, warnings, err := ParseShopifyCSV(data)
	if err != nil {
		return nil, "", nil, err
	}
	return products, "INR", warnings, nil
}

// looksLikeXML reports whether the payload opens as XML/RSS/Atom.
func looksLikeXML(b []byte) bool {
	s := strings.ToLower(string(b[:min(len(b), 200)]))
	return strings.HasPrefix(s, "<?xml") || strings.HasPrefix(s, "<rss") || strings.HasPrefix(s, "<feed")
}

// detectDelimiter picks tab when the header row contains one (GMC TSV), else comma.
func detectDelimiter(b []byte) rune {
	line := b
	if i := bytes.IndexByte(b, '\n'); i >= 0 {
		line = b[:i]
	}
	if bytes.ContainsRune(line, '\t') {
		return '\t'
	}
	return ','
}

// isGMCHeader reports whether the first row carries GMC-specific columns
// (item_group_id / image_link+availability / g:price) — the trigger to use the
// GMC semantics rather than the Shopify header map.
func isGMCHeader(b []byte, comma rune) bool {
	r := csv.NewReader(bytes.NewReader(b))
	r.Comma = comma
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	header, err := r.Read()
	if err != nil {
		return false
	}
	set := map[string]bool{}
	for _, h := range header {
		set[strings.ToLower(strings.TrimSpace(strings.TrimPrefix(h, "g:")))] = true
	}
	return set["item_group_id"] || (set["image_link"] && set["availability"]) || set["google_product_category"]
}

// gmcItem is the subset of a GMC item we map. Local-name xml tags match both the
// default RSS namespace (title/description/link) and the g: namespace (id/price/…).
type gmcItem struct {
	ID           string   `xml:"id"`
	Title        string   `xml:"title"`
	Description  string   `xml:"description"`
	Link         string   `xml:"link"`
	ImageLink    string   `xml:"image_link"`
	AddlImages   []string `xml:"additional_image_link"`
	Price        string   `xml:"price"`
	SalePrice    string   `xml:"sale_price"`
	Availability string   `xml:"availability"`
	ItemGroupID  string   `xml:"item_group_id"`
	ProductType  string   `xml:"product_type"`
	GoogleType   string   `xml:"google_product_category"`
	Size         string   `xml:"size"`
	Color        string   `xml:"color"`
}

// parseGMCXML decodes an RSS (channel>item) or Atom (entry) GMC feed.
func parseGMCXML(data []byte) ([]ImportedProduct, string, []Warning, error) {
	var feed struct {
		Items   []gmcItem `xml:"channel>item"`
		Entries []gmcItem `xml:"entry"`
	}
	if err := xml.Unmarshal(data, &feed); err != nil {
		return nil, "", nil, fmt.Errorf("%w: could not read the XML feed: %v", ErrInvalidCSV, err)
	}
	items := feed.Items
	if len(items) == 0 {
		items = feed.Entries
	}
	return gmcItemsToProducts(items)
}

// parseGMCDelimited reads a GMC TSV/CSV into items via a header map (g: prefixes
// tolerated), then shares the XML path's product mapping.
func parseGMCDelimited(data []byte, comma rune) ([]ImportedProduct, string, []Warning, error) {
	r := csv.NewReader(bytes.NewReader(stripBOM(data)))
	r.Comma = comma
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	header, err := r.Read()
	if err != nil {
		return nil, "", nil, fmt.Errorf("%w: could not read the header: %v", ErrInvalidCSV, err)
	}
	idx := map[string]int{}
	for i, h := range header {
		idx[strings.ToLower(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(h), "g:")))] = i
	}
	get := func(rec []string, name string) string {
		if i, ok := idx[name]; ok && i < len(rec) {
			return strings.TrimSpace(rec[i])
		}
		return ""
	}
	var items []gmcItem
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, "", nil, fmt.Errorf("%w: could not parse row: %v", ErrInvalidCSV, err)
		}
		it := gmcItem{
			ID: get(rec, "id"), Title: get(rec, "title"), Description: get(rec, "description"),
			Link: get(rec, "link"), ImageLink: get(rec, "image_link"), Price: get(rec, "price"),
			SalePrice: get(rec, "sale_price"), Availability: get(rec, "availability"),
			ItemGroupID: get(rec, "item_group_id"), ProductType: get(rec, "product_type"),
			GoogleType: get(rec, "google_product_category"), Size: get(rec, "size"), Color: get(rec, "color"),
		}
		if extra := get(rec, "additional_image_link"); extra != "" {
			it.AddlImages = strings.Split(extra, ",")
		}
		items = append(items, it)
	}
	return gmcItemsToProducts(items)
}

// gmcItemsToProducts groups items by item_group_id (variants) and maps each group
// to one product. Standalone items (no group id) each become their own product.
func gmcItemsToProducts(items []gmcItem) ([]ImportedProduct, string, []Warning, error) {
	if len(items) == 0 {
		return nil, "", nil, fmt.Errorf("%w: no products found", ErrInvalidCSV)
	}
	groups := map[string][]gmcItem{}
	var order []string
	for i, it := range items {
		key := strings.TrimSpace(it.ItemGroupID)
		if key == "" {
			key = "__id:" + firstNonEmpty(strings.TrimSpace(it.ID), strconv.Itoa(i))
		}
		if _, ok := groups[key]; !ok {
			order = append(order, key)
		}
		groups[key] = append(groups[key], it)
	}

	var out []ImportedProduct
	var warnings []Warning
	currency := ""
	for _, key := range order {
		p, cur := gmcProduct(groups[key], strings.HasPrefix(key, "__id:"))
		if currency == "" {
			currency = cur
		}
		out = append(out, p)
		if len(out) >= maxProducts {
			warnings = append(warnings, Warning{Code: WarnProductCap, Count: maxProducts,
				Message: fmt.Sprintf("catalogue capped at %d products", maxProducts)})
			break
		}
	}
	if currency == "" {
		currency = "INR" // a feed with no ISO code → assume INR (no gate)
	}
	return out, currency, warnings, nil
}

// gmcProduct maps one group (1 item, or N variant items) to a product. Selling
// price = sale_price else price; MRP = price when a sale price undercuts it.
func gmcProduct(items []gmcItem, standalone bool) (ImportedProduct, string) {
	base := items[0]
	p := ImportedProduct{
		Name:      sanitizeText(base.Title, maxNameRunes),
		Category:  sanitizeText(csvCategory(firstNonEmpty(base.ProductType, base.GoogleType), "", ""), maxCategoryRunes),
		Kind:      "product",
		SourceURL: sanitizeURL(base.Link),
	}
	if standalone {
		p.SourceID = sanitizeText(base.ID, maxCategoryRunes)
	} else {
		p.SourceID = sanitizeText(base.ItemGroupID, maxCategoryRunes)
	}
	desc, truncated := HTMLToText(base.Description, descriptionCapRunes)
	p.Description = desc
	if truncated {
		p.Warnings = append(p.Warnings, Warning{Code: WarnTruncated, Message: "description shortened to fit the catalogue"})
	}

	sell, currency := gmcMoney(firstNonEmpty(base.SalePrice, base.Price))
	p.PricePaise = sell
	if base.SalePrice != "" && base.Price != "" {
		if mrp, _ := gmcMoney(base.Price); mrp > sell {
			p.MRPPaise = mrp
		}
	}

	for _, src := range append([]string{base.ImageLink}, base.AddlImages...) {
		if len(p.ImageURLs) >= maxImagesPerProduct {
			break
		}
		if u := sanitizeURL(src); u != "" {
			p.ImageURLs = append(p.ImageURLs, u)
		}
	}

	if len(items) > 1 {
		vars := make([]rawVariant, 0, len(items))
		for _, it := range items {
			vp, _ := gmcMoney(firstNonEmpty(it.SalePrice, it.Price))
			rv := rawVariant{Available: gmcInStock(it.Availability)}
			rv.Opts[0] = sanitizeText(firstNonEmpty(joinSlash(it.Color, it.Size), it.Title), maxLabelRunes)
			rv.PricePaise = vp
			if it.SalePrice != "" && it.Price != "" {
				if m, _ := gmcMoney(it.Price); m > vp {
					rv.MRPPaise = m
				}
			}
			vars = append(vars, rv)
		}
		sq := squashVariants([]string{"Option", "", ""}, vars)
		if sq.BasePricePaise > 0 {
			p.PricePaise = sq.BasePricePaise
		}
		if sq.BaseMRPPaise > p.MRPPaise {
			p.MRPPaise = sq.BaseMRPPaise
		}
		p.Variants = sq.Group
		p.Stock = sq.Stock
		p.Warnings = append(p.Warnings, sq.Warnings...)
	} else if !gmcInStock(base.Availability) {
		p.Stock = "0"
	}

	if p.Name == "" {
		p.Name = sanitizeText(base.ID, maxNameRunes)
	}
	return p, currency
}

// reGMCCurrency extracts a trailing ISO-4217 code from a GMC price ("499.00 INR").
var reGMCCurrency = regexp.MustCompile(`([A-Za-z]{3})\s*$`)

// gmcMoney parses a GMC price string to paise (deterministic — ParseMoney stops
// at the currency word) and the trailing ISO currency code (uppercased, "" if none).
func gmcMoney(s string) (int64, string) {
	s = strings.TrimSpace(s)
	paise, _ := ParseMoney(s)
	currency := ""
	if m := reGMCCurrency.FindStringSubmatch(s); m != nil {
		currency = strings.ToUpper(m[1])
	}
	return paise, currency
}

// gmcInStock maps a GMC availability value to our stock model.
func gmcInStock(availability string) bool {
	a := strings.ToLower(strings.TrimSpace(availability))
	return a == "" || a == "in stock" || a == "in_stock" || a == "preorder" || a == "backorder"
}

// joinSlash joins the non-empty parts with " / " (variant labels like "Red / L").
func joinSlash(parts ...string) string {
	kept := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, " / ")
}
