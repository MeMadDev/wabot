package trial

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/memaddev/wabot/internal/scheduler"
)

func TestRequestClean(t *testing.T) {
	ok := Request{ShopName: "  Happy <b>Paws</b>\x00 ", City: "Noida\n", WhatsAppPhone: "+91 98200 12345", Note: "two\tcounters"}
	if err := ok.Clean(); err != nil {
		t.Fatal(err)
	}
	if ok.ShopName != "Happy Paws" || ok.City != "Noida" || ok.WhatsAppPhone != "919820012345" || ok.Note != "two counters" {
		t.Fatalf("cleaned = %+v", ok)
	}
	base := Request{ShopName: "Paws", City: "Noida", WhatsAppPhone: "9820012345"}
	for name, mutate := range map[string]func(*Request){
		"no shop name":     func(r *Request) { r.ShopName = " <> " },
		"long shop name":   func(r *Request) { r.ShopName = strings.Repeat("क", MaxShopNameRunes+1) },
		"no city":          func(r *Request) { r.City = "" },
		"long city":        func(r *Request) { r.City = strings.Repeat("a", MaxCityRunes+1) },
		"long note":        func(r *Request) { r.Note = strings.Repeat("a", MaxNoteRunes+1) },
		"landline":         func(r *Request) { r.WhatsAppPhone = "0112345678" },
		"starts with 5":    func(r *Request) { r.WhatsAppPhone = "5820012345" },
		"foreign number":   func(r *Request) { r.WhatsAppPhone = "+971501234567" },
		"not a number":     func(r *Request) { r.WhatsAppPhone = "call me" },
		"nine digit phone": func(r *Request) { r.WhatsAppPhone = "982001234" },
	} {
		r := base
		mutate(&r)
		if err := r.Clean(); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
	limit := Request{ShopName: strings.Repeat("क", MaxShopNameRunes), City: strings.Repeat("a", MaxCityRunes),
		Note: strings.Repeat("n", MaxNoteRunes), WhatsAppPhone: "9820012345"}
	if err := limit.Clean(); err != nil {
		t.Errorf("at the limits: %v", err)
	}
}

func TestCleanText(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"Happy Paws <b>Pet</b> Shop", "Happy Paws Pet Shop"},
		{"<script>alert(1)</script>", "alert(1)"},
		{"Paws <img src=x onerror=alert(1)", "Paws"},
		{"Paws <", "Paws"},
		{"<>", ""},
		{"5 < 6 and 7 > 3", "5 < 6 and 7 > 3"},
		{"we <3 pets", "we <3 pets"},
		{"a <\tb>", "a < b>"},
		{"<p>Line one</p>\n\n<p>Line   two</p>", "Line one Line two"},
		{"  spaced\r\n out\x00\x07 ", "spaced out"},
		{"हैप्पी पॉज़ 🐶🐾 पेट शॉप", "हैप्पी पॉज़ 🐶🐾 पेट शॉप"},
		{"👨‍👩‍👧 family <i>पालतू</i>", "👨‍👩‍👧 family पालतू"},
		{"a\u00a0\u00a0b", "a b"},
	} {
		if got := cleanText(c.in); got != c.want {
			t.Errorf("cleanText(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestEndsAtAndDays(t *testing.T) {
	// 23:30 UTC on the 10th is already the 11th in India.
	now := time.Date(2026, 12, 10, 23, 30, 0, 0, time.UTC)
	want := time.Date(2026, 12, 26, 23, 59, 59, 0, scheduler.IST)
	if got := EndsAt(now, 15); !got.Equal(want) {
		t.Errorf("EndsAt = %s, want %s", got, want)
	}
	for days, ok := range map[int]bool{0: false, -1: false, 1: true, 90: true, 91: false} {
		if ValidDays(days) != ok {
			t.Errorf("ValidDays(%d) = %v", days, !ok)
		}
	}
}
