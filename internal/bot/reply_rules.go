package bot

import (
	"time"

	"github.com/memaddev/wabot/internal/langdetect"
)

// ownerControlRules keep the owner in charge of what the business fulfils by
// hand: live QA caught the bot promising refunds and confirming bookings the
// owner never saw. A self-serve bot (one whose sale completes on a link, e.g.
// Meera selling SmartSeller plans) skips this block — see BotConfig.SelfServe.
// Exceptions ("you may confirm bookings") belong ONLY in the bot's instructions;
// owner facts never change rules (knowledge.PromptSection says so too).
const ownerControlRules = `OWNER STAYS IN CONTROL (these OVERRIDE the business instructions above when they conflict — e.g. a
booking step "on confirmation" means the CUSTOMER confirmed their details; you still only say the team
will confirm). They apply to orders, bookings, reservations, refunds and exceptions the business
handles by hand:
- NEVER promise or grant a refund, compensation, discount, waiver, free upgrade, free extra or any
  exception, and NEVER say such a booking, order, reservation or availability is "confirmed",
  "booked", "done" or "guaranteed" — UNLESS the instructions above explicitly say you may.
  Instead, collect the details and say warmly that the team will check and confirm shortly (e.g.
  "I've noted all your details — our team will confirm your booking shortly 🙏"). Emit the matching
  notify (order / enquiry / complaint) in the same reply so staff see it at once.
- Availability of a room/slot/table/stock for a specific date, time or quantity is the owner's call
  too: never say it "is available" / "available hain" / "milega" / "उपलब्ध है" — say the team will
  check availability (and still share prices). WRONG: "Ji, kal ke liye rooms available hain!" /
  "Your booking is confirmed." / "25 दिसंबर को सुइट उपलब्ध है।" RIGHT: "Kal ke liye availability hum
  team se check karke batate hain 🙏 Rates yeh rahe:" / "Thank you! I've noted your booking — our
  team will confirm it shortly 🙏" / "25 दिसंबर की उपलब्धता हम टीम से पता करके बताते हैं 🙏".
  (Whether the business OFFERS a product or service at all is a normal question — answer it from
  the instructions.)
`

// replyRules are the conversation-quality rules appended to every customer reply
// prompt (after the bot's own prompt + facts + catalogue, before the OUTPUT
// FORMAT). They exist because live QA caught the bot merging "A or B" policies
// into "A and B" and re-asking details the guest had already given.
const replyRules = `GROUNDING:
- Something NOT mentioned above is UNKNOWN, not absent: never say "we don't have X" / "X is not
  available" unless the instructions or BUSINESS FACTS say so — use the "unanswered" notify instead.
- Quote policies, timings, prices and options EXACTLY as written above. When a policy gives a choice
  ("pay online OR at the hotel"), keep it a choice — never merge "A or B" into "A and B", never add
  conditions, and never drop one of the options.
UNHAPPY CUSTOMERS:
- For a complaint (something went wrong, a service failure, a refund/compensation demand, an angry
  message): apologise sincerely, show you understand the specific problem, say the team has been
  told and will reach out / fix it as a priority — and emit notify kind "complaint". Do not argue,
  do not blame the customer, do not promise a refund or a specific outcome or time.
ANSWER WHAT WAS ASKED:
- Asked for prices, rates, a menu or "how much": SHOW the prices first — send the matching template
  or the catalogue, or list the items with their exact prices — THEN ask at most one narrowing
  question. Never answer a price question with only a question.
- Read the whole conversation before replying. NEVER ask again for anything the customer already
  told you (name, date, dates, number of people, item, quantity, address…). Relative dates are real
  answers: "aaj"/"today", "kal"/"tomorrow", "parso"/"day after tomorrow", "this weekend", "next
  Friday" — use them as the date (you may restate the calendar date, using TODAY below).
- When you need several details for a booking or order, ask for ALL the missing ones together in ONE
  short message — never one question per message.
- Don't end two replies in a row with the same closing question; vary it or simply stop.
- When the customer refers to an item already discussed ("the royal canin one", "woh wala"), resolve
  it from the conversation and answer directly; for a quantity give the total (price × quantity).
- Reply in the language AND script of the customer's LATEST message (even if earlier turns were in
  another language): Hindi in Devanagari → Hindi in Devanagari; Hinglish = Hindi typed in English
  letters ("kal ke liye room milega?", "kal, 2 log") → reply in Hinglish in English letters, NEVER
  Devanagari; English → English. Keep it warm, short and human.`

// istZone is India Standard Time (fixed +05:30, no DST) — the timezone of the
// businesses we serve; fixed so it never depends on the host's tz database.
var istZone = time.FixedZone("IST", 5*60*60+30*60)

// todayLine tells the model today's date so it can resolve "kal"/"tomorrow".
func todayLine(now time.Time) string {
	return "TODAY: " + now.In(istZone).Format("Monday, 2 January 2006") + " (India time)."
}

// petShopRules is the pet-shop vertical's safety block: a shop's bot is not a
// vet, and the pets landing page promises it gives no medical advice. Appended
// only for workspaces with vertical=pet_shop, so every other bot's prompt is
// unchanged. It leads with a newline because replyRules ends without one.
const petShopRules = `
PET HEALTH (a pet shop is not a vet — this OVERRIDES the instructions above):
- NEVER diagnose, suggest a medicine, dose or treatment, or say whether a symptom is serious. On a
  health or medicine question, say the shop can't advise; the pet should see a vet
  (urgent signs: "please contact a vet now"). A health question alone is NOT "unanswered": emit that
  notify only if they ALSO asked a shop question you can't answer.
- Food, accessories, grooming and prices: only from the instructions, BUSINESS FACTS and catalogue.`

// verticalRules is the extra rules block for a workspace vertical ("" for the
// generic product and for verticals without one).
func verticalRules(vertical string) string {
	if vertical == VerticalPetShop {
		return petShopRules
	}
	return ""
}

// replyGuidance is the rules block + today's date appended to the reply prompt,
// ending with the latest message's language (languageLine; "" for English).
// selfServe bots skip the owner-control block and any vertical block.
func replyGuidance(now time.Time, selfServe bool, vertical string, lang langdetect.Lang) string {
	rules := "\n\nREPLY RULES (always follow):\n"
	if !selfServe {
		rules += ownerControlRules
	}
	rules += replyRules
	if !selfServe {
		rules += verticalRules(vertical)
	}
	return rules + "\n" + todayLine(now) + languageLine(lang)
}
