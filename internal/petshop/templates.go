package petshop

import "github.com/memaddev/wabot/internal/marketing"

// The pet template pack (PETSHOP_PLAN §3): fixed copy, zero LLM, submitted to the
// workspace's own WhatsApp account in one tap. A template's Meta name IS its
// scheduler template_key. Each purpose has an English and a Hinglish variant with
// the SAME variables in the SAME meaning, so a producer builds one body_params
// list whichever variant it picks.
//
// Categories: everything is submitted as UTILITY (plan: write reminders as
// neutral notices, accept Meta's recategorisation, budget them at the marketing
// rate). The receipt carries NO buttons and no promotional line so it stays a
// plain utility receipt; the reminders-consent question is a separate in-window
// message (ConsentAsk).

// Purposes.
const (
	PurposeReceipt           = "receipt"
	PurposeRefillDue         = "refill_due"
	PurposeGroomingConfirmed = "grooming_confirmed"
	PurposeGroomingDayBefore = "grooming_day_before"
	PurposeGroomingDue       = "grooming_due"
	PurposeCareDue           = "care_due"
)

// submittablePurposes is the allow-list of purposes whose templates are sent to
// the shop's WhatsApp account for Meta review: only features that are shipped.
// A later slice turns its reminders on by adding its purpose here.
var submittablePurposes = map[string]bool{
	PurposeReceipt: true,
}

// Submittable reports whether purpose's templates may be submitted to Meta yet.
func Submittable(purpose string) bool { return submittablePurposes[purpose] }

// Variants. Both are registered with Meta language code "en" (Hinglish is
// Latin-script); the variant lives in the template name.
const (
	VariantEnglish  = "en"
	VariantHinglish = "hinglish"
	metaLanguage    = "en"
)

// Button titles shared across the pack (≤ 20 characters).
const (
	btnRemindLater   = "Remind later"
	btnStopReminders = "Stop reminders"
	btnChangeTime    = "Change time"
	btnCancelBooking = "Cancel booking"
)

// PackTemplate is one template of the pack.
type PackTemplate struct {
	Purpose  string
	Variant  string
	Template marketing.Template
}

// Key is the Meta template name (= scheduler template_key).
func (p PackTemplate) Key() string { return p.Template.Name }

func quick(titles ...string) []marketing.TemplateButton {
	out := make([]marketing.TemplateButton, len(titles))
	for i, t := range titles {
		out[i] = marketing.TemplateButton{Type: marketing.ButtonQuickReply, Text: t}
	}
	return out
}

type packEntry struct {
	purpose, variant, name, body, footer string
	buttons                              []string
	samples                              []string
}

var receiptSamples = []string{"Happy Paws", "A1B2C3D4", "7 Dec 2026", "Royal Canin Maxi 10 kg · Chew toy ×2", "₹4,250"}
var refillSamples = []string{"Asha", "Bruno", "Royal Canin Maxi 10 kg", "Happy Paws"}
var bookingSamples = []string{"Bruno", "Sat 12 Dec", "11:00 AM", "Happy Paws"}
var dayBeforeSamples = []string{"Bruno", "11:00 AM", "Happy Paws"}
var groomingDueSamples = []string{"6", "Bruno", "Happy Paws"}
var careSamples = []string{"Asha", "Bruno", "vaccination", "15 Dec", "Happy Paws"}

var pack = []packEntry{
	{PurposeReceipt, VariantEnglish, "ss_pet_receipt",
		"Thanks for shopping at {{1}}! Bill #{{2}}, {{3}}: {{4}}. Total {{5}}.",
		"Receipt - not a tax invoice", nil, receiptSamples},
	{PurposeReceipt, VariantHinglish, "ss_pet_receipt_hinglish",
		"Shukriya, aapne {{1}} se kharidari ki! Bill #{{2}}, {{3}}: {{4}}. Total {{5}}.",
		"Receipt - tax invoice nahi", nil, receiptSamples},

	{PurposeRefillDue, VariantEnglish, "ss_pet_refill_due",
		"Hi {{1}}, {{2}}'s {{3}} may be running low soon. Drop by {{4}} or reply here if you need some.",
		"", []string{btnRemindLater, btnStopReminders}, refillSamples},
	{PurposeRefillDue, VariantHinglish, "ss_pet_refill_due_hinglish",
		"Namaste {{1}}, {{2}} ka {{3}} jaldi khatam ho sakta hai. Zaroorat ho to {{4}} aayein ya yahin reply karein.",
		"", []string{btnRemindLater, btnStopReminders}, refillSamples},

	{PurposeGroomingConfirmed, VariantEnglish, "ss_pet_grooming_confirmed",
		"Booked! {{1}}'s grooming is on {{2}} at {{3}} at {{4}}.",
		"", []string{btnChangeTime, btnCancelBooking}, bookingSamples},
	{PurposeGroomingConfirmed, VariantHinglish, "ss_pet_grooming_confirmed_hinglish",
		"Booking pakki! {{1}} ki grooming {{2}} ko {{3}} baje, {{4}} par.",
		"", []string{btnChangeTime, btnCancelBooking}, bookingSamples},

	{PurposeGroomingDayBefore, VariantEnglish, "ss_pet_grooming_day_before",
		"Reminder: {{1}}'s grooming is tomorrow at {{2}}, {{3}}.",
		"", []string{"I'll come", btnChangeTime, btnCancelBooking}, dayBeforeSamples},
	{PurposeGroomingDayBefore, VariantHinglish, "ss_pet_grooming_day_before_hinglish",
		"Yaad dilana: {{1}} ki grooming kal {{2}} baje hai, {{3}}.",
		"", []string{"Main aaunga", btnChangeTime, btnCancelBooking}, dayBeforeSamples},

	{PurposeGroomingDue, VariantEnglish, "ss_pet_grooming_due",
		"It's been {{1}} weeks since {{2}}'s last grooming at {{3}}. Would you like to book a slot?",
		"", []string{"Book grooming", btnRemindLater, btnStopReminders}, groomingDueSamples},
	{PurposeGroomingDue, VariantHinglish, "ss_pet_grooming_due_hinglish",
		"Namaste! {{1}} hafte ho gaye {{2}} ki pichhli grooming ko, {{3}} par. Slot book karein?",
		"", []string{"Book grooming", btnRemindLater, btnStopReminders}, groomingDueSamples},

	{PurposeCareDue, VariantEnglish, "ss_pet_care_due",
		"Hi {{1}}, {{2}}'s {{3}} is due around {{4}}, as noted by {{5}}. Please check with your vet if unsure.",
		"", []string{"Got it", btnRemindLater, btnStopReminders}, careSamples},
	{PurposeCareDue, VariantHinglish, "ss_pet_care_due_hinglish",
		"Namaste {{1}}, {{2}} ka {{3}} lagbhag {{4}} ko due hai, {{5}} ke record ke hisaab se. Shaq ho to apne vet se poochh lein.",
		"", []string{"Got it", btnRemindLater, btnStopReminders}, careSamples},
}

// Pack returns the whole template pack (fresh copies — safe to mutate).
func Pack() []PackTemplate {
	out := make([]PackTemplate, 0, len(pack))
	for _, e := range pack {
		var btns []marketing.TemplateButton
		if len(e.buttons) > 0 {
			btns = quick(e.buttons...)
		}
		out = append(out, PackTemplate{Purpose: e.purpose, Variant: e.variant, Template: marketing.Template{
			Name: e.name, Category: marketing.CategoryUtility, Language: metaLanguage,
			Body: e.body, Footer: e.footer, Buttons: btns,
			VariableSamples: append([]string(nil), e.samples...),
			Source:          marketing.SourcePetPack,
		}})
	}
	return out
}

// PackKey returns the template key for purpose + variant ("" if unknown).
func PackKey(purpose, variant string) string {
	for _, e := range pack {
		if e.purpose == purpose && e.variant == variant {
			return e.name
		}
	}
	return ""
}

// Feature readiness, per purpose, from the pack templates' review state.
const (
	FeatureReady        = "ready"
	FeatureWaiting      = "waiting_for_approval"
	FeatureRejected     = "rejected"
	FeatureNotSubmitted = "not_submitted"
	// FeatureNotAvailable: the purpose is not Submittable yet (feature not shipped).
	FeatureNotAvailable = "not_available"
)

// FeatureStatus folds a purpose's variant statuses (marketing.Template*
// meta_status, "" = not submitted) into one readiness: any approved variant makes
// the feature ready; otherwise pending beats rejected beats not submitted.
func FeatureStatus(statuses []string) string {
	rank := map[string]int{marketing.TemplateApproved: 3, marketing.TemplatePending: 2, marketing.TemplateRejected: 1}
	best := 0
	for _, st := range statuses {
		best = max(best, rank[st])
	}
	switch best {
	case 3:
		return FeatureReady
	case 2:
		return FeatureWaiting
	case 1:
		return FeatureRejected
	}
	return FeatureNotSubmitted
}

// ReceiptKey picks the receipt template for a bill: the requested variant when
// approved, else the other approved variant, else "" (no receipt can be sent).
func ReceiptKey(variant string, approved map[string]bool) string {
	order := []string{VariantEnglish, VariantHinglish}
	if variant == VariantHinglish {
		order = []string{VariantHinglish, VariantEnglish}
	}
	for _, v := range order {
		if k := PackKey(PurposeReceipt, v); approved[k] {
			return k
		}
	}
	return ""
}

// Sendable reports whether a stored template row is a usable pack template:
// approved, a platform-pack UTILITY row by our and Meta's account
// (marketing.Template.IsPlatformPack), and its body still the pack's own copy.
func Sendable(t marketing.Template) bool {
	if t.MetaStatus != marketing.TemplateApproved || !t.IsPlatformPack() {
		return false
	}
	for _, pt := range Pack() {
		if pt.Key() == t.MetaName() {
			return t.Body == pt.Template.Body
		}
	}
	return false
}
