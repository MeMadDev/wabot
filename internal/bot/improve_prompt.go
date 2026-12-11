package bot

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/memaddev/wabot/internal/llm"
)

// ImproveInput drives the prompt-improvement endpoint. One endpoint, two modes,
// selected by ChangeRequest:
//   - ChangeRequest EMPTY   → setup reframe: DraftPrompt is the owner's raw words;
//     turn them into a strong system prompt + starter templates.
//   - ChangeRequest PRESENT → config edit: DraftPrompt is the CURRENT system prompt;
//     apply the change and return the full upgraded prompt (no templates).
type ImproveInput struct {
	BusinessName  string
	DraftPrompt   string
	ChangeRequest string
	// Vertical is the active mode the bot is for (server-side, never the
	// client's): it adds the business-type hint line.
	Vertical string
}

// ImproveResult is the model-agnostic result. In config mode SuggestedTemplates is
// always empty (the config surface is prompt-only — product decision).
type ImproveResult struct {
	ImprovedPrompt     string
	SuggestedTemplates []Template
	Summary            []string
}

// ImprovePrompt reframes or edits a bot's system prompt with the LLM. It writes
// nothing and scrapes nothing: there is no catalogue here, so the meta-prompt is
// explicit that prices/products must never appear in the prompt or templates.
func ImprovePrompt(ctx context.Context, provider llm.Provider, in ImproveInput) (ImproveResult, error) {
	configMode := strings.TrimSpace(in.ChangeRequest) != ""
	cfg, raw, err := generateConfigJSON(ctx, provider, improvePromptMeta(configMode), buildImproveUserMsg(in, configMode))
	if err != nil {
		return ImproveResult{}, err
	}
	res := ImproveResult{
		ImprovedPrompt: cfg.SystemPrompt,
		Summary:        parseImproveSummary(raw),
	}
	// Config mode never returns templates (the config surface is prompt-only).
	if !configMode {
		res.SuggestedTemplates = cfg.Templates
	}
	return res, nil
}

// buildImproveUserMsg frames the owner's input for the LLM. Setup mode feeds their
// raw description; config mode feeds the current prompt + the requested change.
func buildImproveUserMsg(in ImproveInput, configMode bool) string {
	var b strings.Builder
	b.WriteString(businessTypeHint(in.Vertical))
	if name := strings.TrimSpace(in.BusinessName); name != "" {
		fmt.Fprintf(&b, "BUSINESS NAME: %s\n\n", name)
	}
	if configMode {
		fmt.Fprintf(&b, "CURRENT SYSTEM PROMPT:\n%s\n\nCHANGE REQUEST:\n%s", in.DraftPrompt, in.ChangeRequest)
	} else {
		fmt.Fprintf(&b, "THE OWNER'S DESCRIPTION (turn this into a strong system prompt):\n%s", in.DraftPrompt)
	}
	return b.String()
}

// improvePromptMeta composes the meta-prompt from the shared systemPromptSpec (and,
// in setup mode, templateSpec) so the improved prompt meets the same quality bar as
// a freshly generated one. Both modes forbid prices/products in the prompt.
func improvePromptMeta(configMode bool) string {
	if configMode {
		return `You are an expert editor of a WhatsApp AI customer-service bot's SYSTEM PROMPT.
The user gives you the bot's CURRENT system prompt and a CHANGE REQUEST. Apply the change and
output the FULL upgraded system prompt — keep everything that still applies, fold in the change,
and keep the prompt coherent and well structured. Output ONLY a JSON object (no prose, no fences):

{
  "system_prompt": "<the full upgraded system prompt>",
  "templates": [],
  "summary": ["<short bullet of what you changed>", ...]
}

RULES:
- Return "templates": [] — do NOT invent templates here; the change is to the prompt only.
- NEVER put prices, a product/menu list, or specific catalogue facts in the prompt. Prices live
  in the catalogue and templates, never typed into the prompt. Do not invent products, prices,
  offers, hours, or policies you were not given.
- Preserve the existing structure and section headers where present; improve wording and fold in
  the requested change — do not gratuitously rewrite unrelated parts.
- "summary" = up to 6 short, concrete bullets describing exactly what you changed.

For reference, a strong prompt follows this structure — keep the current prompt aligned to it:

` + systemPromptSpec
	}
	return `You are an expert configuring a WhatsApp AI customer-service bot from an owner's rough
description of their business and how they want the bot to behave. Turn their raw words into a
strong, production-ready system prompt plus a few starter templates. Output ONLY a JSON object
(no prose, no fences):

{
  "system_prompt": "<the bot's behaviour instructions>",
  "templates": [ <template objects: greeting, offers, hours, contact — NOT a catalogue> ],
  "summary": ["<short bullet of what you improved>", ...]
}

RULES:
- The owner has NO product catalogue here. NEVER put prices or a product/menu list in the prompt
  or in any template, and never invent products, prices, offers, hours, or policies. When the bot
  needs the catalogue it will send {"type":"catalogue"} / {"type":"product","name":"..."} at
  runtime — the prompt may reference those, but must contain no actual price or item.
- "summary" = up to 6 short, concrete bullets describing what you improved.

` + systemPromptSpec + `

` + templateSpec
}

// parseImproveSummary pulls the "summary" bullets out of the raw LLM JSON (added to
// the improve meta-prompt only — generatedConfig has no such field). Non-JSON or a
// missing summary yields nil, which the caller renders as an empty array.
func parseImproveSummary(raw string) []string {
	var g struct {
		Summary []string `json:"summary"`
	}
	if err := json.Unmarshal([]byte(stripJSONFences(raw)), &g); err != nil {
		return nil
	}
	out := make([]string, 0, len(g.Summary))
	for _, s := range g.Summary {
		if t := strings.TrimSpace(s); t != "" {
			out = append(out, t)
		}
	}
	return out
}
