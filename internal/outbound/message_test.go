package outbound

import (
	"errors"
	"strings"
	"testing"
)

func TestValidate(t *testing.T) {
	long := strings.Repeat("x", MaxTextBody+1)
	cases := []struct {
		name string
		msg  Message
		ok   bool
	}{
		{"text ok", Text("hello"), true},
		{"text empty", Text("   "), false},
		{"text too long", Text(long), false},
		{"image https", Image("https://x.com/a.jpg", "cap"), true},
		{"image http rejected", Image("http://x.com/a.jpg", ""), false},
		{"image no scheme", Image("x.com/a.jpg", ""), false},
		{"document https+filename", Document("https://x.com/a.pdf", "menu.pdf", ""), true},
		{"document with caption", Document("https://x.com/a.pdf", "menu.pdf", "cap"), true},
		{"document by media id", Message{Type: TypeDocument, DocumentID: "123", DocumentFilename: "menu.pdf"}, true},
		{"document http rejected", Document("http://x.com/a.pdf", "menu.pdf", ""), false},
		{"document no filename", Document("https://x.com/a.pdf", "  ", ""), false},
		{"document filename too long", Document("https://x.com/a.pdf", strings.Repeat("x", MaxDocFilename+1), ""), false},
		{"document caption too long", Document("https://x.com/a.pdf", "menu.pdf", strings.Repeat("x", MaxCaption+1)), false},
		{"buttons ok", Message{Type: TypeButtons, BodyText: "pick", Buttons: []Button{{ID: "a", Title: "A"}}}, true},
		{"buttons too many", Message{Type: TypeButtons, BodyText: "pick", Buttons: []Button{{ID: "a", Title: "A"}, {ID: "b", Title: "B"}, {ID: "c", Title: "C"}, {ID: "d", Title: "D"}}}, false},
		{"buttons dup id", Message{Type: TypeButtons, BodyText: "pick", Buttons: []Button{{ID: "a", Title: "A"}, {ID: "a", Title: "B"}}}, false},
		{"button title too long", Message{Type: TypeButtons, BodyText: "pick", Buttons: []Button{{ID: "a", Title: strings.Repeat("x", MaxButtonTitle+1)}}}, false},
		{"list ok", Message{Type: TypeList, BodyText: "menu", ListCTA: "View", Sections: []Section{{Title: "S", Rows: []Row{{ID: "1", Title: "One"}}}}}, true},
		{"list no rows", Message{Type: TypeList, BodyText: "menu", ListCTA: "View", Sections: []Section{{Title: "S"}}}, false},
		{"unknown type", Message{Type: "carousel", Body: "x"}, false},
	}
	for _, c := range cases {
		err := c.msg.Validate()
		if (err == nil) != c.ok {
			t.Errorf("%s: Validate() err=%v, wantOK=%v", c.name, err, c.ok)
		}
	}
}

func TestListRowCap(t *testing.T) {
	rows := make([]Row, MaxListRows+1)
	for i := range rows {
		rows[i] = Row{ID: string(rune('a' + i)), Title: "r"}
	}
	m := Message{Type: TypeList, BodyText: "b", ListCTA: "go", Sections: []Section{{Rows: rows}}}
	if err := m.Validate(); err == nil {
		t.Errorf("expected error for %d rows", len(rows))
	}
}

func TestBuildPayloadDocument(t *testing.T) {
	// Send-by-link: the payload nests link + filename (+ caption) under "document".
	p, err := Document("https://x.com/menu.pdf", "menu.pdf", "hi").BuildPayload("123")
	if err != nil {
		t.Fatal(err)
	}
	if p["type"] != "document" {
		t.Fatalf("type = %v, want document", p["type"])
	}
	doc, _ := p["document"].(map[string]any)
	if doc["link"] != "https://x.com/menu.pdf" {
		t.Errorf("link = %v, want the https url", doc["link"])
	}
	if doc["filename"] != "menu.pdf" {
		t.Errorf("filename = %v, want menu.pdf", doc["filename"])
	}
	if doc["caption"] != "hi" {
		t.Errorf("caption = %v, want hi", doc["caption"])
	}
	if _, hasID := doc["id"]; hasID {
		t.Errorf("link send must not carry a media id: %v", doc)
	}

	// Send-by-id: no link, id present.
	p2, err := Message{Type: TypeDocument, DocumentID: "media-1", DocumentFilename: "a.pdf"}.BuildPayload("123")
	if err != nil {
		t.Fatal(err)
	}
	doc2, _ := p2["document"].(map[string]any)
	if doc2["id"] != "media-1" {
		t.Errorf("id = %v, want media-1", doc2["id"])
	}
	if _, hasLink := doc2["link"]; hasLink {
		t.Errorf("id send must not carry a link: %v", doc2)
	}
}

func TestBuildPayloadText(t *testing.T) {
	p, err := Text("hi").BuildPayload("123")
	if err != nil {
		t.Fatal(err)
	}
	if p["type"] != "text" || p["to"] != "123" {
		t.Errorf("unexpected payload: %v", p)
	}
	txt, _ := p["text"].(map[string]any)
	if txt["body"] != "hi" || txt["preview_url"] != true {
		t.Errorf("unexpected text payload: %v", txt)
	}
}

// Platform-reserved ids (pet consent buttons) can't come from an owner template,
// the AI or staff: Validate — and BuildPayload, the single send choke point —
// refuses them in buttons and list rows, in any case. Only a PlatformButtons
// message gets through, and only within the WhatsApp limits.
func TestReservedIDs(t *testing.T) {
	for _, m := range []Message{
		{Type: TypeButtons, BodyText: "Remind you?", Buttons: []Button{{ID: "pet:remind:yes", Title: "Yes"}}},
		{Type: TypeButtons, BodyText: "Remind you?", Buttons: []Button{{ID: " PET:remind:yes", Title: "Yes"}}},
		{Type: TypeList, BodyText: "Pick", ListCTA: "Open", Sections: []Section{{Rows: []Row{{ID: "pet:remind:no", Title: "No"}}}}},
	} {
		if err := m.Validate(); !errors.Is(err, ErrReservedID) {
			t.Errorf("%+v: Validate = %v, want ErrReservedID", m, err)
		}
		if _, err := m.BuildPayload("919820012345"); !errors.Is(err, ErrReservedID) {
			t.Errorf("%+v: BuildPayload = %v, want ErrReservedID", m, err)
		}
		if err := m.ValidateLimits(); err != nil {
			t.Errorf("%+v: ValidateLimits = %v", m, err)
		}
	}
	// An LLM reply is parsed from JSON: it can't set the platform flag.
	parsed, err := ParseMessages(`{"messages":[{"type":"buttons","body_text":"Remind you?","buttons":[{"id":"pet:remind:yes","title":"Yes"}]}]}`)
	if err != nil || len(parsed) != 1 {
		t.Fatalf("parse: %v %+v", err, parsed)
	}
	if _, err := parsed[0].BuildPayload("919820012345"); !errors.Is(err, ErrReservedID) {
		t.Fatalf("parsed LLM message: BuildPayload = %v, want ErrReservedID", err)
	}

	pm := PlatformButtons("Remind you?", Button{ID: "pet:remind:yes", Title: "Yes"})
	if _, err := pm.BuildPayload("919820012345"); err != nil {
		t.Fatalf("platform message refused: %v", err)
	}
	if !errors.Is(pm.Validate(), ErrReservedID) {
		t.Fatal("Validate must stay strict even for a platform message")
	}
	tooLong := PlatformButtons("x", Button{ID: "pet:a", Title: strings.Repeat("t", MaxButtonTitle+1)})
	if _, err := tooLong.BuildPayload("919820012345"); err == nil {
		t.Fatal("platform message skipped the WhatsApp limits")
	}
	ok := Message{Type: TypeButtons, BodyText: "Hi", Buttons: []Button{{ID: "petfood", Title: "Pet food"}}}
	if err := ok.Validate(); err != nil {
		t.Fatalf("an ordinary id was refused: %v", err)
	}
}
