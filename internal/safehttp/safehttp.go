// Package safehttp builds an HTTP client hardened against SSRF for fetching
// arbitrary, user- or merchant-supplied URLs. It re-checks the RESOLVED peer IP
// at dial time (defeating DNS rebinding — a hostname that resolves to a private
// address is refused when the socket connects, not merely when the URL is
// parsed), refuses redirects that cross hosts or downgrade from https, and never
// honours *_PROXY env (which would bypass the guard).
//
// It imports only the stdlib and no internal packages, so any caller (the
// external-store connector, the WhatsApp media fetch) can depend on it without
// an import cycle. Use it ONLY for arbitrary/untrusted URL fetches — trusted
// fixed hosts (e.g. graph.facebook.com) don't need it.
package safehttp

import (
	"errors"
	"io"
	"net"
	"net/http"
	"syscall"
	"time"
)

// ErrBlockedHost is returned when a connection targets a disallowed address
// (private, loopback, link-local, CGNAT, cloud-metadata, multicast, …) or when a
// redirect crosses hosts / downgrades away from https.
var ErrBlockedHost = errors.New("safehttp: connection to a disallowed address")

const (
	dialTimeout  = 10 * time.Second
	maxRedirects = 5
)

// cgnat is RFC 6598 shared address space (100.64.0.0/10). It is not covered by
// net.IP.IsPrivate and includes cloud-metadata endpoints such as Alibaba Cloud's
// 100.100.100.200, so it must be blocked explicitly.
var cgnat = mustCIDR("100.64.0.0/10")

func mustCIDR(s string) *net.IPNet {
	_, n, err := net.ParseCIDR(s)
	if err != nil {
		panic(err)
	}
	return n
}

// IsBlockedIP reports whether the server must never connect to ip: loopback,
// RFC1918 private + IPv6 ULA (fc00::/7), link-local unicast (169.254.0.0/16 incl.
// the 169.254.169.254 cloud-metadata endpoint, and fe80::/10), link-local +
// interface-local multicast, any multicast, the unspecified address, and RFC 6598
// CGNAT (100.64.0.0/10 incl. Alibaba Cloud metadata 100.100.100.200).
// IPv4-in-IPv6 is unwrapped first so a mapped literal can't slip past.
func IsBlockedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		ip = v4
	}
	return ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() ||
		ip.IsMulticast() ||
		ip.IsUnspecified() ||
		cgnat.Contains(ip)
}

// Client returns an *http.Client hardened for fetching arbitrary URLs, with the
// given overall timeout. The dial-time Control hook rejects any connection whose
// resolved peer IP is blocked; CheckRedirect refuses a redirect to a different
// host or a non-https scheme.
func Client(timeout time.Duration) *http.Client {
	dialer := &net.Dialer{Timeout: dialTimeout}
	dialer.Control = func(_, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return ErrBlockedHost
		}
		ip := net.ParseIP(host)
		if ip == nil || IsBlockedIP(ip) {
			return ErrBlockedHost
		}
		return nil
	}
	transport := &http.Transport{
		Proxy:                 nil, // never honour *_PROXY env (would bypass the guard)
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          10,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   dialTimeout,
		ExpectContinueTimeout: dialTimeout,
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return errors.New("safehttp: too many redirects")
			}
			if req.URL.Scheme != "https" || req.URL.Host != via[0].URL.Host {
				return ErrBlockedHost
			}
			return nil
		},
	}
}

// ReadAtMost reads up to max bytes from r and reports whether the source
// exceeded that cap (it reads one extra byte to detect overflow). It lets a
// caller bound an arbitrary response body without trusting Content-Length.
func ReadAtMost(r io.Reader, max int64) (data []byte, exceeded bool, err error) {
	data, err = io.ReadAll(io.LimitReader(r, max+1))
	if err != nil {
		return nil, false, err
	}
	if int64(len(data)) > max {
		return data[:max], true, nil
	}
	return data, false, nil
}
