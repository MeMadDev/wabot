// Package connections is the external-platform store-connect integration: a
// merchant connects an e-commerce platform they already run (v1: WooCommerce;
// Shopify later) so its catalogue can be imported into the SmartSeller shared
// products catalogue.
//
// It is a leaf package (like internal/reputation and internal/delivery): it
// imports only the stdlib, NEVER internal/bot, so the storage layer
// (bot.PostgresStore) can implement connections.Store without an import cycle.
//
// The platform is pluggable behind Connector — WooCommerce ships now; Shopify
// slots in later behind the SAME interface (mirrors the payment.Provider /
// delivery.Provider decisions). Slice 1 is connect + validate + a one-time
// catalogue pull; NO webhooks and NO order/stock sync (that is slice 2).
package connections

import (
	"context"
	"errors"
	"net"
	"net/url"
	"strings"
	"time"
)

// Platform ids.
const (
	PlatformWooCommerce = "woocommerce"
)

// Bounds that keep imported text + fetched responses sane.
const (
	maxRespBytes  = 4 << 20 // cap a products-page response we read into memory
	maxTextLen    = 2000    // cap a mapped name/description
	httpTimeout   = 20 * time.Second
	dialTimeout   = 10 * time.Second
	importPerPage = 50 // products fetched per import page
)

// Credentials are one workspace's connection to an external store. SiteURL is the
// merchant's store origin (https only); ConsumerKey/ConsumerSecret are the
// platform API credentials, decrypted from platform_connections.credentials_enc
// at the call site (never logged, never returned to the client).
type Credentials struct {
	WorkspaceID    string
	SiteURL        string
	ConsumerKey    string
	ConsumerSecret string
}

// Item is a neutral, platform-agnostic catalogue item mapped from an external
// product. ExternalID is the source platform's product id (the re-import key).
// Price is a display string; ImageURL is passed through as-is; Stock is a display
// string ("" = untracked, "0" = sold out).
type Item struct {
	ExternalID  string
	Name        string
	Price       string
	Description string
	ImageURL    string
	Stock       string
}

// ImportPage is one page of mapped items plus the cursor for the next page.
// NextCursor == "" means there are no more pages (import is complete).
type ImportPage struct {
	Items      []Item
	NextCursor string
}

// Connection is a workspace's stored connection as shown to the owner — it NEVER
// carries credentials (write-only). Connected reports whether credentials are
// stored. All fields are non-secret.
type Connection struct {
	Platform        string     `json:"platform"`
	Connected       bool       `json:"connected"`
	SiteURL         string     `json:"site_url,omitempty"`
	Status          string     `json:"status"`
	LastValidatedAt *time.Time `json:"last_validated_at,omitempty"`
	LastImportAt    *time.Time `json:"last_import_at,omitempty"`
}

// SaveInput is an owner upsert of a connection. Credentials are encrypted by the
// store before persistence. Validated sets last_validated_at = now.
type SaveInput struct {
	Platform       string
	SiteURL        string
	ConsumerKey    string
	ConsumerSecret string
	Status         string
	Validated      bool
}

// Store persists per-workspace platform connections (Postgres only). Implemented
// by bot.PostgresStore (in internal/bot, to keep that store with its DB layer).
type Store interface {
	// GetConnection returns the owner-facing view (no secrets); a zero-value
	// Connection when none exists.
	GetConnection(wsID, platform string) (Connection, error)
	ListConnections(wsID string) ([]Connection, error)
	// SaveConnection upserts the connection, encrypting the credentials blob.
	SaveConnection(wsID string, in SaveInput) error
	// GetCredentials returns decrypted credentials for a server-side import
	// (false when not connected).
	GetCredentials(wsID, platform string) (Credentials, bool)
	DeleteConnection(wsID, platform string) error
	// MarkImported stamps last_import_at after a successful import.
	MarkImported(wsID, platform string, at time.Time) error
	// ImportedCount counts products already imported from a source platform.
	ImportedCount(wsID, source string) (int, error)
}

// Connector talks to one external platform. Validate confirms the credentials
// with a real (cheap) API call; ImportProducts pulls one page of catalogue.
type Connector interface {
	Platform() string
	Validate(ctx context.Context, c Credentials) error
	ImportProducts(ctx context.Context, c Credentials, cursor string) (ImportPage, error)
}

// New returns the connector for a platform id. WooCommerce is the only platform
// today; an unknown id is a hard error (never a silent wrong-platform call).
func New(platform string) (Connector, error) {
	switch strings.TrimSpace(platform) {
	case PlatformWooCommerce:
		return newWooCommerce(), nil
	default:
		return nil, errors.New("unsupported platform")
	}
}

// ── URL validation + SSRF guard ────────────────────────────────────────────

// ErrInvalidURL / ErrBlockedHost are returned by the validator. Callers map them
// to a friendly message; they never echo the raw target back to the client.
var (
	ErrInvalidURL  = errors.New("enter a valid https:// store URL")
	ErrBlockedHost = errors.New("that store URL points to a disallowed address")
)

// NormalizeSiteURL validates a merchant-supplied store URL and returns its
// canonical scheme://host origin (path/query stripped — we only ever request the
// fixed wp-json path). It enforces https-only and rejects any URL whose host is a
// LITERAL private/loopback/link-local IP. A hostname that RESOLVES to such an
// address is caught later at dial time (guardedDialer), which also defeats DNS
// rebinding — this parse-time check is the cheap first gate.
func NormalizeSiteURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", ErrInvalidURL
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", ErrInvalidURL
	}
	if u.Scheme != "https" { // https ONLY — reject http:// and every other scheme
		return "", ErrInvalidURL
	}
	host := u.Hostname()
	if host == "" {
		return "", ErrInvalidURL
	}
	// If the host is an IP literal, block private/loopback/link-local ranges now.
	if ip := net.ParseIP(host); ip != nil && isBlockedIP(ip) {
		return "", ErrBlockedHost
	}
	origin := "https://" + u.Host // u.Host keeps an explicit port if present
	return origin, nil
}

// isBlockedIP reports whether an IP is one we must never let the server connect
// to: loopback, RFC1918 private + IPv6 ULA (fc00::/7), link-local unicast
// (169.254.0.0/16 incl. the 169.254.169.254 cloud-metadata endpoint, and
// fe80::/10), link-local + interface-local multicast, the unspecified address,
// and any multicast. IPv4-in-IPv6 is unwrapped first so a mapped literal can't
// slip past the IPv4 checks.
func isBlockedIP(ip net.IP) bool {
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
		ip.IsUnspecified()
}
