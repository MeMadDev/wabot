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
// as fake. One round-trip, ~250–400 tokens (TOKENS.md); drafts are offered for ALL
// ratings and MUST honestly match the stars (a low rating → a genuine complaint) —
// this honesty is what keeps the flow legal and non-deceptive.
const suggestSystem = `You are a real, ordinary customer quickly typing a Google review on your phone. Write 6 options.
Return ONLY JSON: {"suggestions":["...", ... 6 items ...]}.

HONEST ABOVE ALL: the review MUST genuinely reflect the star rating the customer gave. A high rating reads
positive; a low rating reads disappointed and critical, naming what fell short; a middling rating reads mixed.
NEVER dress up a low rating as a positive review — write the real, honest experience for the stars given.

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

// neutralRating is the draft tone used when no star was given (rating 0).
const neutralRating = 3

// angles nudge the model toward a different focus each call, so re-requesting (or
// a second customer) doesn't get the same three reviews. We pick a random subset.
// They are neutral DIMENSIONS (not positive spin) — the tone instruction decides
// whether each reads happy or critical, so they work for every rating.
var angles = []string{
	"the staff and service",
	"the quality and value for money",
	"the atmosphere",
	"how the experience made them feel",
	"how quick and easy it was",
	"whether they'd return or recommend it",
	"a specific detail that stood out to them",
	"how it compared to other places they've tried",
}

// personas vary the VOICE of the reviewer so 100 different customers don't all get
// the same three reviews — the single biggest lever for genuine-looking variety.
var personas = []string{
	"a busy working professional in a hurry",
	"a parent sorting things out for their family",
	"a loyal repeat customer",
	"a first-time customer who found them on Google",
	"a young college student on a budget",
	"a friendly local",
	"someone a friend recommended them to",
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

// Suggest returns AI-drafted review options honestly matching the customer's star
// rating (a low rating yields genuinely critical drafts, never glowing ones). Each
// call varies (random angles + nonce) so suggestions aren't repetitive. On any
// failure it returns a deterministic, rating-appropriate fallback so the customer
// is never blocked. The int is tokens used (for usage accounting).
func Suggest(ctx context.Context, p llm.Provider, in SuggestParams) ([]string, int) {
	if in.Rating < 1 {
		in.Rating = neutralRating
	}
	if p == nil {
		return fallbackSuggestions(in.BusinessName, in.BusinessType+" "+in.Category, in.Rating), 0
	}
	name := strings.TrimSpace(in.BusinessName)
	if name == "" {
		name = "this business"
	}
	user := fmt.Sprintf("Business name: %s\nCategory: %s\nStar rating the customer gave: %d/5",
		name, strings.TrimSpace(in.Category), in.Rating)
	user += "\n" + toneForRating(in.Rating)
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
		return fallbackSuggestions(name, in.BusinessType+" "+in.Category, in.Rating), tokens
	}
	var parsed struct {
		Suggestions []string `json:"suggestions"`
	}
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return fallbackSuggestions(name, in.BusinessType+" "+in.Category, in.Rating), tokens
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
		return fallbackSuggestions(name, in.BusinessType+" "+in.Category, in.Rating), tokens
	}
	return out, tokens
}

// toneForRating forces the drafts to HONESTLY match the stars — the core of the
// anti-deception fix. A low rating must read as a genuine, constructive complaint,
// never a disguised positive review.
func toneForRating(rating int) string {
	switch {
	case rating <= 2:
		return fmt.Sprintf("This customer had a genuinely BAD experience (%d/5). Write honest, disappointed, constructive reviews that clearly say what went wrong and how it fell short. Do NOT soften them into positive reviews and do NOT recommend the place.", rating)
	case rating == 3:
		return "This customer had a MIXED, just-okay experience (3/5). Write balanced reviews: some things were fine, others disappointing. Not glowing, not scathing — honestly middling."
	default:
		return fmt.Sprintf("This customer had a genuinely GOOD experience (%d/5). Write warm, positive reviews that reflect real satisfaction.", rating)
	}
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
// unavailable. They adapt to the KIND of business (product, salon, artist,
// clinic…) via the hint AND to the star rating, so a low rating never gets a
// glowing draft (anti-deception). Editable by the customer.
func fallbackSuggestions(businessName, hint string, rating int) []string {
	return fallbackReviewsForRating(hint, businessName, rating, wantOptions)
}
