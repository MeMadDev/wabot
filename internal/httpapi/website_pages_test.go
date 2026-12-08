package httpapi

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/website"
)

// The S9 product-page + multi-page payload logic lives in pure helpers (the handler is
// store plumbing around them). These tests pin that logic offline — including the
// regression that referencedProducts still behaves byte-identically for a legacy config.

func prod(id int64, name, cat string, active bool) bot.Product {
	return bot.Product{ID: id, Name: name, Category: cat, Active: active}
}

func productIDs(ps []bot.Product) []int64 {
	out := make([]int64, len(ps))
	for i, p := range ps {
		out[i] = p.ID
	}
	return out
}

func eqIDs(a []int64, b ...int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestReferencedProducts_CollectsHomePagesTemplate(t *testing.T) {
	all := []bot.Product{
		prod(1, "One", "A", true),
		prod(2, "Two", "B", true),
		prod(3, "Three", "A", false), // inactive → never referenced
		prod(4, "Four", "A", true),
	}
	cfg := website.Config{
		Sections: []website.Section{{Type: "services", ProductIDs: []int64{1, 2}}},
		Pages: []website.Page{
			{Handle: "shop2", Sections: []website.Section{{Type: "services", ProductIDs: []int64{2, 4}}}}, // 2 dup
		},
		ProductTemplate: &website.ProductTemplate{
			Sections: []website.Section{{Type: "services", ProductIDs: []int64{3}}}, // inactive → skipped
		},
	}
	got := productIDs(referencedProducts(cfg, all))
	if !eqIDs(got, 1, 2, 4) {
		t.Fatalf("referenced = %v, want [1 2 4] (home, then page, deduped, inactive excluded)", got)
	}
}

func TestReferencedProducts_LegacyIsHomeOnly(t *testing.T) {
	all := []bot.Product{prod(1, "One", "A", true), prod(2, "Two", "B", true)}
	cfg := website.Config{Sections: []website.Section{{Type: "services", ProductIDs: []int64{2}}}}
	got := productIDs(referencedProducts(cfg, all))
	if !eqIDs(got, 2) {
		t.Fatalf("legacy referenced = %v, want [2] (home only, unchanged behaviour)", got)
	}
}

func TestRelatedProducts_SameCategoryFirstActiveExcludeSelf(t *testing.T) {
	all := []bot.Product{
		prod(1, "Self", "A", true),
		prod(2, "SameA", "A", true),
		prod(3, "OtherB", "B", true),
		prod(4, "InactiveA", "A", false),
		prod(5, "SameA2", "A", true),
	}
	got := productIDs(relatedProducts(all, all[0], 8))
	if !eqIDs(got, 2, 5, 3) {
		t.Fatalf("related = %v, want [2 5 3] (same-cat first, self+inactive excluded)", got)
	}
	// The cap bounds the row.
	if capped := productIDs(relatedProducts(all, all[0], 2)); !eqIDs(capped, 2, 5) {
		t.Fatalf("capped related = %v, want [2 5]", capped)
	}
	// A self product with no category still fills from the rest (no same-cat group).
	noCat := relatedProducts(all, prod(9, "Loner", "", true), 8)
	if len(noCat) != 4 { // all four others (2,3,5 + the actual catalogue's active minus none)
		t.Fatalf("no-category related count = %d, want 4", len(noCat))
	}
}

func TestActiveHandlesAndWithHandles(t *testing.T) {
	all := []bot.Product{prod(1, "Blue Shirt", "A", true), prod(2, "Hidden", "A", false)}
	h := activeHandles(all)
	if len(h) != 1 || h[0] != "blue-shirt-1" {
		t.Fatalf("activeHandles = %v, want [blue-shirt-1]", h)
	}
	// activeHandles is always non-nil (JSON [] not null).
	if activeHandles(nil) == nil {
		t.Error("activeHandles(nil) must be non-nil")
	}
	wrapped := withHandles(all)
	if len(wrapped) != 2 || wrapped[0].Handle != "blue-shirt-1" || wrapped[1].Handle != "hidden-2" {
		t.Fatalf("withHandles handles wrong: %+v", wrapped)
	}
	// The embedded product fields are preserved (superset JSON shape).
	if wrapped[0].Product.ID != 1 || wrapped[0].Product.Name != "Blue Shirt" {
		t.Errorf("withHandles dropped product fields: %+v", wrapped[0])
	}
}

// TestStorefrontProduct_OmitsAINotes is a shipped regression for the D1 leak: the
// PUBLIC storefront shape must never expose a product's private ai_notes, on either
// the site products list (withHandles) or the product page (single + related, both
// routed through newStorefrontProduct). The authed editor endpoint keeps the field.
func TestStorefrontProduct_OmitsAINotes(t *testing.T) {
	const secret = "PRIVATE-MARGIN-NOTE"
	p := bot.Product{ID: 7, Name: "Serum", Description: "Public copy", AINotes: secret, Active: true}

	// GET /public/site/{slug} products list — and the product-page related list,
	// which also builds through withHandles.
	listJSON, err := json.Marshal(withHandles([]bot.Product{p}))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(listJSON), "ai_notes") || strings.Contains(string(listJSON), secret) {
		t.Errorf("storefront list leaked ai_notes: %s", listJSON)
	}
	// Sanity: the PUBLIC description is still present (we dropped the right field).
	if !strings.Contains(string(listJSON), "Public copy") {
		t.Errorf("storefront list dropped the public description: %s", listJSON)
	}

	// GET /public/site/{slug}/product/{handle} — the single product shape.
	pageJSON, err := json.Marshal(newStorefrontProduct(p, "serum-7"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(pageJSON), "ai_notes") || strings.Contains(string(pageJSON), secret) {
		t.Errorf("product page leaked ai_notes: %s", pageJSON)
	}

	// The helper must clear a COPY, not mutate the caller's product (the editor
	// still needs the note on the authed round-trip).
	if p.AINotes != secret {
		t.Errorf("newStorefrontProduct mutated the caller's product: %q", p.AINotes)
	}
}

func TestAggregateRating(t *testing.T) {
	if r := aggregateRating(nil); r.Count != 0 || r.Avg != 0 {
		t.Errorf("empty aggregate = %+v, want zero", r)
	}
	r := aggregateRating([]bot.Review{{Rating: 5}, {Rating: 3}})
	if r.Count != 2 || r.Avg != 4 {
		t.Errorf("aggregate = %+v, want {avg 4 count 2}", r)
	}
}

func TestReferencedProducts_DropsMissingIDsDefensively(t *testing.T) {
	all := []bot.Product{prod(1, "One", "A", true)}
	cfg := website.Config{Sections: []website.Section{{Type: "services", ProductIDs: []int64{1, 42}}}}
	got := productIDs(referencedProducts(cfg, all))
	if !eqIDs(got, 1) {
		t.Fatalf("referenced = %v, want [1] (unknown id 42 dropped)", got)
	}
}
