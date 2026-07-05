package importer

import (
	"strings"
	"testing"
)

// Wix export: handleId groups rows, name/collection/productImageUrl columns, and
// several image URLs packed into one ";"-joined cell.
func TestParseWixCSV(t *testing.T) {
	csv := `handleId,fieldType,name,description,productImageUrl,collection,sku,price,inventory,visible
kurti,Product,Block Kurti,<p>Soft cotton.</p>,https://cdn/a.jpg;https://cdn/b.jpg,Ethnic Wear,K1,1299,5,true
saree,Product,Silk Saree,<p>Handloom.</p>,https://cdn/s.jpg,Sarees,S1,2499,0,false
`
	prods, currency, _, err := ParseCatalogueUpload([]byte(csv))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if currency != "INR" {
		t.Errorf("currency = %q, want INR (delimited exports carry none)", currency)
	}
	if len(prods) != 2 {
		t.Fatalf("products = %d, want 2", len(prods))
	}
	k := prods[0]
	if k.Name != "Block Kurti" || k.SourceID != "kurti" || k.PricePaise != 129900 {
		t.Fatalf("kurti = %+v", k)
	}
	if k.Category != "Ethnic Wear" {
		t.Errorf("category = %q, want the Wix collection", k.Category)
	}
	if len(k.ImageURLs) != 2 { // ";"-joined cell split
		t.Errorf("images = %v, want 2 from the ';'-joined cell", k.ImageURLs)
	}
	// visible=false → a status warning (not mistaken for active).
	if !hasWarnCode(prods[1].Warnings, WarnRowStatus) {
		t.Errorf("not-visible product missing status warning: %+v", prods[1].Warnings)
	}
}

// Dukaan export: no handle column at all — each row is its own product.
func TestParseDukaanCSV(t *testing.T) {
	csv := `name,description,price,mrp,category,image url,stock
Brass Diya,Traditional diya,249,299,Decor,https://cdn/d.jpg,10
Cotton Bag,Eco-friendly bag,199,,Bags,https://cdn/b.jpg,5
`
	prods, _, _, err := ParseCatalogueUpload([]byte(csv))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(prods) != 2 {
		t.Fatalf("products = %d, want 2 (one per row, handle-less)", len(prods))
	}
	d := prods[0]
	if d.Name != "Brass Diya" || d.PricePaise != 24900 || d.MRPPaise != 29900 {
		t.Fatalf("diya = %+v", d)
	}
	if d.Category != "Decor" || len(d.ImageURLs) != 1 {
		t.Errorf("category/image: %q %v", d.Category, d.ImageURLs)
	}
	// No stable id column → unkeyed (re-import would duplicate; the import phase warns).
	if d.SourceID != "" {
		t.Errorf("handle-less row should be unkeyed, got SourceID %q", d.SourceID)
	}
}

// GMC RSS/XML: g: namespace, item_group_id variant grouping, sale_price is the
// selling price and price becomes the MRP, currency inline in g:price.
func TestParseGMCXML(t *testing.T) {
	feed := `<?xml version="1.0"?>
<rss xmlns:g="http://base.google.com/ns/1.0"><channel>
  <item>
    <g:id>SKU1</g:id><title>Cotton Kurta</title><description>Soft cotton</description>
    <link>https://shop/kurta</link><g:image_link>https://cdn/kurta.jpg</g:image_link>
    <g:price>999.00 INR</g:price><g:sale_price>799.00 INR</g:sale_price>
    <g:availability>in stock</g:availability><g:item_group_id>KURTA</g:item_group_id>
    <g:size>M</g:size><g:product_type>Apparel &gt; Kurtas</g:product_type>
  </item>
  <item>
    <g:id>SKU2</g:id><title>Cotton Kurta</title><g:price>1099.00 INR</g:price>
    <g:availability>in stock</g:availability><g:item_group_id>KURTA</g:item_group_id><g:size>L</g:size>
  </item>
</channel></rss>`
	prods, currency, warnings, err := parseGMCXML([]byte(feed))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	_ = warnings
	if currency != "INR" {
		t.Errorf("currency = %q, want INR (from g:price)", currency)
	}
	if len(prods) != 1 {
		t.Fatalf("products = %d, want 1 (grouped by item_group_id)", len(prods))
	}
	p := prods[0]
	if p.Name != "Cotton Kurta" || p.SourceID != "KURTA" {
		t.Fatalf("product = %+v", p)
	}
	if p.PricePaise != 79900 || p.MRPPaise != 99900 {
		t.Errorf("price/mrp = %d/%d, want 79900/99900 (sale_price sells, price=MRP)", p.PricePaise, p.MRPPaise)
	}
	if p.Category != "Kurtas" {
		t.Errorf("category = %q, want Kurtas (last product_type segment)", p.Category)
	}
	if len(p.Variants.Options) != 2 {
		t.Fatalf("variants = %+v, want M + L", p.Variants)
	}
}

// GMC TSV: tab-delimited, g: prefixes tolerated, currency inline. A non-INR feed
// surfaces the currency for the confirm-time gate.
func TestParseGMCTSV(t *testing.T) {
	tsv := "g:id\ttitle\tg:price\timage_link\tavailability\titem_group_id\tproduct_type\n" +
		"P1\tLeather Wallet\t49.00 USD\thttps://cdn/w.jpg\tin stock\t\tAccessories\n"
	prods, currency, _, err := ParseCatalogueUpload([]byte(tsv))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if currency != "USD" {
		t.Fatalf("currency = %q, want USD (blocks the confirm gate)", currency)
	}
	if len(prods) != 1 || prods[0].Name != "Leather Wallet" || prods[0].PricePaise != 4900 {
		t.Fatalf("gmc tsv product = %+v", prods)
	}
	if prods[0].SourceID != "P1" { // standalone item → id key
		t.Errorf("source id = %q, want P1", prods[0].SourceID)
	}
}

// gmcMoney extracts the trailing ISO code and parses the number deterministically.
func TestGMCMoney(t *testing.T) {
	cases := map[string]struct {
		paise int64
		cur   string
	}{
		"499.00 INR": {49900, "INR"},
		"1,299 INR":  {129900, "INR"},
		"49.00 USD":  {4900, "USD"},
		"250":        {25000, ""}, // no code → currency "" (defaults to INR at the feed level)
	}
	for in, want := range cases {
		p, c := gmcMoney(in)
		if p != want.paise || c != want.cur {
			t.Errorf("gmcMoney(%q) = %d,%q want %d,%q", in, p, c, want.paise, want.cur)
		}
	}
}

// ADVERSARIAL: a hostile GMC feed with markup in the title must not carry it into
// the catalogue (same JSON-LD/XSS defense at ingest as every other source).
func TestGMCSanitizesMarkup(t *testing.T) {
	feed := `<?xml version="1.0"?><rss xmlns:g="http://base.google.com/ns/1.0"><channel><item>
	  <g:id>X</g:id><title>&lt;script&gt;alert(1)&lt;/script&gt;Kurti</title>
	  <g:price>100 INR</g:price></item></channel></rss>`
	prods, _, _, err := parseGMCXML([]byte(feed))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if strings.ContainsAny(prods[0].Name, "<>") || strings.Contains(strings.ToLower(prods[0].Name), "</script") {
		t.Errorf("markup survived into GMC name: %q", prods[0].Name)
	}
}

// MONEY BUG (Dukaan/Wix): when a row has BOTH a bare Price column (the MRP) AND a
// Discounted/Sale/Selling-Price column (what the customer pays), the SELLING price
// must come from the discount column — reading the bare Price overcharges, and
// onboarding auto-confirms without a per-row preview. The bare Price becomes the
// strike-through MRP. Shopify's Price(=selling)+Compare-at(=MRP) stays correct.
func TestCSVSellingPriceResolution(t *testing.T) {
	cases := map[string]struct {
		csv       string
		wantPrice int64
		wantMRP   int64
	}{
		// Dukaan: Price is the MRP, Discounted Price is the real selling price.
		"dukaan discounted": {
			"name,price,discounted price,category\nBrass Diya,299,249,Decor\n",
			24900, 29900,
		},
		// Explicit Selling Price + Market Price columns (no bare Price at all).
		"selling + market": {
			"name,selling price,market price\nCotton Kurta,249,299\n",
			24900, 29900,
		},
		// Discount column PRESENT but empty on this row → the bare Price sells, no MRP.
		"empty discount cell": {
			"name,price,discounted price\nPlain Item,199,\n",
			19900, 0,
		},
		// Shopify: Price is the selling price, Compare-at is the MRP (unchanged).
		"shopify price + compare-at": {
			"Handle,Title,Price,Compare-at price\nkurti,Kurti,249,299\n",
			24900, 29900,
		},
	}
	for name, c := range cases {
		prods, _, _, err := ParseCatalogueUpload([]byte(c.csv))
		if err != nil {
			t.Fatalf("%s: parse: %v", name, err)
		}
		if len(prods) != 1 {
			t.Fatalf("%s: products = %d, want 1", name, len(prods))
		}
		if prods[0].PricePaise != c.wantPrice || prods[0].MRPPaise != c.wantMRP {
			t.Errorf("%s: price/mrp = %d/%d, want %d/%d (selling must not read the MRP column)",
				name, prods[0].PricePaise, prods[0].MRPPaise, c.wantPrice, c.wantMRP)
		}
	}
}

// The existing Shopify CSV paths still route correctly through the new dispatcher.
func TestDispatcherKeepsShopifyCSV(t *testing.T) {
	prods, currency, _, err := ParseCatalogueUpload([]byte(legacyCSV))
	if err != nil || len(prods) != 2 || currency != "INR" {
		t.Fatalf("shopify legacy via dispatcher: %v (%d products, currency %q)", err, len(prods), currency)
	}
}
