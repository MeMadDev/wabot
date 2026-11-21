package httpapi

import (
	"testing"

	"github.com/memaddev/wabot/internal/products"
)

func TestValidatePrice(t *testing.T) {
	ok := products.Product{MonthlyPaise: 99900, QuarterlyPaise: 249900, AnnualPaise: 899900}
	if err := validatePrice(ok); err != nil {
		t.Fatalf("Phase 1 prices rejected: %v", err)
	}
	for name, p := range map[string]products.Product{
		"negative":              {MonthlyPaise: -100},
		"paise not whole rupee": {MonthlyPaise: 99950},
		"3 months > 3×monthly":  {MonthlyPaise: 99900, QuarterlyPaise: 300000},
		"yearly > 12×monthly":   {MonthlyPaise: 99900, AnnualPaise: 1200000},
	} {
		if validatePrice(p) == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}
