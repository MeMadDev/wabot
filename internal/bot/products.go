package bot

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/memaddev/wabot/internal/outbound"
)

// ErrNotFound is returned by workspace-scoped mutations when the target row isn't
// in the caller's workspace, so the API fails closed with a 404 rather than
// silently succeeding on a cross-workspace attempt.
var ErrNotFound = errors.New("not found")

// Product is a catalogue item / service. Prices are stored as display strings
// (e.g. "₹1,799", "From ₹2500") so any format from a site works. The AI reads
// products as context and references them by name; the server substitutes the
// exact content (no hallucinated prices).
type Product struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Price       string `json:"price,omitempty"`
	// MRP is the optional original price; when higher than Price (the sale price) the
	// storefront shows it struck through with an "X% off" badge.
	MRP      string `json:"mrp,omitempty"`
	ImageURL string `json:"image_url,omitempty"`
	BuyURL   string `json:"buy_url,omitempty"`
	Category string `json:"category,omitempty"`
	Position int    `json:"position"`
	Active   bool   `json:"active"`
	// Kind is "product" (buyable: cart/checkout/pay) or "service" (bookable:
	// book now). Defaults to "product". Drives the storefront call-to-action.
	Kind string `json:"kind,omitempty"`
	// Images is the photo gallery (URLs) shown in the storefront product modal.
	// ImageURL stays the primary thumbnail (used by WhatsApp catalogue cards).
	Images []string `json:"images,omitempty"`
	// Details is the longer product-page copy (highlights / specs / what's
	// included), shown on the storefront product detail page.
	Details string `json:"details,omitempty"`
	// Stock is optional inventory tracking, stored as a display string for
	// consistency with Price/MRP: "" = untracked (always buyable, no badge);
	// "0" = sold out (storefront hides the buy action); a small number → the
	// storefront shows an "Only N left" urgency badge.
	Stock string `json:"stock,omitempty"`
	// Variants is an optional single option group (e.g. Size or Colour). When
	// present the storefront makes the customer pick one; each option can override
	// the price/stock. Empty group = a plain product (unchanged).
	Variants VariantGroup `json:"variants,omitempty"`
}

// VariantGroup is one option group for a product (Size, Colour, Weight, …).
type VariantGroup struct {
	Name    string    `json:"name,omitempty"`    // the group label shown to the buyer
	Options []Variant `json:"options,omitempty"` // the selectable options
}

// Variant is one selectable option. Price/Stock are optional overrides — when
// blank the parent product's Price/Stock applies.
type Variant struct {
	Label string `json:"label"`
	Price string `json:"price,omitempty"`
	Stock string `json:"stock,omitempty"`
}

// HasVariants reports whether the product offers a non-empty option group.
func (p Product) HasVariants() bool { return len(p.Variants.Options) > 0 }

// FindVariant returns the option matching label (case-insensitive) and whether
// it was found. Used server-side to price an order line from a variant.
func (p Product) FindVariant(label string) (Variant, bool) {
	for _, v := range p.Variants.Options {
		if strings.EqualFold(strings.TrimSpace(v.Label), strings.TrimSpace(label)) {
			return v, true
		}
	}
	return Variant{}, false
}

// NormalizeKind returns a valid product kind, defaulting to "product".
func NormalizeKind(k string) string {
	if k == "service" {
		return "service"
	}
	return "product"
}

// ProductLister loads a bot's products at runtime (Postgres only).
type ProductLister interface {
	ListProducts(botID string) ([]Product, error)
}

// ProductWorkspaceLister loads the shared workspace catalogue at runtime. The
// processor prefers this over the bot-scoped lister so every channel reads the
// same catalogue (Phase F.5). Postgres implements it; file mode does not.
type ProductWorkspaceLister interface {
	ListProductsByWorkspace(workspaceID string) ([]Product, error)
}

// ProductStore is the CRUD surface the management API needs. It carries both the
// legacy bot-scoped methods (kept for the F.5 transition) and the
// workspace-scoped methods that back the shared catalogue.
type ProductStore interface {
	ProductLister
	ProductWorkspaceLister
	SaveProduct(botID string, p Product) (Product, error)
	DeleteProduct(botID string, id int64) error
	ReplaceProducts(botID string, ps []Product) error

	// Workspace-scoped CRUD — the shared catalogue (Phase F.5).
	SaveProductInWorkspace(workspaceID string, p Product) (Product, error)
	DeleteProductInWorkspace(workspaceID string, id int64) error
	ReplaceProductsInWorkspace(workspaceID string, ps []Product) error
}

// productInstructions builds the prompt addition + catalogue the AI sees when a
// bot has products. Returns "" if there are none.
// maxCataloguePromptItems bounds how many products are described in the prompt
// so a large catalogue can't bloat per-reply input tokens. The full catalogue is
// still shown to customers via the {"type":"catalogue"} list (server-built).
const maxCataloguePromptItems = 60

func productInstructions(prods []Product) string {
	var b strings.Builder
	n := 0
	for _, p := range prods {
		if !p.Active {
			continue
		}
		if n >= maxCataloguePromptItems {
			break
		}
		n++
		line := fmt.Sprintf("- %s", p.Name)
		if p.Price != "" {
			line += " (" + p.Price + ")"
		}
		if p.Category != "" {
			line += " [" + p.Category + "]"
		}
		// Include the description so the AI can reason about which item fits a
		// customer's need (e.g. "which one is good for dry skin?"). Kept on one
		// line and trimmed so a long blurb can't blow up the prompt.
		if d := strings.TrimSpace(p.Description); d != "" {
			line += ": " + truncate(oneLine(d), 200)
		}
		b.WriteString(line + "\n")
	}
	if n == 0 {
		return ""
	}
	instr := "\n\nCATALOGUE (these are the ONLY products/services and prices — never invent others; " +
		"use each item's description to recommend the best fit for the customer's need; the [Category] " +
		"in brackets groups items):\n" +
		b.String() +
		`To show the full catalogue, send {"type":"catalogue"}. To show ONE item's photo + price, ` +
		`send {"type":"product","name":"<exact product name>"}. These are sent exactly from the catalogue.`
	// Offer category browsing only when it actually helps (2+ categories) — never force it.
	if categoryCount(prods) >= 2 {
		instr += "\nThis catalogue has multiple categories. When it helps (e.g. a broad question like " +
			`"what do you sell?" on a large range), you MAY send {"type":"categories"} to let the customer ` +
			`browse by category, or {"type":"catalogue","category":"<name>"} to show just one category. ` +
			"For a specific ask, just recommend or show the relevant item directly — don't force a category menu."
	}
	return instr
}

// categoryCount returns how many distinct (case-insensitive) categories the
// active products span — used to decide whether category browsing is worth offering.
func categoryCount(prods []Product) int {
	seen := map[string]bool{}
	for _, p := range prods {
		if !p.Active {
			continue
		}
		if c := strings.ToLower(strings.TrimSpace(p.Category)); c != "" {
			seen[c] = true
		}
	}
	return len(seen)
}

// expandProducts replaces TypeCatalogue / TypeProduct placeholders with real
// messages built from the bot's products (server-substituted, exact).
func expandProducts(msgs []outbound.Message, prods []Product, log *slog.Logger) []outbound.Message {
	out := make([]outbound.Message, 0, len(msgs))
	for _, m := range msgs {
		switch m.Type {
		case outbound.TypeCatalogue:
			if cat, ok := buildCatalogue(prods, m.Category); ok {
				out = append(out, cat)
			} else {
				log.Warn("catalogue requested but no products", "category", m.Category)
			}
		case outbound.TypeCategories:
			if cats, ok := buildCategories(prods); ok {
				out = append(out, cats)
			} else {
				// No real categories — fall back to the full catalogue.
				if cat, ok := buildCatalogue(prods, ""); ok {
					out = append(out, cat)
				}
			}
		case outbound.TypeProduct:
			p := findProduct(prods, m.ProductName)
			if p == nil {
				log.Warn("ai referenced unknown product", "name", m.ProductName)
				continue
			}
			out = append(out, buildProductCard(*p))
		default:
			out = append(out, m)
		}
	}
	return out
}

func findProduct(prods []Product, name string) *Product {
	name = strings.TrimSpace(strings.ToLower(name))
	for i := range prods {
		if strings.ToLower(prods[i].Name) == name {
			return &prods[i]
		}
	}
	return nil
}

// buildCatalogue makes an interactive list from up to 10 active products,
// grouped by category. When onlyCategory is set, only that category's products
// are shown (a flat list). Returns false if there are no matching products.
func buildCatalogue(prods []Product, onlyCategory string) (outbound.Message, bool) {
	onlyCategory = strings.TrimSpace(onlyCategory)
	bySection := map[string][]outbound.Row{}
	var order []string
	count := 0
	for _, p := range prods {
		if !p.Active || count >= outbound.MaxListRows {
			continue
		}
		if onlyCategory != "" && !strings.EqualFold(strings.TrimSpace(p.Category), onlyCategory) {
			continue
		}
		cat := p.Category
		if cat == "" {
			cat = "Our range"
		}
		if _, ok := bySection[cat]; !ok {
			order = append(order, cat)
		}
		bySection[cat] = append(bySection[cat], outbound.Row{
			ID:          fmt.Sprintf("prod_%d", p.ID),
			Title:       truncate(p.Name, outbound.MaxRowTitle),
			Description: truncate(p.Price, outbound.MaxRowDesc),
		})
		count++
	}
	if count == 0 {
		return outbound.Message{}, false
	}
	secs := make([]outbound.Section, 0, len(order))
	for _, cat := range order {
		secs = append(secs, outbound.Section{Title: truncate(cat, outbound.MaxSectionTitle), Rows: bySection[cat]})
	}
	body := "Here's what we offer — tap one to see it:"
	if onlyCategory != "" {
		body = fmt.Sprintf("%s — tap one to see it:", onlyCategory)
	}
	return outbound.Message{
		Type:     outbound.TypeList,
		BodyText: body,
		ListCTA:  "View catalogue",
		Sections: secs,
	}, true
}

// buildCategories makes an interactive list of the product categories (tapping a
// category title sends it back to the AI, which then shows that category's items).
// Returns false when there are fewer than 2 real categories (nothing to browse by).
func buildCategories(prods []Product) (outbound.Message, bool) {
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
			ID:    "cat_" + truncate(c, 200),
			Title: truncate(c, outbound.MaxRowTitle),
		})
	}
	return outbound.Message{
		Type:     outbound.TypeList,
		BodyText: "What are you looking for? Tap a category:",
		ListCTA:  "Browse categories",
		Sections: []outbound.Section{{Title: "Categories", Rows: rows}},
	}, true
}

// buildProductCard makes an image message for one product, or a text card when
// there's no image OR the image isn't a format WhatsApp can deliver (see
// sendableImageURL) — so a product card always gets through.
func buildProductCard(p Product) outbound.Message {
	caption := p.Name
	if p.Price != "" {
		caption += " — " + p.Price
	}
	if p.Description != "" {
		caption += "\n" + p.Description
	}
	if p.BuyURL != "" {
		caption += "\nOrder: " + p.BuyURL
	}
	if httpsImageURL(p.ImageURL) {
		return outbound.Image(p.ImageURL, truncate(caption, outbound.MaxCaption))
	}
	return outbound.Text(truncate(caption, outbound.MaxTextBody))
}

// httpsImageURL reports whether s is a usable https image link. We keep product
// cards as IMAGES for any https URL so they render in the in-app test chat
// (the browser handles webp/avif and doesn't go through Meta). WhatsApp
// delivery compatibility is handled at send time instead: the server uploads
// the bytes (UploadMediaFromURL) and falls back to a text card if the image
// can't be fetched or isn't jpeg/png. http (non-TLS) links are excluded because
// browsers block mixed content on the https console anyway.
func httpsImageURL(s string) bool {
	if s == "" {
		return false
	}
	u, err := url.Parse(s)
	return err == nil && u.Scheme == "https" && u.Host != ""
}

// truncate caps a string to max bytes WITHOUT splitting a multi-byte UTF-8 rune
// (product descriptions/prices contain ₹, accents, emoji). The result is ≤ max
// bytes, so it still satisfies WhatsApp's byte-oriented field limits.
func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	b := []byte(s)
	// back off to the start of the rune that straddles the cut
	for max > 0 && !utf8.RuneStart(b[max]) {
		max--
	}
	return string(b[:max])
}

// oneLine collapses newlines/tabs to single spaces so a multi-line product
// description stays on one catalogue line in the prompt.
func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
