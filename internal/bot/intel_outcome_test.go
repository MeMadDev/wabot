package bot

import "testing"

// TestOutcomeSummaryFormat covers the pre-formatted campaign-memory line (offline, no DB):
// the full engagement clauses, each dropped when zero, money as a rupees string (never
// paise), and "" when nothing was sent.
func TestOutcomeSummaryFormat(t *testing.T) {
	cases := []struct {
		name                           string
		sent, replied, leads, returned int
		revenuePaise                   int64
		want                           string
	}{
		{"nothing sent", 0, 9, 6, 3, 240000, ""},
		{"full line", 42, 9, 6, 3, 240000, "sent to 42, 9 replied, 6 leads, 3 came back · ₹2,400"},
		{"sent only", 42, 0, 0, 0, 0, "sent to 42"},
		{"replies, no leads/returns/revenue", 42, 9, 0, 0, 0, "sent to 42, 9 replied"},
		{"revenue, no engagement", 42, 0, 0, 0, 240000, "sent to 42 · ₹2,400"},
		{"leads and returns, no revenue", 30, 0, 4, 2, 0, "sent to 30, 4 leads, 2 came back"},
	}
	for _, c := range cases {
		if got := outcomeSummary(c.sent, c.replied, c.leads, c.returned, c.revenuePaise); got != c.want {
			t.Errorf("%s: outcomeSummary = %q, want %q", c.name, got, c.want)
		}
	}
}
