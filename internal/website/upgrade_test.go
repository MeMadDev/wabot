package website

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// -update regenerates the golden snapshots. Run: go test ./internal/website -run Golden -update
var update = flag.Bool("update", false, "update golden files")

// v1Fixture is a representative pre-registry (v1) config covering ALL 7 legacy
// section types + theme + commerce (with a coupon) + announcement + SEO + blocks
// (testimonial items) + product references. It stands in for a real production
// website_config row (db-architect: exactly 1 live row) so the compat gate can run
// entirely offline — QA should ALSO capture the real prod row into this golden
// before the v2 deploy (ticket 8bbc7b09). Each call returns a fresh, independent
// Config (no shared slices) so callers can validate copies without cross-talk.
// Deliberately carries NO design-system fields (schemes/tokens) — it is a legacy row.
func v1Fixture() Config {
	return Config{
		Template:     "classic-store",
		Theme:        Theme{Preset: "warm-rose", Primary: "#b45309", Accent: "#f59e0b", Font: "Poppins"},
		Announcement: "Festive sale — 20% off this week!",
		Business: Business{
			Name: "Glow Salon", Tagline: "Look good, feel great", About: "A family-run salon since 2015.",
			Phone: "+91 98765 43210", WhatsApp: "+91 98765 43210", Email: "hello@glow.test",
			Address: "12 MG Road, Jaipur", Hours: "Mon-Sat 10am-8pm",
		},
		Commerce: Commerce{
			DeliveryFee: 4000, FreeDeliveryOver: 50000, MinOrder: 10000,
			TaxPercent: 5, TaxLabel: "GST",
			Coupons: []Coupon{{Code: "diwali10", Percent: 10, Active: true}},
		},
		Sections: []Section{
			{Type: "hero", Heading: "Welcome to Glow", Subheading: "Premium care for you", CTA: "Book on WhatsApp",
				Image: "https://cdn.test/hero.jpg", Visible: true},
			{Type: "services", Heading: "Our Services", ProductIDs: []int64{1, 2, 3}, Visible: true},
			{Type: "gallery", Heading: "Our Work", ProductIDs: []int64{2, 3}, Visible: true},
			{Type: "about", Heading: "About Us", Body: "We have served Jaipur for years with warmth.", Visible: true},
			{Type: "testimonials", Heading: "Happy Clients", Visible: true, Items: []SectionItem{
				{Body: "Best salon in town!", Author: "Priya"},
				{Body: "So professional and warm.", Author: "Aarav"},
			}},
			{Type: "contact", Heading: "Visit Us", Subheading: "We'd love to see you", Visible: true},
			{Type: "cta", Heading: "Ready to glow?", CTA: "Chat now", Visible: true},
		},
		SEO: SEO{Title: "Glow Salon — Jaipur", Description: "Premium salon services in Jaipur.",
			Keywords: []string{"salon", "jaipur", "beauty"}},
	}
}

func fullCatalogue() map[int64]bool { return map[int64]bool{1: true, 2: true, 3: true} }

// assertGolden marshals v and compares it to testdata/<name>, or writes it under -update.
func assertGolden(t *testing.T, name string, v any) {
	t.Helper()
	got, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	golden := filepath.Join("testdata", name)
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, got, 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("updated %s", golden)
		return
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("read golden %s (run with -update to create): %v", name, err)
	}
	if string(got) != string(want) {
		t.Errorf("%s changed vs golden.\n--- got ---\n%s\n--- want ---\n%s", name, got, want)
	}
}

// TestUpgradeGolden is the CORE compat gate for the STORED form: a validated v1 config
// normalises to a stable, committed snapshot. Because the design-system fields are all
// omitempty and Validate never synthesizes them, the golden is byte-identical to before
// S3 — proving a legacy row's stored bytes don't change. If a future change (registry,
// Validate, upgrade) alters legacy normalisation, this fails.
func TestUpgradeGolden(t *testing.T) {
	cfg := v1Fixture()
	if err := cfg.Validate(TemplateExists, fullCatalogue()); err != nil {
		t.Fatalf("v1 fixture failed validation: %v", err)
	}
	assertGolden(t, "v1_legacy.golden.json", cfg)
}

// TestUpgradeGolden_V2Synthesis pins the UPGRADED (served) form of a legacy config: the
// exact Default scheme the theme panel shows, with every legacy field intact and no
// token populated. Distinct from TestUpgradeGolden (the stored form). Together they
// prove: stored bytes unchanged AND the synthesized scheme is the fixed spec values.
func TestUpgradeGolden_V2Synthesis(t *testing.T) {
	cfg := UpgradeConfig(v1Fixture(), ConfigV1)
	if err := cfg.Validate(TemplateExists, fullCatalogue()); err != nil {
		t.Fatalf("upgraded config failed validation: %v", err)
	}
	assertGolden(t, "v1_upgraded.golden.json", cfg)
}

// TestUpgradeV1toV2_OldFieldsUnchanged_AddsDefaultScheme proves the exact split the
// design system requires: v1→v2 leaves every legacy field byte-identical and its ONLY
// addition is Schemes[0] = the synthesized Default (from primary/accent). No type/shape
// token is populated (they derive today's values), so nothing that renders a legacy site
// changes. This test is the tripwire if synthesis ever starts mutating a v1 field.
func TestUpgradeV1toV2_OldFieldsUnchanged_AddsDefaultScheme(t *testing.T) {
	orig := v1Fixture()
	upg := UpgradeConfig(v1Fixture(), ConfigV1)

	if len(upg.Theme.Schemes) != 1 {
		t.Fatalf("want exactly 1 synthesized scheme, got %d", len(upg.Theme.Schemes))
	}
	want := Scheme{ID: "scheme-1", Label: "Default", Background: "#ffffff", Heading: "#111827",
		Text: "#4b5563", Button: orig.Theme.Primary, OnButton: "#ffffff", Accent: orig.Theme.Accent, Border: "#ececec"}
	if upg.Theme.Schemes[0] != want {
		t.Errorf("synthesized Default scheme mismatch:\n got %+v\nwant %+v", upg.Theme.Schemes[0], want)
	}
	// Tokens stay feature-off (nothing synthesized) so nothing else about the render moves.
	if upg.Theme.CornerRadius != nil || upg.Theme.BorderWidth != nil || upg.Theme.HeadingScale != 0 ||
		upg.Theme.SectionSpacing != 0 || upg.Theme.Shadow != "" || upg.Theme.HeadingFont != "" || upg.Theme.Look != "" {
		t.Error("upgrade must not populate type/shape tokens (they derive today's values)")
	}
	// Strip the sole addition; everything else must deep-equal the original v1.
	upg.Theme.Schemes = nil
	if !reflect.DeepEqual(orig, upg) {
		t.Errorf("v1→v2 changed a legacy field:\norig: %+v\nupg:  %+v", orig, upg)
	}
}

// TestUpgrade_LegacyRenderUnaffected proves the upgrade adds a scheme but changes nothing
// that renders a legacy site: no section gains a color_scheme ref (all keep today's
// literal path), and once the panel-only Default scheme is stripped, validate(upgrade(v1))
// deep-equals validate(v1).
func TestUpgrade_LegacyRenderUnaffected(t *testing.T) {
	direct := v1Fixture()
	if err := direct.Validate(TemplateExists, fullCatalogue()); err != nil {
		t.Fatal(err)
	}
	upgraded := UpgradeConfig(v1Fixture(), ConfigV1)
	if err := upgraded.Validate(TemplateExists, fullCatalogue()); err != nil {
		t.Fatal(err)
	}
	for _, s := range upgraded.Sections {
		if s.ColorScheme != "" {
			t.Errorf("section %q gained a color_scheme ref on upgrade — legacy render would change", s.Type)
		}
	}
	upgraded.Theme.Schemes = nil // strip the panel-only Default scheme
	if !reflect.DeepEqual(direct, upgraded) {
		t.Error("beyond the Default scheme, upgrade changed the validated config (legacy render at risk)")
	}
}

// TestUpgrade_Idempotent proves upgrading an already-upgraded config is a no-op: the
// synthesized scheme is not duplicated and nothing else shifts.
func TestUpgrade_Idempotent(t *testing.T) {
	once := UpgradeConfig(v1Fixture(), ConfigV1)
	twice := UpgradeConfig(once, ConfigV2)
	if !reflect.DeepEqual(once, twice) {
		t.Error("UpgradeConfig is not idempotent")
	}
	// Re-running the v1 path over an already-synthesized config must also be stable.
	if again := UpgradeConfig(once, ConfigV1); !reflect.DeepEqual(once, again) {
		t.Error("re-upgrading a synthesized config from v1 duplicated/altered the scheme")
	}
}

// TestUpgradeGolden_AllLegacyTypesSurvive is a belt-and-braces check that no legacy
// section type is silently dropped by the registry-driven validator.
func TestUpgradeGolden_AllLegacyTypesSurvive(t *testing.T) {
	cfg := v1Fixture()
	before := len(cfg.Sections)
	if err := cfg.Validate(TemplateExists, fullCatalogue()); err != nil {
		t.Fatal(err)
	}
	if len(cfg.Sections) != before {
		t.Fatalf("a legacy section was dropped: %d → %d", before, len(cfg.Sections))
	}
	for _, s := range cfg.Sections {
		if !HasSectionType(s.Type) {
			t.Errorf("section %q not registry-known after validate", s.Type)
		}
	}
}
