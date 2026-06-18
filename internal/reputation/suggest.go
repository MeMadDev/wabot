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
no markdown, no business jargon. You MAY naturally mention one of the products/services listed (so the
review feels specific), but never invent specifics the customer couldn't plausibly know. Vary the 3
options — don't all mention the same thing.`

// maxHighlights caps how many product/service names we feed the prompt (keeps it
// token-frugal and avoids the model trying to name-drop everything).
const maxHighlights = 6

// Suggest returns 3 AI-drafted review options for a high-star rating. highlights
// are a few of the business's product/service names (from the shared catalogue) so
// the reviews feel specific; pass nil when the business has none. On any failure it
// returns a deterministic fallback so the customer is never blocked. The int is
// tokens used (for usage accounting).
func Suggest(ctx context.Context, p llm.Provider, businessName, category string, rating int, highlights []string) ([]string, int) {
	if p == nil {
		return fallbackSuggestions(businessName, category), 0
	}
	name := strings.TrimSpace(businessName)
	if name == "" {
		name = "this business"
	}
	user := fmt.Sprintf("Business name: %s\nCategory: %s\nStar rating the customer gave: %d/5",
		name, strings.TrimSpace(category), rating)
	if hl := cleanHighlights(highlights); len(hl) > 0 {
		user += "\nProducts/services they offer: " + strings.Join(hl, ", ")
	}
	user += "\nWrite 3 review options matching that positive sentiment."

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

// cleanHighlights trims, de-dupes, drops blanks, and caps the highlight list.
func cleanHighlights(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, maxHighlights)
	for _, s := range in {
		s = trim(s, 60)
		if s == "" || seen[strings.ToLower(s)] {
			continue
		}
		seen[strings.ToLower(s)] = true
		out = append(out, s)
		if len(out) == maxHighlights {
			break
		}
	}
	return out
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
