package httpapi

import "github.com/memaddev/wabot/internal/products"

// publicPriceBook is the price book as the public may see it: a product whose
// price is not public (products.PricePublic) keeps its row, so the site and the
// signup page still learn it is hidden, but every price on it is zeroed.
func publicPriceBook(book []products.Product) []products.Product {
	return ownerPriceBook(book, nil)
}

// ownerPriceBook is publicPriceBook except that the products in held keep
// their prices.
func ownerPriceBook(book []products.Product, held map[products.SKU]bool) []products.Product {
	out := make([]products.Product, 0, len(book))
	for _, p := range book {
		if !products.PricePublic(p) && !held[p.SKU] {
			p = products.Product{SKU: p.SKU, Name: p.Name, Status: p.Status}
		}
		out = append(out, p)
	}
	return out
}

// heldProducts is the set of products the workspace has an entitlement row for.
// A lookup error yields the empty set: prices are then withheld, never leaked.
func (s *Server) heldProducts(wsID string) map[products.SKU]bool {
	held := map[products.SKU]bool{}
	es, ok := s.entitlementStore()
	if !ok || wsID == "" {
		return held
	}
	ents, err := es.Entitlements(wsID)
	if err != nil {
		s.log.Error("price book: entitlement lookup failed", "ws", wsID, "error", err)
		return held
	}
	for _, e := range ents {
		held[e.SKU] = true
	}
	return held
}
