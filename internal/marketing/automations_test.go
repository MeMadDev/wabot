package marketing

import "testing"

func TestStatusToEvent(t *testing.T) {
	cases := map[string]string{
		"confirmed":        EventOrderConfirmed,
		"shipped":          EventOrderShipped,
		"out_for_delivery": EventOrderOutForDelivery,
		"delivered":        EventOrderDelivered,
		"cancelled":        EventOrderCancelled,
		"pending":          "",
		"packed":           "",
		"returned":         "",
	}
	for status, want := range cases {
		if got := StatusToEvent(status); got != want {
			t.Errorf("StatusToEvent(%q) = %q, want %q", status, got, want)
		}
	}
}

func TestResolveOrderVariables(t *testing.T) {
	o := OrderContext{CustomerName: "Priya", OrderNumber: "AB12CD", Amount: "₹1,799", Status: "shipped"}
	bindings := []VariableBinding{
		{Kind: BindCustomerName},
		{Kind: BindOrderNumber},
		{Kind: BindLiteral, Value: "today"},
		{Kind: BindAmount},
		{Kind: BindStatus},
	}
	got := ResolveOrderVariables(bindings, o)
	want := []string{"Priya", "AB12CD", "today", "₹1,799", "shipped"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("param %d = %q, want %q", i, got[i], want[i])
		}
	}
}
