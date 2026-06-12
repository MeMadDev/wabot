package scrape

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestHTMLToText(t *testing.T) {
	html := `<html><head><title>Shop</title><style>.x{color:red}</style></head>` +
		`<body><script>evil()</script><h1>Hello</h1><p>World &amp; more</p></body></html>`
	got := htmlToText(html)
	if !strings.Contains(got, "Hello") || !strings.Contains(got, "World & more") {
		t.Errorf("htmlToText dropped readable content: %q", got)
	}
	if strings.Contains(got, "evil()") {
		t.Errorf("htmlToText kept <script> content: %q", got)
	}
	if strings.Contains(got, "color:red") {
		t.Errorf("htmlToText kept <style> content: %q", got)
	}
}

func TestAbsURL(t *testing.T) {
	base, _ := url.Parse("https://example.com/shop/")
	cases := []struct{ ref, want string }{
		{"/about", "https://example.com/about"},
		{"page.html", "https://example.com/shop/page.html"},
		{"https://other.com/x", "https://other.com/x"},
		{"", ""},
		{"#frag", ""},
		{"data:image/png;base64,xxx", ""},
	}
	for _, c := range cases {
		if got := absURL(base, c.ref); got != c.want {
			t.Errorf("absURL(%q) = %q, want %q", c.ref, got, c.want)
		}
	}
}

// TestSiteFetchesAndFollowsRelevantLinks exercises the full scrape flow against
// a local httptest server (no external network): it must extract the title,
// images, main-page text, follow a *relevant* internal link (/about), and skip
// an irrelevant one (/random).
func TestSiteFetchesAndFollowsRelevantLinks(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<html><head><title>Priya Salon</title></head><body>
			<h1>Welcome to Priya Salon</h1>
			<img src="/img/hero.jpg">
			<a href="/about">About us</a>
			<a href="/random">Random</a>
		</body></html>`))
	})
	mux.HandleFunc("/about", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<html><body><p>We have 12 years of experience.</p></body></html>`))
	})
	mux.HandleFunc("/random", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<html><body><p>UNRELATED PAGE</p></body></html>`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	res, err := Site(context.Background(), srv.URL)
	if err != nil {
		t.Fatalf("Site() error = %v", err)
	}
	if res.Title != "Priya Salon" {
		t.Errorf("Title = %q, want Priya Salon", res.Title)
	}
	if !strings.Contains(res.Text, "Welcome to Priya Salon") {
		t.Errorf("Text missing main-page content: %q", res.Text)
	}
	if !strings.Contains(res.Text, "12 years of experience") {
		t.Errorf("Text should include the followed /about page: %q", res.Text)
	}
	if strings.Contains(res.Text, "UNRELATED PAGE") {
		t.Errorf("Text should NOT include the irrelevant /random page: %q", res.Text)
	}
	if len(res.Images) != 1 || !strings.HasSuffix(res.Images[0], "/img/hero.jpg") {
		t.Errorf("Images = %v, want exactly one hero.jpg", res.Images)
	}
}

func TestSiteInvalidURL(t *testing.T) {
	if _, err := Site(context.Background(), "ftp://nope.example"); err == nil {
		t.Error("expected error for non-http scheme")
	}
	if _, err := Site(context.Background(), "://broken"); err == nil {
		t.Error("expected error for unparseable url")
	}
}

func TestSiteEmptyContent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<html><body></body></html>`))
	}))
	defer srv.Close()
	if _, err := Site(context.Background(), srv.URL); err == nil {
		t.Error("expected error when no readable content is found")
	}
}
