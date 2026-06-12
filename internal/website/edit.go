package website

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/memaddev/wabot/internal/llm"
)

// maxInstruction bounds the owner's free-text edit request (anti-abuse + token
// budget). The handler should also cap it.
const maxInstruction = 600

// EditSectionInput is everything the single-section AI edit needs. Only ONE section
// is sent to the model (not the whole site), so the call stays tiny and the change
// surgical. The model returns CONTENT for that section only — never HTML/layout.
type EditSectionInput struct {
	Section         Section      // the current section to revise
	Instruction     string       // the owner's request ("make the headline shorter and punchier")
	BusinessName    string       // context so copy stays on-brand
	BusinessAbout   string       // context (tone)
	Products        []ProductRef // catalogue (so it can pick relevant product_ids for services/gallery)
	ValidProductIDs map[int64]bool
}

// editMetaPrompt teaches the LLM to revise ONE section's text content per the
// owner's instruction — never HTML/CSS, never a different section type.
const editMetaPrompt = `You are editing ONE section of a small business website. You write the section's
TEXT CONTENT only — never HTML, CSS, code, layout, colours, or image URLs. A fixed template renders it.

You are given the current section as JSON and the owner's instruction. Apply the instruction and output
ONLY the revised section as a JSON object (no prose, no code fences), KEEPING THE SAME "type":

{ "type":"<same type>", "heading":"...", "subheading":"...", "body":"...", "cta":"...",
  "product_ids":[<ids from the PRODUCTS list, if relevant>], "items":[{"body":"...","author":"..."}] }

RULES:
- Keep the SAME section "type" as the input. Only include fields that make sense for this type.
- Genuinely follow the instruction: if it asks to shorten, shorten; if punchier, rewrite with energy;
  if a different tone, adopt it. Make a real, visible change.
- "product_ids" MUST be ids from the PRODUCTS list provided (or omit). NEVER invent products or prices.
- NEVER output image URLs, links, colours, fonts, HTML, or markdown. Plain text only.
- Keep copy tight and mobile-friendly, on-brand for THIS specific business. No placeholders, no lorem.`

// EditSection runs one bounded LLM call to revise a single section per the owner's
// instruction, then validates/trims the result deterministically. Returns the
// revised section, tokens used, and an error only if no usable section came back.
// The section type + visibility are forced to the original (the model may not turn
// a hero into a gallery, or silently hide a section).
func EditSection(ctx context.Context, provider llm.Provider, in EditSectionInput) (Section, int, error) {
	if provider == nil {
		return Section{}, 0, fmt.Errorf("no LLM provider configured")
	}
	if !SectionTypeKnown(in.Section.Type) {
		return Section{}, 0, fmt.Errorf("cannot edit unknown section type %q", in.Section.Type)
	}
	instr := strings.TrimSpace(in.Instruction)
	if instr == "" {
		return Section{}, 0, fmt.Errorf("instruction is required")
	}
	if len(instr) > maxInstruction {
		instr = instr[:maxInstruction]
	}

	raw, tokens, err := provider.GenerateJSON(ctx, editMetaPrompt, nil, buildEditMessage(in, instr))
	if err != nil {
		return Section{}, tokens, fmt.Errorf("edit section: %w", err)
	}
	sec, err := parseSection(raw)
	if err != nil {
		return Section{}, tokens, fmt.Errorf("edit section: unusable output: %w", err)
	}
	// Force the original type + visibility + image (the model edits COPY, not the
	// photo), then validate/trim via a temp Config so the same deterministic caps +
	// product-id filtering apply (no HTML, no overflow).
	sec.Type = in.Section.Type
	sec.Visible = in.Section.Visible
	sec.Image = in.Section.Image
	name := strings.TrimSpace(in.BusinessName)
	if name == "" {
		name = "Business"
	}
	tmp := Config{Template: "classic-store", Business: Business{Name: name}, Sections: []Section{sec}}
	if verr := tmp.Validate(TemplateExists, in.ValidProductIDs); verr != nil || len(tmp.Sections) == 0 {
		return Section{}, tokens, fmt.Errorf("edit section: produced an invalid section")
	}
	return tmp.Sections[0], tokens, nil
}

func buildEditMessage(in EditSectionInput, instruction string) string {
	var b strings.Builder
	if name := strings.TrimSpace(in.BusinessName); name != "" {
		fmt.Fprintf(&b, "BUSINESS: %s\n", name)
	}
	if about := strings.TrimSpace(in.BusinessAbout); about != "" {
		fmt.Fprintf(&b, "ABOUT (for tone): %s\n", collapse(about))
	}
	cur, _ := json.Marshal(in.Section)
	fmt.Fprintf(&b, "CURRENT SECTION:\n%s\n\n", string(cur))
	if len(in.Products) > 0 && (in.Section.Type == "services" || in.Section.Type == "gallery") {
		b.WriteString("PRODUCTS (use these ids in product_ids; never invent):\n")
		for _, p := range in.Products {
			fmt.Fprintf(&b, "- id=%d: %s", p.ID, p.Name)
			if p.Category != "" {
				b.WriteString(" [" + p.Category + "]")
			}
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "INSTRUCTION FROM THE OWNER:\n%s\n", instruction)
	return b.String()
}

func parseSection(raw string) (Section, error) {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "```") {
		s = strings.TrimPrefix(s, "```")
		s = strings.TrimPrefix(s, "json")
		s = strings.TrimPrefix(s, "JSON")
		if i := strings.LastIndex(s, "```"); i >= 0 {
			s = s[:i]
		}
		s = strings.TrimSpace(s)
	}
	var sec Section
	if err := json.Unmarshal([]byte(s), &sec); err != nil {
		return Section{}, err
	}
	return sec, nil
}
