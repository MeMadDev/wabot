package httpapi

import (
	"regexp"
	"strings"

	"github.com/memaddev/wabot/internal/intel"
	"github.com/memaddev/wabot/internal/marketing"
)

// The deterministic cage for Brain-drafted campaign templates (T2b): the SACRED price
// gate, the closed-set button mapping, the code-built price-free defaults, and the
// Generator→Validator assembly. Pure functions (no Server/store), split from the
// orchestration in intel_template.go so the security-critical logic is isolated and
// offline-testable (intel_template_price_test.go).

// pricePatterns is the SACRED price-safety gate: a Brain-drafted template that a customer
// will read must NEVER contain a price, amount, or discount (the 100× "₹45,000 day" class
// of bug). Any match rejects the draft; on a persistent match the flow uses a code-built,
// price-free default. Innocent numbers (a time like "9 PM", "the 5th", "3 new styles",
// "2 days left") must NOT match — every numeric pattern requires a currency/percent/offer
// token next to the digits. \p{Nd} (any Unicode decimal digit) catches Devanagari /
// fullwidth numerals, and the currency class carries the Unicode / fullwidth symbols.
var pricePatterns = []*regexp.Regexp{
	// Currency symbols (₹ $ € £ + fullwidth ＄ ￥).
	regexp.MustCompile(`[₹$€£＄￥]`),
	// Standalone currency words.
	regexp.MustCompile(`(?i)\brs\.?\b`),
	regexp.MustCompile(`(?i)\binr\b`),
	// A number next to a currency word / unit, either order.
	regexp.MustCompile(`(?i)\p{Nd}+\s*(?:rupees?|rs\.?|inr|/-|paise)`),
	regexp.MustCompile(`(?i)(?:rupees?|rs\.?|inr)\s*\.?\s*\p{Nd}`),
	// Percentages / discounts, incl. spelled "percent"/"pct" (with or without a space).
	regexp.MustCompile(`(?i)\p{Nd}+\s*(?:%|percent|pct)`),
	regexp.MustCompile(`(?i)(?:%|percent|pct)\s*off`),
	// A number next to an off/discount word ("50 off", "flat 200 off").
	regexp.MustCompile(`(?i)\p{Nd}+\s*(?:%\s*)?(?:off|discount)\b`),
	// Implied-amount lead words followed by digits, with or without a space
	// ("flat50", "MRP 500", "worth 1000", "cashback of 100").
	regexp.MustCompile(`(?i)\b(?:flat|mrp|worth|cashback)\s*(?:of\s+)?\p{Nd}`),
	// k-multiplier near an offer word ("2k off", "get 2k off").
	regexp.MustCompile(`(?i)\b\p{Nd}+\s*k\b[\s\w]{0,10}?(?:off|discount)\b`),
	// A spelled-out amount within a couple words of a currency / offer word
	// ("ninety nine rupees", "two hundred rupees off", "fifty rupees off").
	regexp.MustCompile(`(?i)\b(?:one|two|three|four|five|six|seven|eight|nine|ten|eleven|twelve|thirteen|fourteen|fifteen|sixteen|seventeen|eighteen|nineteen|twenty|thirty|forty|fifty|sixty|seventy|eighty|ninety|hundred|thousand|lakh|crore)\b(?:\s+\w+){0,2}\s+(?:rupees?|rs|inr|off|discount)\b`),
	// Offer phrases with no number.
	regexp.MustCompile(`(?i)\b(?:half price|buy one get one|bogo|free gift|free delivery|free shipping|cashback)\b`),
}

// containsPrice reports whether any part carries a price/discount token (the SACRED gate).
func containsPrice(parts ...string) bool {
	for _, p := range parts {
		for _, re := range pricePatterns {
			if re.MatchString(p) {
				return true
			}
		}
	}
	return false
}

// brainButtonLabels is the closed id→label map for Brain template buttons (quick replies
// only — a closed set means no free-form URL/price ever reaches a button).
var brainButtonLabels = map[string]string{
	"order_again":  "Order again",
	"see_offers":   "See offers",
	"chat_with_us": "Chat with us",
}

// defaultBrainButtonIDs is the fallback button set when the model emits none/only unknowns.
var defaultBrainButtonIDs = []string{"order_again", "see_offers"}

// brainButtonIDs is the closed id set offered to the model (single source, sorted stable).
func brainButtonIDs() []string { return []string{"order_again", "see_offers", "chat_with_us"} }

// mapBrainButtons maps model-emitted ids to quick-reply buttons: unknown ids dropped,
// duplicates collapsed, empty result → the default set. Order follows the model's ids.
func mapBrainButtons(ids []string) []marketing.TemplateButton {
	var out []marketing.TemplateButton
	seen := map[string]bool{}
	for _, id := range ids {
		label, ok := brainButtonLabels[strings.ToLower(strings.TrimSpace(id))]
		if !ok || seen[label] {
			continue
		}
		seen[label] = true
		out = append(out, marketing.TemplateButton{Type: marketing.ButtonQuickReply, Text: label})
	}
	if len(out) == 0 {
		for _, id := range defaultBrainButtonIDs {
			out = append(out, marketing.TemplateButton{Type: marketing.ButtonQuickReply, Text: brainButtonLabels[id]})
		}
	}
	return out
}

// brainDefault is a fixed, warm, price-free fallback body + button ids per capability.
type brainDefault struct {
	body    string
	buttons []string
}

// brainDefaultCopy is the code-built default template copy per campaign capability — the
// guaranteed price-free fallback when the model can't produce a clean draft.
var brainDefaultCopy = map[string]brainDefault{
	"winback_whatsapp":     {"Hi {{1}}, we've missed you! It's been a while since your last visit — we'd love to welcome you back. Just reply and we'll help you out. 😊", []string{"order_again", "see_offers"}},
	"recommend_upsell":     {"Hi {{1}}, thanks for shopping with us! We think you'd love some of our other favourites too. Reply and we'll share what's popular right now. 🙌", []string{"see_offers", "chat_with_us"}},
	"launch_campaign":      {"Hi {{1}}, we've got something new we think you'll love! Reply to find out more — we're always happy to help. ✨", []string{"see_offers", "chat_with_us"}},
	"abandoned_cart_nudge": {"Hi {{1}}, you left a few things behind! Your order is still waiting — reply and we'll help you complete it whenever you're ready. 🛍️", []string{"order_again", "chat_with_us"}},
	"request_review":       {"Hi {{1}}, thank you for choosing us! If you enjoyed your experience, we'd be so grateful for a quick review. Reply and we'll share the link. 🌟", []string{"chat_with_us"}},
}

// brainDefaultFor returns the code default copy for a capability (a generic warm nudge
// for anything unmapped).
func brainDefaultFor(capabilityID string) brainDefault {
	if d, ok := brainDefaultCopy[capabilityID]; ok {
		return d
	}
	return brainDefault{"Hi {{1}}, thanks for being with us! Reply anytime — we're always happy to help. 😊", []string{"order_again", "see_offers"}}
}

// brainTemplateName builds a Meta-normalized, per-rec-unique template name (the
// (workspace_id, name) index is unique, so two drafts must not collide).
func brainTemplateName(base, capabilityID, recID string) string {
	if strings.TrimSpace(base) == "" {
		base = "brain_" + capabilityID
	}
	return marketing.NormalizeTemplateName(base + "_" + recTag(recID))
}

// newBrainTemplate assembles a marketing template with the Brain's fixed shape (no
// header, name binding sample, marketing/en, source=brain) and normalizes it. It does
// NOT validate — the caller runs ValidateOwnerTemplate.
func newBrainTemplate(wsID, capabilityID, recID, nameBase, body, footer string, buttonIDs []string) marketing.Template {
	return marketing.CleanTemplate(marketing.Template{
		WorkspaceID:      wsID,
		Name:             brainTemplateName(nameBase, capabilityID, recID),
		Category:         marketing.CategoryMarketing,
		Language:         "en",
		HeaderFormat:     marketing.HeaderNone,
		Body:             strings.TrimSpace(body),
		Footer:           strings.TrimSpace(footer),
		Buttons:          mapBrainButtons(buttonIDs),
		VariableSamples:  []string{"Priya"},
		Source:           "brain",
		OriginCapability: capabilityID,
	})
}

// buildBrainTemplate turns a model draft into a stored-ready template, or ok=false when
// the draft is unusable: the body must carry exactly the {{1}} name variable, the visible
// text must be price-free, and the assembled template must pass the owner-template
// gate the builder uses (Meta limits + no SmartSeller-reserved ss_ name or button). A final price scan guards against CleanTemplate
// ever reintroducing one.
func buildBrainTemplate(wsID, capabilityID, recID string, d intel.DraftedTemplate) (marketing.Template, bool) {
	body := strings.TrimSpace(d.Body)
	if marketing.TemplateVariableCount(body) != 1 || !strings.Contains(body, "{{1}}") {
		return marketing.Template{}, false
	}
	if containsPrice(d.HeaderText, body, d.Footer) {
		return marketing.Template{}, false
	}
	t := newBrainTemplate(wsID, capabilityID, recID, d.Name, body, d.Footer, d.Buttons)
	if marketing.ValidateOwnerTemplate(t) != nil {
		return marketing.Template{}, false
	}
	if containsPrice(t.Header, t.Body, t.Footer) {
		return marketing.Template{}, false
	}
	return t, true
}

// codeDefaultBrainTemplate builds the guaranteed price-free fallback template for a
// capability (used on a persistent price hit, a throttle, or a model error).
func codeDefaultBrainTemplate(wsID, capabilityID, recID string) marketing.Template {
	d := brainDefaultFor(capabilityID)
	return newBrainTemplate(wsID, capabilityID, recID, "brain_"+capabilityID, d.body, "", d.buttons)
}
