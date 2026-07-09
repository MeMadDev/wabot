package website

// The SITE-PLAN composition engine (WEBSITE_AI_V2 AI-1, plan §3). Generation v2 stops
// being a copywriter filling 7 fixed slots: the model emits a SITE PLAN — a curated
// look id, a recommended template, an ORDERED section list (type + preset + copy +
// text-only blocks) and business/seo — and THIS file composes a Config from it
// server-side, using ONLY the trusted S8 apply primitives:
//
//	look_id  → applyLookToTheme   (the palette is OURS — the model never writes a colour)
//	template → TemplateExists      (closed set; the owner's explicit pick wins — see below)
//	section  → presetSection seed → applySectionSettings / mergeBlockSettings overlay
//	           (registry-declared ids only; everything else is dropped)
//	then     → the ONE Config.Validate a human edit runs (the identical cage)
//
// ZERO new sanitizer code lives here — every AI value flows through the same
// normalize/ValidateValue/apply-look path the chat assistant proved (assist_ops.go).

import (
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
)

// defaultTemplateID is the last-resort template when neither the owner nor the AI
// supplied a usable pick (the "safe first website" general template).
const defaultTemplateID = "classic-store"

// sitePlan is the generation output contract v2 (plan §3): everything the model may
// decide, expressed as closed-set ids + plain copy. Unknown fields are ignored by
// the JSON decoder; unknown ids are dropped/defaulted during compose.
type sitePlan struct {
	LookID   string        `json:"look_id"`
	Template string        `json:"template"`
	Business Business      `json:"business"`
	Sections []planSection `json:"sections"`
	SEO      SEO           `json:"seo"`
}

// planSection is one ordered section of the plan: a registry type + optional preset
// seed, the flat copy fields (the primary contract), extra registry settings, and
// text-only blocks (a price row, a FAQ item) the server maps into typed Blocks.
type planSection struct {
	Type       string         `json:"type"`
	Preset     string         `json:"preset"`
	Heading    string         `json:"heading"`
	Subheading string         `json:"subheading"`
	Body       string         `json:"body"`
	CTA        string         `json:"cta"`
	ProductIDs []int64        `json:"product_ids"`
	Settings   map[string]any `json:"settings"`
	Blocks     []planBlock    `json:"blocks"`
}

// planBlock mirrors Block: a registry block type + its settings. Values are merged
// via mergeBlockSettings (registry-declared ids only) and re-checked by Validate.
type planBlock struct {
	Type     string         `json:"type"`
	Settings map[string]any `json:"settings"`
}

// parsePlan decodes the model's raw output into a sitePlan. A plan with no sections
// at all is unusable (triggers the self-correct retry, same as unparseable JSON).
func parsePlan(raw string) (sitePlan, error) {
	var p sitePlan
	if err := json.Unmarshal([]byte(stripJSONFence(raw)), &p); err != nil {
		return sitePlan{}, err
	}
	if len(p.Sections) == 0 {
		return sitePlan{}, errors.New("plan has no sections")
	}
	return p, nil
}

// composePlan turns a parsed site plan into a Config. Purely structural — every
// value it writes is re-checked by cfg.Validate in Generate (the caller), exactly
// like an assistant op or a human edit. Sections beyond maxSections are dropped
// (the recipe orders conversion-critical sections first, so the first 12 win).
func composePlan(p sitePlan, in GenerateInput, validIDs map[int64]bool) Config {
	template := resolveTemplateChoice(in, p.Template)
	cfg := Config{
		Template: template,
		Theme:    resolveThemeChoice(in, p.LookID, template),
		Business: p.Business,
		SEO:      p.SEO,
	}
	// NEW sites get the refreshed template designs (WEBSITE_TEMPLATE_REFRESH). Existing
	// stores never re-enter Generate, so they stay v1 = today's render (freeze-safe).
	cfg.Theme.TemplateVersion = TemplateVersionCurrent
	for _, ps := range p.Sections {
		if len(cfg.Sections) >= maxSections {
			break
		}
		s, ok := composeSection(ps, validIDs)
		if !ok {
			// Unknown type → drop the section, never fail the generation (the rest
			// of the plan is still good; the India-P0 floor completes the site).
			slog.Debug("website compose: dropped unknown section type", "type", ps.Type)
			continue
		}
		cfg.Sections = append(cfg.Sections, s)
	}
	return cfg
}

// composeSection builds one section: seed from the trusted registry preset (unknown
// preset → the type's first preset, same as the assistant's add_section), replace
// the starter blocks with the AI's when provided (mapped through the registry block
// defs — unknown block types/settings are dropped), then overlay the AI's settings
// and flat copy via applySectionSettings. Returns ok=false for an unknown type.
func composeSection(ps planSection, validIDs map[int64]bool) (Section, bool) {
	def, ok := SectionDefByType(ps.Type)
	if !ok {
		return Section{}, false
	}
	s := presetSection(def, ps.Preset)
	if len(ps.Blocks) > 0 {
		// The AI wrote real block content for this business → it REPLACES the
		// preset's generic starter blocks (a salon's actual price rows, not ours).
		blocks := make([]Block, 0, len(ps.Blocks))
		for _, pb := range ps.Blocks {
			bd, ok := def.blockDef(pb.Type)
			if !ok {
				continue // unknown block type → drop
			}
			blk := Block{Type: pb.Type}
			mergeBlockSettings(&blk, bd, pb.Settings) // registry-declared setting ids only
			blocks = append(blocks, blk)
		}
		// If every AI block was unknown, keep the preset's starter blocks so the
		// section never renders empty (the add-section contract).
		if len(blocks) > 0 {
			s.Blocks = blocks
		}
	}
	// Overlay order: registry settings first, then the flat copy fields (the flat
	// fields are the primary contract in the prompt, so they win on a conflict).
	// applySectionSettings routes each key to the right home (flat field vs the
	// registry-validated Settings map) and drops unknown ids — the S8 path verbatim.
	applySectionSettings(&s, ps.Settings)
	applySectionSettings(&s, flatOverlay(ps, validIDs))
	return s, true
}

// flatOverlay maps a plan section's non-empty flat copy fields into the settings-map
// shape applySectionSettings consumes. Product ids are filtered to the real catalogue
// here (filterIDs) AND again by Validate — the model can never invent a product.
func flatOverlay(ps planSection, validIDs map[int64]bool) map[string]any {
	m := map[string]any{}
	if strings.TrimSpace(ps.Heading) != "" {
		m["heading"] = ps.Heading
	}
	if strings.TrimSpace(ps.Subheading) != "" {
		m["subheading"] = ps.Subheading
	}
	if strings.TrimSpace(ps.Body) != "" {
		m["body"] = ps.Body
	}
	if strings.TrimSpace(ps.CTA) != "" {
		m["cta"] = ps.CTA
	}
	if ids := filterIDs(ps.ProductIDs, validIDs); len(ids) > 0 {
		m["product_ids"] = ids
	}
	return m
}

// resolveTemplateChoice implements the template precedence (plan §4.4):
//
//  1. The owner's EXPLICIT gallery pick always wins (in.Template set and the caller
//     did not opt into AI choice) — exactly today's behaviour.
//  2. Otherwise (no pick, or AllowTemplateChoice) the AI's recommendation is used
//     when it names a real template.
//  3. Unknown/empty AI pick → the caller's in.Template if valid (the wizard default),
//     else the safe general template.
//
// httpapi sets AllowTemplateChoice when the request carried no template (the
// "describe it" path) — the wizard's explicit pick arrives non-empty and wins.
func resolveTemplateChoice(in GenerateInput, aiPick string) string {
	ownerPicked := strings.TrimSpace(in.Template) != "" && !in.AllowTemplateChoice
	if ownerPicked {
		return in.Template
	}
	if TemplateExists(strings.TrimSpace(aiPick)) {
		return strings.TrimSpace(aiPick)
	}
	if TemplateExists(in.Template) {
		return in.Template
	}
	return defaultTemplateID
}

// resolveThemeChoice implements the theme precedence (plan §4.4, mirroring the
// template rule): an EXPLICITLY chosen theme (any gallery preset / colour / font /
// look / schemes on the input) wins, exactly as today (resolveTheme). Only when the
// owner made no pick does the AI's curated look apply — via applyLookToTheme, so the
// palette/fonts/shape come from OUR curatedLooks table, never from the model.
//
// AI-4: when the AI named no usable look AND the scrape extracted brand colours,
// the brand fills the gap — snap to the nearest curated look (palette still OURS),
// else the caged brand scheme (brandTheme — through the same normalizeSchemes/
// clampContrast path a human save runs; never a raw colour).
//
// Coherence map (§5): with no owner theme, no usable AI look and no brand signal, the
// theme is seeded from the CHOSEN TEMPLATE's curated default look (DefaultLookForTemplate)
// so a generated site is template-coherent instead of a bare neutral synthesis. Only
// then does it fall back to today's path (Theme.normalize synthesizes the default in
// Validate). Freeze-safe: only NEW generation runs this — existing stores never re-enter.
func resolveThemeChoice(in GenerateInput, lookID, templateID string) Theme {
	if !themeIsZero(in.Theme) {
		return resolveTheme(in.Theme)
	}
	if l, ok := LookByID(strings.TrimSpace(lookID)); ok {
		return applyLookToTheme(Theme{}, l)
	}
	if brand := brandColorsFrom(in); len(brand) > 0 {
		if id, ok := nearestLook(brand); ok {
			if l, ok := LookByID(id); ok {
				return applyLookToTheme(Theme{}, l)
			}
		}
		if t, ok := brandTheme(brand); ok {
			return t
		}
	}
	if l, ok := DefaultLookForTemplate(templateID); ok {
		return applyLookToTheme(Theme{}, l)
	}
	return resolveTheme(in.Theme)
}

// themeIsZero reports whether the owner made NO explicit theme choice (the wizard's
// gallery pick arrives as a preset/colours; the editor's as a look/schemes).
func themeIsZero(t Theme) bool {
	return t.Preset == "" && t.Primary == "" && t.Accent == "" && t.Font == "" &&
		t.Look == "" && len(t.Schemes) == 0
}
