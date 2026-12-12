package bot

import (
	"strings"
	"testing"
)

// QA round 9's pet shop: round 6's catalogue plus a dotted name, a slashed
// name and a leash, and the owner's grooming and delivery amounts.
func qa9Pets() *priceGuard {
	prods := append(qa6Pets(),
		Product{Name: "St. Bernard Food 10kg", Price: "2600", Active: true},
		Product{Name: "Shampoo/Conditioner", Price: "450", Active: true},
		Product{Name: "Dog leash nylon", Price: "299", Active: true})
	return newPriceGuard(prods, owner(qa6PetsOwner))
}

// An abbreviation's dot ("approx.", "No.", "Rs.", "St.", "vs.") ends neither
// a clause nor a sentence, so the item before it still owns the amount; and an
// owner amount with no item in its clause keeps its owner meaning only in the
// owner's words, or in a sentence that names no item.
func TestPriceGuard_AbbreviationsAndOwnerAmounts(t *testing.T) {
	g := qa9Pets()
	for _, c := range []struct {
		text string
		held bool
	}{
		{"Royal Canin Mini Adult approx. ₹1,499", false},      // AB1
		{"Royal Canin Mini Adult approx. ₹1,850", true},       // AB2
		{"Drools approx. ₹999", true},                         // AB3
		{"Shop No. 245, Atta Market. Drools ₹799.", false},    // AB4
		{"Drools Rs. 799", false},                             // AB7
		{"Drools Rs. 699", true},                              // AB8
		{"Approx. ₹1,499 hai Royal Canin Mini Adult.", false}, // AB9
		{"Drools approx. ₹1,499", true},                       // AV1
		{"Drools approx. ₹600", true},                         // AV2
		{"Drools Rs. 999", true},                              // AV3
		{"Drools No. 1 choice hai, ₹999.", true},              // AV4
		{"Drools approx. ₹1,234", true},                       // AV5
		{"Drools appx ₹999", true},                            // AV6
		{"Drools lagbhag ₹999", true},                         // AV7
		{"Royal Canin Persian approx. ₹999", true},            // AV8
		{"Drools e.g. ₹999 hai", true},
		{"Royal Canin Mini Adult approx. Rs 999", true}, // "approx." runs on into an amount written "Rs"
		{"Royal Canin Mini Adult approx. Rs 1,499", false},
		{"Drools approx. Rs 999", true}, {"Drools approx. Rs 600", true}, {"Drools approx. Rs. 999", true},
		{"Royal Canin Persian approx. Rs 999", true}, {"Drools approx. INR 999", true}, {"Drools approx. ₨ 999", true},
		{"Royal Canin Persian approx. Rs 1,850", false}, {"Drools approx. Rs 799", false},
		{"Drools No. Rs 999", true}, {"Drools etc. Rs 999", true}, {"Drools st. Rs 999", true}, {"Drools St. INR 999", true}, // a dotted abbreviation
		{"Drools ₹799 hai, ₹999 se upar delivery free.", false}, // the owner's words beside it
		{"Hum Noida mein hain. ₹999 se upar free.", false},      // no item in the sentence
		{"Drools ₹799. Orders above ₹999 get free home delivery.", false},
		{"St. Bernard Food ₹2,600.", false},          // ND1
		{"St. Bernard Food ₹1,499.", true},           // ND2
		{"St. Bernard ₹2,600.", false},               // ND3
		{"Shampoo/Conditioner ₹450.", false},         // ND4
		{"Shampoo/Conditioner ₹420.", true},          // ND5
		{"Shampoo ₹450.", false},                     // ND6
		{"Conditioner ₹799.", true},                  // ND7
		{"Bernard Food ₹2,600.", false},              // ND8
		{"Dog leash nylon\n₹299", false},             // HL2
		{"Royal Canin Persian\n₹1,850", false},       // HL3
		{"Royal Canin Mini Adult 2kg\n₹1,850", true}, // HL4
	} {
		if bad := g.bad("", c.text); c.held != (len(bad) > 0) {
			t.Errorf("%q: flagged %v, want held=%v", c.text, bad, c.held)
		}
	}
	hotel := probeHotel()
	if bad := hotel.bad("", "Deluxe Room vs. Premium Room: ₹3,499 vs. ₹4,999."); len(bad) != 0 {
		t.Errorf("vs. cut the comparison: flagged %v", bad)
	}
}

func TestCutAt(t *testing.T) {
	for _, c := range []struct {
		text   string
		commas bool
		cut    bool
	}{
		{"Drools approx. ₹999", true, false}, {"Drools APPROX. 999", false, false}, {"Shop No. 245", true, false},
		{"sorry, no. Leash", false, true}, {"Drools approx. hai", true, true}, {"Drools max. Leash", true, true},
		{"(St. Bernard", true, false}, {"MG Road st. Leash", true, true}, {"Road St. leash", true, true}, {"Dr. Mehta", false, false},
		{"toys e.g. biscuits", true, false}, {"i.e. ₹999", true, false}, {"Mini Puppy etc. The leash", false, true},
		{"Deluxe vs. Premium", false, false}, {"food etc. leash", false, false},
		{"Drools hai. x", true, true}, {"Drools hai. x", false, true}, {"Snow. 5", true, true},
		{"Drools, x", true, true}, {"Drools, x", false, false}, {"Drools: x", false, true},
	} {
		i := strings.LastIndexAny(c.text, ".,:")
		if got := cutAt(c.text, nil, i, c.commas); got != c.cut {
			t.Errorf("cutAt(%q, commas=%v) = %v, want %v", c.text, c.commas, got, c.cut)
		}
	}
}

// Two or three name words run together name the item (QA J1–J7), never when
// the joined form is an everyday word ("carpet" is no "Car Pet Seat"); and a
// Devanagari plural ending sounds like its singular (QA DP1–DP3).
func TestPriceGuard_JoinsAndDevanagariPlurals(t *testing.T) {
	hotel := qa7Hotel()
	seat := newPriceGuard([]Product{{Name: "Car Pet Seat", Price: "1500", Active: true}, {Name: "Dog Bowl", Price: "250", Active: true}}, nil)
	pets := qa9Pets()
	for _, c := range []struct {
		g    *priceGuard
		text string
		held bool
	}{
		{hotel, "superdeluxeroom ₹3,500 per night.", true},  // J1
		{hotel, "superdeluxeroom ₹4,500 per night.", false}, // J2
		{hotel, "deluxeroom ₹3,500 per night.", false},      // J3
		{hotel, "familysuite ₹4,500 per night.", true},      // J4
		{hotel, "Super-Deluxe-Room ₹3,500 per night.", true},
		{hotel, "super_deluxe room ₹3,500 per night.", true},
		{hotel, "Super.Deluxe Room ₹3,500 per night.", true},
		{seat, "carpet ₹1,500 ka hai.", true}, // an everyday word names no seat
		{seat, "carpetseat ₹250 ka hai.", true},
		{seat, "carpetseat ₹1,500 ka hai.", false},
		{pets, "डॉग बिस्कुट्स ₹४०० किलो।", false},           // DP1
		{pets, "बिस्कुट्स ₹४२० किलो।", true},                // DP2
		{pets, "डॉग बिस्कुटों का दाम ₹४०० किलो है।", false}, // DP3
		{pets, "डॉग बिस्कुटों का दाम ₹४२० किलो है।", true},
	} {
		if bad := c.g.bad("", c.text); c.held != (len(bad) > 0) {
			t.Errorf("%q: flagged %v, want held=%v", c.text, bad, c.held)
		}
	}
	if len(seat.joined["carpet"]) != 0 || len(seat.joined["petseat"]) != 1 || len(seat.joined["carpetseat"]) != 1 {
		t.Errorf("joins: carpet %v, petseat %v, carpetseat %v", seat.joined["carpet"], seat.joined["petseat"], seat.joined["carpetseat"])
	}
}

// A name word glued to the item's own pack size names the item (QA GL6).
func TestPriceGuard_GluedPackSize(t *testing.T) {
	g := qa9Pets()
	for _, c := range []struct {
		text string
		held bool
	}{
		{"Drools3kg ₹799", false}, {"Drools3kg ₹1,499", true}, {"Persian2kg ₹1,850", false},
		{"Drools2kg ₹1,499", true}, // 2kg is Royal Canin's size, not Drools'
	} {
		if bad := g.bad("Drools3kg ka rate kya?", c.text); c.held != (len(bad) > 0) {
			t.Errorf("%q: flagged %v, want held=%v", c.text, bad, c.held)
		}
	}
	// a size from another item makes no name: "drools2kg" names neither Drools
	two := newPriceGuard([]Product{{Name: "Drools Adult 3kg", Price: "799", Active: true},
		{Name: "Drools Puppy 1kg", Price: "399", Active: true}, {Name: "Whiskas 2kg", Price: "250", Active: true}}, nil)
	if bad := two.bad("", "Drools2kg ₹399"); len(bad) != 1 {
		t.Errorf("Drools2kg ₹399: flagged %v, want held", bad)
	}
	if bad := two.bad("", "Drools1kg ₹399"); len(bad) != 0 {
		t.Errorf("Drools1kg ₹399: flagged %v", bad)
	}
}
