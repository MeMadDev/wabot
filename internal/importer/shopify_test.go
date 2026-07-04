package importer

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// allbirdsFixture is handcrafted from the live response captured in
// PRODUCT_IMPORT_RESEARCH §2 (2026-07-04) — the shapes the parser must survive.
const allbirdsFixture = `{"products":[{
  "id":7205181653072,
  "title":"Men's Cruiser Terralux - Anthracite (Dark Gum Sole)",
  "handle":"mens-cruiser-terralux-anthracite",
  "body_html":"<p>Crafted using bio-fabrication, designed for movement…</p><ul><li>Machine washable</li></ul>",
  "published_at":"2026-06-30T18:04:23-07:00","updated_at":"2026-07-04T07:58:41-07:00",
  "vendor":"Allbirds","product_type":"Shoes","tags":["mens","terralux"],
  "variants":[
    {"id":41271112466512,"title":"8","option1":"8","option2":null,"option3":null,
     "sku":"A12400M080","available":false,"price":"135.00","grams":877,
     "compare_at_price":null,"position":1},
    {"id":41271112466513,"title":"9","option1":"9","option2":null,"option3":null,
     "sku":"A12400M090","available":true,"price":"135.00","grams":880,
     "compare_at_price":"150.00","position":2}
  ],
  "images":[
    {"id":2,"src":"https://cdn.shopify.com/s/files/1/x/second.png?v=173","width":2000,"height":2000,"position":2,"variant_ids":[]},
    {"id":1,"src":"https://cdn.shopify.com/s/files/1/x/first.png?v=170","width":2000,"height":2000,"position":1,"variant_ids":[]}
  ],
  "options":[{"name":"Size","position":1,"values":["8","9"]}]
}]}`

func TestNormalizeShopifyAllbirdsShape(t *testing.T) {
	var payload struct {
		Products []shopifyProduct `json:"products"`
	}
	if err := json.Unmarshal([]byte(allbirdsFixture), &payload); err != nil {
		t.Fatalf("fixture: %v", err)
	}
	p := normalizeShopify("https://www.allbirds.com", payload.Products[0])

	if p.Name != "Men's Cruiser Terralux - Anthracite (Dark Gum Sole)" {
		t.Errorf("name = %q", p.Name)
	}
	if p.PricePaise != 13500 {
		t.Errorf("price = %d, want 13500", p.PricePaise)
	}
	if p.Category != "Shoes" {
		t.Errorf("category = %q, want product_type", p.Category)
	}
	if p.SourceID != "7205181653072" {
		t.Errorf("source id = %q", p.SourceID)
	}
	if p.SourceURL != "https://www.allbirds.com/products/mens-cruiser-terralux-anthracite" {
		t.Errorf("source url = %q", p.SourceURL)
	}
	if !strings.Contains(p.Description, "Crafted using bio-fabrication") ||
		!strings.Contains(p.Description, "• Machine washable") {
		t.Errorf("description = %q", p.Description)
	}
	// Images: position order (1 before 2), CDN resize param appended with &.
	if len(p.ImageURLs) != 2 ||
		p.ImageURLs[0] != "https://cdn.shopify.com/s/files/1/x/first.png?v=170&width=1024" {
		t.Errorf("images = %+v", p.ImageURLs)
	}
	// One real option axis → direct group; unavailable size marked sold out.
	if p.Variants.Name != "Size" || len(p.Variants.Options) != 2 {
		t.Fatalf("variants = %+v", p.Variants)
	}
	if p.Variants.Options[0].Stock != "0" || p.Variants.Options[1].Stock != "" {
		t.Errorf("variant stock = %+v", p.Variants.Options)
	}
	// One variant available → product not sold out; quantities aren't public.
	if p.Stock != "" {
		t.Errorf("stock = %q, want untracked", p.Stock)
	}
	if p.Kind != "product" {
		t.Errorf("kind = %q", p.Kind)
	}
}

// Tags arrive as an array on products.json but as a comma string on other
// Shopify surfaces — both must feed the category fallback.
func TestFirstTagBothShapes(t *testing.T) {
	if got := firstTag(json.RawMessage(`["", " kurti ", "cotton"]`)); got != "kurti" {
		t.Errorf("array tags → %q", got)
	}
	if got := firstTag(json.RawMessage(`"kurti, cotton"`)); got != "kurti" {
		t.Errorf("string tags → %q", got)
	}
	if got := firstTag(nil); got != "" {
		t.Errorf("nil tags → %q", got)
	}
}

func TestWithWidthParam(t *testing.T) {
	if got := withWidthParam("https://cdn.shopify.com/a.png?v=1", 1024); got != "https://cdn.shopify.com/a.png?v=1&width=1024" {
		t.Errorf("existing query: %q", got)
	}
	if got := withWidthParam("https://cdn.shopify.com/a.png", 1024); got != "https://cdn.shopify.com/a.png?width=1024" {
		t.Errorf("no query: %q", got)
	}
}

// shopifyTestServer serves a synthetic paginated store: pages of `sizes[i]`
// products each; requests beyond the last page return an empty products array.
func shopifyTestServer(t *testing.T, sizes []int, requireBrowserUA bool) (*httptest.Server, *[]string) {
	t.Helper()
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.String())
		if requireBrowserUA && r.Header.Get("User-Agent") == importerUA {
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, "<html>Checking your browser…</html>") // WAF challenge shape
			return
		}
		q := r.URL.Query()
		page := 1
		fmt.Sscanf(q.Get("page"), "%d", &page)
		n := 0
		if page-1 < len(sizes) {
			n = sizes[page-1]
		}
		prods := make([]map[string]any, 0, n)
		for i := 0; i < n; i++ {
			id := page*100000 + i
			prods = append(prods, map[string]any{
				"id": id, "title": fmt.Sprintf("Product %d", id), "handle": fmt.Sprintf("product-%d", id),
				"product_type": "Things",
				"variants": []map[string]any{
					{"option1": "Default Title", "price": "249.00", "available": true},
				},
				"options": []map[string]any{{"name": "Title", "position": 1, "values": []string{"Default Title"}}},
			})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"products": prods})
	}))
	return srv, &paths
}

// Pagination until the short/empty page (verified behavior, research §2).
func TestShopifyFetchAllPaginates(t *testing.T) {
	srv, paths := shopifyTestServer(t, []int{shopifyPageLimit, shopifyPageLimit, 40}, false)
	defer srv.Close()
	c := NewSafeClient(maxPageBytes, nil)
	allowTestServer(c, srv)

	var checkpoints []int
	f := &shopifyFetcher{client: c, origin: srv.URL, interval: 0, onPage: func(p int) { checkpoints = append(checkpoints, p) }}
	prods, warnings, err := f.fetchAll(context.Background())
	if err != nil {
		t.Fatalf("fetchAll: %v", err)
	}
	if len(prods) != 2*shopifyPageLimit+40 {
		t.Fatalf("products = %d, want %d", len(prods), 2*shopifyPageLimit+40)
	}
	if len(*paths) != 3 { // the short page 3 ends the run — page 4 never requested
		t.Fatalf("requests = %v", *paths)
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings = %+v", warnings)
	}
	if len(checkpoints) != 3 || checkpoints[2] != 3 {
		t.Fatalf("checkpoints = %v", checkpoints)
	}
}

// A challenge page for the honest UA downgrades to the browser UA once and the
// run completes (research §7 risk 1).
func TestShopifyFetchBrowserUARetry(t *testing.T) {
	srv, _ := shopifyTestServer(t, []int{3}, true)
	defer srv.Close()
	c := NewSafeClient(maxPageBytes, nil)
	allowTestServer(c, srv)
	f := &shopifyFetcher{client: c, origin: srv.URL, interval: 0}
	prods, _, err := f.fetchAll(context.Background())
	if err != nil {
		t.Fatalf("fetchAll with UA retry: %v", err)
	}
	if len(prods) != 3 {
		t.Fatalf("products = %d, want 3", len(prods))
	}
}

// The product cap truncates a huge catalogue with a warning.
func TestShopifyFetchProductCap(t *testing.T) {
	pages := make([]int, maxPages)
	for i := range pages {
		pages[i] = shopifyPageLimit
	}
	srv, _ := shopifyTestServer(t, pages, false)
	defer srv.Close()
	c := NewSafeClient(maxPageBytes, nil)
	allowTestServer(c, srv)
	f := &shopifyFetcher{client: c, origin: srv.URL, interval: 0}
	prods, warnings, err := f.fetchAll(context.Background())
	if err != nil {
		t.Fatalf("fetchAll: %v", err)
	}
	if len(prods) != maxProducts {
		t.Fatalf("products = %d, want cap %d", len(prods), maxProducts)
	}
	if !hasWarnCode(warnings, WarnProductCap) {
		t.Fatalf("expected product-cap warning, got %+v", warnings)
	}
}

// Detection: a products.json with a products array IS the detector; a non-JSON
// wall without the cdn fingerprint is unsupported.
func TestDetectShopify(t *testing.T) {
	srv, _ := shopifyTestServer(t, []int{1}, false)
	defer srv.Close()
	c := NewSafeClient(maxPageBytes, nil)
	allowTestServer(c, srv)
	got, err := Detect(context.Background(), c, srv.URL)
	if err != nil || got != PlatformShopify {
		t.Fatalf("Detect = %q, %v", got, err)
	}
}

func TestDetectUnsupported(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "<html>just a website</html>")
	}))
	defer srv.Close()
	c := NewSafeClient(maxPageBytes, nil)
	allowTestServer(c, srv)
	_, err := Detect(context.Background(), c, srv.URL)
	if err != ErrUnsupportedPlatform {
		t.Fatalf("Detect err = %v, want ErrUnsupportedPlatform", err)
	}
}

// The homepage cdn.shopify.com sniff corroborates when products.json is walled.
func TestDetectShopifyByHomepageSniff(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/products.json") {
			w.WriteHeader(http.StatusForbidden) // walled
			return
		}
		fmt.Fprint(w, `<html><img src="https://cdn.shopify.com/s/files/logo.png"></html>`)
	}))
	defer srv.Close()
	c := NewSafeClient(maxPageBytes, nil)
	allowTestServer(c, srv)
	got, err := Detect(context.Background(), c, srv.URL)
	if err != nil || got != PlatformShopify {
		t.Fatalf("Detect = %q, %v", got, err)
	}
}

// Currency detection reads JSON-LD first, then OG tags, in either attribute order.
func TestDetectCurrency(t *testing.T) {
	cases := []struct {
		html string
		want string
	}{
		{`<script type="application/ld+json">{"@type":"Product","offers":{"priceCurrency":"INR","price":"149.0"}}</script>`, "INR"},
		{`<meta property="og:price:currency" content="USD">`, "USD"},
		{`<meta property="product:price:currency" content="INR">`, "INR"},
		{`<meta content="USD" property="product:price:currency">`, "USD"}, // attrs reversed
		{`<html>no currency anywhere</html>`, ""},
	}
	for _, cse := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, cse.html)
		}))
		c := NewSafeClient(maxPageBytes, nil)
		allowTestServer(c, srv)
		got := detectCurrency(context.Background(), c, srv.URL+"/products/x")
		srv.Close()
		if got != cse.want {
			t.Errorf("detectCurrency(%q) = %q, want %q", cse.html, got, cse.want)
		}
	}
}

func TestNormalizeOrigin(t *testing.T) {
	cases := []struct {
		in, want string
		ok       bool
	}{
		{"mystore.com/collections/all", "https://mystore.com", true},
		{"https://MyStore.com/page?x=1", "https://mystore.com", true}, // hosts lowercase via url.Parse? see assert below
		{"http://shop.example.in", "http://shop.example.in", true},
		{"ftp://x.com", "", false},
		{"http://user:pw@x.com", "", false},
		{"http://127.0.0.1/", "", false},
		{"", "", false},
	}
	for _, c := range cases {
		got, err := NormalizeOrigin(c.in)
		if c.ok && err != nil {
			t.Errorf("NormalizeOrigin(%q): %v", c.in, err)
			continue
		}
		if !c.ok {
			if err == nil {
				t.Errorf("NormalizeOrigin(%q) = %q, want error", c.in, got)
			}
			continue
		}
		// Compare case-insensitively on the host (Go keeps the host's case as given).
		if !strings.EqualFold(got, c.want) {
			t.Errorf("NormalizeOrigin(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	if _, err := NormalizeOrigin("https://x.com/" + strings.Repeat("a", 4000)); err != nil {
		t.Log("long paths are fine — length is capped at the service layer")
	}
}

func TestFetchProductsPageRejectsNonJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "<html>password page</html>")
	}))
	defer srv.Close()
	c := NewSafeClient(maxPageBytes, nil)
	allowTestServer(c, srv)
	if _, ok := fetchProductsPage(context.Background(), c, srv.URL, 1, 1, importerUA); ok {
		t.Fatal("HTML accepted as a products page")
	}
}
