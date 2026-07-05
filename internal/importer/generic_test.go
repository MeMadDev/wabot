package importer

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/llm"
)

// countingProvider is a stub llm.Provider that counts GenerateJSON calls and
// always returns a valid product, so the AI-tier fan-out cap can be exercised.
type countingProvider struct{ calls int }

func (c *countingProvider) Generate(context.Context, string, []llm.Message, string) (string, int, error) {
	return "", 0, nil
}
func (c *countingProvider) GenerateJSON(context.Context, string, []llm.Message, string) (string, int, error) {
	c.calls++
	return `{"name":"Thing","price":"100","currency":"INR"}`, 0, nil
}

// LOW-2: a no-structured-data site must not run the Gemini extractor on more than
// maxAIExtractions pages per job — past the cap it stops and flags aiCapped.
func TestGenericAIExtractionCapped(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `<html><body><h1>A product</h1><p>no structured data here</p></body></html>`)
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	client := NewSafeClient(maxPageBytes, nil)
	client.allowHosts = map[string]bool{u.Host: true}

	prov := &countingProvider{}
	f := &genericFetcher{client: client, origin: srv.URL, provider: prov}
	for i := 0; i < maxAIExtractions+5; i++ {
		f.fetchOne(context.Background(), srv.URL+"/product/x")
	}
	if prov.calls != maxAIExtractions {
		t.Fatalf("AI called %d times, want capped at %d", prov.calls, maxAIExtractions)
	}
	if !f.aiCapped {
		t.Error("aiCapped not set after exhausting the AI budget")
	}
}

// JSON-LD extraction must survive the shape chaos: @graph wrappers, arrays,
// capitalized "Offers" (Wix), AggregateOffer, and image objects.
func TestExtractJSONLDProduct(t *testing.T) {
	cases := map[string]struct {
		html      string
		wantName  string
		wantPrice string
		wantCur   string
	}{
		"basic offer": {
			`<script type="application/ld+json">{"@type":"Product","name":"Kurti","offers":{"@type":"Offer","price":"1299.00","priceCurrency":"INR"}}</script>`,
			"Kurti", "1299.00", "INR",
		},
		"@graph wrapper": {
			`<script type="application/ld+json">{"@context":"x","@graph":[{"@type":"WebPage"},{"@type":"Product","name":"Saree","offers":{"price":"2499","priceCurrency":"INR"}}]}</script>`,
			"Saree", "2499", "INR",
		},
		"array of nodes + array type": {
			`<script type="application/ld+json">[{"@type":["Thing","Product"],"name":"Diya","offers":[{"price":"249","priceCurrency":"INR"},{"price":"199","priceCurrency":"INR"}]}]</script>`,
			"Diya", "199", "INR", // lowest offer wins
		},
		"capitalized Offers (Wix) + AggregateOffer": {
			`<script type="application/ld+json">{"@type":"product","name":"Lamp","Offers":{"@type":"AggregateOffer","lowPrice":"999","priceCurrency":"USD"}}</script>`,
			"Lamp", "999", "USD",
		},
	}
	for name, c := range cases {
		ex, ok := extractJSONLDProduct(c.html)
		if !ok {
			t.Errorf("%s: no product extracted", name)
			continue
		}
		if ex.Name != c.wantName || ex.PriceRaw != c.wantPrice || strings.EqualFold(ex.Currency, c.wantCur) == false {
			t.Errorf("%s: got name=%q price=%q cur=%q", name, ex.Name, ex.PriceRaw, ex.Currency)
		}
	}
}

// ADVERSARIAL (ticket): a JSON-LD "name" carrying </script><script>/HTML must be
// neutralized at ingest — no angle brackets, no </script breakout — exactly like
// the Shopify/CSV paths. Money is still parsed deterministically.
func TestGenericJSONLDMarkupSanitized(t *testing.T) {
	// Valid HTML escapes </script> inside a script block as <\/script> (a raw
	// </script> would truncate the block for the browser AND for us — safely
	// yielding no product). The < / <\/ forms decode to real markup, which
	// must then be neutralized at ingest.
	html := `<script type="application/ld+json">{"@type":"Product",
	  "name":"<\/script><img src=x onerror=alert(document.domain)>Kurti",
	  "description":"<b>desc<\/b><script>alert(1)<\/script>",
	  "category":"<svg/>Ethnic",
	  "offers":{"price":"1,299.00","priceCurrency":"INR"}}</script>`
	ex, ok := extractJSONLDProduct(html)
	if !ok {
		t.Fatal("extraction failed")
	}
	p := normalizeExtracted("https://shop.example/product/kurti", ex, false)
	for label, v := range map[string]string{"name": p.Name, "category": p.Category, "description": p.Description} {
		if strings.ContainsAny(v, "<>") {
			t.Errorf("%s kept an angle bracket: %q", label, v)
		}
		if strings.Contains(strings.ToLower(v), "</script") {
			t.Errorf("%s kept </script: %q", label, v)
		}
	}
	if p.PricePaise != 129900 {
		t.Errorf("price = %d, want 129900 (comma-formatted, deterministic)", p.PricePaise)
	}
	if p.Name == "" {
		t.Error("name emptied entirely — should keep its non-markup text")
	}
}

// OG product tiers extract only when a price is present (a title alone is on every page).
func TestExtractOGProduct(t *testing.T) {
	meta := parseMetaTags(`<meta property="og:title" content="Dukaan Item">
	  <meta property="product:price:amount" content="249">
	  <meta property="product:price:currency" content="INR">
	  <meta property="og:image" content="https://cdn/x.jpg">`)
	ex, ok := extractOGProduct(meta)
	if !ok || ex.Name != "Dukaan Item" || ex.PriceRaw != "249" || ex.Currency != "INR" {
		t.Fatalf("og extract = %+v ok=%v", ex, ok)
	}
	// No price meta → not a product (falls through to the AI tier).
	if _, ok := extractOGProduct(parseMetaTags(`<meta property="og:title" content="Home">`)); ok {
		t.Error("price-less OG treated as a product")
	}
}

// ADVERSARIAL (ticket): a malicious sitemap listing off-host, private-IP, and
// cloud-metadata locs must yield ONLY same-host product URLs — the crawl can
// never be pivoted to another host (SSRF defense-in-depth atop the SafeClient's
// private-IP block, which also applies to every fetch).
func TestDiscoverProductURLsSameHostOnly(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/sitemap.xml") {
			fmt.Fprintf(w, `<?xml version="1.0"?><urlset>
			  <url><loc>http://%s/product/good</loc></url>
			  <url><loc>https://evil.example/product/evil</loc></url>
			  <url><loc>http://169.254.169.254/product/metadata</loc></url>
			  <url><loc>http://%s/about</loc></url>
			</urlset>`, r.Host, r.Host)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	c := NewSafeClient(maxPageBytes, nil)
	c.allowHosts = map[string]bool{u.Host: true}

	urls := discoverProductURLs(context.Background(), c, srv.URL)
	if len(urls) != 1 {
		t.Fatalf("discovered %d urls, want exactly 1 same-host product URL: %v", len(urls), urls)
	}
	got := urls[0]
	if !strings.HasSuffix(got, "/product/good") || !strings.Contains(got, u.Host) {
		t.Fatalf("unexpected discovered URL %q", got)
	}
	for _, bad := range []string{"evil.example", "169.254.169.254", "/about"} {
		for _, x := range urls {
			if strings.Contains(x, bad) {
				t.Errorf("SSRF/host leak: %q slipped through", x)
			}
		}
	}
}

// classifyGeneric fingerprints Wix/Dukaan and otherwise requires a product signal.
func TestClassifyGeneric(t *testing.T) {
	cases := map[string]struct {
		body string
		want Platform
	}{
		"wix":            {`<html><img src="https://static.wixstatic.com/x.png"></html>`, PlatformWix},
		"dukaan":         {`<html><script src="https://dukaan.b-cdn.net/app.js"></script></html>`, PlatformDukaan},
		"generic signal": {`<html><a href="/product/kurti">Kurti</a></html>`, PlatformGeneric},
		"no signal":      {`<html><h1>My blog about cats</h1></html>`, PlatformUnknown},
	}
	for name, c := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, c.body)
		}))
		u, _ := url.Parse(srv.URL)
		client := NewSafeClient(maxPageBytes, nil)
		client.allowHosts = map[string]bool{u.Host: true}
		if got := classifyGeneric(context.Background(), client, srv.URL); got != c.want {
			t.Errorf("%s: classifyGeneric = %q, want %q", name, got, c.want)
		}
		srv.Close()
	}
}

// End-to-end generic import: detect (homepage product link) → discover via
// sitemap → extract JSON-LD → preview → confirm → upsert. No LLM (tiers 1–2).
func TestGenericImportViaSitemap(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/sitemap.xml"):
			fmt.Fprintf(w, `<?xml version="1.0"?><urlset><url><loc>http://%s/product/kurti</loc></url></urlset>`, r.Host)
		case r.URL.Path == "/product/kurti":
			fmt.Fprint(w, `<html><head><script type="application/ld+json">
			 {"@type":"Product","name":"Kurti","description":"Nice","sku":"K1",
			  "offers":{"price":"1299.00","priceCurrency":"INR"}}</script></head></html>`)
		case strings.HasPrefix(r.URL.Path, "/products.json"), strings.HasPrefix(r.URL.Path, "/wp-json"):
			w.WriteHeader(http.StatusNotFound)
		default: // homepage carries a product-shaped link → generic signal
			fmt.Fprint(w, `<html><a href="/product/kurti">Kurti</a></html>`)
		}
	}))
	defer srv.Close()
	store := newMemStore()
	svc := testService(t, store, srv)

	job, err := svc.StartURL(context.Background(), "ws1", srv.URL)
	if err != nil {
		t.Fatalf("StartURL: %v", err)
	}
	if job.Source != PlatformGeneric {
		t.Fatalf("source = %q, want generic", job.Source)
	}
	j := waitStatus(t, store, "ws1", job.ID, StatusPreviewReady)
	if j.Total != 1 || j.Preview[0].PricePaise != 129900 {
		t.Fatalf("preview = %+v", j.Preview)
	}
	if _, err := svc.Confirm("ws1", job.ID, ConfirmRequest{}); err != nil {
		t.Fatalf("Confirm: %v", err)
	}
	waitStatus(t, store, "ws1", job.ID, StatusDone)
	if store.catalogueSize() != 1 {
		t.Fatalf("catalogue = %d, want 1", store.catalogueSize())
	}
	// SourceID falls back to the SKU (stable re-import key).
	if _, ok := store.product("ws1", PlatformGeneric, "K1"); !ok {
		t.Error("generic product not keyed by SKU")
	}
}

// A price string from ANY tier (incl. AI) is re-parsed by ParseMoney — an
// unparseable price never crashes and never silently becomes a wrong number.
func TestNormalizeExtractedMoneyDeterministic(t *testing.T) {
	p := normalizeExtracted("https://x/product/y", extracted{Name: "Thing", PriceRaw: "call for price"}, true)
	if p.PricePaise != 0 {
		t.Errorf("unparseable price should be 0, got %d", p.PricePaise)
	}
	if !hasWarnCode(p.Warnings, WarnPrice) || !hasWarnCode(p.Warnings, WarnAIExtracted) {
		t.Errorf("expected price + ai warnings, got %+v", p.Warnings)
	}
}
