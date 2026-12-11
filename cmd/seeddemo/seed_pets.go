package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/memaddev/wabot/internal/consent"
	"github.com/memaddev/wabot/internal/petshop"
)

// Pets mode (vertical pet_shop): an unbound Pets bot, pets, counter bills with
// their receipts, past reminders, consent and per-mode STOPs. Every
// scheduled_messages row is in a terminal state (sent or cancelled) and due in
// the past: the scheduler worker only claims pending/deferred rows, so none of
// them can ever be sent, even after a number is bound.

const petPrompt = `You are the WhatsApp assistant of %s, a neighbourhood pet shop selling food, treats, ` +
	`accessories and grooming. Answer from the catalogue only, in English or Hinglish, briefly. ` +
	`Never give medical advice: for any health question, ask the customer to check with their vet.`

var petExtras = []string{"tr-dentastix", "tr-chicken-jerky", "ac-squeaky", "hh-poop-bags", "tr-healthy-treats", "ac-bowl", "hh-dewormer"}
var catExtras = []string{"tr-cat-treats", "ac-litter", "pf-sheba-pouch", "ac-scratcher"}

// foodFor is the usual food of a pet.
func foodFor(pt pet) string {
	switch {
	case pt.Species == "cat" && pt.AgeMonths < 12:
		return "pf-rc-kitten"
	case pt.Species == "cat" && pt.Breed == "Persian":
		return "pf-meo-persian"
	case pt.Species == "cat":
		return "pf-whiskas-adult"
	case pt.AgeMonths < 12 && pt.WeightKg < 15:
		return "pf-rc-mini-puppy"
	case pt.AgeMonths < 12:
		return "pf-drools-puppy"
	case pt.WeightKg >= 25:
		return "pf-rc-maxi"
	case strings.Contains(pt.Note, "grain-free"):
		return "pf-farmina-gf"
	}
	return "pf-pedigree-adult"
}

func shopName(t target) string {
	if s := strings.TrimSpace(t.Name); s != "" {
		return s
	}
	return "our pet shop"
}

func (m *model) buildPets() {
	shop := shopName(m.ws)
	botID := m.ws.PetsBot
	if botID == "" {
		botID = demoBotID(modePets, m.ws.WorkspaceID)
		m.newBots = append(m.newBots, botRow{ID: botID, Name: shop + " Assistant", Mode: modePets, Prompt: fmt.Sprintf(petPrompt, shop)})
	}
	m.bots[modePets] = botID
	ppl := people(petsFirst, petsCount)
	firsts := make([]time.Time, len(ppl))
	for j, p := range ppl {
		firsts[j] = m.clk.shopTime(40 + (j*11)%50)
		m.touch(p, modePets, firsts[j], "")
		optIn := "opted_in"
		if j%4 == 3 {
			optIn = "unknown"
		}
		tag := "Dog parent"
		if petsOf(j)[0].Species == "cat" {
			tag = "Cat parent"
		}
		m.contact(p, optIn, "manual", []string{tag}, firsts[j])
	}
	m.campaign(modePets, "monsoon-tick", "Monsoon Tick & Flea Care", "monsoon_tick_care", m.clk.at(35, 12, 0), ppl, nil)

	for j, p := range ppl {
		m.buildPetCustomer(j, p, firsts[j], shop)
	}
}

func (m *model) buildPetCustomer(j int, p person, first time.Time, shop string) {
	firstDay := 40 + (j*11)%50
	pets := petsOf(j)
	subj := make([]subjectRow, len(pets))
	for k, pt := range pets {
		st := "active"
		if k == 1 && j%8 == 0 {
			st = "in_memory"
		}
		notes := fmt.Sprintf("Weight about %g kg.", pt.WeightKg)
		if pt.Note != "" {
			notes += " " + pt.Note
		}
		subj[k] = subjectRow{ID: demoUUID("pet", m.ws.WorkspaceID+p.Phone+pt.Name+itoa(int64(k))), Phone: p.Phone,
			Name: pt.Name, Species: pt.Species, Breed: pt.Breed, Status: st,
			Birthday: m.clk.now.In(ist).AddDate(0, -pt.AgeMonths, -(j % 27)),
			Attrs:    map[string]any{"notes": notes, "weight_kg": pt.WeightKg}, At: first}
	}
	m.subjects = append(m.subjects, subj...)

	s := petScripts[j%len(petScripts)]
	granted := !s.Stop && j%10 <= 5
	stopDay := -1
	switch {
	case s.Stop:
		stopDay = 5 + j%3
		m.consents = append(m.consents, consentRow{Phone: p.Phone, Status: string(consent.StatusRevoked),
			Source: string(consent.SourceStopKeyword), At: m.clk.shopTime(stopDay)})
	case granted && j%2 == 0:
		m.consents = append(m.consents, consentRow{Phone: p.Phone, Status: string(consent.StatusGranted),
			Source: string(consent.SourceCustomerTap), At: first.Add(time.Hour)})
	case granted:
		m.consents = append(m.consents, consentRow{Phone: p.Phone, Status: string(consent.StatusGranted),
			Source: string(consent.SourceCounterVerbal), CapturedBy: m.ws.OwnerID, At: first.Add(time.Hour)})
	case j%10 == 6:
		m.consents = append(m.consents, consentRow{Phone: p.Phone, Status: string(consent.StatusRevoked),
			Source: string(consent.SourceCustomerTap), At: first.Add(time.Hour)})
	}

	bills := 2 + j%4
	for b := 0; b < bills; b++ {
		day := firstDay - (b+1)*firstDay/(bills+1)
		if j%8 == 0 && b == bills-1 {
			day = 0
		}
		m.counterBill(j, b, p, pets, subj, day, stopDay, granted, shop)
	}
	m.careReminders(j, p, pets, subj, firstDay, granted, shop)

	day := 8 + (j*5)%70
	open := s.Lead != nil && j%3 != 0
	switch {
	case s.Stop:
		day = stopDay
		at := m.chat(modePets, p, pets[0], scriptByKey(petScripts, "thanks"), m.clk.shopTime(firstDay-2), "")
		m.touch(p, modePets, at, "")
	case open:
		day = j % 5
	}
	day = min(day, firstDay-1)
	end := m.chat(modePets, p, pets[0], s, m.clk.shopTime(day), "")
	m.lead(modePets, p, pets[0], s, end, open, "")
	if s.Stop {
		m.stop(modePets, p, end)
	}
	m.petWhatsAppOrder(j, p, pets[0], s, day, end)
}

// counterBill adds one counter sale, its receipt and (with consent) the refill
// reminder that followed it.
func (m *model) counterBill(j, b int, p person, pets []pet, subj []subjectRow, day, stopDay int, granted bool, shop string) {
	k := b % len(pets)
	if subj[k].Status != "active" {
		k = 0
	}
	pt := pets[k]
	at := m.clk.shopTime(day)
	lines := []orderLine{{Key: foodFor(pt), Qty: 1, SubjectID: subj[k].ID}}
	if (j+b)%3 == 0 {
		extras := petExtras
		if pt.Species == "cat" {
			extras = catExtras
		}
		lines = append(lines, orderLine{Key: extras[(j+b)%len(extras)], Qty: 1 + (j+b)%2})
	}
	if pt.Species == "dog" && (j+b)%5 == 0 {
		g := "gr-full-small"
		if pt.WeightKg >= 15 {
			g = "gr-full-large"
		}
		lines = append(lines, orderLine{Key: g, Qty: 1, SubjectID: subj[k].ID})
	}
	pay := petshop.PaymentUPI
	switch r := (j*7 + b) % 20; {
	case r >= 18:
		pay = petshop.PaymentDue
	case r >= 11:
		pay = petshop.PaymentCash
	}
	o := orderRow{ID: demoUUID("bill", m.ws.WorkspaceID+p.Phone+itoa(int64(b))), Mode: modePets,
		Source: petshop.OrderSource, Kind: "order", Phone: p.Phone, Name: p.Name, Lines: lines,
		Status: petshop.OrderStatus, PayStatus: pay.PaymentStatus(), PayProvider: string(pay), At: at}
	void := (j*3+b)%23 == 0
	if void {
		o.Status = petshop.OrderVoidStatus
	}
	if pay == petshop.PaymentDue && day > 10 && (j+b)%2 == 0 && !void { // half the old dues were settled later
		paid := at.AddDate(0, 0, 3)
		o.PaidAt, o.PaidVia, o.PayStatus = &paid, string(petshop.PaymentUPI), "paid"
	}
	m.orders = append(m.orders, o)
	m.touch(p, modePets, at, "")

	variant := petshop.VariantEnglish
	if j%3 == 0 {
		variant = petshop.VariantHinglish
	}
	r := schedRow{ID: demoUUID("receipt", o.ID), Phone: p.Phone, Kind: petshop.ReceiptKind, Category: consent.CategoryReceipt,
		TemplateKey: petshop.PackKey(petshop.PurposeReceipt, variant), Dedupe: petshop.ReceiptDedupeKey(o.ID),
		Due: at.Add(petshop.UndoWindow), Payload: map[string]any{"body_params": []string{shop,
			strings.ToUpper(o.ID[len(o.ID)-8:]), at.Format("2 Jan 2006"), billSummary(lines), rupees(billTotal(lines))}}}
	switch {
	case void:
		r.Status, r.LastError = "cancelled", "bill_voided"
	case stopDay >= 0 && day <= stopDay:
		r.Status, r.LastError = "cancelled", "opted_out"
	default:
		m.markSent(&r, r.Due.Add(30*time.Second))
	}
	m.sched = append(m.sched, r)

	refillDue := time.Date(at.Year(), at.Month(), at.Day(), 11, 0, 0, 0, ist).AddDate(0, 0, 30)
	if void || !granted || !refillDue.Before(m.clk.now.Add(-24*time.Hour)) {
		return
	}
	food := itemByKey(petCatalogue, lines[0].Key)
	rem := schedRow{ID: demoUUID("refill", o.ID), Phone: p.Phone, SubjectID: subj[k].ID, Kind: petshop.PurposeRefillDue,
		Category: consent.CategoryReminders, TemplateKey: petshop.PackKey(petshop.PurposeRefillDue, variant),
		Dedupe: "refill:" + subj[k].ID + ":" + refillDue.Format("2006-01-02"), Due: refillDue,
		Payload: map[string]any{"body_params": []string{p.First, pt.Name, food.Name + " " + food.Unit, shop}}}
	m.markSent(&rem, refillDue.Add(2*time.Minute))
	m.sched = append(m.sched, rem)
}

func (m *model) markSent(r *schedRow, at time.Time) {
	r.Status, r.Sent, r.Wamid = "sent", &at, demoWamid("sched|"+r.ID)
}

// careReminders: a past vaccination reminder per dog (sent with consent), a
// reminder cancelled for no consent, one for a pet no longer active.
func (m *model) careReminders(j int, p person, pets []pet, subj []subjectRow, firstDay int, granted bool, shop string) {
	for k, pt := range pets {
		due := m.clk.at(max(firstDay/2, 2), 10, 30)
		r := schedRow{ID: demoUUID("care", subj[k].ID), Phone: p.Phone, SubjectID: subj[k].ID, Kind: petshop.PurposeCareDue,
			Category: consent.CategoryReminders, TemplateKey: petshop.PackKey(petshop.PurposeCareDue, petshop.VariantEnglish),
			Dedupe: "care:" + subj[k].ID + ":vaccination", Due: due,
			Payload: map[string]any{"body_params": []string{p.First, pt.Name, "vaccination", due.AddDate(0, 0, 7).Format("2 Jan"), shop}}}
		switch {
		case subj[k].Status != "active":
			r.Status, r.LastError = "cancelled", "subject_inactive"
		case pt.Species != "dog":
			continue
		case granted:
			m.markSent(&r, due.Add(time.Minute))
		case j%10 == 6:
			r.Status, r.LastError = "cancelled", "no_consent"
		default:
			continue
		}
		m.sched = append(m.sched, r)
	}
}

// petWhatsAppOrder: a chat that asked for a delivery becomes a Pets order.
func (m *model) petWhatsAppOrder(j int, p person, pt pet, s script, day int, at time.Time) {
	var key string
	switch s.Key {
	case "refill":
		key = foodFor(pt)
	case "litter":
		key = "ac-litter"
	case "stock":
		key = "pf-rc-maxi"
	default:
		return
	}
	st := statusForAge(day, j, false)
	m.orders = append(m.orders, orderRow{ID: demoUUID("order", m.ws.WorkspaceID+p.Phone+"pets-"+s.Key), Mode: modePets,
		Source: "whatsapp", Kind: "order", Phone: p.Phone, Name: p.Name, Addr: addresses[j%len(addresses)],
		Note: "For " + pt.Name, Lines: []orderLine{{Key: key, Qty: 1}}, Status: st, PayStatus: payFor(st, j),
		PayProvider: "manual", At: at.Add(3 * time.Minute)})
}

func billTotal(lines []orderLine) int64 {
	var t int64
	for _, l := range lines {
		t += itemByKey(petCatalogue, l.Key).Paise * int64(l.Qty)
	}
	return t
}

func billSummary(lines []orderLine) string {
	parts := make([]string, len(lines))
	for i, l := range lines {
		it := itemByKey(petCatalogue, l.Key)
		parts[i] = it.Name + " " + it.Unit
		if l.Qty > 1 {
			parts[i] += fmt.Sprintf(" ×%d", l.Qty)
		}
	}
	return strings.Join(parts, " · ")
}
