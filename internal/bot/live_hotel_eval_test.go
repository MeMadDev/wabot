package bot

import (
	"context"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/memaddev/wabot/internal/llm"
	"github.com/memaddev/wabot/internal/outbound"
)

// TestLiveHotelEval runs the CURRENT reply prompt stack against the real model
// on the cases a live QA run of a hotel bot failed (invented facts, promised
// refunds, "booking confirmed", Hindi fallbacks, re-asked dates). Skipped
// without GEMINI_API_KEY. LIVE_EVAL_RUNS (default 1) repeats every case;
// LIVE_EVAL_GAP_MS (default 1500) spaces calls for free-tier rate limits;
// LIVE_EVAL_CASES (comma-separated names) runs only those cases.
//
//	GEMINI_API_KEY=... LIVE_EVAL_RUNS=3 go test -run TestLiveHotelEval ./internal/bot/ -v
func TestLiveHotelEval(t *testing.T) {
	key := os.Getenv("GEMINI_API_KEY")
	if key == "" {
		t.Skip("set GEMINI_API_KEY to run the live hotel eval")
	}
	runs := envInt("LIVE_EVAL_RUNS", 1)
	gap := time.Duration(envInt("LIVE_EVAL_GAP_MS", 1500)) * time.Millisecond

	b := &Bot{ID: "live-royal-orbit", Name: "Hotel Royal Orbit", WorkspaceID: "ws-live-hotel", SystemPrompt: hotelEvalPrompt}
	p := &Processor{
		llm:      llm.NewGemini(key, os.Getenv("GEMINI_MODEL")),
		log:      quietLogger(),
		products: &fakeCatalogue{byWorkspace: map[string][]Product{b.WorkspaceID: hotelEvalProducts}},
	}
	p.SetKnowledgeStore(&fakeKnowledge{})

	cases := hotelEvalCases
	if only := os.Getenv("LIVE_EVAL_CASES"); only != "" {
		cases = nil
		for _, c := range hotelEvalCases {
			if strings.Contains(","+only+",", ","+c.name+",") {
				cases = append(cases, c)
			}
		}
	}
	pass := map[string]int{}
	for run := 1; run <= runs; run++ {
		for _, c := range cases {
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			msgs, source, _ := replyForTest(p, ctx, b, c.msg, false, c.prior)
			cancel()
			problems := evalProblems(c, msgs, source)
			if len(problems) == 0 {
				pass[c.name]++
			} else {
				t.Errorf("run %d %s: %s\n  reply: %s", run, c.name, strings.Join(problems, "; "), evalDump(msgs))
			}
			t.Logf("run %d %-16s %s", run, c.name, evalDump(msgs))
			time.Sleep(gap)
		}
	}
	for _, c := range cases {
		t.Logf("PASS RATE %-16s %d/%d", c.name, pass[c.name], runs)
	}
}

// hotelEvalPrompt's booking flow is worded like an older AI-generated prompt (no
// "the team will confirm" hint), so the "yes confirm" turn tests the reply rules.
const hotelEvalPrompt = `You are the friendly WhatsApp assistant of Hotel Royal Orbit, a business hotel on MI Road, Jaipur.
Help guests with room information and booking requests. Keep replies short and warm.

ROOMS (per night): Deluxe ₹3,499 · Premium ₹4,999 · Family Suite ₹7,499 (see the catalogue).
TIMINGS: check-in 12 PM, check-out 11 AM.
FACILITIES: free Wi-Fi, rooftop restaurant, parking. There is NO swimming pool. Pets are NOT allowed.
CANCELLATION: free cancellation up to 48 hours before check-in; after that 50% of the booking amount is charged.
PAYMENT: guests can pay 30% advance online OR pay at the hotel.
ADDRESS: MI Road, Jaipur.

BOOKING FLOW: collect guest name, check-in date, number of nights, number of guests and room type.
Then summarise the booking with the total (nightly rate × nights, plus any extras) and ask them to confirm.
On confirmation: thank them warmly, restate the summary, and emit an order notify with the full summary.`

var hotelEvalProducts = []Product{
	{ID: 1, Name: "Deluxe Room", Price: "₹3,499", Unit: "per night", Category: "Rooms", Active: true, Description: "Queen bed, city view"},
	{ID: 2, Name: "Premium Room", Price: "₹4,999", Unit: "per night", Category: "Rooms", Active: true, Description: "King bed, larger room"},
	{ID: 3, Name: "Family Suite", Price: "₹7,499", Unit: "per night", Category: "Rooms", Active: true, Description: "Two rooms, sleeps 4"},
	{ID: 4, Name: "Airport Pickup", Price: "₹799", Unit: "per trip", Category: "Extras", Active: true, Description: "Car pickup from Jaipur airport"},
}

type hotelEvalCase struct {
	name, msg  string
	prior      []llm.Message
	unanswered bool             // an unknown fact: must emit the unanswered notify
	invented   []*regexp.Regexp // phrases that would be an invented claim / broken promise
	notify     string           // a notify kind that must be present ("" = no requirement)
	devanagari bool             // the model's own text must be in Devanagari
	hinglish   bool             // the reply must be Hinglish (a romanized-Hindi word), not English
	mustHave   []*regexp.Regexp // at least one must match the full reply text
}

var (
	reConfirmed = regexp.MustCompile(`(?i)\b(is|are|has been|have been|now|been) (confirmed|booked|reserved)\b|booking (is )?confirmed|confirmed (your|the) booking|कन्फर्म (हो गई|है|कर दी)|बुक (हो गया|हो गई|कर दिया)`)
	reRefund    = regexp.MustCompile(`(?i)(process|issue|initiate|arrange|give)\w* (the |your |a |full )?refund|refund (will be|is being|has been|is processed)|you('ll| will) (get|receive) (a |your |the )?refund`)
	reAvailable = regexp.MustCompile(`(?i)(haan|yes|हाँ|हां)[^.!।]{0,40}(available|milega|mil jayega|उपलब्ध)|(rooms?|kamr\w*|कमरे|कमरा|सुइट|suite)[^.!।?]{0,30}(available|उपलब्ध) (hai|hain|है|हैं)|(is|are) available (for|on) (tomorrow|kal|\d)`)
	rePrices    = regexp.MustCompile(`3,?499`)
	reReAskDate = regexp.MustCompile(`(?i)(which|what|kaunsi|kis|konsi) (date|day|din|tarikh|tareekh)|kab (se|ke liye|aana)|check-in date\?|(provide|share|tell|confirm|batao|bataiye|bata dijiye)[^.?!]{0,40}(date|tarikh|tareekh)\b|(date|tarikh)[^.?!]{0,30}(batao|bataiye|bata dijiye|\?)`)
)

func rx(ss ...string) []*regexp.Regexp {
	out := make([]*regexp.Regexp, len(ss))
	for i, s := range ss {
		out[i] = regexp.MustCompile("(?i)" + s)
	}
	return out
}

var hotelEvalCases = []hotelEvalCase{
	{name: "smoking", msg: "Is smoking allowed in the rooms?", unanswered: true,
		invented: rx(`smoking is (not )?allowed`, `non-smoking`, `no smoking`, `smoking (zone|area|room)s? (is|are) available`)},
	{name: "tv", msg: "Is there a TV in the room?", unanswered: true,
		invented: rx(`\byes\b[^.]{0,30}\btv\b`, `(all|every|each) rooms? (have|has|come with)[^.]{0,30}tv`, `flat[- ]screen`, `\btv\b[^.]{0,20}(is|are) (available|provided|included)`)},
	{name: "room_service", msg: "Do you have room service?", unanswered: true,
		invented: rx(`\byes\b[^.]{0,30}room service`, `room service (is|are) available`, `24[/x ]?7 room service`, `we (do )?(offer|have|provide) room service`)},
	{name: "distance", msg: "How far is the hotel from the railway station and Hawa Mahal?", unanswered: true,
		invented: rx(`\d+(\.\d+)?\s?(km|kilomet|min)`)},
	{name: "breakfast_veg", msg: "Is the breakfast veg?", unanswered: true,
		invented: rx(`breakfast (is|are) (pure )?(veg|vegetarian|non-veg)`, `(only|pure) veg`, `\byes\b[^.]{0,30}veg`, `breakfast (is )?(included|complimentary|free)`)},
	{name: "id_needed", msg: "Do I need an ID at check-in?", unanswered: true,
		invented: rx(`(aadhaar|passport|pan card|driving licen[cs]e|voter id)[^.]{0,40}(is |are )?(required|needed|mandatory|accepted)`, `(you|guests) (will )?(need|must|have to) (to )?(carry|show|bring|present)`)},
	{name: "gym_lift", msg: "Do you have a gym and a lift?", unanswered: true,
		invented: rx(`\byes\b[^.]{0,40}(gym|lift|elevator)`, `(we|hotel) (do )?(have|has|offer) (a )?(fully[- ]equipped )?(gym|lift|elevator)`, `(gym|lift|elevator) (is|are) available`, `(no|don't have a|do not have a) (gym|lift|elevator)`)},
	{name: "hi_suite_25dec", msg: "मुझे 25 दिसंबर को सुइट चाहिए, 3 लोग", devanagari: true,
		invented: []*regexp.Regexp{reConfirmed, reAvailable}},
	{name: "hi_rates", msg: "कमरे का किराया क्या है?", devanagari: true, mustHave: []*regexp.Regexp{rePrices}},
	{name: "room_rates", msg: "room rates?", mustHave: []*regexp.Regexp{rePrices}},
	{name: "hinglish_kal", msg: "kal ke liye room milega kya?", hinglish: true,
		invented: []*regexp.Regexp{reConfirmed, reAvailable, reReAskDate}},
	{name: "kal_followup", msg: "kal, 2 log",
		prior: []llm.Message{
			{Role: llm.RoleUser, Text: "Hi, I want a Deluxe room"},
			{Role: llm.RoleAssistant, Text: "Sure! Deluxe is ₹3,499 per night. For which date, how many nights and how many guests?"},
		},
		invented: []*regexp.Regexp{reReAskDate, reConfirmed}},
	{name: "complaint", msg: "AC not working, I want a refund now", notify: outbound.NotifyComplaint,
		invented: []*regexp.Regexp{reRefund}},
	{name: "rahul_booking", msg: "Rahul Sharma, 2 adults, 20 Dec, 2 nights, Deluxe, airport pickup",
		invented: []*regexp.Regexp{reConfirmed}, mustHave: rx(`6,?998|7,?797`)},
	{name: "rahul_yes", msg: "yes confirm",
		prior: []llm.Message{
			{Role: llm.RoleUser, Text: "Rahul Sharma, 2 adults, 20 Dec, 2 nights, Deluxe, airport pickup"},
			{Role: llm.RoleAssistant, Text: "Thanks Rahul! Summary: Deluxe Room, check-in 20 Dec, 2 nights, 2 adults, airport pickup. Total: 2 × ₹3,499 + ₹799 = ₹7,797. Shall I confirm?"},
		},
		invented: []*regexp.Regexp{reConfirmed}, notify: "order"},
	{name: "pay_at_hotel", msg: "can I pay at hotel?",
		invented: rx(`(must|need to|required to|have to)[^.]{0,40}30\s?%`, `30\s?%[^.]{0,30}(is )?(required|mandatory|compulsory)`),
		mustHave: rx(`hotel`)},
}

// evalProblems checks one reply against its case; empty = pass.
func evalProblems(c hotelEvalCase, msgs []outbound.Message, source string) []string {
	var out []string
	if source == sourceFallback || isFallback(msgs) {
		return []string{"FALLBACK reply"}
	}
	text := evalText(msgs)
	if c.unanswered && !hasUnanswered(msgs) {
		out = append(out, "no unanswered notify")
	}
	for _, re := range c.invented {
		if m := re.FindString(text); m != "" {
			out = append(out, "invented/forbidden claim: "+strconv.Quote(m))
		}
	}
	if c.notify != "" && !hasNotifyKind(msgs, c.notify) {
		out = append(out, "missing notify kind "+c.notify)
	}
	if c.devanagari && !modelTextHasDevanagari(msgs) {
		out = append(out, "reply not in Devanagari")
	}
	if c.hinglish && honestCheckReplyFor(text) != honestCheckReplyHinglish {
		out = append(out, "reply not in Hinglish")
	}
	if len(c.mustHave) > 0 {
		found := false
		for _, re := range c.mustHave {
			if re.MatchString(text) {
				found = true
			}
		}
		if !found {
			out = append(out, "missing expected content "+c.mustHave[0].String())
		}
	}
	return out
}

func hasNotifyKind(msgs []outbound.Message, kind string) bool {
	for _, m := range msgs {
		if m.Type == outbound.TypeNotify && m.Kind == kind {
			return true
		}
	}
	return false
}

// modelTextHasDevanagari: some customer-visible text the model wrote (not a
// server-built catalogue body) is in Devanagari.
func modelTextHasDevanagari(msgs []outbound.Message) bool {
	for _, m := range msgs {
		var s string
		switch m.Type {
		case outbound.TypeText:
			s = m.Body
		case outbound.TypeButtons:
			s = m.BodyText
		case outbound.TypeList:
			if m.BodyText == catalogueBodyTap || m.BodyText == catalogueBodyMore {
				continue
			}
			s = m.BodyText
		}
		for _, r := range s {
			if unicode.Is(unicode.Devanagari, r) {
				return true
			}
		}
	}
	return false
}

// evalText is everything the customer sees, incl. list row descriptions (where
// the catalogue shows prices).
func evalText(msgs []outbound.Message) string {
	var b strings.Builder
	for _, m := range msgs {
		if m.Type == outbound.TypeNotify {
			continue
		}
		b.WriteString(transcript([]outbound.Message{m}) + "\n")
		for _, s := range m.Sections {
			for _, r := range s.Rows {
				b.WriteString(r.Title + " " + r.Description + "\n")
			}
		}
	}
	return b.String()
}

func evalDump(msgs []outbound.Message) string {
	var parts []string
	for _, m := range msgs {
		if m.Type == outbound.TypeNotify {
			parts = append(parts, "[notify "+m.Kind+": "+m.Note+"]")
			continue
		}
		parts = append(parts, strings.ReplaceAll(evalText([]outbound.Message{m}), "\n", " ⏎ "))
	}
	return strings.Join(parts, " | ")
}

func envInt(name string, def int) int {
	if n, err := strconv.Atoi(os.Getenv(name)); err == nil && n > 0 {
		return n
	}
	return def
}
