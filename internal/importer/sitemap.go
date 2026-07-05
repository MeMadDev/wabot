package importer

import (
	"context"
	"encoding/xml"
	"net/url"
	"regexp"
	"strings"
)

// Product-URL discovery for the generic cascade (research §4.8): sitemap.xml
// first (Shopify/Woo/Wix all emit product sitemaps), then a same-host homepage
// link crawl as a fallback. EVERY discovered URL is constrained to the ORIGIN's
// host — a malicious sitemap/homepage cannot make us fetch a different host
// (SSRF defense-in-depth on top of the SafeClient's private-IP block, which
// still applies to every fetch). Discovery fetches themselves go through the
// SafeClient too.

const (
	maxGenericProducts = 150 // per-page crawl is heavier than a paginated API — tighter than maxProducts
	maxSitemapDocs     = 20  // sitemap-index children we descend into (bounds fan-out)
	maxCrawlLinks      = 400 // homepage anchors scanned in the fallback crawl
)

// productURLPattern matches the common product-page path shapes across platforms
// (Shopify /products/<h>, Woo /product/<s>, Wix /product-page/<s>, Dukaan/others
// /product/, /item/, /p/). A slug segment must follow the keyword so listing
// pages (/products, /shop) don't flood the crawl.
var productURLPattern = regexp.MustCompile(`(?i)/(products?|product-page|item|p)/[a-z0-9]`)

// discoverProductURLs returns up to maxGenericProducts same-host product URLs.
// It never errors: an unreachable sitemap simply falls through to the crawl, and
// an empty result lets the caller fail the job with the CSV-fallback message.
func discoverProductURLs(ctx context.Context, c *SafeClient, origin string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(raw string) bool {
		u := sanitizeURL(raw)
		if u == "" || seen[u] || !sameHost(origin, u) || !productURLPattern.MatchString(u) {
			return false
		}
		seen[u] = true
		out = append(out, u)
		return len(out) < maxGenericProducts
	}

	for _, sm := range []string{origin + "/sitemap.xml", origin + "/sitemap_index.xml"} {
		if collectSitemap(ctx, c, origin, sm, add, map[string]bool{}, 0) {
			break // add() returned "full"
		}
		if len(out) >= maxGenericProducts {
			break
		}
	}
	if len(out) == 0 {
		crawlHomepageLinks(ctx, c, origin, add)
	}
	return out
}

// collectSitemap fetches one sitemap doc and feeds its product <loc>s to add.
// A <sitemapindex> recurses into child sitemaps (same-host, depth/'count-bounded).
// Returns true when add reports the budget is full (stop everything).
func collectSitemap(ctx context.Context, c *SafeClient, origin, smURL string, add func(string) bool, visited map[string]bool, depth int) bool {
	if depth > 2 || visited[smURL] || len(visited) >= maxSitemapDocs {
		return false
	}
	visited[smURL] = true
	if !sameHost(origin, smURL) {
		return false
	}
	status, body, _, err := c.Get(ctx, smURL, importerUA)
	if err != nil || status != 200 {
		return false
	}
	var doc struct {
		URLs []struct {
			Loc string `xml:"loc"`
		} `xml:"url"`
		Sitemaps []struct {
			Loc string `xml:"loc"`
		} `xml:"sitemap"`
	}
	if xml.Unmarshal(body, &doc) != nil {
		return false
	}
	for _, u := range doc.URLs {
		if loc := strings.TrimSpace(u.Loc); loc != "" && productURLPattern.MatchString(loc) {
			if !add(loc) {
				return true
			}
		}
	}
	// Descend into child sitemaps, product-named ones first (Shopify:
	// sitemap_products_1.xml), so we spend the doc budget where products live.
	children := make([]string, 0, len(doc.Sitemaps))
	for _, sm := range doc.Sitemaps {
		if loc := strings.TrimSpace(sm.Loc); loc != "" {
			children = append(children, loc)
		}
	}
	for _, loc := range children {
		if strings.Contains(strings.ToLower(loc), "product") {
			if collectSitemap(ctx, c, origin, loc, add, visited, depth+1) {
				return true
			}
		}
	}
	for _, loc := range children {
		if !strings.Contains(strings.ToLower(loc), "product") {
			if collectSitemap(ctx, c, origin, loc, add, visited, depth+1) {
				return true
			}
		}
	}
	return false
}

// crawlHomepageLinks scans the homepage's anchors for same-host product URLs
// (the fallback when no product sitemap exists — research §4.8).
func crawlHomepageLinks(ctx context.Context, c *SafeClient, origin string, add func(string) bool) {
	status, body, _, err := c.Get(ctx, origin, browserUA)
	if err != nil || status != 200 {
		return
	}
	base, err := url.Parse(origin)
	if err != nil {
		return
	}
	matches := reHref.FindAllStringSubmatch(string(body), maxCrawlLinks)
	for _, m := range matches {
		ref := strings.TrimSpace(m[1])
		if ref == "" || strings.HasPrefix(ref, "#") || strings.HasPrefix(ref, "data:") {
			continue
		}
		abs, err := base.Parse(ref)
		if err != nil {
			continue
		}
		if !add(abs.String()) {
			return
		}
	}
}

// reHref extracts <a href="…"> targets (importer-local so the crawl fetches
// through the SafeClient, never internal/scrape's un-contained client).
var reHref = regexp.MustCompile(`(?i)<a[^>]+href=["']([^"']+)["']`)

// sameHost reports whether candidate has the same host as origin (case-folded,
// port-insensitive). The load-bearing "stay on the user's own store" check that
// stops a hostile sitemap/page from redirecting the crawl to another host.
func sameHost(origin, candidate string) bool {
	o, err1 := url.Parse(origin)
	cu, err2 := url.Parse(candidate)
	if err1 != nil || err2 != nil {
		return false
	}
	return strings.EqualFold(o.Hostname(), cu.Hostname()) && cu.Hostname() != ""
}
