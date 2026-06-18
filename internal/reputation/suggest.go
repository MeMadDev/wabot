package reputation

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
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

// angles nudge the model toward a different focus each call, so re-requesting (or
// a second customer) doesn't get the same three reviews. We pick a random subset.
var angles = []string{
	"the friendly, helpful staff",
	"the quality and value for money",
	"the welcoming atmosphere",
	"how the experience made them feel",
	"how quick and easy it was",
	"that they'll happily return and recommend it",
	"a small detail that delighted them",
	"how it compared to other places they've tried",
}

// SuggestParams bundles everything that shapes the AI review drafts. Optional
// fields make the drafts more specific; all may be empty.
type SuggestParams struct {
	BusinessName string
	Category     string
	BusinessType string // Google primaryType (e.g. "hair_salon") — drives review criteria
	Rating       int
	Highlights   []string // catalogue product/service names
	StyleHints   []string // real Google-review excerpts (Places API) — tone only
	Guidance     string   // owner's free-text description / desired review style
}

// Suggest returns 3 AI-drafted review options for a high-star rating. Each call
// varies (random angles + nonce) so suggestions aren't repetitive. On any failure
// it returns a deterministic fallback so the customer is never blocked. The int is
// tokens used (for usage accounting).
func Suggest(ctx context.Context, p llm.Provider, in SuggestParams) ([]string, int) {
	if p == nil {
		return fallbackSuggestions(in.BusinessName, in.Category), 0
	}
	name := strings.TrimSpace(in.BusinessName)
	if name == "" {
		name = "this business"
	}
	user := fmt.Sprintf("Business name: %s\nCategory: %s\nStar rating the customer gave: %d/5",
		name, strings.TrimSpace(in.Category), in.Rating)
	if g := trim(in.Guidance, maxGuidance); g != "" {
		user += "\nThe owner describes the business / the reviews they want: " + g
	}
	if hl := cleanHighlights(in.Highlights); len(hl) > 0 {
		user += "\nProducts/services they offer: " + strings.Join(hl, ", ")
	}
	if sh := cleanStyleHints(in.StyleHints); len(sh) > 0 {
		user += "\nFor tone reference only (do NOT copy), real reviews customers left: " + strings.Join(sh, " | ")
	}
	// Variety + business-type intelligence: prefer the dimensions a real customer of
	// THIS kind of business would mention (criteriaFor — hotel→room, restaurant→food,
	// clinic→care). Fall back to generic angles when the type is unknown. Shuffle so
	// re-requests differ; a nonce stops identical inputs collapsing to identical output.
	dims := criteriaFor(in.BusinessType + " " + in.Category)
	if len(dims) < 3 {
		dims = angles
	}
	shuffled := append([]string(nil), dims...)
	rand.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
	user += fmt.Sprintf("\nMake the 3 options distinct — lean each toward a different one of these things customers care about: %s; %s; %s.",
		shuffled[0], shuffled[1], shuffled[2])
	user += fmt.Sprintf("\n(variation seed: %d — write fresh wording.)", rand.Intn(100000))

	raw, tokens, err := p.GenerateJSON(ctx, suggestSystem, nil, user)
	if err != nil {
		return fallbackSuggestions(name, in.Category), tokens
	}
	var parsed struct {
		Suggestions []string `json:"suggestions"`
	}
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return fallbackSuggestions(name, in.Category), tokens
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
		return fallbackSuggestions(name, in.Category), tokens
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

// cleanStyleHints trims real-review excerpts for tone reference (≤3, ≤200 chars).
func cleanStyleHints(in []string) []string {
	out := make([]string, 0, 3)
	for _, s := range in {
		if s = trim(s, 200); s != "" {
			out = append(out, s)
		}
		if len(out) == 3 {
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
