package petshop

import (
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/memaddev/wabot/internal/importer"
	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/outbound"
	"github.com/memaddev/wabot/internal/scheduler"
)

// Counter-bill limits (a shop counter, not a warehouse).
const (
	MaxLines          = 50
	MaxQty            = 999
	MaxUnitPricePaise = 10_00_000 * 100 // ₹10,00,000 per unit
	MaxNameRunes      = 80
	MaxKeyRunes       = 100
	// MaxNewItems caps the quick items one bill may add to Products.
	MaxNewItems = 10
	// Receipt item summary: lines joined with " · ", "+N more" after five, capped
	// (a template variable can't hold a newline; PETSHOP_PLAN §3).
	receiptMaxItems = 5
	receiptMaxRunes = 600
)

// BillRequest is POST /api/pet/bills. Money is paise; the server computes every
// total — a client total is never read.
type BillRequest struct {
	Phone          string     `json:"phone"`
	Name           string     `json:"name"`
	Items          []BillItem `json:"items"`
	Payment        Payment    `json:"payment"`
	IdempotencyKey string     `json:"idempotency_key"`
	// RemindersConsent: staff heard a verbal "yes" to reminders at the counter
	// (consent source counter_verbal). Optional; false records nothing.
	RemindersConsent bool `json:"reminders_consent"`
	// Language picks the receipt template variant: "en" (default) | "hinglish".
	Language string `json:"language"`
}

// BillItem is one line: a catalogue product (ProductID, optional UnitPricePaise
// override for this bill only — 0 makes it a free line) or a quick item (Name +
// UnitPricePaise; reused by name from Products, else added to Products when the
// bill is stored).
type BillItem struct {
	ProductID      int64  `json:"product_id,omitempty"`
	Name           string `json:"name,omitempty"`
	UnitPricePaise *int64 `json:"unit_price_paise,omitempty"`
	Qty            int    `json:"qty"`
	PetID          string `json:"pet_id,omitempty"`

	byName bool // a quick item matched to an existing product by its name
}

// IsQuick reports whether the line is a quick item (no catalogue product yet).
func (it BillItem) IsQuick() bool { return it.ProductID == 0 }

// MatchProduct points a quick item at the existing product with its name.
func (it *BillItem) MatchProduct(id int64) { it.ProductID, it.byName = id, true }

// Normalize validates the request shape and returns the normalized phone. It
// does not price anything (that needs the catalogue — see PriceLines).
func (r *BillRequest) Normalize() (phone string, err error) {
	if phone = marketing.NormalizePhone(r.Phone); phone == "" {
		return "", invalid("enter a valid mobile number")
	}
	r.Name = strings.TrimSpace(r.Name)
	if utf8.RuneCountInString(r.Name) > MaxNameRunes {
		return "", invalid("name is too long (max %d characters)", MaxNameRunes)
	}
	r.IdempotencyKey = strings.TrimSpace(r.IdempotencyKey)
	if r.IdempotencyKey == "" || utf8.RuneCountInString(r.IdempotencyKey) > MaxKeyRunes {
		return "", invalid("idempotency_key is required (max %d characters)", MaxKeyRunes)
	}
	if !r.Payment.Valid() {
		return "", invalid("payment must be cash, upi or due")
	}
	if r.Language == "" {
		r.Language = VariantEnglish
	}
	if r.Language != VariantEnglish && r.Language != VariantHinglish {
		return "", invalid("language must be en or hinglish")
	}
	if len(r.Items) == 0 || len(r.Items) > MaxLines {
		return "", invalid("a bill needs 1 to %d items", MaxLines)
	}
	for i := range r.Items {
		it := &r.Items[i]
		it.Name, it.PetID = strings.TrimSpace(it.Name), strings.TrimSpace(it.PetID)
		if it.Qty < 1 || it.Qty > MaxQty {
			return "", invalid("item %d: quantity must be 1 to %d", i+1, MaxQty)
		}
		if it.UnitPricePaise != nil && (*it.UnitPricePaise < 0 || *it.UnitPricePaise > MaxUnitPricePaise) {
			return "", invalid("item %d: price is out of range", i+1)
		}
		if it.ProductID < 0 {
			return "", invalid("item %d: bad product_id", i+1)
		}
		if it.IsQuick() {
			if it.Name == "" || utf8.RuneCountInString(it.Name) > MaxNameRunes {
				return "", invalid("item %d: a quick item needs a name (max %d characters)", i+1, MaxNameRunes)
			}
			if it.UnitPricePaise == nil || *it.UnitPricePaise <= 0 {
				return "", invalid("item %d: a quick item needs a price", i+1)
			}
		}
	}
	return phone, nil
}

// CatalogueItem is the slice of a workspace product pricing needs (price already
// converted to paise by the caller).
type CatalogueItem struct {
	ID         int64
	Name       string
	Kind       string
	PricePaise int64
	Priced     bool // false = no usable catalogue price (the line needs a per-bill price); "Free" is priced at 0
	Active     bool
}

// Line is a priced bill line.
type Line struct {
	ProductID      int64
	Name           string
	Kind           string
	Qty            int
	UnitPricePaise int64
	TotalPaise     int64
	PetID          string
}

// PriceLines prices every line server-side and returns the lines + the bill
// total in paise. A catalogue line takes the product's price unless the bill
// overrides it (the catalogue is never changed; an explicit 0 is a free line). A
// quick item with ProductID 0 is a new product, priced from the bill. A product
// picked by id must be active; a quick item matched by name may be inactive (the
// staff typed the price themselves).
func PriceLines(items []BillItem, catalogue map[int64]CatalogueItem) ([]Line, int64, error) {
	lines := make([]Line, 0, len(items))
	var total int64
	for i, it := range items {
		l, err := priceLine(i, it, catalogue)
		if err != nil {
			return nil, 0, err
		}
		total += l.TotalPaise
		lines = append(lines, l)
	}
	return lines, total, nil
}

func priceLine(i int, it BillItem, catalogue map[int64]CatalogueItem) (Line, error) {
	if it.IsQuick() {
		unit := *it.UnitPricePaise
		return Line{Name: it.Name, Kind: "product", Qty: it.Qty, UnitPricePaise: unit,
			TotalPaise: unit * int64(it.Qty), PetID: it.PetID}, nil
	}
	p, ok := catalogue[it.ProductID]
	if !ok {
		return Line{}, invalid("item %d: product not found", i+1)
	}
	if !p.Active && !it.byName {
		return Line{}, invalid("%s is switched off in Products — switch it on or add it as a new item", p.Name)
	}
	unit := p.PricePaise
	if it.UnitPricePaise != nil {
		unit = *it.UnitPricePaise
	} else if !p.Priced {
		return Line{}, invalid("%s has no price in Products — enter a price for this bill (0 for a free item)", p.Name)
	}
	if unit < 0 || unit > MaxUnitPricePaise {
		return Line{}, invalid("%s: price is out of range", p.Name)
	}
	return Line{ProductID: p.ID, Name: p.Name, Kind: p.Kind, Qty: it.Qty,
		UnitPricePaise: unit, TotalPaise: unit * int64(it.Qty), PetID: it.PetID}, nil
}

// FormatRupees renders paise for a customer message ("₹1,250", "₹249.50", "₹0").
func FormatRupees(paise int64) string {
	if s := importer.FormatINR(paise); s != "" {
		return s
	}
	return "₹0"
}

// ReceiptParams are the receipt template's body parameters, in order:
// {{1}} shop — already cleaned by ReceiptShopName (the caller skips the receipt
// when that is blank) · {{2}} bill number · {{3}} date (IST) · {{4}} items · {{5}} total.
// Money is pre-formatted here — raw paise never reaches a message.
func ReceiptParams(shop, orderID string, at time.Time, lines []Line, totalPaise int64) []string {
	return []string{
		shop,
		marketing.OrderNumber(orderID),
		at.In(scheduler.IST).Format("2 Jan 2006"),
		ItemSummary(lines),
		FormatRupees(totalPaise),
	}
}

// ItemSummary is "Name ×2 · Other" (qty shown above 1), "+N more" after five
// lines, capped at receiptMaxRunes, on one line.
func ItemSummary(lines []Line) string {
	parts := make([]string, 0, receiptMaxItems+1)
	for i, l := range lines {
		if i == receiptMaxItems {
			parts = append(parts, "+"+strconv.Itoa(len(lines)-receiptMaxItems)+" more")
			break
		}
		p := safeItemName(l.Name)
		if l.Qty > 1 {
			p += " ×" + strconv.Itoa(l.Qty)
		}
		parts = append(parts, p)
	}
	s := strings.Join(parts, " · ")
	if utf8.RuneCountInString(s) > receiptMaxRunes {
		r := []rune(s)
		s = string(r[:receiptMaxRunes-1]) + "…"
	}
	return s
}

// cleanParam makes free text safe for a template variable: Meta rejects
// newlines, tabs and runs of more than four spaces.
func cleanParam(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// Contact-like text a receipt must never carry: links, bare domains, @handles and
// phone-number-like digit runs (8+ digits, optionally spaced or dashed).
var (
	linkRe   = regexp.MustCompile(`(?i)(?:https?://|www\.)\S*|\b[a-z0-9-]+(?:\.[a-z0-9-]+)*\.(?:com|in|net|org|co|io|me|ly|app|link|info|biz|xyz|shop|store|site|online|page|to|gl)\b\S*`)
	handleRe = regexp.MustCompile(`@\w+`)
	phoneRe  = regexp.MustCompile(`\+?\d(?:[\s-]?\d){7,}`)
)

// unnamedItem stands in for an item name that was nothing but contact text.
const unnamedItem = "Item"

// safeItemName is an item name as printed on a receipt: contact-like text
// removed (stripContactText) — a quick item's name is free text typed at the
// counter, and the receipt goes out from the shop's number under a utility template.
func safeItemName(s string) string {
	if s = stripContactText(s); s == "" {
		return unnamedItem
	}
	return s
}

// stripContactText removes control/format characters, links, @handles and
// phone-like numbers, and collapses whitespace ("" when nothing is left).
func stripContactText(s string) string {
	s = outbound.StripControl(s)
	for _, re := range []*regexp.Regexp{linkRe, handleRe, phoneRe} {
		s = re.ReplaceAllString(s, " ")
	}
	return cleanParam(s)
}
