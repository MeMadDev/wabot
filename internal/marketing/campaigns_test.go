package marketing

import "testing"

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
