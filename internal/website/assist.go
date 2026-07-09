package website

// The AI CHAT-TO-EDIT assistant (WEBSITE_V4 S8). An owner types a plain-language
// instruction ("make the hero about my Diwali offer", "add a price list", "warmer
// colours") and the model returns a small set of TYPED OPERATIONS. The server applies
// each op to the passed config using its OWN trusted logic, then runs the EXACT SAME
// Config.Validate() + Setting.ValidateValue() a human edit runs.
//
// THE SECURITY MODEL (the whole point):
//   - The model never writes HTML/CSS/URLs/colours as free strings. It emits ops from a
//     closed vocabulary; the server owns how each op mutates the config.
//   - Section content added by add_section comes from the trusted REGISTRY PRESET, not the
//     model. set_products takes IDS ONLY, filtered to the real workspace catalogue (no
//     invented products or prices). apply_look names a curated look; the palette is ours.
//   - Every applied value flows through Config.Validate → the SAME sanitizers as a human
//     edit: safeColor (CSS-injection cage), safeImageURL, safeEmbedURL / safeYouTubeEmbed /
//     safeInstagramEmbed (iframe cages), contrast auto-clamp, the font/preset allow-lists, the
//     length caps, the 12-section cap, the 256KB cap, unknown-section-type drop,
//     unknown-setting/option drop.
//   - Copy/text fields (headings, body, taglines) are TRIM + CAP only server-side — there is
//     NO text sanitizer. They are XSS-safe because the storefront renders them as ESCAPED TEXT
//     (React auto-escaping); JSON-LD/SEO escaping is the frontend renderer's job, not this
//     layer's. So the honest guarantee for text is "stored as inert data, rendered escaped".
//   - Money (Commerce) and the template (code) have NO op — they are structurally
//     unreachable by the assistant, and re-pinned to the current config before validation.
//
// So the assistant can NEVER produce a config a human editor couldn't, and prompt-injection
// inside the instruction cannot smuggle a script / foreign URL / bad colour / bad embed past
// Validate. The instruction is DATA to the model; the OUTPUT is Validate-caged. Proven by
// assist_test.go (every AI-injectable field is neutralized or rejected).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/memaddev/wabot/internal/llm"
)

// Response statuses (the frontend switches on these — never a silent hallucination).
const (
	StatusApplied = "applied" // ops applied + validated → a new draft config
	StatusClarify = "clarify" // the request was ambiguous → a question (no mutation)
	StatusRefused = "refused" // impossible/unsafe, or we couldn't build a valid result
	StatusSuggest = "suggest" // a proposal of sections to add (no mutation)
)

// Op kind discriminators — the closed vocabulary the model may emit.
const (
	opEditSection    = "edit_section"
	opAddSection     = "add_section"
	opReorderSection = "reorder_section"
	opRemoveSection  = "remove_section"
	opToggleVisible  = "toggle_visible"
	opEditBlock      = "edit_block"
	opSetProducts    = "set_products"
	opEditTheme      = "edit_theme"
	opApplyLook      = "apply_look"
	opEditBusiness   = "edit_business"
	opEditSEO        = "edit_seo"
	opSuggest        = "suggest"
	opClarify        = "clarify"
	opRefuse         = "refuse"
)

const (
	// maxInstruction bounds the free-text instruction (server-capped; anti-abuse + token
	// budget). The client should also cap it (§8: ≤500 chars).
	maxInstruction = 500
	// maxAssistAttempts is 1 call + ≤1 self-correct (mirrors Generate).
	maxAssistAttempts = 2
	maxSuggestions    = 6
	maxAssistReason   = 160
	maxClarifyLen     = 200
	maxClarifyOptions = 5
	maxSummaryBullets = 10
	maxSummaryLen     = 200
	// maxAssistProducts bounds how many catalogue rows we name to the model (token budget).
	maxAssistProducts = 80
	// maxAssistOps caps the ops in one output (robustness — an absurd batch is truncated).
	maxAssistOps = 50
)

// ErrAssistInput is a caller/input error (→ HTTP 400). A provider/network failure is
// returned wrapped (→ 502). A model that can't produce a usable result after retries is
// NOT an error — it returns a graceful StatusRefused result (HTTP 200).
var ErrAssistInput = errors.New("invalid assist request")

const assistRefusalMessage = "Sorry, I couldn't make that change. Please try rephrasing your request."

// AssistScope tells the model which section the owner is focused on (a hint, not a lock —
// ops still carry their own indexes). Nil = whole-site view.
type AssistScope struct {
	SectionIndex *int `json:"section_index"`
}

// AssistInput is everything one assist turn needs. State travels IN the config (not a chat
// log), which bounds tokens and keeps multi-turn coherent; PrevQuestion carries the last
// clarify question so a follow-up answer has context.
type AssistInput struct {
	Instruction  string
	Scope        *AssistScope
	Current      Config
	Products     []ProductRef
	PrevQuestion string
}

// AssistChanged tells the editor what to highlight after an applied edit.
type AssistChanged struct {
	SectionIndexes []int `json:"section_indexes"`
	Theme          bool  `json:"theme"`
}

// SectionSuggestion is one proposed section (a suggest result). Type + PresetID are
// registry-validated; the frontend inserts it via its existing preset→section path, so the
// CONTENT is trusted-registry, never model-authored.
type SectionSuggestion struct {
	Type     string `json:"type"`
	Label    string `json:"label"`
	PresetID string `json:"preset_id"`
	Preset   string `json:"preset"`
	Reason   string `json:"reason"`
}

// AssistResult is the discriminated response. Only the fields for Status are populated.
type AssistResult struct {
	Status      string              `json:"status"`
	Config      *Config             `json:"config,omitempty"`  // applied: the validated new draft
	Summary     []string            `json:"summary,omitempty"` // applied: plain-language bullets
	Changed     *AssistChanged      `json:"changed,omitempty"` // applied: what to highlight
	Question    string              `json:"question,omitempty"`
	Options     []string            `json:"options,omitempty"`
	Message     string              `json:"message,omitempty"`     // refused
	Suggestions []SectionSuggestion `json:"suggestions,omitempty"` // suggest
}

// assistOp is one typed operation. A single flat struct (only the fields for its "op" are
// read) keeps decoding trivial; unknown fields are ignored, unknown ops are dropped.
type assistOp struct {
	Op string `json:"op"`

	Index        int   `json:"index"`         // edit_section / remove_section / toggle_visible
	SectionIndex int   `json:"section_index"` // edit_block / set_products
	BlockIndex   *int  `json:"block_index"`   // edit_block (nil = add a block)
	From         int   `json:"from"`          // reorder_section
	To           int   `json:"to"`            // reorder_section
	Visible      *bool `json:"visible"`       // toggle_visible

	Type   string `json:"type"`    // add_section / edit_block (new block type)
	Preset string `json:"preset"`  // add_section (preset id)
	LookID string `json:"look_id"` // apply_look

	ProductIDs []int64        `json:"product_ids"` // set_products (IDS ONLY)
	Settings   map[string]any `json:"settings"`    // edit_section/edit_block/edit_theme/edit_business/edit_seo

	Sections []suggestItem `json:"sections"` // suggest
	Question string        `json:"question"` // clarify
	Options  []string      `json:"options"`  // clarify
	Reason   string        `json:"reason"`   // refuse
}

type suggestItem struct {
	Type   string `json:"type"`
	Reason string `json:"reason"`
}

// assistOutput is the JSON envelope the model returns. Only the ops are read — the applied
// SUMMARY is built server-side from the ops that truly applied (so it can never over-claim a
// skipped op), never from a model-authored summary field.
type assistOutput struct {
	Ops []assistOp `json:"ops"`
}

// Assist runs one chat-to-edit turn: build the ops prompt, call the model, apply the ops,
// and Validate. Generator→Validator→self-correct (≤2 attempts). It returns a discriminated
// AssistResult. A provider error is returned (→502); an unusable model output degrades to a
// graceful StatusRefused (never a silent bad edit).
func Assist(ctx context.Context, provider llm.Provider, in AssistInput) (AssistResult, int, error) {
	instruction := trim(in.Instruction, maxInstruction)
	if instruction == "" {
		return AssistResult{}, 0, fmt.Errorf("%w: instruction is required", ErrAssistInput)
	}
	in.Instruction = instruction
	validIDs := productIDSet(in.Products)

	system := assistSystemFull // the S8 contract + the AI-3 pattern/guidance enrichments
	user := buildAssistUser(in)

	var totalTokens int
	for attempt := 1; attempt <= maxAssistAttempts; attempt++ {
		raw, tokens, perr := provider.GenerateJSON(ctx, system, nil, user)
		totalTokens += tokens
		if perr != nil {
			return AssistResult{}, totalTokens, fmt.Errorf("assist: %w", perr)
		}
		out, oerr := parseAssistOutput(raw)
		if oerr != nil {
			user = assistRetryMsg(oerr)
			continue
		}
		// A terminal op (clarify/suggest/refuse) means "no mutation" — honor it as-is.
		if term, ok := terminalResult(out); ok {
			return term, totalTokens, nil
		}
		res, aerr := applyOps(out, in.Current, validIDs)
		if aerr == nil {
			return res, totalTokens, nil
		}
		user = assistRetryMsg(aerr)
	}
	// Couldn't produce a valid, applicable result → graceful refusal (honest failure).
	return AssistResult{Status: StatusRefused, Message: assistRefusalMessage}, totalTokens, nil
}

func assistRetryMsg(err error) string {
	return fmt.Sprintf("Your previous output could not be applied (%v). Re-read the rules and the "+
		"available ops, and output ONLY the JSON object with valid ops.", err)
}

// parseAssistOutput strips any code fence and decodes the ops envelope. An empty ops list is
// treated as unusable (triggers self-correct / refusal).
func parseAssistOutput(raw string) (assistOutput, error) {
	var out assistOutput
	if err := json.Unmarshal([]byte(stripJSONFence(raw)), &out); err != nil {
		return assistOutput{}, err
	}
	if len(out.Ops) == 0 {
		return assistOutput{}, errors.New("no ops")
	}
	// Robustness: cap an absurd batch so a runaway output can't drive a huge apply loop
	// (each op is O(1), but this bounds worst-case work + keeps the applied summary sane).
	if len(out.Ops) > maxAssistOps {
		out.Ops = out.Ops[:maxAssistOps]
	}
	return out, nil
}

// terminalResult returns the non-mutating result if the model emitted a clarify/suggest/
// refuse op (the first one wins). Content is caged: suggest types are registry-checked, all
// display text is trimmed.
func terminalResult(out assistOutput) (AssistResult, bool) {
	for _, op := range out.Ops {
		switch op.Op {
		case opSuggest:
			return AssistResult{Status: StatusSuggest, Suggestions: cageSuggestions(op.Sections)}, true
		case opClarify:
			q := trim(op.Question, maxClarifyLen)
			if q == "" {
				continue
			}
			return AssistResult{Status: StatusClarify, Question: q, Options: cageOptions(op.Options)}, true
		case opRefuse:
			return AssistResult{Status: StatusRefused, Message: refusalOr(op.Reason)}, true
		}
	}
	return AssistResult{}, false
}

// opOutcome is the result of applying one op: whether it applied, the section indexes it
// touched (for highlighting), whether it changed the theme, a plain-language bullet describing
// the REAL change, and whether an add was skipped only because the page is at the section cap.
type opOutcome struct {
	applied bool
	touched []int
	theme   bool
	bullet  string
	capHit  bool
}

// applyOps clones the current config, applies each mutation op with the server's own trusted
// logic, re-pins the money/code guardrails, then runs the FULL Config.Validate. The summary is
// built ONLY from ops that ACTUALLY applied — a silently-skipped op (bad index, at the section
// cap) never appears, so the owner is never told a change happened that didn't (honesty). If
// nothing applied because the page is full, it returns specific guidance, not a generic refusal.
func applyOps(out assistOutput, current Config, validIDs map[int64]bool) (AssistResult, error) {
	candidate, err := deepCopyConfig(current)
	if err != nil {
		return AssistResult{}, err
	}
	touched := map[int]bool{}
	themeChanged := false
	capHit := false
	var bullets []string
	for _, op := range out.Ops {
		oc := applyOne(&candidate, op, validIDs)
		capHit = capHit || oc.capHit
		if !oc.applied {
			continue // an op we couldn't apply (bad index/type/cap) is skipped, not fatal
		}
		for _, i := range oc.touched {
			touched[i] = true
		}
		themeChanged = themeChanged || oc.theme
		if oc.bullet != "" {
			bullets = append(bullets, oc.bullet)
		}
	}
	if len(bullets) == 0 {
		// Nothing applied. An add blocked by the 12-section cap gets specific guidance
		// (deterministic — never the generic refusal for a full page). Otherwise self-correct.
		if capHit {
			return AssistResult{Status: StatusRefused, Message: pageFullMessage()}, nil
		}
		return AssistResult{}, errors.New("no applicable changes")
	}
	// GUARDRAIL: the assistant never touches money (Commerce) or the template (code). No op
	// writes them, but re-pin from the source config before validation as belt-and-suspenders.
	candidate.Template = current.Template
	candidate.Commerce = current.Commerce
	if err := candidate.Validate(TemplateExists, validIDs); err != nil {
		return AssistResult{}, err
	}
	return AssistResult{
		Status:  StatusApplied,
		Config:  &candidate,
		Summary: cageSummary(bullets),
		Changed: &AssistChanged{SectionIndexes: sortedInts(touched), Theme: themeChanged},
	}, nil
}

// applyOne applies a single op to c and returns its outcome (see opOutcome). Every value it
// writes is re-checked by Config.Validate afterwards, so this stays purely structural; the
// bullet it returns describes only what it actually did.
func applyOne(c *Config, op assistOp, validIDs map[int64]bool) opOutcome {
	switch op.Op {
	case opEditSection:
		if !validIndex(op.Index, len(c.Sections)) {
			return opOutcome{}
		}
		applySectionSettings(&c.Sections[op.Index], op.Settings)
		return opOutcome{applied: true, touched: []int{op.Index},
			bullet: "Updated the " + sectionLabelOf(c.Sections[op.Index].Type) + " section"}

	case opAddSection:
		def, ok := SectionDefByType(op.Type)
		if !ok {
			return opOutcome{}
		}
		if len(c.Sections) >= maxSections {
			return opOutcome{capHit: true} // page full → specific guidance in applyOps
		}
		c.Sections = append(c.Sections, presetSection(def, op.Preset))
		return opOutcome{applied: true, touched: []int{len(c.Sections) - 1},
			bullet: "Added a " + sectionLabelOf(def.Type) + " section"}

	case opReorderSection:
		n := len(c.Sections)
		if !validIndex(op.From, n) || !validIndex(op.To, n) || op.From == op.To {
			return opOutcome{}
		}
		moveSection(c, op.From, op.To)
		return opOutcome{applied: true, touched: []int{op.From, op.To}, bullet: "Reordered your sections"}

	case opRemoveSection:
		if !validIndex(op.Index, len(c.Sections)) {
			return opOutcome{}
		}
		label := sectionLabelOf(c.Sections[op.Index].Type) // capture before removal
		c.Sections = append(c.Sections[:op.Index], c.Sections[op.Index+1:]...)
		return opOutcome{applied: true, touched: []int{op.Index}, bullet: "Removed the " + label + " section"}

	case opToggleVisible:
		if !validIndex(op.Index, len(c.Sections)) || op.Visible == nil {
			return opOutcome{}
		}
		c.Sections[op.Index].Visible = *op.Visible
		verb := "Hid"
		if *op.Visible {
			verb = "Showed"
		}
		return opOutcome{applied: true, touched: []int{op.Index},
			bullet: verb + " the " + sectionLabelOf(c.Sections[op.Index].Type) + " section"}

	case opSetProducts:
		if !validIndex(op.SectionIndex, len(c.Sections)) {
			return opOutcome{}
		}
		// IDS ONLY, filtered to the real catalogue → the model can never invent a product
		// or a price. Validate filters again defensively.
		c.Sections[op.SectionIndex].ProductIDs = filterIDs(op.ProductIDs, validIDs)
		return opOutcome{applied: true, touched: []int{op.SectionIndex},
			bullet: "Updated the products shown in the " + sectionLabelOf(c.Sections[op.SectionIndex].Type) + " section"}

	case opEditBlock:
		if !validIndex(op.SectionIndex, len(c.Sections)) || !applyEditBlock(&c.Sections[op.SectionIndex], op) {
			return opOutcome{}
		}
		return opOutcome{applied: true, touched: []int{op.SectionIndex},
			bullet: "Updated the " + sectionLabelOf(c.Sections[op.SectionIndex].Type) + " section"}

	case opEditTheme:
		if !applyThemeSettings(c, op.Settings) {
			return opOutcome{}
		}
		return opOutcome{applied: true, theme: true, bullet: "Updated your colours, fonts & style"}

	case opApplyLook:
		l, ok := LookByID(op.LookID)
		if !ok {
			return opOutcome{}
		}
		c.Theme = applyLookToTheme(c.Theme, l)
		return opOutcome{applied: true, theme: true, bullet: "Switched to the " + l.Name + " look"}

	case opEditBusiness:
		if !applyStructSettings(&c.Business, op.Settings) {
			return opOutcome{}
		}
		return opOutcome{applied: true, bullet: "Updated your business details"}

	case opEditSEO:
		if !applyStructSettings(&c.SEO, op.Settings) {
			return opOutcome{}
		}
		return opOutcome{applied: true, bullet: "Updated your search & SEO settings"}
	}
	return opOutcome{}
}

// sectionLabelOf returns a section type's human label (registry), or the raw type as a fallback.
func sectionLabelOf(t string) string {
	if def, ok := SectionDefByType(t); ok {
		return def.Label
	}
	return t
}

// pageFullMessage is the specific guidance when an add is blocked by the section cap.
func pageFullMessage() string {
	return fmt.Sprintf("Your page is full (%d sections). Tell me which one to remove and I'll make room.", maxSections)
}
