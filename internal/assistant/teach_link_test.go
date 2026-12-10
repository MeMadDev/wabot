package assistant

import "testing"

func TestTeachPageLinkAllowed(t *testing.T) {
	if !LinkAllowed("/bots/b1/teach", "b1", false) {
		t.Error("Meera must be able to link the Teach-your-bot page")
	}
	if LinkAllowed("/bots/other/teach", "b1", false) {
		t.Error("another bot's teach page must not be linkable")
	}
}
