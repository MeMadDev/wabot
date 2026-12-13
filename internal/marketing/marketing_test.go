package marketing

import (
	"os"
	"strings"
	"testing"
)

func TestNormalizePhone(t *testing.T) {
	cases := []struct{ in, want string }{
		{"98765 43210", "919876543210"},       // bare Indian mobile → +91
		{"9876543210", "919876543210"},        // bare, no spaces
		{"098765 43210", "919876543210"},      // 0 + 10-digit local
		{"+91 98765 43210", "919876543210"},   // already international
		{"91-98765-43210", "919876543210"},    // 91 + dashes
		{"+91 0 98765 43210", "919876543210"}, // trunk 0 after the country code
		{"0091 098765 43210", "919876543210"}, // 00 + 91 + trunk 0
		{"00971501234567", "971501234567"},    // 00 intl access code stripped
		{"971501234567", "971501234567"},      // foreign number kept as-is
		{"  (987) 654-3210 ", "919876543210"}, // punctuation + spaces
		{"123", ""},                           // too short
		{"", ""},                              // empty
		{"12345678901234567", ""},             // too long
	}
	for _, c := range cases {
		if got := NormalizePhone(c.in); got != c.want {
			t.Errorf("NormalizePhone(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestCleanContactSkipsInvalidPhone(t *testing.T) {
	if _, ok := CleanContact(Contact{Phone: "abc"}); ok {
		t.Error("CleanContact accepted an invalid phone")
	}
	c, ok := CleanContact(Contact{Phone: "9876543210", Name: "  Priya  ", OptInStatus: "garbage"})
	if !ok {
		t.Fatal("CleanContact rejected a valid phone")
	}
	if c.Phone != "919876543210" {
		t.Errorf("phone not normalized: %q", c.Phone)
	}
	if c.Name != "Priya" {
		t.Errorf("name not trimmed: %q", c.Name)
	}
	if c.OptInStatus != OptInUnknown {
		t.Errorf("invalid opt-in not defaulted to unknown: %q", c.OptInStatus)
	}
}

func TestReadContactsCSV(t *testing.T) {
	in := `Name,Phone,first_name,order_id
Priya,9876543210,Priya,A100
Ravi,+91 90000 00001,Ravi,
,8000000002,Anon,B200
BadRow,12,X,Y
Dup,9876543210,PriyaUpdated,A999
`
	p, err := ReadContactsCSV(strings.NewReader(in), SourceImport, OptedIn)
	contacts, warnings := p.Contacts, p.Skips
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// 3 unique valid phones (Priya/Dup collapse), 1 warning for the "12" bad row.
	if len(contacts) != 3 {
		t.Fatalf("got %d contacts, want 3 (got: %+v)", len(contacts), contacts)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "row 5") {
		t.Errorf("expected 1 warning about row 5, got %v", warnings)
	}
	// Dedupe: later "Dup" row wins for 919876543210.
	var priya *Contact
	for i := range contacts {
		if contacts[i].Phone == "919876543210" {
			priya = &contacts[i]
		}
	}
	if priya == nil {
		t.Fatal("normalized 919876543210 missing")
	}
	if priya.Name != "Dup" {
		t.Errorf("dedupe did not keep the last row: name=%q", priya.Name)
	}
	if priya.Attributes["first_name"] != "PriyaUpdated" || priya.Attributes["order_id"] != "A999" {
		t.Errorf("attributes not mapped: %+v", priya.Attributes)
	}
	// defaultStatus applied; phone column excluded from attributes.
	if priya.OptInStatus != OptedIn {
		t.Errorf("default opt-in not applied: %q", priya.OptInStatus)
	}
	if _, leaked := priya.Attributes["Phone"]; leaked {
		t.Error("phone column leaked into attributes")
	}
}

func TestReadContactsCSV_NoPhoneColumn(t *testing.T) {
	_, err := ReadContactsCSV(strings.NewReader("name,email\nA,a@x.com\n"), SourceImport, OptInUnknown)
	if err == nil {
		t.Fatal("expected an error when no phone column is present")
	}
}

// TestSampleContactsCSVFile pins the downloadable sample (web/public/samples/
// contacts-sample.csv — the "Download sample CSV" link next to both Import
// buttons) to what ReadContactsCSV actually accepts. If the parser's column
// contract changes, this fails and the sample must be updated with it.
func TestSampleContactsCSVFile(t *testing.T) {
	f, err := os.Open("../../web/public/samples/contacts-sample.csv")
	if err != nil {
		t.Fatalf("sample CSV missing: %v", err)
	}
	defer f.Close()

	p, err := ReadContactsCSV(f, SourceImport, OptedIn)
	contacts, warnings := p.Contacts, append(p.Notices, p.Skips...)
	if err != nil {
		t.Fatalf("sample must parse cleanly: %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("sample must have zero warnings, got: %v", warnings)
	}
	if len(contacts) != 3 {
		t.Fatalf("contacts = %d, want 3", len(contacts))
	}
	// Every phone format in the sample normalizes to full international form.
	wantPhones := []string{"919876543210", "919123456789", "919812345670"}
	for i, c := range contacts {
		if c.Phone != wantPhones[i] {
			t.Errorf("row %d phone = %q, want %q", i, c.Phone, wantPhones[i])
		}
		if c.Name == "" {
			t.Errorf("row %d name empty", i)
		}
	}
	// Extra columns become attributes (template variables).
	if contacts[0].Attributes["city"] != "Jaipur" || contacts[0].Attributes["last order"] != "Cotton kurta" {
		t.Errorf("attributes not captured: %v", contacts[0].Attributes)
	}
}
