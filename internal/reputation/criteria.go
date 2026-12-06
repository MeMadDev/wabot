package reputation

import (
	"fmt"
	"strings"
)

// criteriaSet maps a business kind to the review dimensions a genuine customer
// would mention. The matcher checks the hint (Google primaryType + the owner's
// category text) against each set's keywords — so a "hair_salon" or a category of
// "salon" both resolve to the salon dimensions. This is what makes suggestions
// business-type-INTELLIGENT: a hotel review talks about the room, a restaurant
// review about the food. Mirrors the WhatsApp bot's business-type playbook.
type criteriaSet struct {
	keywords []string
	dims     []string
	// fallback are full review sentences (%s = business name) used as a NON-LLM
	// safety net. They're phrased to fit the KIND of business (a product, a salon,
	// an artist, a clinic…), never assuming a physical "visit" to a place.
	fallback []string
}

var criteriaSets = []criteriaSet{
	{
		keywords: []string{"hotel", "lodging", "motel", "resort", "guest_house", "guesthouse", "hostel", "bed_and_breakfast", "homestay"},
		dims:     []string{"room comfort and cleanliness", "the staff and service", "the location", "breakfast or food", "value for money", "the amenities"},
		fallback: []string{"Lovely stay at %s. Room was clean and the staff were so welcoming.", "Really comfortable stay at %s, great location and good value.", "%s looked after us really well. Would happily stay again."},
	},
	{
		keywords: []string{"restaurant", "cafe", "coffee", "bakery", "bar", "food", "meal", "dining", "diner", "eatery", "bistro", "pizza", "dhaba"},
		dims:     []string{"a specific dish they loved", "the taste and freshness", "the service", "the ambiance", "value for money", "that they'll come back"},
		fallback: []string{"The food at %s was delicious, fresh and full of flavour. Will order again.", "Really enjoyed %s, tasty food and friendly service.", "%s never disappoints. Great food and great value."},
	},
	{
		keywords: []string{"salon", "spa", "beauty", "hair", "barber", "nail", "makeup", "massage", "parlour", "parlor"},
		dims:     []string{"the result/finish", "the stylist's or therapist's skill", "cleanliness and hygiene", "the friendly staff", "the booking and wait time", "value for money"},
		fallback: []string{"Really happy with how it turned out at %s. So skilled and friendly.", "%s did a lovely job, I felt great after. Highly recommend.", "Lovely experience with %s, they really know what they're doing."},
	},
	{
		keywords: []string{"photographer", "photography", "artist", "art", "designer", "design", "tattoo", "studio", "music", "creator", "maker", "craft", "handmade", "decor"},
		dims:     []string{"the talent and creativity", "how it turned out vs what they wanted", "the professionalism", "communication and ease of working together", "value for money", "that they'd use them again"},
		fallback: []string{"%s is so talented! Loved the work, exactly what I imagined.", "Brilliant work from %s. Creative, professional and a pleasure to deal with.", "So happy with what %s created for me. Highly recommend their work."},
	},
	{
		keywords: []string{"doctor", "dentist", "clinic", "hospital", "health", "medical", "physio", "pharmacy", "veterinary", "vet", "therapist"},
		dims:     []string{"the quality of care", "the doctor's/staff's manner", "the wait time", "cleanliness of the facility", "how clearly things were explained", "that they'd recommend it"},
		fallback: []string{"Really good care from %s. Kind, professional and explained everything clearly.", "%s looked after me so well. Highly recommend.", "Great experience with %s, felt in really good hands."},
	},
	{
		keywords: []string{"gym", "fitness", "yoga", "crossfit", "pilates", "sports", "training", "dance"},
		dims:     []string{"the equipment and facilities", "the trainers/instructors", "cleanliness", "the atmosphere", "value for money", "the results they're seeing"},
		fallback: []string{"Love training with %s. Great support and a brilliant atmosphere.", "%s keeps me motivated, really good trainers and facilities.", "Really happy with %s, friendly and worth every rupee."},
	},
	{
		keywords: []string{"store", "shop", "retail", "clothing", "boutique", "electronics", "jewelry", "jewellery", "furniture", "grocery", "supermarket", "market", "print", "product"},
		dims:     []string{"the product quality", "the selection/variety", "the helpful staff", "the price/value", "that they'll buy again", "how easy it was to find what they wanted"},
		fallback: []string{"Really happy with what I got from %s. Great quality and exactly what I wanted.", "%s has a lovely selection and fair prices. Will buy again.", "Great products from %s and so helpful. Highly recommend."},
	},
	{
		keywords: []string{"repair", "mechanic", "car", "auto", "plumber", "electrician", "contractor", "service", "cleaning", "moving", "painter", "garage"},
		dims:     []string{"the quality of the work", "the professionalism", "how quickly it was done", "fair and transparent pricing", "that they'd hire them again"},
		fallback: []string{"%s did a great job, professional and quick. Fair price too.", "Really happy with the work from %s. Reliable, would hire again.", "%s sorted everything with no fuss. Highly recommend."},
	},
	{
		keywords: []string{"school", "education", "tutor", "coaching", "academy", "institute", "training_center", "college", "learning"},
		dims:     []string{"the teaching quality", "the staff and teachers", "the facilities", "the progress/results", "value for money"},
		fallback: []string{"Great teaching at %s. Helpful staff and I've learned so much.", "%s is excellent, my progress has been brilliant. Highly recommend.", "Really happy with %s, supportive teachers and a great environment."},
	},
}

// defaultDims / neutralFallback are used when the business type matches no set —
// phrased to fit ANY business (product, service, creative, place).
var defaultDims = []string{"the service", "the friendly staff", "the quality", "value for money", "that they'd recommend it", "how the experience made them feel"}

var neutralFallback = []string{
	"Really happy with %s. Great quality and exactly what I was hoping for.",
	"Highly recommend %s. Friendly, professional and a great result.",
	"%s did a brilliant job, couldn't be happier.",
	"So pleased with %s, everything was great from start to finish.",
	"Genuinely great experience with %s, will definitely use them again.",
	"Can't recommend %s enough, really good and lovely to deal with.",
}

// criticalFallback / mixedFallback are honest NON-LLM safety-net reviews for low
// and middling ratings, so a bad experience never gets a glowing draft when the LLM
// is unavailable (anti-deception). Generic (not type-specific)
// — the honesty matters more than the business kind here. %s = business name.
var criticalFallback = []string{
	"Honestly disappointed with %s. Not what I hoped for and I wouldn't go back.",
	"Not a great experience with %s. A few things really let it down.",
	"Expected better from %s. It fell short and I left unhappy.",
	"%s didn't work out for me this time. Wouldn't recommend based on my experience.",
	"Sadly %s missed the mark for me. Hope they sort things out.",
	"Not impressed with %s. Definitely room for improvement.",
}

var mixedFallback = []string{
	"Mixed experience at %s. Some things were fine, others not so much.",
	"%s was okay. Not bad, but not great either.",
	"A bit hit and miss with %s. Room for improvement.",
	"%s was alright. Parts were good, parts were disappointing.",
	"Decent enough at %s, but a few things could be better.",
	"So-so experience with %s. Middle of the road for me.",
}

// criteriaFor returns the review dimensions for a business, matched from a hint
// (Google primaryType + the owner's category text). Always returns a usable set.
func criteriaFor(hint string) []string {
	if set, ok := matchSet(hint); ok {
		return set.dims
	}
	return defaultDims
}

// fallbackReviewsForRating returns honest safety-net reviews matching the rating:
// critical for low stars, mixed for a middling 3, positive+type-aware for high.
func fallbackReviewsForRating(hint, name string, rating, n int) []string {
	switch {
	case rating <= 2:
		return fillTemplates(criticalFallback, name, n)
	case rating == 3:
		return fillTemplates(mixedFallback, name, n)
	default:
		return fallbackReviews(hint, name, n)
	}
}

// fallbackReviews returns up to n type-fitting + neutral POSITIVE review sentences
// (filled with the business name), deduped. Used only when the LLM is unavailable.
func fallbackReviews(hint, name string, n int) []string {
	var templates []string
	if set, ok := matchSet(hint); ok {
		templates = append(templates, set.fallback...)
	}
	templates = append(templates, neutralFallback...)
	return fillTemplates(templates, name, n)
}

// fillTemplates renders up to n review templates with the business name, deduped.
func fillTemplates(templates []string, name string, n int) []string {
	if strings.TrimSpace(name) == "" {
		name = "them"
	}
	seen := map[string]bool{}
	out := make([]string, 0, n)
	for _, t := range templates {
		line := fmt.Sprintf(t, name)
		if seen[line] {
			continue
		}
		seen[line] = true
		out = append(out, line)
		if len(out) == n {
			break
		}
	}
	return out
}

// matchSet finds the criteria set whose keywords appear in the hint.
func matchSet(hint string) (criteriaSet, bool) {
	h := strings.ToLower(hint)
	for _, set := range criteriaSets {
		for _, kw := range set.keywords {
			if strings.Contains(h, kw) {
				return set, true
			}
		}
	}
	return criteriaSet{}, false
}
