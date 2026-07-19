package intel

import (
	"context"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/llm"
)

// scriptLLM returns canned Generate / GenerateJSON output (no network).
type scriptLLM struct {
	gen  string
	json string
}

func (s scriptLLM) Generate(ctx context.Context, sys string, h []llm.Message, u string) (string, int, error) {
	return s.gen, 0, nil
}
func (s scriptLLM) GenerateJSON(ctx context.Context, sys string, h []llm.Message, u string) (string, int, error) {
	return s.json, 0, nil
}

// capturingLLM records the user payload of the GenerateJSON call so a test can assert
// what actually reached the model.
type capturingLLM struct {
	json     string
	lastUser string
}

func (c *capturingLLM) Generate(ctx context.Context, sys string, h []llm.Message, u string) (string, int, error) {
	return "", 0, nil
}
func (c *capturingLLM) GenerateJSON(ctx context.Context, sys string, h []llm.Message, u string) (string, int, error) {
	c.lastUser = u
	return c.json, 0, nil
}

// recsOf builds ranked recs with checkpoint (a)'s deterministic default tiers.
func recsOf(caps ...string) []Recommendation {
	out := make([]Recommendation, 0, len(caps))
	for _, c := range caps {
		out = append(out, Recommendation{CapabilityID: c, Title: c, Urgency: defaultUrgency(c)})
	}
	return out
}

func byCapability(recs []Recommendation, id string) (Recommendation, bool) {
	for _, r := range recs {
		if r.CapabilityID == id {
			return r, true
		}
	}
	return Recommendation{}, false
}

func TestApplySynthesisUnknownRefIgnored(t *testing.T) {
	recs := recsOf("winback_whatsapp")
	out := synthesisOutput{Actions: []synthesisAction{
		{CapabilityID: "does_not_exist", Drop: true, Reason: "model hallucinated this id", Urgency: UrgencyDoNow},
	}}
	got := applySynthesis(recs, out)
	if len(got) != 1 {
		t.Fatalf("unknown-ref action must not drop a real rec; got %d recs", len(got))
	}
	if got[0].Urgency != UrgencyThisWeek {
		t.Errorf("rec the model never named should keep its default tier, got %q", got[0].Urgency)
	}
}

func TestApplySynthesisTierFloorHolds(t *testing.T) {
	// The model tries to drop AND downgrade all three customer-service capabilities.
	recs := recsOf("follow_up_hot_lead", "reply_enquiry", "address_complaint", "winback_whatsapp")
	out := synthesisOutput{Actions: []synthesisAction{
		{CapabilityID: "follow_up_hot_lead", Drop: true, Reason: "wants it gone", Urgency: UrgencyThisWeek},
		{CapabilityID: "reply_enquiry", Drop: true, Reason: "wants it gone", Urgency: UrgencyThisWeek},
		{CapabilityID: "address_complaint", Drop: true, Reason: "wants it gone", Urgency: UrgencyToday},
	}}
	got := applySynthesis(recs, out)
	for _, id := range []string{"follow_up_hot_lead", "reply_enquiry", "address_complaint"} {
		r, ok := byCapability(got, id)
		if !ok {
			t.Fatalf("%s must never be dropped (tier floor)", id)
		}
		if r.Urgency != UrgencyDoNow {
			t.Errorf("%s must stay do_now (tier floor), got %q", id, r.Urgency)
		}
	}
}

func TestApplySynthesisDropCap(t *testing.T) {
	// 4 non-floor recs ⇒ at most 2 (half) may be dropped, even if the model drops all.
	recs := recsOf("winback_whatsapp", "launch_campaign", "recommend_upsell", "request_review")
	out := synthesisOutput{Actions: []synthesisAction{
		{CapabilityID: "winback_whatsapp", Drop: true, Reason: "dup"},
		{CapabilityID: "launch_campaign", Drop: true, Reason: "dup"},
		{CapabilityID: "recommend_upsell", Drop: true, Reason: "dup"},
		{CapabilityID: "request_review", Drop: true, Reason: "dup"},
	}}
	got := applySynthesis(recs, out)
	if len(got) != 2 {
		t.Fatalf("drop cap: at most half (2) may be dropped, so 2 must survive; got %d", len(got))
	}
}

func TestApplySynthesisDropNeedsReason(t *testing.T) {
	recs := recsOf("winback_whatsapp", "launch_campaign")
	out := synthesisOutput{Actions: []synthesisAction{
		{CapabilityID: "winback_whatsapp", Drop: true, Reason: ""},   // no reason → ignored
		{CapabilityID: "launch_campaign", Drop: true, Reason: "   "}, // whitespace → ignored
	}}
	got := applySynthesis(recs, out)
	if len(got) != 2 {
		t.Fatalf("a drop without a non-empty reason must be rejected; got %d recs", len(got))
	}
}

func TestApplySynthesisUrgencyOverride(t *testing.T) {
	recs := recsOf("winback_whatsapp")
	// Valid tier is applied; an invalid tier is ignored (keeps the default).
	if got := applySynthesis(recs, synthesisOutput{Actions: []synthesisAction{
		{CapabilityID: "winback_whatsapp", Urgency: UrgencyDoNow},
	}}); got[0].Urgency != UrgencyDoNow {
		t.Errorf("valid urgency override not applied, got %q", got[0].Urgency)
	}
	if got := applySynthesis(recs, synthesisOutput{Actions: []synthesisAction{
		{CapabilityID: "winback_whatsapp", Urgency: "whenever"},
	}}); got[0].Urgency != UrgencyThisWeek {
		t.Errorf("invalid urgency must be ignored (keep default), got %q", got[0].Urgency)
	}
}

func TestSynthesizeGarbageJSONFallback(t *testing.T) {
	// Smart returns garbage ⇒ parse fails ⇒ full deterministic fallback: default tiers
	// kept + the fast-model summary.
	e := New(&stubStore{}, Models{
		Fast:  scriptLLM{gen: "You made good sales this week."},
		Smart: scriptLLM{json: "not-json {{{"},
	})
	recs := recsOf("winback_whatsapp", "reply_enquiry")
	summary, got := e.synthesize(context.Background(), Snapshot{CustomersTotal: 5}, nil, recs)
	if summary != "You made good sales this week." {
		t.Errorf("garbage synthesis should fall back to the fast one-liner, got %q", summary)
	}
	if len(got) != 2 {
		t.Fatalf("fallback must keep all recs, got %d", len(got))
	}
	if w, _ := byCapability(got, "winback_whatsapp"); w.Urgency != UrgencyThisWeek {
		t.Errorf("fallback must keep default tiers, got %q", w.Urgency)
	}
	if r, _ := byCapability(got, "reply_enquiry"); r.Urgency != UrgencyDoNow {
		t.Errorf("reply_enquiry default is do_now, got %q", r.Urgency)
	}
}

func TestSynthesizeEmptyJSONDeterministicOneLiner(t *testing.T) {
	// Empty JSON parses but yields no summary/actions; with the fast model also empty,
	// the summary degrades to the fixed deterministic one-liner and tiers stay default.
	e := New(&stubStore{}, Models{
		Fast:  scriptLLM{gen: ""},
		Smart: scriptLLM{json: "{}"},
	})
	recs := recsOf("winback_whatsapp")
	summary, got := e.synthesize(context.Background(), Snapshot{CustomersTotal: 7}, nil, recs)
	if !strings.Contains(summary, "act on today") {
		t.Errorf("empty JSON + no fast model should give the deterministic one-liner, got %q", summary)
	}
	if got[0].Urgency != UrgencyThisWeek {
		t.Errorf("tiers must stay at their defaults, got %q", got[0].Urgency)
	}
}

func TestSynthesisPayloadRetainsLastCampaign(t *testing.T) {
	cap := &capturingLLM{json: `{"summary":"ok","actions":[]}`}
	e := New(&stubStore{}, Models{Fast: scriptLLM{}, Smart: cap})
	snap := Snapshot{
		CustomersTotal:  5,
		LastCampaign:    &CampaignBrief{Name: "Diwali Promo", Sent: 40, Replied: 9, Leads: 6, Orders: 3},
		TopProducts7d:   []ProductBrief{{Name: "Silk Saree", Qty: 2, RevenuePaise: 300000}},
		AtRiskCustomers: []CustomerBrief{{Name: "Asha", SpentPaise: 100000}},
	}
	e.synthesize(context.Background(), snap, nil, recsOf("winback_whatsapp"))

	// last_campaign is KEPT so the owner summary can cite the outcome ("34 leads, 6 orders").
	if !strings.Contains(cap.lastUser, "last_campaign") {
		t.Fatalf("synthesis payload must retain last_campaign; got %s", cap.lastUser)
	}
	for _, want := range []string{"Diwali Promo", `"replied":9`, `"leads":6`, `"orders":3`} {
		if !strings.Contains(cap.lastUser, want) {
			t.Errorf("last_campaign payload missing %q; got %s", want, cap.lastUser)
		}
	}
	// The big lists stay stripped (the D2 token trim held).
	for _, gone := range []string{"top_products_7d", "at_risk_customers"} {
		if strings.Contains(cap.lastUser, gone) {
			t.Errorf("%s should be stripped from the lean synthesis payload; got %s", gone, cap.lastUser)
		}
	}
}

func TestSynthesizeHappyPath(t *testing.T) {
	// A well-formed chief-of-staff response: sets the summary, overrides a tier, and
	// drops one dup (with a reason) — all honored within the cage.
	e := New(&stubStore{}, Models{
		Fast: scriptLLM{gen: "fallback should not be used"},
		Smart: scriptLLM{json: `{"summary":"₹4,200 is waiting in unpaid orders. Remind those buyers today.",
		 "actions":[
		   {"capability_id":"reply_enquiry","urgency":"today","drop":true,"reason":"ignored by the floor"},
		   {"capability_id":"abandoned_cart_nudge","urgency":"do_now","drop":false,"reason":""},
		   {"capability_id":"launch_campaign","urgency":"this_week","drop":true,"reason":"someone is unhappy, hold the promo"}
		 ]}`},
	})
	recs := recsOf("reply_enquiry", "abandoned_cart_nudge", "launch_campaign")
	summary, got := e.synthesize(context.Background(), Snapshot{}, nil, recs)
	if !strings.Contains(summary, "₹4,200") {
		t.Errorf("summary from the smart pass should be used, got %q", summary)
	}
	// reply_enquiry: floor pins do_now and blocks the drop.
	if r, ok := byCapability(got, "reply_enquiry"); !ok || r.Urgency != UrgencyDoNow {
		t.Errorf("reply_enquiry must stay (do_now); got %+v ok=%v", r, ok)
	}
	// abandoned_cart_nudge: urgency overridden do_now.
	if r, ok := byCapability(got, "abandoned_cart_nudge"); !ok || r.Urgency != UrgencyDoNow {
		t.Errorf("abandoned_cart_nudge urgency override to do_now failed; got %+v ok=%v", r, ok)
	}
	// launch_campaign: dropped with a valid reason (1 of 3 recs, within the ≤half cap? maxDrops=1).
	if _, ok := byCapability(got, "launch_campaign"); ok {
		t.Error("launch_campaign should be dropped (valid reason, within cap)")
	}
}
