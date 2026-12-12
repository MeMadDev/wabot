package bot

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/outbound"
)

var guardCatalogue = []Product{
	{Name: "Royal Canin Maxi Adult 4kg", Price: "₹3,150", Active: true},
	{Name: "Royal Canin Maxi Puppy 4kg", Price: "₹3,450", MRP: "₹3,999", Active: true},
	{Name: "Whiskas Adult Ocean Fish 1.2kg", Price: "₹430", Active: true},
	{Name: "Harness", Price: "₹700", Active: true, Variants: VariantGroup{Name: "Size", Options: []Variant{{Label: "L", Price: "₹820"}}}},
	{Name: "Discontinued Bone 1kg", Price: "₹99", Active: false},
}

const guardOwnerPrompt = "Happy Paws, Noida. Call 9876543210. Open 10 am to 8 pm. Boarding 1,111 per night. Bath Rs 450."

func owner(texts ...string) func() []string { return func() []string { return texts } }

// bad: the disallowed amounts in a one-message reply text, for a customer
// message convo.
func (g *priceGuard) bad(convo, text string) []string {
	bad, _ := g.check(convo, []outbound.Message{outbound.Text(text)})
	return bad
}

func TestPriceGuard_Amounts(t *testing.T) {
	g := newPriceGuard(guardCatalogue, owner(guardOwnerPrompt))
	const rc = "Royal Canin Maxi Adult 4kg?"
	allowed := []struct{ convo, text string }{
		// a named item's price as written, in every spelling
		{"Royal Canin Maxi Adult 4kg price?", "₹3,150"}, {rc, "₹3150"}, {rc, "₹ 3,150"}, {rc, "₹3,150.00"},
		{rc, "Rs 3150"}, {rc, "Rs. 3,150"}, {rc, "rs3150"}, {"whiskas?", "INR 430"}, {rc, "3150/-"},
		{rc, "3,150 rupees"}, {rc, "3150 रुपये"}, {"Royal Canin Maxi Puppy 4kg MRP?", "₹3,999"},
		{"Harness in L?", "₹820"}, {rc, "₨3150"}, {rc, "3150 INR"}, {rc, "₹३,१५०"}, {rc, "₹\u00a03,150"},
		{"", "₹0"},
		{"", "Bath is ₹450"}, // a tagged owner amount, no item beside it
		// a quantity the conversation states multiplies a named price
		{"2 packs of Royal Canin Maxi Adult 4kg?", "That's ₹6,300"},
		{"", "Total ₹6,300 for 2 packs of Royal Canin Maxi Adult 4kg 🙂"},
		{"", "20 packs of Royal Canin Maxi Adult 4kg: ₹63,000"},
		// sums of named prices and of amounts the reply quotes
		{"", "Royal Canin Maxi Adult 4kg + Royal Canin Maxi Puppy 4kg = ₹6,600"},
		{"", "2 × Royal Canin Maxi Adult 4kg + 2 × Whiskas Adult Ocean Fish 1.2kg = ₹7,160"},
		{"", "Royal Canin Maxi Adult 4kg ₹3,150 + Whiskas ₹430 = ₹3,580"},
		// an owner amount × a stated quantity
		{"bath for my 3 dogs?", "₹1,350 for 3 baths"},
		// saving on a named item, a share the reply states, a per-unit split
		{"", "Royal Canin Maxi Puppy 4kg ₹3,450, you save ₹549"},
		{"", "Royal Canin Maxi Adult 4kg: pay 50% now, ₹1,575"},
		{"", "Royal Canin Maxi Adult 4kg is ₹3,150 for 4 kg, ₹787.50 per kg"},
		// shorthand near an allowed amount
		{"", "Royal Canin Maxi Adult 4kg is about ₹3.1k"},
	}
	for _, c := range allowed {
		if bad := g.bad(c.convo, c.text); len(bad) != 0 {
			t.Errorf("%q (convo %q) flagged %v, want allowed", c.text, c.convo, bad)
		}
	}
	blocked := []struct{ convo, text, want string }{
		{"", "just ₹999 today", "₹999"},
		{"", "Rs 999", "Rs 999"},
		{"", "Rs.999 only", "Rs.999"},
		{"", "INR 150", "INR 150"},
		{"", "1850/-", "1850/-"},
		{"", "₹99", "₹99"}, // inactive product
		{"", "₹3,150.50", "₹3,150.50"},
		{"", "₹2,222", "₹2,222"},                           // 2 × an owner bare number
		{"", "₹1,111", "₹1,111"},                           // a bare owner number is never a price (QA D1a)
		{"price?", "₹3,150", "₹3,150"},                     // a catalogue price for an item nobody named (QA D2)
		{"", "Royal Canin Maxi Adult 4kg is ₹450", "₹450"}, // an owner amount beside an item (QA D1b)
		{"", "₹999, and Whiskas", "₹999"},
		{"", "999 rupees", "999 rupees"},
		// non-ASCII forms are read too (A2)
		{"", "₹९९९", "₹999"},
		{"", "₹१,८५०", "₹1,850"},
		{"", "₹\u00a0999", "₹ 999"},
		{"", "₹\u202f999", "₹ 999"},
		{"", "₨999", "₨999"},
		{"", "price 999 INR", "999 INR"},
		// a multiple needs a stated quantity; an exact price needs the named item
		{"", "Royal Canin Maxi Adult 4kg: ₹6,300", "₹6,300"},
		{"", "Royal Canin Maxi Adult 4kg is ₹430", "₹430"},
		{"", "Royal Canin Maxi Adult 4kg is ₹1,57,500", "₹1,57,500"},
		{"", "Royal Canin Maxi Adult 4kg is about ₹9k", "₹9k"},
		{"", "Royal Canin Maxi Adult 4kg is ₹1,575 per kg", "₹1,575"},
		{"", "Royal Canin Maxi Adult 4kg is ₹3,150 for 4 kg, so ₹787.50 today", "₹787.50"}, // a split needs "per"
		{"", "Royal Canin Maxi Adult 4kg + Whiskas Adult Ocean Fish 1.2kg = ₹3,999", "₹3,999"},
		{rc, "₹3,150 + ₹3,150 = ₹6,300", "₹6,300"}, // one base twice needs a stated 2 ("4kg" is the name)
	}
	for _, c := range blocked {
		bad := g.bad(c.convo, c.text)
		if len(bad) != 1 || bad[0] != c.want {
			t.Errorf("%q flagged %v, want [%s]", c.text, bad, c.want)
		}
	}
}

// Numbers without a currency tag are never read: weights, phone numbers,
// times, quantities and pack sizes pass untouched.
func TestPriceGuard_NonPriceNumbersUntouched(t *testing.T) {
	g := newPriceGuard(guardCatalogue, nil)
	for _, s := range []string{
		"Royal Canin Maxi Adult 4kg, 12 kg bag, 1.2kg",
		"Call us on 9876543210 or +91 98765 43210",
		"We open at 10 am, 5 hrs on Sunday, 2 packs, 3 pets, 15% off on 2nd item",
		"Sector 50, Noida 201301",
	} {
		if bad := g.bad("", s); len(bad) != 0 {
			t.Errorf("%q flagged %v", s, bad)
		}
	}
}

// Only the model's own visible words are checked: server-filled references and
// staff notifies are not, and a list's rows are.
func TestPriceGuard_ChecksOnlyModelText(t *testing.T) {
	g := newPriceGuard(guardCatalogue, nil)
	msgs := []outbound.Message{
		{Type: outbound.TypeProduct, ProductName: "₹999 thing"},
		{Type: outbound.TypeNotify, Kind: "enquiry", Note: "asked about ₹999"},
		{Type: outbound.TypeList, BodyText: "Pick one", ListCTA: "Options", Sections: []outbound.Section{{Rows: []outbound.Row{{Title: "Big pack", Description: "₹1,850"}}}}},
		{Type: outbound.TypeButtons, BodyText: "Only ₹777?", Buttons: []outbound.Button{{ID: "a", Title: "Yes"}}},
	}
	got, kept := g.check("", msgs)
	if strings.Join(got, ",") != "₹1,850,₹777" {
		t.Errorf("bad = %v", got)
	}
	if len(kept) != 2 || kept[0].Type != outbound.TypeProduct || kept[1].Type != outbound.TypeNotify {
		t.Errorf("kept %+v", kept)
	}
}

// A reply that quotes no amount never reads the owner's texts (templates,
// prompt) nor builds anything.
func TestPriceGuard_NoAmountNoWork(t *testing.T) {
	calls := 0
	g := newPriceGuard(guardCatalogue, func() []string { calls++; return []string{guardOwnerPrompt} })
	if bad, kept := g.check("2 packs?", []outbound.Message{outbound.Text("Sure, Royal Canin Maxi Adult 4kg is in stock, 2 packs ready")}); bad != nil || len(kept) != 1 || calls != 0 {
		t.Fatalf("bad=%v kept=%d owner calls=%d, want none read", bad, len(kept), calls)
	}
	g.check("", []outbound.Message{outbound.Text("₹3,150")})
	if calls != 1 {
		t.Fatalf("owner calls = %d after a quoted amount, want 1", calls)
	}
}

// Worst case the customer controls: 40 named items and 60 numbers. The work
// is capped (maxNamedItems, maxBaseQuantities, maxScopeTerms), so one check
// stays fast; uncapped it took minutes.
func TestPriceGuard_BoundedWork(t *testing.T) {
	var prods []Product
	var names, amounts []string
	for i := 0; i < 40; i++ {
		name := fmt.Sprintf("Food Pack Flavour%c%c", 'A'+i/26, 'A'+i%26)
		prods = append(prods, Product{Name: name, Price: fmt.Sprintf("₹%d", 199+37*i), MRP: fmt.Sprintf("₹%d", 299+37*i), Active: true})
		names = append(names, name)
		amounts = append(amounts, fmt.Sprintf("₹%d", 100001+7919*i))
	}
	var nums []string
	for i := 2; i < 62; i++ {
		nums = append(nums, fmt.Sprint(i))
	}
	g := newPriceGuard(prods, owner(guardOwnerPrompt))
	// "save ₹100" is a named item's MRP − price: allowed under the cap, held
	// back past it (only exact amounts pass there).
	reply := []outbound.Message{outbound.Text(strings.Join(names, " + ") + " = " + strings.Join(amounts, ", ") + ", save ₹100")}
	for _, c := range []struct {
		name, convo string
		bad         int
	}{
		{"40 items, 60 numbers", strings.Join(names, ", ") + " qty " + strings.Join(nums, " "), len(amounts) + 1},
		{"just under the term cap", strings.Join(names, ", ") + " qty 2 3", len(amounts)}, // 20 bases × 6 quantities
	} {
		start := time.Now()
		bad, _ := g.check(c.convo, reply)
		took := time.Since(start)
		t.Logf("%s: %v", c.name, took)
		if took > 500*time.Millisecond { // ~10× the plain run: race mode and a busy machine
			t.Errorf("%s: check took %v, want under 500ms", c.name, took)
		}
		if len(bad) != c.bad {
			t.Errorf("%s: flagged %v, want %d amounts", c.name, bad, c.bad)
		}
	}
}

// QA round 4 persona: a pet shop whose prompt is full of numbers.
const qaOwnerPrompt = "Kumar Pet Mart, Jaipur, since 1995. Shop No. 245, Malviya Nagar. Open 10 am to 9 pm. " +
	"Grooming bath Rs 600. Free delivery above Rs 999. Call 98290 12345."

func qaCatalogue() []Product {
	var out []Product
	for _, p := range []struct{ name, price, mrp string }{
		{"Royal Canin Mini Adult 2kg", "1499", "1699"}, {"Drools Chicken and Egg 3kg", "799", ""},
		{"Pedigree Puppy 1.2kg", "420", ""}, {"Whiskas Ocean Fish 1.2kg", "390", ""}, {"Cat litter Premium 5kg", "1200", ""},
		{"Loose dog biscuits", "400", ""}, {"Drools Puppy 1.2kg", "380", ""}, {"Royal Canin Persian 2kg", "1760", ""},
		{"Chew bone pack", "240", ""}, {"Dog leash nylon", "299", ""},
	} {
		out = append(out, Product{Name: p.name, Price: p.price, MRP: p.mrp, Active: true})
	}
	return out
}

// QA D1: owner numbers. Untagged numbers are never prices (a), and an owner
// amount beside a named item must be that item's price (b).
func TestPriceGuard_OwnerNumbers(t *testing.T) {
	g := newPriceGuard(qaCatalogue(), owner(qaOwnerPrompt))
	for _, c := range []struct{ convo, text, want string }{
		{"Royal Canin Mini Adult 2kg ka rate?", "Royal Canin Mini Adult 2kg ₹1,995 ka hai.", "₹1,995"},
		{"Drools Chicken and Egg 3kg price?", "Drools ₹245", "₹245"},
		{"Pedigree Puppy 1.2kg?", "Pedigree ₹9", "₹9"},
		{"Cat litter Premium price?", "Cat litter ₹10", "₹10"},
		{"Royal Canin ka rate kya hai?", "Royal Canin ₹999", "₹999"},
		{"Drools kitne ka hai bhai?", "Drools ₹600", "₹600"},
		{"", "Call ₹98290", "₹98290"},
		{"Grooming aur Royal Canin?", "Grooming is ₹600 and Royal Canin is ₹1,499", ""},
		{"Grooming ka rate?", "Grooming bath ₹600 hai.", ""},
		{"Grooming kitne ka hai?", "Dog grooming bath ₹600 ka hai. ₹999 se upar ke order pe delivery free.", ""},
		{"Shop kab se hai?", "Hum ₹1,995 se hain.", "₹1,995"}, // "since 1995" is untagged
		{"Address?", "Shop No. ₹245, Malviya Nagar.", "₹245"},
	} {
		if bad := g.bad(c.convo, c.text); strings.Join(bad, ",") != c.want {
			t.Errorf("%q flagged %v, want %q", c.text, bad, c.want)
		}
	}
}

// bigCatalogue: 2,000 lines (the import limit) built from shared words, the
// worst shape for name matching: every brand, flavour and life stage is in
// hundreds of names.
func bigCatalogue() []Product {
	brands := []string{"Royal Canin", "Drools", "Pedigree", "Whiskas", "Farmina", "Orijen", "Acana", "Purina", "Himalaya", "Meat Up",
		"Chappi", "Smartheart", "Kennel Kitchen", "Henlo", "Supertails", "Sheba", "Me-O", "Taste of the Wild", "Hills", "Arden Grange",
		"Signature", "Canine Creek", "Goofy Tails", "Bark Out Loud", "Wiggles"}
	var out []Product
	for i, b := range brands {
		for j, f := range []string{"Chicken", "Lamb", "Fish", "Salmon", "Egg", "Rice", "Vegetable", "Liver"} {
			for k, l := range []string{"Adult", "Puppy", "Kitten", "Senior", "Starter"} {
				for m, s := range []string{"1.2kg", "3kg"} {
					out = append(out, Product{Name: b + " " + f + " " + l + " " + s, Price: fmt.Sprintf("₹%d", 200+i*97+j*31+k*13+m*400), Active: true})
				}
			}
		}
	}
	return out
}

// A big catalogue costs little per check: names are split once and a word
// finds its items through an index (2,000 lines took 1.3 s per check before).
// The first check is cold (it builds the index, as every reply does); the
// adversarial one runs on the built guard. The work is counted (index entries
// walked, measured 3,460 and 241,188; a quadratic walk is ~10^8), and time is
// only a loose backstop, ~10× a plain run, for race mode on a busy machine.
func TestPriceGuard_BigCatalogue(t *testing.T) {
	prods := bigCatalogue()
	if len(prods) != 2000 {
		t.Fatalf("catalogue has %d lines", len(prods))
	}
	g := newPriceGuard(prods, owner(guardOwnerPrompt))
	words := strings.Fields("drools chicken puppy lamb salmon senior royal canin adult fish egg rice kitten liver whiskas sheba starter vegetable")
	var clauses []string
	for i := 0; i < 40; i++ { // 40 different word-heavy clauses: nothing to reuse
		w := append(slices.Clone(words[i%len(words):]), words[:i%len(words)]...)
		clauses = append(clauses, fmt.Sprintf("%s ₹%d", strings.Join(w[:12+i%3], " "), 100001+7919*i))
	}
	if n := len([]rune(strings.Join(clauses, ". "))); n > outbound.MaxTextBody {
		t.Fatalf("adversarial reply is %d chars, longer than one WhatsApp text", n)
	}
	for _, c := range []struct {
		name, convo, reply string
		bad, floor, work   int
		limit              time.Duration
	}{
		{"cold, one invented amount", "Drools chicken puppy ka rate?", "Drools Chicken Puppy 3kg ₹1,234 ka hai.", 1, 1_000, 8_000, 200 * time.Millisecond},
		{"adversarial reply", strings.Repeat(strings.Join(words, " ")+" ", 5)[:532], strings.Join(clauses, ". "), 40, 200_000, 300_000, 500 * time.Millisecond},
	} {
		start, walked := time.Now(), g.walked
		bad, _ := g.check(c.convo, []outbound.Message{outbound.Text(c.reply)})
		took, work := time.Since(start), g.walked-walked
		t.Logf("%s: %v, %d index entries walked", c.name, took, work)
		if work < c.floor || work > c.work { // the floor: the count is really taken
			t.Errorf("%s: walked %d index entries, want %d..%d", c.name, work, c.floor, c.work)
		}
		if took > c.limit { // a backstop only: the work bound is the real check
			t.Errorf("%s: check took %v, want under %v", c.name, took, c.limit)
		}
		if len(bad) != c.bad {
			t.Errorf("%s: flagged %d amounts, want %d", c.name, len(bad), c.bad)
		}
	}
	if bad := g.bad("Drools Chicken Puppy 3kg?", "Drools Chicken Puppy 3kg ₹710 ka hai."); len(bad) != 0 {
		t.Errorf("the right price was flagged: %v", bad)
	}
	// Devanagari sounds: two short sounds that 1,000 lines each hold, said 400
	// times ("डॉग कैट"). Pairing every posting took 1.6e9 steps; a merge,
	// answered once per text, walks each posting a few times.
	var treats []Product
	for i := 0; i < 1000; i++ {
		treats = append(treats, Product{Name: fmt.Sprintf("Brand%d Dog Treat", i), Price: "199", Active: true},
			Product{Name: fmt.Sprintf("Brand%d Cat Treat", i), Price: "249", Active: true})
	}
	tg := newPriceGuard(treats, nil)
	tg.build()
	start, walked := time.Now(), tg.walked
	bad, _ := tg.check(strings.Repeat("डॉग कैट ", 400), []outbound.Message{outbound.Text("डॉग कैट ₹1,234 है।")})
	took, work := time.Since(start), tg.walked-walked
	t.Logf("Devanagari sounds: %v, %d index entries walked", took, work)
	if work < 2_000 || work > 20_000 {
		t.Errorf("Devanagari sounds: walked %d index entries, want 2,000..20,000", work)
	}
	if took > 500*time.Millisecond || len(bad) != 1 {
		t.Errorf("Devanagari sounds: took %v, flagged %v", took, bad)
	}
}
