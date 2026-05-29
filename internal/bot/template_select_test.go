package bot

import (
	"io"
	"log/slog"
	"testing"

	"github.com/memaddev/wabot/internal/outbound"
)

func selectBot() *Bot {
	return &Bot{
		Name: "test",
		Templates: []Template{
			{Name: "services", Description: "when asked about prices", Type: "text", Response: "Haircut ₹299"},
			{Name: "bad", Description: "broken", Type: "buttons", Body: ""}, // invalid (no buttons)
		},
	}
}

func TestTemplateCatalog(t *testing.T) {
	cat := selectBot().templateCatalog()
	if cat == "" {
		t.Fatal("catalog should list described templates")
	}
	for _, want := range []string{"services", "when asked about prices"} {
		if !contains(cat, want) {
			t.Errorf("catalog missing %q:\n%s", want, cat)
		}
	}
}

func TestExpandTemplates(t *testing.T) {
	b := selectBot()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	in := []outbound.Message{
		outbound.Text("Sure!"),
		{Type: outbound.TypeTemplate, TemplateName: "services"}, // -> substituted with exact content
		{Type: outbound.TypeTemplate, TemplateName: "missing"},  // -> dropped
		{Type: outbound.TypeTemplate, TemplateName: "bad"},      // -> dropped (invalid)
	}
	out := b.expandTemplates(in, log)

	if len(out) != 2 {
		t.Fatalf("want 2 messages (text + expanded services), got %d", len(out))
	}
	if out[0].Type != outbound.TypeText {
		t.Errorf("first should be text, got %s", out[0].Type)
	}
	if out[1].Type != outbound.TypeText || out[1].Body != "Haircut ₹299" {
		t.Errorf("services should expand to its exact stored content, got %+v", out[1])
	}
	// no TypeTemplate placeholders should survive
	for _, m := range out {
		if m.Type == outbound.TypeTemplate {
			t.Error("a TypeTemplate placeholder leaked through (would fail at send)")
		}
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || indexOf(s, sub) >= 0)
}
func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
