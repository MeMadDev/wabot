package webpush

import (
	"errors"
	"net"
	"net/url"
	"strings"
)

// ErrEndpointNotAllowed is returned for a subscription endpoint that is not an
// https URL on a known push service.
var ErrEndpointNotAllowed = errors.New("webpush: endpoint is not a known push service")

// maxEndpointLen bounds what we store and POST to; real endpoints are ~200-500 bytes.
const maxEndpointLen = 2048

// pushHosts are the exact push-service hosts browsers hand out (Chrome, Edge on
// Android, Samsung, Opera: FCM; Firefox: Mozilla autopush).
var pushHosts = map[string]bool{
	"fcm.googleapis.com":                true,
	"updates.push.services.mozilla.com": true,
}

// pushHostSuffixes cover services that shard by subdomain: Apple
// (web.push.apple.com and regional hosts) and Microsoft WNS (Edge on Windows,
// wns2-*.notify.windows.com). Matched on a dot boundary.
var pushHostSuffixes = []string{
	".push.apple.com",
	".notify.windows.com",
}

// CheckEndpoint reports whether endpoint may be stored and POSTed to: https
// (lowercase scheme),
// default port, no credentials, a host name (never an IP literal) that is on
// the push-service allowlist. The safehttp client additionally refuses a
// private peer address at dial time.
func CheckEndpoint(endpoint string) error {
	// Raw lowercase prefix: what we store must also satisfy the schema check
	// (endpoint like 'https://%'), so "HTTPS://" is refused, not normalised.
	if len(endpoint) > maxEndpointLen || !strings.HasPrefix(endpoint, "https://") {
		return ErrEndpointNotAllowed
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Opaque != "" {
		return ErrEndpointNotAllowed
	}
	if p := u.Port(); p != "" && p != "443" {
		return ErrEndpointNotAllowed
	}
	host := strings.ToLower(u.Hostname())
	if host == "" || net.ParseIP(host) != nil {
		return ErrEndpointNotAllowed
	}
	if pushHosts[host] {
		return nil
	}
	for _, suf := range pushHostSuffixes {
		if strings.HasSuffix(host, suf) && len(host) > len(suf) {
			return nil
		}
	}
	return ErrEndpointNotAllowed
}
