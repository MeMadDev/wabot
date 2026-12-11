package bot

import (
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/memaddev/wabot/internal/products"
)

// Live price tokens. A bot's prompt or template can say {{price.whatsapp.monthly}}
// instead of a hard-coded "₹999"; the server fills it from the admin price book on
// every reply. One edit in /admin/pricing then changes the price everywhere —
// CRM, website and Meera — with no prompt edits.
//
//	{{price.<sku>.monthly}}         ₹999      (charged monthly)
//	{{price.<sku>.quarterly}}       ₹2,499    (3 months, one payment)
//	{{price.<sku>.quarterly_pm}}    ₹833      (effective per month)
//	{{price.<sku>.quarterly_save}}  ₹498      (vs paying monthly)
//	{{price.<sku>.yearly}}          ₹8,999
//	{{price.<sku>.yearly_pm}}       ₹750
//	{{price.<sku>.yearly_save}}     ₹2,989
var priceTokenRE = regexp.MustCompile(`\{\{\s*price\.([a-z_]+)\.([a-z_]+)\s*\}\}`)

const priceTokenMarker = "{{"

// PriceSource is the admin price book (PostgresStore implements it).
type PriceSource interface {
	Pricing() ([]products.Product, error)
}

const priceCacheTTL = time.Minute

type priceCache struct {
	mu   sync.Mutex
	book []products.Product
	at   time.Time
}

// SetPriceSource attaches the live price book for {{price.*}} tokens.
func (p *Processor) SetPriceSource(src PriceSource) { p.prices = src }

// InvalidatePrices drops the cached price book (called after an admin price edit).
func (p *Processor) InvalidatePrices() {
	p.priceCache.mu.Lock()
	p.priceCache.book = nil
	p.priceCache.mu.Unlock()
}

func (p *Processor) priceBook() []products.Product {
	p.priceCache.mu.Lock()
	defer p.priceCache.mu.Unlock()
	if p.priceCache.book != nil && time.Since(p.priceCache.at) < priceCacheTTL {
		return p.priceCache.book
	}
	book := products.Defaults
	if p.prices != nil {
		if b, err := p.prices.Pricing(); err == nil && len(b) > 0 {
			book = b
		} else if err != nil && p.log != nil {
			p.log.Warn("price book load failed, using defaults for price tokens", "error", err)
		}
	}
	p.priceCache.book, p.priceCache.at = book, time.Now()
	return book
}

// withPrices returns b with every {{price.*}} token filled in. A bot without
// tokens is returned unchanged (no copy, no DB read).
func (p *Processor) withPrices(b *Bot) *Bot {
	if b == nil || !botHasPriceTokens(b) {
		return b
	}
	book := p.priceBook()
	c := *b
	c.SystemPrompt = RenderPriceTokens(b.SystemPrompt, book)
	c.Templates = make([]Template, len(b.Templates))
	for i, t := range b.Templates {
		t.Response = RenderPriceTokens(t.Response, book)
		t.Caption = RenderPriceTokens(t.Caption, book)
		t.Body = RenderPriceTokens(t.Body, book)
		c.Templates[i] = t
	}
	return &c
}

func botHasPriceTokens(b *Bot) bool {
	if strings.Contains(b.SystemPrompt, priceTokenMarker) {
		return true
	}
	for _, t := range b.Templates {
		if strings.Contains(t.Response, priceTokenMarker) || strings.Contains(t.Caption, priceTokenMarker) || strings.Contains(t.Body, priceTokenMarker) {
			return true
		}
	}
	return false
}

// RenderPriceTokens fills {{price.<sku>.<field>}} from the price book. An unknown
// product/field, a plan that isn't offered, or a product whose price is not public
// (products.PricePublic: hidden, or SmartSeller Pets) renders as "" (never a raw token).
func RenderPriceTokens(text string, book []products.Product) string {
	if !strings.Contains(text, priceTokenMarker) {
		return text
	}
	return priceTokenRE.ReplaceAllStringFunc(text, func(tok string) string {
		m := priceTokenRE.FindStringSubmatch(tok)
		var prod *products.Product
		for i := range book {
			if string(book[i].SKU) == m[1] {
				prod = &book[i]
			}
		}
		if prod == nil || !products.PricePublic(*prod) {
			return ""
		}
		var paise int64
		switch m[2] {
		case "monthly", "quarterly", "yearly":
			paise = prod.TermPaise(m[2])
		case "quarterly_pm":
			paise = prod.PerMonthPaise("quarterly")
		case "yearly_pm":
			paise = prod.PerMonthPaise("yearly")
		case "quarterly_save":
			paise = prod.SavingPaise("quarterly")
		case "yearly_save":
			paise = prod.SavingPaise("yearly")
		}
		if paise <= 0 {
			return ""
		}
		return "₹" + formatINR(paise/100)
	})
}

// formatINR groups rupees the Indian way: 8999 → "8,999", 125000 → "1,25,000".
func formatINR(r int64) string {
	s := strconv.FormatInt(r, 10)
	if len(s) <= 3 {
		return s
	}
	head, tail := s[:len(s)-3], s[len(s)-3:]
	var parts []string
	for len(head) > 2 {
		parts = append([]string{head[len(head)-2:]}, parts...)
		head = head[:len(head)-2]
	}
	if head != "" {
		parts = append([]string{head}, parts...)
	}
	return strings.Join(parts, ",") + "," + tail
}
