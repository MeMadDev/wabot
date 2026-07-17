package intel

import (
	"encoding/json"
	"sort"
	"strings"
	"testing"

	"github.com/memaddev/wabot/internal/products"
)

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// allCapabilityFindings is one finding per real (non-cross-sell) capability — the input
// to the executable gate.
func allCapabilityFindings() []Finding {
	ids := []string{
		"follow_up_hot_lead", "reply_enquiry", "address_complaint", "winback_whatsapp",
		"abandoned_cart_nudge", "launch_campaign", "recommend_upsell", "request_review", "restock_alert",
	}
	out := make([]Finding, 0, len(ids))
	for _, id := range ids {
		out = append(out, Finding{CapabilityID: id, Title: id})
	}
	return out
}

func keptSet(findings []Finding) []string {
	out := make([]string, 0, len(findings))
	for _, f := range findings {
		out = append(out, f.CapabilityID)
	}
	sort.Strings(out)
	return out
}

func TestGateExecutable(t *testing.T) {
	cases := []struct {
		name string
		live []string
		want []string // sorted capability ids that survive
	}{
		{
			name: "whatsapp only — reviews-dependent caps drop",
			live: []string{string(products.WhatsApp)},
			// address_complaint (reviews) + request_review (whatsapp+reviews) drop.
			want: []string{"abandoned_cart_nudge", "follow_up_hot_lead", "launch_campaign", "recommend_upsell", "reply_enquiry", "restock_alert", "winback_whatsapp"},
		},
		{
			name: "whatsapp + reviews — request_review + address_complaint pass",
			live: []string{string(products.WhatsApp), string(products.Reviews)},
			want: []string{"abandoned_cart_nudge", "address_complaint", "follow_up_hot_lead", "launch_campaign", "recommend_upsell", "reply_enquiry", "request_review", "restock_alert", "winback_whatsapp"},
		},
		{
			name: "nothing live — only the ungated restock_alert survives",
			live: nil,
			want: []string{"restock_alert"},
		},
		{
			name: "all pillars live (all_access) — everything passes",
			live: []string{string(products.WhatsApp), string(products.Website), string(products.Reviews), string(products.Instagram), string(products.Marketing)},
			want: []string{"abandoned_cart_nudge", "address_complaint", "follow_up_hot_lead", "launch_campaign", "recommend_upsell", "reply_enquiry", "request_review", "restock_alert", "winback_whatsapp"},
		},
		{
			name: "reviews live but no whatsapp — address_complaint passes, request_review drops (needs both)",
			live: []string{string(products.Reviews)},
			want: []string{"address_complaint", "restock_alert"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := keptSet(gateExecutable(allCapabilityFindings(), liveSet(Snapshot{LiveSKUs: c.live})))
			if strings.Join(got, ",") != strings.Join(c.want, ",") {
				t.Errorf("gateExecutable kept %v, want %v", got, c.want)
			}
		})
	}
}

func TestLiveOnLine(t *testing.T) {
	if got := liveOnLine([]string{string(products.WhatsApp), string(products.Website)}); got != "WhatsApp, Website" {
		t.Errorf("live_on = %q, want %q", got, "WhatsApp, Website")
	}
	// Empty ⇒ a plain sentinel so the agent knows the business is live nowhere.
	if got := liveOnLine(nil); !strings.Contains(got, "no channels") {
		t.Errorf("empty live_on = %q, want a 'no channels' sentinel", got)
	}
}

// TestScopeSnapshotLiveOnAndStrip proves scopeSnapshot sets the LLM-safe live_on line and
// that presentForLLM strips the raw entitlement map/list at every scope.
func TestScopeSnapshotLiveOnAndStrip(t *testing.T) {
	snap := Snapshot{
		LiveSKUs:     []string{string(products.WhatsApp)},
		Entitlements: map[string]string{"whatsapp": "active", "website": "test"},
	}
	for _, scope := range []string{"all", "customers", "orders,marketing"} {
		t.Run(scope, func(t *testing.T) {
			scoped := scopeSnapshot(scope, snap)
			if scoped.LiveOn != "WhatsApp" {
				t.Errorf("scope %q live_on = %q, want %q", scope, scoped.LiveOn, "WhatsApp")
			}
			js := mustJSON(t, presentForLLM(scoped))
			for _, leak := range []string{"live_skus", "entitlements"} {
				if strings.Contains(js, leak) {
					t.Errorf("presentForLLM leaked %q: %s", leak, js)
				}
			}
			if !strings.Contains(js, "live_on") {
				t.Errorf("presentForLLM dropped the derived live_on line: %s", js)
			}
		})
	}
}
