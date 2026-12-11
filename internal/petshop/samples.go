package petshop

import "github.com/memaddev/wabot/internal/marketing"

// Sample drafts for the pet shop's own templates (PET_TEMPLATES_PLAN "Sample
// drafts"): fixed copy the owner reviews, edits and submits from the template
// builder. They are owner templates (no ss_ prefix, no buttons), so they pass
// marketing.ValidateOwnerTemplate and can be sent from a chat once approved.
// Refill is MARKETING (Meta treats "buy again" as marketing); the rest UTILITY.
// The Hinglish bodies use the same variables in the same order.

// Sample purposes.
const (
	SampleOrderReady           = "order_ready"
	SampleAppointmentConfirmed = "appointment_confirmed"
	SampleGroomingReminder     = "grooming_reminder"
	SampleVaccinationDue       = "vaccination_due"
	SampleRefillReminder       = "refill_reminder"
)

// SampleVariable is one body variable with its meaning and an example value.
type SampleVariable struct {
	Index  int    `json:"index"`
	Label  string `json:"label"`
	Sample string `json:"sample"`
}

// Sample is one draft in one variant.
type Sample struct {
	Name      string           `json:"name"`
	Purpose   string           `json:"purpose"`
	Variant   string           `json:"variant"`
	Category  string           `json:"category"`
	Language  string           `json:"language"`
	Body      string           `json:"body"`
	Variables []SampleVariable `json:"variables"`
}

// Template is the sample as an owner template draft.
func (s Sample) Template() marketing.Template {
	samples := make([]string, len(s.Variables))
	for i, v := range s.Variables {
		samples[i] = v.Sample
	}
	return marketing.Template{Name: s.Name, Category: s.Category, Language: s.Language, Body: s.Body,
		VariableSamples: samples}
}

type sampleVar struct{ label, sample string }

var (
	varCustomer = sampleVar{"Customer name", "Asha"}
	varShop     = sampleVar{"Shop name", "Happy Paws"}
	varPet      = sampleVar{"Pet name", "Bruno"}
	varService  = sampleVar{"Service", "grooming"}
	varDayTime  = sampleVar{"Day and time", "Sat 12 Dec, 11:00 AM"}
	varCareItem = sampleVar{"Care item", "rabies vaccination"}
	varDate     = sampleVar{"Date", "15 Dec"}
	varProduct  = sampleVar{"Product", "Royal Canin Maxi 10 kg"}
	varBoughtOn = sampleVar{"Purchase date", "7 Dec"}
)

type sampleEntry struct {
	purpose, name, category, english, hinglish string
	vars                                       []sampleVar
}

var sampleEntries = []sampleEntry{
	{SampleOrderReady, "pet_order_ready", marketing.CategoryUtility,
		"Hi {{1}}, your order is ready at {{2}}. You can collect it today, or reply here to arrange delivery.",
		"Namaste {{1}}, aapka order {{2}} par ready hai. Aaj le ja sakte hain, ya delivery ke liye yahin reply karein.",
		[]sampleVar{varCustomer, varShop}},
	{SampleAppointmentConfirmed, "pet_appointment_confirmed", marketing.CategoryUtility,
		"Hi {{1}}, {{2}}'s {{3}} at {{4}} is confirmed for {{5}}. Reply here if you need to change the time.",
		"Namaste {{1}}, {{2}} ka {{3}}, {{4}} par, {{5}} ke liye confirm hai. Time badalna ho to yahin reply karein.",
		[]sampleVar{varCustomer, varPet, varService, varShop, varDayTime}},
	{SampleGroomingReminder, "pet_grooming_reminder", marketing.CategoryUtility,
		"Hi {{1}}, a reminder that {{2}}'s grooming at {{3}} is on {{4}}. Reply here if you need to change the time.",
		"Namaste {{1}}, yaad dila dein ki {{2}} ki grooming {{3}} par {{4}} ko hai. Time badalna ho to yahin reply karein.",
		[]sampleVar{varCustomer, varPet, varShop, varDayTime}},
	{SampleVaccinationDue, "pet_vaccination_due", marketing.CategoryUtility,
		"Hi {{1}}, a reminder from {{2}}: {{3}}'s {{4}} is due on {{5}}. Please check with your vet if unsure.",
		"Namaste {{1}}, {{2}} ki taraf se yaad dilana: {{3}} ka {{4}}, {{5}} ko due hai. Shaq ho to apne vet se poochh lein.",
		[]sampleVar{varCustomer, varShop, varPet, varCareItem, varDate}},
	{SampleRefillReminder, "pet_refill_reminder", marketing.CategoryMarketing,
		"Hi {{1}}, {{2}}'s {{3}} bought on {{4}} may be running low soon. Reply here if you'd like us to keep some ready at {{5}}.",
		"Namaste {{1}}, {{2}} ka {{3}} jo {{4}} ko liya tha, jaldi khatam ho sakta hai. Chahein to yahin reply karein, hum {{5}} par ready rakh denge.",
		[]sampleVar{varCustomer, varPet, varProduct, varBoughtOn, varShop}},
}

// Samples returns every sample draft, English then Hinglish per purpose (fresh copies).
func Samples() []Sample {
	out := make([]Sample, 0, 2*len(sampleEntries))
	for _, e := range sampleEntries {
		vars := make([]SampleVariable, len(e.vars))
		for i, v := range e.vars {
			vars[i] = SampleVariable{Index: i + 1, Label: v.label, Sample: v.sample}
		}
		for _, variant := range []struct{ id, suffix, body string }{
			{VariantEnglish, "", e.english}, {VariantHinglish, "_" + VariantHinglish, e.hinglish},
		} {
			out = append(out, Sample{Name: e.name + variant.suffix, Purpose: e.purpose, Variant: variant.id,
				Category: e.category, Language: metaLanguage, Body: variant.body,
				Variables: append([]SampleVariable(nil), vars...)})
		}
	}
	return out
}
