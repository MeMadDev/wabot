package knowledge

import (
	"strings"
	"unicode"
)

// The industry starter checklists: the details customers of each kind of
// business usually ask about. Plain data (no LLM) so it is free, instant and
// testable. An item counts as covered when a fact carries its key, or a fact /
// the bot's own instructions mention one of its keywords.

// Item is one common detail customers ask about.
type Item struct {
	Key      string   `json:"key"`      // stable id, e.g. "hotel.checkin"
	Question string   `json:"question"` // the fact name we pre-fill, e.g. "Check-in / check-out time"
	Example  string   `json:"example"`  // placeholder answer shown to the owner
	Keywords []string `json:"-"`        // lower-case phrases that mean "already covered"
}

// Industry is one business type and its checklist.
type Industry struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Items []Item `json:"items"`
	// detect are lower-case words in the bot's name/instructions that suggest this type.
	detect []string
}

// IndustryGeneral is the fallback when the business type is unknown.
const IndustryGeneral = "general"

// IndustryPetShop is the pet-shop checklist; a workspace running the pet shop
// system gets it by default (BuildChecklistWithDefault).
const IndustryPetShop = "pet_shop"

// Industries is the catalogue, in selector order. Keep items to what customers
// genuinely ask on WhatsApp in India.
var Industries = []Industry{
	{ID: "hotel", Label: "Hotel / homestay", detect: []string{"hotel", "resort", "homestay", "home stay", "guest house", "guesthouse", "lodge", "hostel", "villa", "rooms", "check-in"},
		Items: []Item{
			{Key: "hotel.checkin", Question: "Check-in / check-out time", Example: "Check-in 12:00 PM, check-out 11:00 AM. Early check-in on request.", Keywords: []string{"check-in", "checkin", "check in", "check-out", "checkout"}},
			{Key: "hotel.meals", Question: "Restaurant / meals", Example: "In-house restaurant, 7 AM–10:30 PM. Breakfast included with every room.", Keywords: []string{"restaurant", "breakfast", "meals", "dining", "food"}},
			{Key: "hotel.smoking", Question: "Smoking policy", Example: "Rooms are non-smoking. Smoking allowed on the terrace.", Keywords: []string{"smoking", "smoke"}},
			{Key: "hotel.amenities", Question: "Room amenities (TV, AC, Wi-Fi)", Example: "All rooms have AC, a 32\" TV, free Wi-Fi and hot water.", Keywords: []string{"wifi", "wi-fi", " tv", "television", "air condition", " ac "}},
			{Key: "hotel.parking", Question: "Parking", Example: "Free parking for cars and bikes inside the property.", Keywords: []string{"parking"}},
			{Key: "hotel.pets", Question: "Pets allowed?", Example: "Sorry, pets are not allowed.", Keywords: []string{" pet", " dog"}},
			{Key: "hotel.cancellation", Question: "Cancellation policy", Example: "Free cancellation up to 48 hours before check-in; after that 1 night is charged.", Keywords: []string{"cancellation", "cancel", "refund"}},
			{Key: "hotel.location", Question: "Address / Google Maps link", Example: "MG Road, Udaipur. Map: https://maps.google.com/…", Keywords: []string{"address", "location", "maps.google", "goo.gl/maps", "map link"}},
			{Key: "hotel.nearby", Question: "Nearby places to visit", Example: "City Palace 2 km, Lake Pichola 1 km, Fateh Sagar 4 km.", Keywords: []string{"nearby", "near by", "attractions", "places to visit", "sightseeing"}},
			{Key: "hotel.transport", Question: "Distance from airport / railway station", Example: "Airport 22 km (40 min), railway station 3 km. Pickup ₹800 on request.", Keywords: []string{"airport", "railway", "station", "pickup", "pick-up"}},
			{Key: "hotel.id", Question: "ID required at check-in", Example: "Government photo ID for every adult guest (Aadhaar, passport, driving licence). Local IDs accepted.", Keywords: []string{"aadhaar", "id proof", "photo id", "identity", "id required"}},
			{Key: "hotel.couples", Question: "Unmarried couples / extra guests", Example: "Unmarried couples welcome with valid IDs. Extra bed ₹500/night.", Keywords: []string{"couple", "extra bed", "extra person", "extra guest"}},
		}},
	{ID: "salon", Label: "Salon / spa", detect: []string{"salon", "saloon", "spa", "parlour", "parlor", "beauty", "haircut", "facial", "makeup", "make-up", "unisex"},
		Items: []Item{
			{Key: "salon.timings", Question: "Opening hours", Example: "10 AM – 8 PM, all days. Closed on Tuesdays.", Keywords: []string{"timing", "hours"}},
			{Key: "salon.appointment", Question: "Walk-in or appointment?", Example: "Walk-ins welcome; book ahead on weekends to avoid waiting.", Keywords: []string{"appointment", "walk-in", "walk in", "booking"}},
			{Key: "salon.home", Question: "Home service", Example: "Home service available within 5 km, ₹200 extra.", Keywords: []string{"home service", "home visit", "at home"}},
			{Key: "salon.cancellation", Question: "Cancellation / rescheduling", Example: "Free reschedule up to 2 hours before your slot.", Keywords: []string{"cancellation", "cancel", "reschedule"}},
			{Key: "salon.products", Question: "Products / brands used", Example: "We use L'Oréal, Lakmé and O3+ products.", Keywords: []string{"brand", "products used", "l'oreal", "loreal"}},
			{Key: "salon.staff", Question: "Women staff / unisex?", Example: "Unisex salon with women stylists available on request.", Keywords: []string{"female staff", "women staff", "lady", "unisex"}},
			{Key: "salon.location", Question: "Address / Google Maps link", Example: "Shop 4, Sector 18 market, Noida. Map: https://maps.google.com/…", Keywords: []string{"address", "location", "maps.google", "goo.gl/maps"}},
			{Key: "salon.payment", Question: "Payment methods", Example: "UPI, cards and cash accepted.", Keywords: []string{"upi", "payment", "cash", "card"}},
		}},
	{ID: "restaurant", Label: "Restaurant / cafe / home chef", detect: []string{"restaurant", "cafe", "café", "dhaba", "kitchen", "tiffin", "bakery", "cake", "biryani", "pizza", "menu", "food", "chef", "thali"},
		Items: []Item{
			{Key: "food.veg", Question: "Veg / non-veg / Jain", Example: "Pure veg kitchen. Jain options on request.", Keywords: []string{"veg", "non-veg", "jain", "eggless"}},
			{Key: "food.timings", Question: "Opening hours", Example: "12 PM – 11 PM, all days.", Keywords: []string{"timing", "hours"}},
			{Key: "food.delivery", Question: "Delivery area & charges", Example: "Free delivery within 4 km; ₹40 beyond. Also on Swiggy/Zomato.", Keywords: []string{"delivery", "deliver"}},
			{Key: "food.reservation", Question: "Table reservations", Example: "Reservations for 6+ people; call or message us.", Keywords: []string{"reservation", "reserve", "book a table", "table booking"}},
			{Key: "food.minimum", Question: "Minimum order / advance notice", Example: "Minimum order ₹300. Cakes need 24 hours' notice.", Keywords: []string{"minimum order", "advance", "notice"}},
			{Key: "food.party", Question: "Party / bulk orders", Example: "Bulk orders for 20+ people with 2 days' notice.", Keywords: []string{"bulk", "party", "catering"}},
			{Key: "food.location", Question: "Address / Google Maps link", Example: "Near City Mall, Indore. Map: https://maps.google.com/…", Keywords: []string{"address", "location", "maps.google", "goo.gl/maps"}},
			{Key: "food.payment", Question: "Payment methods", Example: "UPI, cards and cash on delivery.", Keywords: []string{"upi", "payment", "cash", " cod"}},
		}},
	{ID: "clinic", Label: "Clinic / doctor", detect: []string{"clinic", "doctor", "dr.", "hospital", "dental", "dentist", "physio", "skin", "derma", "ayurved", "homeopath", "diagnostic", "pathology", "lab test"},
		Items: []Item{
			{Key: "clinic.timings", Question: "OPD / clinic timings", Example: "Mon–Sat 10 AM–2 PM and 5–8 PM. Sunday closed.", Keywords: []string{"timing", "opd", "hours"}},
			{Key: "clinic.fees", Question: "Consultation fee", Example: "₹500 first visit, ₹300 follow-up within 7 days.", Keywords: []string{" fee", "fees", "consultation charge"}},
			{Key: "clinic.doctors", Question: "Doctors & specialities", Example: "Dr. A. Sharma (MBBS, MD Dermatology), 15 years' experience.", Keywords: []string{"dr.", "doctor", "mbbs", "speciali"}},
			{Key: "clinic.appointment", Question: "How to book an appointment", Example: "Book on WhatsApp with your name and preferred time; walk-ins wait longer.", Keywords: []string{"appointment", "booking", "walk-in"}},
			{Key: "clinic.emergency", Question: "Emergency / after-hours", Example: "For emergencies please visit the nearest hospital or call 108.", Keywords: []string{"emergency", "after hours", "24x7", "24/7"}},
			{Key: "clinic.insurance", Question: "Insurance / payment", Example: "Cash, UPI and cards. No cashless insurance.", Keywords: []string{"insurance", "cashless", "upi", "payment"}},
			{Key: "clinic.reports", Question: "Reports / home sample collection", Example: "Reports on WhatsApp in 24 hours. Home collection ₹150.", Keywords: []string{"report", "home collection", "sample"}},
			{Key: "clinic.location", Question: "Address / Google Maps link", Example: "2nd floor, Apollo Pharmacy building, Andheri West. Map: https://maps.google.com/…", Keywords: []string{"address", "location", "maps.google", "goo.gl/maps"}},
		}},
	// Listed before boutique so "… Pet Shop" (one hit each on "pet shop" and
	// "shop") resolves here: ties go to catalogue order. Detect words start with
	// a space (a word start) so "carpet shop" and "hotdog" don't count.
	{ID: IndustryPetShop, Label: "Pet shop / pet grooming", detect: []string{" pet shop", " pet store", " pet food", " pets", " pet care", " pet groom", " dog", " pupp", " kitten", " cat food", " paws", " aquarium", " kennel", " pedigree", " royal canin"},
		Items: []Item{
			{Key: "pet.brands", Question: "Brands you stock", Example: "Royal Canin, Pedigree, Drools, Farmina and Whiskas. Other brands on order in 2–3 days.", Keywords: []string{"brand", "royal canin", "pedigree", "drools", "farmina", "whiskas"}},
			{Key: "pet.delivery", Question: "Home delivery area & charge", Example: "Free home delivery within 5 km on orders above ₹500; otherwise ₹40. Same day if ordered before 6 PM.", Keywords: []string{"delivery", "deliver"}},
			{Key: "pet.grooming", Question: "Grooming services & prices", Example: "Bath & blow-dry ₹600, full grooming ₹1,200 (small breeds), ₹1,600 (large breeds). Nail trim ₹150.", Keywords: []string{"grooming", "groom", "bath", "haircut", "nail trim"}},
			{Key: "pet.booking", Question: "How to book grooming / how early", Example: "Book on WhatsApp at least one day ahead. Slots 11 AM–6 PM, Tuesday closed.", Keywords: []string{"appointment", "slot", "book ahead", "day ahead", "in advance", "walk-in", "walk in"}},
			{Key: "pet.returns", Question: "Return / exchange on food", Example: "Sealed, unopened packs can be exchanged within 7 days with the bill. No return on opened food.", Keywords: []string{"return", "exchange", "refund"}},
			{Key: "pet.timings", Question: "Opening hours", Example: "10 AM – 9 PM, all days.", Keywords: []string{"timing", "hours"}},
			{Key: "pet.payment", Question: "Payment methods", Example: "UPI, cards and cash. Cash on delivery for home orders.", Keywords: []string{"upi", "payment", "cash", " cod"}},
			{Key: "pet.boarding", Question: "Boarding / day care", Example: "We don't offer boarding. (Or: boarding ₹700 per night, vaccination card required.)", Keywords: []string{"boarding", "day care", "daycare", "hostel"}},
			{Key: "pet.vet", Question: "Vet you work with / recommend", Example: "No vet in the shop. Nearest clinic: Dr. Rao's Pet Clinic, 500 m away, 98xxxxxx10.", Keywords: []string{" vet", "veterinar", "pet clinic"}},
			{Key: "pet.location", Question: "Shop address / Google Maps link", Example: "Shop 7, Sector 50 market, Noida. Map: https://maps.google.com/…", Keywords: []string{"address", "location", "maps.google", "goo.gl/maps"}},
		}},
	{ID: "boutique", Label: "Boutique / clothing / shop", detect: []string{"boutique", "saree", "sari", "kurti", "lehenga", "clothing", "fashion", "garment", "apparel", "jewellery", "jewelry", "shop", "store", "collection"},
		Items: []Item{
			{Key: "shop.sizes", Question: "Sizes available / size chart", Example: "Sizes S to XXL. Size chart: S=36, M=38, L=40, XL=42, XXL=44.", Keywords: []string{"size", "sizes", "size chart"}},
			{Key: "shop.returns", Question: "Return / exchange policy", Example: "Exchange within 7 days if unused with tags. No returns on sale items.", Keywords: []string{"return", "exchange", "refund"}},
			{Key: "shop.delivery", Question: "Delivery time & charges", Example: "3–5 days across India. Free delivery above ₹999, else ₹70.", Keywords: []string{"delivery", "shipping", "dispatch"}},
			{Key: "shop.cod", Question: "Cash on delivery (COD)?", Example: "COD available up to ₹5,000 (₹50 extra).", Keywords: []string{" cod", "cash on delivery"}},
			{Key: "shop.payment", Question: "Payment methods", Example: "UPI, cards, net banking and COD.", Keywords: []string{"upi", "payment", "net banking"}},
			{Key: "shop.customisation", Question: "Stitching / customisation", Example: "Blouse stitching in 5 days, ₹600.", Keywords: []string{"stitch", "custom", "alteration", "tailor"}},
			{Key: "shop.store", Question: "Shop address / visit timings", Example: "Visit us at Lajpat Nagar II, 11 AM–8 PM (Mon closed).", Keywords: []string{"address", "visit", "location", "maps.google"}},
			{Key: "shop.wholesale", Question: "Wholesale / bulk orders", Example: "Wholesale price on 10+ pieces — ask for the catalogue.", Keywords: []string{"wholesale", "bulk", "reseller"}},
		}},
	{ID: "tuition", Label: "Tuition / coaching / classes", detect: []string{"tuition", "coaching", "classes", "academy", "institute", "school", "course", "batch", "tutor", "training", "dance", "music", "yoga", "gym", "fitness"},
		Items: []Item{
			{Key: "class.batches", Question: "Batches & timings", Example: "Morning 7–8 AM and evening 6–7 PM, Mon–Fri.", Keywords: []string{"batch", "timing", "schedule"}},
			{Key: "class.fees", Question: "Fees & payment plan", Example: "₹2,000/month or ₹10,000 for 6 months. Pay by UPI.", Keywords: []string{" fee", "fees"}},
			{Key: "class.demo", Question: "Free demo / trial class", Example: "One free demo class — message us to book.", Keywords: []string{"demo", "trial"}},
			{Key: "class.mode", Question: "Online or offline?", Example: "Both: centre in Kota and live online classes.", Keywords: []string{"online", "offline", "zoom"}},
			{Key: "class.subjects", Question: "Subjects / levels / boards", Example: "Maths & Science for classes 8–12 (CBSE, ICSE).", Keywords: []string{"subject", "cbse", "icse", "class 1", "level"}},
			{Key: "class.teacher", Question: "Teacher experience", Example: "Taught by Priya Mehta, M.Sc., 10 years' experience.", Keywords: []string{"teacher", "faculty", "experience", "trainer"}},
			{Key: "class.batchsize", Question: "Batch size", Example: "Max 15 students per batch.", Keywords: []string{"batch size", "students per"}},
			{Key: "class.location", Question: "Centre address / Google Maps link", Example: "Near Talwandi circle, Kota. Map: https://maps.google.com/…", Keywords: []string{"address", "location", "maps.google", "goo.gl/maps"}},
		}},
	{ID: IndustryGeneral, Label: "Other business",
		Items: []Item{
			{Key: "gen.timings", Question: "Business hours", Example: "Mon–Sat, 10 AM – 7 PM.", Keywords: []string{"timing", "hours"}},
			{Key: "gen.location", Question: "Address / Google Maps link", Example: "Shop 12, Main Market. Map: https://maps.google.com/…", Keywords: []string{"address", "location", "maps.google", "goo.gl/maps"}},
			{Key: "gen.delivery", Question: "Delivery / service area", Example: "We deliver across the city; outside, by courier in 3–5 days.", Keywords: []string{"delivery", "deliver", "service area", "shipping"}},
			{Key: "gen.payment", Question: "Payment methods", Example: "UPI, cards and cash.", Keywords: []string{"upi", "payment", "cash"}},
			{Key: "gen.returns", Question: "Refund / cancellation policy", Example: "Full refund if cancelled within 24 hours.", Keywords: []string{"refund", "return", "cancellation", "cancel"}},
			{Key: "gen.contact", Question: "Talk to a person", Example: "Call us on 98xxxxxx10, 10 AM–7 PM.", Keywords: []string{"call us", "phone", "contact"}},
		}},
}

// FindIndustry returns the catalogue entry for id (general when unknown).
func FindIndustry(id string) Industry {
	id = strings.ToLower(strings.TrimSpace(id))
	for _, in := range Industries {
		if in.ID == id {
			return in
		}
	}
	return Industries[len(Industries)-1]
}

// ValidIndustry reports whether id is a catalogue industry id ("" is not).
func ValidIndustry(id string) bool {
	for _, in := range Industries {
		if in.ID == id {
			return true
		}
	}
	return false
}

// DetectIndustry guesses the business type from the bot's name + instructions:
// the industry with the most distinct detect-word hits (ties go to catalogue
// order), or general when nothing matches.
func DetectIndustry(text string) string {
	t := " " + strings.ToLower(text) + " "
	words := " " + strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return ' '
	}, strings.ToLower(text)) + " "
	best, bestHits := IndustryGeneral, 0
	for _, in := range Industries {
		hits := 0
		for _, w := range in.detect {
			// words is the text with punctuation as spaces, so a word-start
			// keyword (" dog") also matches "(dogs" and "Paws&Dogs".
			if strings.Contains(t, w) || strings.Contains(words, w) {
				hits++
			}
		}
		if hits > bestHits {
			best, bestHits = in.ID, hits
		}
	}
	return best
}

// ChecklistItem is one checklist row as shown to the owner.
type ChecklistItem struct {
	Item
	Covered bool   `json:"covered"`
	Source  string `json:"source,omitempty"` // "fact" | "instructions" when covered
}

// Checklist is the progress view: "x of y common details added".
type Checklist struct {
	Industry   string           `json:"industry"`
	Label      string           `json:"label"`
	Detected   bool             `json:"detected"` // true when guessed (owner hasn't picked)
	Locked     bool             `json:"locked"`   // true when the bot's mode sets the type; the owner can't change it
	Items      []ChecklistItem  `json:"items"`
	Covered    int              `json:"covered"`
	Total      int              `json:"total"`
	Industries []IndustryOption `json:"industries"`
}

// IndustryOption is one entry of the business-type selector.
type IndustryOption struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// BuildChecklist evaluates an industry's items against the bot's facts and
// instructions. chosen is the owner-picked type ("" → detected from the
// instructions and bot name).
func BuildChecklist(chosen, botName, instructions string, facts []Fact) Checklist {
	return BuildChecklistWithDefault(chosen, "", botName, instructions, facts)
}

// BuildChecklistWithDefault is BuildChecklist for a business whose type is
// already known from elsewhere (the bot's mode): a valid fallback wins over
// any owner pick and the checklist is reported Locked, not Detected.
func BuildChecklistWithDefault(chosen, fallback, botName, instructions string, facts []Fact) Checklist {
	detected, locked := false, false
	switch {
	case ValidIndustry(fallback):
		chosen, locked = fallback, true
	case ValidIndustry(chosen):
	default:
		chosen, detected = DetectIndustry(botName+" "+instructions), true
	}
	in := FindIndustry(chosen)
	factKeys := map[string]bool{}
	var factText strings.Builder
	for _, f := range facts {
		if f.TopicKey != "" {
			factKeys[f.TopicKey] = true
		}
		factText.WriteString(" " + strings.ToLower(f.Question+" "+f.Answer) + " ")
	}
	ft := factText.String()
	it := " " + strings.ToLower(instructions) + " "
	cl := Checklist{Industry: in.ID, Label: in.Label, Detected: detected, Locked: locked, Total: len(in.Items)}
	for _, item := range in.Items {
		ci := ChecklistItem{Item: item}
		switch {
		case factKeys[item.Key] || mentionsAny(ft, item.Keywords):
			ci.Covered, ci.Source = true, "fact"
		case mentionsAny(it, item.Keywords):
			ci.Covered, ci.Source = true, "instructions"
		}
		if ci.Covered {
			cl.Covered++
		}
		cl.Items = append(cl.Items, ci)
	}
	for _, x := range Industries {
		cl.Industries = append(cl.Industries, IndustryOption{ID: x.ID, Label: x.Label})
	}
	return cl
}

func mentionsAny(text string, words []string) bool {
	for _, w := range words {
		if strings.Contains(text, w) {
			return true
		}
	}
	return false
}
