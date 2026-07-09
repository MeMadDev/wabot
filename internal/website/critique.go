package website

// The self-CRITIQUE quality pass (WEBSITE_AI_V2 AI-2, plan §4.2). After call 1
// produces a VALIDATED config (generate.go), ONE additional bounded LLM call
// reviews it against the business-type rubric and either approves it
// ({"verdict":"good"}) or emits a FULL replacement SITE PLAN in the exact same
// schema call 1 uses — parsed by the same parsePlan, composed by the same
// composePlan, finished by the same finalizeComposed, gated by the same
// Config.Validate. NO second parser, NO new sanitizer, NO retry.
//
// THE SAFETY PROPERTY (non-negotiable): the critique can only ever improve or
// no-op. If the call errors, times out, emits garbage, emits a plan that fails
// Validate, or produces a config with FEWER sections than call 1's (a degraded
// rewrite), the caller gets call 1's validated config unchanged — provably never
// worse than one-shot. applyCritique is a pure function so every failure path is
// trivially testable (critique_test.go covers each one).
//
// Cost: generation-time only (one-time per site) — render stays 0 tokens. The
// hard 2-call ceiling holds: call 1 (with its ≤2-attempt self-correct) + exactly
// one critique call (plan §7: ~8-12k tokens/site total, < ₹0.5 one-time).

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"

	"github.com/memaddev/wabot/internal/llm"
)

// CritiqueEnabled is the AI-2 kill switch. The composition root (cmd/server)
// sets it once at boot from config (WEBSITE_CRITIQUE=off → false); default on.
// Write it only at startup — it is a boot-time switch, not a runtime toggle.
var CritiqueEnabled = true

// Critique verdicts — the telemetry vocabulary (the tuning signal, plan §6 AI-2):
// "good" = call 1 kept as-is, "improved" = the replacement plan landed,
// "fallback-<reason>" = the critique failed and call 1's config was returned
// unchanged, "off" = the kill switch.
const (
	critiqueVerdictGood     = "good"
	critiqueVerdictImproved = "improved"
	critiqueVerdictOff      = "off"

	critiqueFallbackProvider    = "fallback-provider-error"
	critiqueFallbackUnparseable = "fallback-unparseable"
	critiqueFallbackInvalid     = "fallback-invalid"
	critiqueFallbackDegraded    = "fallback-degraded"
)

// maxCritiqueScrape caps the existing-site excerpt in the critique context: the
// draft already embodies the scrape, so the excerpt exists only to verify honest
// prices/claims — it never needs the full text a second time (token budget, §7).
const maxCritiqueScrape = 2500

// maxCritiqueAboutQuote caps the "about" opening quoted back for rubric check 1.
const maxCritiqueAboutQuote = 300

// critiqueRules is the static half of the critique system prompt: the reviewer
// role, the business-type rubric (plan §4.2), and the two allowed outputs. The
// SITE-PLAN contract + vocabulary are the SAME blocks call 1 uses (planRules +
// planVocabulary, generate.go) — one source, so a replacement plan follows
// exactly the rules the original followed.
const critiqueRules = `You are the QUALITY REVIEWER for an AI-designed small-business website. You are given the
business's real details plus the CURRENT DRAFT (already valid and renderable). Judge the draft
against the rubric below, then output EXACTLY ONE of (no prose, no code fences):
1. {"verdict":"good"} — the draft passes every check; it will be kept unchanged.
2. A FULL replacement SITE PLAN (the complete improved site, not a diff) in the exact schema
   below — only when you can make the draft clearly better. Fix every failed check, KEEP
   everything that already works (carry the good sections through), and include at least as
   many sections as the draft. The replacement must follow ALL the plan rules below.

RUBRIC (check honestly, one at a time):
1. SPECIFIC TO THIS BUSINESS: read the KEY COPY quoted in the user message. Could the hero,
   the tagline, or the "about" opening describe ANY business — or only this one? Filler like
   "Welcome to our business" or "Quality products and services" FAILS. Great copy uses the
   owner's real details: name, place, speciality, story, who they serve.
2. EVERY SECTION FILLED: a price-list with no rows, an empty FAQ, or blocks left as generic
   starter content when the description gave real details — each FAILS.
3. THE INDIA-P0 SPINE: a hero, a WhatsApp entry point (whatsapp-banner or booking-cta), trust
   reassurance (trust-strip), and a contact or hours-location section must all be present.
4. ORDER FOR CONVERSION: hero → value (menu/prices/services/offer) → proof (reviews,
   before-after, testimonials) → action (WhatsApp/contact). Value buried below proof FAILS.
5. LOOK ON-BRAND: the chosen look must fit this business's vibe (see LOOKS below). Skip this
   check when the user message says the owner picked their own theme.
6. HONEST PRICES: every price in the draft must come from the owner's description, the
   catalogue, or the existing-site content. ONE invented price FAILS the draft — remove it
   (an empty price is honest) in your replacement.

Prefer {"verdict":"good"} when the draft already passes — do not rewrite for taste.`

// critiqueSystemPrompt returns the full critique system prompt, assembled once
// (lazily — the registry is finalised in init(), same as composeSystemPrompt).
var critiqueSystemPrompt = sync.OnceValue(buildCritiqueSystemPrompt)

func buildCritiqueSystemPrompt() string {
	return critiqueRules + "\n\n" + planRules + planVocabulary()
}

// buildCritiqueUser assembles the compact review context: the business facts
// (name/type/description/catalogue — the source of truth for specificity and
// honest prices), the recommended spine (rubric checks 3+4), the key copy quoted
// back (rubric check 1), and the full current draft, one compact line per section
// so empty blocks / generic copy / bad order are visible.
func buildCritiqueUser(base Config, in GenerateInput) string {
	var b strings.Builder
	b.WriteString("Review the CURRENT DRAFT below for this business.\n")
	if name := strings.TrimSpace(in.BusinessName); name != "" {
		fmt.Fprintf(&b, "\nBUSINESS NAME (authoritative — never rename): %s\n", name)
	}
	fmt.Fprintf(&b, "BUSINESS TYPE: %s (template %q", businessTypeOf(base.Template), base.Template)
	if base.Theme.Look != "" {
		fmt.Fprintf(&b, ", look %q)\n", base.Theme.Look)
	} else {
		b.WriteString("; the owner picked their own theme — skip the look check)\n")
	}

	writeRecipeBlock(&b, businessTypeOf(base.Template))

	if desc := ownerDescription(in); desc != "" {
		fmt.Fprintf(&b, "BUSINESS DESCRIPTION (from the owner — the source of truth for specifics and honest prices):\n%s\n\n", desc)
	}

	writeProductsBlock(&b, in.Products)

	if in.Scraped != nil {
		// AI-4: the extracted brand — context for the look-on-brand rubric check (a
		// replacement plan's look_id flows through the same resolveThemeChoice).
		writeBrandBlock(&b, in)
		if txt := trim(in.Scraped.Text, maxCritiqueScrape); txt != "" {
			fmt.Fprintf(&b, "EXISTING SITE EXCERPT (verify prices/claims against it):\n%s\n\n", txt)
		}
	}

	// Rubric check 1: quote the copy that must be specific to THIS business.
	b.WriteString("KEY COPY TO JUDGE (could each line describe any business, or only this one?):\n")
	fmt.Fprintf(&b, "  tagline: %q\n", collapse(base.Business.Tagline))
	for _, s := range base.Sections {
		if s.Type == "hero" {
			fmt.Fprintf(&b, "  hero: %q — %q\n", collapse(s.Heading), collapse(s.Subheading))
			break
		}
	}
	if about := collapse(base.Business.About); about != "" {
		fmt.Fprintf(&b, "  about (opening): %q\n", trim(about, maxCritiqueAboutQuote))
	}

	fmt.Fprintf(&b, "\nCURRENT DRAFT (%d sections, in order):\n", len(base.Sections))
	fmt.Fprintf(&b, "business: %s\nseo: %s\n", compactJSON(base.Business), compactJSON(base.SEO))
	for i, s := range base.Sections {
		fmt.Fprintf(&b, "%d: %s %s\n", i, s.Type, compactJSON(s))
	}
	return b.String()
}

// finishGenerate runs the AI-2 critique on call 1's validated config and emits
// the ONE generation-quality telemetry line per generation (the tuning signal,
// plan §6 AI-2). Returned tokens are the TOTAL across both calls. It never
// returns an error: by the time it runs, call 1 already produced a valid site,
// and the critique can only improve or no-op.
func finishGenerate(ctx context.Context, provider llm.Provider, call1 Config, in GenerateInput, validIDs map[int64]bool, tokens int) (Config, int, error) {
	final, verdict := call1, critiqueVerdictOff
	if CritiqueEnabled {
		var ctoks int
		final, ctoks, verdict = critiqueDraft(ctx, provider, call1, in, validIDs)
		tokens += ctoks
	}
	slog.Info("website generation quality",
		"business_type", businessTypeOf(final.Template),
		"call1_sections", len(call1.Sections),
		"critique", verdict,
		"final_sections", len(final.Sections),
		"tokens", tokens)
	return final, tokens, nil
}

// critiqueDraft makes the single bounded critique call. NO retry — a provider
// failure falls straight back to base (the validated call-1 config); everything
// else is decided by the pure applyCritique. Returns the final config, the
// tokens this call used, and the verdict for telemetry.
func critiqueDraft(ctx context.Context, provider llm.Provider, base Config, in GenerateInput, validIDs map[int64]bool) (Config, int, string) {
	raw, tokens, err := provider.GenerateJSON(ctx, critiqueSystemPrompt(), nil, buildCritiqueUser(base, in))
	if err != nil {
		slog.Warn("website critique call failed — keeping call-1 config", "error", err)
		return base, tokens, critiqueFallbackProvider
	}
	cfg, verdict := applyCritique(base, raw, in, validIDs)
	return cfg, tokens, verdict
}

// applyCritique is the pure fallback gate (the safety property): given call 1's
// validated config and the critique call's raw output, it returns EITHER an
// improved, fully re-validated config OR base unchanged — on a "good" verdict,
// on unparseable output, on a plan that fails the SAME Config.Validate call 1
// passed, or on a degraded rewrite (fewer sections than call 1 after the same
// India-P0 floor). The second return is the telemetry verdict.
func applyCritique(base Config, planJSON string, in GenerateInput, validIDs map[int64]bool) (Config, string) {
	// The approval fast-path: {"verdict":"good"} keeps call 1's config untouched.
	var v struct {
		Verdict string `json:"verdict"`
	}
	if err := json.Unmarshal([]byte(stripJSONFence(planJSON)), &v); err == nil &&
		strings.EqualFold(strings.TrimSpace(v.Verdict), critiqueVerdictGood) {
		return base, critiqueVerdictGood
	}
	// Otherwise it must be a full replacement SITE PLAN — the identical pipeline
	// call 1 ran: parsePlan → composePlan → finalizeComposed → Validate → floor.
	plan, err := parsePlan(planJSON)
	if err != nil {
		return base, critiqueFallbackUnparseable
	}
	cfg := composePlan(plan, in, validIDs)
	finalizeComposed(&cfg, in)
	if verr := cfg.Validate(TemplateExists, validIDs); verr != nil {
		return base, critiqueFallbackInvalid
	}
	ensureCoreSections(&cfg, in.Products)
	if len(cfg.Sections) < len(base.Sections) {
		return base, critiqueFallbackDegraded
	}
	return cfg, critiqueVerdictImproved
}

// businessTypeOf maps a (resolved) template id to its BusinessType — for the
// critique context and the telemetry line.
func businessTypeOf(templateID string) string {
	if t, ok := TemplateByID(templateID); ok {
		return t.BusinessType
	}
	return "unknown"
}
