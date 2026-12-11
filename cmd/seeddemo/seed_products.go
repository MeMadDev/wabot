package main

import "time"

// Products mode (vertical ''): the hotel. Chats run on the workspace's existing
// Products bot (hotel-royal-orbit); a demo bot is created only if it has none.

const hotelPrompt = `You are the WhatsApp assistant of Hotel Royal Orbit, a business hotel with rooms, ` +
	`a restaurant (Orbit Kitchen), banquets, a bakery and a spa. Answer from the catalogue only, ` +
	`in the customer's language (English or Hinglish), briefly and politely.`

var hotelTags = []string{"Repeat guest", "Corporate", "Wedding enquiry", "VIP", "Foodie", "Weekend guest"}

var addresses = []string{
	"C-112, Sector 50, Noida", "B-204 Lotus Apartments, Sector 100, Noida", "45 Gaur City 2, Greater Noida West",
	"H-17, Lajpat Nagar 2, New Delhi", "Flat 903, Supertech Capetown, Sector 74, Noida", "22 Indirapuram Shakti Khand 3, Ghaziabad",
	"A-8, Mayur Vihar Phase 1, Delhi", "Tower 6 / 1102, ATS Greens, Sector 93A, Noida",
}

// genericHotelOrders are what customers order outside the scripted chats.
var genericHotelOrders = []string{
	"bake-kaju-katli", "bake-black-forest", "bake-diwali-hamper", "food-veg-thali", "food-chicken-biryani",
	"room-premium", "spa-swedish", "bake-cookie-jar", "food-sunday-brunch", "room-family-suite",
	"bake-corporate-hamper", "spa-head-shoulder", "food-nonveg-thali", "room-exec-suite", "event-kitty", "spa-pool-pass",
}

func isBooking(it item) bool { return it.Kind == kindService }

func (m *model) buildProducts() {
	botID := m.ws.ProductsBot
	if botID == "" {
		botID = demoBotID(modeProducts, m.ws.WorkspaceID)
		m.newBots = append(m.newBots, botRow{ID: botID, Name: "Hotel Royal Orbit Assistant", Mode: modeProducts, Prompt: hotelPrompt})
	}
	m.bots[modeProducts] = botID
	ppl := people(productsFirst, productsCount)

	for i, p := range ppl {
		first := m.clk.shopTime(30 + (i*13)%60)
		m.touch(p, modeProducts, first, "")
		optIn := "opted_in"
		if i%4 == 3 {
			optIn = "unknown"
		}
		if i == 7 {
			optIn = "opted_out" // the legacy all-modes opt-out flag
		}
		src := []string{"whatsapp", "manual", "storefront", "import"}[i%4]
		m.contact(p, optIn, src, []string{hotelTags[i%len(hotelTags)]}, first)
	}
	diwali := m.campaign(modeProducts, "diwali-stay", "Diwali Stay & Dine Offer", "diwali_stay_offer", m.clk.at(62, 11, 0), ppl, nil)
	brunch := m.campaign(modeProducts, "weekend-brunch", "Weekend Brunch Buffet", "weekend_brunch_buffet", m.clk.at(20, 11, 30), ppl, nil)

	for i, p := range ppl {
		s := hotelScripts[i%len(hotelScripts)]
		open := s.Lead != nil && i%3 != 0
		campID := ""
		var day int
		switch {
		case s.Key == "brunch":
			day, campID, open = 18-i%3, brunch.ID, false
		case s.Key == "hamper":
			day, campID = 60-i%2, diwali.ID
		case s.Stop:
			day = 3 + i%3
		case open:
			day = i % 6
		default:
			day = 8 + (i*7)%75
		}
		if s.Stop || i%5 == 0 {
			prev := scriptByKey(hotelScripts, "checkin")
			if s.Stop {
				prev = scriptByKey(hotelScripts, "dinner")
			}
			at := m.chat(modeProducts, p, pet{}, prev, m.clk.shopTime(min(day+20+i%10, 89)), "")
			m.lead(modeProducts, p, pet{}, prev, at, false, "")
		}
		start := m.clk.shopTime(day)
		end := m.chat(modeProducts, p, pet{}, s, start, campID)
		m.lead(modeProducts, p, pet{}, s, end, open, campID)
		if s.Stop {
			m.stop(modeProducts, p, end)
		}
		if s.Key == "complaint" && open {
			m.states = append(m.states, stateRow{Mode: modeProducts, Phone: p.Phone, PausedAt: end})
		}
		m.scriptedHotelOrder(i, p, s, day, end)
		if !s.Stop && i%7 != 6 {
			n := 1 + boolInt(i%3 == 0)
			for k := 0; k < n; k++ {
				m.genericHotelOrder(i, k, p)
			}
		}
	}
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// scriptedHotelOrder turns a chat that ended in an order into the order row.
func (m *model) scriptedHotelOrder(i int, p person, s script, day int, at time.Time) {
	var lines []orderLine
	note := ""
	switch s.Key {
	case "room":
		lines, note = []orderLine{{Key: "room-deluxe", Qty: 4}}, "2 rooms x 2 nights, early check-in requested"
	case "cake":
		lines, note = []orderLine{{Key: "bake-truffle-cake", Qty: 1}}, "Eggless. Message: Happy Anniversary Maa Papa"
	default:
		return
	}
	it := itemByKey(hotelCatalogue, lines[0].Key)
	o := orderRow{ID: demoUUID("order", m.ws.WorkspaceID+p.Phone+s.Key), Mode: modeProducts, Source: "whatsapp",
		Kind: "order", Phone: p.Phone, Name: p.Name, Addr: addresses[i%len(addresses)], Note: note, Lines: lines,
		At: at.Add(2 * time.Minute)}
	o.Status = statusForAge(day, i, isBooking(it))
	if isBooking(it) {
		o.Kind = "booking"
		sched := at.AddDate(0, 0, 5)
		o.ScheduledAt = &sched
	} else {
		o.DeliveryFee = 10000
	}
	o.PayStatus = payFor(o.Status, i)
	o.PayProvider = "manual"
	m.orders = append(m.orders, o)
}

// genericHotelOrder is a storefront or WhatsApp order spread over 90 days.
func (m *model) genericHotelOrder(i, k int, p person) {
	day := (i*5 + k*23 + 3) % 85
	if (i+k)%4 == 1 {
		day = (i + k) % 7 // a quarter are recent, so open statuses show
	}
	it := itemByKey(hotelCatalogue, genericHotelOrders[(i+k*3)%len(genericHotelOrders)])
	at := m.clk.shopTime(day)
	src, ch := "whatsapp", "whatsapp"
	if (i+k)%4 == 0 {
		src, ch = "web", "website"
	}
	o := orderRow{ID: demoUUID("order", m.ws.WorkspaceID+p.Phone+"generic"+itoa(int64(k))), Mode: modeProducts,
		Source: src, Kind: "order", Phone: p.Phone, Name: p.Name, Addr: addresses[(i+k)%len(addresses)],
		Lines: []orderLine{{Key: it.Key, Qty: 1 + (i+k)%2}}, At: at}
	o.Status = statusForAge(day, i*3+k, isBooking(it))
	if isBooking(it) {
		o.Kind = "booking"
		sched := time.Date(at.Year(), at.Month(), at.Day(), 13, 0, 0, 0, ist).AddDate(0, 0, 3+k)
		o.ScheduledAt = &sched
	} else if it.Paise*int64(o.Lines[0].Qty) < 100000 {
		o.DeliveryFee = 4900
	}
	o.PayStatus = payFor(o.Status, i+k)
	o.PayProvider = "manual"
	if src == "web" {
		o.PayProvider = "razorpay"
	}
	m.orders = append(m.orders, o)
	m.touch(p, modeProducts, at, ch)
}
