package bot

import (
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"

	"github.com/memaddev/wabot/internal/importer"
	"github.com/memaddev/wabot/internal/langdetect"
	"github.com/memaddev/wabot/internal/outbound"
	"github.com/memaddev/wabot/internal/textcap"
)

// This file builds the interactive WhatsApp lists a customer browses — the paged
// catalogue and the category menu — plus the stateless "See more" cursor that
// pages the catalogue in code (0 LLM tokens). buildProductCard (a single-item
// card) and the AI prompt catalogue live in products.go.

// Catalogue paging constants. A WhatsApp list caps at MaxListRows (10) rows
// total, so a page that still has products beyond it spends its LAST row on a
// "See more" cursor (9 product rows + 1 cursor); a final page uses all 10 for
// products. Paging is stateless — the cursor's next offset (and category) is
// encoded into the row ID (catMoreRowID) and decoded back on the tap
// (parseCatMoreID), so no server-side session is needed.
const (
	catMorePrefix     = "catmore_"
	catMoreSection    = "More"
	seeMoreRowTitle   = "See more items"
	catalogueBodyTap  = "Here's what we offer — tap one to see it:"
	catalogueBodyMore = "More from our range — tap one:"
	// maxCatMoreOffset caps a decoded offset so a hostile/absurd id can't drive a
	// giant skip — far beyond any real catalogue.
	maxCatMoreOffset = 100000
	// maxCatMoreCategoryBytes bounds the category encoded into the cursor id so
	// catmore_<offset>_<base64(category)> always fits outbound.MaxRowID (200).
	maxCatMoreCategoryBytes = 96
)

// Customer-facing list labels per language (Hinglish and Hindi; Marathi reads
// Hindi, others English). WhatsApp limits: TestCatalogueLabelsFitWhatsApp.
var (
	catMoreSectionCopy    = langdetect.Copy{langdetect.English: catMoreSection, langdetect.Hinglish: "Aur", langdetect.Hindi: "और"}
	seeMoreRowTitleCopy   = langdetect.Copy{langdetect.English: seeMoreRowTitle, langdetect.Hinglish: "Aur items dekhein", langdetect.Hindi: "और आइटम देखें"}
	catalogueBodyTapCopy  = langdetect.Copy{langdetect.English: catalogueBodyTap, langdetect.Hinglish: "Yeh rahi hamari range — dekhne ke liye kisi ek par tap karein:", langdetect.Hindi: "यह रही हमारी रेंज — देखने के लिए किसी एक पर टैप करें:"}
	catalogueBodyMoreCopy = langdetect.Copy{langdetect.English: catalogueBodyMore, langdetect.Hinglish: "Hamari range se aur — kisi ek par tap karein:", langdetect.Hindi: "हमारी रेंज से और — किसी एक पर टैप करें:"}
	categoryBodyCopy      = langdetect.Copy{langdetect.English: "%s — tap one to see it:", langdetect.Hinglish: "%s — dekhne ke liye kisi ek par tap karein:", langdetect.Hindi: "%s — देखने के लिए किसी एक पर टैप करें:"}
	ourRangeCopy          = langdetect.Copy{langdetect.English: "Our range", langdetect.Hinglish: "Hamari range", langdetect.Hindi: "हमारी रेंज"}
	moreCountCopy         = langdetect.Copy{langdetect.English: "+%d more", langdetect.Hinglish: "+%d aur", langdetect.Hindi: "+%d और"}
	viewCatalogueCopy     = langdetect.Copy{langdetect.English: "View catalogue", langdetect.Hinglish: "Catalogue dekhein", langdetect.Hindi: "कैटलॉग देखें"}
	categoriesBodyCopy    = langdetect.Copy{langdetect.English: "What are you looking for? Tap a category:", langdetect.Hinglish: "Aap kya dhoondh rahe hain? Ek category chunein:", langdetect.Hindi: "आप क्या ढूँढ रहे हैं? एक कैटेगरी चुनें:"}
	browseCategoriesCopy  = langdetect.Copy{langdetect.English: "Browse categories", langdetect.Hinglish: "Categories dekhein", langdetect.Hindi: "कैटेगरी देखें"}
	categoriesTitleCopy   = langdetect.Copy{langdetect.English: "Categories", langdetect.Hindi: "कैटेगरी"}
)

// catMoreRowID encodes a "See more" cursor (the NEXT offset + the category being
// paged) into a list-row ID. The category is base64url-encoded and length-clamped
// so the whole ID fits outbound.MaxRowID.
func catMoreRowID(offset int, category string) string {
	if offset < 0 {
		offset = 0
	}
	enc := base64.RawURLEncoding.EncodeToString([]byte(textcap.Bytes(category, maxCatMoreCategoryBytes)))
	return fmt.Sprintf("%s%d_%s", catMorePrefix, offset, enc)
}

// parseCatMoreID decodes a "See more" cursor. It is hostile-input-safe: a missing
// prefix / malformed shape returns ok=false; a negative or absurd offset is
// clamped; an undecodable category degrades to "" (flat paging) rather than
// failing. It never panics.
func parseCatMoreID(id string) (offset int, category string, ok bool) {
	if !strings.HasPrefix(id, catMorePrefix) {
		return 0, "", false
	}
	rest := id[len(catMorePrefix):]
	sep := strings.IndexByte(rest, '_')
	if sep < 0 {
		return 0, "", false
	}
	n, err := strconv.Atoi(rest[:sep])
	if err != nil {
		return 0, "", false
	}
	if n < 0 {
		n = 0
	}
	if n > maxCatMoreOffset {
		n = maxCatMoreOffset
	}
	cat := ""
	if enc := rest[sep+1:]; enc != "" {
		if b, derr := base64.RawURLEncoding.DecodeString(enc); derr == nil {
			cat = string(b)
		}
		// Undecodable garbage → treat as no category filter, never fail.
	}
	return n, cat, true
}

// activeProductCount counts the active products (the full-catalogue size used to
// decide steering + paging).
func activeProductCount(prods []Product) int {
	n := 0
	for _, p := range prods {
		if p.Active {
			n++
		}
	}
	return n
}

// shouldSteerToCategories reports whether an unfiltered {"type":"catalogue"} entry
// should open the category menu instead of a flat first page: only for a large
// catalogue (> one page of items) that actually has categories to browse by.
func shouldSteerToCategories(prods []Product) bool {
	return activeProductCount(prods) > outbound.MaxListRows && categoryCount(prods) >= 2
}

// buildCataloguePage makes an interactive list of active products, grouped by
// category, starting at offset. When onlyCategory is set, only that category's
// products are included. When active products remain beyond this page it spends
// the last row on a "See more" cursor (so a non-final page = 9 product rows + 1
// cursor; a final page = up to 10 product rows, no cursor). A stale offset past
// the end nudges back to the final page rather than showing nothing. Returns
// false only when there are no matching active products at all.
// Labels are in lang.
func buildCataloguePage(prods []Product, onlyCategory string, offset int, lang langdetect.Lang) (outbound.Message, bool) {
	onlyCategory = strings.TrimSpace(onlyCategory)
	if offset < 0 {
		offset = 0
	}
	var matched []Product
	for _, p := range prods {
		if !p.Active {
			continue
		}
		if onlyCategory != "" && !strings.EqualFold(strings.TrimSpace(p.Category), onlyCategory) {
			continue
		}
		matched = append(matched, p)
	}
	total := len(matched)
	if total == 0 {
		return outbound.Message{}, false
	}
	// A stale/absurd offset (a "See more" tapped after items changed) past the end
	// nudges to the last full page instead of an empty list.
	if offset >= total {
		if offset = total - outbound.MaxListRows; offset < 0 {
			offset = 0
		}
	}

	// Final page iff everything left fits in MaxListRows; otherwise reserve the
	// last row for the "See more" cursor.
	remaining := total - offset
	end := total
	seeMore := false
	if remaining > outbound.MaxListRows {
		end = offset + (outbound.MaxListRows - 1)
		seeMore = true
	}

	bySection := map[string][]outbound.Row{}
	var order []string
	for _, p := range matched[offset:end] {
		cat := p.Category
		if cat == "" {
			cat = ourRangeCopy.In(lang)
		}
		if _, ok := bySection[cat]; !ok {
			order = append(order, cat)
		}
		bySection[cat] = append(bySection[cat], outbound.Row{
			ID:          fmt.Sprintf("prod_%d", p.ID),
			Title:       outbound.Clip(p.Name, outbound.MaxRowTitle),
			Description: outbound.Clip(p.customerPriceLabel(), outbound.MaxRowDesc),
		})
	}
	secs := make([]outbound.Section, 0, len(order)+1)
	for _, cat := range order {
		secs = append(secs, outbound.Section{Title: outbound.Clip(cat, outbound.MaxSectionTitle), Rows: bySection[cat]})
	}
	if seeMore {
		secs = append(secs, outbound.Section{
			Title: catMoreSectionCopy.In(lang),
			Rows: []outbound.Row{{
				ID:          catMoreRowID(end, onlyCategory),
				Title:       seeMoreRowTitleCopy.In(lang),
				Description: fmt.Sprintf(moreCountCopy.In(lang), total-end),
			}},
		})
	}

	body := catalogueBodyTapCopy.In(lang)
	switch {
	case offset > 0:
		body = catalogueBodyMoreCopy.In(lang)
	case onlyCategory != "":
		body = fmt.Sprintf(categoryBodyCopy.In(lang), onlyCategory)
	}
	m := outbound.Message{
		Type:     outbound.TypeList,
		BodyText: body,
		ListCTA:  viewCatalogueCopy.In(lang),
		Sections: secs,
	}
	outbound.UniqueTitles(&m)
	return m, true
}

// buildCategories makes an interactive list of the product categories (tapping a
// category title sends it back to the AI, which then shows that category's items).
// Returns false when there are fewer than 2 real categories (nothing to browse by).
func buildCategories(prods []Product, lang langdetect.Lang) (outbound.Message, bool) {
	var order []string
	seen := map[string]bool{}
	for _, p := range prods {
		if !p.Active {
			continue
		}
		c := strings.TrimSpace(p.Category)
		if c == "" {
			continue
		}
		key := strings.ToLower(c)
		if !seen[key] {
			seen[key] = true
			order = append(order, c)
		}
	}
	if len(order) < 2 {
		return outbound.Message{}, false
	}
	rows := make([]outbound.Row, 0, len(order))
	for _, c := range order {
		if len(rows) >= outbound.MaxListRows {
			break
		}
		rows = append(rows, outbound.Row{
			ID:    "cat_" + textcap.Bytes(c, outbound.MaxRowID-len("cat_")),
			Title: outbound.Clip(c, outbound.MaxRowTitle),
		})
	}
	m := outbound.Message{
		Type:     outbound.TypeList,
		BodyText: categoriesBodyCopy.In(lang),
		ListCTA:  browseCategoriesCopy.In(lang),
		Sections: []outbound.Section{{Title: categoriesTitleCopy.In(lang), Rows: rows}},
	}
	outbound.UniqueTitles(&m)
	return m, true
}

// customerPriceLabel is the price a customer reads on a list row or product
// card. A price that starts with a digit and that ParsePricePaise reads as one
// amount is reworded as ₹ with Indian grouping, keeping its value ("28" → "₹28",
// "25k" → "₹25,000", "1.5 lakh" → "₹1,50,000", "499 only" and "499/-" → "₹499").
// Anything else (a ₹/Rs/INR prefix, "on request", "100-200") is shown as
// written. PriceWithUnit stays untouched: the AI prompt and the price guard
// still see the owner's wording.
func (p Product) customerPriceLabel() string {
	label := p.PriceWithUnit()
	price := strings.TrimSpace(p.Price)
	if price == "" || price[0] < '0' || price[0] > '9' {
		return label
	}
	paise, ok := ParsePricePaise(price)
	if !ok {
		return label
	}
	formatted := importer.FormatINR(paise)
	if formatted == "" {
		return label
	}
	return formatted + strings.TrimPrefix(label, price)
}
