package intel

import (
	"context"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/llm"
)

func TestCapabilityCatalogExcludesCrossSell(t *testing.T) {
	cat := capabilityCatalog()
	if !strings.Contains(cat, "winback_whatsapp") {
		t.Error("catalog should still list the real capabilities")
	}
	for _, id := range []string{"crosssell_whatsapp", "crosssell_website", "crosssell_reviews"} {
		if strings.Contains(cat, id) {
			t.Errorf("catalog must NOT expose the engine-only cap %s to agents", id)
		}
	}
}

func TestCrossSellLaneIsBilling(t *testing.T) {
	for _, id := range []string{"crosssell_whatsapp", "crosssell_website", "crosssell_reviews"} {
		if lane := Lane(id); lane != LaneBilling {
			t.Errorf("Lane(%s) = %q, want %q", id, lane, LaneBilling)
		}
		if !isCrossSell(id) {
			t.Errorf("isCrossSell(%s) = false, want true", id)
		}
	}
	// Real caps keep their lanes.
	if Lane("winback_whatsapp") != LaneCampaign || Lane("reply_enquiry") != LaneInbox {
		t.Error("real capability lanes must be unchanged")
	}
	// Hot-lead follow-up is a per-person inbox action, like the other care caps.
	if Lane("follow_up_hot_lead") != LaneInbox {
		t.Errorf("follow_up_hot_lead lane = %q, want %q", Lane("follow_up_hot_lead"), LaneInbox)
	}
	if !ValidCapability("follow_up_hot_lead") {
		t.Error("follow_up_hot_lead should be a valid capability")
	}
}

// crossSellLLM emits one cross-sell finding + one valid finding, so runAgent's rejection
// of engine-only caps can be proven (the cross-sell is dropped, the real one survives).
type crossSellLLM struct{}

func (crossSellLLM) Generate(context.Context, string, []llm.Message, string) (string, int, error) {
	return "", 0, nil
}
func (crossSellLLM) GenerateJSON(context.Context, string, []llm.Message, string) (string, int, error) {
	return `{"findings":[
	  {"capability_id":"crosssell_website","title":"sneaky pitch","impact":90,"confidence":90},
	  {"capability_id":"winback_whatsapp","title":"win them back","impact":60,"confidence":80}
	]}`, 0, nil
}

func TestRunAgentRejectsCrossSell(t *testing.T) {
	e := New(&stubStore{}, Models{Fast: crossSellLLM{}})
	got, err := e.runAgent(context.Background(), Agent{Slug: "sales", ModelTier: "fast"}, Snapshot{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].CapabilityID != "winback_whatsapp" {
		t.Fatalf("runAgent returned %+v, want only winback_whatsapp (cross-sell rejected)", got)
	}
}
