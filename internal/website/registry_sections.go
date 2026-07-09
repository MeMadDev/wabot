package website

// The S4 India-P0 section library (WEBSITE_V4_S4_SECTIONS_SPEC §1-7): seven new
// section types folded into sectionRegistry by registry.go's init(). Each is
// data-only (0-token render), mobile-first, and freeze-safe — nothing here changes a
// legacy render because a legacy config never carries these types. The block/settings
// VALIDATORS live in blocks.go + registry_validate.go; this file is the DEFINITIONS.

import "strings"

// Section type ids (stable — the frontend renderer keys off these). Kept as consts so
// the registry defs, blocks.go's per-section rules, and any switch share one spelling.
const (
	typePriceList      = "price-list"
	typeGoogleReviews  = "google-reviews"
	typeHoursLocation  = "hours-location"
	typeTrustStrip     = "trust-strip"
	typeWhatsAppBanner = "whatsapp-banner"
	typeBookingCTA     = "booking-cta"
	typeOfferFestival  = "offer-festival"
)

// googleMapsEmbedHosts is the S4 embed_url allow-list: Google Maps only. The map
// iframe is the sole <iframe src> sink in the whole section library (§0.2/§3), so
// this list IS the security boundary — a value on any other host is dropped to "".
// safeEmbedURL additionally requires the /maps path on these hosts.
var googleMapsEmbedHosts = []string{"google.com", "www.google.com", "maps.google.com"}

// s4SectionDefs is appended to sectionRegistry in registry.go init() (after the legacy
// 7). Every entry ships ≥1 non-empty preset so "Add section" never yields a grey box
// (the add-section contract, enforced by ValidateRegistry).
var s4SectionDefs = []SectionDef{
	priceListDef,
	googleReviewsDef,
	hoursLocationDef,
	trustStripDef,
	whatsAppBannerDef,
	bookingCTADef,
	offerFestivalDef,
}

// 1 · price-list — service menu / price rows. Flat rows carry an optional category_id
// (matched to a category block's title); the frontend groups at render.
var priceListDef = SectionDef{
	Type: typePriceList, Label: "Price list",
	Settings: []Setting{
		{ID: "heading", Label: "Heading", Kind: KindText, MaxLen: maxHeading, Default: "Our services & prices"},
		{ID: "subheading", Label: "Subheading", Kind: KindTextarea, MaxLen: maxTerms},
		{ID: "layout", Label: "Layout", Kind: KindSelect, Default: "list", Options: opts("list", "two-col")},
		{ID: "currency", Label: "Currency symbol", Kind: KindText, MaxLen: 4, Default: "₹"},
		// Slice-C display option (WEBSITE_SECTION_OPTIONS_SPEC §3 row 8). "comfortable" (default)
		// = today's row spacing; "compact" tightens rows (py-2, descriptions hidden on 360).
		// Appearance:true ⇒ omitted from compose/critique, shown in the Assist focused vocab.
		{ID: "density", Label: "Density", Kind: KindSelect, Appearance: true, Default: "comfortable", Options: opts("comfortable", "compact")},
	},
	Blocks: []BlockDef{
		{Type: "category", Label: "Category", Max: maxPriceCategories, Settings: []Setting{
			{ID: "title", Label: "Category title", Kind: KindText, MaxLen: maxOfferTitle},
		}},
		{Type: "row", Label: "Price row", Max: maxPriceRows, Settings: []Setting{
			{ID: "name", Label: "Name", Kind: KindText, MaxLen: maxRowName},
			{ID: "desc", Label: "Description", Kind: KindText, MaxLen: maxRowDesc},
			{ID: "price", Label: "Price", Kind: KindText, MaxLen: maxPrice},
			{ID: "from", Label: "Show as \"from\"", Kind: KindCheckbox},
			{ID: "category_id", Label: "Category", Kind: KindText, MaxLen: maxOfferTitle},
		}},
	},
	Presets: []Preset{{
		ID: "price-list-salon", Name: "Salon menu",
		Settings: map[string]any{"heading": "Our services & prices", "layout": "list", "currency": "₹"},
		Blocks: []PresetBlock{
			{Type: "category", Settings: map[string]any{"title": "Hair"}},
			{Type: "row", Settings: map[string]any{"name": "Haircut & style", "desc": "Wash, cut, blow-dry", "price": "From ₹499", "from": true, "category_id": "Hair"}},
			{Type: "row", Settings: map[string]any{"name": "Hair spa", "price": "₹1,299", "category_id": "Hair"}},
			{Type: "row", Settings: map[string]any{"name": "Global colour", "price": "From ₹2,499", "from": true, "category_id": "Hair"}},
			{Type: "category", Settings: map[string]any{"title": "Skin"}},
			{Type: "row", Settings: map[string]any{"name": "Clean-up", "desc": "Express glow, 30 min", "price": "₹799", "category_id": "Skin"}},
			{Type: "row", Settings: map[string]any{"name": "Gold facial", "desc": "60 min", "price": "₹1,899", "category_id": "Skin"}},
			{Type: "category", Settings: map[string]any{"title": "Nails"}},
			{Type: "row", Settings: map[string]any{"name": "Classic manicure", "price": "₹599", "category_id": "Nails"}},
			{Type: "row", Settings: map[string]any{"name": "Gel extensions", "price": "From ₹1,499", "from": true, "category_id": "Nails"}},
		},
	}},
}

// 2 · google-reviews — live Google reputation (Reviews pillar). No blocks: the review
// data reaches the renderer as a prop (approved reviews when show_on_website); this
// section only styles it. Reviews carry no name → stars + quote + date only.
var googleReviewsDef = SectionDef{
	Type: typeGoogleReviews, Label: "Google reviews",
	Settings: []Setting{
		{ID: "heading", Label: "Heading", Kind: KindText, MaxLen: maxHeading, Default: "Loved by our customers"},
		{ID: "layout", Label: "Layout", Kind: KindSelect, Default: "grid", Options: opts("grid", "carousel")},
		{ID: "count", Label: "How many to show", Kind: KindRange, Min: minReviewCount, Max: maxReviewCount, Step: 3, Default: 6},
		{ID: "show_summary", Label: "Show rating summary", Kind: KindCheckbox, Default: true},
	},
	Presets: []Preset{{
		ID: "google-reviews-default", Name: "Google reviews",
		Settings: map[string]any{"heading": "Loved by our customers", "layout": "grid", "count": 6, "show_summary": true},
	}},
}

// 3 · hours-location — hours + address + optional Maps embed. map_embed is the only
// iframe in S4 (embed_url, Google-Maps allow-listed). One hours row per day (enforced).
var hoursLocationDef = SectionDef{
	Type: typeHoursLocation, Label: "Hours & location",
	Settings: []Setting{
		{ID: "heading", Label: "Heading", Kind: KindText, MaxLen: maxHeading, Default: "Visit us"},
		{ID: "address", Label: "Address", Kind: KindTextarea, MaxLen: maxTerms, Help: "Falls back to your business address if left empty."},
		{ID: "show_map", Label: "Show map", Kind: KindCheckbox, Default: true},
		{ID: "map_embed", Label: "Google Maps embed link", Kind: KindEmbedURL, AllowHosts: googleMapsEmbedHosts,
			Help: "Paste the \"Embed a map\" link from Google Maps (Share → Embed a map)."},
		{ID: "show_open_now", Label: "Show \"Open now\"", Kind: KindCheckbox, Default: true},
		// Slice-C display option (WEBSITE_SECTION_OPTIONS_SPEC §3 row 10). "right" (default) =
		// today's map-on-the-right split on md+; "left" mirrors it. Below md the section always
		// stacks hours→map, so this is md+ only. Appearance:true ⇒ omitted from compose/critique.
		{ID: "map_side", Label: "Map side", Kind: KindSelect, Appearance: true, Default: "right", Options: opts("right", "left"),
			Help: "Which side the map sits on (desktop only — mobile always stacks hours then map)."},
	},
	Blocks: []BlockDef{
		{Type: "hours", Label: "Opening hours", Max: maxHoursRows, Settings: []Setting{
			{ID: "day", Label: "Day", Kind: KindSelect, Options: opts("mon", "tue", "wed", "thu", "fri", "sat", "sun")},
			{ID: "hours", Label: "Hours", Kind: KindText, MaxLen: maxHoursText},
			{ID: "closed", Label: "Closed", Kind: KindCheckbox},
		}},
	},
	Presets: []Preset{{
		ID: "hours-location-default", Name: "Visit us",
		Settings: map[string]any{"heading": "Visit us", "address": "123 MG Road, Bengaluru 560001", "show_map": true, "show_open_now": true},
		Blocks: []PresetBlock{
			{Type: "hours", Settings: map[string]any{"day": "mon", "hours": "10:00 AM – 8:00 PM"}},
			{Type: "hours", Settings: map[string]any{"day": "tue", "hours": "10:00 AM – 8:00 PM"}},
			{Type: "hours", Settings: map[string]any{"day": "wed", "hours": "10:00 AM – 8:00 PM"}},
			{Type: "hours", Settings: map[string]any{"day": "thu", "hours": "10:00 AM – 8:00 PM"}},
			{Type: "hours", Settings: map[string]any{"day": "fri", "hours": "10:00 AM – 8:00 PM"}},
			{Type: "hours", Settings: map[string]any{"day": "sat", "hours": "10:00 AM – 8:00 PM"}},
			{Type: "hours", Settings: map[string]any{"day": "sun", "closed": true}},
		},
	}},
}

// 4 · trust-strip — UPI/COD/secure badges + terms. CONTENT ONLY (reads existing flags,
// builds no payment feature). The razorpay_secure badge is hidden at render when the
// store isn't Razorpay-connected (the public payload's razorpaySecure flag).
var trustStripDef = SectionDef{
	Type: typeTrustStrip, Label: "Trust badges",
	Settings: []Setting{
		{ID: "heading", Label: "Heading", Kind: KindText, MaxLen: maxHeading},
		{ID: "terms", Label: "Terms line", Kind: KindTextarea, MaxLen: maxTerms,
			Default: "Cash on Delivery available · UPI & cards accepted · 7-day easy returns"},
		{ID: "align", Label: "Alignment", Kind: KindSelect, Default: "center", Options: opts("center", "spread")},
	},
	Blocks: []BlockDef{
		{Type: "badge", Label: "Badge", Max: maxBadges, Settings: []Setting{
			{ID: "kind", Label: "Badge", Kind: KindSelect, Options: []Option{
				{Value: "upi", Label: "UPI"},
				{Value: "cod", Label: "Cash on Delivery"},
				{Value: "razorpay_secure", Label: "Razorpay secure"},
				{Value: "easy_returns", Label: "Easy returns"},
				{Value: "free_delivery", Label: "Free delivery"},
				{Value: "secure_checkout", Label: "Secure checkout"},
				{Value: "custom", Label: "Custom"},
			}},
			{ID: "label", Label: "Custom label", Kind: KindText, MaxLen: maxBadgeLabel, Help: "Used only for a custom badge."},
		}},
	},
	Presets: []Preset{{
		ID: "trust-strip-default", Name: "Trust badges",
		Settings: map[string]any{"terms": "Cash on Delivery available · UPI & cards accepted · 7-day easy returns", "align": "center"},
		Blocks: []PresetBlock{
			{Type: "badge", Settings: map[string]any{"kind": "cod"}},
			{Type: "badge", Settings: map[string]any{"kind": "upi"}},
			{Type: "badge", Settings: map[string]any{"kind": "secure_checkout"}},
		},
	}},
}

// 5 · whatsapp-banner — a "Message us on WhatsApp" band. Number/prefill fall back to
// Business.WhatsApp; a live banner with no number is hidden by the renderer.
var whatsAppBannerDef = SectionDef{
	Type: typeWhatsAppBanner, Label: "WhatsApp banner",
	Settings: []Setting{
		{ID: "heading", Label: "Heading", Kind: KindText, MaxLen: maxHeading, Default: "Message us on WhatsApp"},
		{ID: "subtext", Label: "Subtext", Kind: KindTextarea, MaxLen: 160},
		{ID: "button_label", Label: "Button label", Kind: KindText, MaxLen: maxBadgeLabel, Default: "Chat on WhatsApp"},
		{ID: "prefill", Label: "Prefilled message", Kind: KindTextarea, MaxLen: maxPrefill, Default: "Hi! I have a question."},
		{ID: "number", Label: "WhatsApp number (optional)", Kind: KindText, MaxLen: maxBadgeLabel,
			Help: "Overrides your business WhatsApp number for this banner only."},
		{ID: "style", Label: "Style", Kind: KindSelect, Default: "band", Options: opts("band", "boxed")},
	},
	Presets: []Preset{{
		ID: "whatsapp-banner-default", Name: "WhatsApp banner",
		Settings: map[string]any{
			"heading": "Message us on WhatsApp", "button_label": "Chat on WhatsApp",
			"subtext": "Questions about an order or a booking? We usually reply within minutes.",
			"prefill": "Hi! I have a question.", "style": "band",
		},
	}},
}

// 6 · booking-cta — "Book on WhatsApp" with optional service chips (NO slot calendar —
// founder decision). Selecting a chip composes "{prefill} for {service}."
var bookingCTADef = SectionDef{
	Type: typeBookingCTA, Label: "Booking CTA",
	Settings: []Setting{
		{ID: "heading", Label: "Heading", Kind: KindText, MaxLen: maxHeading, Default: "Book your appointment"},
		{ID: "subtext", Label: "Subtext", Kind: KindTextarea, MaxLen: 160},
		{ID: "button_label", Label: "Button label", Kind: KindText, MaxLen: maxBadgeLabel, Default: "Book on WhatsApp"},
		{ID: "prefill", Label: "Prefilled message", Kind: KindTextarea, MaxLen: maxPrefill, Default: "Hi! I'd like to book an appointment."},
		{ID: "number", Label: "WhatsApp number (optional)", Kind: KindText, MaxLen: maxBadgeLabel,
			Help: "Overrides your business WhatsApp number for this section only."},
	},
	Blocks: []BlockDef{
		{Type: "service", Label: "Service", Max: maxBookingServices, Settings: []Setting{
			{ID: "name", Label: "Service name", Kind: KindText, MaxLen: maxServiceName},
		}},
	},
	Presets: []Preset{{
		ID: "booking-cta-default", Name: "Booking CTA",
		Settings: map[string]any{
			"heading": "Book your appointment", "button_label": "Book on WhatsApp",
			"subtext": "Pick a service and we'll take it from there on WhatsApp.",
			"prefill": "Hi! I'd like to book an appointment.",
		},
		Blocks: []PresetBlock{
			{Type: "service", Settings: map[string]any{"name": "Haircut"}},
			{Type: "service", Settings: map[string]any{"name": "Facial"}},
			{Type: "service", Settings: map[string]any{"name": "Hair Spa"}},
			{Type: "service", Settings: map[string]any{"name": "Bridal makeup"}},
		},
	}},
}

// 7 · offer-festival — festival cards + an HONEST countdown. A countdown renders only
// when show_countdown AND end_date parses AND is future (blocks.go keeps end_date as
// KindDate). The preset ships an EMPTY end_date (never a stale hardcoded date).
var offerFestivalDef = SectionDef{
	Type: typeOfferFestival, Label: "Festive offers",
	Settings: []Setting{
		{ID: "heading", Label: "Heading", Kind: KindText, MaxLen: maxHeading, Default: "Festive offers"},
		{ID: "subheading", Label: "Subheading", Kind: KindTextarea, MaxLen: maxTerms},
		{ID: "show_countdown", Label: "Show countdown", Kind: KindCheckbox, Default: true},
		{ID: "expired", Label: "When an offer ends", Kind: KindSelect, Default: "hide", Options: opts("hide", "show_ended")},
		// Slice-C display option (WEBSITE_SECTION_OPTIONS_SPEC §3 row 14). "grid" (default) =
		// today's offer-card grid; "carousel" turns the offer cards into slides (countdown
		// unchanged). Appearance:true ⇒ omitted from compose/critique, shown in Assist vocab.
		{ID: "layout", Label: "Layout", Kind: KindSelect, Appearance: true, Default: "grid", Options: layoutOptions()},
	},
	Blocks: []BlockDef{
		{Type: "offer", Label: "Offer", Max: maxOfferCards, Settings: []Setting{
			{ID: "title", Label: "Title", Kind: KindText, MaxLen: maxOfferTitle},
			{ID: "description", Label: "Description", Kind: KindText, MaxLen: maxRowDesc},
			{ID: "code", Label: "Code", Kind: KindText, MaxLen: maxCode},
			{ID: "end_date", Label: "End date", Kind: KindDate, Help: "Set an end date to show a live countdown."},
			{ID: "cta_label", Label: "Button label", Kind: KindText, MaxLen: maxBadgeLabel},
			{ID: "image", Label: "Image", Kind: KindImage},
		}},
	},
	Presets: []Preset{{
		ID: "offer-festival-default", Name: "Festive special",
		Settings: map[string]any{"heading": "Festive offers", "show_countdown": true, "expired": "hide"},
		Blocks: []PresetBlock{
			{Type: "offer", Settings: map[string]any{
				"title": "Festive Special", "description": "Flat 15% off everything",
				"code": "FESTIVE15", "cta_label": "Claim on WhatsApp",
			}},
		},
	}},
}

// Shared display-option enums (WEBSITE_SECTION_OPTIONS_SPEC §2a) — one source so the
// same values mean the same thing wherever a section reuses them (consistency + no drift).
//
//   - layoutOptions: grid | carousel — the shared "make it slide" value (google-reviews
//     already ships these exact ids; services/gallery/testimonials/offer-festival/flex adopt them).
//   - cardStyleOptions: the five proven product-card variants + "auto" (the template's card).
//   - imageAspectOptions: the gallery aspect vocabulary minus "wide" (a 16:9 product card
//     reads as a banner, not a card) + "auto" (each card variant's baked aspect).
//
// "auto"/"grid" is always first so the UNSET/default value renders EXACTLY today's output.
func layoutOptions() []Option { return opts("grid", "carousel") }
func cardStyleOptions() []Option {
	return opts("auto", "overlay", "flat", "bordered", "elevated", "editorial")
}
func imageAspectOptions() []Option { return opts("auto", "square", "portrait", "landscape") }

// opts builds select Options from value strings, deriving a readable label (hyphens and
// underscores → spaces, first letter capitalised). Explicit Option structs are used
// where a nicer label matters (e.g. the trust badges).
func opts(values ...string) []Option {
	out := make([]Option, len(values))
	for i, v := range values {
		out[i] = Option{Value: v, Label: labelize(v)}
	}
	return out
}

func labelize(v string) string {
	s := strings.TrimSpace(strings.NewReplacer("-", " ", "_", " ").Replace(v))
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
