package bot

import "testing"

func testBot() *Bot {
	return &Bot{
		Name: "test",
		Templates: []Template{
			{Name: "greeting", Trigger: TriggerKeyword, Pattern: "hello", Response: "hi!", Priority: 10},
			{Name: "exact-menu", Trigger: TriggerExact, Pattern: "menu", Response: "the menu", Priority: 5},
			{Name: "order-regex", Trigger: TriggerRegex, Pattern: `(?i)order\s+#\d+`, Response: "checking order", Priority: 1},
		},
	}
}

func TestMatchTemplate(t *testing.T) {
	b := testBot()
	cases := []struct {
		in       string
		wantName string // "" means no match
	}{
		{"Hello there", "greeting"},
		{"hello", "greeting"},
		{"this is hellothere", ""}, // not a whole word
		{"menu", "exact-menu"},
		{"the menu please", ""}, // exact requires full match
		{"my order #123 status", "order-regex"},
		{"random question", ""},
	}
	for _, c := range cases {
		got, ok := b.MatchTemplate(c.in)
		if c.wantName == "" {
			if ok {
				t.Errorf("MatchTemplate(%q) matched %q, want no match", c.in, got.Name)
			}
			continue
		}
		if !ok || got.Name != c.wantName {
			t.Errorf("MatchTemplate(%q) = (%v, %v), want %q", c.in, got, ok, c.wantName)
		}
	}
}

func TestPriorityWins(t *testing.T) {
	b := &Bot{Templates: []Template{
		{Name: "low", Trigger: TriggerKeyword, Pattern: "help", Response: "low", Priority: 1},
		{Name: "high", Trigger: TriggerKeyword, Pattern: "help", Response: "high", Priority: 9},
	}}
	got, ok := b.MatchTemplate("i need help")
	if !ok || got.Name != "high" {
		t.Errorf("got (%v, %v), want high", got, ok)
	}
}
