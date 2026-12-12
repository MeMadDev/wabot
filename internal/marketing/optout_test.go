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
		{"cancel", false}, // an order or a booking, not an opt-out (QA round 6)
		{"Cancel", false},
		{"stop sending", true},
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
		// Round 4 phrases (typed and tapped alike); "not interested" is the founder's call.
		{"Stop offers", true},
		{"stop sending offers", true},
		{"Stop Messages", true},
		{"unsubscribe me", true},
		{"stop karo", true},
		{"बंद करो", true},
		{"नहीं चाहिए", false}, // a decline: opts out only after a promotion (IsDeclineKeyword)
		{"nahi chahiye", false},
		{"not interested", false},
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

func TestIsDeclineKeyword(t *testing.T) {
	for in, want := range map[string]bool{
		"nahi chahiye": true, "Nahi Chahiye": true, "nahin chahiye": true, "नहीं चाहिए": true, "नही चाहिए": true,
		"stop": false, "nahi chahiye ye wala": false, "mujhe nahi chahiye tha par": false, "": false,
	} {
		if got := IsDeclineKeyword(in); got != want {
			t.Errorf("IsDeclineKeyword(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestIsTemplateStopButton(t *testing.T) {
	for in, want := range map[string]bool{
		"Stop promotions": true, "STOP_PROMOTIONS": true, "stop-promotions": true, "STOP": true,
		"Unsubscribe": true, "opt out": true, "band karo": true, "Nahi chahiye": true,
		"stop offers": true, "Stop sending offers": true, "STOP MESSAGES": true, "unsubscribe me": true,
		"Stop karo": true, "बंद करो": true, "नहीं चाहिए": true, "Stop sending": true, "Not interested": false,
		"Cancel": false, "CANCEL": false, "Shop now": false, "Stop reminders": false, "": false,
	} {
		if got := IsTemplateStopButton(in); got != want {
			t.Errorf("IsTemplateStopButton(%q) = %v, want %v", in, got, want)
		}
	}
}
