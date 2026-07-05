package importer

import (
	"context"
	"fmt"
	"time"
)

// Fetch dispatch — the per-platform head of the fetch phase. runFetch (service.go)
// owns the shared tail (currency gate, LLM enhancement, preview); this file maps
// a detected platform to its fetcher and returns the ONE shape every source
// normalizes into: (products, detected currency, warnings). Adding a platform is
// one case here, not a new pipeline.

// fetchCatalogue dispatches by the job's detected source.
func (s *Service) fetchCatalogue(ctx context.Context, job Job, client *SafeClient, onPage func(int)) ([]ImportedProduct, string, []Warning, error) {
	switch {
	case job.Source == PlatformShopify:
		return fetchShopify(ctx, client, job.SourceURL, s.politeness, onPage)
	case job.Source == PlatformWooCommerce:
		f := &wooFetcher{client: client, origin: job.SourceURL, interval: s.politeness, onPage: onPage}
		return f.fetchAll(ctx)
	case genericCascade(job.Source):
		f := &genericFetcher{client: client, origin: job.SourceURL, interval: s.politeness, provider: s.provider, onPage: onPage}
		return f.fetchAll(ctx)
	default:
		return nil, "", nil, fmt.Errorf("unsupported import source %q", job.Source)
	}
}

// fetchShopify runs the Shopify paginated-JSON fetch, normalizes each product,
// and detects the store currency from one product page (products.json carries no
// currency field). Returns the same (products, currency, warnings) shape as the
// other fetchers.
func fetchShopify(ctx context.Context, client *SafeClient, origin string, interval time.Duration, onPage func(int)) ([]ImportedProduct, string, []Warning, error) {
	f := &shopifyFetcher{client: client, origin: origin, interval: interval, onPage: onPage}
	raw, warnings, err := f.fetchAll(ctx)
	if err != nil {
		return nil, "", nil, err
	}
	if len(raw) == 0 {
		return nil, "", warnings, nil
	}
	products := make([]ImportedProduct, 0, len(raw))
	for _, sp := range raw {
		products = append(products, normalizeShopify(origin, sp))
	}
	currency := detectCurrency(ctx, client, products[0].SourceURL)
	return products, currency, warnings, nil
}

// currencyWarning returns the preview warning for a non-INR / undetected store
// currency (research §7 risk 2 — never auto-convert FX). ok=false for INR.
func currencyWarning(currency string) (Warning, bool) {
	if currency == "INR" {
		return Warning{}, false
	}
	if currency == "" {
		return Warning{Code: WarnCurrency, Value: "unknown",
			Message: "could not confirm the store's currency — confirm before importing prices"}, true
	}
	return Warning{Code: WarnCurrency, Value: currency,
		Message: fmt.Sprintf("prices at the source look like %s, not ₹ — confirm how to import them", currency)}, true
}
