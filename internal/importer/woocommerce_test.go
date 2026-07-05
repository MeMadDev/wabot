package importer

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// scaleMinor is the deterministic Woo money path — minor units → paise.
func TestScaleMinor(t *testing.T) {
	cases := []struct {
		raw   string
		minor int
		want  int64
		ok    bool
	}{
		{"129900", 2, 129900, true}, // ₹1299.00 already in paise
		{"195", 2, 195, true},       // 1.95 (2dp currency) → 195 minor units
		{"500", 0, 50000, true},     // 0-dp currency (¥500) scaled up to paise-equivalent
		{"1999", 3, 199, true},      // 3-dp currency truncates the extra precision
		{"", 2, 0, false},
		{"-5", 2, 0, false},   // negative rejected
		{"12.5", 2, 0, false}, // minor units are integers — a decimal is invalid
	}
	for _, c := range cases {
		got, ok := scaleMinor(c.raw, c.minor)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("scaleMinor(%q,%d) = %d,%v want %d,%v", c.raw, c.minor, got, ok, c.want, c.ok)
		}
	}
}

// A simple Woo product maps deterministically: price/MRP from minor units,
// currency from currency_code, category from the first term, stock from is_in_stock.
func TestNormalizeWooSimpleProduct(t *testing.T) {
	wp := wooProduct{
		ID: 11, Name: "Block Print Kurti", Permalink: "https://shop.example/product/kurti",
		Type: "simple", ShortDesc: "<p>Hand block printed.</p>", SKU: "K1",
		Prices:     wooPrices{Price: "129900", RegularPrice: "179900", CurrencyCode: "inr", CurrencyMinor: 2},
		Images:     []wooImage{{Src: "https://cdn.example/k.jpg"}},
		Categories: []wooTerm{{Name: "Kurtis"}},
		IsInStock:  true,
	}
	f := &wooFetcher{}
	p := f.normalize(context.Background(), &wp)
	if p.Name != "Block Print Kurti" || p.SourceID != "11" {
		t.Fatalf("name/id: %+v", p)
	}
	if p.PricePaise != 129900 || p.MRPPaise != 179900 {
		t.Errorf("money = %d/%d, want 129900/179900", p.PricePaise, p.MRPPaise)
	}
	if p.Currency != "INR" {
		t.Errorf("currency = %q, want INR (uppercased)", p.Currency)
	}
	if p.Category != "Kurtis" || len(p.ImageURLs) != 1 {
		t.Errorf("category/images: %q %v", p.Category, p.ImageURLs)
	}
	if p.Stock != "" {
		t.Errorf("in-stock product should be untracked, got %q", p.Stock)
	}
}

// Malicious Woo text (name/category) must never carry markup into the catalogue.
func TestNormalizeWooSanitizes(t *testing.T) {
	wp := wooProduct{
		ID: 1, Name: `</script><img src=x onerror=alert(1)>Kurti`, Type: "simple",
		Prices:     wooPrices{Price: "100", CurrencyCode: "INR", CurrencyMinor: 2},
		Categories: []wooTerm{{Name: `<b>Ethnic</b>`}},
	}
	p := (&wooFetcher{}).normalize(context.Background(), &wp)
	for _, v := range []string{p.Name, p.Category} {
		if strings.ContainsAny(v, "<>") || strings.Contains(strings.ToLower(v), "</script") {
			t.Errorf("markup survived into %q", v)
		}
	}
}

// wooServer simulates the Store API: one simple product on page 1, empty page 2,
// x-wp-totalpages=1, plus a variation-detail endpoint.
func wooServer(t *testing.T, currency string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/wp-json/wc/store/v1/products/"): // variation detail
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"id":101,"prices":{"price":"149900","regular_price":"149900","currency_code":"INR","currency_minor_unit":2},"is_in_stock":true,"attributes":[{"name":"Size","value":"M"}]}`)
		case strings.HasPrefix(r.URL.Path, "/wp-json/wc/store/v1/products"):
			w.Header().Set("Content-Type", "application/json")
			if r.URL.Query().Get("page") == "2" {
				fmt.Fprint(w, "[]")
				return
			}
			w.Header().Set("x-wp-totalpages", "1")
			fmt.Fprintf(w, `[{"id":11,"name":"Kurti","permalink":"https://x/product/kurti","type":"simple",
			  "short_description":"<p>Nice</p>","sku":"K1","is_in_stock":true,
			  "prices":{"price":"129900","regular_price":"179900","currency_code":%q,"currency_minor_unit":2},
			  "images":[{"src":"https://cdn/k.jpg"}],"categories":[{"name":"Kurtis"}]}]`, currency)
		default:
			fmt.Fprint(w, "<html>home</html>")
		}
	}))
}

// Full URL flow: detect WooCommerce (wp-json probe) → fetch → preview (INR, no
// gate) → confirm → idempotent upsert keyed by the Woo product id.
func TestWooURLImportFlow(t *testing.T) {
	srv := wooServer(t, "INR")
	defer srv.Close()
	store := newMemStore()
	svc := testService(t, store, srv)

	job, err := svc.StartURL(context.Background(), "ws1", srv.URL)
	if err != nil {
		t.Fatalf("StartURL: %v", err)
	}
	if job.Source != PlatformWooCommerce {
		t.Fatalf("detected source = %q, want woocommerce", job.Source)
	}
	j := waitStatus(t, store, "ws1", job.ID, StatusPreviewReady)
	if j.Total != 1 || j.HasWarning(WarnCurrency) {
		t.Fatalf("preview: total=%d warnings=%+v", j.Total, j.Warnings)
	}
	if j.Preview[0].PricePaise != 129900 {
		t.Fatalf("price = %d, want 129900", j.Preview[0].PricePaise)
	}
	if _, err := svc.Confirm("ws1", job.ID, ConfirmRequest{}); err != nil {
		t.Fatalf("Confirm: %v", err)
	}
	waitStatus(t, store, "ws1", job.ID, StatusDone)
	if _, ok := store.product("ws1", PlatformWooCommerce, "11"); !ok {
		t.Fatal("woo product not upserted by id")
	}
}

// A variable product follows up per variation for real prices and builds the
// option group (base = cheapest variant).
func TestWooVariableProductFollowup(t *testing.T) {
	srv := wooServer(t, "INR")
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	client := NewSafeClient(maxPageBytes, nil)
	client.allowHosts = map[string]bool{u.Host: true}

	wp := wooProduct{
		ID: 11, Name: "Saree", Type: "variable",
		Prices: wooPrices{CurrencyCode: "INR", CurrencyMinor: 2, PriceRange: &wooPriceRange{MinAmount: "149900", MaxAmount: "199900"}},
		Variations: []wooVariationRef{
			{ID: 101, Attributes: []wooAttrValue{{Name: "Size", Value: "M"}}},
			{ID: 102, Attributes: []wooAttrValue{{Name: "Size", Value: "L"}}},
		},
	}
	f := &wooFetcher{client: client, origin: srv.URL}
	p := f.normalize(context.Background(), &wp)
	if p.PricePaise != 149900 {
		t.Fatalf("variable base price = %d, want 149900 (from the followed-up variation)", p.PricePaise)
	}
	if len(p.Variants.Options) != 2 || p.Variants.Options[0].Label != "M" {
		t.Fatalf("variant group = %+v", p.Variants)
	}
}

// A WAF/challenge page (non-JSON) is not detected as WooCommerce.
func TestWooProbeRejectsNonJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "<html>Azure WAF challenge</html>")
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	c := NewSafeClient(maxPageBytes, nil)
	c.allowHosts = map[string]bool{u.Host: true}
	if probeWoo(context.Background(), c, srv.URL) {
		t.Fatal("a non-JSON WAF page was detected as WooCommerce")
	}
}
