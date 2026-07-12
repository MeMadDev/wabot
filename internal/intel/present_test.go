package intel

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestPresentForLLMIsPaiseFree is the D4 guard: the money the LLM sees is integer
// RUPEES under *_rupees names, and NO _paise key ever reaches the model (so the ₹
// figure it writes equals the number it read — no fragile ÷100).
func TestPresentForLLMIsPaiseFree(t *testing.T) {
	s := fullSnapshot()
	b, err := json.Marshal(presentForLLM(s))
	if err != nil {
		t.Fatal(err)
	}
	if js := string(b); strings.Contains(js, "_paise") {
		t.Fatalf("LLM payload leaks paise keys:\n%s", js)
	}

	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}

	// Money values are the rupee magnitude (paise ÷ 100), under *_rupees names.
	wantRupees := map[string]int64{
		"revenue_7d_rupees":      s.Revenue7dPaise / 100,      // 1
		"revenue_prev7d_rupees":  s.RevenuePrev7dPaise / 100,  // 2
		"revenue_30d_rupees":     s.Revenue30dPaise / 100,     // 3
		"abandoned_value_rupees": s.AbandonedValuePaise / 100, // 42
		"aov_30d_rupees":         s.AOV30dPaise / 100,         // 1
	}
	for k, want := range wantRupees {
		got, ok := m[k]
		if !ok {
			t.Errorf("missing %s in the LLM payload", k)
			continue
		}
		if int64(got.(float64)) != want {
			t.Errorf("%s = %v, want %d (paise ÷ 100)", k, got, want)
		}
	}
	// The paise-named scalar keys are gone.
	for _, gone := range []string{"revenue_7d_paise", "abandoned_value_paise", "aov_30d_paise"} {
		if _, ok := m[gone]; ok {
			t.Errorf("paise key %s must not be present", gone)
		}
	}

	// Nested lists convert too: ProductBrief.revenue_paise → revenue_rupees.
	tp, ok := m["top_products_7d"].([]any)
	if !ok || len(tp) == 0 {
		t.Fatal("top_products_7d missing from the payload")
	}
	first := tp[0].(map[string]any)
	if _, bad := first["revenue_paise"]; bad {
		t.Error("nested product still carries revenue_paise")
	}
	if int64(first["revenue_rupees"].(float64)) != s.TopProducts7d[0].RevenuePaise/100 {
		t.Errorf("nested product revenue_rupees = %v, want %d", first["revenue_rupees"], s.TopProducts7d[0].RevenuePaise/100)
	}
}
