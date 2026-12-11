package knowledge

import (
	"fmt"
	"strings"
	"testing"
)

func TestNormalizeDedupesNearIdenticalQuestions(t *testing.T) {
	same := []string{
		"Is smoking allowed in rooms?",
		"is smoking allowed in the rooms",
		"Smoking allowed in room??",
		"  IS SMOKING   ALLOWED IN ROOMS ? ",
	}
	want := Normalize(same[0])
	for _, q := range same[1:] {
		if got := Normalize(q); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", q, got, want)
		}
	}
	if Normalize("Do you have parking?") == want {
		t.Error("different questions must not collide")
	}
	if Normalize("कमरे में धूम्रपान?") == "" {
		t.Error("non-Latin questions must keep a key")
	}
	if Normalize("??") == "" {
		t.Error("punctuation-only input still needs a non-empty key")
	}
}

func TestCleanFact(t *testing.T) {
	f, err := CleanFact(Fact{Question: "  Check-in \n time ", Answer: " 12 PM "})
	if err != nil || f.Question != "Check-in time" || f.Answer != "12 PM" {
		t.Fatalf("CleanFact = %+v, %v", f, err)
	}
	for name, bad := range map[string]Fact{
		"no question": {Answer: "x"},
		"no answer":   {Question: "x"},
		"long q":      {Question: strings.Repeat("q", MaxQuestionRunes+1), Answer: "x"},
		"long a":      {Question: "q", Answer: strings.Repeat("a", MaxAnswerRunes+1)},
	} {
		if _, err := CleanFact(bad); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
	// Rune-based caps: 120 Hindi characters are allowed.
	if _, err := CleanFact(Fact{Question: strings.Repeat("क", MaxQuestionRunes), Answer: "हाँ"}); err != nil {
		t.Errorf("rune cap: %v", err)
	}
}

func TestPromptSectionInjectsFactsAndHonestyRule(t *testing.T) {
	empty := PromptSection(nil)
	if !strings.Contains(empty, "HONESTY RULE") || strings.Contains(empty, "BUSINESS FACTS (written") {
		t.Fatalf("no facts → honesty rule only, got %q", empty)
	}
	got := PromptSection([]Fact{
		{Question: "Check-in time", Answer: "12:00 PM"},
		{Question: "Smoking", Answer: "Rooms are\nnon-smoking"},
		{Question: "blank", Answer: "  "},
	})
	for _, want := range []string{"BUSINESS FACTS", "- Check-in time: 12:00 PM", "- Smoking: Rooms are non-smoking", "HONESTY RULE"} {
		if !strings.Contains(got, want) {
			t.Errorf("prompt missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "blank") {
		t.Error("a fact with an empty answer must be skipped")
	}

	var many []Fact
	for i := 0; i < MaxPromptFacts+10; i++ {
		many = append(many, Fact{Question: fmt.Sprintf("Q%d", i), Answer: "A"})
	}
	if n := strings.Count(PromptSection(many), "\n- "); n != MaxPromptFacts {
		t.Errorf("prompt facts = %d, want cap %d", n, MaxPromptFacts)
	}
}

func TestDetectIndustry(t *testing.T) {
	cases := map[string]string{
		"Lake View Hotel — rooms, check-in help for guests":    "hotel",
		"Glow Unisex Salon: haircut, facial, bridal makeup":    "salon",
		"Dr. Mehta Dental Clinic appointments":                 "clinic",
		"Sahil Garments — kurti, saree and lehenga collection": "boutique",
		"Bright Minds Coaching — CBSE batches for class 10":    "tuition",
		"Annapurna Tiffin & Cafe menu":                         "restaurant",
		"Acme Plumbing services":                               IndustryGeneral,
		"Happy Paws Pet Shop":                                  IndustryPetShop,
		"Furry Friends — dog food, puppy treats and grooming":  IndustryPetShop,
		"Lake View Hotel. Pets are not allowed in the rooms.":  "hotel",
		"Sharma General Store":                                 "boutique",
		"Carpets & Rugs Shop":                                  "boutique",
		"Royal carpet store, carpet care and cleaning":         "boutique",
		"Hotdog Cafe — burgers and pizza":                      "restaurant",
		"Paws&Dogs grooming (puppies welcome)":                 IndustryPetShop,
	}
	for text, want := range cases {
		if got := DetectIndustry(text); got != want {
			t.Errorf("DetectIndustry(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestBuildChecklistCoverage(t *testing.T) {
	facts := []Fact{
		{Question: "Check-in / check-out time", Answer: "12 PM / 11 AM", TopicKey: "hotel.checkin"},
		{Question: "Is there parking?", Answer: "Yes, free parking"}, // keyword match, no key
	}
	cl := BuildChecklist("", "Lake View Hotel", "We have free Wi-Fi in every room.", facts)
	if cl.Industry != "hotel" || !cl.Detected {
		t.Fatalf("industry = %q detected=%v, want hotel/true", cl.Industry, cl.Detected)
	}
	if cl.Total != len(FindIndustry("hotel").Items) {
		t.Errorf("total = %d", cl.Total)
	}
	got := map[string]string{}
	for _, it := range cl.Items {
		if it.Covered {
			got[it.Key] = it.Source
		}
	}
	want := map[string]string{"hotel.checkin": "fact", "hotel.parking": "fact", "hotel.amenities": "instructions"}
	for k, src := range want {
		if got[k] != src {
			t.Errorf("%s covered by %q, want %q", k, got[k], src)
		}
	}
	if cl.Covered != len(got) || cl.Covered != 3 {
		t.Errorf("covered = %d (%v), want 3", cl.Covered, got)
	}
	if got["hotel.smoking"] != "" {
		t.Error("smoking must still be missing")
	}

	// An owner-picked type wins over detection; an unknown one falls back to detection.
	if cl := BuildChecklist("salon", "Lake View Hotel", "", nil); cl.Industry != "salon" || cl.Detected {
		t.Errorf("chosen type ignored: %+v", cl.Industry)
	}
	if cl := BuildChecklist("spaceship", "Lake View Hotel", "", nil); cl.Industry != "hotel" {
		t.Errorf("invalid type should detect, got %q", cl.Industry)
	}
	if len(cl.Industries) != len(Industries) {
		t.Error("selector options missing")
	}
}

func TestCatalogueIsWellFormed(t *testing.T) {
	keys := map[string]bool{}
	for _, in := range Industries {
		if len(in.Items) < 6 {
			t.Errorf("%s: only %d items", in.ID, len(in.Items))
		}
		for _, it := range in.Items {
			if keys[it.Key] {
				t.Errorf("duplicate key %s", it.Key)
			}
			keys[it.Key] = true
			if _, err := CleanFact(Fact{Question: it.Question, Answer: it.Example, TopicKey: it.Key}); err != nil {
				t.Errorf("%s: pre-fill isn't a valid fact: %v", it.Key, err)
			}
			if len(it.Keywords) == 0 {
				t.Errorf("%s: no keywords", it.Key)
			}
		}
	}
	if FindIndustry("nope").ID != IndustryGeneral {
		t.Error("unknown industry must fall back to general")
	}
}

// A Pets bot's type comes from its mode: the pet checklist wins over any owner
// pick and is Locked (not Detected). With no mode type, behaviour is unchanged.
func TestBuildChecklistWithDefault(t *testing.T) {
	cl := BuildChecklistWithDefault("", IndustryPetShop, "Sharma Store", "Friendly assistant.", nil)
	if cl.Industry != IndustryPetShop || cl.Detected || !cl.Locked || cl.Total != len(FindIndustry(IndustryPetShop).Items) {
		t.Fatalf("default ignored: industry=%q detected=%v locked=%v total=%d", cl.Industry, cl.Detected, cl.Locked, cl.Total)
	}
	if cl := BuildChecklistWithDefault("salon", IndustryPetShop, "Sharma Store", "", nil); cl.Industry != IndustryPetShop || cl.Detected || !cl.Locked {
		t.Errorf("mode type must win over an owner pick, got %q detected=%v locked=%v", cl.Industry, cl.Detected, cl.Locked)
	}
	if cl := BuildChecklistWithDefault("salon", "", "Lake View Hotel", "", nil); cl.Industry != "salon" || cl.Detected || cl.Locked {
		t.Errorf("no mode type: owner pick must win, got %q detected=%v locked=%v", cl.Industry, cl.Detected, cl.Locked)
	}
	for _, fallback := range []string{"", "spaceship"} {
		got := BuildChecklistWithDefault("", fallback, "Lake View Hotel", "", nil)
		if got.Industry != "hotel" || !got.Detected || got.Locked {
			t.Errorf("fallback %q: got %q detected=%v locked=%v, want hotel/true/false", fallback, got.Industry, got.Detected, got.Locked)
		}
	}
}

func TestPetShopChecklist(t *testing.T) {
	in := FindIndustry(IndustryPetShop)
	if in.ID != IndustryPetShop || !ValidIndustry(IndustryPetShop) {
		t.Fatal("pet shop industry missing from the catalogue")
	}
	keys := map[string]bool{}
	for _, it := range in.Items {
		keys[it.Key] = true
	}
	for _, want := range []string{"pet.brands", "pet.delivery", "pet.grooming", "pet.booking", "pet.returns", "pet.timings", "pet.payment", "pet.boarding", "pet.vet"} {
		if !keys[want] {
			t.Errorf("pet shop checklist missing %s", want)
		}
	}
	facts := []Fact{
		{Question: "Brands you stock", Answer: "Royal Canin and Drools", TopicKey: "pet.brands"},
		{Question: "Do you deliver?", Answer: "Yes, free delivery within 5 km"},
	}
	cl := BuildChecklist(IndustryPetShop, "Happy Paws", "Open 10 AM to 9 PM; timings may vary on holidays.", facts)
	got := map[string]string{}
	for _, it := range cl.Items {
		if it.Covered {
			got[it.Key] = it.Source
		}
	}
	if len(got) != 3 || got["pet.brands"] != "fact" || got["pet.delivery"] != "fact" || got["pet.timings"] != "instructions" {
		t.Errorf("covered = %v, want brands+delivery by fact and timings by instructions", got)
	}
}

func TestCarpetsDoNotCoverPetPolicy(t *testing.T) {
	cl := BuildChecklist("hotel", "Lake View Hotel", "All rooms have wooden floors and carpets.", nil)
	for _, it := range cl.Items {
		if it.Key == "hotel.pets" && it.Covered {
			t.Fatal(`"carpets" marked the pets policy as covered`)
		}
	}
	cl = BuildChecklist("hotel", "Lake View Hotel", "Sorry, no pets.", nil)
	for _, it := range cl.Items {
		if it.Key == "hotel.pets" && !it.Covered {
			t.Fatal(`"no pets" should cover the pets policy`)
		}
	}
}
