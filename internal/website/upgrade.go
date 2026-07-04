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
// an already-current config is a no-op. New v2 fields land with their zero value
// (feature-off), so a v1 site renders byte-identical.
func UpgradeConfig(c Config, fromVersion int) Config {
	if fromVersion < ConfigV2 {
		c = upgradeV1toV2(c)
	}
	return c
}

// upgradeV1toV2 is intentionally near-identity today: v2 adds the section registry
// and later (S3) global color schemes, but introduces NO change to any v1 field
// and removes nothing, so a v1 config upgrades to a byte-identical render. When S3
// adds color-scheme synthesis from the legacy primary/accent theme (§8.4) it goes
// HERE — and the golden tests force byte-identical rendering to be re-proven then.
func upgradeV1toV2(c Config) Config {
	return c
}
