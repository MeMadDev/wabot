package marketing

import "testing"

func TestIsStopKeyword(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		// English, exact whole-message matches (case/whitespace insensitive).
		{"stop", true},
		{"STOP", true},
		{"  Stop  ", true},
		{"unsubscribe", true},
		{"cancel", true},
		{"opt out", true},
		{"opt   out", true}, // collapsed internal whitespace
		{"optout", true},
		{"remove me", true},
		// Hindi / Hinglish.
		{"band karo", true},
		{"BAND KARO", true},
		{"band", true},
		{"hatao", true},
		{"mujhe hatao", true},
		{"rok do", true},
		{"mat bhejo", true},
		{"message mat bhejo", true},
		{"unsubscribe karo", true},
		{"nahi chahiye", true},
		// Negatives: substring must NOT match (the core safety property).
		{"please don't stop the order", false},
		{"can you cancel my order #12?", false},
		{"do not unsubscribe me from updates", false},
		{"stop it there is a problem", false},
		{"band practice tomorrow", false}, // "band" as a substring word run
		{"", false},
		{"hi", false},
		{"what's the price?", false},
	}
	for _, c := range cases {
		if got := IsStopKeyword(c.in); got != c.want {
			t.Errorf("IsStopKeyword(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestIsStartKeyword(t *testing.T) {
	for in, want := range map[string]bool{
		"start": true, " START ": true, "subscribe": true, "unstop": true, "opt  in": true,
		"optin": true, "shuru karo": true, "Chalu Karo": true,
		"start my order": false, "can I subscribe to offers?": false, "stop": false, "": false,
	} {
		if got := IsStartKeyword(in); got != want {
			t.Errorf("IsStartKeyword(%q) = %v, want %v", in, got, want)
		}
		if IsStartKeyword(in) && IsStopKeyword(in) {
			t.Errorf("%q is both a STOP and a START keyword", in)
		}
	}
}
