package website

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// -update regenerates the golden snapshot. Run: go test ./internal/website -run Golden -update
var update = flag.Bool("update", false, "update golden files")

// v1Fixture is a representative pre-registry (v1) config covering ALL 7 legacy
// section types + theme + commerce (with a coupon) + announcement + SEO + blocks
// (testimonial items) + product references. It stands in for a real production
// website_config row (db-architect: exactly 1 live row) so the compat gate can run
// entirely offline — QA should ALSO capture the real prod row into this golden
// before the v2 deploy (ticket 8bbc7b09). Each call returns a fresh, independent
// Config (no shared slices) so callers can validate copies without cross-talk.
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

// TestUpgradeGolden is the CORE compat gate: a validated v1 config normalises to a
// stable, committed snapshot. If a future change (registry, Validate, upgrade)
// alters legacy rendering, this fails — forcing byte-identical to be re-proven.
func TestUpgradeGolden(t *testing.T) {
	cfg := v1Fixture()
	if err := cfg.Validate(TemplateExists, fullCatalogue()); err != nil {
		t.Fatalf("v1 fixture failed validation: %v", err)
	}
	got, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	golden := filepath.Join("testdata", "v1_legacy.golden.json")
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
		t.Fatalf("read golden (run with -update to create): %v", err)
	}
	if string(got) != string(want) {
		t.Errorf("normalised v1 config changed vs golden.\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

// TestUpgradeV1toV2_Identity proves v1→v2 changes NO field: the upgraded config
// deep-equals the original. This is exactly "new fields default off so a v1 site
// renders byte-identical" (§8.2). When S3 makes the upgrade non-identity (scheme
// synthesis), this test is the tripwire that forces a conscious re-proof.
func TestUpgradeV1toV2_Identity(t *testing.T) {
	orig := v1Fixture()
	upg := UpgradeConfig(v1Fixture(), ConfigV1)
	if !reflect.DeepEqual(orig, upg) {
		t.Errorf("v1→v2 upgrade is not identity today:\norig: %+v\nupg:  %+v", orig, upg)
	}
}

// TestUpgrade_ByteIdenticalAcrossValidate proves upgrade-on-read does not change
// the rendered output: validating the upgraded config yields the SAME normalised
// config as validating the raw v1 directly.
func TestUpgrade_ByteIdenticalAcrossValidate(t *testing.T) {
	direct := v1Fixture()
	if err := direct.Validate(TemplateExists, fullCatalogue()); err != nil {
		t.Fatal(err)
	}
	upgraded := UpgradeConfig(v1Fixture(), ConfigV1)
	if err := upgraded.Validate(TemplateExists, fullCatalogue()); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(direct, upgraded) {
		t.Error("validate(upgrade(v1)) != validate(v1): upgrade-on-read changed rendering")
	}
}

// TestUpgrade_Idempotent proves upgrading an already-current config is a no-op.
func TestUpgrade_Idempotent(t *testing.T) {
	once := UpgradeConfig(v1Fixture(), ConfigV1)
	twice := UpgradeConfig(once, ConfigV2)
	if !reflect.DeepEqual(once, twice) {
		t.Error("UpgradeConfig is not idempotent")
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
