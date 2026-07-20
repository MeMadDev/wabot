package outbound

import (
	"strings"
	"testing"
)

func TestParseMessagesValid(t *testing.T) {
	in := `{"messages":[
		{"type":"text","body":"Hi there!"},
		{"type":"image","image_link":"https://x.com/a.jpg","image_caption":"nice"},
		{"type":"buttons","body_text":"Pick one","buttons":[{"id":"a","title":"A"},{"id":"b","title":"B"}]}
	]}`
	msgs, err := ParseMessages(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 3 {
		t.Fatalf("want 3 messages, got %d", len(msgs))
	}
	if msgs[0].Type != TypeText || msgs[1].Type != TypeImage || msgs[2].Type != TypeButtons {
		t.Errorf("unexpected types: %+v", msgs)
	}
	for i, m := range msgs {
		if err := m.Validate(); err != nil {
			t.Errorf("message[%d] invalid: %v", i, err)
		}
	}
}

func TestParseMessagesCodeFence(t *testing.T) {
	in := "```json\n{\"messages\":[{\"type\":\"text\",\"body\":\"hi\"}]}\n```"
	msgs, err := ParseMessages(in)
	if err != nil {
		t.Fatalf("should tolerate code fences: %v", err)
	}
	if len(msgs) != 1 || msgs[0].Body != "hi" {
		t.Errorf("unexpected parse: %+v", msgs)
	}
}

func TestParseNotifyIntent(t *testing.T) {
	// Canonical values pass through; creative/junk values degrade to "" (never
	// an error — intent is advisory metadata, not worth failing the reply).
	cases := map[string]string{
		"high":      "high",
		"Medium":    "medium",
		" LOW ":     "low",
		"none":      "none",
		"":          "",
		"very high": "",
		"hot":       "",
	}
	for raw, want := range cases {
		in := `{"messages":[{"type":"notify","kind":"enquiry","intent":"` + raw + `","note":"Asking bulk price for wedding cards"}]}`
		msgs, err := ParseMessages(in)
		if err != nil {
			t.Fatalf("intent %q: %v", raw, err)
		}
		if msgs[0].Intent != want {
			t.Errorf("intent %q: want %q, got %q", raw, want, msgs[0].Intent)
		}
		if err := msgs[0].Validate(); err != nil {
			t.Errorf("intent %q: normalised message should validate: %v", raw, err)
		}
	}
}

// TestFormatInstructionsIntentRubric pins the founder-locked intent rubric that
// feeds every bot's system prompt: the high/medium boundary is "price ask PLUS a
// second signal", and the four worked examples must ship verbatim. A drift here
// silently reclassifies every lead in the staff inbox.
func TestFormatInstructionsIntentRubric(t *testing.T) {
	got := FormatInstructions()

	wantFragments := []string{
		// wire contract: the four canonical values, unchanged
		`"intent":"none"|"low"|"medium"|"high"`,
		// the high/medium boundary
		`asked a price PLUS any second signal`,
		`"medium" = a bare price/availability ask about one SPECIFIC item, nothing more`,
		// the four examples (the high example wraps across lines; assert its tail)
		`"Price of the red saree?" → medium`,
		`by Friday" → high`,
		`"What do you sell?" → low`,
		`"My order arrived damaged" → none`,
	}
	for _, frag := range wantFragments {
		if !strings.Contains(got, frag) {
			t.Errorf("FormatInstructions missing %q", frag)
		}
	}
}

func TestParseMessagesErrors(t *testing.T) {
	cases := map[string]string{
		"not json":      "hello world",
		"empty batch":   `{"messages":[]}`,
		"unknown type":  `{"messages":[{"type":"carousel"}]}`,
		"missing array": `{"foo":"bar"}`,
	}
	for name, in := range cases {
		if _, err := ParseMessages(in); err == nil {
			t.Errorf("%s: expected error, got nil", name)
		}
	}
}
