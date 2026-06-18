package reputation

import "strings"

// criteriaSet maps a business kind to the review dimensions a genuine customer
// would mention. The matcher checks the hint (Google primaryType + the owner's
// category text) against each set's keywords — so a "hair_salon" or a category of
// "salon" both resolve to the salon dimensions. This is what makes suggestions
// business-type-INTELLIGENT: a hotel review talks about the room, a restaurant
// review about the food. Mirrors the WhatsApp bot's business-type playbook.
type criteriaSet struct {
	keywords []string
	dims     []string
}

var criteriaSets = []criteriaSet{
	{
		keywords: []string{"hotel", "lodging", "motel", "resort", "guest_house", "guesthouse", "hostel", "bed_and_breakfast", "homestay"},
		dims:     []string{"room comfort and cleanliness", "the staff and service", "the location", "breakfast or food", "value for money", "the amenities"},
	},
	{
		keywords: []string{"restaurant", "cafe", "coffee", "bakery", "bar", "food", "meal", "dining", "diner", "eatery", "bistro", "pizza", "dhaba"},
		dims:     []string{"a specific dish they loved", "the taste and freshness", "the service", "the ambiance", "value for money", "that they'll come back"},
	},
	{
		keywords: []string{"salon", "spa", "beauty", "hair", "barber", "nail", "makeup", "massage", "parlour", "parlor"},
		dims:     []string{"the result/finish", "the stylist's or therapist's skill", "cleanliness and hygiene", "the friendly staff", "the booking and wait time", "value for money"},
	},
	{
		keywords: []string{"doctor", "dentist", "clinic", "hospital", "health", "medical", "physio", "pharmacy", "veterinary", "vet", "therapist"},
		dims:     []string{"the quality of care", "the doctor's/staff's manner", "the wait time", "cleanliness of the facility", "how clearly things were explained", "that they'd recommend it"},
	},
	{
		keywords: []string{"gym", "fitness", "yoga", "crossfit", "pilates", "sports", "training", "dance"},
		dims:     []string{"the equipment and facilities", "the trainers/instructors", "cleanliness", "the atmosphere", "value for money", "the results they're seeing"},
	},
	{
		keywords: []string{"store", "shop", "retail", "clothing", "boutique", "electronics", "jewelry", "jewellery", "furniture", "grocery", "supermarket", "market", "print"},
		dims:     []string{"the product quality", "the selection/variety", "the helpful staff", "the price/value", "that they'll shop again", "how easy it was to find what they wanted"},
	},
	{
		keywords: []string{"repair", "mechanic", "car", "auto", "plumber", "electrician", "contractor", "service", "cleaning", "moving", "painter", "garage"},
		dims:     []string{"the quality of the work", "the professionalism", "how quickly it was done", "fair and transparent pricing", "that they'd hire them again"},
	},
	{
		keywords: []string{"school", "education", "tutor", "coaching", "academy", "institute", "training_center", "college", "learning"},
		dims:     []string{"the teaching quality", "the staff and teachers", "the facilities", "the progress/results", "value for money"},
	},
}

// defaultDims are used when the business type doesn't match any set.
var defaultDims = []string{"the service", "the friendly staff", "the quality", "value for money", "that they'd recommend it", "how the experience made them feel"}

// criteriaFor returns the review dimensions for a business, matched from a hint
// (Google primaryType + the owner's category text). Always returns a usable set.
func criteriaFor(hint string) []string {
	h := strings.ToLower(hint)
	for _, set := range criteriaSets {
		for _, kw := range set.keywords {
			if strings.Contains(h, kw) {
				return set.dims
			}
		}
	}
	return defaultDims
}
