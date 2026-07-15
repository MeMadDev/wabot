package bot

import (
	"context"
	"strings"
	"testing"
)

// TestImprovePrompt exercises both modes with a scripted (no-live-LLM) provider:
// invalid templates are dropped, the summary is parsed, and config mode never
// returns templates even when the model emits some.
func TestImprovePrompt(t *testing.T) {
	// One valid text template + one invalid buttons template (4 buttons > max 3).
	setupJSON := `{
	  "system_prompt": "You are Bloom — the WhatsApp assistant for Bloom Florist.",
	  "templates": [
	    {"name":"greeting","type":"text","response":"Hi! Welcome to Bloom 🌸","description":"greet"},
	    {"name":"bad","type":"buttons","body":"pick","description":"too many",
	     "buttons":[{"id":"a","title":"A"},{"id":"b","title":"B"},{"id":"c","title":"C"},{"id":"d","title":"D"}]}
	  ],
	  "summary": ["Gave the bot a clear persona", "Added ground rules", "  "]
	}`
	// Config mode: the model returns a template, but the endpoint must drop it.
	configJSON := `{
	  "system_prompt": "Updated prompt with a 7-day refund policy section.",
	  "templates": [{"name":"greeting","type":"text","response":"Hi","description":"greet"}],
	  "summary": ["Added a 7-day refund policy"]
	}`

	cases := []struct {
		name          string
		in            ImproveInput
		raw           string
		wantTemplates int
		wantPromptSub string
		wantSummary   int
	}{
		{
			name:          "setup reframe drops invalid template",
			in:            ImproveInput{DraftPrompt: "i sell flowers, be friendly"},
			raw:           setupJSON,
			wantTemplates: 1, // "bad" (4 buttons) dropped, "greeting" kept
			wantPromptSub: "Bloom",
			wantSummary:   2, // blank bullet trimmed out
		},
		{
			name:          "config edit returns no templates",
			in:            ImproveInput{DraftPrompt: "You are a bot.", ChangeRequest: "add a refund policy"},
			raw:           configJSON,
			wantTemplates: 0, // forced empty in config mode
			wantPromptSub: "refund",
			wantSummary:   1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := &scriptedProvider{responses: []string{tc.raw}}
			res, err := ImprovePrompt(context.Background(), p, tc.in)
			if err != nil {
				t.Fatalf("ImprovePrompt: %v", err)
			}
			if len(res.SuggestedTemplates) != tc.wantTemplates {
				t.Errorf("templates = %d, want %d (%+v)", len(res.SuggestedTemplates), tc.wantTemplates, res.SuggestedTemplates)
			}
			if !strings.Contains(res.ImprovedPrompt, tc.wantPromptSub) {
				t.Errorf("improved_prompt %q missing %q", res.ImprovedPrompt, tc.wantPromptSub)
			}
			if len(res.Summary) != tc.wantSummary {
				t.Errorf("summary = %d, want %d (%+v)", len(res.Summary), tc.wantSummary, res.Summary)
			}
		})
	}
}
