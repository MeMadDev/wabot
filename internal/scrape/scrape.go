// Package scrape fetches a public web page (and a few relevant internal pages)
// and extracts readable text + image/link URLs, to feed an LLM that drafts a bot
// config. It is intentionally lightweight (regex-based, no headless browser).
package scrape

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/memaddev/wabot/internal/textcap"
)

// Result is the extracted content of a site.
type Result struct {
	URL    string
	Title  string
	Text   string   // readable text across the fetched pages (capped)
	Images []string // absolute image URLs found
	Brand  Brand    // best-effort visual identity (colours/fonts/logo candidate) — see brand.go
}

const (
	maxPages   = 5
	maxText    = 9000 // chars of text fed to the LLM
	maxImages  = 30
	httpTimout = 15 * time.Second
)

// RE2 has no backreferences, so strip each block tag separately.
var reBlocks = []*regexp.Regexp{
	regexp.MustCompile(`(?is)<script[^>]*>.*?</script>`),
	regexp.MustCompile(`(?is)<style[^>]*>.*?</style>`),
	regexp.MustCompile(`(?is)<noscript[^>]*>.*?</noscript>`),
	regexp.MustCompile(`(?is)<svg[^>]*>.*?</svg>`),
}

var (
	reTag      = regexp.MustCompile(`(?s)<[^>]+>`)
	reWS       = regexp.MustCompile(`[ \t]*\n[ \t\n]*`)
	reSpaces   = regexp.MustCompile(`[ \t]{2,}`)
	reTitle    = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	reImg      = regexp.MustCompile(`(?i)<img[^>]+src=["']([^"']+)["']`)
	reHref     = regexp.MustCompile(`(?i)<a[^>]+href=["']([^"']+)["']`)
	reEntities = strings.NewReplacer("&amp;", "&", "&nbsp;", " ", "&#39;", "'", "&quot;", `"`, "&lt;", "<", "&gt;", ">")
	// internal links worth following for business detail
	reRelevant = regexp.MustCompile(`(?i)(product|shop|collection|catalog|menu|price|service|about|contact)`)
)

// Site fetches the URL plus a few relevant same-host pages and returns the
// combined extracted content.
func Site(ctx context.Context, raw string) (*Result, error) {
	base, err := url.Parse(raw)
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") {
		return nil, fmt.Errorf("invalid url")
	}
	client := &http.Client{Timeout: httpTimout}

	res := &Result{URL: raw}
	seen := map[string]bool{}
	var textParts []string
	imageSet := map[string]bool{}
	brand := newBrandAccum()

	fetch := func(u string) (html string, ok bool) {
		if seen[u] || len(seen) >= maxPages {
			return "", false
		}
		seen[u] = true
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return "", false
		}
		req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; wabot-setup/1.0)")
		resp, err := client.Do(req)
		if err != nil {
			return "", false
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			return "", false
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20)) // 2MB cap/page
		return string(body), true
	}

	process := func(html string) {
		if res.Title == "" {
			if m := reTitle.FindStringSubmatch(html); m != nil {
				res.Title = strings.TrimSpace(reEntities.Replace(m[1]))
			}
		}
		for _, m := range reImg.FindAllStringSubmatch(html, -1) {
			if abs := absURL(base, m[1]); abs != "" && !imageSet[abs] && len(imageSet) < maxImages {
				imageSet[abs] = true
				res.Images = append(res.Images, abs)
			}
		}
		// Brand extraction (AI-4): parses THIS already-fetched HTML only — no
		// additional requests (external stylesheets are never fetched).
		brand.collect(html)
		textParts = append(textParts, htmlToText(html))
	}

	// main page
	mainHTML, ok := fetch(base.String())
	if !ok {
		return nil, fmt.Errorf("could not fetch %s", raw)
	}
	process(mainHTML)
	brand.collectLogo(base, mainHTML) // logo candidate: main page only, never fetched

	// a few relevant internal links
	for _, m := range reHref.FindAllStringSubmatch(mainHTML, -1) {
		if len(seen) >= maxPages {
			break
		}
		href := m[1]
		if !reRelevant.MatchString(href) {
			continue
		}
		abs := absURL(base, href)
		if abs == "" || seen[abs] {
			continue
		}
		if u, e := url.Parse(abs); e != nil || u.Host != base.Host {
			continue // same host only
		}
		if html, ok := fetch(abs); ok {
			process(html)
		}
	}

	res.Text = textcap.Bytes(strings.Join(textParts, "\n\n"), maxText)
	if strings.TrimSpace(res.Text) == "" {
		return nil, fmt.Errorf("no readable content found at %s", raw)
	}
	res.Brand = brand.brand()
	return res, nil
}

func htmlToText(html string) string {
	for _, re := range reBlocks {
		html = re.ReplaceAllString(html, " ")
	}
	html = reTag.ReplaceAllString(html, " ")
	html = reEntities.Replace(html)
	html = reSpaces.ReplaceAllString(html, " ")
	html = reWS.ReplaceAllString(html, "\n")
	return strings.TrimSpace(html)
}

func absURL(base *url.URL, ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" || strings.HasPrefix(ref, "data:") || strings.HasPrefix(ref, "#") {
		return ""
	}
	u, err := url.Parse(ref)
	if err != nil {
		return ""
	}
	return base.ResolveReference(u).String()
}
