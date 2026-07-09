package website

// Business-type RECIPES (WEBSITE_AI_V2 plan §4.1): the recommended section spine for
// a kind of business, keyed off the chosen template's BusinessType. A recipe is a
// FLOOR the AI tailors, not a hard structure — it goes into the generation prompt as
// "the recommended spine — drop what doesn't fit, add what the description reveals,
// order for conversion, fill every section with real copy". Pure-LLM drifts and
// omits the India-P0 spine on thin input; pure-recipe is generic; this is the hybrid.
//
// Every entry names a REGISTRY type (+ optional preset id); TestRecipes pins that
// each spine is registry-valid and — after the deterministic ensureCoreSections
// floor — yields the full India-P0 set (hero, WhatsApp entry, trust, contact).

// recipeEntry is one recommended section: the registry type, an optional preset seed
// ("" = the type's first preset), and a one-line "why" the prompt shows the model so
// it understands the section's conversion job (and can tailor with intent).
type recipeEntry struct {
	Type   string
	Preset string
	Why    string
}

// recipeFor returns the recommended spine for a template BusinessType (templates.go).
// Unknown/empty types get the generic spine — never nil.
func recipeFor(businessType string) []recipeEntry {
	switch businessType {
	case "services": // salon / spa (the Elegant fit)
		return salonRecipe
	case "clinic": // clinic / wellness
		return clinicRecipe
	case "food": // restaurant / café / bakery
		return restaurantRecipe
	case "homemade": // home chef / tiffin / artisan
		return homeChefRecipe
	case "retail", "luxe", "grocery", "dtc", "playful": // boutique / retail / kirana / DTC brand / bakery-gifting (§5)
		return retailRecipe
	default: // general, personal, portfolio, lifestyle + anything future
		return genericRecipe
	}
}

var salonRecipe = []recipeEntry{
	{Type: "hero", Why: "name the salon and the experience in one warm line"},
	{Type: typeBookingCTA, Why: "the #1 action: book on WhatsApp, with tappable service chips"},
	{Type: typePriceList, Preset: "price-list-salon", Why: "customers check prices first — real service names, honest prices"},
	{Type: typeBeforeAfter, Why: "visual proof of results (owner adds photos later)"},
	{Type: typeGoogleReviews, Why: "social proof from real customers"},
	{Type: typeHoursLocation, Why: "when and where to visit"},
	{Type: typeTrustStrip, Why: "payment & trust reassurance"},
	{Type: typeWhatsAppBanner, Why: "a final WhatsApp entry point before they leave"},
}

var restaurantRecipe = []recipeEntry{
	{Type: "hero", Why: "the dish/vibe that makes people hungry, in one line"},
	{Type: typePriceList, Why: "the MENU — real dishes grouped by category, honest prices"},
	{Type: "gallery", Why: "food photos sell food"},
	{Type: typeOfferFestival, Why: "a current offer or festive special drives first orders"},
	{Type: typeHoursLocation, Why: "opening hours + address + map"},
	{Type: typeGoogleReviews, Why: "diners trust other diners"},
	{Type: typeTrustStrip, Why: "COD/UPI reassurance for first-time orders"},
	{Type: typeWhatsAppBanner, Why: "order or ask on WhatsApp"},
}

var retailRecipe = []recipeEntry{
	{Type: "hero", Why: "what the shop sells and for whom, in one line"},
	{Type: "services", Why: "featured products from the catalogue (by id)"},
	{Type: "gallery", Why: "let the products speak visually"},
	{Type: typeOfferFestival, Why: "a live offer nudges the first purchase"},
	{Type: typeTrustStrip, Why: "COD/UPI/returns trust for online buyers"},
	{Type: typeGoogleReviews, Why: "social proof"},
	{Type: typeWhatsAppBanner, Why: "ask a question / order on WhatsApp"},
	{Type: "contact", Why: "where to find the shop"},
}

var homeChefRecipe = []recipeEntry{
	{Type: "hero", Why: "the cook and the food — personal from the first line"},
	{Type: "about", Why: "their personal story — THE reason people buy homemade"},
	{Type: "services", Why: "what's cooking — items from the catalogue (by id)"},
	{Type: typePriceList, Why: "tiffin plans / menu with honest prices"},
	{Type: typeFAQ, Why: "answer COD, delivery area and ordering questions upfront"},
	{Type: typeGoogleReviews, Why: "word of mouth, on the page"},
	{Type: typeWhatsAppBanner, Why: "order on WhatsApp — the natural channel"},
	{Type: "contact", Why: "how to reach the kitchen"},
}

var clinicRecipe = []recipeEntry{
	{Type: "hero", Why: "calm, trustworthy first impression"},
	{Type: "services", Why: "treatments/consultations from the catalogue (by id)"},
	{Type: typeMulticolumn, Why: "credentials & why-us columns build trust fast"},
	{Type: typeHoursLocation, Why: "consultation hours + address + map"},
	{Type: typeFAQ, Why: "answer common patient questions upfront"},
	{Type: typeGoogleReviews, Why: "patients trust other patients"},
	{Type: typeTrustStrip, Why: "payment & trust reassurance"},
	{Type: "contact", Why: "book or ask — every path to reach the clinic"},
}

var genericRecipe = []recipeEntry{
	{Type: "hero", Why: "what the business does and for whom, in one line"},
	{Type: "services", Why: "what's on offer — items from the catalogue (by id)"},
	{Type: "about", Why: "the story behind the business"},
	{Type: "gallery", Why: "show the work/products visually"},
	{Type: typeTrustStrip, Why: "payment & trust reassurance"},
	{Type: typeGoogleReviews, Why: "social proof"},
	{Type: typeWhatsAppBanner, Why: "the WhatsApp entry point"},
	{Type: "contact", Why: "how to get in touch"},
}
