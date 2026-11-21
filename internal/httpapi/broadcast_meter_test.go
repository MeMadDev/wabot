package httpapi

import (
	"errors"
	"testing"

	"github.com/memaddev/wabot/internal/bot"
	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/whatsapp"
)

// stubMeter allows `left` more messages, then refuses.
type stubMeter struct{ left, counted int }

func (m *stubMeter) allow() error {
	if m.left <= 0 {
		return bot.ErrMessageLimitReached
	}
	return nil
}
func (m *stubMeter) sent() { m.left--; m.counted++ }

// Running out mid-broadcast stops before the next contact (no send row), counts
// only what went out, and returns the reason so the run is left resumable.
func TestSendCampaignBatch_StopsAtAllowance(t *testing.T) {
	cs := newFakeCampaignStore()
	cs.campaigns["c1"] = &marketing.Campaign{ID: "c1", Status: marketing.CampaignSending}
	sender := &fakeCampaignSender{}
	meter := &stubMeter{left: 2}
	err := sendCampaignBatch(cs, sender, whatsapp.TemplateMessage{}, marketing.Template{}, "ws", "pnid", "tok",
		marketing.Campaign{ID: "c1"}, contacts("A", "B", "C", "D"), nil, false, nil, 0, meter)
	if !errors.Is(err, bot.ErrMessageLimitReached) {
		t.Fatalf("want ErrMessageLimitReached, got %v", err)
	}
	if len(sender.sent) != 2 || meter.counted != 2 {
		t.Fatalf("sent %v, counted %d — want 2/2", sender.sent, meter.counted)
	}
	rows, _ := cs.ListCampaignSends("ws", "c1")
	if len(rows) != 2 {
		t.Fatalf("send rows = %d, want 2 (C, D untouched so Resume reaches them)", len(rows))
	}
	// Resume after a pack: only C and D go out.
	meter.left = 10
	sender2 := &fakeCampaignSender{}
	if err := sendCampaignBatch(cs, sender2, whatsapp.TemplateMessage{}, marketing.Template{}, "ws", "pnid", "tok",
		marketing.Campaign{ID: "c1"}, contacts("A", "B", "C", "D"), marketing.DonePhones(rows), false, nil, 0, meter); err != nil {
		t.Fatal(err)
	}
	if len(sender2.sent) != 2 || sender2.sent[0] != "C" || sender2.sent[1] != "D" {
		t.Fatalf("resume sent %v, want [C D]", sender2.sent)
	}
}
