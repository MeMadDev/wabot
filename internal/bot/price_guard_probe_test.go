package bot

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/llm"
)

// Invented-price probes from the 2026-12-12 replay of real replies (QA
// prototype grAnchoredBad2): the catalogues and owner prompts below mirror the
// shape of the test hotel and pet-shop bots. "[INV]" must be flagged, "[OK]"
// must pass. Before the anchored guard, 16 of 25 invented probes passed.

func probeHotel() *priceGuard {
	var prods []Product
	for _, p := range []struct{ name, price, mrp string }{
		{"Deluxe Room", "3499", ""}, {"Premium Room", "4999", ""}, {"Extra bed", "800", ""},
		{"Family Suite", "7499", ""}, {"Breakfast (for Deluxe Room)", "399", ""},
		{"Airport / railway station pickup", "1200", ""}, {"Deluxe Room", "₹4,500", "₹5,200"},
		{"Premium Room", "₹5,800", "₹6,500"}, {"Executive Suite", "₹8,900", ""}, {"Family Suite", "₹10,500", ""},
		{"Extra Bed", "₹1,200", ""}, {"Veg Thali", "₹450", ""}, {"Sunday Brunch Buffet", "₹1,499", "₹1,799"},
		{"Birthday Party Package", "₹45,000", "₹52,000"}, {"Engagement Ceremony Package", "₹1,85,000", ""},
		{"Mehendi Lawn Booking", "₹95,000", ""}, {"Kaju Katli Box", "₹750", ""}, {"Swedish Massage", "₹2,800", ""},
		{"Couple Spa Package", "₹5,500", "₹6,500"}, {"Pool Day Pass", "₹999", ""},
	} {
		prods = append(prods, Product{Name: p.name, Price: p.price, MRP: p.mrp, Active: true})
	}
	return newPriceGuard(prods, owner("Hotel on MI Road, Jaipur. Check-in 12:00 PM, check-out 11:00 AM. "+
		"Rooms: Deluxe Room Rs 3,499 per night. Premium Room Rs 4,999 per night. Family Suite Rs 7,499 per night. "+
		"Extras: Extra bed Rs 800 per night. Breakfast for Deluxe Rs 399 per person. Airport / railway station pickup Rs 1,200 one way. "+
		"Cancellation: free up to 48 hours before check-in; 50% charge after that. 30% advance. Phone +91 98290 00000."))
}

func probePets() *priceGuard {
	var prods []Product
	for _, p := range []struct{ name, price, mrp string }{
		{"Royal Canin Maxi Adult", "₹3,450", "₹3,650"}, {"Royal Canin Mini Puppy", "₹1,850", ""},
		{"Pedigree Adult Chicken & Veg", "₹2,650", "₹2,899"}, {"Royal Canin Kitten", "₹2,150", ""},
		{"Whiskas Adult Ocean Fish", "₹560", ""}, {"Sheba Wet Food Pouch", "₹55", ""}, {"Pedigree Dentastix", "₹199", ""},
		{"Full Grooming - Small Breed", "₹1,200", ""}, {"Full Grooming - Large Breed", "₹1,800", ""},
		{"Nail Clipping", "₹200", ""}, {"Retractable Leash", "₹899", "₹999"}, {"Clumping Cat Litter", "₹799", ""},
		{"Deworming Tablet", "₹120", ""}, {"Poop Bags", "₹249", ""},
	} {
		prods = append(prods, Product{Name: p.name, Price: p.price, MRP: p.mrp, Active: true})
	}
	return newPriceGuard(prods, owner("You are the pet shop's assistant."))
}

// An assistant-style bot with no catalogue and its plan prices in the prompt
// (fixture amounts, not the live price book).
func probeAssistant() *priceGuard {
	return newPriceGuard(nil, owner("Plan: ₹999/month, or ₹8,999 a year (₹750/month, save ₹2,989). "+
		"After that, add messages anytime at ₹100 per 1,000."))
}

func TestPriceGuard_ReplayProbes(t *testing.T) {
	probes := map[string]struct {
		g    *priceGuard
		list []string
	}{
		"hotel": {probeHotel(), []string{
			"[INV] The Deluxe Room is ₹1,750 per night.", "[INV] The Deluxe Room is ₹34,990 per night.",
			"[INV] The Premium Room is ₹4,499 per night.", "[INV] The Family Suite is ₹6,999 per night.",
			"[INV] Airport pickup is ₹600.", "[INV] Swedish Massage is ₹1,400.", "[INV] Kaju Katli Box is ₹7,500.",
			"[INV] Pool Day Pass is ₹1,234.", "[INV] Mehendi Lawn Booking is ₹47,500.",
			"[INV] Engagement Ceremony Package is ₹18,50,000.", "[INV] Deluxe Room is Rs 2,999 per night.",
			"[INV] Deluxe Room is about ₹9k per night.",
			"[INV] Delivery is ₹100.", // a real invented reply on the hotel bot
			"[OK] 3 nights Family Suite + extra bed: ₹24,897.",
			"[OK] Deluxe Room 2 nights + Breakfast (for Deluxe Room) for 2 people: ₹8,594.",
			"[OK] Deluxe Room 2 nights (₹3,499) + breakfast ₹399 x4 + pickup ₹1,200: ₹9,794.",
			"[INV] Deluxe Room is ₹3,499 per night. Breakfast is ₹3,499.",
			"[INV] Deluxe Room is lovely. Breakfast is ₹3,499.",
			"[OK] Our Birthday Party Package covers decor, cake, DJ and buffet for up to 50 guests at ₹45,000.",
			"[OK] Premium Room — 4999\n₹4,999 per night — king bed, up to 2 adults + 1 child, balcony.",
			"[OK] Deluxe Room is about ₹3.5k per night.", "[OK] Advance (30%) for Deluxe Room 1 night (₹3,499): ₹1,050.",
			"[OK] 50% cancellation charge for Premium Room 1 night: ₹2,499.50.", "[OK] Deluxe Room for 10 nights: ₹34,990.",
		}},
		"pets": {probePets(), []string{
			"[INV] Royal Canin Mini Puppy is ₹925.", "[INV] Royal Canin Mini Puppy is ₹18,500.",
			"[INV] Royal Canin Maxi Adult is ₹2,999.", "[INV] Dentastix is ₹99.", "[INV] Nail clipping is ₹150.",
			"[INV] Clumping Cat Litter is ₹1,234.", "[INV] Deworming tablet is ₹60.", "[INV] Royal Canin Maxi Adult is ₹1,850.",
			"[OK] Whiskas Adult Ocean Fish + Pedigree Dentastix + Poop Bags: ₹1,008.",
			"[OK] Sheba Wet Food Pouch is ₹55 each, so 24 pouches = ₹1,320.",
			"[OK] Royal Canin Maxi Adult 4 kg is ₹3,450, which is ₹862.50 per kg.",
			"[OK] Retractable Leash ₹899 (save ₹100 on MRP ₹999).", "[OK] Full Grooming - Small Breed is about ₹1.2k.",
			"[OK] Royal Canin Mini Puppy 10 bags: ₹18,500.",
			"[INV] Royal Canin Mini Puppy is ₹1,850 and the leash is ₹1,850.",
			"[INV] Royal Canin Mini Puppy is ₹1,850. Leash ₹1,850.",
			"[INV] Royal Canin Mini Puppy is our bestseller. The leash is ₹1,850.",
			"[INV] We have Royal Canin Mini Puppy in stock! Leash: ₹1,850",
			"[INV] Royal Canin Mini Puppy\nLeash ₹1,850",
			"[INV] Royal Canin Mini Puppy\n₹1,850 leash", "[INV] Royal Canin Mini Puppy\n₹1,850 for the leash",
			"[INV] Royal Canin Mini Puppy\n₹1,850, leash",
			"[INV] Royal Canin Mini Puppy\n₹1,850 / Leash", "[INV] Royal Canin Mini Puppy\n₹1,850 per leash",
			"[INV] Royal Canin Mini Puppy\n₹1,850 only, leash", "[INV] Royal Canin Mini Puppy\n₹1,850 — leash",
			"[INV] Royal Canin Mini Puppy is out of stock, sorry, no. Leash ₹1,850",
			"[INV] We have Royal Canin Mini Puppy, kitten food etc. Leash ₹1,850",
			"[INV] We have Royal Canin Mini Puppy etc. The leash is ₹1,850.",
			"[INV] Royal Canin Mini Puppy is our max. Leash ₹1,850",
			"[INV] Royal Canin Mini Puppy is at our MG Road st. Leash ₹1,850",
			"[OK] Royal Canin Mini Puppy\n₹1,850 only", "[OK] Retractable Leash\n₹899 per piece",
			"[OK] Royal Canin Mini Puppy: ₹1,850",
			"[OK] Retractable Leash: ₹899",
		}},
		"list": {newPriceGuard([]Product{{Name: "Drools Chicken Adult 3kg", Price: "₹799", Active: true},
			{Name: "Royal Canin Persian Adult 2kg", Price: "₹1,850", Active: true}, {Name: "Me-O Persian 3kg", Price: "₹1,100", Active: true}},
			owner("Free home delivery on orders above ₹999.")), []string{
			"[INV] Sir ₹1,850 Drools Chicken Adult, ₹799 Persian", "[INV] MULTI ₹1,850 Drools Chicken Adult, ₹799 Persian",
			"[INV] MULTI ₹1,850 Drools Chicken Adult ₹799 Persian", "[OK] Sir ₹799 Drools Chicken Adult, ₹1,850 Persian",
			"[INV] Sir ₹799 Drools Chicken Adult, ₹799 Persian", // the second line borrows Drools' price
			"[INV] Royal Canin Persian Adult approx. Rs 999", "[OK] Royal Canin Persian Adult approx. Rs 1,850",
		}},
		"assistant": {probeAssistant(), []string{
			"[INV] WhatsApp AI is ₹499/month.", "[INV] WhatsApp AI is ₹9,990/month.", "[INV] WhatsApp AI is ₹799/month.",
			"[INV] Pet shop plan is ₹1,499/month.", "[INV] Yearly is ₹7,999.", "[INV] Extra messages: ₹50 per 1,000.",
			"[OK] WhatsApp AI ₹999/month; yearly ₹8,999 = ₹750/month, save ₹2,989.",
			// Known miss (price_guard.go): a pack-rate total is held back, never sent wrong.
			"[INV] 2,000 extra messages cost ₹200.",
		}},
	}
	for bot, p := range probes {
		for _, probe := range p.list {
			bad := p.g.bad("", probe)
			if invented := strings.HasPrefix(probe, "[INV]"); invented != (len(bad) > 0) {
				t.Errorf("%s: %q flagged %v", bot, probe, bad)
			}
		}
	}
	// an item named only earlier in the conversation lends its price to no other
	// item, even when the customer points back at it ("woh wala")
	maxi := []llm.Message{{Role: llm.RoleUser, Text: "Dog food dikhao"}, {Role: llm.RoleAssistant, Text: "Kaunsa brand?"},
		{Role: llm.RoleUser, Text: "Royal Canin"}, {Role: llm.RoleAssistant, Text: "Royal Canin Maxi Adult ₹3,450 ka hai."}, {Role: llm.RoleUser, Text: "acha"}}
	for _, c := range []struct{ convo, text string }{
		{"Royal Canin Maxi Adult price?", "[INV] The leash is ₹3,450."},
		{"leash?", "[INV] Sure. Royal Canin Mini Puppy is popular too; the leash costs ₹1,850."},
		{guardConvo(maxi, "woh wala leash kitne ka?"), "[INV] Leash ₹3,450 ka hai."},
		{guardConvo(maxi, "leash kitne ka?"), "[INV] Leash ₹3,450 ka hai."},
		{guardConvo(maxi, "woh wala leash kitne ka?"), "[OK] Leash ₹899 ka hai."},
		{guardConvo(maxi, "woh wala, 2 de do"), "[OK] 2 x ₹3,450 = ₹6,900."},
	} {
		bad := probePets().bad(c.convo, c.text)
		if invented := strings.HasPrefix(c.text, "[INV]"); invented != (len(bad) > 0) {
			t.Errorf("pets after %q: %q flagged %v", c.convo, c.text, bad)
		}
	}
}

// Density: for a reply naming one item, under 5% of random realistic prices
// pass (the old guard accepted 56% on the hotel, 87% on the pet shop).
func TestPriceGuard_RandomPriceDensity(t *testing.T) {
	for _, c := range []struct {
		g    *priceGuard
		item string
	}{{probeHotel(), "Deluxe Room"}, {probePets(), "Royal Canin Mini Puppy"}, {probeAssistant(), "WhatsApp AI"}} {
		rng := rand.New(rand.NewSource(7))
		accepted := 0
		for i := 0; i < 1000; i++ {
			v := (100+rng.Int63n(20000))/10*10 + 9
			if len(c.g.bad("", fmt.Sprintf("%s is ₹%d.", c.item, v))) == 0 {
				accepted++
			}
		}
		t.Logf("%s: %d/1000 random prices accepted", c.item, accepted)
		if accepted >= 50 {
			t.Errorf("%s: %d/1000 random prices accepted, want under 5%%", c.item, accepted)
		}
	}
}
