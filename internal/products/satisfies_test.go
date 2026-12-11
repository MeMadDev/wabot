package products

import (
	"slices"
	"testing"
)

func TestSatisfies(t *testing.T) {
	for sku, want := range map[SKU][]SKU{
		WhatsApp:  {WhatsApp, AllAccess, PetShop},
		Website:   {Website, AllAccess},
		AllAccess: {AllAccess},
		PetShop:   {PetShop}, // All-Access never grants the pet shop service
	} {
		if got := Satisfies(sku); !slices.Equal(got, want) {
			t.Errorf("Satisfies(%s) = %v, want %v", sku, got, want)
		}
	}
	for _, p := range Pillars {
		if p != WhatsApp && slices.Contains(Satisfies(p), PetShop) {
			t.Errorf("pet_shop must only cover WhatsApp, not %s", p)
		}
	}
}

func TestCovers(t *testing.T) {
	for sku, want := range map[SKU][]SKU{
		AllAccess: {Website, WhatsApp, Reviews, Instagram, Marketing},
		PetShop:   {WhatsApp},
		WhatsApp:  nil,
		Website:   nil,
	} {
		if got := Covers(sku); !slices.Equal(got, want) {
			t.Errorf("Covers(%s) = %v, want %v", sku, got, want)
		}
	}
}
