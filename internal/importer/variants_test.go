package importer

import (
	"fmt"
	"strings"
	"testing"
)

func v(o1, o2, o3 string, paise int64, available bool) rawVariant {
	rv := rawVariant{PricePaise: paise, Available: available}
	rv.Opts[0], rv.Opts[1], rv.Opts[2] = o1, o2, o3
	return rv
}

// The common SMB case: one real option maps directly, no warning.
func TestSquashSingleOption(t *testing.T) {
	res := squashVariants([]string{"Size", "", ""}, []rawVariant{
		v("S", "", "", 49900, true),
		v("M", "", "", 49900, true),
		v("L", "", "", 54900, false),
	})
	if res.BasePricePaise != 49900 {
		t.Fatalf("base price = %d, want 49900 (min variant)", res.BasePricePaise)
	}
	if res.Group.Name != "Size" || len(res.Group.Options) != 3 {
		t.Fatalf("group = %+v, want Size with 3 options", res.Group)
	}
	if len(res.Warnings) != 0 {
		t.Fatalf("unexpected warnings: %+v", res.Warnings)
	}
	// The premium option overrides price; the base-price options don't.
	if res.Group.Options[0].PricePaise != 0 || res.Group.Options[2].PricePaise != 54900 {
		t.Fatalf("price overrides wrong: %+v", res.Group.Options)
	}
	// The unavailable option is marked sold out; product stays in stock.
	if res.Group.Options[2].Stock != "0" || res.Stock != "" {
		t.Fatalf("stock wrong: opt=%q product=%q", res.Group.Options[2].Stock, res.Stock)
	}
}

// Shopify's placeholder ("Title"/"Default Title") must NOT become a variant group.
func TestSquashDefaultTitleIsPlainProduct(t *testing.T) {
	res := squashVariants([]string{"Title", "", ""}, []rawVariant{
		v("Default Title", "", "", 13500, true),
	})
	if len(res.Group.Options) != 0 {
		t.Fatalf("placeholder option produced a group: %+v", res.Group)
	}
	if res.BasePricePaise != 13500 {
		t.Fatalf("base price = %d", res.BasePricePaise)
	}
}

// ≤12 total variants with 2 options → lossless concatenation ("Red / L") + warning.
func TestSquashTwoOptionsConcatenates(t *testing.T) {
	res := squashVariants([]string{"Colour", "Size", ""}, []rawVariant{
		v("Red", "S", "", 29900, true),
		v("Red", "L", "", 31900, true),
		v("Blue", "S", "", 29900, true),
		v("Blue", "L", "", 31900, true),
	})
	if res.Group.Name != "Colour / Size" {
		t.Fatalf("group name = %q", res.Group.Name)
	}
	if len(res.Group.Options) != 4 || res.Group.Options[1].Label != "Red / L" {
		t.Fatalf("options = %+v", res.Group.Options)
	}
	if !hasWarnCode(res.Warnings, WarnVariants) {
		t.Fatalf("expected a variants warning, got %+v", res.Warnings)
	}
}

// >12 variants: keep the dominant axis — the one whose values explain the price
// variance (Size here: prices differ by size, not colour).
func TestSquashDominantAxisByPriceVariance(t *testing.T) {
	var vars []rawVariant
	colours := []string{"Red", "Blue", "Green", "Black", "White", "Pink", "Grey"}
	sizes := []string{"S", "M", "L"}
	priceBySize := map[string]int64{"S": 29900, "M": 34900, "L": 39900}
	for _, c := range colours {
		for _, sz := range sizes {
			vars = append(vars, v(c, sz, "", priceBySize[sz], true))
		}
	}
	res := squashVariants([]string{"Colour", "Size", ""}, vars) // 21 variants > 12
	if res.Group.Name != "Size" {
		t.Fatalf("dominant axis = %q, want Size (explains the price variance)", res.Group.Name)
	}
	if len(res.Group.Options) != 3 {
		t.Fatalf("options = %+v, want the 3 sizes", res.Group.Options)
	}
	warn := warnMessages(res.Warnings)
	if !strings.Contains(warn, "kept \"Size\"") || !strings.Contains(warn, "Colour") {
		t.Fatalf("warning should say what was kept and dropped: %q", warn)
	}
}

// Price-flat catalogues fall back to the axis with the most values.
func TestSquashDominantAxisByMostValuesOnTie(t *testing.T) {
	var vars []rawVariant
	for _, c := range []string{"Red", "Blue"} {
		for _, sz := range []string{"S", "M", "L", "XL", "XXL", "3XL", "4XL"} {
			vars = append(vars, v(c, sz, "", 29900, true))
		}
	}
	res := squashVariants([]string{"Colour", "Size", ""}, vars) // 14 variants > 12
	if res.Group.Name != "Size" {
		t.Fatalf("dominant axis = %q, want Size (most values)", res.Group.Name)
	}
}

// >30 resulting options truncate with a warning (WhatsApp list limits downstream).
func TestSquashTruncatesOver30Options(t *testing.T) {
	var vars []rawVariant
	for i := 0; i < 40; i++ {
		vars = append(vars, v(fmt.Sprintf("Shade %02d", i), "", "", 19900, true))
	}
	res := squashVariants([]string{"Shade", "", ""}, vars)
	if len(res.Group.Options) != maxVariantOptions {
		t.Fatalf("options = %d, want %d", len(res.Group.Options), maxVariantOptions)
	}
	if !hasWarnCode(res.Warnings, WarnVariants) {
		t.Fatalf("expected truncation warning, got %+v", res.Warnings)
	}
}

// All variants unavailable → the product itself reads sold out (research §4.1
// stock mapping); CSV quantities sum when every variant has one.
func TestSquashStockDerivation(t *testing.T) {
	res := squashVariants([]string{"Size", "", ""}, []rawVariant{
		v("S", "", "", 49900, false),
		v("M", "", "", 49900, false),
	})
	if res.Stock != "0" {
		t.Fatalf("all-unavailable stock = %q, want 0", res.Stock)
	}

	withQty := func(rv rawVariant, q int) rawVariant { rv.HasQty, rv.Qty = true, q; return rv }
	res = squashVariants([]string{"Size", "", ""}, []rawVariant{
		withQty(v("S", "", "", 49900, true), 3),
		withQty(v("M", "", "", 49900, true), 4),
	})
	if res.Stock != "7" {
		t.Fatalf("summed CSV stock = %q, want 7", res.Stock)
	}
	if res.Group.Options[0].Stock != "3" {
		t.Fatalf("per-option stock = %q, want 3", res.Group.Options[0].Stock)
	}
}

// The MRP travels with the CHEAPEST variant (that's the base price's compare-at).
func TestSquashBaseMRPFollowsCheapestVariant(t *testing.T) {
	a := v("S", "", "", 49900, true)
	a.MRPPaise = 59900
	b := v("M", "", "", 44900, true)
	b.MRPPaise = 54900
	res := squashVariants([]string{"Size", "", ""}, []rawVariant{a, b})
	if res.BasePricePaise != 44900 || res.BaseMRPPaise != 54900 {
		t.Fatalf("base=%d mrp=%d, want 44900/54900", res.BasePricePaise, res.BaseMRPPaise)
	}
}

func hasWarnCode(ws []Warning, code string) bool {
	for _, w := range ws {
		if w.Code == code {
			return true
		}
	}
	return false
}

func warnMessages(ws []Warning) string {
	var parts []string
	for _, w := range ws {
		parts = append(parts, w.Message)
	}
	return strings.Join(parts, " | ")
}
