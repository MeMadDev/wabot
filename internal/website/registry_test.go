package website

import (
	"strings"
	"testing"
)

// The registry is the single source of truth shared Go↔TS. These tests are its
// contract guard: a malformed registry, an unknown setting kind, an over-count
// block, or an invalid preset must fail CI, never ship.

func TestValidateRegistry_WellFormed(t *testing.T) {
	if err := ValidateRegistry(); err != nil {
		t.Fatalf("registry is not well-formed: %v", err)
	}
	// All 7 legacy types present + flagged Legacy.
	want := []string{"hero", "services", "gallery", "about", "testimonials", "contact", "cta"}
	for _, typ := range want {
		d, ok := SectionDefByType(typ)
		if !ok {
			t.Errorf("legacy type %q missing from registry", typ)
			continue
		}
		if !d.Legacy {
			t.Errorf("type %q should be flagged Legacy", typ)
		}
		if len(d.Presets) == 0 {
			t.Errorf("type %q has no preset (add-section contract)", typ)
		}
	}
	if HasSectionType("bogus") {
		t.Error("unknown type reported as known")
	}
}

func TestRegistryView_ExposesKindsAndSections(t *testing.T) {
	v := Registry()
	if len(v.Sections) != len(sectionRegistry) {
		t.Errorf("view has %d sections, want %d", len(v.Sections), len(sectionRegistry))
	}
	if len(v.SettingKinds) != len(settingKinds) {
		t.Errorf("view exposes %d kinds, want %d", len(v.SettingKinds), len(settingKinds))
	}
}

func TestSettingValidateValue_UnknownKindRejected(t *testing.T) {
	st := Setting{ID: "x", Kind: SettingKind("totally-made-up")}
	if _, err := st.ValidateValue("v"); err == nil {
		t.Fatal("expected unknown setting kind to be rejected")
	}
}

func TestSettingValidateValue_ByKind(t *testing.T) {
	// text trims to MaxLen
	long := strings.Repeat("a", 10)
	got, err := Setting{ID: "h", Kind: KindText, MaxLen: 4}.ValidateValue(long)
	if err != nil || got.(string) != "aaaa" {
		t.Errorf("text trim: got %q err %v", got, err)
	}
	// text rejects non-string
	if _, err := (Setting{ID: "h", Kind: KindText}).ValidateValue(42); err == nil {
		t.Error("text should reject non-string")
	}
	// select accepts a listed option, rejects others
	sel := Setting{ID: "s", Kind: KindSelect, Options: []Option{{Value: "left"}, {Value: "right"}}}
	if _, err := sel.ValidateValue("left"); err != nil {
		t.Errorf("select should accept a listed option: %v", err)
	}
	if _, err := sel.ValidateValue("center"); err == nil {
		t.Error("select should reject an unlisted option")
	}
	// checkbox requires bool
	if _, err := (Setting{ID: "c", Kind: KindCheckbox}).ValidateValue("yes"); err == nil {
		t.Error("checkbox should reject non-bool")
	}
	if v, err := (Setting{ID: "c", Kind: KindCheckbox}).ValidateValue(true); err != nil || v.(bool) != true {
		t.Errorf("checkbox true: %v %v", v, err)
	}
	// range clamps to [Min,Max]
	rng := Setting{ID: "r", Kind: KindRange, Min: 0, Max: 100}
	if v, _ := rng.ValidateValue(float64(250)); v.(float64) != 100 {
		t.Errorf("range should clamp to max, got %v", v)
	}
	if v, _ := rng.ValidateValue(float64(-5)); v.(float64) != 0 {
		t.Errorf("range should clamp to min, got %v", v)
	}
	// url drops a non-http(s) scheme (XSS guard)
	if v, _ := (Setting{ID: "u", Kind: KindURL}).ValidateValue("javascript:alert(1)"); v.(string) != "" {
		t.Errorf("url should drop javascript: scheme, got %q", v)
	}
	if v, _ := (Setting{ID: "u", Kind: KindURL}).ValidateValue("https://x.test/a"); v.(string) != "https://x.test/a" {
		t.Errorf("url should keep https, got %q", v)
	}
	// product_list caps to MaxItems
	pl := Setting{ID: "p", Kind: KindProductList, MaxItems: 2}
	v, _ := pl.ValidateValue([]any{float64(1), float64(2), float64(3)})
	if ids := v.([]int64); len(ids) != 2 {
		t.Errorf("product_list should cap to MaxItems, got %v", ids)
	}
}

func TestSettingValidateValue_ImageFocalPoint(t *testing.T) {
	st := Setting{ID: "img", Kind: KindImage}
	// bare string → {url}
	iv := st.mustImage(t, "https://cdn.test/a.jpg")
	if iv.URL != "https://cdn.test/a.jpg" {
		t.Errorf("image string url: %q", iv.URL)
	}
	// javascript: dropped
	if iv := st.mustImage(t, "javascript:alert(1)"); iv.URL != "" {
		t.Errorf("image should drop unsafe url, got %q", iv.URL)
	}
	// object with focal point, clamped to [0,1]
	iv = st.mustImage(t, map[string]any{"url": "https://cdn.test/b.jpg", "focal_x": 1.5, "focal_y": -0.2})
	if iv.FocalX != 1 || iv.FocalY != 0 {
		t.Errorf("focal not clamped: %+v", iv)
	}
}

func (st Setting) mustImage(t *testing.T, v any) ImageValue {
	t.Helper()
	got, err := st.ValidateValue(v)
	if err != nil {
		t.Fatalf("image ValidateValue: %v", err)
	}
	iv, ok := got.(ImageValue)
	if !ok {
		t.Fatalf("expected ImageValue, got %T", got)
	}
	return iv
}

// validatePreset is the "Add section" safety net. Prove it catches a broken preset
// (proving the registry can carry + police richer typed blocks — S4's target).
func TestValidatePreset_RejectsBadPresets(t *testing.T) {
	def := SectionDef{
		Type: "demo",
		Settings: []Setting{
			{ID: "heading", Kind: KindText, MaxLen: 20},
			{ID: "align", Kind: KindSelect, Options: []Option{{Value: "left"}, {Value: "right"}}},
		},
		Blocks: []BlockDef{{
			Type: "item", Max: 2,
			Settings: []Setting{{ID: "body", Kind: KindText, MaxLen: 40}},
		}},
	}
	// Valid preset passes.
	good := Preset{ID: "ok", Settings: map[string]any{"heading": "Hi", "align": "left"},
		Blocks: []PresetBlock{{Type: "item", Settings: map[string]any{"body": "x"}}}}
	if err := def.validatePreset(good); err != nil {
		t.Fatalf("valid preset rejected: %v", err)
	}
	// Unknown setting.
	if err := def.validatePreset(Preset{ID: "bad", Settings: map[string]any{"nope": "x"}}); err == nil {
		t.Error("preset with unknown setting should fail")
	}
	// Bad select value.
	if err := def.validatePreset(Preset{ID: "bad", Settings: map[string]any{"align": "center"}}); err == nil {
		t.Error("preset with invalid select value should fail")
	}
	// Unknown block type.
	if err := def.validatePreset(Preset{ID: "bad", Blocks: []PresetBlock{{Type: "ghost"}}}); err == nil {
		t.Error("preset with unknown block should fail")
	}
	// Too many blocks (exceeds Max=2).
	over := Preset{ID: "bad", Blocks: []PresetBlock{{Type: "item"}, {Type: "item"}, {Type: "item"}}}
	if err := def.validatePreset(over); err == nil {
		t.Error("preset exceeding block max should fail")
	}
}
