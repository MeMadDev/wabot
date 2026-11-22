package outbound

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// Live QA (Hotel Royal Orbit): every Hindi reply with buttons/list fell back
// because limits were checked in BYTES. These strings fit Meta's CHARACTER
// limits but are 2-3x over in bytes.
var (
	hindiButton = "डीलक्स रूम बुक करें"   // 19 chars, 52 bytes
	hindiCTA    = "कमरे और किराया देखें" // 20 chars, 55 bytes
	hindiRow    = "फैमिली सुइट (3-4 लोग)" // 21 chars
	hindiDesc   = strings.Repeat("क", MaxRowDesc)
	hinglishBtn = "Kal ka room ✅"
)

func TestValidate_CountsCharactersNotBytes(t *testing.T) {
	for _, s := range []string{hindiButton, hindiCTA} {
		if len(s) <= MaxButtonTitle {
			t.Fatalf("fixture %q must exceed the limit in bytes to reproduce the bug", s)
		}
	}
	btn := Message{Type: TypeButtons, BodyText: "आप कौन सा कमरा लेना चाहेंगे?", Buttons: []Button{
		{ID: "deluxe", Title: hindiButton}, {ID: "kal", Title: hinglishBtn}}}
	if err := btn.Validate(); err != nil {
		t.Errorf("Hindi button within 20 chars rejected: %v", err)
	}
	list := Message{Type: TypeList, BodyText: "हमारे कमरे", ListCTA: hindiCTA, Sections: []Section{{
		Title: "कमरे", Rows: []Row{{ID: "suite", Title: hindiRow, Description: hindiDesc}}}}}
	if err := list.Validate(); err != nil {
		t.Errorf("Hindi list within limits rejected: %v", err)
	}
	if err := Text(strings.Repeat("न", MaxTextBody)).Validate(); err != nil {
		t.Errorf("Hindi text body of exactly %d chars rejected: %v", MaxTextBody, err)
	}
	if err := Text(strings.Repeat("न", MaxTextBody+1)).Validate(); err == nil {
		t.Error("text body over the character limit must still fail")
	}
	if err := Image("https://x.com/a.jpg", strings.Repeat("न", MaxCaption)).Validate(); err != nil {
		t.Errorf("Hindi caption within limit rejected: %v", err)
	}
}

// The exact live errors: over-long labels must be repaired, never fail the reply.
func TestRepair_FixesLiveFallbackErrors(t *testing.T) {
	longBtn := "डीलक्स रूम अभी बुक करें प्लीज़" // 29 chars
	longCTA := "सभी कमरे और उनका किराया देखें"  // 29 chars
	msgs := []Message{
		{Type: TypeButtons, BodyText: "चुनें", Buttons: []Button{{ID: "a", Title: longBtn}, {ID: "b", Title: "Kal ke liye room book karna hai"}}},
		{Type: TypeList, BodyText: "कमरे", ListCTA: longCTA, Sections: []Section{{Title: "हमारे सभी कमरे और सुइट्स यहाँ", Rows: []Row{
			{ID: "r1", Title: "फैमिली सुइट — चार लोगों के लिए", Description: strings.Repeat("ब", MaxRowDesc+10)}}}}},
	}
	before := []error{msgs[0].Validate(), msgs[1].Validate()}
	if before[0] == nil || !strings.Contains(before[0].Error(), "buttons[0]: title must be 1-20 chars") {
		t.Fatalf("fixture should reproduce the live button error, got %v", before[0])
	}
	if before[1] == nil || !strings.Contains(before[1].Error(), "list: cta must be 1-20 chars") {
		t.Fatalf("fixture should reproduce the live list error, got %v", before[1])
	}
	Repair(msgs)
	for i, m := range msgs {
		if err := m.Validate(); err != nil {
			t.Errorf("messages[%d] still invalid after Repair: %v", i, err)
		}
	}
	for _, s := range []string{msgs[0].Buttons[0].Title, msgs[0].Buttons[1].Title, msgs[1].ListCTA, msgs[1].Sections[0].Rows[0].Title} {
		if !utf8.ValidString(s) {
			t.Errorf("repair split a rune: %q", s)
		}
		if !strings.HasSuffix(s, "…") {
			t.Errorf("clipped label should end in an ellipsis: %q", s)
		}
	}
	if n := utf8.RuneCountInString(msgs[0].Buttons[0].Title); n > MaxButtonTitle || n < MaxButtonTitle-2 {
		t.Errorf("button clipped to %d chars, want ~%d", n, MaxButtonTitle)
	}
}

// Repair leaves structural errors for the correction loop and good labels alone.
func TestRepair_KeepsStructuralErrorsAndShortLabels(t *testing.T) {
	msgs := []Message{
		{Type: TypeButtons, BodyText: "pick", Buttons: []Button{{ID: "a", Title: "A"}, {ID: "a", Title: "B"}}},
		{Type: TypeButtons, BodyText: "pick", Buttons: []Button{{ID: "a", Title: "  "}}},
		{Type: TypeText, Body: strings.Repeat("x", MaxTextBody+5)},
	}
	Repair(msgs)
	for i, m := range msgs {
		if m.Validate() == nil {
			t.Errorf("messages[%d]: a structural error must still fail validation", i)
		}
	}
	ok := []Message{{Type: TypeButtons, BodyText: "pick", Buttons: []Button{{ID: "a", Title: hindiButton}}}}
	Repair(ok)
	if ok[0].Buttons[0].Title != hindiButton {
		t.Errorf("a label within the limit must be untouched, got %q", ok[0].Buttons[0].Title)
	}
}

func TestClip(t *testing.T) {
	cases := []struct {
		in   string
		max  int
		want string
	}{
		{"hello", 10, "hello"},
		{"hello world", 6, "hello…"},
		{"कमरा बुक करें", 5, "कमरा…"},
		{"ab", 1, "a"},
		{"abc", 0, ""},
	}
	for _, c := range cases {
		if got := Clip(c.in, c.max); got != c.want {
			t.Errorf("Clip(%q,%d) = %q, want %q", c.in, c.max, got, c.want)
		}
	}
}

func TestParseMessages_ComplaintKind(t *testing.T) {
	msgs, err := ParseMessages(`{"messages":[{"type":"notify","kind":"Complaint","intent":"none","note":"AC broken in room 204, wants a refund"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	if msgs[0].Kind != NotifyComplaint {
		t.Errorf("kind = %q, want complaint", msgs[0].Kind)
	}
	if err := msgs[0].Validate(); err != nil {
		t.Errorf("complaint notify should validate: %v", err)
	}
}

func TestFormatInstructions_LimitsInCharactersAndComplaint(t *testing.T) {
	fi := FormatInstructions()
	for _, want := range []string{"CHARACTERS", "title <= 20 characters", `"kind":"complaint"`} {
		if !strings.Contains(fi, want) {
			t.Errorf("format instructions missing %q", want)
		}
	}
}
