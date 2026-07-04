package importer

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/memaddev/wabot/internal/llm"
)

// Optional LLM enhancement — strictly LINGUISTIC work per the research dividing
// line ("anything numeric is code; anything linguistic is Gemini"): normalize
// messy source categories into a small consistent set and flag services
// (bookable) vs products. Prices, stock, images, variants are NEVER touched.
// The pipeline is fully functional with provider == nil; any error here is
// logged by the caller and ignored (generate→validate: bad output = no change).

// enhanceMaxItems bounds the single enhancement call's input (token frugality —
// TOKENS.md; category patterns repeat, so a sample normalizes the whole set).
const enhanceMaxItems = 40

const enhanceSystemPrompt = `You clean up an imported product catalogue for an Indian small business.
You are given numbered items (name — current category — description snippet).
Return STRICT JSON: {"items":[{"i":<number>,"category":"<short Title Case category>","kind":"product"|"service"}]}
Rules:
- Normalize categories into a SMALL consistent set (merge near-duplicates like "tees"/"T-Shirts"; short labels, Title Case, max 30 characters). Keep a sensible existing category rather than inventing new ones.
- kind is "service" ONLY for bookable services (haircut, consultation, class, repair); physical goods are "product".
- Include every item exactly once. No other keys, no prose.`

type enhanceItem struct {
	I        int    `json:"i"`
	Category string `json:"category"`
	Kind     string `json:"kind"`
}

// enhanceCatalogue applies LLM category/kind normalization to the first
// enhanceMaxItems products in place, then reuses the learned category mapping
// (old→new) across the remainder so one bounded call covers big catalogues.
func enhanceCatalogue(ctx context.Context, provider llm.Provider, items []ImportedProduct) error {
	if provider == nil || len(items) == 0 {
		return nil
	}
	n := len(items)
	if n > enhanceMaxItems {
		n = enhanceMaxItems
	}
	var b strings.Builder
	for i := 0; i < n; i++ {
		desc := items[i].Description
		if r := []rune(desc); len(r) > 120 {
			desc = string(r[:120])
		}
		fmt.Fprintf(&b, "%d. %s — %s — %s\n", i, items[i].Name, items[i].Category, strings.ReplaceAll(desc, "\n", " "))
	}

	raw, _, err := provider.GenerateJSON(ctx, enhanceSystemPrompt, nil, b.String())
	if err != nil {
		return err
	}
	var out struct {
		Items []enhanceItem `json:"items"`
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return fmt.Errorf("enhancement returned invalid JSON: %w", err)
	}

	// Validate + apply; remember the category mapping for the un-sent tail.
	remap := map[string]string{}
	for _, it := range out.Items {
		if it.I < 0 || it.I >= n {
			continue
		}
		cat := strings.TrimSpace(it.Category)
		if cat != "" && len([]rune(cat)) <= 30 {
			if old := strings.ToLower(strings.TrimSpace(items[it.I].Category)); old != "" {
				remap[old] = cat
			}
			items[it.I].Category = cat
		}
		if it.Kind == "service" || it.Kind == "product" {
			items[it.I].Kind = it.Kind
		}
	}
	for i := n; i < len(items); i++ {
		if cat, ok := remap[strings.ToLower(strings.TrimSpace(items[i].Category))]; ok {
			items[i].Category = cat
		}
	}
	return nil
}
