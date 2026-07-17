package marketing

import "testing"

func TestResolveVariables(t *testing.T) {
	c := Contact{Name: "Priya", Phone: "919876543210", Attributes: map[string]string{"order_id": "A100"}}
	bindings := []VariableBinding{
		{Kind: BindName},
		{Kind: BindAttribute, Value: "order_id"},
		{Kind: BindLiteral, Value: "20%"},
		{Kind: BindPhone},
	}
	got := ResolveVariables(bindings, c)
	want := []string{"Priya", "A100", "20%", "919876543210"}
	if len(got) != len(want) {
		t.Fatalf("len = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("param %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestResolveVariables_MissingAttribute(t *testing.T) {
	c := Contact{Name: "Ravi", Attributes: map[string]string{}}
	got := ResolveVariables([]VariableBinding{{Kind: BindAttribute, Value: "missing"}}, c)
	if len(got) != 1 || got[0] != "" {
		t.Errorf("missing attribute should resolve empty, got %q", got)
	}
}

func TestHasEmptyParam(t *testing.T) {
	if !HasEmptyParam([]string{"a", "", "c"}) {
		t.Error("expected true when a param is empty")
	}
	if HasEmptyParam([]string{"a", "b"}) {
		t.Error("expected false when all params are filled")
	}
	if HasEmptyParam(nil) {
		t.Error("no params = nothing empty")
	}
}

func TestDonePhones(t *testing.T) {
	sends := []CampaignSend{
		{Phone: "9111", Status: SendSent},
		{Phone: "9222", Status: SendDelivered},
		{Phone: "9333", Status: SendRead},
		{Phone: "9444", Status: SendFailed},
		{Phone: "9555", Status: SendQueued},
	}
	done := DonePhones(sends)
	for _, reached := range []string{"9111", "9222", "9333"} {
		if !done[reached] {
			t.Errorf("phone %s reached a good terminal state — should be in the skip set", reached)
		}
	}
	for _, retry := range []string{"9444", "9555"} {
		if done[retry] {
			t.Errorf("phone %s failed/queued — must be re-attempted, not skipped", retry)
		}
	}
	if got := len(done); got != 3 {
		t.Errorf("skip set size = %d, want 3", got)
	}
	if DonePhones(nil) == nil {
		t.Error("DonePhones(nil) should return an empty (non-nil) set")
	}
}
