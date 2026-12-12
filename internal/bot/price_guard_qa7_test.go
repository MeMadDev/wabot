package bot

import (
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/llm"
	"github.com/memaddev/wabot/internal/outbound"
)

// QA round 7's hotel persona: rooms whose names hold each other, a generic
// one-word product, and catalogue names written in Devanagari.
func qa7Hotel() *priceGuard {
	var prods []Product
	for _, p := range [][3]string{{"Deluxe Room", "3500", "night"}, {"Super Deluxe Room", "4500", "night"}, {"Family Suite", "6000", "night"},
		{"Classic", "2800", "night"}, {"Breakfast Buffet", "450", ""}, {"Breakfast In-Room", "600", ""}, {"Breakfast Kids", "250", ""},
		{"ज़ायका थाली", "350", ""}, {"आँवला जूस", "120", ""}} {
		prods = append(prods, Product{Name: p[0], Price: p[1], Unit: p[2], Active: true})
	}
	return newPriceGuard(prods, owner("Hill View Stay, Mussoorie. Check-in 12 pm, check-out 11 am."))
}

// A name inside a longer one is not named by that span ("Super Deluxe Rooms"
// names Super Deluxe Room only); Devanagari catalogue names match as written,
// with or without nukta, chandrabindu or anusvara.
func TestPriceGuard_ContainedAndDevanagariNames(t *testing.T) {
	g := qa7Hotel()
	for _, c := range []struct{ convo, text, want string }{
		{"Deluxe Rooms rate?", "Deluxe Rooms ₹3,500 per night.", ""},
		{"Deluxe Rooms kitne ke?", "Deluxe Rooms ₹4,500 per night.", "₹4,500"},
		{"Super Deluxe Rooms?", "Super Deluxe Rooms ₹3,500 per night.", "₹3,500"},
		{"Super deluxe rate?", "Super Deluxe Room ₹4,500 per night.", ""},
		{"", "Super Deluxe Room ₹4,500 and Deluxe Room ₹3,500 per night.", ""},
		{"2 Deluxe Rooms for a night?", "2 Deluxe Rooms = ₹7,000 per night.", ""},
		{"Classic room rate?", "Classic ₹2,800 per night.", ""},
		{"Deluxe room price?", "Our classic Deluxe Room ₹4,500 per night.", "₹4,500"},
		{"ज़ायका थाली कितने की?", "ज़ायका थाली ₹३५० की है।", ""},
		{"जायका थाली का दाम?", "जायका थाली ₹३५० की है।", ""},
		{"जायका थाली रेट?", "जायका थाली ₹४५० की है।", "₹450"},
		{"आंवला जूस?", "आंवला जूस ₹१२० का है।", ""},
		{"थाली?", "थाली ₹३५० की है।", ""}, // one Devanagari naming word (its vowel signs are marks)
		{"आँवला जूस कितने का?", "आँवला जूस ₹२५० का है।", "₹250"},
	} {
		if bad := g.bad(c.convo, c.text); strings.Join(bad, ",") != c.want {
			t.Errorf("%q (convo %q) flagged %v, want %q", c.text, c.convo, bad, c.want)
		}
	}
	// hyphens, joins and double spaces read as one space; a joined word is its two name words
	for _, c := range []struct{ text, want string }{
		{"Super-Deluxe Room ₹3,500 per night.", "₹3,500"}, {"SuperDeluxe Room ₹3,500 per night.", "₹3,500"},
		{"Super Deluxe  Room ₹3,500 per night.", "₹3,500"}, {"Super - Deluxe Rooms ₹3,500 per night.", "₹3,500"},
		{"Super_Deluxe Room ₹3,500.", "₹3,500"}, {"Family-Suite ₹4,500 per night.", "₹4,500"},
		{"Super-Deluxe Room ₹4,500 per night.", ""}, {"Deluxe-Room ₹3,500 per night.", ""}, {"SuperDeluxe Room ₹4,500.", ""},
	} {
		if bad := g.bad("", c.text); strings.Join(bad, ",") != c.want {
			t.Errorf("%q flagged %v, want %q", c.text, bad, c.want)
		}
	}
	if got := nameText("Super - Deluxe  Room, Rs. 1,499 / night"); got != "super deluxe room, rs. 1,499 / night" {
		t.Errorf("nameText split joins as %q", got)
	}
	if got := nameText("ज़ायका आँवला ₹१२०"); got != "जायका आंवला ₹120" {
		t.Errorf("nameText folded to %q", got)
	}
}

// "woh Persian" after Drools was quoted: the amount beside Persian must be
// Persian's, whatever the conversation priced before.
func TestPriceGuard_FollowUpNamesAnotherItem(t *testing.T) {
	g := newPriceGuard(qa6Pets(), owner(qa6PetsOwner))
	prior := []llm.Message{{Role: llm.RoleUser, Text: "Drools hai?"}, {Role: llm.RoleAssistant, Text: "Haan ji, Drools Chicken and Egg 3kg ₹799 ka hai."}}
	for _, c := range []struct{ body, text, want string }{
		{"woh Persian kitne ka?", "Persian ₹799 hai.", "₹799"},
		{"aur woh Mini wala?", "Mini wala ₹799 ka hai.", "₹799"},
		{"woh Royal Canin Persian bhi chahiye, total?", "Drools ₹799 + Royal Canin Persian ₹799 = ₹1,598.", "₹799,₹1,598"},
		{"woh Persian kitne ka?", "Persian ₹1,850 hai.", ""},
		{"woh Royal Canin Persian bhi chahiye, total?", "Drools ₹799 + Royal Canin Persian ₹1,850 = ₹2,649.", ""},
	} {
		if bad := g.bad(guardConvo(prior, c.body), c.text); strings.Join(bad, ",") != c.want {
			t.Errorf("after %q: %q flagged %v, want %q", c.body, c.text, bad, c.want)
		}
	}
}

// An owner amount in a button under a catalogue item needs more than one of
// the owner's words ("Bath ₹600" under Royal Canin is held; "Free delivery"
// passes); and the staff note says why a price was held.
func TestPriceGuard_OwnerButtonsAndHoldNote(t *testing.T) {
	g := newPriceGuard(qa6Pets(), owner(qa6PetsOwner))
	button := func(body, title string) []outbound.Message {
		return []outbound.Message{{Type: outbound.TypeButtons, BodyText: body, Buttons: []outbound.Button{{ID: "b0", Title: title}}}}
	}
	for _, c := range []struct {
		body, title, want string
	}{
		{"Royal Canin Mini Adult 2kg", "Bath ₹600", "₹600"},
		{"Royal Canin Mini Adult 2kg", "Orders ₹999", "₹999"},
		{"Royal Canin Mini Adult 2kg", "Free home delivery ₹999", ""},
		{"Grooming bath", "₹600 book karo", ""},
		{"Kaunsa pack lenge?", "₹999", "₹999"},
		{"Which one?", "Home delivery ₹999", ""},
		{"Pedigree Puppy 1.2kg", "Free home ₹999", "₹999"}, // two owner words, neither says what for
		{"Royal Canin Mini Adult 2kg", "Grooming bath ₹600", ""},
		{"Which one?", "Free home ₹999", "₹999"},
		{"Free home delivery on all orders! Which one?", "Small pack ₹999", "₹999"}, // the owner's words in the body only
		{"Bath and delivery both available.", "Nail trim ₹600", "₹600"},
	} {
		if bad, _ := g.check("", button(c.body, c.title)); strings.Join(bad, ",") != c.want {
			t.Errorf("%q under %q: flagged %v, want %q", c.title, c.body, bad, c.want)
		}
	}
	note := func(msgs []outbound.Message) string {
		for _, m := range msgs {
			if m.Type == outbound.TypeNotify {
				return m.Note
			}
		}
		return ""
	}
	if out, _ := g.holdBackInvented("Kaunsa lun?", "Kaunsa lun?", []outbound.Message{outbound.Text("Kaunsa lenge? ₹1,499 wala?")}); note(out) != "Bot held back ₹1,499"+priceHoldUnnamedNote {
		t.Errorf("no item named: note %q", note(out))
	}
	if out, _ := g.holdBackInvented("Drools?", "Drools?", []outbound.Message{outbound.Text("Drools ₹699 hai.")}); note(out) != priceHoldNote+"₹699. Please reply with the right price." {
		t.Errorf("an item named: note %q", note(out))
	}
}

// Each item's everyday Devanagari spelling names it (a plural Latin word
// sounds like its singular: "biscuits" / बिस्कुट), and only at its price.
func TestPriceGuard_DevanagariSpellings(t *testing.T) {
	pets, kirana := newPriceGuard(qa6Pets(), owner(qa6PetsOwner)), newPriceGuard(qa6Kirana(), nil)
	for _, c := range []struct {
		g          *priceGuard
		name, want string
		price      string
	}{
		{pets, "रॉयल कैनिन मिनी", "1499", "१,४९९"}, {pets, "रॉयल कैनिन पर्शियन", "1850", "१,८५०"},
		{pets, "ड्रूल्स", "799", "७९९"}, {pets, "पेडिग्री पप्पी", "420", "४२०"},
		{pets, "डॉग बिस्कुट", "400", "४००"}, {pets, "कैट लिटर", "1200", "१,२००"},
		{kirana, "टाटा सॉल्ट", "28", "२८"}, {kirana, "सनफ्लावर ऑयल", "165", "१६५"}, {kirana, "बासमती", "120", "१२०"},
	} {
		if bad := c.g.bad(c.name+" कितने का?", c.name+" ₹"+c.price+" का है।"); len(bad) != 0 {
			t.Errorf("%s at its price %s: flagged %v", c.name, c.want, bad)
		}
		if bad := c.g.bad(c.name+" कितने का?", c.name+" ₹७७७ का है।"); len(bad) != 1 {
			t.Errorf("%s at ₹777: flagged %v", c.name, bad)
		}
	}
	if bad := pets.bad("डॉग बिस्कुट का रेट?", "डॉग बिस्कुट ₹४२० किलो।"); len(bad) != 1 {
		t.Errorf("dog biscuits at Pedigree's price: flagged %v", bad)
	}
}
