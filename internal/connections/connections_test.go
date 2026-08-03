package connections

import "testing"

func TestNormalizeSiteURL_HTTPSOnly(t *testing.T) {
	ok := []struct{ in, want string }{
		{"https://shop.example.com", "https://shop.example.com"},
		{" https://shop.example.com/  ", "https://shop.example.com"},
		{"https://shop.example.com/path?x=1", "https://shop.example.com"},
		{"https://shop.example.com:8443", "https://shop.example.com:8443"},
	}
	for _, c := range ok {
		got, err := NormalizeSiteURL(c.in)
		if err != nil {
			t.Errorf("NormalizeSiteURL(%q) unexpected error: %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("NormalizeSiteURL(%q) = %q, want %q", c.in, got, c.want)
		}
	}

	bad := []string{
		"",
		"   ",
		"http://shop.example.com", // http rejected
		"ftp://shop.example.com",  // other scheme rejected
		"shop.example.com",        // no scheme
		"file:///etc/passwd",      // scheme + no host
		"https://",                // no host
		"javascript:alert(1)",     // junk
	}
	for _, in := range bad {
		if _, err := NormalizeSiteURL(in); err == nil {
			t.Errorf("NormalizeSiteURL(%q) = nil error, want rejection", in)
		}
	}
}

func TestNormalizeSiteURL_BlocksPrivateLiterals(t *testing.T) {
	blocked := []string{
		"https://127.0.0.1",
		"https://127.0.0.53",
		"https://10.0.0.1",
		"https://10.255.255.255",
		"https://172.16.0.1",
		"https://172.31.255.255",
		"https://192.168.1.1",
		"https://169.254.0.1",
		"https://169.254.169.254", // cloud metadata
		"https://0.0.0.0",
		"https://[::1]",          // IPv6 loopback
		"https://[fc00::1]",      // IPv6 ULA
		"https://[fd12:3456::1]", // IPv6 ULA
		"https://[fe80::1]",      // IPv6 link-local
	}
	for _, in := range blocked {
		if _, err := NormalizeSiteURL(in); err == nil {
			t.Errorf("NormalizeSiteURL(%q) = nil error, want blocked", in)
		}
	}

	// A public literal is allowed (the dial-time guard still re-checks the peer).
	if _, err := NormalizeSiteURL("https://93.184.216.34"); err != nil {
		t.Errorf("NormalizeSiteURL(public IP) unexpected error: %v", err)
	}
}

func TestWooProduct_ToItem(t *testing.T) {
	qty := 7
	wp := wooProduct{
		ID:          42,
		Name:        "  Blue Kurta  ",
		Price:       "1799.00",
		RegularPrice: "1999.00",
		Description: "<p>Soft &amp; <b>breathable</b> cotton.</p>",
		StockQty:    &qty,
		StockStatus: "instock",
		Images: []struct {
			Src string `json:"src"`
		}{{Src: "https://cdn.example.com/kurta.jpg"}},
	}
	got := wp.toItem()
	if got.ExternalID != "42" {
		t.Errorf("ExternalID = %q, want 42", got.ExternalID)
	}
	if got.Name != "Blue Kurta" {
		t.Errorf("Name = %q, want Blue Kurta", got.Name)
	}
	if got.Price != "₹1799.00" {
		t.Errorf("Price = %q, want ₹1799.00", got.Price)
	}
	if got.Description != "Soft & breathable cotton." {
		t.Errorf("Description = %q, want stripped plain text", got.Description)
	}
	if got.ImageURL != "https://cdn.example.com/kurta.jpg" {
		t.Errorf("ImageURL = %q, want passthrough", got.ImageURL)
	}
	if got.Stock != "7" {
		t.Errorf("Stock = %q, want 7", got.Stock)
	}
}

func TestWooProduct_ToItem_StockAndPriceFallbacks(t *testing.T) {
	// No tracked quantity + out of stock => "0".
	out := wooProduct{ID: 1, StockStatus: "outofstock"}.toItem()
	if out.Stock != "0" {
		t.Errorf("outofstock Stock = %q, want 0", out.Stock)
	}
	// No quantity + instock => untracked ("").
	untracked := wooProduct{ID: 2, StockStatus: "instock"}.toItem()
	if untracked.Stock != "" {
		t.Errorf("untracked Stock = %q, want empty", untracked.Stock)
	}
	// Price falls back to regular_price when price is blank; blank both => blank.
	fb := wooProduct{ID: 3, RegularPrice: "500"}.toItem()
	if fb.Price != "₹500" {
		t.Errorf("fallback Price = %q, want ₹500", fb.Price)
	}
	none := wooProduct{ID: 4}.toItem()
	if none.Price != "" {
		t.Errorf("blank Price = %q, want empty", none.Price)
	}
}

func TestWooProduct_ToItem_StripsNameHTML(t *testing.T) {
	// An imported name carrying markup (or an injected <script>) must store as
	// clean plain text, same as the description path.
	wp := wooProduct{ID: 9, Name: "Kurta <script>alert(1)</script> &amp; Set"}
	got := wp.toItem()
	if got.Name != "Kurta alert(1) & Set" {
		t.Errorf("Name = %q, want stripped plain text", got.Name)
	}
}

func TestDecodeProducts(t *testing.T) {
	// A JSON array (what Validate + ImportProducts require) parses.
	items, err := decodeProducts([]byte(`[{"id":1,"name":"A"}]`))
	if err != nil || len(items) != 1 {
		t.Fatalf("array body: got %d items err=%v", len(items), err)
	}
	// An empty array is a legitimately-connected empty store.
	if _, err := decodeProducts([]byte(`[]`)); err != nil {
		t.Errorf("empty array: unexpected error %v", err)
	}
	// A 200 HTML page (WordPress homepage / catch-all landing page) is rejected —
	// this is the body Validate now guards against at connect time.
	for _, body := range []string{
		"<!doctype html><html><body>Welcome</body></html>",
		`{"error":"not found"}`, // a JSON object, not the products array
		"",
	} {
		if _, err := decodeProducts([]byte(body)); err == nil {
			t.Errorf("decodeProducts(%q) = nil error, want rejection", body)
		}
	}
}

func TestNew_UnsupportedPlatform(t *testing.T) {
	if _, err := New("shopify"); err == nil {
		t.Error("New(shopify) = nil error, want unsupported")
	}
	c, err := New(PlatformWooCommerce)
	if err != nil || c == nil {
		t.Fatalf("New(woocommerce) = %v, %v", c, err)
	}
	if c.Platform() != PlatformWooCommerce {
		t.Errorf("Platform() = %q", c.Platform())
	}
}
