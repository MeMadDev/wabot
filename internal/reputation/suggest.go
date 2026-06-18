package reputation

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"strings"

	"github.com/memaddev/wabot/internal/llm"
)

// suggestSystem makes the model write like a REAL customer, not marketing copy or
// obvious AI — the single most important thing for reviews that don't get flagged
// as fake. One round-trip, ~250–400 tokens (TOKENS.md); high-star route only.
const suggestSystem = `You are a real, ordinary customer quickly typing a Google review on your phone. Write 6 options.
Return ONLY JSON: {"suggestions":["...", ... 6 items ...]}.

Sound 100% human and genuine — NOT like AI or an ad:
- Everyday, casual, talkative language — how a normal person actually texts. Use contractions (I'm, didn't, they're).
- Keep it simple and real. NO fancy/marketing words: avoid "top-notch", "nestled", "plethora", "hidden gem",
  "highly recommend", "exceptional", "impeccable", "elevate", "seamless", "testament", "boasts". No em-dashes (—),
  no semicolons, no hashtags, no emojis, no markdown, no business jargon.
- First person. Specific and believable — mention a real detail, but never invent things a customer couldn't know.
- VARY the 6 a lot: different lengths (some just one short line), different openings, different points.
  Real reviews are uneven, not a matched set. A little imperfection is fine; do not sound polished or templated.
- Naturally include the business name once or twice (helps it show up in search) but never keyword-stuff.
- Keep each under ~220 characters.`

// maxHighlights caps how many product/service names we feed the prompt (keeps it
// token-frugal and avoids the model trying to name-drop everything).
const maxHighlights = 6

// wantOptions is how many review drafts to show the customer to pick from.
const wantOptions = 6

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

// personas vary the VOICE of the reviewer so 100 different customers don't all get
// the same three reviews — the single biggest lever for genuine-looking variety.
var personas = []string{
	"a busy working professional in a hurry",
	"a parent who came with their family",
	"a regular who visits often",
	"a first-time visitor who found the place on Google Maps",
	"a young college student",
	"a local who lives nearby",
	"someone who was recommended this place by a friend",
	"an older, polite customer",
	"a no-nonsense person who keeps it short",
	"an enthusiastic, chatty person",
}

// lengthStyles force uneven lengths across the 3 (real reviews aren't a matched set).
var lengthStyles = []string{
	"Make one option just a short one-liner, one medium, one a bit longer.",
	"Keep them all fairly short and punchy.",
	"Mix it up: one very brief, the others two short sentences.",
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
	Language     string   // language to write in (English, Hinglish, Hindi, …)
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
	user += "\n" + languageInstruction(in.Language)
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
	user += fmt.Sprintf("\nMake all %d options distinct — each should lean toward a different thing customers care about, e.g.: %s.",
		wantOptions, strings.Join(shuffled, "; "))
	// Random persona + length mix + nonce => every scan yields genuinely different
	// reviews (so 100 customers don't post the same text).
	user += fmt.Sprintf("\nVary the voices, e.g. like %s and %s. %s",
		personas[rand.Intn(len(personas))], personas[rand.Intn(len(personas))], lengthStyles[rand.Intn(len(lengthStyles))])
	user += fmt.Sprintf("\nWrite %d completely fresh, different reviews. (seed: %d)", wantOptions, rand.Intn(1_000_000))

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
	out := make([]string, 0, wantOptions)
	for _, s := range parsed.Suggestions {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, trim(s, 280))
		}
		if len(out) == wantOptions {
			break
		}
	}
	if len(out) == 0 {
		return fallbackSuggestions(name, in.Category), tokens
	}
	return out, tokens
}

// languageInstruction tells the model which language to write in. Hinglish gets a
// specific instruction (Roman-script Hindi-English mix) since "Hinglish" alone is
// ambiguous; everything else is a straight "write in X".
func languageInstruction(lang string) string {
	l := strings.TrimSpace(lang)
	if l == "" || strings.EqualFold(l, "english") {
		return "Write the reviews in natural, everyday English."
	}
	if strings.EqualFold(l, "hinglish") {
		return "Write the reviews in Hinglish — a casual Hindi-English mix in ROMAN (English) script, the way Indians actually text (e.g. \"Bohot accha experience tha, staff was super friendly\"). Do not use Devanagari."
	}
	return fmt.Sprintf("Write the reviews entirely in %s, in the script native to that language, the way a normal local customer would write.", l)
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
		fmt.Sprintf("Had a really good experience at %s. Friendly service and exactly what I needed. Will be back!", name),
		fmt.Sprintf("Really happy with %s. The quality was great and the staff were so lovely.", name),
		fmt.Sprintf("%s went above and beyond. Can't fault them, five stars from me.", name),
		fmt.Sprintf("Great spot. %s made the whole thing easy and I left really pleased.", name),
		fmt.Sprintf("Loved my visit to %s. Everything was spot on and the people were so helpful.", name),
		fmt.Sprintf("Would definitely recommend %s to anyone. Genuinely a good experience start to finish.", name),
	}
}
