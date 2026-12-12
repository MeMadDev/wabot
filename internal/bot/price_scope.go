package bot

import (
	"cmp"
	"slices"
)

// priceScope is what a set of amounts may be, built from named items and the
// conversation's numbers (price_guard.go explains the rules).
type priceScope struct {
	g        *priceGuard
	owner    bool              // owner amounts count (no catalogue item beside the amount)
	named    map[int64]bool    // prices, MRPs and variant prices of the items in scope
	savings  []int64           // MRP − price of an item in scope
	qty      []int64           // 1, then the quantities the conversation states
	pcts     []int64           // percentages the conversation states
	terms    []priceTerm       // anchored base × stated quantity, by value
	addends  []priceTerm       // the terms a sum may use: shown in the reply (value or base), or on a firmly named item's base
	termBase map[int64][]int64 // term value → the bases that make it
	ownerMul map[int64]bool    // an owner amount × a stated quantity
	overflow bool              // past maxScopeTerms: only exact amounts pass
}

// priceTerm is one base × quantity: v, made from base.
type priceTerm struct{ base, v int64 }

// newScope: items are the named items (loose: named by one shared word),
// quoted the amounts the reply itself quotes (an allowed one becomes a base
// too), shown every exact amount the reply writes, owner whether owner amounts
// count. A sum adds terms on firmly named items or shown amounts: "Royal Canin
// ₹3,349" is two loosely named lines added up, neither shown, and is held.
func (g *priceGuard) newScope(items []Product, loose []bool, quoted []quotedAmount, shown map[int64]bool, qty, pcts []int64, owner bool) *priceScope {
	g.build()
	sc := &priceScope{g: g, owner: owner, named: map[int64]bool{}, qty: qty, pcts: pcts,
		termBase: map[int64][]int64{}, ownerMul: map[int64]bool{}}
	var bases []int64
	firm := map[int64]bool{} // bases of firmly named items
	for i, p := range items {
		for _, v := range productPrices(p) {
			if !loose[i] {
				firm[v] = true
			}
			if !sc.named[v] {
				sc.named[v] = true
				bases = append(bases, v)
			}
		}
		pv, ok1 := ParsePricePaise(p.Price)
		mv, ok2 := ParsePricePaise(p.MRP)
		if ok1 && ok2 && mv > pv {
			sc.savings = append(sc.savings, mv-pv)
		}
	}
	for _, a := range quoted {
		if !a.approx && a.paise > 0 && sc.exact(a.paise) && !slices.Contains(bases, a.paise) {
			bases = append(bases, a.paise)
		}
	}
	if len(bases)*len(qty) > maxScopeTerms {
		sc.overflow = true
		return sc
	}
	for _, b := range bases {
		for _, k := range qty {
			sc.terms = append(sc.terms, priceTerm{b, b * k})
			sc.termBase[b*k] = append(sc.termBase[b*k], b)
		}
	}
	slices.SortFunc(sc.terms, func(x, y priceTerm) int { return cmp.Compare(x.v, y.v) })
	for _, t := range sc.terms {
		if firm[t.base] || shown[t.v] || shown[t.base] {
			sc.addends = append(sc.addends, t)
		}
	}
	if owner {
		for _, b := range g.ownerBases {
			for _, k := range qty[1:] {
				sc.ownerMul[b*k] = true
			}
		}
	}
	return sc
}

// exact: an amount allowed as written.
func (sc *priceScope) exact(v int64) bool {
	return v == 0 || sc.named[v] || (sc.owner && sc.g.ownerExact[v])
}

// termOn reports whether v is a term on a base other than the excluded ones.
func (sc *priceScope) termOn(v int64, not ...int64) bool {
	for _, b := range sc.termBase[v] {
		if !slices.Contains(not, b) {
			return true
		}
	}
	return false
}

// sumOf: v is one term, or the sum of two or three terms on different bases,
// all but the last from addends (shown in the reply; the last one too, see
// addend). Both are sorted by value, so each loop stops at the first term too
// big.
func (sc *priceScope) sumOf(v int64) bool {
	if sc.termOn(v) {
		return true
	}
	for i, a := range sc.addends {
		r := v - a.v
		if r <= 0 {
			break
		}
		if sc.addend(r, a.base) {
			return true
		}
		for _, b := range sc.addends[i+1:] {
			r2 := r - b.v
			if r2 <= 0 {
				break
			}
			if b.base != a.base && sc.addend(r2, a.base, b.base) {
				return true
			}
		}
	}
	return false
}

// addend reports whether v is a shown term on a base other than the excluded
// ones.
func (sc *priceScope) addend(v int64, not ...int64) bool {
	i, ok := slices.BinarySearchFunc(sc.addends, v, func(t priceTerm, v int64) int { return cmp.Compare(t.v, v) })
	for ; ok && i < len(sc.addends) && sc.addends[i].v == v; i++ {
		if !slices.Contains(not, sc.addends[i].base) {
			return true
		}
	}
	return false
}

// saving: an item's MRP − price, times a stated quantity.
func (sc *priceScope) saving(v int64) bool {
	for _, s := range sc.savings {
		for _, k := range sc.qty {
			if s*k == v {
				return true
			}
		}
	}
	return false
}

func (sc *priceScope) allowed(a quotedAmount) bool {
	v := a.paise
	if sc.exact(v) {
		return true
	}
	if sc.overflow {
		return false
	}
	if a.approx {
		for _, t := range sc.terms {
			if near(v, t.v, t.v*approxShare/100) {
				return true
			}
		}
		return sc.sumOf(v)
	}
	if sc.saving(v) || sc.ownerMul[v] || sc.sumOf(v) {
		return true
	}
	perUnit := perUnitRE.MatchString(a.after) && !perPeriodRE.MatchString(a.after)
	for _, t := range sc.terms {
		for _, p := range sc.pcts {
			if near(t.v*p/100, v, roundingPaise) {
				return true
			}
		}
		if perUnit {
			for _, k := range sc.qty[1:] {
				if near(t.v/k, v, roundingPaise) {
					return true
				}
			}
		}
	}
	return false
}

// batchScopes picks the scope for each amount of one batch: the items beside
// it, a button's or list row's message body, or the whole batch.
type batchScopes struct {
	g              *priceGuard
	items          []Product
	loose          []bool
	quoted         []quotedAmount
	shown          map[int64]bool
	qty, pcts      []int64
	global, option *priceScope            // option: the batch without owner amounts
	beside         map[string]*priceScope // per set of items an amount sits next to
}

// allowed: amount j of text (one message; its body ends at bodyLen, so later
// amounts are in buttons or list rows) may be quoted.
func (bs *batchScopes) allowed(text string, amounts []quotedAmount, j, bodyLen int) bool {
	g, a := bs.g, amounts[j]
	local, loose := g.besideItems(text, amounts, j)
	option := a.start >= bodyLen
	if len(local) == 0 && option {
		local, loose = g.namedIn(text[:bodyLen])
		// an owner amount labelled in the owner's own words on the option
		// itself ("Home delivery ₹999"; an unlabelled "₹600 book karo" reads
		// its body, "Grooming bath"); under a catalogue item it takes two of
		// them, one an anchor ("Bath ₹600" and "Free home ₹999" under an item
		// are held)
		n, anchors := g.ownerFor(a.paise, optionLabel(text, a, bodyLen))
		if g.ownerExact[a.paise] && anchors >= 1 && (len(local) == 0 || n >= 2) {
			return true
		}
	}
	if len(local) == 0 && !option && opensLine(text, a) && !g.headingAmount(text, a) {
		// a line led by its amount is about what the line names past its
		// clause ("₹1,850 only, leash")
		local, loose = g.namedIn(lineAfter(text, a))
	}
	if len(local) > 0 && !slices.Contains(loose, false) {
		local, loose = g.withFirm(text, amounts, j, local, loose)
	}
	sc := bs.global
	switch {
	case len(local) > 0:
		key := itemsKey(local)
		if bs.beside[key] == nil {
			bs.beside[key] = g.newScope(local, loose, nil, bs.shown, bs.qty, bs.pcts, false)
		}
		sc = bs.beside[key]
	case option && g.ownerExact[a.paise], // a bare owner amount as an option ("₹999" under "Kaunsa pack lenge?")
		g.ownerExact[a.paise] && !g.ownerBeside(text, amounts, j):
		if bs.option == nil {
			bs.option = g.newScope(bs.items, bs.loose, bs.quoted, bs.shown, bs.qty, bs.pcts, false)
		}
		sc = bs.option
	}
	return sc.allowed(a)
}

// ownerBeside: an owner amount with no item in its clause keeps the owner's
// meaning only when its clause says so in the owner's words ("₹999 se upar
// delivery free") or its sentence names no catalogue item: "Drools No. 1
// choice hai, ₹999" is a price for Drools, not the delivery threshold.
func (g *priceGuard) ownerBeside(text string, amounts []quotedAmount, j int) bool {
	lo, hi := clauseOf(text, amounts, j)
	if _, anchors := g.ownerFor(amounts[j].paise, text[lo:hi]); anchors >= 1 {
		return true
	}
	items, _ := g.namedIn(text[g.sentenceStart(text, amounts, j):hi])
	return len(items) == 0
}

// withFirm adds, to a clause that names items only loosely, the items named
// in full earlier in the same sentence (sentenceStart): one word there
// ("buffet", "bed") is a weak anchor, so "Birthday Party Package covers ... and
// buffet ... at ₹45,000" keeps the package's price. Nothing past a sentence
// break or an earlier amount counts ("Mini Puppy is our bestseller. The leash
// is ₹1,850", "Mini Puppy is ₹1,850. Leash ₹1,850"), nor the conversation's
// items ("Maxi Adult?" then "The leash is ₹3,450"): the loose item must carry
// its own price.
func (g *priceGuard) withFirm(text string, amounts []quotedAmount, j int, local []Product, loose []bool) ([]Product, []bool) {
	from := g.sentenceStart(text, amounts, j)
	if j > 0 { // not the words the previous amount read as its own ("₹1,850 Drools Chicken Adult, ₹799 Persian")
		_, _, prev := g.besideSpan(text, amounts, j-1)
		from = max(from, prev)
	}
	span, spanLoose := g.namedIn(text[from:amounts[j].start])
	local, loose = slices.Clone(local), slices.Clone(loose)
	for i, p := range span {
		if !spanLoose[i] && !slices.ContainsFunc(local, func(q Product) bool { return q.Name == p.Name && q.Price == p.Price }) {
			local, loose = append(local, p), append(loose, false)
		}
	}
	return local, loose
}
