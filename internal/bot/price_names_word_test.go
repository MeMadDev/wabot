package bot

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/memaddev/wabot/internal/llm"
	"github.com/memaddev/wabot/internal/outbound"
)

// QA round 6 personas: a pet shop with two Royal Canin lines and a kirana.
func qa6Pets() []Product {
	return []Product{
		{Name: "Royal Canin Mini Adult 2kg", Price: "1499", MRP: "1699", Active: true},
		{Name: "Royal Canin Persian Adult 2kg", Price: "1850", Active: true},
		{Name: "Drools Chicken and Egg 3kg", Price: "799", Active: true},
		{Name: "Pedigree Puppy 1.2kg", Price: "420", Active: true},
		{Name: "Loose dog biscuits", Price: "400", Unit: "kg", Active: true},
		{Name: "Cat litter Premium", Price: "1200", Active: true},
	}
}

func qa6Kirana() []Product {
	return []Product{
		{Name: "Tata Salt 1kg", Price: "28", Active: true},
		{Name: "Fortune Sunflower Oil 1L", Price: "165", MRP: "185", Active: true},
		{Name: "India Gate Basmati", Price: "120", Unit: "kg", Active: true},
	}
}

const qa6PetsOwner = "Kumar Pet Mart, Sector 18 Noida. Family-run since 1995. Shop No. 245, Atta Market. " +
	"Open 10 am to 9 pm, all days. Services: Grooming bath ₹600. Free home delivery on orders above ₹999."

// One name word that only one item holds (or only items at the quoted price)
// names it, unless the word is generic; the amount must still be its price.
func TestPriceGuard_OneWordNames(t *testing.T) {
	pets, kirana := newPriceGuard(qa6Pets(), owner(qa6PetsOwner)), newPriceGuard(qa6Kirana(), nil)
	for _, c := range []struct {
		g                 *priceGuard
		convo, text, want string
	}{
		{kirana, "Salt kitne ka?", "Salt ₹28 ka hai.", ""},
		{kirana, "Basmati price?", "Basmati ₹120/kg hai.", ""},
		{kirana, "Sunflower oil?", "Sunflower oil ₹165 hai.", ""},
		{pets, "Puppy food price?", "Puppy ₹420 hai.", ""},
		{pets, "Litter price?", "Litter ₹1,200 hai.", ""},
		{pets, "Biscuits?", "Biscuits ₹400/kg.", ""},
		{pets, "Mini price?", "Mini ₹1,499 hai.", ""},
		{pets, "Persian price?", "Persian ₹1,850 hai.", ""},
		{pets, "Persian Adult price?", "Persian Adult ₹1,850 hai.", ""},
		{pets, "Persian wala kitne ka padega?", "Persian wala ₹1,850 ka padega.", ""},
		{pets, "Royal Canin ka daam?", "Royal Canin ₹1,850 ka hai.", ""}, // the brand of two lines: either price
		// a one-word name still ties the amount to its own item
		{kirana, "Salt kitne ka?", "Salt ₹120 ka hai.", "₹120"},
		{pets, "Persian wala kitne ka?", "Persian wala ₹1,499 ka hai.", "₹1,499"},
		{pets, "Mini Adult ka rate?", "Mini Adult ₹1,850 ka hai.", "₹1,850"},
		{pets, "Puppy?", "Puppy ₹799 hai.", "₹799"},
		{pets, "Royal Canin ka price?", "Royal Canin Mini Adult 2kg ₹799 ka hai.", "₹799"},
		{pets, "Royal Canin cost?", "Royal Canin Mini Adult 2kg costs ₹420.", "₹420"},
		{pets, "", "Royal Canin Mini Adult 2kg ₹1,995 ka hai.", "₹1,995"},
		{pets, "", "Drools Chicken and Egg 3kg is ₹245.", "₹245"},
		{pets, "", "Pedigree Puppy 1.2kg ₹9 hai.", "₹9"},
		{pets, "", "Cat litter Premium is ₹10.", "₹10"},
		// generic words never name an item
		{pets, "Adult food?", "Adult ₹1,499 hai.", "₹1,499"},
		{pets, "Dog food?", "Dog ₹400 hai.", "₹400"},
		{pets, "2kg wala?", "2kg ₹1,850 hai.", "₹1,850"},
	} {
		if bad := c.g.bad(c.convo, c.text); strings.Join(bad, ",") != c.want {
			t.Errorf("%q (convo %q) flagged %v, want %q", c.text, c.convo, bad, c.want)
		}
	}
}

// TRUE-price density: every item of a 30-line shop quoted at its own price
// under each single natural name word (its first word, its last word without
// a size) passes whenever that word is the item's alone and not generic.
func TestPriceGuard_OneWordTruePrices(t *testing.T) {
	cat := qa8Shop()
	g := newPriceGuard(cat, owner(qa6PetsOwner))
	holders := map[string]int{}
	for _, p := range cat {
		for _, w := range nameWords(strings.ToLower(p.Name)) {
			holders[w]++
		}
	}
	unique, passed := 0, 0
	for _, p := range cat {
		var plain []string
		for _, w := range strings.Fields(p.Name) {
			if strings.IndexFunc(w, func(r rune) bool { return !unicode.IsLetter(r) }) < 0 {
				plain = append(plain, w)
			}
		}
		for _, w := range []string{plain[0], plain[len(plain)-1]} {
			lw := strings.ToLower(w)
			if len(lw) < 3 || holders[lw] != 1 || genericNameWords[lw] {
				continue
			}
			unique++
			text := fmt.Sprintf("%s ₹%s ka hai.", w, p.Price)
			if bad := g.bad(w+" ka rate?", text); len(bad) > 0 {
				t.Errorf("%q held: %v", text, bad)
				continue
			}
			passed++
		}
	}
	t.Logf("%d of %d unique one-word names passed at their true price", passed, unique)
	if unique < 29 {
		t.Errorf("only %d unique one-word cases: the shop no longer tests this", unique)
	}
}

func qa8Shop() []Product {
	names := []string{"Royal Canin Mini Adult 2kg", "Drools Chicken and Egg 3kg", "Pedigree Puppy 1.2kg", "Whiskas Ocean Fish 1.2kg",
		"Me-O Tuna 1.1kg", "Farmina N&D 2kg", "Purepet Biscuits 1kg", "Himalaya Erina Shampoo", "Tick collar large", "Chew bone pack",
		"Cat litter Premium 5kg", "Cat scratcher", "Dog leash nylon", "Dog bed medium", "Bird seed 1kg", "Fish flakes 100g",
		"Drools Puppy 1.2kg", "Royal Canin Persian 2kg", "Sheba pouch pack", "Hills Science Diet 2kg", "Arden Grange 2kg",
		"Rabbit pellets 1kg", "Hamster cage", "Aquarium filter", "Dog raincoat M", "Paw balm", "Ear cleaner", "Deworming tablet",
		"Calcium bone", "Pet carrier small"}
	prices := []int{1499, 799, 420, 390, 560, 2150, 180, 325, 650, 240, 1200, 899, 299, 1850, 140, 210, 380, 1760, 330, 2450,
		2300, 260, 1650, 980, 720, 199, 249, 120, 160, 1350}
	var out []Product
	for i, n := range names {
		out = append(out, Product{ID: int64(i + 1), Name: n, Price: fmt.Sprint(prices[i]), Active: true})
	}
	return out
}

// A sum passes only when the reply shows its addends, or names each item
// firmly: "Royal Canin ₹3,349" is the two Royal Canin lines added up.
func TestPriceGuard_SumNeedsAddends(t *testing.T) {
	g := newPriceGuard(qa6Pets(), owner(qa6PetsOwner))
	for _, c := range []struct{ convo, text, want string }{
		{"Royal Canin ka full rate?", "Royal Canin ₹3,349 ka hai.", "₹3,349"},
		{"How much is Royal Canin?", "Royal Canin is ₹3,349.", "₹3,349"},
		{"", "Royal Canin Persian Adult 2kg ₹3,349 ka hai.", "₹3,349"},
		{"", "Mini ₹1,499 + Persian ₹1,850 = ₹3,349 total.", ""},
		{"", "Royal Canin Mini Adult 2kg aur Royal Canin Persian Adult 2kg dono ₹3,349.", ""},
		{"", "Royal Canin ₹1,499 + Cat litter ₹1,200 = ₹2,699", ""},
		// one loose word in the amount's clause does not hide the item named firmly
		{"", "Royal Canin Persian Adult 2kg, with a litter scoop free, at ₹1,850.", ""},
		{"", "Royal Canin Persian Adult 2kg, with a litter scoop free, at ₹1,499.", "₹1,499"},
		{"", "Royal Canin Persian Adult 2kg comes with a bowl, and litter for a month at ₹1,850.", ""},
		{"", "Royal Canin Persian Adult 2kg comes with a bowl, and litter for a month at ₹1,499.", "₹1,499"},
		{"", "Persian aur litter dono, litter ₹1,850.", "₹1,850"}, // a loose name lends nothing
	} {
		if bad := g.bad(c.convo, c.text); strings.Join(bad, ",") != c.want {
			t.Errorf("%q (convo %q) flagged %v, want %q", c.text, c.convo, bad, c.want)
		}
	}
}

// A button or list option is read with its message body: the item the body
// names, and an owner amount only where the option says what it is for.
func TestPriceGuard_OptionsReadWithBody(t *testing.T) {
	g := newPriceGuard(qa6Pets(), owner(qa6PetsOwner))
	buttons := func(body string, titles ...string) []outbound.Message {
		m := outbound.Message{Type: outbound.TypeButtons, BodyText: body}
		for i, ti := range titles {
			m.Buttons = append(m.Buttons, outbound.Button{ID: fmt.Sprint("b", i), Title: ti})
		}
		return []outbound.Message{m}
	}
	for _, c := range []struct {
		name, convo string
		msgs        []outbound.Message
		want        string
	}{
		{"owner amount under a named item", "Royal Canin Mini ka rate", buttons("Royal Canin Mini Adult 2kg ka rate:", "₹600"), "₹600"},
		{"owner amount under a one-word name", "Drools?", buttons("Drools?", "₹999"), "₹999"},
		{"bare owner amount, nothing named", "Pack options?", buttons("Kaunsa pack lenge?", "₹999"), "₹999"},
		{"owner service in its own words", "Grooming karwana hai", buttons("Grooming bath", "₹600 book karo"), ""},
		{"true price under its item", "Drools?", buttons("Drools Chicken and Egg 3kg", "₹799 mein lo"), ""},
		{"true price under its one-word name", "Persian?", buttons("Persian lenge?", "₹1,850"), ""},
		{"another item's price under a name", "Persian?", buttons("Persian lenge?", "₹1,499"), "₹1,499"},
		{"the body's item, not the batch's", "Mini ya Persian?", buttons("Persian lenge?", "₹1,499"), "₹1,499"},
		{"list row under the body's item", "Mini?", []outbound.Message{{Type: outbound.TypeList, BodyText: "Royal Canin Mini Adult 2kg", ListCTA: "Dekho",
			Sections: []outbound.Section{{Title: "Packs", Rows: []outbound.Row{{ID: "a", Title: "2kg", Description: "₹1,499"}, {ID: "b", Title: "Free delivery", Description: "₹999 se upar"}}}}}}, ""},
	} {
		if bad, _ := g.check(c.convo, c.msgs); strings.Join(bad, ",") != c.want {
			t.Errorf("%s: flagged %v, want %q", c.name, bad, c.want)
		}
	}
}

// A Devanagari name sounds like its item, so it is tied to that item's price.
func TestPriceGuard_DevanagariNames(t *testing.T) {
	g := newPriceGuard(qa6Pets(), owner(qa6PetsOwner))
	for _, c := range []struct{ convo, text, want string }{
		{"ड्रूल्स कितने का है भाई?", "ड्रूल्स ₹१,४९९ का है।", "₹1,499"},
		{"रॉयल कैनिन मिनी का दाम?", "रॉयल कैनिन मिनी ₹७९९ का है।", "₹799"},
		{"पेडिग्री कितने की?", "पेडिग्री ₹१,२०० की है।", "₹1,200"},
		{"ड्रूल्स?", "ड्रूल्स ₹७९९ का है।", ""},
		{"रॉयल कैनिन कितने का है?", "रॉयल कैनिन मिनी एडल्ट 2kg ₹१,४९९ का है।", ""},
		{"पर्शियन?", "पर्शियन ₹१,८५० का है।", ""},
		{"कितने का है?", "यह ₹१,४९९ का है।", "₹1,499"}, // no name, no price
	} {
		if bad := g.bad(c.convo, c.text); strings.Join(bad, ",") != c.want {
			t.Errorf("%q flagged %v, want %q", c.text, bad, c.want)
		}
	}
	// a Hindi word never names an item that sounds like it ("कितने" / "Kitten")
	kit := newPriceGuard([]Product{{Name: "Kitten Starter", Price: "300", Active: true}, {Name: "Rabbit Pellets", Price: "260", Active: true}}, nil)
	if latinSkeleton("kitten") != devanagariSkeleton("कितने") {
		t.Fatalf("fixture: kitten sounds %q, कितने sounds %q", latinSkeleton("kitten"), devanagariSkeleton("कितने"))
	}
	if bad := kit.bad("कितने का है?", "कितने का? ₹३०० का है।"); strings.Join(bad, ",") != "₹300" {
		t.Errorf("a Hindi word named an item: flagged %v, want [₹300]", bad)
	}
	for latin, deva := range map[string]string{"drools": "ड्रूल्स", "pedigree": "पेडिग्री", "royal": "रॉयल", "canin": "कैनिन", "persian": "पर्शियन", "chicken": "चिकन"} {
		if l, d := latinSkeleton(latin), devanagariSkeleton(deva); l != d {
			t.Errorf("%s sounds %q, %s sounds %q", latin, l, deva, d)
		}
	}
}

// A short sound (two consonants) is too common to name an item alone: QA's
// table of everyday Hindi words that sound like catalogue words, and a word
// outside the common list ("मैट" / mat), stay unnamed; two short words that
// both sound like one item ("रॉयल कैनिन") still name it.
func TestPriceGuard_ShortSoundsNeedANeighbour(t *testing.T) {
	g := newPriceGuard([]Product{
		{Name: "Pool Day Pass", Price: "999", Active: true}, {Name: "Dog Bed", Price: "1500", Active: true},
		{Name: "Coat Care Shampoo", Price: "450", Active: true}, {Name: "Family Suite", Price: "7499", Active: true},
		{Name: "Kurta Suit", Price: "1299", Active: true}, {Name: "Royal Canin Mini", Price: "1499", Active: true},
		{Name: "Whiskas Ocean Fish", Price: "390", Active: true}, {Name: "Silk Saree", Price: "2499", Active: true},
		{Name: "Cotton Sari", Price: "899", Active: true}, {Name: "Tennis Ball", Price: "99", Active: true},
		{Name: "Play Time Toy", Price: "349", Active: true}, {Name: "Chew Rope", Price: "199", Active: true},
		{Name: "Yoga Mat", Price: "650", Active: true},
	}, nil)
	for _, c := range []struct{ deva, latin, price string }{
		{"पास", "pass", "999"}, {"पैसे", "pass", "999"}, {"बाद", "bed", "1500"}, {"बड़ा", "bed", "1500"},
		{"करो", "care", "450"}, {"करिए", "care", "450"}, {"साथ", "suite", "7499"}, {"साथ", "suit", "1299"},
		{"कौन", "canin", "1499"}, {"कौन", "ocean", "390"}, {"सारे", "saree", "2499"}, {"सारा", "sari", "899"},
		{"बोलो", "ball", "99"}, {"टाइम", "time", "349"}, {"रूपए", "rope", "199"}, {"मैट", "mat", "650"},
	} {
		if l, d := latinSkeleton(c.latin), devanagariSkeleton(c.deva); l != d {
			t.Errorf("fixture: %s sounds %q, %s sounds %q", c.latin, l, c.deva, d)
		}
		text := "आपके " + c.deva + " ₹" + c.price + " है।"
		if bad := g.bad("कितने का है?", text); len(bad) != 1 {
			t.Errorf("%q named an item (%s): flagged %v", text, c.latin, bad)
		}
	}
	for _, text := range []string{"रॉयल कैनिन ₹१,४९९ का है।", "रॉयल कैनिन मिनी ₹१,४९९ का है।"} {
		if bad := g.bad("", text); len(bad) != 0 {
			t.Errorf("%q flagged %v", text, bad)
		}
	}
	clear(g.together) // a fresh text: nothing known yet
	before := g.walked
	if !g.sameItem(g.vocab["royal"], "कैनिन") || g.walked == before {
		t.Errorf("कैनिन beside royal: not the same item, or the walk was not counted")
	}
	if !hindiCommon["कितने"] || !hindiCommon["पास"] || len(hindiCommon) < 300 {
		t.Errorf("the common Hindi list did not load: %d words", len(hindiCommon))
	}
}

// Every common Hindi word is blocked as the guard reads it (folded: nukta off,
// chandrabindu as anusvara), the list has no duplicates, and a folded word
// such as करोड़ or कपड़ा names nothing.
func TestHindiCommonFolded(t *testing.T) {
	seen := map[string]bool{}
	for _, w := range listedWords(hindiCommonText) {
		if seen[w] {
			t.Errorf("%q listed twice", w)
		}
		seen[w] = true
		if f := nameText(w); !hindiCommon[f] {
			t.Errorf("%q reads as %q, which is not blocked", w, f)
		}
	}
	g := newPriceGuard([]Product{{Name: "Card Holder", Price: "299", Active: true}, {Name: "Cord Organizer", Price: "349", Active: true},
		{Name: "Kapda Bag", Price: "199", Active: true}, {Name: "Thoda Treat", Price: "99", Active: true}}, nil)
	for _, text := range []string{"करोड़ ₹299 का है।", "कपड़ा ₹199 का है।", "कपड़े ₹199 के हैं।", "थोड़ा ₹99 का है।", "पड़ेगा ₹349।"} {
		if bad := g.bad("कितने का?", text); len(bad) != 1 {
			t.Errorf("%q named an item: flagged %v", text, bad)
		}
	}
}

// Plurals and glued text: a plural names its item ("bones"), "ss" is never
// a plural ("glass"), "es" only after s/x/z/ch/sh, and a pack size or unit
// ("2kgs", "kg wala") names nothing.
func TestPriceGuard_PluralsAndGlue(t *testing.T) {
	g := newPriceGuard([]Product{
		{Name: "Calcium Bone", Price: "160", Active: true}, {Name: "Glass Bowl", Price: "350", Active: true},
		{Name: "Class Toy Set", Price: "450", Active: true}, {Name: "Nylon Leash", Price: "299", Active: true},
		{Name: "Thi Mat", Price: "999", Active: true}, {Name: "Treat Box", Price: "220", Active: true},
		{Name: "Drools Puppy 2kg", Price: "380", Active: true}, {Name: "Arden Kibble 2kg", Price: "2300", Active: true},
	}, nil)
	forms := func(w string) []string { return g.pluralForms(w) }
	g.build()
	for w, want := range map[string][]string{"bones": {"bones", "bone"}, "glass": {"glass"}, "class": {"class"},
		"boxes": {"boxes", "box"}, "toys": {"toys", "toy"}, "this": {"this"}, "leashes": {"leashes", "leash"}, "bus": {"bus"}} {
		if got := forms(w); !slices.Equal(got, want) {
			t.Errorf("pluralForms(%q) = %v, want %v", w, got, want)
		}
	}
	for _, c := range []struct{ convo, text, want string }{
		{"bones?", "Calcium bones ₹160 each.", ""},
		{"glass bowls?", "Glass bowls ₹350.", ""},
		{"class toys?", "Class toys ₹450 ka set.", ""},
		{"news leash?", "Nylon leash ₹299, news: naya stock.", ""},
		{"this?", "This is ₹999.", "₹999"},
		{"mates?", "Mates ₹999.", "₹999"}, // "es" comes off only after s, x, z, ch, sh
		{"2 packets", "2 packets ₹760.", "₹760"},
		{"2kgs?", "2kgs ₹380.", "₹380"},
		{"kg wala?", "kg wala ₹2,300.", "₹2,300"},
		{"Drools?", "Drools,₹380 ka.", ""},
		{"Drools?", "Drools-₹380.", ""},
		{"Drools?", "Drools: ₹2,300.", "₹2,300"},
		{"bags?", "Drools bags ₹380.", ""},
	} {
		if bad := g.bad(c.convo, c.text); strings.Join(bad, ",") != c.want {
			t.Errorf("%q (convo %q) flagged %v, want %q", c.text, c.convo, bad, c.want)
		}
	}
}

// A follow-up that points back ("woh wala, 3 de do") keeps the item named a
// few turns earlier in scope; one that does not keeps the short window.
func TestGuardConvo_RefersBack(t *testing.T) {
	prior := []llm.Message{{Role: llm.RoleUser, Text: "Drools wala dog food hai?"}, {Role: llm.RoleAssistant, Text: "Haan ji, Drools Chicken and Egg 3kg ₹799 ka hai."},
		{Role: llm.RoleUser, Text: "acha"}, {Role: llm.RoleAssistant, Text: "Ji, aur kuch?"}}
	g := newPriceGuard(qa6Pets(), nil)
	for _, c := range []struct {
		body, want string
	}{
		{"woh wala, 3 de do", ""},
		{"wahi 3 de do", ""},
		{"same one, 3 please", ""},
		{"that one, 3 please", ""},
		{"ye wala 3 de do", ""},
		{"3 de do", "₹799,₹2,397"}, // nothing points back past the window
	} {
		if bad := g.bad(guardConvo(prior, c.body), "Theek hai, 3 x ₹799 = ₹2,397."); strings.Join(bad, ",") != c.want {
			t.Errorf("%q: flagged %v, want %q", c.body, bad, c.want)
		}
	}
	kirana := newPriceGuard(qa6Kirana(), nil)
	oil := []llm.Message{{Role: llm.RoleUser, Text: "Fortune oil hai?"}, {Role: llm.RoleAssistant, Text: "Ji, Fortune Sunflower Oil 1L ₹165 ka hai."},
		{Role: llm.RoleUser, Text: "thik"}, {Role: llm.RoleAssistant, Text: "Ji, aur kuch?"}}
	if bad := kirana.bad(guardConvo(oil, "woh wala, 2 de do"), "Theek hai, 2 x ₹165 = ₹330."); len(bad) != 0 {
		t.Errorf("kirana woh wala flagged %v", bad)
	}
	for s, want := range map[string]bool{"that is fine": false, "this is good": false, "this one": true, "Same": true, "wo wala": true, "2 de do": false} {
		if refersBack(s) != want {
			t.Errorf("refersBack(%q) = %v, want %v", s, !want, want)
		}
	}
}

// sharedByOther's walk is counted too (g.walked), so the work bound covers it.
func TestPriceGuard_SharedByOtherCounted(t *testing.T) {
	g := newPriceGuard([]Product{
		{Name: "Acme Lamb Bites", Price: "150", Active: true}, {Name: "Acme Lamb Sticks", Price: "160", Active: true},
	}, nil)
	g.build()
	said := g.markWords("acme lamb")
	defer g.clearMarks(said)
	before := g.walked
	if !g.sharedByOther(0, g.mask[0]) {
		t.Fatalf(`"acme lamb" is not shared with Acme Lamb Sticks`)
	}
	if g.walked == before {
		t.Errorf("sharedByOther walked the index without counting it")
	}
}
