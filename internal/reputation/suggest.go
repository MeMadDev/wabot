package reputation

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/memaddev/wabot/internal/llm"
)

// suggestSystem is the lean system prompt: it asks for 3 short, natural,
// first-person reviews as a JSON object. One round-trip, ~250–400 tokens
// (TOKENS.md) — only ever fired on the high-star (Google) route.
const suggestSystem = `You write short, authentic Google reviews a happy customer might leave for a local business.
Return ONLY JSON: {"suggestions":["...","...","..."]}.
Rules: exactly 3 options; first person ("I", "we"); 1–2 sentences each; under 220 characters;
warm and specific but believable; plain language an ordinary customer uses; no hashtags, no emojis,
no markdown, no business jargon, no made-up specifics the customer couldn't know.`

// Suggest returns 3 AI-drafted review options for a high-star rating. On any
// failure it returns a deterministic fallback so the customer is never blocked
// (caller still gets usable text). The int is tokens used (for bot_usage).
func Suggest(ctx context.Context, p llm.Provider, businessName, category string, rating int) ([]string, int) {
	if p == nil {
		return fallbackSuggestions(businessName, category), 0
	}
	name := strings.TrimSpace(businessName)
	if name == "" {
		name = "this business"
	}
	user := fmt.Sprintf("Business name: %s\nCategory: %s\nStar rating the customer gave: %d/5\nWrite 3 review options matching that positive sentiment.",
		name, strings.TrimSpace(category), rating)

	raw, tokens, err := p.GenerateJSON(ctx, suggestSystem, nil, user)
	if err != nil {
		return fallbackSuggestions(name, category), tokens
	}
	var parsed struct {
		Suggestions []string `json:"suggestions"`
	}
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return fallbackSuggestions(name, category), tokens
	}
	out := make([]string, 0, 3)
	for _, s := range parsed.Suggestions {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, trim(s, 280))
		}
		if len(out) == 3 {
			break
		}
	}
	if len(out) == 0 {
		return fallbackSuggestions(name, category), tokens
	}
	return out, tokens
}

// fallbackSuggestions are sensible static reviews used when the LLM is
// unavailable — generic enough to fit any business, editable by the customer.
func fallbackSuggestions(businessName, category string) []string {
	name := strings.TrimSpace(businessName)
	if name == "" {
		name = "this place"
	}
	return []string{
		fmt.Sprintf("Had a great experience at %s — friendly service and exactly what I needed. Highly recommend!", name),
		fmt.Sprintf("Really happy with %s. Quality was excellent and the staff were lovely. Will definitely come back.", name),
		fmt.Sprintf("Top notch! %s went above and beyond. Can't fault them — five stars from me.", name),
	}
}
