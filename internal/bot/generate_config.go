package bot

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/memaddev/wabot/internal/llm"
	"github.com/memaddev/wabot/internal/outbound"
	"github.com/memaddev/wabot/internal/scrape"
)

// configMetaPrompt teaches the LLM to turn a business's website content into a
// bot config that plugs directly into this system. It is the single source of
// the conventions a generated bot must follow.
const configMetaPrompt = `You are an expert configuring a WhatsApp AI customer-service bot for a business,
from its website content. Output ONLY a JSON object (no prose, no code fences):

{
  "name": "<short business/bot name>",
  "system_prompt": "<the bot's behaviour instructions>",
  "templates": [ <0..10 template objects> ]
}

THE SYSTEM PROMPT must:
- Define the persona + business + what it helps customers with, in a warm,
  WhatsApp-friendly tone (1-3 short sentences per reply, light emoji).
- Include HARD anti-hallucination rules: never invent prices, products, offers,
  availability, or policies; fixed facts (prices, catalogue, menu) come ONLY from the
  templates; if unsure, say so and offer to connect a human.
- Tell it to present choices as tappable buttons/lists (never "reply with a number"),
  ask one thing at a time, and confirm before finalizing an order/booking.
- Describe the order/enquiry flow if relevant (collect details step by step).
- Tell it: when the customer completes an order, or asks something needing a human,
  ALSO emit a notify message {"type":"notify","note":"<short summary for the team>"} so
  staff see it in the dashboard (this is never shown to the customer).

EACH TEMPLATE is fixed, pre-written content the bot can send. Shape:
{
  "name": "snake_case_id",
  "description": "WHEN to use this (the AI picks templates by this) — REQUIRED",
  "type": "text" | "image" | "buttons" | "list",
  // type-specific fields:
  "response": "...",                         // type text
  "image": "https://...", "caption": "...",  // type image (https only)
  "body": "...",                              // type buttons/list: text above controls
  "buttons": [{"id":"act_x","title":"<=20 chars"}],          // type buttons (1-3)
  "cta": "<=20 chars",                                        // type list: menu button label
  "sections": [{"title":"...","rows":[{"id":"r1","title":"<=24","description":"<=72"}]}]  // type list (<=10 rows total)
}

RULES for templates:
- Put PRICES and the product/service catalogue ONLY in templates (a "list" works well),
  using the REAL names/prices from the website content. Never put prices in the prompt.
- Create a "greeting" (buttons with the top 2-3 intents), a catalogue/services template,
  and templates for offers, info/hours/shipping, and contact — when the content supports
  them. Add a few "image" templates for hero products using the REAL image URLs provided.
- Every template needs a clear "description". Keep within the size limits above.
- Use only facts present in the provided content. Do not fabricate.`

// GenerateBotConfig scrapes nothing itself; it takes already-scraped content and
// asks the LLM to draft a BotConfig (name + system prompt + templates). Invalid
// templates are dropped (not fatal). ID/PhoneNumberID are left for the caller.
func GenerateBotConfig(ctx context.Context, provider llm.Provider, site *scrape.Result) (BotConfig, error) {
	var imgs string
	if len(site.Images) > 0 {
		imgs = "\n\nIMAGE URLs available (use real ones in image templates):\n" + strings.Join(site.Images, "\n")
	}
	userMsg := fmt.Sprintf("BUSINESS WEBSITE: %s\nTITLE: %s\n\nCONTENT:\n%s%s",
		site.URL, site.Title, site.Text, imgs)

	var lastErr error
	for attempt := 1; attempt <= 2; attempt++ {
		raw, err := provider.GenerateJSON(ctx, configMetaPrompt, nil, userMsg)
		if err != nil {
			return BotConfig{}, fmt.Errorf("generate config: %w", err)
		}
		cfg, perr := parseGeneratedConfig(raw)
		if perr != nil {
			lastErr = perr
			userMsg = fmt.Sprintf("Your previous output was invalid JSON (%v). Re-output ONLY the JSON object.", perr)
			continue
		}
		return cfg, nil
	}
	return BotConfig{}, fmt.Errorf("could not parse generated config: %w", lastErr)
}

type generatedConfig struct {
	Name         string     `json:"name"`
	SystemPrompt string     `json:"system_prompt"`
	Templates    []Template `json:"templates"`
}

func parseGeneratedConfig(raw string) (BotConfig, error) {
	s := strings.TrimSpace(raw)
	// strip ```json fences if present
	if strings.HasPrefix(s, "```") {
		s = strings.TrimPrefix(s, "```")
		s = strings.TrimPrefix(s, "json")
		s = strings.TrimPrefix(s, "JSON")
		if i := strings.LastIndex(s, "```"); i >= 0 {
			s = s[:i]
		}
		s = strings.TrimSpace(s)
	}

	var g generatedConfig
	if err := json.Unmarshal([]byte(s), &g); err != nil {
		return BotConfig{}, err
	}
	if strings.TrimSpace(g.Name) == "" {
		return BotConfig{}, fmt.Errorf("missing name")
	}

	// Keep only templates that validate; drop the rest so one bad template
	// doesn't sink the whole draft.
	var ok []Template
	for _, t := range g.Templates {
		if t.Type == "" || t.Type == string(outbound.TypeText) {
			if strings.TrimSpace(t.Response) != "" {
				ok = append(ok, t)
			}
			continue
		}
		if m, err := t.ToMessage(); err == nil && m.Validate() == nil {
			ok = append(ok, t)
		}
	}

	return BotConfig{Name: g.Name, SystemPrompt: g.SystemPrompt, Templates: ok}, nil
}
