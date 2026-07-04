package importer

import (
	"os"
	"strings"
	"testing"
)

// Legacy Shopify export headers (research §4.2 — many merchants hold old files).
const legacyCSV = `Handle,Title,Body (HTML),Vendor,Type,Tags,Option1 Name,Option1 Value,Variant SKU,Variant Inventory Qty,Variant Price,Variant Compare At Price,Image Src,Image Position
block-print-kurti,Block Print Kurti,"<p>Hand block printed.</p><ul><li>Pure cotton</li></ul>",IBP,Kurtis,"summer, cotton",Size,S,SKU-S,3,"1,299.00","1,799.00",https://cdn.shopify.com/kurti-1.jpg,1
block-print-kurti,,,,,,Size,M,SKU-M,4,"1,299.00","1,799.00",,
block-print-kurti,,,,,,Size,L,SKU-L,0,"1,399.00","1,899.00",https://cdn.shopify.com/kurti-2.jpg,2
brass-diya,Brass Diya,<p>Traditional diya.</p>,IBP,Decor,festive,,,SKU-D,10,249.00,,https://cdn.shopify.com/diya.jpg,1
`

// New-generation Shopify export headers (renamed columns, taxonomy category).
const newGenCSV = `Title,URL handle,Description,Vendor,Product category,Type,Tags,Status,SKU,Option1 name,Option1 value,Price,Compare-at price,Inventory quantity,Product image URL,Image position
Cotton Saree,cotton-saree,<p>Soft handloom saree.</p>,IBP,Apparel & Accessories > Clothing > Sarees,,sarees,active,SKU-1,Colour,Red,"2,499.00","2,999.00",5,https://cdn.shopify.com/saree-red.jpg,1
,cotton-saree,,,,,,,SKU-2,Colour,Blue,"2,499.00","2,999.00",2,https://cdn.shopify.com/saree-blue.jpg,2
Old Stock Lamp,old-lamp,<p>Vintage lamp.</p>,IBP,Home & Garden > Lighting,,decor,draft,SKU-3,,,999.00,,1,https://cdn.shopify.com/lamp.jpg,1
`

func TestParseLegacyCSV(t *testing.T) {
	prods, warnings, err := ParseShopifyCSV([]byte(legacyCSV))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("job warnings = %+v", warnings)
	}
	if len(prods) != 2 {
		t.Fatalf("products = %d, want 2 (rows grouped by handle)", len(prods))
	}

	k := prods[0]
	if k.Name != "Block Print Kurti" || k.SourceID != "block-print-kurti" {
		t.Fatalf("first product = %+v", k)
	}
	if k.PricePaise != 129900 || k.MRPPaise != 179900 {
		t.Errorf("money = %d/%d, want 129900/179900", k.PricePaise, k.MRPPaise)
	}
	if k.Category != "Kurtis" {
		t.Errorf("category = %q (legacy Type column)", k.Category)
	}
	if !strings.Contains(k.Description, "• Pure cotton") {
		t.Errorf("description = %q", k.Description)
	}
	// 3 same-handle rows → 3 size options; CSV carries REAL quantities.
	if k.Variants.Name != "Size" || len(k.Variants.Options) != 3 {
		t.Fatalf("variants = %+v", k.Variants)
	}
	if k.Variants.Options[2].Stock != "0" { // L qty 0
		t.Errorf("L stock = %q, want 0", k.Variants.Options[2].Stock)
	}
	if k.Stock != "7" { // 3 + 4 + 0
		t.Errorf("stock = %q, want 7 (summed quantities)", k.Stock)
	}
	// Two images across the group's rows, position-ordered.
	if len(k.ImageURLs) != 2 || k.ImageURLs[0] != "https://cdn.shopify.com/kurti-1.jpg" {
		t.Errorf("images = %+v", k.ImageURLs)
	}

	d := prods[1]
	if d.Name != "Brass Diya" || d.PricePaise != 24900 || len(d.Variants.Options) != 0 {
		t.Fatalf("second product = %+v", d)
	}
	if d.Stock != "10" {
		t.Errorf("diya stock = %q", d.Stock)
	}
}

func TestParseNewGenCSV(t *testing.T) {
	prods, _, err := ParseShopifyCSV([]byte(newGenCSV))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(prods) != 2 {
		t.Fatalf("products = %d, want 2", len(prods))
	}
	s := prods[0]
	if s.Name != "Cotton Saree" || s.PricePaise != 249900 || s.MRPPaise != 299900 {
		t.Fatalf("saree = %+v", s)
	}
	// Taxonomy path → last segment.
	if s.Category != "Sarees" {
		t.Errorf("category = %q, want Sarees", s.Category)
	}
	if s.Variants.Name != "Colour" || len(s.Variants.Options) != 2 {
		t.Fatalf("variants = %+v", s.Variants)
	}
	if s.Stock != "7" { // 5 + 2
		t.Errorf("stock = %q", s.Stock)
	}
	if len(s.ImageURLs) != 2 {
		t.Errorf("images = %+v", s.ImageURLs)
	}

	// The draft product still imports but carries a status warning so the
	// preview UI can flag/deselect it.
	lamp := prods[1]
	if !hasWarnCode(lamp.Warnings, WarnRowStatus) {
		t.Errorf("draft product missing status warning: %+v", lamp.Warnings)
	}
}

// CSV text fields are sanitized for markup (XSS defense) but NON-destructively
// for formula chars: an HTML payload is neutralized, while a legitimate leading
// "-"/"+" ("-XL", "-20% Off") is PRESERVED (deleting it mangles real data; the
// spreadsheet-formula concern belongs at a CSV-export sink, which doesn't exist).
func TestCSVTextSanitized(t *testing.T) {
	csv := `Handle,Title,Body (HTML),Type,Option1 Name,Option1 Value,Variant Price,Image Src
evil,"</script><script>alert(1)</script>Kurti","<b>desc</b>","<img src=x>",Size,-XL,199.00,https://cdn.example/x.jpg
evil,,,,,-L,219.00,
promo,"-20% Off Saree","Nice",Ethnic,Size,S,299.00,https://cdn.example/y.jpg
`
	prods, _, err := ParseShopifyCSV([]byte(csv))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	p := prods[0]
	// No angle brackets survive into name/category/label/group (JSON-LD safety).
	for field, val := range map[string]string{
		"name": p.Name, "category": p.Category, "group name": p.Variants.Name,
	} {
		if strings.ContainsAny(val, "<>") {
			t.Errorf("%s retained an angle bracket: %q", field, val)
		}
	}
	if strings.Contains(p.Name, "script") == false && p.Name == "" {
		t.Errorf("name should keep its non-markup text, got %q", p.Name)
	}
	for _, o := range p.Variants.Options {
		if strings.ContainsAny(o.Label, "<>") {
			t.Errorf("variant label retained markup: %q", o.Label)
		}
	}
	// Non-destructive: the legitimate leading "-" values are PRESERVED.
	if len(p.Variants.Options) != 2 || p.Variants.Options[0].Label != "-XL" {
		t.Errorf("variant labels mangled: %+v", p.Variants.Options)
	}
	if promo := prods[1]; promo.Name != "-20% Off Saree" {
		t.Errorf("legit leading-'-' name mangled: %q", promo.Name)
	}
	if p.PricePaise != 19900 {
		t.Errorf("price = %d", p.PricePaise)
	}
}

func TestCSVRejectsUnknownShape(t *testing.T) {
	if _, _, err := ParseShopifyCSV([]byte("a,b,c\n1,2,3\n")); err == nil {
		t.Fatal("random CSV accepted")
	}
	if _, _, err := ParseShopifyCSV([]byte("")); err == nil {
		t.Fatal("empty CSV accepted")
	}
}

func TestCSVSizeCap(t *testing.T) {
	big := make([]byte, MaxCSVBytes+1)
	if _, _, err := ParseShopifyCSV(big); err == nil {
		t.Fatal("oversized CSV accepted")
	}
}

func TestCSVHandlesBOM(t *testing.T) {
	withBOM := append([]byte{0xEF, 0xBB, 0xBF}, []byte(legacyCSV)...)
	prods, _, err := ParseShopifyCSV(withBOM)
	if err != nil || len(prods) != 2 {
		t.Fatalf("BOM CSV: %v (%d products)", err, len(prods))
	}
}

func TestSanitizeText(t *testing.T) {
	cases := map[string]string{
		`</script><script>alert(1)</script>Kurti`: "alert(1) Kurti", // tags → spaces, residual text kept, no <>
		`A <b>bold</b> name`:                      "A bold name",
		`&lt;script&gt;evil`:                      "scriptevil", // entity-encoded tag decoded then <> dropped
		"-20% Off":                                "-20% Off",   // NON-destructive: leading '-' preserved
		"+GST extra":                              "+GST extra", // leading '+' preserved
		"=SUM(1)":                                 "=SUM(1)",    // leading '=' preserved (no export sink)
		"  spaced   out  ":                        "spaced out", // whitespace collapsed
		"₹ fine":                                  "₹ fine",
		"":                                        "",
	}
	for in, want := range cases {
		if got := sanitizeText(in, 200); got != want {
			t.Errorf("sanitizeText(%q) = %q, want %q", in, got, want)
		}
	}
	// Length cap is rune-safe.
	long := strings.Repeat("₹", 300)
	if got := sanitizeText(long, 50); len([]rune(got)) != 50 {
		t.Errorf("cap = %d runes, want 50", len([]rune(got)))
	}
}

// TestSampleProductsCSVFile pins the downloadable sample (web/public/samples/
// products-sample.csv — the "Download sample CSV" link in the product import
// modal) to what ParseShopifyCSV actually accepts. If the header contract
// changes, this fails and the sample must be updated with it.
func TestSampleProductsCSVFile(t *testing.T) {
	data, err := os.ReadFile("../../web/public/samples/products-sample.csv")
	if err != nil {
		t.Fatalf("sample CSV missing: %v", err)
	}
	products, warnings, err := ParseShopifyCSV(data)
	if err != nil {
		t.Fatalf("sample must parse cleanly: %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("sample must have zero job warnings, got: %v", warnings)
	}
	if len(products) != 3 {
		t.Fatalf("products = %d, want 3", len(products))
	}
	kurta := products[0]
	if kurta.Name != "Blue Cotton Kurta" {
		t.Errorf("name = %q", kurta.Name)
	}
	if kurta.PricePaise != 79900 || kurta.MRPPaise != 99900 {
		t.Errorf("price/mrp = %d/%d paise, want 79900/99900", kurta.PricePaise, kurta.MRPPaise)
	}
	if kurta.Category != "Clothing" { // taxonomy path → last segment
		t.Errorf("category = %q, want Clothing", kurta.Category)
	}
	if kurta.Stock != "25" {
		t.Errorf("stock = %q, want \"25\"", kurta.Stock)
	}
	if len(kurta.ImageURLs) != 1 {
		t.Errorf("images = %v, want 1 url", kurta.ImageURLs)
	}
	for i, p := range products {
		if len(p.Warnings) != 0 {
			t.Errorf("row %d has warnings: %v (sample rows must be clean)", i, p.Warnings)
		}
	}
}
