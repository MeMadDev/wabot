package bot

import "testing"

func TestParsePricePaise(t *testing.T) {
	type want struct {
		paise int64
		ok    bool
	}
	cases := map[string]want{
		// One unambiguous amount.
		"₹1,799":      {179900, true},
		"₹500":        {50000, true},
		"1299":        {129900, true},
		"₹99.50":      {9950, true},
		"₹99.5":       {9950, true},
		"₹ 1,299.00":  {129900, true},
		"₹1,00,000":   {10000000, true}, // Indian grouping
		"₹12,34,567":  {123456700, true},
		"₹1,234,567":  {123456700, true}, // Western grouping
		"Rs 500":      {50000, true},
		"Rs. 500":     {50000, true},
		"rs.500":      {50000, true},
		"INR 2,499":   {249900, true},
		"₹500/-":      {50000, true},
		"Rs 500 only": {50000, true},
		"  ₹750  ":    {75000, true},
		"₹0":          {0, true},
		"Free":        {0, true},
		"free":        {0, true},
		" FREE ":      {0, true},
		// Multipliers (QA D1).
		"₹25k":      {2500000, true},
		"₹25K":      {2500000, true},
		"1.2k":      {120000, true},
		"₹1.5 lakh": {15000000, true},
		"₹2 lakhs":  {20000000, true},
		"₹3 lac":    {30000000, true},
		"₹1.25 cr":  {1250000000, true},
		"₹2 crore":  {2000000000, true},
		"₹25k/-":    {2500000, true},
		// No usable price: never guess.
		"":                   {0, false},
		"call us":            {0, false},
		"From ₹500":          {0, false},
		"2 for ₹300":         {0, false},
		"MRP ₹999, now ₹799": {0, false},
		"₹1.299":             {0, false},
		"₹100-200":           {0, false},
		"₹100 - ₹200":        {0, false},
		"₹500 per kg":        {0, false},
		"₹1,2,3":             {0, false},
		"₹12,34":             {0, false},
		"₹-500":              {0, false},
		"₹99999999999999 cr": {0, false}, // overflow guard
		"₹ k":                {0, false},
		"free shipping":      {0, false},
		"5 L":                {0, false}, // litres, not lakh
		"₹5L":                {0, false},
		"₹1.5L":              {0, false},
	}
	for in, w := range cases {
		if got, ok := ParsePricePaise(in); got != w.paise || ok != w.ok {
			t.Errorf("ParsePricePaise(%q) = %d, %v; want %d, %v", in, got, ok, w.paise, w.ok)
		}
	}
}
