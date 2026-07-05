package importer

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

// Platform detection — deterministic cheap probes (research §5 step 1). The
// cascade is ordered; adding a platform (WooCommerce, Wix, Dukaan — S7) is one
// more entry, no restructuring.

// probe tries to identify one platform; ok=false means "not this one" (not an error).
type probe struct {
	platform Platform
	check    func(ctx context.Context, c *SafeClient, origin string) bool
}

// detectCascade holds the cheap, API-backed probes (each does its own fetch).
// The generic classifier (Wix/Dukaan/generic — a single homepage fetch) runs
// AFTER these in Detect, so a random non-store URL still fails fast.
var detectCascade = []probe{
	{PlatformShopify, probeShopify},
	{PlatformWooCommerce, probeWoo},
}

// Detect identifies the platform behind origin (scheme://host). It runs the
// API probes first (Shopify, WooCommerce), then one homepage classification
// (Wix / Dukaan / generic). Returns ErrUnsupportedPlatform when nothing matches
// — the API layer surfaces the "upload your CSV instead" message.
func Detect(ctx context.Context, c *SafeClient, origin string) (Platform, error) {
	for _, p := range detectCascade {
		if p.check(ctx, c, origin) {
			return p.platform, nil
		}
	}
	if plat := classifyGeneric(ctx, c, origin); plat != PlatformUnknown {
		return plat, nil
	}
	return PlatformUnknown, ErrUnsupportedPlatform
}

// probeShopify: GET /products.json?limit=1 returning JSON with a products array
// IS the detector (verified live, research §4.1); a homepage cdn.shopify.com
// sniff corroborates when the endpoint is walled by a WAF.
func probeShopify(ctx context.Context, c *SafeClient, origin string) bool {
	if _, ok := fetchProductsPage(ctx, c, origin, 1, 1, importerUA); ok {
		return true
	}
	// One browser-UA retry (research §7 risk 1 — WAF challenge pages).
	if _, ok := fetchProductsPage(ctx, c, origin, 1, 1, browserUA); ok {
		return true
	}
	// Corroboration: Shopify storefront HTML always references cdn.shopify.com.
	status, body, _, err := c.Get(ctx, origin, browserUA)
	if err != nil || status != 200 {
		return false
	}
	return strings.Contains(string(body), "cdn.shopify.com")
}

// fetchProductsPage GETs /products.json for one page and parses it. ok=false on
// any non-200, non-JSON, or challenge response.
func fetchProductsPage(ctx context.Context, c *SafeClient, origin string, limit, page int, ua string) ([]shopifyProduct, bool) {
	u := fmt.Sprintf("%s/products.json?limit=%d&page=%d", origin, limit, page)
	status, body, _, err := c.Get(ctx, u, ua)
	if err != nil || status != 200 {
		return nil, false
	}
	var payload struct {
		Products []shopifyProduct `json:"products"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, false // HTML challenge page / password page / not Shopify
	}
	return payload.Products, true
}

// NormalizeOrigin turns pasted user input ("mystore.com/collections/all") into
// a canonical scheme://host origin, defaulting to https when no scheme given.
func NormalizeOrigin(raw string) (string, error) {
	u, err := parseOrigin(raw)
	if err != nil {
		return "", err
	}
	if err := ValidateURL(u); err != nil {
		return "", err
	}
	return u.Scheme + "://" + u.Host, nil
}

// parseOrigin parses user input into a URL without the safety validation (the
// caller applies ValidateURL / the allow-list-aware variant).
func parseOrigin(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, ErrInvalidURL
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidURL, err)
	}
	return u, nil
}
