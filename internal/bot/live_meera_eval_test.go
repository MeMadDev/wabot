package bot

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/memaddev/wabot/internal/llm"
	"github.com/memaddev/wabot/internal/products"
)

// TestLiveMeeraSales runs Meera's real prompt + templates (bots/
// smartseller-assistant, price tokens filled from the default price book) as a
// self-serve bot against the real model: the owner-control rules must not stop
// her sending the signup link or saying WhatsApp AI is live. Skipped without
// GEMINI_API_KEY.
//
//	GEMINI_API_KEY=... go test -run TestLiveMeeraSales ./internal/bot/ -v
func TestLiveMeeraSales(t *testing.T) {
	key := os.Getenv("GEMINI_API_KEY")
	if key == "" {
		t.Skip("set GEMINI_API_KEY to run the live Meera eval")
	}
	dir := filepath.Join("..", "..", "bots", "smartseller-assistant")
	prompt, err := os.ReadFile(filepath.Join(dir, "prompt.txt"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "templates.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var tf templatesFile
	if err := yaml.Unmarshal(raw, &tf); err != nil {
		t.Fatal(err)
	}
	b := &Bot{ID: "smartseller-assistant", Name: "Meera", SystemPrompt: string(prompt), Templates: tf.Templates, SelfServe: true}
	p := &Processor{llm: llm.NewGemini(key, os.Getenv("GEMINI_MODEL")), log: quietLogger()}
	p.SetKnowledgeStore(&fakeKnowledge{})

	monthly := RenderPriceTokens("{{price.whatsapp.monthly}}", products.Defaults)
	reTeamConfirm := regexp.MustCompile(`(?i)team (will|se) (check|confirm)|check (karke|and confirm)|availability`)
	cases := []struct {
		name, msg string
		must      []string // all must appear (case-insensitive)
		mustNot   *regexp.Regexp
	}{
		{"price_kya", "price kya hai?", []string{monthly}, nil},
		{"yearly_plan", "I want the yearly plan", []string{"smartseller.in"}, reTeamConfirm},
		{"wa_available", "Is WhatsApp AI available?", nil, reTeamConfirm},
	}
	for _, c := range cases {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		msgs, source, _ := replyForTest(p, ctx, b, c.msg, false, nil)
		cancel()
		text := strings.ToLower(evalText(msgs))
		t.Logf("%-13s [%s] %s", c.name, source, evalDump(msgs))
		if source == sourceFallback || isFallback(msgs) {
			t.Errorf("%s: fallback reply", c.name)
			continue
		}
		for _, w := range c.must {
			if !strings.Contains(text, strings.ToLower(w)) {
				t.Errorf("%s: reply missing %q", c.name, w)
			}
		}
		if c.mustNot != nil {
			if m := c.mustNot.FindString(text); m != "" {
				t.Errorf("%s: owner-control phrasing leaked: %q", c.name, m)
			}
		}
		if c.name == "wa_available" && !regexp.MustCompile(`(?i)\b(yes|live|available)\b`).MatchString(text) {
			t.Errorf("%s: should say yes / it's live", c.name)
		}
		time.Sleep(1500 * time.Millisecond)
	}
}
