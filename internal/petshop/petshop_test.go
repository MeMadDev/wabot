package petshop

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/memaddev/wabot/internal/langdetect"
	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/outbound"
	"github.com/memaddev/wabot/internal/scheduler"
)

func paise(v int64) *int64 { return &v }

func TestPackIsValidAndConsistent(t *testing.T) {
	p := Pack()
	if len(p) != 12 {
		t.Fatalf("pack has %d templates, want 6 purposes × 2 variants", len(p))
	}
	vars := map[string]int{}
	names := map[string]bool{}
	for _, pt := range p {
		tpl := pt.Template
		if err := marketing.ValidateTemplate(tpl); err != nil {
			t.Errorf("%s: %v", tpl.Name, err)
		}
		if marketing.NormalizeTemplateName(tpl.Name) != tpl.Name || names[tpl.Name] {
			t.Errorf("%s: name not Meta-normal or duplicated", tpl.Name)
		}
		names[tpl.Name] = true
		if tpl.Category != marketing.CategoryUtility || !tpl.ParameterFree() || tpl.Source != marketing.SourcePetPack || !marketing.IsPlatformName(tpl.Name) {
			t.Errorf("%s: category %s / parameter-free %v / source %q", tpl.Name, tpl.Category, tpl.ParameterFree(), tpl.Source)
		}
		for _, b := range tpl.Buttons {
			if utf8.RuneCountInString(b.Text) > outbound.MaxButtonTitle {
				t.Errorf("%s: button %q over %d chars", tpl.Name, b.Text, outbound.MaxButtonTitle)
			}
		}
		n := marketing.TemplateVariableCount(tpl.Body)
		if prev, ok := vars[pt.Purpose]; ok && prev != n {
			t.Errorf("%s: %d variables, the other variant has %d", tpl.Name, n, prev)
		}
		vars[pt.Purpose] = n
		if PackKey(pt.Purpose, pt.Variant) != pt.Key() {
			t.Errorf("PackKey(%s,%s) mismatch", pt.Purpose, pt.Variant)
		}
	}
	// The receipt stays a plain utility receipt: no buttons, no promo wording.
	for _, v := range []string{VariantEnglish, VariantHinglish} {
		for _, pt := range p {
			if pt.Key() != PackKey(PurposeReceipt, v) {
				continue
			}
			if len(pt.Template.Buttons) != 0 {
				t.Errorf("%s has buttons", pt.Key())
			}
			low := strings.ToLower(pt.Template.Body + " " + pt.Template.Footer)
			for _, promo := range []string{"offer", "discount", "shop again", "sale", "%"} {
				if strings.Contains(low, promo) {
					t.Errorf("%s contains promo word %q", pt.Key(), promo)
				}
			}
		}
	}
	if vars[PurposeReceipt] != 5 {
		t.Fatalf("receipt has %d variables, ReceiptParams fills 5", vars[PurposeReceipt])
	}
	// Mutating a returned copy never changes the pack.
	p[0].Template.VariableSamples[0] = "x"
	if Pack()[0].Template.VariableSamples[0] == "x" {
		t.Fatal("Pack shares slices")
	}
}

func TestNormalize(t *testing.T) {
	ok := func() BillRequest {
		return BillRequest{Phone: "98200 12345", IdempotencyKey: "k1", Payment: PaymentCash,
			Items: []BillItem{{ProductID: 3, Qty: 2}, {Name: " Chew toy ", UnitPricePaise: paise(19900), Qty: 1}}}
	}
	r := ok()
	phone, err := r.Normalize()
	if err != nil || phone != "919820012345" || r.Language != VariantEnglish || r.Items[1].Name != "Chew toy" {
		t.Fatalf("normalize = %q %v %+v", phone, err, r)
	}
	bad := []func(*BillRequest){
		func(r *BillRequest) { r.Phone = "12" },
		func(r *BillRequest) { r.IdempotencyKey = " " },
		func(r *BillRequest) { r.IdempotencyKey = strings.Repeat("k", MaxKeyRunes+1) },
		func(r *BillRequest) { r.Payment = "card" },
		func(r *BillRequest) { r.Language = "fr" },
		func(r *BillRequest) { r.Items = nil },
		func(r *BillRequest) { r.Items = make([]BillItem, MaxLines+1) },
		func(r *BillRequest) { r.Items[0].Qty = 0 },
		func(r *BillRequest) { r.Items[0].Qty = MaxQty + 1 },
		func(r *BillRequest) { r.Items[0].UnitPricePaise = paise(-1) },
		func(r *BillRequest) { r.Items[0].UnitPricePaise = paise(MaxUnitPricePaise + 1) },
		func(r *BillRequest) { r.Items[0].ProductID = -4 },
		func(r *BillRequest) { r.Items[1].Name = "" },
		func(r *BillRequest) { r.Items[1].UnitPricePaise = nil },
		func(r *BillRequest) { r.Items[1].UnitPricePaise = paise(0) },
		func(r *BillRequest) { r.Name = strings.Repeat("n", MaxNameRunes+1) },
	}
	for i, mut := range bad {
		r := ok()
		mut(&r)
		if _, err := r.Normalize(); !errors.Is(err, ErrInvalid) {
			t.Errorf("case %d: err = %v, want ErrInvalid", i, err)
		}
	}
}

func TestPriceLinesComputesServerSide(t *testing.T) {
	cat := map[int64]CatalogueItem{
		1: {ID: 1, Name: "Food 10kg", Kind: "product", PricePaise: 320000, Priced: true, Active: true},
		2: {ID: 2, Name: "Shampoo", Kind: "product", PricePaise: 0, Active: true},
		3: {ID: 3, Name: "Old collar", Kind: "product", PricePaise: 9900, Priced: true},
		4: {ID: 4, Name: "Sample", Kind: "product", PricePaise: 0, Priced: true, Active: true},
	}
	lines, total, err := PriceLines([]BillItem{
		{ProductID: 1, Qty: 2, PetID: "pet-1"},
		{ProductID: 2, Qty: 1, UnitPricePaise: paise(45050)},
	}, cat)
	if err != nil {
		t.Fatal(err)
	}
	if total != 2*320000+45050 || lines[0].TotalPaise != 640000 || lines[0].PetID != "pet-1" || lines[1].UnitPricePaise != 45050 {
		t.Fatalf("lines %+v total %d", lines, total)
	}
	if cat[2].PricePaise != 0 {
		t.Fatal("override changed the catalogue")
	}
	if _, _, err := PriceLines([]BillItem{{ProductID: 2, Qty: 1}}, cat); !errors.Is(err, ErrInvalid) {
		t.Fatalf("no price err = %v", err)
	}
	if _, _, err := PriceLines([]BillItem{{ProductID: 99, Qty: 1}}, cat); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unknown product err = %v", err)
	}
	// A catalogue "Free" product bills at 0 without a per-bill price.
	if lines, total, err := PriceLines([]BillItem{{ProductID: 4, Qty: 3}}, cat); err != nil || total != 0 || lines[0].UnitPricePaise != 0 {
		t.Fatalf("free catalogue line = %+v %d %v", lines, total, err)
	}
	// An explicit 0 override is a free line.
	if lines, total, err := PriceLines([]BillItem{{ProductID: 1, Qty: 2, UnitPricePaise: paise(0)}}, cat); err != nil || total != 0 || lines[0].UnitPricePaise != 0 {
		t.Fatalf("free line = %+v %d %v", lines, total, err)
	}
	// A switched-off product can't be picked by id, but a quick item matched to it by name is fine.
	if _, _, err := PriceLines([]BillItem{{ProductID: 3, Qty: 1}}, cat); !errors.Is(err, ErrInvalid) {
		t.Fatalf("inactive product err = %v", err)
	}
	quick := BillItem{Name: "Old collar", UnitPricePaise: paise(5000), Qty: 1}
	quick.MatchProduct(3)
	if lines, _, err := PriceLines([]BillItem{quick}, cat); err != nil || lines[0].ProductID != 3 || lines[0].UnitPricePaise != 5000 {
		t.Fatalf("name-matched inactive = %+v %v", lines, err)
	}
	// A brand-new quick item is priced from the bill (ProductID 0 until stored).
	if lines, total, err := PriceLines([]BillItem{{Name: "Chew toy", UnitPricePaise: paise(19900), Qty: 3}}, cat); err != nil ||
		lines[0].ProductID != 0 || lines[0].Name != "Chew toy" || total != 59700 {
		t.Fatalf("new quick item = %+v %d %v", lines, total, err)
	}
}

func TestItemSummaryStripsContactText(t *testing.T) {
	lines := []Line{
		{Name: "Treats visit https://evil.example/x now", Qty: 1},
		{Name: "Call 98200 12345 for offers", Qty: 1},
		{Name: "Follow @scamshop", Qty: 1},
		{Name: "bit.ly/abc", Qty: 1},
		{Name: "Royal Canin 1.5kg\u202e", Qty: 2},
	}
	lines[4].Name = "Royal Canin 1.5kg\u202e\x07"
	got := ItemSummary(lines)
	for _, bad := range []string{"http", "evil", "98200", "12345", "@", "bit.ly", "\u202e", "\x07"} {
		if strings.Contains(got, bad) {
			t.Fatalf("summary %q still contains %q", got, bad)
		}
	}
	if !strings.Contains(got, "Royal Canin 1.5kg ×2") || !strings.Contains(got, "Item") {
		t.Fatalf("summary = %q", got)
	}
}

// A mixed bill's receipt never reads "₹0": items carry no amounts, and the total
// is the paid lines' (a ₹0 bill gets no receipt — ReceiptSkipZeroTotal).
func TestReceiptParamsMixedFreeLine(t *testing.T) {
	lines := []Line{{Name: "Food", Qty: 1, UnitPricePaise: 50000, TotalPaise: 50000},
		{Name: "Sample", Qty: 2, UnitPricePaise: 0, TotalPaise: 0}}
	got := ReceiptParams("Happy Paws", "abcdef12-0000-4000-8000-000000000000", time.Now(), lines, 50000)
	if got[3] != "Food · Sample ×2" || got[4] != "₹500" {
		t.Fatalf("params = %q", got)
	}
	for _, p := range got {
		if strings.Contains(p, "₹0") {
			t.Fatalf("param %q reads ₹0", p)
		}
	}
}

func TestReceiptParams(t *testing.T) {
	at := time.Date(2026, 12, 6, 20, 0, 0, 0, time.UTC) // 7 Dec 01:30 IST
	lines := []Line{{Name: "Royal Canin\n10 kg", Qty: 1}, {Name: "Chew   toy", Qty: 2}}
	got := ReceiptParams("Happy Paws", "abcdef12-0000-4000-8000-000000000000", at, lines, 425050)
	want := []string{"Happy Paws", "ABCDEF12", "7 Dec 2026", "Royal Canin 10 kg · Chew toy ×2", "₹4,250.50"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("params = %q, want %q", got, want)
	}
	for _, p := range got {
		if strings.ContainsAny(p, "\n\t") || p == "" {
			t.Fatalf("param %q not template-safe", p)
		}
	}
	if FormatRupees(0) != "₹0" || FormatRupees(12500000) != "₹1,25,000" {
		t.Fatal("FormatRupees")
	}

	var many []Line
	for i := 0; i < 8; i++ {
		many = append(many, Line{Name: strings.Repeat("x", 200), Qty: 1})
	}
	s := ItemSummary(many)
	if utf8.RuneCountInString(s) > receiptMaxRunes || !strings.HasSuffix(s, "…") {
		t.Fatalf("summary not capped: %d runes", utf8.RuneCountInString(s))
	}
	seven := make([]Line, 7)
	for i := range seven {
		seven[i] = Line{Name: "a", Qty: 1}
	}
	if got := ItemSummary(seven); got != "a · a · a · a · a · +2 more" {
		t.Fatalf("summary = %q", got)
	}
}

// The shop name printed on a receipt carries no contact text and is capped; a
// name with nothing printable left is "" (the bill then queues no receipt).
func TestReceiptShopName(t *testing.T) {
	for in, want := range map[string]string{
		"Happy Paws":                          "Happy Paws",
		"Happy\u202ePaws":                     "Happy Paws",
		"Paws www.cheap.xyz call 98200 12345": "Paws call",
		"@pawsofficial":                       "",
		"   ":                                 "",
		strings.Repeat("a", 100):              strings.Repeat("a", MaxShopNameRunes),
	} {
		if got := ReceiptShopName(in); got != want {
			t.Errorf("ReceiptShopName(%q) = %q, want %q", in, got, want)
		}
	}
	if got := ConsentAsk("", langdetect.English).BodyText; !strings.Contains(got, fallbackShop) {
		t.Fatalf("consent ask with no name = %q", got)
	}
}

func TestReceiptStatesAndPhones(t *testing.T) {
	if ReceiptState(scheduler.StatusDeferred) != ReceiptDelayed || ReceiptState(scheduler.StatusPending) != ReceiptQueued {
		t.Fatal("ReceiptState")
	}
	for st, onWay := range map[string]bool{ReceiptQueued: true, ReceiptSending: true, ReceiptSent: true,
		ReceiptDelayed: false, ReceiptFailed: false, ReceiptCancelled: false, ReceiptNotQueued: false} {
		if ReceiptOnItsWay(st) != onWay {
			t.Errorf("ReceiptOnItsWay(%s) != %v", st, onWay)
		}
	}
	for phone, ok := range map[string]bool{"919820012345": true, "915820012345": false, "971501234567": false, "91982001234": false} {
		if ReceiptPhoneOK(phone) != ok {
			t.Errorf("ReceiptPhoneOK(%s) != %v", phone, ok)
		}
	}
	if ReceiptCapReason(ReceiptDailyCap, 0) != ReceiptSkipCap || ReceiptCapReason(0, ReceiptPerPhoneDaily) != ReceiptSkipThrottle ||
		ReceiptCapReason(ReceiptDailyCap-1, ReceiptPerPhoneDaily-1) != "" {
		t.Fatal("ReceiptCapReason")
	}
}

func TestConsentButtons(t *testing.T) {
	ask := ConsentAsk("Happy Paws", langdetect.English)
	if _, err := ask.BuildPayload("919820012345"); err != nil {
		t.Fatalf("consent ask can't be sent: %v", err)
	}
	// The pet: ids are reserved: nothing but platform code may send them.
	if err := ask.Validate(); !errors.Is(err, outbound.ErrReservedID) {
		t.Fatalf("Validate on reserved ids = %v, want ErrReservedID", err)
	}
	for _, b := range ask.Buttons {
		if !strings.HasPrefix(b.ID, ButtonPrefix) || ParseConsentTap(b.ID) == TapNone {
			t.Fatalf("button %+v not routable", b)
		}
	}
	if ParseConsentTap(ButtonRemindYes) != TapGrant || ParseConsentTap(ButtonRemindStop) != TapRevoke ||
		ParseConsentTap(ButtonRemindNo) != TapRevoke || ParseConsentTap("cat_more:10") != TapNone {
		t.Fatal("ParseConsentTap")
	}
	if ConsentReply(TapGrant, langdetect.English) == ConsentReply(TapRevoke, langdetect.English) {
		t.Fatal("replies must differ")
	}
}

func TestNewIDAndBillNumber(t *testing.T) {
	re := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	a, b := NewID(), NewID()
	if !re.MatchString(a) || a == b {
		t.Fatalf("ids %q %q", a, b)
	}
	if marketing.OrderNumber(a) != strings.ToUpper(a[:8]) {
		t.Fatal("OrderNumber")
	}
}

func TestFeatureStatusAndReceiptKey(t *testing.T) {
	cases := map[string][]string{
		FeatureReady:        {marketing.TemplateRejected, marketing.TemplateApproved},
		FeatureWaiting:      {"", marketing.TemplatePending},
		FeatureRejected:     {marketing.TemplateRejected, ""},
		FeatureNotSubmitted: {"", ""},
	}
	for want, sts := range cases {
		if got := FeatureStatus(sts); got != want {
			t.Errorf("FeatureStatus(%v) = %s, want %s", sts, got, want)
		}
	}
	en, hi := PackKey(PurposeReceipt, VariantEnglish), PackKey(PurposeReceipt, VariantHinglish)
	if ReceiptKey(VariantHinglish, map[string]bool{en: true, hi: true}) != hi ||
		ReceiptKey(VariantHinglish, map[string]bool{en: true}) != en ||
		ReceiptKey(VariantEnglish, map[string]bool{hi: true}) != hi ||
		ReceiptKey(VariantEnglish, nil) != "" {
		t.Fatal("ReceiptKey fallback")
	}
	if !Payment("due").Valid() || PaymentDue.PaymentStatus() != "unpaid" || PaymentUPI.PaymentStatus() != "paid" {
		t.Fatal("payment")
	}
	if !ValidSpecies("") || !ValidSpecies("dog") || ValidSpecies("Dog") {
		t.Fatal("species")
	}
}

// A pack row is sendable only while approved, UTILITY by our and Meta's account,
// and still our copy — Meta's recategorisation or an edit in WhatsApp Manager
// takes it out of use.
func TestSendable(t *testing.T) {
	row := Pack()[0].Template
	row.MetaStatus, row.MetaCategory = marketing.TemplateApproved, "utility"
	if !Sendable(row) {
		t.Fatal("approved pack row not sendable")
	}
	for name, mut := range map[string]func(*marketing.Template){
		"pending":          func(t *marketing.Template) { t.MetaStatus = marketing.TemplatePending },
		"meta marketing":   func(t *marketing.Template) { t.MetaCategory = "marketing" },
		"never synced":     func(t *marketing.Template) { t.MetaCategory = "" },
		"meta body edited": func(t *marketing.Template) { t.MetaBody = "Big sale! {{1}}" },
		"local body drift": func(t *marketing.Template) { t.Body += " Shop now!" },
		"owner source":     func(t *marketing.Template) { t.Source = "" },
	} {
		r := row
		mut(&r)
		if Sendable(r) {
			t.Errorf("%s: still sendable", name)
		}
	}
	r := row
	r.MetaBody = r.Body
	if !Sendable(r) {
		t.Fatal("matching Meta body refused")
	}
}

// Only shipped features reach the shop's WhatsApp account: the receipt today.
func TestSubmittablePurposes(t *testing.T) {
	for _, pt := range Pack() {
		if got, want := Submittable(pt.Purpose), pt.Purpose == PurposeReceipt; got != want {
			t.Errorf("Submittable(%s) = %v, want %v", pt.Purpose, got, want)
		}
	}
	if Submittable("") || Submittable("offers") {
		t.Error("an unknown purpose is submittable")
	}
}

// The consent ask and its replies come in English, Hinglish or Hindi; Marathi
// reads Hindi, any other language English, and every button fits WhatsApp.
func TestConsentCopyLanguages(t *testing.T) {
	ask := ConsentAsk("", langdetect.Hindi)
	if !strings.Contains(ask.BodyText, "हमारी दुकान") || ask.Buttons[0].Title != "हाँ, याद दिलाएँ" || ask.Buttons[1].Title != "नहीं, धन्यवाद" {
		t.Errorf("Hindi ask = %q %+v", ask.BodyText, ask.Buttons)
	}
	if got := ConsentAsk("Happy Paws", langdetect.Marathi); got.BodyText != ConsentAsk("Happy Paws", langdetect.Hindi).BodyText {
		t.Errorf("Marathi ask must be the Hindi one, got %q", got.BodyText)
	}
	if got := ConsentAsk("Happy Paws", langdetect.Tamil); got.BodyText != fmt.Sprintf(consentAskBody, "Happy Paws") {
		t.Errorf("Tamil ask must be English, got %q", got.BodyText)
	}
	if got := ConsentAsk("Happy Paws", langdetect.Hinglish); got.Buttons[0].Title != "Haan, yaad dilayein" || !strings.Contains(got.BodyText, "Happy Paws") {
		t.Errorf("Hinglish ask = %q %+v", got.BodyText, got.Buttons)
	}
	if ConsentReply(TapGrant, langdetect.Hindi) != consentYesCopy[langdetect.Hindi] || ConsentReply(TapRevoke, langdetect.Hinglish) != consentNoCopy[langdetect.Hinglish] {
		t.Error("consent replies must follow the language")
	}
	for _, lang := range []langdetect.Lang{langdetect.English, langdetect.Hinglish, langdetect.Hindi} {
		for _, c := range []langdetect.Copy{consentAskCopy, consentYesButton, consentNoButton, consentYesCopy, consentNoCopy, fallbackShopCopy} {
			if c[lang] == "" {
				t.Errorf("%v entry missing in %v", lang, c)
			}
		}
		if _, err := ConsentAsk(strings.Repeat("Paws ", 10), lang).BuildPayload("919820012345"); err != nil {
			t.Errorf("%v ask can't be sent: %v", lang, err)
		}
	}
}
