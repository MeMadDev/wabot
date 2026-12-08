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

import "slices"

// SKU identifies a sellable product (a pillar) or the bundle.
type SKU string

const (
	Website   SKU = "website"
	WhatsApp  SKU = "whatsapp"
	Reviews   SKU = "reviews"
	Instagram SKU = "instagram"
	Marketing SKU = "marketing"
	AllAccess SKU = "all_access"
	// PetShop is the pet shop vertical service (PETSHOP_PLAN §7.3): its own price
	// and entitlement, NOT a pillar — All-Access does not grant it (EntitledTo).
	PetShop SKU = "pet_shop"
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
	SKU  SKU    `json:"sku"`
	Name string `json:"name"`
	// Every price is the TOTAL charged for its term (₹ × 100); 0 = that plan isn't
	// offered. Per-month figures and savings are always DERIVED (PerMonth/Saving),
	// so one admin edit stays consistent everywhere (CRM, website, Meera).
	MonthlyPaise   int64  `json:"monthly_paise"`   // 1 month — the monthly autopay charge
	QuarterlyPaise int64  `json:"quarterly_paise"` // 3 months, charged once
	AnnualPaise    int64  `json:"annual_paise"`    // 12 months, charged once
	Status         Status `json:"status"`
}

// Billing terms and their length in months.
var TermMonths = map[string]int{"monthly": 1, "quarterly": 3, "yearly": 12}

// TermPaise is the total charged for a term ("monthly"|"quarterly"|"yearly"); 0 = not offered.
func (p Product) TermPaise(term string) int64 {
	switch term {
	case "monthly":
		return p.MonthlyPaise
	case "quarterly":
		return p.QuarterlyPaise
	case "yearly":
		return p.AnnualPaise
	}
	return 0
}

// PerMonthPaise is the effective monthly price on a term, rounded to the nearest rupee.
func (p Product) PerMonthPaise(term string) int64 {
	m := TermMonths[term]
	t := p.TermPaise(term)
	if m == 0 || t <= 0 {
		return 0
	}
	return (t/int64(m) + 50) / 100 * 100
}

// SavingPaise is how much a term saves versus paying monthly for the same months.
func (p Product) SavingPaise(term string) int64 {
	m := TermMonths[term]
	t := p.TermPaise(term)
	if m <= 1 || t <= 0 || p.MonthlyPaise <= 0 {
		return 0
	}
	return max(p.MonthlyPaise*int64(m)-t, 0)
}

// Defaults seeds product_pricing on first boot only (term TOTALS). The DB price
// book is authoritative afterwards — admins edit it live at /admin/pricing.
var Defaults = []Product{
	{Website, "Website Builder", 9900, 0, 94800, StatusComingSoon},
	{WhatsApp, "WhatsApp AI", 99900, 249900, 899900, StatusLive},
	{Reviews, "Reviews", 9900, 0, 94800, StatusComingSoon},
	{Instagram, "Instagram Automation", 9900, 0, 94800, StatusComingSoon},
	{Marketing, "Digital Marketing", 9900, 0, 94800, StatusComingSoon},
	{AllAccess, "All-Access", 29900, 0, 298800, StatusComingSoon},
	// Placeholder price (same terms as WhatsApp AI) until the pilot sets it;
	// coming soon = not purchasable (billing refuses non-live SKUs) — pilots are
	// admin-granted. The CRM and the marketing site only render the SKUs they
	// know, so this row is shown nowhere but /admin/pricing.
	{PetShop, "Pet Shop", 99900, 249900, 899900, StatusComingSoon},
}

// Pillars are the five product SKUs a workspace can be entitled to (excludes the
// bundle). An active AllAccess entitlement grants every pillar; see EntitledTo.
var Pillars = []SKU{Website, WhatsApp, Reviews, Instagram, Marketing}

// Valid reports whether s is a known SKU (pillar, bundle or vertical service).
func Valid(s SKU) bool {
	switch s {
	case Website, WhatsApp, Reviews, Instagram, Marketing, AllAccess, PetShop:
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

// VerticalGrantedStates are the states in which a vertical service (pet_shop —
// sold separately, never self-seeded) is switched on for the workspace: an admin
// grant, a trial "test" included (tools unlocked, live sends still need
// active / past_due).
var VerticalGrantedStates = []State{StateTest, StateActive, StatePastDue}

// VerticalGranted reports whether s is one of VerticalGrantedStates.
func VerticalGranted(s State) bool { return slices.Contains(VerticalGrantedStates, s) }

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
	// (active sku, OR active all_access when sku is a pillar).
	EntitledTo(workspaceID string, sku SKU) (bool, error)
	// LogBilling appends a ledger entry.
	LogBilling(workspaceID string, ev BillingEvent) error
	// BillingHistory returns a workspace's ledger, newest first (admin view).
	BillingHistory(workspaceID string) ([]BillingRecord, error)
}
