package outbound

import (
	"strings"
	"testing"
)

func TestParseUnansweredNotify(t *testing.T) {
	cases := map[string]struct{ in, question, note string }{
		"both":          {`{"type":"notify","kind":"unanswered","question":"Is smoking allowed in rooms?","note":"Guest asks about smoking"}`, "Is smoking allowed in rooms?", "Guest asks about smoking"},
		"question only": {`{"type":"notify","kind":"unanswered","question":"Do you have parking?"}`, "Do you have parking?", "Do you have parking?"},
		"note only":     {`{"type":"notify","kind":"Unanswered","note":"Asks if pets are allowed"}`, "Asks if pets are allowed", "Asks if pets are allowed"},
	}
	for name, c := range cases {
		msgs, err := ParseMessages(`{"messages":[` + c.in + `]}`)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		m := msgs[0]
		if m.Kind != NotifyUnanswered || m.Question != c.question || m.Note != c.note {
			t.Errorf("%s: got kind=%q question=%q note=%q", name, m.Kind, m.Question, m.Note)
		}
		if err := m.Validate(); err != nil {
			t.Errorf("%s: validate: %v", name, err)
		}
	}
	// An empty unanswered notify is still invalid (nothing to record).
	msgs, _ := ParseMessages(`{"messages":[{"type":"notify","kind":"unanswered"}]}`)
	if msgs[0].Validate() == nil {
		t.Error("empty unanswered notify must fail validation")
	}
	// Other kinds never carry a question.
	msgs, _ = ParseMessages(`{"messages":[{"type":"notify","kind":"enquiry","question":"x","note":"Wants 2 sarees"}]}`)
	if msgs[0].Question != "" {
		t.Error("question is only for kind unanswered")
	}
}

func TestFormatInstructionsUnansweredContract(t *testing.T) {
	got := FormatInstructions()
	for _, frag := range []string{`"kind":"unanswered"`, "NEVER guess or invent", "check with the team", "INSTEAD of kind:\"enquiry\""} {
		if !strings.Contains(got, frag) {
			t.Errorf("FormatInstructions missing %q", frag)
		}
	}
}
