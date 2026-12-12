package httpapi

import (
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/products"
)

// A refusal names a plan as the owner knows it: SmartSeller Pets, never the
// price-book label "Pet Shop".
func TestOverlapRefusalNamesOwnerPlan(t *testing.T) {
	s := &Server{}
	granted := products.Entitlement{SKU: products.PetShop, State: products.StateActive}
	got := s.overlapMessage(granted, products.PetShop, products.WhatsApp, msgIncludedOnAutopay, msgIncludedGranted)
	want := "SmartSeller has already turned on SmartSeller Pets for you with no end date, and it includes WhatsApp AI, so there is nothing to pay. Contact SmartSeller if that's not right."
	if got != want {
		t.Fatalf("refusal:\n got %q\nwant %q", got, want)
	}
	if strings.Contains(got, "Pet Shop") {
		t.Errorf("refusal carries the price-book name: %q", got)
	}
	for sku, want := range map[products.SKU]string{
		products.PetShop:   "SmartSeller Pets",
		products.WhatsApp:  "WhatsApp AI",
		products.AllAccess: "All-Access",
		products.SKU("x"):  "x",
	} {
		if got := s.productName(sku); got != want {
			t.Errorf("productName(%s) = %q, want %q", sku, got, want)
		}
	}
}
