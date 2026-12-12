package bot

import "testing"

// The holding reply follows the shared detector; unknown is English.
func TestHonestCheckReplyFor(t *testing.T) {
	cases := map[string]string{
		"2":                                  honestCheckReply,
		"Abhi here, do you have puppy food?": honestCheckReply,
		"Shop kitne baje khulta hai?":        honestCheckReplyHinglish,
		"क्या पार्किंग है?": honestCheckReplyHindi,
	}
	for in, want := range cases {
		if got := honestCheckReplyFor(in); got != want {
			t.Errorf("honestCheckReplyFor(%q) = %q, want %q", in, got, want)
		}
	}
}
