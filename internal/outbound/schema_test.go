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
		`"My order arrived damaged" / "AC not working, I want a refund" → complaint`,
	}
	for _, frag := range wantFragments {
		if !strings.Contains(got, frag) {
			t.Errorf("FormatInstructions missing %q", frag)
		}
	}
}

// TestFormatInstructionsEmissionGuidance pins the WHEN-to-emit-a-notify guidance
// (ticket 2f4aa5f0). An enquiry must fire on EITHER a buying/booking signal (QA found
// textbook leads like "can I get 2 delivered to Andheri?" were silently dropped) OR a
// needs-a-human problem (a complaint/order issue must still reach staff — that is the
// intent:"none" tier, which means "no buying signal", never "suppress"). Pure browse /
// thank-you chitchat must NOT over-emit. Drift either way re-opens a hole: leads vanish
// from the hot-leads funnel, or complaints vanish from the inbox.
func TestFormatInstructionsEmissionGuidance(t *testing.T) {
	got := FormatInstructions()

	wantFragments := []string{
		// condition 1: buying/booking signal triggers
		`a price/availability ask on a specific item`,
		`a booking/slot request`,
		`"can I get / do you have / can you deliver / is X available"`,
		// condition 2: needs-a-human emits an enquiry (an unhappy customer is its own
		// kind:"complaint" — still notified, never silent), but an
		// unanswered question only when it is about THIS business's own catalogue
		// (an off-topic curiosity question the bot can't answer must NOT over-fire)
		`(late/damaged/wrong order, poor service`,
		`ABOUT this business's own products/services/orders`,
		`{"type":"notify","kind":"complaint","intent":"none"`,
		// emit BOTH the reply and the notify in the same turn
		`Emit it EVEN WHEN you`,
		`put your normal reply AND the notify`,
		// don't over-emit on browse/chitchat with no signal and no problem, nor on
		// off-topic / curiosity questions the bot merely deflected
		`"what do you sell?", "your timings?"`,
		`off-topic / general-knowledge / curiosity question`,
		`EVEN IF you could not answer it`,
	}
	for _, frag := range wantFragments {
		if !strings.Contains(got, frag) {
			t.Errorf("FormatInstructions missing emission fragment %q", frag)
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
