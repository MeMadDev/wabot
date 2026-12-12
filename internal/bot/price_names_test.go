package bot

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/outbound"
)

// Each cap holds on its own: the first maxNamedItems items by position, and
// the first maxBaseQuantities numbers before their products.
func TestPriceGuard_Caps(t *testing.T) {
	var prods []Product
	var names []string
	for i := 0; i < 40; i++ {
		name := fmt.Sprintf("Treat Jar Flavour%c%c", 'A'+i/26, 'A'+i%26)
		prods = append(prods, Product{Name: name, Price: "₹100", Active: true})
		names = append([]string{name}, names...) // text order is the reverse of catalogue order
	}
	got := newPriceGuard(prods, nil).named(strings.Join(names, ", "))
	if len(got) != maxNamedItems || got[0].Name != names[0] || got[maxNamedItems-1].Name != names[maxNamedItems-1] {
		t.Errorf("named %d items, first %q; want the first %d in the text", len(got), got[0].Name, maxNamedItems)
	}
	// Whole names win the slots: 14 Royal Canin lines named by words must not
	// crowd out "Poop Bags" (code re-review).
	rcs := []Product{{Name: "Royal Canin Maxi Adult", Price: "₹3,450", Active: true}, {Name: "Royal Canin Mini Puppy", Price: "₹1,850", Active: true}}
	for _, breed := range []string{"Labrador", "Beagle", "GSD", "Pug", "Shih Tzu", "Boxer", "Dachshund", "Golden", "Rottweiler", "Husky", "Persian", "Maine Coon"} {
		rcs = append(rcs, Product{Name: "Royal Canin " + breed + " Puppy", Price: "₹2,000", Active: true})
	}
	rcs = append(rcs, Product{Name: "Poop Bags", Price: "₹249", Active: true})
	g := newPriceGuard(rcs, nil)
	text := "Royal Canin Maxi Adult and mini puppy, plus Poop Bags"
	if got := g.named(text); !slices.ContainsFunc(got, func(p Product) bool { return p.Name == "Poop Bags" }) {
		t.Errorf("named %d items without Poop Bags", len(got))
	}
	if bad := g.bad(text, "Poop Bags ₹249, total ₹249"); len(bad) != 0 {
		t.Errorf("flagged %v", bad)
	}
	// a brand shared by more than maxBrandItems lines names none of them
	if bad := g.bad("Royal Canin price?", "Royal Canin ₹2,000"); strings.Join(bad, ",") != "₹2,000" {
		t.Errorf("a brand of 14 lines named them: flagged %v", bad)
	}
	// whole names take the slots before partial ones, wherever they are written
	var breeds []Product
	var said []string
	for _, b := range []string{"Labrador", "Beagle", "Pug", "Boxer", "Husky", "Collie", "Spitz", "Terrier", "Pomeranian", "Mastiff", "Dalmatian", "Greyhound"} {
		breeds = append(breeds, Product{Name: b + " Puppy Food", Price: "₹500", Active: true})
		said = append(said, strings.ToLower(b)+" puppy")
	}
	breeds = append(breeds, Product{Name: "Poop Bags", Price: "₹249", Active: true})
	if got := newPriceGuard(breeds, nil).named(strings.Join(said, ", ") + ", and Poop Bags"); !slices.ContainsFunc(got, func(p Product) bool { return p.Name == "Poop Bags" }) {
		t.Errorf("12 partial names crowded out a whole one: %d items", len(got))
	}
	var nums []string
	for i := 2; i < 62; i++ {
		nums = append(nums, fmt.Sprint(i))
	}
	q := quantities(strings.Join(nums, " "))
	if slices.Contains(q, 13) || slices.Contains(q, 61) || !slices.Contains(q, 11) { // 13, 61: primes past the first ten
		t.Errorf("quantities read past the first %d numbers: %v", maxBaseQuantities, q)
	}
}

// QA D2 and D4: short names. A brand names its item; a pack size in a name is
// not a quantity; a catalogue price needs its item named somewhere.
func TestPriceGuard_ShortNames(t *testing.T) {
	g := newPriceGuard(qaCatalogue(), owner(qaOwnerPrompt))
	for _, c := range []struct{ convo, text, want string }{
		{"Royal Canin pe discount hai?", "Royal Canin MRP ₹1,699 hai, aapko ₹1,499 mein milega, yaani ₹200 ki bachat.", ""},
		{"RC discount?", "Royal Canin: you save ₹200 on MRP.", ""},
		{"RC 2 lu to?", "2 Royal Canin ka ₹2,998.", ""},
		{"RC 2 lu to?", "2 Royal Canin ka ₹2,998, aur MRP pe ₹400 ki bachat.", ""},
		{"Royal Canin 2 lu to bachat kitni?", "Royal Canin Mini Adult 2kg: 2 packet ₹2,998, MRP se ₹400 ki bachat.", ""},
		{"Royal Canin offer?", "Royal Canin pe ₹200 ki bachat hai: MRP ₹1,699, aapko ₹1,499.", ""},
		{"Royal Canin, Drools aur Pedigree teeno chahiye, total kitna?", "Royal Canin ₹1,499 + Drools ₹799 + Pedigree ₹420 = Total ₹2,718", ""},
		{"2 kg biscuits kitne ke?", "Loose dog biscuits ₹400/kg hai, 2 kg = ₹800.", ""},
		{"Cat litter ka rate?", "Cat litter Premium ₹1.2k ka hai.", ""},
		{"RC ka price short mein batao", "RC ₹1.2k", "₹1.2k"},
		{"Royal Canin Mini Adult 2kg ka rate?", "Royal Canin Mini Adult 2kg ₹2,998 ka hai.", "₹2,998"},
		{"Royal Canin Mini Adult 2kg ka rate?", "Royal Canin Mini Adult 2kg ₹1,200 ka hai.", "₹1,200"},
		{"Royal Canin ka price?", "Royal Canin Mini Adult 2kg ₹799 ka hai.", "₹799"},
		{"Royal Canin 2 packet?", "2 packet ka ₹2,800 hoga.", "₹2,800"},
		{"Royal Canin, Drools aur Pedigree ek ek, total?", "Teeno ka total ₹2,618 hoga.", "₹2,618"},
		{"Royal Canin aur cat litter total?", "Royal Canin ₹1,499 + Cat litter ₹1,200 = ₹2,699", ""}, // 2 of 3 name words
		{"Royal Canin EMI pe milega?", "Haan, ₹500/month x 3 months EMI pe le lijiye.", "₹500"},      // no split over time
		{"Pedigree EMI?", "Pedigree ₹140 x 3 EMI", "₹140"},
		{"रॉयल कैनिन कितने का है?", "रॉयल कैनिन मिनी एडल्ट 2kg ₹१,४९९ का है।", ""}, // a Devanagari name sounds like its item
		{"ड्रूल्स कितने का है?", "ड्रूल्स ₹७४९ का है।", "₹749"},
	} {
		if bad := g.bad(c.convo, c.text); strings.Join(bad, ",") != c.want {
			t.Errorf("%q (convo %q) flagged %v, want %q", c.text, c.convo, bad, c.want)
		}
	}
	// a list row's price belongs to its title
	row := []outbound.Message{{Type: outbound.TypeList, BodyText: "Hamare dog foods", ListCTA: "Dekho", Sections: []outbound.Section{{Title: "Dog food",
		Rows: []outbound.Row{{ID: "rc", Title: "Royal Canin", Description: "Sirf ₹999"}, {ID: "dr", Title: "Drools", Description: "₹799"}}}}}}
	if bad, _ := g.check("Options dikhao", row); strings.Join(bad, ",") != "₹999" {
		t.Errorf("list row flagged %v, want [₹999]", bad)
	}
	// one common word never names an item, even a one-word name
	food := newPriceGuard([]Product{{Name: "Food 1kg", Price: "₹150", Active: true}, {Name: "Harness", Price: "₹700", Active: true}}, nil)
	if bad := food.bad("Food kitne ka?", "Food ₹150"); strings.Join(bad, ",") != "₹150" {
		t.Errorf("a common word named an item: flagged %v", bad)
	}
	c := g.correction([]string{"₹999"}, "Royal Canin ₹999", "Royal Canin kitne ka?")
	if !strings.Contains(c, "- Royal Canin Mini Adult 2kg: ") {
		t.Errorf("correction for a short name lists no right price:\n%s", c)
	}
}

// The words said must tell an item apart from every other item, judged on the
// words said each time (the answer is cached per item and word set).
func TestPriceGuard_PartialNamesDistinct(t *testing.T) {
	acme := []Product{
		{Name: "Acme Lamb Bites", Price: "₹150", Active: true},
		{Name: "Acme Lamb Sticks", Price: "₹160", Active: true},
		{Name: "Acme Beef Bites", Price: "₹170", Active: true},
		{Name: "Acme Beef Sticks", Price: "₹180", Active: true},
		{Name: "Acme Lamb Chunks", Price: "₹190", Active: true}, // "lamb" in more names than "bites"
		{Name: "Acme Lamb Jerky", Price: "₹200", Active: true},
	}
	g := newPriceGuard(acme, nil)
	isNamed := func(text, name string) bool {
		return slices.ContainsFunc(g.named(text), func(p Product) bool { return p.Name == name })
	}
	if isNamed("acme lamb", "Acme Lamb Bites") {
		t.Errorf(`"acme lamb" named Acme Lamb Bites; Acme Lamb Sticks has both words too`)
	}
	if !isNamed("lamb bites", "Acme Lamb Bites") { // same item, other words: only it has both
		t.Errorf(`"lamb bites" did not name Acme Lamb Bites`)
	}
	// "Acme" is the brand of 6 lines: it names none of them, even with a second word
	if bad := g.bad("acme lamb?", "Acme Lamb ₹150"); strings.Join(bad, ",") != "₹150" {
		t.Errorf("a brand of 6 lines named one: flagged %v", bad)
	}
	// the same line imported twice does not hide itself
	twice := newPriceGuard(append(slices.Clone(acme), acme[0]), nil)
	if !slices.ContainsFunc(twice.named("lamb bites"), func(p Product) bool { return p.Name == "Acme Lamb Bites" }) {
		t.Errorf(`a duplicated line stopped "lamb bites" naming Acme Lamb Bites`)
	}
	// a plural names the item ("Deluxe Rooms"), whole or by its words
	rooms := newPriceGuard([]Product{{Name: "Deluxe Room", Price: "₹4,500", Active: true}, {Name: "Suite", Price: "₹9,000", Active: true}}, nil)
	for _, text := range []string{"Deluxe Rooms are ₹4,500 per night.", "2 Deluxe Rooms for 2 nights comes to ₹18,000."} {
		if bad := rooms.bad("", text); len(bad) != 0 {
			t.Errorf("%q flagged %v", text, bad)
		}
	}
	// a price written as text ("2 for ₹300") still counts for its item
	toy := newPriceGuard([]Product{{Name: "Chew Toy", Price: "2 for ₹300", Active: true}}, nil)
	if bad := toy.bad("chew toy?", "Chew Toy: 2 for ₹300"); len(bad) != 0 {
		t.Errorf("a price written as text was flagged: %v", bad)
	}
}
