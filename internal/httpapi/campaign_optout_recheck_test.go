package httpapi

import (
	"context"
	"errors"
	"testing"

	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/whatsapp"
)

// stoppingCampaignStore is a campaign store that also answers the per-mode
// opt-out check, as PostgresStore does.
type stoppingCampaignStore struct {
	*fakeCampaignStore
	stopped map[string]bool
	err     error
	asked   []string // vertical asked per check
}

func (s *stoppingCampaignStore) OptedOutOfMode(_ context.Context, _, vertical, phone string) (bool, error) {
	s.asked = append(s.asked, vertical)
	return s.stopped[phone], s.err
}

// A STOP that lands while a broadcast is running is honoured per recipient,
// for the campaign's own mode; a failed check skips the recipient (fail closed).
func TestSendCampaignBatchRechecksOptOut(t *testing.T) {
	cs := &stoppingCampaignStore{fakeCampaignStore: newFakeCampaignStore(), stopped: map[string]bool{"B": true}}
	cs.campaigns["c1"] = &marketing.Campaign{ID: "c1", Status: marketing.CampaignSending}
	sender := &fakeCampaignSender{}
	camp := marketing.Campaign{ID: "c1", Vertical: "pet_shop"}
	if err := sendCampaignBatch(cs, sender, whatsapp.TemplateMessage{}, marketing.Template{}, "ws", "pnid", "tok",
		camp, contacts("A", "B", "C"), nil, false, nil, 0, nil); err != nil {
		t.Fatal(err)
	}
	if len(sender.sent) != 2 || sender.sent[0] != "A" || sender.sent[1] != "C" {
		t.Fatalf("sent %v, want [A C] (B stopped mid-send)", sender.sent)
	}
	for _, v := range cs.asked {
		if v != "pet_shop" {
			t.Fatalf("opt-out checked for mode %q, want the campaign's mode", v)
		}
	}
	if rows, _ := cs.ListCampaignSends("ws", "c1"); len(rows) != 2 {
		t.Fatalf("send rows = %d, want 2 (no row for the stopped recipient)", len(rows))
	}

	cs.err = errors.New("db down")
	sender2 := &fakeCampaignSender{}
	_ = sendCampaignBatch(cs, sender2, whatsapp.TemplateMessage{}, marketing.Template{}, "ws", "pnid", "tok",
		camp, contacts("D"), nil, false, nil, 0, nil)
	if len(sender2.sent) != 0 {
		t.Fatalf("sent %v with the opt-out check failing, want none", sender2.sent)
	}
}
