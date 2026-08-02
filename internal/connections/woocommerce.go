package connections

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"syscall"
)

// wooProductsPath is the ONLY path this connector ever requests. We build every
// request from the validated origin + this fixed path, so a merchant-supplied
// URL can never steer the server at an arbitrary endpoint.
const wooProductsPath = "/wp-json/wc/v3/products"

// wooCommerce is the WooCommerce adapter. stdlib net/http only (no SDK), per repo
// convention. It holds a single SSRF-guarded HTTP client reused across calls.
type wooCommerce struct {
	httpc *http.Client
}

func newWooCommerce() *wooCommerce {
	return &wooCommerce{httpc: guardedClient()}
}

func (w *wooCommerce) Platform() string { return PlatformWooCommerce }

// Validate confirms the store URL + API keys by fetching a single product. Any
// failure is returned as a generic connections error (never the raw HTTP body or
// the merchant's credentials).
func (w *wooCommerce) Validate(ctx context.Context, c Credentials) error {
	_, err := w.fetchPage(ctx, c, 1, 1)
	return err
}

// ImportProducts pulls one page of the catalogue. cursor is the page number as a
// string ("" or "0" => page 1). NextCursor is the next page, or "" when the last
// page was reached (a short/empty page).
func (w *wooCommerce) ImportProducts(ctx context.Context, c Credentials, cursor string) (ImportPage, error) {
	page := 1
	if n, err := strconv.Atoi(strings.TrimSpace(cursor)); err == nil && n > 0 {
		page = n
	}
	raw, err := w.fetchPage(ctx, c, page, importPerPage)
	if err != nil {
		return ImportPage{}, err
	}
	var wps []wooProduct
	if err := json.Unmarshal(raw, &wps); err != nil {
		return ImportPage{}, errors.New("connections: unexpected store response")
	}
	items := make([]Item, 0, len(wps))
	for _, wp := range wps {
		items = append(items, wp.toItem())
	}
	next := ""
	if len(wps) == importPerPage { // a full page => there may be more
		next = strconv.Itoa(page + 1)
	}
	return ImportPage{Items: items, NextCursor: next}, nil
}

// fetchPage issues GET {origin}/wp-json/wc/v3/products?per_page=&page= with the
// consumer key/secret as HTTP Basic auth, returning the capped response body. It
// errors (without the body) on any non-2xx so callers surface a friendly message.
func (w *wooCommerce) fetchPage(ctx context.Context, c Credentials, page, perPage int) ([]byte, error) {
	origin, err := NormalizeSiteURL(c.SiteURL)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(c.ConsumerKey) == "" || strings.TrimSpace(c.ConsumerSecret) == "" {
		return nil, errors.New("connections: missing store API credentials")
	}
	endpoint := fmt.Sprintf("%s%s?per_page=%d&page=%d", origin, wooProductsPath, perPage, page)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, ErrInvalidURL
	}
	req.SetBasicAuth(c.ConsumerKey, c.ConsumerSecret)
	req.Header.Set("Accept", "application/json")
	resp, err := w.httpc.Do(req)
	if err != nil {
		// A blocked address (SSRF guard / DNS rebind) or a network error — never
		// leak the raw dial error to the client.
		return nil, errors.New("connections: could not reach the store")
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxRespBytes))
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, errors.New("connections: the store rejected those API credentials")
	}
	if resp.StatusCode/100 != 2 {
		return nil, errors.New("connections: the store did not accept the request")
	}
	return body, nil
}

// wooProduct is the subset of a WooCommerce product JSON we map.
type wooProduct struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Price        string `json:"price"`
	RegularPrice string `json:"regular_price"`
	Description  string `json:"description"`
	ShortDesc    string `json:"short_description"`
	StockQty     *int   `json:"stock_quantity"`
	StockStatus  string `json:"stock_status"`
	Images       []struct {
		Src string `json:"src"`
	} `json:"images"`
}

// toItem maps a Woo product to the neutral Item. The Woo numeric id becomes the
// re-import key; price is formatted to a rupees display string; description is
// stripped of HTML; the first image URL is passed through as-is; stock becomes a
// display string ("" untracked, "0" sold out, else the quantity).
func (wp wooProduct) toItem() Item {
	img := ""
	if len(wp.Images) > 0 {
		img = strings.TrimSpace(wp.Images[0].Src)
	}
	return Item{
		ExternalID:  strconv.FormatInt(wp.ID, 10),
		Name:        clip(wp.Name, maxTextLen),
		Price:       formatPrice(firstNonEmpty(wp.Price, wp.RegularPrice)),
		Description: clip(stripHTML(firstNonEmpty(wp.ShortDesc, wp.Description)), maxTextLen),
		ImageURL:    img,
		Stock:       mapStock(wp.StockQty, wp.StockStatus),
	}
}

// formatPrice turns a Woo decimal price string ("1799.00") into a display string
// ("₹1799.00"). Blank stays blank (untracked/variable price).
func formatPrice(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	return "₹" + p
}

// mapStock renders WooCommerce stock into our display-string convention.
func mapStock(qty *int, status string) string {
	if qty != nil {
		if *qty < 0 {
			return "0"
		}
		return strconv.Itoa(*qty)
	}
	if strings.EqualFold(strings.TrimSpace(status), "outofstock") {
		return "0"
	}
	return "" // instock without a tracked quantity => untracked
}

var htmlTagRE = regexp.MustCompile(`<[^>]*>`)

// stripHTML removes tags and unescapes entities from Woo's HTML description so a
// product card shows plain text.
func stripHTML(s string) string {
	s = htmlTagRE.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	return strings.Join(strings.Fields(s), " ")
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func clip(s string, max int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > max {
		return strings.TrimSpace(string(r[:max]))
	}
	return s
}

// ── SSRF-guarded HTTP client ────────────────────────────────────────────────

// guardedClient builds the HTTP client used for every outbound store call. Two
// SSRF defences, both enforced on EVERY connection (including redirect hops):
//   - guardedDialer re-checks the ACTUAL resolved IP at dial time (defeats DNS
//     rebinding — a hostname that resolves to a private IP is refused when the
//     socket connects, not merely when the URL is parsed).
//   - CheckRedirect refuses a redirect to a different host or a non-https scheme,
//     so the store can't 30x us onto an internal target.
func guardedClient() *http.Client {
	dialer := &net.Dialer{Timeout: dialTimeout}
	transport := &http.Transport{
		Proxy:                 nil, // never honour *_PROXY env (would bypass the guard)
		DialContext:           guardedDialContext(dialer),
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          10,
		IdleConnTimeout:       30 * httpTimeout,
		TLSHandshakeTimeout:   dialTimeout,
		ExpectContinueTimeout: dialTimeout,
	}
	return &http.Client{
		Timeout:   httpTimeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			if req.URL.Scheme != "https" || req.URL.Host != via[0].URL.Host {
				return ErrBlockedHost
			}
			return nil
		},
	}
}

// guardedDialContext returns a DialContext that rejects the connection if the
// address being dialled resolves to a blocked IP. Control runs after DNS
// resolution with the concrete "ip:port", so it validates the real peer.
func guardedDialContext(d *net.Dialer) func(context.Context, string, string) (net.Conn, error) {
	d.Control = func(_, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return ErrBlockedHost
		}
		ip := net.ParseIP(host)
		if ip == nil || isBlockedIP(ip) {
			return ErrBlockedHost
		}
		return nil
	}
	return d.DialContext
}
