package bot

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/llm"
	"github.com/memaddev/wabot/internal/outbound"
)

func TestPriceGuard_CorrectionNamesItemWithCataloguePrice(t *testing.T) {
	g := newPriceGuard(guardCatalogue, nil)
	c := g.correction([]string{"₹999"}, "Royal Canin Maxi Adult 4kg is just ₹999 today", "Royal Canin Maxi Adult 4kg ka price?")
	for _, want := range []string{"₹999", "- Royal Canin Maxi Adult 4kg: ₹3,150", "price × quantity", "Return ONLY corrected JSON"} {
		if !strings.Contains(c, want) {
			t.Errorf("correction missing %q:\n%s", want, c)
		}
	}
	if strings.Contains(c, "Puppy") || strings.Contains(c, "315000") {
		t.Errorf("correction must name only the item discussed, never raw paise:\n%s", c)
	}
	// Partial names ("the royal canin maxi adult") still find the item.
	if got := g.named("how much is royal canin maxi adult?"); len(got) != 1 || got[0].Name != "Royal Canin Maxi Adult 4kg" {
		t.Errorf("named = %+v", got)
	}
}

// The correction lists only priced items, at most maxCorrectionItems, from
// the same matcher the guard uses (named).
func TestPriceGuard_CorrectionUsesNamedPricedCapped(t *testing.T) {
	var prods []Product
	var text []string
	for i := 1; i <= 8; i++ {
		name := fmt.Sprintf("Chew Toy Model%c", 'A'+i)
		prods = append(prods, Product{Name: name, Price: fmt.Sprintf("₹%d", 100*i), Active: true})
		text = append(text, name)
	}
	prods = append([]Product{{Name: "Ask For Price Hamper", Active: true}}, prods...)
	g := newPriceGuard(prods, nil)
	c := g.correction([]string{"₹1"}, "Ask For Price Hamper, "+strings.Join(text, ", "), "")
	if n := strings.Count(c, "\n- "); n != maxCorrectionItems || strings.Contains(c, "Hamper:") || !strings.Contains(c, "- Chew Toy ModelB: ₹100") {
		t.Errorf("correction lists %d items:\n%s", n, c)
	}
}

func guardProcessor(responses ...string) (*Processor, *scriptedProvider) {
	q := &scriptedProvider{responses: responses, tokens: []int{100, 40, 40}}
	p := &Processor{llm: q, log: quietLogger(), products: &fakeCatalogue{byWorkspace: map[string][]Product{"ws-pet": guardCatalogue}}}
	return p, q
}

// Happy path: real prices cost nothing extra (one call, reply unchanged).
func TestReply_PriceGuardHappyPathZeroCost(t *testing.T) {
	body := "2 packs of Royal Canin Maxi Adult 4kg = ₹6,300 🙂"
	p, q := guardProcessor(`{"messages":[{"type":"text","body":"` + body + `"}]}`)
	msgs, _, tokens := replyForTest(p, context.Background(), petBot(), "2 royal canin adult kitne ka?", false, nil)
	if q.calls != 1 || tokens != 100 || !hasText(msgs, body) {
		t.Fatalf("calls=%d tokens=%d msgs=%+v", q.calls, tokens, msgs)
	}
}

// One correction round fixes an invented price.
func TestReply_PriceGuardCorrects(t *testing.T) {
	p, q := guardProcessor(
		`{"messages":[{"type":"text","body":"Royal Canin Maxi Adult 4kg is just ₹999 today"}]}`,
		`{"messages":[{"type":"text","body":"Royal Canin Maxi Adult 4kg is ₹3,150"}]}`,
	)
	msgs, _, tokens := replyForTest(p, context.Background(), petBot(), "Royal Canin Maxi Adult 4kg price?", false, nil)
	if !hasText(msgs, "Royal Canin Maxi Adult 4kg is ₹3,150") || q.calls != 2 || tokens != 140 {
		t.Fatalf("calls=%d tokens=%d msgs=%+v", q.calls, tokens, msgs)
	}
	if !strings.Contains(q.users[1], "₹999") || !strings.Contains(q.users[1], "Royal Canin Maxi Adult 4kg: ₹3,150") {
		t.Errorf("correction prompt = %q", q.users[1])
	}
}

// Still wrong after the one round: the text is dropped, the server-built card
// stays, the honest line is in the customer's language and staff are flagged.
func TestReply_PriceGuardHoldsBack(t *testing.T) {
	bad := `{"messages":[{"type":"product","name":"Royal Canin Maxi Adult 4kg"},{"type":"text","body":"Aaj sirf ₹999 mein!"},{"type":"notify","kind":"order","note":"Wants Royal Canin Maxi Adult 4kg","intent":"high"}]}`
	p, q := guardProcessor(bad, bad)
	msgs, _, _ := replyForTest(p, context.Background(), petBot(), "Royal Canin adult ka price kya hai?", false, nil)
	if q.calls != 2 {
		t.Fatalf("exactly one correction round: calls = %d", q.calls)
	}
	text := transcript(msgs)
	if strings.Contains(text, "999") {
		t.Errorf("invented price reached the customer: %q", text)
	}
	if !hasText(msgs, honestCheckReplyHinglish) {
		t.Errorf("want the Hinglish holding line, got %+v", msgs)
	}
	var card, order, hold bool
	for _, m := range msgs {
		switch {
		case m.Type == outbound.TypeImage || (m.Type == outbound.TypeText && strings.Contains(m.Body, "3,150")):
			card = true
		case m.Type == outbound.TypeNotify && m.Kind == "order":
			order = true
		case m.Type == outbound.TypeNotify && m.Kind == "enquiry" && strings.HasPrefix(m.Note, priceHoldNote) && strings.Contains(m.Note, "₹999"):
			hold = true
		}
	}
	if !card || !order || !hold {
		t.Errorf("card=%v order=%v hold=%v msgs=%+v", card, order, hold, msgs)
	}
}

// Amounts the owner wrote (prompt, templates) are fair to quote, multiples too.
func TestReply_PriceGuardAllowsOwnerAmounts(t *testing.T) {
	b := petBot()
	b.SystemPrompt += " Home delivery Rs 60."
	b.Templates = []Template{{Name: "groom", Description: "grooming prices", Response: "Full grooming ₹1,499"}}
	body := "Grooming is ₹1,499 and delivery ₹60, so ₹1,559 in all"
	p, q := guardProcessor(`{"messages":[{"type":"text","body":"` + body + `"}]}`)
	if msgs, _, _ := replyForTest(p, context.Background(), b, "grooming?", false, nil); q.calls != 1 || !hasText(msgs, body) {
		t.Fatalf("calls=%d msgs=%+v", q.calls, msgs)
	}
}

// The plain-text recovery pass is checked too: an invented amount there is
// held back like the main path (A3): the customer gets the honest holding
// line in their language, never the price, and the owner is flagged.
func TestReply_PriceGuardRecoveryHeldBack(t *testing.T) {
	p, _ := guardProcessor(
		`{"messages":[{"type":"template","name":"gone"}]}`,
		`{"messages":[{"type":"text","body":"It is ₹999"}]}`,
	)
	msgs, source, _ := replyForTest(p, context.Background(), petBot(), "price kya hai?", false, nil)
	if strings.Contains(transcript(msgs), "999") || isFallback(msgs) || !hasText(msgs, honestCheckReplyHinglish) || source != "recovery" {
		t.Fatalf("source=%s msgs=%+v", source, msgs)
	}
	var flagged bool
	for _, m := range msgs {
		flagged = flagged || (m.Type == outbound.TypeNotify && m.Kind == "enquiry" && m.Note == "Bot held back ₹999"+priceHoldUnnamedNote) // no item named: the note says so
	}
	if !flagged {
		t.Errorf("owner not flagged: %+v", msgs)
	}
}

// The item and quantity often came in the turn before: "I'll take 2" after the
// price was asked costs no correction call.
func TestReply_PriceGuardReadsRecentTurns(t *testing.T) {
	body := "2 packs = ₹6,300 total 🙂"
	p, q := guardProcessor(`{"messages":[{"type":"text","body":"` + body + `"}]}`)
	prior := []llm.Message{{Role: llm.RoleUser, Text: "Royal Canin Maxi Adult 4kg price?"}, {Role: llm.RoleAssistant, Text: "It is ₹3,150"}}
	msgs, _, _ := replyForTest(p, context.Background(), petBot(), "ok I'll take two", false, prior)
	if q.calls != 1 || !hasText(msgs, body) {
		t.Fatalf("calls=%d msgs=%+v", q.calls, msgs)
	}
}
