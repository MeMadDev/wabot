package importer

import (
	"fmt"
	"strconv"
	"strings"
)

// Variant squash — the model mismatch fix (research §6 + §7 risk 4). Shopify
// allows up to 3 option axes × 100 variants; our catalogue has ONE option group.
// Squash deterministically and ALWAYS surface a human-readable warning when
// information is collapsed, so the owner can fix it post-import.
//
// Rules (plan-locked):
//   - 0 real axes (Shopify's placeholder "Title"/"Default Title") → plain product.
//   - 1 axis → map directly (dedupe labels keeping the lowest price).
//   - 2–3 axes, total variants ≤ concatVariantLimit → concatenate labels
//     ("Red / L") into one group — lossless, warned.
//   - 2–3 axes, more variants → keep the DOMINANT axis: the one whose values
//     best explain price variance (most distinct per-value prices); ties break
//     to the axis with the most values, then the earlier axis. Lossy, warned.
//   - > maxVariantOptions resulting options → truncate, warned (WhatsApp list
//     limits apply downstream anyway).

const (
	concatVariantLimit = 12
	maxVariantOptions  = 30
)

// rawVariant is a source variant before squashing (any platform maps into it).
type rawVariant struct {
	Opts       [3]string // option values by axis position (empty = axis unused)
	PricePaise int64
	MRPPaise   int64
	Available  bool
	HasQty     bool // true when the source exposes a real count (CSV)
	Qty        int
}

// squashResult carries the product-level pricing/stock derived alongside the group.
type squashResult struct {
	BasePricePaise int64
	BaseMRPPaise   int64
	Stock          string // "" untracked | "0" all sold out | "N" summed count
	Group          VariantGroup
	Warnings       []Warning
}

// squashVariants reduces (axes × variants) to the catalogue's single group.
// axes are the option names in position order; unused positions are "".
func squashVariants(axes []string, vars []rawVariant) squashResult {
	var res squashResult
	real := realAxes(axes, vars)

	// Base price = the cheapest variant (research §6); its compare-at is the MRP.
	for i, v := range vars {
		if i == 0 || v.PricePaise < res.BasePricePaise {
			res.BasePricePaise = v.PricePaise
			res.BaseMRPPaise = v.MRPPaise
		}
	}
	res.Stock = productStock(vars)

	switch {
	case len(real) == 0 || len(vars) <= 1:
		return res // plain product

	case len(real) == 1:
		res.Group = buildGroup(axes[real[0]], vars, func(v rawVariant) string { return v.Opts[real[0]] })

	case len(vars) <= concatVariantLimit:
		names := make([]string, 0, len(real))
		for _, a := range real {
			names = append(names, axes[a])
		}
		res.Group = buildGroup(strings.Join(names, " / "), vars, func(v rawVariant) string {
			parts := make([]string, 0, len(real))
			for _, a := range real {
				if v.Opts[a] != "" {
					parts = append(parts, v.Opts[a])
				}
			}
			return strings.Join(parts, " / ")
		})
		res.Warnings = append(res.Warnings, Warning{
			Code:    WarnVariants,
			Message: fmt.Sprintf("had %d options (%s) — combined into one list", len(real), strings.Join(names, ", ")),
		})

	default:
		dom := dominantAxis(real, vars)
		kept := axes[dom]
		var dropped []string
		for _, a := range real {
			if a != dom {
				dropped = append(dropped, axes[a])
			}
		}
		res.Group = buildGroup(kept, vars, func(v rawVariant) string { return v.Opts[dom] })
		res.Warnings = append(res.Warnings, Warning{
			Code:    WarnVariants,
			Message: fmt.Sprintf("had %d options — kept %q, dropped %s", len(real), kept, strings.Join(dropped, ", ")),
		})
	}

	if n := len(res.Group.Options); n > maxVariantOptions {
		res.Group.Options = res.Group.Options[:maxVariantOptions]
		res.Warnings = append(res.Warnings, Warning{
			Code:    WarnVariants,
			Message: fmt.Sprintf("%d variant options truncated to %d", n, maxVariantOptions),
			Count:   n - maxVariantOptions,
		})
	}
	// Adjust option price overrides relative to the base price.
	for i := range res.Group.Options {
		if res.Group.Options[i].PricePaise == res.BasePricePaise {
			res.Group.Options[i].PricePaise = 0 // no override — base applies
		}
	}
	return res
}

// realAxes returns the indices of axes that actually vary, skipping Shopify's
// single-variant placeholder ("Title" axis with the sole value "Default Title").
func realAxes(axes []string, vars []rawVariant) []int {
	var out []int
	for i, name := range axes {
		if strings.TrimSpace(name) == "" {
			continue
		}
		values := map[string]bool{}
		for _, v := range vars {
			if v.Opts[i] != "" {
				values[v.Opts[i]] = true
			}
		}
		if len(values) == 0 {
			continue
		}
		if strings.EqualFold(name, "Title") && len(values) == 1 && values["Default Title"] {
			continue
		}
		out = append(out, i)
	}
	return out
}

// buildGroup collapses variants into one option group keyed by label(v),
// keeping the lowest price per label and "available if any is". The group name
// and every option label are sanitized (angle brackets/control chars stripped,
// length-capped) — they render into the storefront, so untrusted source option
// text must not carry markup (stored-XSS defense, both Shopify + CSV paths).
func buildGroup(name string, vars []rawVariant, label func(rawVariant) string) VariantGroup {
	type agg struct {
		price     int64
		available bool
		hasQty    bool
		qty       int
	}
	byLabel := map[string]*agg{}
	var order []string
	for _, v := range vars {
		l := strings.TrimSpace(label(v))
		if l == "" {
			continue
		}
		a, ok := byLabel[l]
		if !ok {
			byLabel[l] = &agg{price: v.PricePaise, available: v.Available, hasQty: v.HasQty, qty: v.Qty}
			order = append(order, l)
			continue
		}
		if v.PricePaise < a.price {
			a.price = v.PricePaise
		}
		a.available = a.available || v.Available
		if v.HasQty && a.hasQty {
			a.qty += v.Qty
		} else {
			a.hasQty = false
		}
	}
	g := VariantGroup{Name: sanitizeText(name, maxLabelRunes)}
	for _, l := range order {
		a := byLabel[l]
		opt := Variant{Label: sanitizeText(l, maxLabelRunes), PricePaise: a.price}
		switch {
		case a.hasQty:
			if a.qty <= 0 {
				opt.Stock = "0"
			} else {
				opt.Stock = strconv.Itoa(a.qty)
			}
		case !a.available:
			opt.Stock = "0"
		}
		g.Options = append(g.Options, opt)
	}
	return g
}

// dominantAxis picks the option axis to keep: the one whose values map to the
// most DISTINCT per-value minimum prices (it "explains" the price variance);
// ties break to the axis with the most values, then the earliest position.
func dominantAxis(real []int, vars []rawVariant) int {
	best, bestPrices, bestValues := real[0], -1, -1
	for _, a := range real {
		minByValue := map[string]int64{}
		for _, v := range vars {
			val := v.Opts[a]
			if val == "" {
				continue
			}
			if p, ok := minByValue[val]; !ok || v.PricePaise < p {
				minByValue[val] = v.PricePaise
			}
		}
		distinct := map[int64]bool{}
		for _, p := range minByValue {
			distinct[p] = true
		}
		if len(distinct) > bestPrices || (len(distinct) == bestPrices && len(minByValue) > bestValues) {
			best, bestPrices, bestValues = a, len(distinct), len(minByValue)
		}
	}
	return best
}

// productStock derives the product-level stock string: "0" when every variant is
// unavailable, a summed count when every variant has a real quantity (CSV),
// otherwise "" (untracked — quantities aren't public on the JSON endpoint).
func productStock(vars []rawVariant) string {
	if len(vars) == 0 {
		return ""
	}
	anyAvailable, allQty, total := false, true, 0
	for _, v := range vars {
		if v.Available {
			anyAvailable = true
		}
		if v.HasQty {
			total += v.Qty
		} else {
			allQty = false
		}
	}
	switch {
	case allQty:
		if total <= 0 {
			return "0"
		}
		return strconv.Itoa(total)
	case !anyAvailable:
		return "0"
	default:
		return ""
	}
}
