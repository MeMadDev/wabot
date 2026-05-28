package outbound

import "testing"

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
