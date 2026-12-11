package bot

import (
	"context"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/scrape"
)

// MODE_SEPARATION_PLAN §5: generating or improving a bot in Pets mode names the
// pet shop type in the one LLM call it already makes; Products mode adds nothing.
func TestBusinessTypeHintInGeneration(t *testing.T) {
	const cfgJSON = `{"name":"Paws","system_prompt":"You are Paws.","templates":[]}`
	site := &scrape.Result{URL: "https://example.com", Title: "Paws", Text: "dog food"}
	for _, c := range []struct {
		vertical string
		pet      bool
	}{{VerticalPetShop, true}, {VerticalNone, false}} {
		gen := &scriptedProvider{responses: []string{cfgJSON}}
		if _, err := GenerateBotConfig(context.Background(), gen, site, c.vertical); err != nil {
			t.Fatal(err)
		}
		imp := &scriptedProvider{responses: []string{cfgJSON}}
		if _, err := ImprovePrompt(context.Background(), imp, ImproveInput{DraftPrompt: "we sell dog food", Vertical: c.vertical}); err != nil {
			t.Fatal(err)
		}
		for name, p := range map[string]*scriptedProvider{"generate": gen, "improve": imp} {
			if p.calls != 1 {
				t.Errorf("%s %q: %d LLM calls, want 1", name, c.vertical, p.calls)
			}
			if got := strings.HasPrefix(p.users[0], "BUSINESS TYPE: pet shop\n"); got != c.pet {
				t.Errorf("%s %q: pet hint = %v, want %v (message %q)", name, c.vertical, got, c.pet, p.users[0])
			}
		}
	}
}
