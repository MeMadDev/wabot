package website

// The op-application layer for the AI chat-to-edit assistant (S8). Each function here mutates
// the config STRUCTURALLY for one op; every value it writes is re-checked by Config.Validate
// afterwards (applyOps in assist.go), so this file stays free of ad-hoc sanitizing — the cage
// is the shared Validate. Split out of assist.go to keep each file one concern.

import (
	"encoding/json"
	"sort"
	"strings"
)

// applySectionSettings routes each key of a section-edit to the right home: legacy sections
// render copy from FLAT fields, so heading/subheading/body/cta/image/product_ids go there;
// everything else (and all new-type sections) goes into the Settings map the registry
// validates. Unknown keys are ignored here and re-checked by Validate.
func applySectionSettings(s *Section, settings map[string]any) {
	def, ok := SectionDefByType(s.Type)
	if !ok {
		return
	}
	for k, v := range settings {
		if def.Legacy && isFlatKey(k) {
			switch k {
			case "heading":
				s.Heading = asString(v)
			case "subheading":
				s.Subheading = asString(v)
			case "body":
				s.Body = asString(v)
			case "cta":
				s.CTA = asString(v)
			case "image":
				s.Image = asString(v)
			case "product_ids":
				s.ProductIDs = toInt64Slice(v)
			}
			continue
		}
		if _, known := def.setting(k); !known {
			continue // unknown setting id → drop (defense; Validate also drops it)
		}
		if s.Settings == nil {
			s.Settings = map[string]any{}
		}
		s.Settings[k] = v
	}
}

// applyEditBlock edits an existing block's settings (block_index given) or appends a new
// block of a known type (block_index nil + type). normalizeBlocks (in Validate) enforces the
// per-type max count + per-block setting validation.
func applyEditBlock(s *Section, op assistOp) bool {
	def, ok := SectionDefByType(s.Type)
	if !ok {
		return false
	}
	if op.BlockIndex != nil {
		bi := *op.BlockIndex
		if bi < 0 || bi >= len(s.Blocks) {
			return false
		}
		bd, ok := def.blockDef(s.Blocks[bi].Type)
		if !ok {
			return false
		}
		mergeBlockSettings(&s.Blocks[bi], bd, op.Settings)
		return true
	}
	bd, ok := def.blockDef(op.Type)
	if !ok {
		return false
	}
	blk := Block{Type: op.Type}
	mergeBlockSettings(&blk, bd, op.Settings)
	s.Blocks = append(s.Blocks, blk)
	return true
}

func mergeBlockSettings(b *Block, bd BlockDef, settings map[string]any) {
	for k, v := range settings {
		if _, known := bd.setting(k); !known {
			continue
		}
		if b.Settings == nil {
			b.Settings = map[string]any{}
		}
		b.Settings[k] = v
	}
}

// applyThemeSettings applies an edit_theme op: announcement is a Config-level banner (grouped
// under theme edits in the vocab); the rest partial-merges onto Theme via a JSON round-trip
// (only present keys are set — unknown keys like "template" are silently ignored because
// Theme has no such field). Config.Validate then caps/sanitizes everything (safeColor,
// contrast clamp, font allow-list, token ranges, scheme count/ids).
func applyThemeSettings(c *Config, settings map[string]any) bool {
	if len(settings) == 0 {
		return false
	}
	changed := false
	themeFields := make(map[string]any, len(settings))
	for k, v := range settings {
		if k == "announcement" {
			c.Announcement = asString(v)
			changed = true
			continue
		}
		themeFields[k] = v
	}
	if len(themeFields) > 0 {
		if b, err := json.Marshal(themeFields); err == nil {
			if json.Unmarshal(b, &c.Theme) == nil {
				changed = true
			}
		}
	}
	return changed
}

// applyStructSettings partial-merges a settings map onto a typed struct pointer (Business /
// SEO) via a JSON round-trip. Only fields the struct declares are set — an injected key like
// "template" or "commerce" has nowhere to land, so the assistant can't reach money/code
// through a business/SEO edit. Validate then trims/caps the applied fields.
func applyStructSettings(dst any, settings map[string]any) bool {
	if len(settings) == 0 {
		return false
	}
	b, err := json.Marshal(settings)
	if err != nil {
		return false
	}
	return json.Unmarshal(b, dst) == nil
}

// presetSection builds a section from a trusted REGISTRY preset (content is ours, never the
// model's). Legacy flat copy fields are mapped from the preset settings so a legacy add never
// renders an empty box; new-type sections keep their Settings/Blocks. Validate caps it all.
func presetSection(def SectionDef, presetID string) Section {
	p := def.Presets[0]
	for _, cand := range def.Presets {
		if cand.ID == presetID {
			p = cand
			break
		}
	}
	s := Section{Type: def.Type, Visible: true}
	applySectionSettings(&s, p.Settings)
	for _, pb := range p.Blocks {
		blk := Block{Type: pb.Type}
		for k, v := range pb.Settings {
			if blk.Settings == nil {
				blk.Settings = map[string]any{}
			}
			blk.Settings[k] = v
		}
		s.Blocks = append(s.Blocks, blk)
	}
	return s
}

// applyLookToTheme copies a curated look's schemes + fonts + shape tokens onto the theme
// (mirrors the editor's "apply look"). The legacy anchors are left untouched; Validate
// normalizes the result.
func applyLookToTheme(t Theme, l Look) Theme {
	t.Look = l.ID
	t.Schemes = append([]Scheme(nil), l.Schemes...)
	t.HeadingFont = l.HeadingFont
	t.BodyFont = l.BodyFont
	t.HeadingScale = l.HeadingScale
	t.BodyScale = l.BodyScale
	t.SectionSpacing = l.SectionSpacing
	t.ContentWidth = l.ContentWidth
	cr, bw := l.CornerRadius, l.BorderWidth
	t.CornerRadius = &cr
	t.BorderWidth = &bw
	t.Shadow = l.Shadow
	return t
}

// moveSection moves the section at from to index to (post-removal target), preserving order.
func moveSection(c *Config, from, to int) {
	secs := c.Sections
	s := secs[from]
	secs = append(secs[:from], secs[from+1:]...)
	if to > from {
		to--
	}
	if to < 0 {
		to = 0
	}
	if to > len(secs) {
		to = len(secs)
	}
	rest := append([]Section{s}, secs[to:]...)
	c.Sections = append(secs[:to:to], rest...)
}

// --- cages for terminal / display output ---

func cageSuggestions(items []suggestItem) []SectionSuggestion {
	out := []SectionSuggestion{}
	seen := map[string]bool{}
	for _, it := range items {
		def, ok := SectionDefByType(it.Type)
		if !ok || seen[def.Type] || len(def.Presets) == 0 {
			continue // unknown/duplicate type → drop (the suggest cage)
		}
		seen[def.Type] = true
		p := def.Presets[0]
		out = append(out, SectionSuggestion{
			Type: def.Type, Label: def.Label, PresetID: p.ID, Preset: p.Name,
			Reason: trim(it.Reason, maxAssistReason),
		})
		if len(out) >= maxSuggestions {
			break
		}
	}
	return out
}

func cageOptions(in []string) []string {
	out := []string{}
	for _, s := range in {
		if s = trim(s, maxClarifyLen); s == "" {
			continue
		}
		out = append(out, s)
		if len(out) >= maxClarifyOptions {
			break
		}
	}
	return out
}

// cageSummary trims + de-duplicates the server-built change bullets (two edits to the same
// section collapse to one line) and caps the count, with a safe fallback.
func cageSummary(in []string) []string {
	out := make([]string, 0, len(in))
	seen := map[string]bool{}
	for _, s := range in {
		if s = trim(s, maxSummaryLen); s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
		if len(out) >= maxSummaryBullets {
			break
		}
	}
	if len(out) == 0 {
		out = append(out, "Updated your website.")
	}
	return out
}

func refusalOr(reason string) string {
	if r := trim(reason, maxSummaryLen); r != "" {
		return r
	}
	return assistRefusalMessage
}

// --- small helpers ---

// stripJSONFence removes a leading ```/```json fence (and its closing fence) some models
// wrap JSON in, returning the bare JSON. Shared by Generate + Assist.
func stripJSONFence(raw string) string {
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
	return s
}

// deepCopyConfig returns an independent deep copy (via a JSON round-trip) so op application
// never mutates the caller's config; the throwaway candidate is what Validate mutates.
func deepCopyConfig(c Config) (Config, error) {
	b, err := json.Marshal(c)
	if err != nil {
		return Config{}, err
	}
	var out Config
	if err := json.Unmarshal(b, &out); err != nil {
		return Config{}, err
	}
	return out, nil
}

// productIDSet is the set of catalogue ids (always non-nil so an empty catalogue filters ALL
// ids — the "no invented products" cage — matching the save path).
func productIDSet(refs []ProductRef) map[int64]bool {
	ids := make(map[int64]bool, len(refs))
	for _, p := range refs {
		ids[p.ID] = true
	}
	return ids
}

// filterIDs keeps only ids present in the catalogue (or all when valid is nil), capped.
func filterIDs(ids []int64, valid map[int64]bool) []int64 {
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if valid == nil || valid[id] {
			out = append(out, id)
		}
		if len(out) >= maxProductIDs {
			break
		}
	}
	return out
}

func validIndex(i, n int) bool { return i >= 0 && i < n }

func asString(v any) string { s, _ := v.(string); return s }

func isFlatKey(id string) bool {
	switch id {
	case "heading", "subheading", "body", "cta", "image", "product_ids":
		return true
	}
	return false
}

func sortedInts(m map[int]bool) []int {
	out := make([]int, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Ints(out)
	return out
}
