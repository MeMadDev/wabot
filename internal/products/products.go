// Package products is the single source of truth (Go side) for SmartSeller's
// sellable products — the five pillars plus the All-Access bundle — and their
// DEFAULT prices.
//
// Live prices are admin-configurable and live in the product_pricing table
// (see PRODUCTS_PLAN.md, migration 0026). The values here are only the seed /
// fallback the price book is initialised from on first boot; once seeded,
// nothing should read prices from here. SKUs and the buyable/grantable sets,
// however, are true constants and are the authority for entitlement checks.
package products

// SKU identifies a sellable product (a pillar) or the bundle.
type SKU string

const (
	Website   SKU = "website"
	WhatsApp  SKU = "whatsapp"
	Reviews   SKU = "reviews"
	Instagram SKU = "instagram"
	Marketing SKU = "marketing"
	AllAccess SKU = "all_access"
)

// Status is whether a product can be bought yet.
type Status string

const (
	StatusLive       Status = "live"
	StatusComingSoon Status = "coming_soon"
)

// Product is one row of the price book. JSON tags are REQUIRED — the CRM reads
// snake_case (sku/name/monthly_paise/...); without them the API would emit Go's
// PascalCase and every consumer would see undefined fields.
type Product struct {
	SKU          SKU    `json:"sku"`
	Name         string `json:"name"`
	MonthlyPaise int64  `json:"monthly_paise"` // ₹ × 100, per-month — the monthly-plan autopay charge
	YearlyPaise  int64  `json:"yearly_paise"`  // ₹ × 100, per-month on the ANNUAL plan — charged once as ×12
	// QuarterlyPaise is the TOTAL for a 3-month package, charged once (0 = not offered).
	QuarterlyPaise int64  `json:"quarterly_paise"`
	Status         Status `json:"status"`
}

// Defaults seeds product_pricing on first boot. BOTH prices are PER-MONTH: the
// monthly-plan rate (autopay) and the discounted annual-plan monthly rate — the
// yearly plan is a one-time charge of that rate × 12. ₹99/mo · ₹79/mo-on-annual
// per pillar; All-Access ₹299/mo · ₹249/mo-on-annual. Admin edits these live.
var Defaults = []Product{
	{Website, "Website Builder", 9900, 7900, 0, StatusLive},
	{WhatsApp, "WhatsApp AI", 9900, 7900, 0, StatusLive},
	{Reviews, "Reviews", 9900, 7900, 0, StatusLive},
	{Instagram, "Instagram Automation", 9900, 7900, 0, StatusLive},
	{Marketing, "Digital Marketing", 9900, 7900, 0, StatusComingSoon},
	{AllAccess, "All-Access", 29900, 24900, 0, StatusLive},
}

// Pillars are the five product SKUs a workspace can be entitled to (excludes the
// bundle). An active AllAccess entitlement grants every pillar; see EntitledTo.
var Pillars = []SKU{Website, WhatsApp, Reviews, Instagram, Marketing}

// Valid reports whether s is a known SKU (pillar or bundle).
func Valid(s SKU) bool {
	switch s {
	case Website, WhatsApp, Reviews, Instagram, Marketing, AllAccess:
		return true
	}
	return false
}

// IsPillar reports whether s is one of the five pillars (not the bundle).
func IsPillar(s SKU) bool {
	for _, p := range Pillars {
		if p == s {
			return true
		}
	}
	return false
}

// Buyable reports whether s can be purchased today (live status; the two
// coming-soon pillars are not yet sellable).
func Buyable(s SKU) bool {
	for _, p := range Defaults {
		if p.SKU == s {
			return p.Status == StatusLive
		}
	}
	return false
}

// State is a workspace's entitlement state for a product.
//
//	test     — exploring it for free (default; live actions blocked)
//	active   — paid (or admin-granted); live actions unlocked
//	past_due — payment lapsed, inside the grace window (still live)
//	canceled — ended (live actions blocked)
//
// Absence of a row is equivalent to "none" (never added). Only active grants
// entitlement; see Store.EntitledTo.
type State string

const (
	StateTest     State = "test"
	StateActive   State = "active"
	StatePastDue  State = "past_due"
	StateCanceled State = "canceled"
)

// Entitlement is a workspace's relationship to one product.
type Entitlement struct {
	SKU              SKU    `json:"sku"`
	State            State  `json:"state"`
	Period           string `json:"period,omitempty"`             // ""|monthly|quarterly|yearly
	CurrentPeriodEnd string `json:"current_period_end,omitempty"` // RFC3339, "" = no expiry
	// CancelAtPeriodEnd is true when a monthly autopay subscription has been
	// cancelled but is still inside the paid cycle (stays live until the period
	// end, then the subscription webhook flips it to canceled).
	CancelAtPeriodEnd      bool   `json:"cancel_at_period_end,omitempty"`
	RazorpaySubscriptionID string `json:"-"`
	RazorpayOrderID        string `json:"-"`
}

// BillingEvent is one append-only ledger entry (write side).
type BillingEvent struct {
	SKU         SKU
	Kind        string // purchase|renewal|refund|adjustment
	AmountPaise int64
	Period      string
	RazorpayRef string
}

// BillingRecord is a ledger entry as shown to an admin (read side).
type BillingRecord struct {
	SKU         string `json:"sku"`
	Kind        string `json:"kind"`
	AmountPaise int64  `json:"amount_paise"`
	Period      string `json:"period"`
	CreatedAt   string `json:"created_at"`
}

// Store is the persistence surface for the price book + per-workspace
// entitlements. Implemented by bot.PostgresStore in Postgres mode; absent in
// file/dev mode (handlers fall back to Defaults / empty state).
type Store interface {
	// SeedPricing inserts any missing price rows from the given defaults
	// (idempotent — never overwrites an admin-edited row).
	SeedPricing(defaults []Product) error
	// Pricing returns the live, admin-editable price book.
	Pricing() ([]Product, error)
	// SetPrice upserts one product's price/status (admin).
	SetPrice(p Product) error
	// SeedTestEntitlements adds the given pillars in test state (idempotent; never
	// downgrades an already-active product). Used on signup / "Add product".
	SeedTestEntitlements(workspaceID string, skus []SKU) error
	// Entitlements returns every entitlement row for a workspace.
	Entitlements(workspaceID string) ([]Entitlement, error)
	// SetEntitlement upserts one (workspace, sku) entitlement.
	SetEntitlement(workspaceID string, e Entitlement) error
	// RemoveEntitlement deletes a (workspace, sku) row (hard revoke).
	RemoveEntitlement(workspaceID string, sku SKU) error
	// EntitledTo reports whether the workspace may use the LIVE features of sku
	// (active sku OR active all_access).
	EntitledTo(workspaceID string, sku SKU) (bool, error)
	// LogBilling appends a ledger entry.
	LogBilling(workspaceID string, ev BillingEvent) error
	// BillingHistory returns a workspace's ledger, newest first (admin view).
	BillingHistory(workspaceID string) ([]BillingRecord, error)
}
