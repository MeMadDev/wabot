package main

import "strings"

// Demo WhatsApp chats: fixed scripts (Hinglish, as Indian customers write),
// filled per customer. A script may leave a lead (events row) behind.

type turn struct {
	In   bool // customer → shop
	Text string
}

type lead struct {
	Kind    string // enquiry | order | complaint
	Intent  string // none | low | medium | high
	Summary string
}

type script struct {
	Key   string
	Turns []turn
	Lead  *lead
	Stop  bool // the customer typed STOP (opted out of this mode)
}

func in(s string) turn  { return turn{In: true, Text: s} }
func out(s string) turn { return turn{Text: s} }

var hotelScripts = []script{
	{Key: "room", Turns: []turn{
		in("Hi, 14 tarikh ko 2 rooms available hai kya?"),
		out("Namaste {first} ji! Yes, Deluxe Rooms are available on the 14th at ₹4,500 per night with breakfast for two. Kitne guests aur kitni nights?"),
		in("4 adults, 2 nights. Early check-in mil jayega?"),
		out("2 Deluxe Rooms for 2 nights comes to ₹18,000 with breakfast. Early check-in from 10 am is subject to availability, I'll note the request. Shall I hold the booking?"),
		in("Haan please hold kar do, kal tak confirm karta hoon"),
		out("Done, held till tomorrow 6 pm under {name}. Our front desk will call you to confirm."),
	}, Lead: &lead{"order", "high", "2 Deluxe Rooms, 2 nights from the 14th, 4 adults; wants early check-in. Hold till tomorrow 6 pm."}},
	{Key: "birthday", Turns: []turn{
		in("Beti ka birthday hai next month, 40-45 log honge. Party package kya hai?"),
		out("Congratulations in advance! Our Birthday Party Package covers decor, cake, DJ and buffet for up to 50 guests at ₹45,000. Which date are you looking at?"),
		in("27th Saturday evening. Theme decor ho sakta hai? Unicorn theme"),
		out("Yes, unicorn theme decor is possible. The 27th evening is open right now. Would you like our events manager to call you?"),
		in("Haan call karwa do, 5 baje ke baad"),
	}, Lead: &lead{"enquiry", "high", "Birthday party for ~45 guests on Sat 27th evening, unicorn theme. Call after 5 pm."}},
	{Key: "brunch", Turns: []turn{
		in("Sunday brunch ka rate kya hai?"),
		out("Sunday Brunch Buffet is ₹1,499 per person, 12:30 to 4 pm, with live chaat and dessert counters. Kids below 5 eat free."),
		in("Ok thanks, dekhte hain"),
	}, Lead: &lead{"enquiry", "low", "Asked Sunday brunch price."}},
	{Key: "cake", Turns: []turn{
		in("1 kg chocolate truffle cake chahiye kal shaam 7 baje tak, eggless"),
		out("Sure! Eggless Chocolate Truffle Cake 1 kg is ₹1,150. Pickup or home delivery?"),
		in("Delivery, Sector 50 Noida. Name likhna 'Happy Anniversary Maa Papa'"),
		out("Noted: delivery to Sector 50 tomorrow by 7 pm, message 'Happy Anniversary Maa Papa'. Delivery is ₹100. I've created the order, you'll get a payment link from our team."),
		in("Perfect thank you"),
	}, Lead: &lead{"order", "high", "Eggless chocolate truffle cake 1 kg, delivery Sector 50 tomorrow 7 pm, message 'Happy Anniversary Maa Papa'."}},
	{Key: "hamper", Turns: []turn{
		in("Hello, Diwali ke liye corporate hampers chahiye, around 60 pieces"),
		out("Hello {first} ji! Our Corporate Gift Hamper is ₹3,999 and the Diwali Dry Fruit Hamper is ₹2,499. For 60 pieces we can add a custom card with your logo. Which one would you prefer?"),
		in("Dry fruit wala. Bulk mein kuch discount milega?"),
		out("For orders above 50 hampers our team can share a special quote. Can I take your company name and delivery date?"),
		in("Sethi Exports, delivery 2 November tak"),
	}, Lead: &lead{"enquiry", "high", "60 Diwali dry fruit hampers for Sethi Exports, delivery by 2 Nov; asked bulk discount."}},
	{Key: "spa", Turns: []turn{
		in("Couple spa package weekend pe available hai?"),
		out("Yes, the Couple Spa Package (90 min, ₹5,500) is available on Saturday at 11 am and 4 pm. Would either slot work?"),
		in("4 baje wala theek hai, but abhi confirm nahi kar sakte"),
		out("No problem, I'll keep it noted. Just reply here when you're ready and I'll book it."),
	}, Lead: &lead{"enquiry", "medium", "Couple spa on Saturday 4 pm, not confirmed yet."}},
	{Key: "complaint", Turns: []turn{
		in("Kal raat room 304 ka AC kaam nahi kar raha tha, bahut problem hui"),
		out("We're really sorry about this, {first} ji. I've flagged it to our duty manager right away and they will call you shortly."),
		in("Please dekh lo, family ke saath the"),
	}, Lead: &lead{"complaint", "none", "Room 304 AC not working last night, guest with family upset."}},
	{Key: "checkin", Turns: []turn{
		in("Check-in time kya hai aur parking free hai?"),
		out("Check-in is from 12 noon and check-out by 11 am. Parking is free for in-house guests."),
		in("Ok thanks"),
	}},
	{Key: "engagement", Turns: []turn{
		in("Engagement ke liye banquet chahiye Feb mein, 150 guests"),
		out("Congratulations! Our Engagement Ceremony Package is ₹1,85,000 for up to 150 guests with stage decor and buffet. Which date in February?"),
		in("14 ya 15 Feb. Veg menu only. Hall dekhne aa sakte hain?"),
		out("Both dates are open. You're welcome to visit any day between 11 am and 7 pm, I'll let our events team know you're coming."),
	}, Lead: &lead{"enquiry", "high", "Engagement for 150 guests on 14/15 Feb, veg only; wants a hall visit."}},
	{Key: "dinner", Turns: []turn{
		in("Aaj raat 8 baje 6 logon ki table book ho sakti hai?"),
		out("Yes, a table for 6 at 8 pm tonight is booked under {name}. See you at Orbit Kitchen!"),
		in("Thank you"),
	}, Lead: &lead{"order", "medium", "Dinner table for 6 tonight at 8 pm."}},
	{Key: "stop", Turns: []turn{
		in("STOP"),
		out("You won't get any more messages from us. Reply START anytime to hear from us again."),
	}, Stop: true},
}

var petScripts = []script{
	{Key: "stock", Turns: []turn{
		in("Royal Canin Maxi 4kg stock mein hai?"),
		out("Hi {first}! Yes, Royal Canin Maxi Adult 4 kg is in stock at ₹3,450. Should we keep one aside for {pet}?"),
		in("Haan rakh do, shaam ko aata hoon"),
		out("Done, kept aside under {name}. See you this evening!"),
	}, Lead: &lead{"order", "high", "Keep 1 Royal Canin Maxi Adult 4 kg aside for {pet}, pickup this evening."}},
	{Key: "grooming", Turns: []turn{
		in("{pet} ki grooming karwani hai, Saturday ko slot hai?"),
		out("Sure! Full grooming for {breed} is available on Saturday at 11 am or 3 pm. Which one suits you?"),
		in("11 baje"),
		out("Booked: {pet}'s grooming on Saturday at 11 am. Please bring {pet} 10 minutes early."),
	}, Lead: &lead{"order", "medium", "Grooming for {pet} ({breed}) on Saturday 11 am."}},
	{Key: "refill", Turns: []turn{
		in("Same food wala bag bhej do please, ghar pe"),
		out("Sure {first}! Same as last time for {pet}? We deliver within 3 km free. Please share your address."),
		in("Haan same. B-204 Lotus Apartments"),
		out("Noted, it will reach you by 7 pm today. Pay by UPI or cash on delivery."),
	}, Lead: &lead{"order", "high", "Home delivery of {pet}'s usual food to B-204 Lotus Apartments by 7 pm."}},
	{Key: "treats", Turns: []turn{
		in("Dentastix ka price kya hai?"),
		out("Pedigree Dentastix (7 pcs) is ₹199."),
		in("Ok"),
	}, Lead: &lead{"enquiry", "low", "Asked Dentastix price."}},
	{Key: "litter", Turns: []turn{
		in("Cat litter 10kg available hai? {pet} ke liye"),
		out("Yes, Clumping Cat Litter 10 kg is ₹799. Want it delivered?"),
		in("Kal subah bhej sakte ho?"),
		out("Yes, it'll come tomorrow between 10 and 12."),
	}, Lead: &lead{"order", "medium", "Cat litter 10 kg delivery tomorrow 10-12 for {pet}."}},
	{Key: "tick", Turns: []turn{
		in("{pet} ko ticks ho gaye hain, kya du?"),
		out("Sorry to hear that. For ticks please check with your vet first, they'll suggest the right treatment for {pet}. We stock the anti-tick shampoo and spot-on your vet may recommend."),
		in("Ok vet se baat karta hoon"),
	}, Lead: &lead{"enquiry", "medium", "{pet} has ticks; told to consult the vet, may buy tick products."}},
	{Key: "puppy", Turns: []turn{
		in("3 mahine ka Labrador puppy hai, kaunsa food lu?"),
		out("Congratulations on the new puppy! We stock Royal Canin Mini Puppy, Drools Focus Puppy and a few others. Your vet can tell you which suits your puppy best, and we're happy to show you the options in store."),
		in("Theek hai kal aata hoon"),
	}, Lead: &lead{"enquiry", "medium", "New 3-month Labrador puppy, asking about puppy food; visiting tomorrow."}},
	{Key: "hours", Turns: []turn{
		in("Shop kitne baje tak khula hai?"),
		out("We're open 10 am to 9 pm, all days."),
	}},
	{Key: "thanks", Turns: []turn{
		in("Bill mil gaya, thank you!"),
		out("Thank you {first}! Give {pet} a hug from us."),
	}},
	{Key: "stop", Turns: []turn{
		in("stop"),
		out("You won't get any more messages from us. Reply START anytime to hear from us again."),
	}, Stop: true},
}

// fill replaces {first} {name} {pet} {breed} in s.
func fill(s string, p person, pt pet) string {
	return strings.NewReplacer("{first}", p.First, "{name}", p.Name, "{pet}", pt.Name, "{breed}", pt.Breed).Replace(s)
}

func scriptByKey(xs []script, key string) script {
	for _, s := range xs {
		if s.Key == key {
			return s
		}
	}
	panic("seeddemo: unknown script " + key)
}
