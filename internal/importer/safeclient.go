package importer

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"syscall"
	"time"
)

// SafeClient is the SSRF-contained HTTP client every import fetch goes through
// (WEBSITE_V4_PLAN §8.6 — the fetcher the security gate signs off on). Layers:
//
//  1. URL validation (before any I/O): scheme must be http/https, credentials
//     in the URL are rejected, and an IP-literal host is checked against the
//     blocked ranges for a clear early error.
//  2. Dial-time IP enforcement: a net.Dialer Control hook checks the EXACT IP
//     of every connection the client makes — including after DNS resolution and
//     on every redirect hop — so DNS rebinding between "check" and "connect"
//     cannot reach a private address. This is the load-bearing control.
//  3. Redirects: capped at maxRedirects; each hop's URL is re-validated (scheme,
//     credentials) and request headers are stripped to the safe set, so a hop
//     can never carry auth anywhere (we never set auth headers to begin with).
//  4. Size: every response body is read through io.LimitReader with a hard
//     per-response cap, plus an optional shared per-job byte budget.
//
// Blocked IP ranges: loopback (127/8, ::1), RFC1918 (10/8, 172.16/12,
// 192.168/16), link-local incl. cloud metadata (169.254/16, fe80::/10), unique
// local (fc00::/7), CGNAT (100.64/10), unspecified/0-net (0.0.0.0/8, ::),
// benchmark (198.18/15), IETF protocol (192.0.0.0/24), broadcast
// (255.255.255.255), and all multicast.
type SafeClient struct {
	hc      *http.Client
	maxBody int64
	budget  *byteBudget
	// allowHosts is a TEST-ONLY escape hatch: exact "host:port" strings allowed
	// to bypass the IP block (httptest servers listen on 127.0.0.1). Never set
	// in production code paths.
	allowHosts map[string]bool
}

// User agents. Honest by default (research §2 ToS note); one browser-UA retry is
// allowed by callers when a WAF serves a challenge page instead of JSON.
const (
	importerUA = "SmartSellerImporter/1.0 (+https://smartseller.in)"
	browserUA  = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36"
)

const (
	maxRedirects      = 5
	requestTimeout    = 30 * time.Second
	dialTimeout       = 10 * time.Second
	tlsHandshakeLimit = 10 * time.Second
)

// NewSafeClient builds a client with a per-response byte cap and an optional
// shared job budget (nil = unlimited job total).
func NewSafeClient(maxBody int64, budget *byteBudget) *SafeClient {
	c := &SafeClient{maxBody: maxBody, budget: budget}
	dialer := &net.Dialer{
		Timeout: dialTimeout,
		// Control runs with the RESOLVED address of every connection attempt —
		// the one place a DNS-rebinding answer cannot dodge.
		Control: func(_, address string, _ syscall.RawConn) error {
			return c.checkDialAddress(address)
		},
	}
	transport := &http.Transport{
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   tlsHandshakeLimit,
		ResponseHeaderTimeout: requestTimeout,
		MaxIdleConns:          10,
		IdleConnTimeout:       30 * time.Second,
		Proxy:                 nil, // never route import fetches through a proxy env var
	}
	c.hc = &http.Client{
		Timeout:   requestTimeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return fmt.Errorf("stopped after %d redirects", maxRedirects)
			}
			// Re-validate every hop: scheme + credentials. The dial Control
			// re-checks the IP when the hop actually connects.
			if err := c.validateRequestURL(req.URL); err != nil {
				return fmt.Errorf("redirect blocked: %w", err)
			}
			// Never forward sensitive headers across hops (Go already strips
			// them cross-host; we hard-strip everywhere — we never need them).
			for _, h := range []string{"Authorization", "Cookie", "Proxy-Authorization"} {
				req.Header.Del(h)
			}
			return nil
		},
	}
	return c
}

// checkDialAddress vets a resolved "ip:port" at connect time.
func (c *SafeClient) checkDialAddress(address string) error {
	if c.allowHosts[address] {
		return nil
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("blocked address %q", address)
	}
	ip := net.ParseIP(host)
	if ip == nil || isDisallowedIP(ip) {
		return fmt.Errorf("connection to %s is not allowed", host)
	}
	return nil
}

// validateRequestURL is ValidateURL honoring the test-only allowHosts escape.
func (c *SafeClient) validateRequestURL(u *url.URL) error {
	return validateURLAllowing(u, c.allowHosts)
}

// validateURLAllowing is ValidateURL with the test-only allow-list: an
// allow-listed host:port still gets scheme + credential checks, but skips the
// IP-range block (httptest servers live on 127.0.0.1). In production the
// allow-list is always nil, so this IS ValidateURL. One definition, used by
// both the client (initial + per-hop) and the service's input validation.
func validateURLAllowing(u *url.URL, allowHosts map[string]bool) error {
	if u != nil && allowHosts[u.Host] {
		if u.Scheme != "http" && u.Scheme != "https" {
			return fmt.Errorf("%w: only http and https URLs are supported", ErrInvalidURL)
		}
		if u.User != nil {
			return fmt.Errorf("%w: credentials in the URL are not allowed", ErrInvalidURL)
		}
		return nil
	}
	return ValidateURL(u)
}

// ValidateURL rejects, before any I/O: non-http(s) schemes, credentials in the
// URL, empty hosts, and IP-literal hosts in blocked ranges (hostname DNS answers
// are enforced later at dial time). Exported so callers can pre-validate user
// input for a clean 400.
func ValidateURL(u *url.URL) error {
	if u == nil {
		return ErrInvalidURL
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("%w: only http and https URLs are supported", ErrInvalidURL)
	}
	if u.User != nil {
		return fmt.Errorf("%w: credentials in the URL are not allowed", ErrInvalidURL)
	}
	host := u.Hostname()
	if host == "" {
		return fmt.Errorf("%w: missing host", ErrInvalidURL)
	}
	if ip := net.ParseIP(strings.Trim(host, "[]")); ip != nil && isDisallowedIP(ip) {
		return fmt.Errorf("%w: address is not allowed", ErrInvalidURL)
	}
	return nil
}

// isDisallowedIP reports whether connecting to ip could reach internal
// infrastructure. net.IP methods handle IPv4-mapped IPv6 (::ffff:a.b.c.d)
// transparently via To4(); NAT64 and IPv4-compatible IPv6 embed a v4 address
// that To4() does NOT surface, so we unwrap and re-check those explicitly
// (defense in depth — these forms only route with a NAT64 gateway/legacy stack,
// absent on Render, but a private embedded v4 must never slip through).
func isDisallowedIP(ip net.IP) bool {
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() || ip.IsMulticast() {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		return isDisallowedV4(v4)
	}
	// v6 that isn't v4-mapped: check for an embedded v4 (NAT64 / v4-compatible).
	if embedded := embeddedV4(ip); embedded != nil {
		return isDisallowedIP(embedded)
	}
	return false
}

// isDisallowedV4 covers the v4 special ranges net.IP's helpers miss.
func isDisallowedV4(v4 net.IP) bool {
	switch {
	case v4[0] == 0: // 0.0.0.0/8 ("this network")
		return true
	case v4[0] == 100 && v4[1]&0xc0 == 64: // 100.64.0.0/10 (CGNAT)
		return true
	case v4[0] == 192 && v4[1] == 0 && v4[2] == 0: // 192.0.0.0/24 (IETF protocol)
		return true
	case v4[0] == 198 && v4[1]&0xfe == 18: // 198.18.0.0/15 (benchmarking)
		return true
	case v4.Equal(net.IPv4bcast): // 255.255.255.255
		return true
	}
	return false
}

// embeddedV4 returns the IPv4 address embedded in a NAT64 (64:ff9b::/96) or
// deprecated IPv4-compatible (::a.b.c.d, high 96 bits zero) IPv6 address, or nil.
func embeddedV4(ip net.IP) net.IP {
	v16 := ip.To16()
	if v16 == nil {
		return nil
	}
	// NAT64 well-known prefix 64:ff9b::/96.
	if bytes.Equal(v16[:4], []byte{0x00, 0x64, 0xff, 0x9b}) && isAllZero(v16[4:12]) {
		return net.IPv4(v16[12], v16[13], v16[14], v16[15])
	}
	// IPv4-compatible ::a.b.c.d (high 96 bits zero). ::/::1 are already handled by
	// the unspecified/loopback checks; a low embedded v4 is caught by isDisallowedV4.
	if isAllZero(v16[:12]) && !(v16[12] == 0 && v16[13] == 0) {
		return net.IPv4(v16[12], v16[13], v16[14], v16[15])
	}
	return nil
}

func isAllZero(b []byte) bool {
	for _, x := range b {
		if x != 0 {
			return false
		}
	}
	return true
}

// Get fetches url with the given User-Agent, enforcing every containment layer.
// The returned body is fully read and capped at the client's default cap; the
// final (post-redirect) URL is returned for provenance.
func (c *SafeClient) Get(ctx context.Context, rawURL, userAgent string) (status int, body []byte, finalURL string, err error) {
	status, body, _, finalURL, err = c.get(ctx, rawURL, userAgent, c.maxBody)
	return status, body, finalURL, err
}

// GetCapped is Get with a per-call body cap (image fetches use a tighter cap
// than page fetches while sharing the client, transport, and job budget).
func (c *SafeClient) GetCapped(ctx context.Context, rawURL, userAgent string, capBytes int64) (status int, body []byte, finalURL string, err error) {
	status, body, _, finalURL, err = c.get(ctx, rawURL, userAgent, capBytes)
	return status, body, finalURL, err
}

// GetWithHeader is Get that also surfaces the response headers — WooCommerce
// pagination reads x-wp-totalpages. Same containment as Get (the header map is
// read-only metadata; no header is ever forwarded across hops).
func (c *SafeClient) GetWithHeader(ctx context.Context, rawURL, userAgent string) (status int, body []byte, header http.Header, finalURL string, err error) {
	return c.get(ctx, rawURL, userAgent, c.maxBody)
}

func (c *SafeClient) get(ctx context.Context, rawURL, userAgent string, capBytes int64) (status int, body []byte, header http.Header, finalURL string, err error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return 0, nil, nil, "", fmt.Errorf("%w: %v", ErrInvalidURL, err)
	}
	if err := c.validateRequestURL(u); err != nil {
		return 0, nil, nil, "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return 0, nil, nil, "", err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "*/*")

	resp, err := c.hc.Do(req)
	if err != nil {
		return 0, nil, nil, "", err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, capBytes+1))
	if err != nil {
		return resp.StatusCode, nil, resp.Header, "", err
	}
	if int64(len(data)) > capBytes {
		return resp.StatusCode, nil, resp.Header, "", fmt.Errorf("response exceeds the %d byte limit", capBytes)
	}
	if c.budget != nil && !c.budget.take(int64(len(data))) {
		return resp.StatusCode, nil, resp.Header, "", errBudgetExhausted
	}
	final := ""
	if resp.Request != nil && resp.Request.URL != nil {
		final = resp.Request.URL.String()
	}
	return resp.StatusCode, data, resp.Header, final, nil
}

var errBudgetExhausted = fmt.Errorf("import job download budget exhausted")

// byteBudget is a shared, thread-safe cap on total bytes a job may download
// across all its requests (pages + images), spanning the fetch AND import phases.
type byteBudget struct {
	mu   sync.Mutex
	left int64
}

func newByteBudget(total int64) *byteBudget { return &byteBudget{left: total} }

// take consumes n bytes; false when the budget is exhausted.
func (b *byteBudget) take(n int64) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if n > b.left {
		b.left = 0
		return false
	}
	b.left -= n
	return true
}

// remaining reports the bytes left (diagnostics/tests).
func (b *byteBudget) remaining() int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.left
}
