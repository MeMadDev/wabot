package bot

import (
	"testing"

	"github.com/memaddev/wabot/internal/products"
)

var testBook = []products.Product{{SKU: "whatsapp", MonthlyPaise: 99900, QuarterlyPaise: 249900, AnnualPaise: 899900, Status: "live"}}

func TestRenderPriceTokens(t *testing.T) {
	cases := map[string]string{
		"{{price.whatsapp.monthly}}/month": "₹999/month",
		"{{price.whatsapp.quarterly}} ({{price.whatsapp.quarterly_pm}}/mo, save {{price.whatsapp.quarterly_save}})": "₹2,499 (₹833/mo, save ₹498)",
		"{{price.whatsapp.yearly}} ({{price.whatsapp.yearly_pm}}/mo, save {{price.whatsapp.yearly_save}})":          "₹8,999 (₹750/mo, save ₹2,989)",
		"{{ price.whatsapp.monthly }}":  "₹999",
		"{{price.website.monthly}}":     "", // unknown product never leaks a raw token
		"{{price.whatsapp.nonsense}}":   "",
		"no tokens, {{name}} untouched": "no tokens, {{name}} untouched",
	}
	for in, want := range cases {
		if got := RenderPriceTokens(in, testBook); got != want {
			t.Errorf("RenderPriceTokens(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFormatINR(t *testing.T) {
	for in, want := range map[int64]string{999: "999", 8999: "8,999", 125000: "1,25,000", 10000000: "1,00,00,000"} {
		if got := formatINR(in); got != want {
			t.Errorf("formatINR(%d) = %q, want %q", in, got, want)
		}
	}
}

type fakePrices struct {
	book  []products.Product
	calls int
}

func (f *fakePrices) Pricing() ([]products.Product, error) { f.calls++; return f.book, nil }

// A price change in admin reaches the bot's next reply once the cache is dropped.
func TestWithPricesFollowsAdminEdit(t *testing.T) {
	src := &fakePrices{book: testBook}
	p := quietProcessor(newFakeConvos())
	p.SetPriceSource(src)
	b := &Bot{SystemPrompt: "WhatsApp costs {{price.whatsapp.monthly}}", Templates: []Template{{Name: "p", Response: "{{price.whatsapp.yearly}}/yr"}}}
	got := p.withPrices(b)
	if got.SystemPrompt != "WhatsApp costs ₹999" || got.Templates[0].Response != "₹8,999/yr" {
		t.Fatalf("rendered %q / %q", got.SystemPrompt, got.Templates[0].Response)
	}
	if b.SystemPrompt != "WhatsApp costs {{price.whatsapp.monthly}}" {
		t.Fatal("the stored bot must keep its tokens (render on a copy)")
	}
	src.book = []products.Product{{SKU: "whatsapp", MonthlyPaise: 119900}}
	p.InvalidatePrices()
	if got := p.withPrices(b); got.SystemPrompt != "WhatsApp costs ₹1,199" {
		t.Fatalf("after admin edit: %q", got.SystemPrompt)
	}
	plain := &Bot{SystemPrompt: "no prices here"}
	before := src.calls
	if p.withPrices(plain) != plain || src.calls != before {
		t.Fatal("a bot without tokens must be untouched and cost no price lookup")
	}
}

func TestProductTermMath(t *testing.T) {
	w := testBook[0]
	if w.PerMonthPaise("quarterly") != 83300 || w.PerMonthPaise("yearly") != 75000 || w.PerMonthPaise("monthly") != 99900 {
		t.Fatalf("per-month: %d %d %d", w.PerMonthPaise("quarterly"), w.PerMonthPaise("yearly"), w.PerMonthPaise("monthly"))
	}
	if w.SavingPaise("yearly") != 298900 || w.SavingPaise("monthly") != 0 {
		t.Fatalf("saving: %d", w.SavingPaise("yearly"))
	}
}

// A product whose price is not public (hidden, or SmartSeller Pets) never
// reaches a bot reply or Meera through a price token.
func TestRenderPriceTokensWithholdsUnpublishedPrices(t *testing.T) {
	book := []products.Product{
		{SKU: products.WhatsApp, MonthlyPaise: 99900, Status: products.StatusLive},
		{SKU: products.PetShop, MonthlyPaise: 99900, QuarterlyPaise: 249900, AnnualPaise: 899900, Status: products.StatusLive},
		{SKU: products.Reviews, MonthlyPaise: 9900, Status: products.StatusHidden},
	}
	for in, want := range map[string]string{
		"{{price.pet_shop.monthly}}|{{price.pet_shop.yearly_pm}}": "|",
		"{{price.reviews.monthly}}":                               "",
		"{{price.whatsapp.monthly}}":                              "₹999",
	} {
		if got := RenderPriceTokens(in, book); got != want {
			t.Errorf("RenderPriceTokens(%q) = %q, want %q", in, got, want)
		}
	}
}
