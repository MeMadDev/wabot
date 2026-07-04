package website

// Config schema versioning (WEBSITE_V4_PLAN §8.2). The version lives in the
// website_config.config_version COLUMN, never inside the config JSON — so the JSON
// shape is unchanged and a v1 site's stored bytes are untouched. Every read path
// (the editor read AND the public storefront) runs UpgradeConfig, so a v1 config
// upgrades IN MEMORY on read; the upgraded form is persisted only when the owner
// next saves/publishes. This is THE live-safety net: existing published stores
// keep rendering byte-identical after the v2 deploy (proven by golden tests).
const (
	// ConfigV1 is the pre-registry shape carried by every shipped site.
	ConfigV1 = 1
	// ConfigV2 is the section-registry era. It introduces the registry + (in S3)
	// color schemes, but changes/removes NO v1 field — so v1→v2 is byte-identical.
	ConfigV2 = 2
	// ConfigVersion is the version this build writes when it persists a config.
	ConfigVersion = ConfigV2
)

// UpgradeConfig upgrades an already-unmarshaled Config from its stored schema
// version (the config_version column; 0 or 1 = legacy) to ConfigVersion. It is
// PURE — no I/O, no LLM, no mutation of shared state — and idempotent: upgrading
// an already-current config is a no-op.
func UpgradeConfig(c Config, fromVersion int) Config {
	if fromVersion < ConfigV2 {
		c = upgradeV1toV2(c)
	}
	// Design-system completeness runs on EVERY read (version-independent + idempotent):
	// a legacy v1 config OR a v2 draft written before the design system shipped both get
	// a synthesized Default colour scheme, so the theme panel always has one to show. It
	// adds NOTHING when schemes already exist and never touches the type/shape tokens
	// (they stay feature-off), so a published legacy site renders byte-identical — its
	// sections keep color_scheme=="" and go through today's literal path (proven by the
	// golden tests: v1_legacy = stored form unchanged, v1_upgraded = synthesized form).
	c.Theme = synthesizeTheme(c.Theme)
	return c
}

// upgradeV1toV2 changes/removes NO v1 field (the section registry it introduced is a
// validator concern, not a stored-shape change). The design-system synthesis is applied
// uniformly in UpgradeConfig above so pre-design-system v2 drafts also gain a scheme.
func upgradeV1toV2(c Config) Config {
	return c
}
