package intel

import (
	"context"
	"testing"

	"github.com/memaddev/wabot/internal/llm"
)

// paddedIDLLM returns model findings whose capability ids carry whitespace and
// mixed case, the shape that used to slip past every id-keyed map downstream.
type paddedIDLLM struct{}

func (paddedIDLLM) Generate(context.Context, string, []llm.Message, string) (string, int, error) {
	return "", 0, nil
}
func (paddedIDLLM) GenerateJSON(context.Context, string, []llm.Message, string) (string, int, error) {
	return `{"findings":[
	  {"capability_id":" launch_campaign ","title":"send an offer","impact":90,"confidence":90},
	  {"capability_id":" reply_enquiry ","title":"reply to them","impact":40,"confidence":80},
	  {"capability_id":"\tRestock_Alert\n","title":"restock","impact":50,"confidence":80}
	]}`, 0, nil
}

func TestRunAgentNormalisesCapabilityID(t *testing.T) {
	e := New(&stubStore{}, Models{Fast: paddedIDLLM{}})
	got, err := e.runAgent(context.Background(), Agent{Slug: "sales", ModelTier: "fast"}, Snapshot{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"launch_campaign", "reply_enquiry", "restock_alert"}
	if len(got) != len(want) {
		t.Fatalf("runAgent kept %d findings, want %d: %+v", len(got), len(want), got)
	}
	for i, f := range got {
		if f.CapabilityID != want[i] {
			t.Errorf("finding %d id = %q, want %q", i, f.CapabilityID, want[i])
		}
	}

	// A padded launch_campaign needs whatsapp live: with nothing live the gate drops it.
	gated := gateExecutable(got, map[string]bool{})
	for _, f := range gated {
		if f.CapabilityID == "launch_campaign" {
			t.Errorf("padded launch_campaign passed the gate with nothing live")
		}
	}

	// A padded reply_enquiry keeps its do_now floor through ranking and synthesis.
	recs := rankFindings("ws", got, nil)
	var reply *Recommendation
	for i := range recs {
		if recs[i].CapabilityID == "reply_enquiry" {
			reply = &recs[i]
		}
	}
	if reply == nil {
		t.Fatalf("reply_enquiry missing from ranked recs: %+v", recs)
	}
	if reply.Urgency != UrgencyDoNow {
		t.Errorf("padded reply_enquiry urgency = %q, want %q", reply.Urgency, UrgencyDoNow)
	}
	out := applySynthesis(recs, synthesisOutput{Actions: []synthesisAction{
		{CapabilityID: "reply_enquiry", Urgency: UrgencyThisWeek, Drop: true, Reason: "not needed"},
	}})
	var kept bool
	for _, r := range out {
		if r.CapabilityID == "reply_enquiry" {
			kept = true
			if r.Urgency != UrgencyDoNow {
				t.Errorf("synthesis de-tiered padded reply_enquiry to %q", r.Urgency)
			}
		}
	}
	if !kept {
		t.Errorf("synthesis dropped padded reply_enquiry, a tier-floor action")
	}
}

// The chief-of-staff reply's ids are normalised like the findings': a
// mixed-case Reply_Enquiry / Restock_Alert / padded Launch_Campaign in the model
// JSON is matched to its rec. Reply_Enquiry is a tier floor, so its effect is
// that the drop is refused, not that the urgency moves.
func TestSynthesizeNormalisesCapabilityID(t *testing.T) {
	e := New(&stubStore{}, Models{Fast: scriptLLM{}, Smart: scriptLLM{json: `{"summary":"ok","actions":[
	  {"capability_id":"Reply_Enquiry","urgency":"this_week","drop":true,"reason":"dup"},
	  {"capability_id":"Restock_Alert","drop":true,"reason":"same as the campaign"},
	  {"capability_id":" Launch_Campaign\n","urgency":"do_now"}
	]}`}})
	recs := recsOf("reply_enquiry", "restock_alert", "launch_campaign", "winback_whatsapp")
	_, got := e.synthesize(context.Background(), Snapshot{CustomersTotal: 3}, nil, recs)
	if r, ok := byCapability(got, "reply_enquiry"); !ok || r.Urgency != UrgencyDoNow {
		t.Errorf("Reply_Enquiry: %+v kept=%v, want kept at do_now", r, ok)
	}
	if _, ok := byCapability(got, "restock_alert"); ok {
		t.Error("Restock_Alert drop was not honoured")
	}
	if l, _ := byCapability(got, "launch_campaign"); l.Urgency != UrgencyDoNow {
		t.Errorf("Launch_Campaign urgency = %q, want do_now from the reply", l.Urgency)
	}
	if w, _ := byCapability(got, "winback_whatsapp"); w.Urgency != UrgencyThisWeek {
		t.Errorf("unnamed rec moved to %q", w.Urgency)
	}
}
