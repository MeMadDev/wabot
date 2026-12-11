package main

// Demo catalogues. Products mode matches the account's existing hotel bot
// (hotel-royal-orbit); Pets mode is a neighbourhood pet shop. Category names
// differ across modes on purpose: until migration 0063 a category name is
// unique per workspace, not per mode.

type item struct {
	Key, Category, Name, Desc string
	Paise                     int64
	MRPPaise                  int64 // 0 = no MRP shown
	Kind                      string
	Unit, Stock               string
}

const (
	kindProduct = "product"
	kindService = "service"
)

var hotelCategories = []string{"Rooms & Suites", "Orbit Kitchen", "Banquets & Events", "Bakery & Hampers", "Spa & Wellness"}

var hotelCatalogue = []item{
	{"room-deluxe", "Rooms & Suites", "Deluxe Room", "Queen bed, city view, breakfast for two included.", 450000, 520000, kindService, "per night", ""},
	{"room-premium", "Rooms & Suites", "Premium Room", "King bed, balcony, breakfast and evening tea included.", 580000, 650000, kindService, "per night", ""},
	{"room-exec-suite", "Rooms & Suites", "Executive Suite", "Separate living area, work desk, lounge access.", 890000, 0, kindService, "per night", ""},
	{"room-family-suite", "Rooms & Suites", "Family Suite", "Two connected rooms for up to 4 adults and 2 kids.", 1050000, 0, kindService, "per night", ""},
	{"room-presidential", "Rooms & Suites", "Royal Orbit Presidential Suite", "Top floor suite with private dining and butler service.", 1800000, 0, kindService, "per night", ""},
	{"room-extra-bed", "Rooms & Suites", "Extra Bed", "Rollaway bed with linen, breakfast included.", 120000, 0, kindService, "per night", ""},
	{"food-veg-thali", "Orbit Kitchen", "Veg Thali", "Paneer sabzi, dal, two seasonal veg, rice, 3 rotis, raita, sweet.", 45000, 0, kindProduct, "per plate", ""},
	{"food-nonveg-thali", "Orbit Kitchen", "Special Non-Veg Thali", "Butter chicken, mutton curry, dal, rice, rotis, salad, gulab jamun.", 65000, 0, kindProduct, "per plate", ""},
	{"food-paneer-butter", "Orbit Kitchen", "Paneer Butter Masala", "Cottage cheese in a rich tomato and cashew gravy.", 38000, 0, kindProduct, "half kg", ""},
	{"food-dal-makhani", "Orbit Kitchen", "Dal Makhani", "Slow cooked black dal finished with butter and cream.", 32000, 0, kindProduct, "half kg", ""},
	{"food-chicken-biryani", "Orbit Kitchen", "Chicken Dum Biryani", "Lucknowi style biryani with raita and salan.", 48000, 0, kindProduct, "per plate", ""},
	{"food-sunday-brunch", "Orbit Kitchen", "Sunday Brunch Buffet", "Live counters, chaat, mains and desserts, 12:30 to 4 pm.", 149900, 179900, kindService, "per person", ""},
	{"food-kids-meal", "Orbit Kitchen", "Kids Meal", "Mini pizza, fries and a milkshake.", 29900, 0, kindProduct, "per meal", ""},
	{"event-birthday", "Banquets & Events", "Birthday Party Package", "Decor, cake, DJ and buffet for up to 50 guests.", 4500000, 5200000, kindService, "per event", ""},
	{"event-engagement", "Banquets & Events", "Engagement Ceremony Package", "Banquet hall, stage decor and buffet for up to 150 guests.", 18500000, 0, kindService, "per event", ""},
	{"event-kitty", "Banquets & Events", "Kitty Party Package", "Private section, games host and hi-tea for 20 guests.", 1400000, 0, kindService, "per event", ""},
	{"event-meeting-room", "Banquets & Events", "Corporate Meeting Room", "Projector, Wi-Fi, two tea breaks and lunch, half day.", 1200000, 0, kindService, "half day", ""},
	{"event-mehendi-lawn", "Banquets & Events", "Mehendi Lawn Booking", "Open lawn with floral decor and dhol for up to 120 guests.", 9500000, 0, kindService, "per event", ""},
	{"bake-diwali-hamper", "Bakery & Hampers", "Diwali Dry Fruit Hamper", "Almonds, cashews, pistachios and a box of kaju katli.", 249900, 299900, kindProduct, "per hamper", "35"},
	{"bake-kaju-katli", "Bakery & Hampers", "Kaju Katli Box", "Fresh kaju katli made in our kitchen.", 75000, 0, kindProduct, "500 g", "60"},
	{"bake-black-forest", "Bakery & Hampers", "Black Forest Cake", "Eggless option available, order 6 hours ahead.", 95000, 0, kindProduct, "1 kg", "12"},
	{"bake-truffle-cake", "Bakery & Hampers", "Chocolate Truffle Cake", "Belgian chocolate ganache, eggless option available.", 115000, 0, kindProduct, "1 kg", "10"},
	{"bake-cookie-jar", "Bakery & Hampers", "Festive Cookie Jar", "Assorted butter, coconut and choco-chip cookies.", 45000, 0, kindProduct, "400 g", "40"},
	{"bake-corporate-hamper", "Bakery & Hampers", "Corporate Gift Hamper", "Dry fruits, cookies, chocolates and a brass diya, custom card.", 399900, 0, kindProduct, "per hamper", "25"},
	{"spa-swedish", "Spa & Wellness", "Swedish Massage", "Full body relaxing massage.", 280000, 0, kindService, "60 min", ""},
	{"spa-couple", "Spa & Wellness", "Couple Spa Package", "Side by side massage with steam and herbal tea.", 550000, 650000, kindService, "90 min", ""},
	{"spa-head-shoulder", "Spa & Wellness", "Head & Shoulder Massage", "Quick stress relief with warm oil.", 120000, 0, kindService, "30 min", ""},
	{"spa-pool-pass", "Spa & Wellness", "Pool Day Pass", "Rooftop pool access with a welcome drink.", 99900, 0, kindService, "per person", ""},
}

var petCategories = []string{"Pet Food", "Treats & Chews", "Grooming", "Accessories", "Health & Hygiene"}

var petCatalogue = []item{
	{"pf-rc-maxi", "Pet Food", "Royal Canin Maxi Adult", "Dry food for large breed adult dogs.", 345000, 365000, kindProduct, "4 kg", "14"},
	{"pf-rc-mini-puppy", "Pet Food", "Royal Canin Mini Puppy", "Dry food for small breed puppies up to 10 months.", 185000, 0, kindProduct, "2 kg", "9"},
	{"pf-pedigree-adult", "Pet Food", "Pedigree Adult Chicken & Veg", "Everyday dry food for adult dogs.", 265000, 289900, kindProduct, "10 kg", "18"},
	{"pf-drools-puppy", "Pet Food", "Drools Focus Puppy", "High protein puppy food.", 119000, 0, kindProduct, "3 kg", "11"},
	{"pf-farmina-gf", "Pet Food", "Farmina N&D Grain Free", "Grain-free food for sensitive dogs.", 329900, 0, kindProduct, "2.5 kg", "6"},
	{"pf-whiskas-adult", "Pet Food", "Whiskas Adult Ocean Fish", "Dry food for adult cats.", 56000, 0, kindProduct, "1.2 kg", "20"},
	{"pf-meo-persian", "Pet Food", "Me-O Persian", "Dry food for long-haired cats.", 52000, 0, kindProduct, "1.1 kg", "15"},
	{"pf-rc-kitten", "Pet Food", "Royal Canin Kitten", "Dry food for kittens up to 12 months.", 215000, 0, kindProduct, "2 kg", "7"},
	{"pf-sheba-pouch", "Pet Food", "Sheba Wet Food Pouch", "Tuna in gravy for cats.", 5500, 0, kindProduct, "70 g", "120"},
	{"tr-dentastix", "Treats & Chews", "Pedigree Dentastix", "Dental chew sticks, medium dogs.", 19900, 0, kindProduct, "7 pcs", "40"},
	{"tr-chicken-jerky", "Treats & Chews", "Chicken Jerky Strips", "Real chicken strips, no added colour.", 24900, 0, kindProduct, "100 g", "30"},
	{"tr-healthy-treats", "Treats & Chews", "Healthy Biscuit Treats", "Crunchy biscuits for training.", 18000, 0, kindProduct, "200 g", "25"},
	{"tr-cat-treats", "Treats & Chews", "Temptations Cat Treats", "Crunchy outside, soft inside.", 19900, 0, kindProduct, "85 g", "22"},
	{"tr-rawhide", "Treats & Chews", "Rawhide Bones", "Long lasting chew bones.", 29900, 0, kindProduct, "pack of 4", "18"},
	{"gr-full-small", "Grooming", "Full Grooming - Small Breed", "Bath, haircut, nail clipping and ear cleaning.", 120000, 0, kindService, "per session", ""},
	{"gr-full-large", "Grooming", "Full Grooming - Large Breed", "Bath, de-shedding, nail clipping and ear cleaning.", 180000, 0, kindService, "per session", ""},
	{"gr-bath", "Grooming", "Bath & Blow Dry", "Shampoo bath with blow dry and brushing.", 70000, 0, kindService, "per session", ""},
	{"gr-nails", "Grooming", "Nail Clipping", "Quick nail trim.", 20000, 0, kindService, "per session", ""},
	{"gr-tick-shampoo", "Grooming", "Tick & Flea Shampoo", "Gentle anti-tick shampoo.", 34900, 0, kindProduct, "200 ml", "16"},
	{"ac-collar", "Accessories", "Nylon Collar", "Adjustable collar with buckle, medium.", 29900, 0, kindProduct, "medium", "25"},
	{"ac-leash", "Accessories", "Retractable Leash", "5 m tape leash with brake.", 89900, 99900, kindProduct, "5 m", "10"},
	{"ac-litter", "Accessories", "Clumping Cat Litter", "Low dust, lavender scent.", 79900, 0, kindProduct, "10 kg", "14"},
	{"ac-bowl", "Accessories", "Steel Feeding Bowl", "Anti-skid stainless steel bowl.", 24900, 0, kindProduct, "medium", "30"},
	{"ac-squeaky", "Accessories", "Squeaky Chew Toy", "Durable rubber toy.", 19900, 0, kindProduct, "1 pc", "35"},
	{"ac-scratcher", "Accessories", "Cat Scratcher", "Cardboard scratcher with catnip.", 64900, 0, kindProduct, "1 pc", "8"},
	{"hh-dewormer", "Health & Hygiene", "Deworming Tablet", "As advised by your vet.", 12000, 0, kindProduct, "1 tab", "50"},
	{"hh-spot-on", "Health & Hygiene", "Tick & Flea Spot-On", "Monthly spot-on for medium dogs.", 65000, 0, kindProduct, "1 pipette", "20"},
	{"hh-multivit", "Health & Hygiene", "Multivitamin Syrup", "Daily supplement for coat and joints.", 32000, 0, kindProduct, "200 ml", "12"},
	{"hh-ear-clean", "Health & Hygiene", "Ear Cleaning Solution", "Gentle ear cleaner.", 27500, 0, kindProduct, "100 ml", "15"},
	{"hh-poop-bags", "Health & Hygiene", "Poop Bags", "Biodegradable, 8 rolls.", 24900, 0, kindProduct, "120 bags", "28"},
}

// itemByKey looks up a catalogue item (panics on a typo: the data is static).
func itemByKey(cat []item, key string) item {
	for _, it := range cat {
		if it.Key == key {
			return it
		}
	}
	panic("seeddemo: unknown catalogue key " + key)
}

// rupees formats paise as "₹1,23,456" (Indian grouping, no paise: every demo
// price is a whole rupee amount).
func rupees(paise int64) string {
	r := paise / 100
	s := itoa(r)
	if len(s) <= 3 {
		return "₹" + s
	}
	head, tail := s[:len(s)-3], s[len(s)-3:]
	out := ""
	for len(head) > 2 {
		out = "," + head[len(head)-2:] + out
		head = head[:len(head)-2]
	}
	return "₹" + head + out + "," + tail
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
