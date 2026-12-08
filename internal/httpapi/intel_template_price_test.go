package httpapi

import (
	"context"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/intel"
	"github.com/memaddev/wabot/internal/llm"
	"github.com/memaddev/wabot/internal/marketing"
)

// scriptedLLM returns canned GenerateJSON outputs in order (for the price-injection +
// retry cases) and counts calls — the deterministic offline stand-in for the model.
type scriptedLLM struct {
	outputs []string
	calls   int
}

func (l *scriptedLLM) Generate(context.Context, string, []llm.Message, string) (string, int, error) {
	return "", 0, nil
}
func (l *scriptedLLM) GenerateJSON(_ context.Context, _ string, _ []llm.Message, _ string) (string, int, error) {
	out := ""
	if l.calls < len(l.outputs) {
		out = l.outputs[l.calls]
	}
	l.calls++
	return out, 0, nil
}

func draftJSON(body string, buttons ...string) string {
	b := `["` + strings.Join(buttons, `","`) + `"]`
	if len(buttons) == 0 {
		b = `[]`
	}
	return `{"name":"t","header_text":"","body":"` + body + `","footer":"","buttons":` + b + `}`
}

// TestContainsPrice is the SACRED gate's adversarial table: every price/discount shape a
// customer might read must be caught, and innocent numbers (times, counts, dates) must pass.
func TestContainsPrice(t *testing.T) {
	prices := []string{
		// currency symbols / words + digits
		"Get it for ₹99 today",
		"Only $5",
		"Save €50 now",
		"Just £20 for you",
		"Pay ＄5 only", // fullwidth dollar
		"Now ￥100",    // fullwidth yen
		"Now just Rs. 499",
		"Save Rs 50",
		"Deal at INR 1000",
		"100 rupees only",
		"1500/- for members",
		"५०% off today", // Devanagari digits + %
		// percent / pct
		"20% off everything",
		"grab it — 50% discount",
		"50 percent off this week",
		"50 pct off",
		"50pct off",
		"percent off storewide",
		// off / discount + number
		"straight 30 off",
		"flat 200 off this week",
		// implied-amount lead words
		"flat50 today",
		"MRP 500 slashed",
		"worth 1000 free",
		"cashback of 100 credited",
		// k-multiplier near an offer word
		"2k off for you",
		"get 2k off now",
		// spelled-out amounts near a currency / offer word
		"ninety nine rupees only",
		"two hundred rupees off",
		"fifty rupees off today",
		// offer phrases with no number
		"half price this week",
		"buy one get one",
		"bogo on all items",
		"free gift with purchase",
		"free delivery this week",
		"free shipping today",
		"cashback on every order",
	}
	for _, p := range prices {
		if !containsPrice(p) {
			t.Errorf("price NOT caught (SACRED gate hole): %q", p)
		}
	}
	innocent := []string{
		"Hi {{1}}, we miss you! Come back soon 😊",
		"Open till 9 PM today",
		"See you on the 5th!",
		"We added 3 new styles this week",
		"Only 2 days left to visit",
		"Reply YES to confirm your slot",
		"Thanks for your order — call us anytime",
		"Great news for our regulars",
	}
	for _, s := range innocent {
		if containsPrice(s) {
			t.Errorf("innocent text wrongly flagged as a price: %q", s)
		}
	}
}

// TestMapBrainButtons proves the closed-set mapping: known ids → labels, unknown dropped,
// duplicates collapsed, empty/all-unknown → the default set (quick replies only).
func TestMapBrainButtons(t *testing.T) {
	labels := func(bs []marketing.TemplateButton) []string {
		out := make([]string, len(bs))
		for i, b := range bs {
			if b.Type != marketing.ButtonQuickReply {
				t.Fatalf("button %d is %q, want quick_reply", i, b.Type)
			}
			out[i] = b.Text
		}
		return out
	}
	cases := []struct {
		in   []string
		want []string
	}{
		{[]string{"order_again", "see_offers"}, []string{"Order again", "See offers"}},
		{[]string{"unknown", "chat_with_us"}, []string{"Chat with us"}},
		{[]string{"order_again", "order_again"}, []string{"Order again"}},
		{[]string{"nope", "???"}, []string{"Order again", "See offers"}},
		{nil, []string{"Order again", "See offers"}},
	}
	for _, c := range cases {
		got := labels(mapBrainButtons(c.in))
		if strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("mapBrainButtons(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}

// TestCodeDefaultsAreValidAndPriceFree proves every code-built fallback template passes
// the exact Meta validator the builder uses, carries the {{1}} name variable, tags its
// origin, and can NEVER carry a price — it is the flow's guaranteed price-free floor.
func TestCodeDefaultsAreValidAndPriceFree(t *testing.T) {
	caps := []string{"winback_whatsapp", "recommend_upsell", "launch_campaign",
		"abandoned_cart_nudge", "request_review", "some_unmapped_capability"}
	for _, cap := range caps {
		tpl := codeDefaultBrainTemplate("ws1", cap, "rec-abcd1234")
		if err := marketing.ValidateTemplate(tpl); err != nil {
			t.Errorf("%s default failed the Meta validator: %v", cap, err)
		}
		if containsPrice(tpl.Header, tpl.Body, tpl.Footer) {
			t.Errorf("%s default carried a price: %q", cap, tpl.Body)
		}
		if marketing.TemplateVariableCount(tpl.Body) != 1 || !strings.Contains(tpl.Body, "{{1}}") {
			t.Errorf("%s default must carry exactly {{1}}: %q", cap, tpl.Body)
		}
		if tpl.Source != "brain" || tpl.OriginCapability != cap {
			t.Errorf("%s default origin = (%q,%q), want (brain,%s)", cap, tpl.Source, tpl.OriginCapability, cap)
		}
		if tpl.HeaderFormat != marketing.HeaderNone {
			t.Errorf("%s default header_format = %q, want none", cap, tpl.HeaderFormat)
		}
	}
}

// TestBuildBrainTemplate covers the Generator→Validator cage on model output: a clean
// draft is accepted (price-free, {{1}} present, buttons mapped); a price anywhere in the
// visible text, a missing {{1}}, or a two-variable body is rejected (ok=false).
func TestBuildBrainTemplate(t *testing.T) {
	ok := func(d intel.DraftedTemplate) bool {
		_, good := buildBrainTemplate("ws1", "winback_whatsapp", "rec-1", d)
		return good
	}
	if _, good := buildBrainTemplate("ws1", "winback_whatsapp", "rec-1",
		intel.DraftedTemplate{Body: "Hi {{1}}, we miss you! 😊", Buttons: []string{"order_again"}}); !good {
		t.Error("a clean single-variable price-free draft must be accepted")
	}
	if ok(intel.DraftedTemplate{Body: "Hi {{1}}, flat 50% off! Come back 😊"}) {
		t.Error("a price in the body must be rejected")
	}
	if ok(intel.DraftedTemplate{Body: "Hi {{1}}, come back!", Footer: "Only ₹99"}) {
		t.Error("a price in the footer must be rejected")
	}
	if ok(intel.DraftedTemplate{Body: "Hi there, we miss you!"}) {
		t.Error("a body without {{1}} must be rejected")
	}
	if ok(intel.DraftedTemplate{Body: "Hi {{1}}, your code is {{2}}."}) {
		t.Error("a two-variable body must be rejected")
	}
	if ok(intel.DraftedTemplate{Name: "SS_pet_receipt", Body: "Hi {{1}}, we miss you!"}) {
		t.Error("a model-picked SmartSeller-reserved ss_ name must be rejected")
	}
}

// TestAcquireBrainTemplatePriceCage is the adversarial end-to-end of the cage: a price in
// the model output is rejected and retried once, and a PERSISTENT price falls to the
// code-built default — so a price can NEVER be persisted, and the flow never dead-ends.
func TestAcquireBrainTemplatePriceCage(t *testing.T) {
	rec := intel.Recommendation{ID: "rec-abcd1234", CapabilityID: "winback_whatsapp"}
	in := intel.TemplateDraftInput{CapabilityID: "winback_whatsapp", ButtonIDs: brainButtonIDs()}
	ctx := context.Background()

	run := func(outputs ...string) (marketing.Template, int) {
		llm := &scriptedLLM{outputs: outputs}
		s := &Server{intel: intel.New(nil, intel.Models{Fast: llm})}
		return s.acquireBrainTemplate(ctx, "ws1", rec, in), llm.calls
	}

	t.Run("clean first draft is used as-is (one call)", func(t *testing.T) {
		tpl, calls := run(draftJSON("Hi {{1}}, we miss you! Come back soon 😊", "order_again", "see_offers"))
		if calls != 1 {
			t.Errorf("calls = %d, want 1 (no retry on a clean draft)", calls)
		}
		if !strings.Contains(tpl.Body, "we miss you") {
			t.Errorf("body = %q, want the model's clean draft", tpl.Body)
		}
		if containsPrice(tpl.Header, tpl.Body, tpl.Footer) {
			t.Error("a clean draft must not carry a price")
		}
	})

	t.Run("price then clean → retry succeeds (two calls, no default)", func(t *testing.T) {
		tpl, calls := run(
			draftJSON("Hi {{1}}, flat 50% off just for you! ₹99", "see_offers"),
			draftJSON("Hi {{1}}, we'd love to see you again 🙌", "order_again"),
		)
		if calls != 2 {
			t.Errorf("calls = %d, want 2 (one retry after the price hit)", calls)
		}
		if !strings.Contains(tpl.Body, "love to see you again") {
			t.Errorf("body = %q, want the clean retry draft", tpl.Body)
		}
		if containsPrice(tpl.Header, tpl.Body, tpl.Footer) {
			t.Error("the retry draft must be price-free")
		}
	})

	t.Run("persistent price → code default, NO price ever persists", func(t *testing.T) {
		tpl, calls := run(
			draftJSON("Hi {{1}}, grab 50% off! ₹99 only", "see_offers"),
			draftJSON("Hi {{1}}, last chance — Rs. 199 deal!", "see_offers"),
		)
		if calls != 2 {
			t.Errorf("calls = %d, want 2 (retry once, then fall to the default)", calls)
		}
		if containsPrice(tpl.Header, tpl.Body, tpl.Footer) {
			t.Fatalf("a price survived to the persisted template: %q", tpl.Body)
		}
		if tpl.Body != brainDefaultFor("winback_whatsapp").body {
			t.Errorf("body = %q, want the code default", tpl.Body)
		}
		if err := marketing.ValidateTemplate(tpl); err != nil {
			t.Errorf("the fallback must be a valid template: %v", err)
		}
	})
}
