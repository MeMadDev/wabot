package outbound

import (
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
