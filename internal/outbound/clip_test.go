package outbound

import (
	"strings"
	"testing"
	"unicode"
)

// Two long titles that clip to the same "Deluxe Room Tonight…" must come out
// distinct (Meta rejects duplicate reply-button titles) and the message valid.
func TestRepair_DedupesClippedButtonTitles(t *testing.T) {
	msgs := []Message{{Type: TypeButtons, BodyText: "Which room?", Buttons: []Button{
		{ID: "a", Title: "Deluxe Room Tonight with breakfast"},
		{ID: "b", Title: "Deluxe Room Tonight without breakfast"},
		{ID: "c", Title: "deluxe room tonight with BREAKFAST"},
	}}}
	Repair(msgs)
	if err := msgs[0].Validate(); err != nil {
		t.Fatalf("still invalid after Repair: %v (%+v)", err, msgs[0].Buttons)
	}
	seen := map[string]bool{}
	for _, b := range msgs[0].Buttons {
		k := strings.ToLower(strings.TrimSpace(b.Title))
		if seen[k] {
			t.Errorf("duplicate title %q", b.Title)
		}
		seen[k] = true
		if runeLen(b.Title) > MaxButtonTitle {
			t.Errorf("title %q over the limit", b.Title)
		}
	}
}

func TestRepair_DedupesRowTitlesAcrossSections(t *testing.T) {
	msgs := []Message{{Type: TypeList, BodyText: "Pick", ListCTA: "Rooms", Sections: []Section{
		{Title: "A", Rows: []Row{{ID: "1", Title: "Family Suite Sea View Premium"}}},
		{Title: "B", Rows: []Row{{ID: "2", Title: "Family Suite Sea View Premium Plus"}, {ID: "3", Title: " family suite sea view premium "}}},
	}}}
	Repair(msgs)
	if err := msgs[0].Validate(); err != nil {
		t.Fatalf("still invalid after Repair: %v", err)
	}
}

func TestValidate_RejectsDuplicateTitles(t *testing.T) {
	btn := Message{Type: TypeButtons, BodyText: "x", Buttons: []Button{{ID: "a", Title: "Yes"}, {ID: "b", Title: " yes"}}}
	if err := btn.Validate(); err == nil || !strings.Contains(err.Error(), "duplicate title") {
		t.Errorf("duplicate button titles must fail validation, got %v", err)
	}
	list := Message{Type: TypeList, BodyText: "x", ListCTA: "Go", Sections: []Section{{Rows: []Row{{ID: "1", Title: "Kurta"}, {ID: "2", Title: "KURTA"}}}}}
	if err := list.Validate(); err == nil || !strings.Contains(err.Error(), "duplicate row title") {
		t.Errorf("duplicate row titles must fail validation, got %v", err)
	}
}

func TestClip_PrefersWordBoundary(t *testing.T) {
	// 20-char limit: the last space keeps "Deluxe Suite" (12 = 60%).
	if got := Clip("Deluxe Suite Tonightwithbreakfast", 20); got != "Deluxe Suite…" {
		t.Errorf("got %q", got)
	}
	if got := Clip("Deluxe Room Tonight with breakfast", 20); got != "Deluxe Room Tonight…" {
		t.Errorf("got %q", got)
	}
	// The last space is too early (keeps <60%) — cut mid-word instead.
	if got := Clip("Hi Supercalifragilisticexpialidocious", 12); got != "Hi Supercal…" {
		t.Errorf("got %q", got)
	}
}

func TestClip_NeverSplitsGraphemes(t *testing.T) {
	family := "👨‍👩‍👧‍👦" // 7 runes joined by ZWJ
	bed := "🛏️"         // bed + VS16
	cases := []struct {
		in  string
		max int
	}{
		{"Room " + family + " big", 8},
		{"Room " + family + " big", 10},
		{"Book " + bed + " now please", 7},
		{"Abcdef" + bed + "ghij", 8},
		{"कमरा बुक करें अभी", 13},
		{"करें", 3},
		{"करें", 2},
		{"क्षत्रिय", 4}, {"क्षत्रिय", 5},
	}
	for _, c := range cases {
		got := Clip(c.in, c.max)
		if runeLen(got) > c.max {
			t.Errorf("Clip(%q,%d) = %q is over the limit", c.in, c.max, got)
		}
		body := []rune(strings.TrimSuffix(got, "…"))
		if len(body) == 0 {
			continue
		}
		last := body[len(body)-1]
		next := []rune(c.in)[len(body)]
		if last == zwj || next == zwj || unicode.In(next, unicode.Mn, unicode.Mc) || isVariationSelector(next) || isVirama(last) {
			t.Errorf("Clip(%q,%d) = %q splits a grapheme (next rune %U)", c.in, c.max, got, next)
		}
	}
	if got := Clip("Room "+family+" big", 10); got != "Room…" {
		t.Errorf("a family emoji that doesn't fit must be dropped whole, got %q", got)
	}
	if got := Clip("करें", 3); got != "क…" {
		t.Errorf("must not cut before the matra, got %q", got)
	}
}
