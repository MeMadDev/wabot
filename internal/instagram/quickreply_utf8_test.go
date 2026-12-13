package instagram

import (
	"testing"
	"unicode/utf8"

	"github.com/memaddev/wabot/internal/outbound"
)

// Instagram caps quick-reply titles at 20 characters, not bytes: a Hindi title
// keeps 20 characters (it would keep only 6 under a byte cap) and never splits one.
func TestQuickReplyTitleCapsCharacters(t *testing.T) {
	hindi := "अभी ऑर्डर करें और पाएं छूट" // 26 characters, 72 bytes
	msg := outbound.Message{Type: outbound.TypeButtons, BodyText: "pick", Buttons: []outbound.Button{
		{ID: "a", Title: hindi},
		{ID: "b", Title: "Book a grooming slot now"},
		{ID: "c", Title: "नमस्ते"},
	}}
	qrs := mapToIGMessage(msg).QuickReplies
	if len(qrs) != 3 {
		t.Fatalf("quick replies = %+v", qrs)
	}
	for _, q := range qrs {
		if !utf8.ValidString(q.Title) || utf8.RuneCountInString(q.Title) > quickReplyTitleMax {
			t.Fatalf("title %q: %d characters or invalid UTF-8", q.Title, utf8.RuneCountInString(q.Title))
		}
	}
	if got, want := qrs[0].Title, outbound.Clip(hindi, quickReplyTitleMax); got != want || utf8.RuneCountInString(got) < 15 {
		t.Fatalf("Hindi title = %q (%d chars), want %q", got, utf8.RuneCountInString(got), want)
	}
	if got := qrs[1].Title; got != "Book a grooming…" {
		t.Fatalf("ASCII title = %q", got)
	}
	if got := qrs[2].Title; got != "नमस्ते" {
		t.Fatalf("short title changed: %q", got)
	}
}
