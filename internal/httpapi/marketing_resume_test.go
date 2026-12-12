package httpapi

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/memaddev/wabot/internal/marketing"
	"github.com/memaddev/wabot/internal/outbound"
	"github.com/memaddev/wabot/internal/whatsapp"
)

// fakeCampaignSender records every SendTemplate (paid template) and SendAs (free-form
// mirror) call and can be told to fail either transport for a specific phone, so the
// worker's transport selection + outcome recording can be exercised offline.
type fakeCampaignSender struct {
	mu           sync.Mutex
	sent         []string        // phones the template was actually sent to (in order)
	freeform     []string        // phones a free-form mirror was sent to (in order)
	fail         map[string]bool // phones whose template send should error
	failFreeform map[string]bool // phones whose free-form send should error
	nextN        int
}

var _ campaignSender = (*fakeCampaignSender)(nil)

func (f *fakeCampaignSender) SendTemplate(_ context.Context, _, _, to string, _ whatsapp.TemplateMessage) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail[to] {
		return "", fmt.Errorf("meta rejected %s", to)
	}
	f.sent = append(f.sent, to)
	f.nextN++
	return fmt.Sprintf("wamid.%d", f.nextN), nil
}

func (f *fakeCampaignSender) SendAs(_ context.Context, _, _, to string, _ outbound.Message) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failFreeform[to] {
		return "", fmt.Errorf("free-form rejected %s", to)
	}
	f.freeform = append(f.freeform, to)
	f.nextN++
	return fmt.Sprintf("wamid.ff.%d", f.nextN), nil
}

// fakeCampaignStore is an in-memory marketing.CampaignStore for worker + reconcile
// tests. Only the methods the broadcast worker and resume path touch are meaningful;
// the rest satisfy the interface with zero values.
type fakeCampaignStore struct {
	campaigns map[string]*marketing.Campaign
	sends     []marketing.CampaignSend
	nextID    int
	// Attribution counts served by CampaignAttributionCounts (analytics tests);
	// attribCalls proves the authz gate stops a foreign request before the counts.
	replied, leads int
	attribCalls    int
	// optedIn is the audience ListOptedInContacts returns; inWindow is the preset
	// free-form window served by InWindowPhones (Smart Send send-preview tests).
	optedIn  []marketing.Contact
	inWindow map[string]bool
	// lastFilter records the AudienceFilter the last ListOptedInContacts call received,
	// so a test can prove the campaign's audience (tags/segment) reaches the store.
	lastFilter marketing.AudienceFilter
}

func newFakeCampaignStore() *fakeCampaignStore {
	return &fakeCampaignStore{campaigns: map[string]*marketing.Campaign{}}
}

var _ marketing.CampaignStore = (*fakeCampaignStore)(nil)

func (f *fakeCampaignStore) seedSend(campaignID, phone, status string) {
	f.seedSendT(campaignID, phone, status, marketing.TransportTemplate)
}

// seedSendT seeds a send row with an explicit transport (savings-count tests).
func (f *fakeCampaignStore) seedSendT(campaignID, phone, status, transport string) {
	f.nextID++
	f.sends = append(f.sends, marketing.CampaignSend{
		ID: fmt.Sprintf("s%d", f.nextID), CampaignID: campaignID, Phone: phone, Status: status, Transport: transport,
	})
}

func (f *fakeCampaignStore) CreateCampaignSend(s marketing.CampaignSend) (marketing.CampaignSend, error) {
	f.nextID++
	s.ID = fmt.Sprintf("s%d", f.nextID)
	if s.Status == "" {
		s.Status = marketing.SendQueued
	}
	f.sends = append(f.sends, s)
	return s, nil
}

// SetCampaignSendResult mirrors the Postgres semantics: the row takes the
// outcome and the phone's earlier skipped row in the campaign is deleted.
func (f *fakeCampaignStore) SetCampaignSendResult(sendID, wamid, status, reason, transport string) error {
	for i := range f.sends {
		if f.sends[i].ID == sendID {
			f.sends[i].Status = status
			f.sends[i].WAMessageID = wamid
			f.sends[i].ErrorReason = reason
			f.sends[i].Transport = transport
			cur := f.sends[i]
			f.dropSkips(func(s marketing.CampaignSend) bool {
				return s.ID != cur.ID && s.CampaignID == cur.CampaignID && s.Phone == cur.Phone
			})
			return nil
		}
	}
	return fmt.Errorf("send %s not found", sendID)
}

// DropStaleCampaignSkips mirrors the Postgres DELETE.
func (f *fakeCampaignStore) DropStaleCampaignSkips(_, campaignID string, keep []string) error {
	in := map[string]bool{}
	for _, p := range keep {
		in[p] = true
	}
	f.dropSkips(func(s marketing.CampaignSend) bool { return s.CampaignID == campaignID && !in[s.Phone] })
	return nil
}

func (f *fakeCampaignStore) dropSkips(match func(marketing.CampaignSend) bool) {
	kept := f.sends[:0]
	for _, s := range f.sends {
		if s.Status == marketing.SendSkipped && match(s) {
			continue
		}
		kept = append(kept, s)
	}
	f.sends = kept
}

// CampaignFreeformDelivered mirrors the Postgres semantics: transport='freeform' AND
// status delivered|read.
func (f *fakeCampaignStore) CampaignFreeformDelivered(campaignID string) (int, error) {
	n := 0
	for _, s := range f.sends {
		if s.CampaignID == campaignID && s.Transport == marketing.TransportFreeform &&
			(s.Status == marketing.SendDelivered || s.Status == marketing.SendRead) {
			n++
		}
	}
	return n, nil
}

func (f *fakeCampaignStore) ListCampaignSends(_, campaignID string) ([]marketing.CampaignSend, error) {
	var out []marketing.CampaignSend
	for _, s := range f.sends {
		if s.CampaignID == campaignID {
			out = append(out, s)
		}
	}
	return out, nil
}

func (f *fakeCampaignStore) SetMarketingCampaignStatus(_, id, status string) error {
	if c, ok := f.campaigns[id]; ok {
		c.Status = status
	}
	return nil
}

// TryMarkCampaignSending mirrors the Postgres conditional UPDATE: it flips a campaign
// to 'sending' and records total only when its current status is in allowedFrom,
// returning whether it moved. A second caller finds the status already 'sending'
// (not in allowedFrom) and loses — the offline stand-in for the atomic row claim.
func (f *fakeCampaignStore) TryMarkCampaignSending(_, id string, allowedFrom []string, total int) (bool, error) {
	c, ok := f.campaigns[id]
	if !ok {
		return false, nil
	}
	for _, from := range allowedFrom {
		if c.Status == from {
			c.Status = marketing.CampaignSending
			c.TotalCount = total
			return true, nil
		}
	}
	return false, nil
}

// ReconcileStuckCampaigns mirrors the Postgres UPDATE: every 'sending' campaign moves
// to 'partial'. Returns the count moved.
func (f *fakeCampaignStore) ReconcileStuckCampaigns() (int, error) {
	n := 0
	for _, c := range f.campaigns {
		if c.Status == marketing.CampaignSending {
			c.Status = marketing.CampaignPartial
			n++
		}
	}
	return n, nil
}

// Unused-by-tests interface methods.
func (f *fakeCampaignStore) ListMarketingCampaigns(string, string) ([]marketing.Campaign, error) {
	return nil, nil
}
func (f *fakeCampaignStore) GetMarketingCampaign(wsID, _, id string) (marketing.Campaign, error) {
	// Workspace-aware like the real store: a campaign seeded with a WorkspaceID is
	// invisible from any other workspace (a workspace-less seed stays reachable for
	// the older worker tests).
	if c, ok := f.campaigns[id]; ok && (c.WorkspaceID == "" || c.WorkspaceID == wsID) {
		return *c, nil
	}
	return marketing.Campaign{}, fmt.Errorf("campaign not found")
}
func (f *fakeCampaignStore) CreateMarketingCampaign(_, _ string, c marketing.Campaign) (marketing.Campaign, error) {
	return c, nil
}
func (f *fakeCampaignStore) ListOptedInContacts(_, _ string, filter marketing.AudienceFilter) ([]marketing.Contact, error) {
	f.lastFilter = filter
	return f.optedIn, nil
}

// InWindowPhones (marketing.WindowStore) returns the preset in-window subset.
func (f *fakeCampaignStore) InWindowPhones(_, _ string, phones []string) (map[string]bool, error) {
	out := make(map[string]bool)
	for _, p := range phones {
		if f.inWindow[p] {
			out[p] = true
		}
	}
	return out, nil
}
func (f *fakeCampaignStore) UpdateCampaignSendByWAMID(string, string, string) bool { return false }
func (f *fakeCampaignStore) CountBroadcastsSent(string, string) (int, error)       { return 0, nil }
func (f *fakeCampaignStore) CampaignAttributionCounts(string) (int, int, error) {
	f.attribCalls++
	return f.replied, f.leads, nil
}

// contacts is a small audience helper (id == phone for readability).
func contacts(phones ...string) []marketing.Contact {
	out := make([]marketing.Contact, len(phones))
	for i, p := range phones {
		out[i] = marketing.Contact{ID: p, Phone: p}
	}
	return out
}

// TestSendCampaignBatch_SkipsReached: the shared worker sends only to phones NOT in
// the skip set, and records each as sent — the core of resume.
func TestSendCampaignBatch_SkipsReached(t *testing.T) {
	cs := newFakeCampaignStore()
	cs.campaigns["c1"] = &marketing.Campaign{ID: "c1", Status: marketing.CampaignSending}
	sender := &fakeCampaignSender{}
	audience := contacts("A", "B", "C", "D")
	skip := map[string]bool{"A": true, "C": true}

	// Smart Send disabled (eligible=false) → the byte-identical all-template path.
	sendCampaignBatch(cs, sender, whatsapp.TemplateMessage{}, marketing.Template{}, "ws", "pnid", "tok",
		marketing.Campaign{ID: "c1"}, audience, skip, false, nil, 0, nil)

	if got := sender.sent; len(got) != 2 || got[0] != "B" || got[1] != "D" {
		t.Fatalf("sent to %v, want [B D] (skipped A,C)", got)
	}
	if len(sender.freeform) != 0 {
		t.Errorf("free-form sent to %v, want none (Smart Send disabled)", sender.freeform)
	}
	// Only B and D should have send rows, both marked sent.
	rows, _ := cs.ListCampaignSends("ws", "c1")
	if len(rows) != 2 {
		t.Fatalf("created %d send rows, want 2 (no rows for skipped A,C)", len(rows))
	}
	for _, r := range rows {
		if r.Status != marketing.SendSent {
			t.Errorf("send to %s status = %q, want sent", r.Phone, r.Status)
		}
		if r.WAMessageID == "" {
			t.Errorf("send to %s missing wamid", r.Phone)
		}
	}
}

// TestSendCampaignBatch_IdempotentReResume: after a resume reaches everyone, running
// resume again (skip rebuilt from the store) sends nothing — safe to click twice.
func TestSendCampaignBatch_IdempotentReResume(t *testing.T) {
	cs := newFakeCampaignStore()
	cs.campaigns["c1"] = &marketing.Campaign{ID: "c1", Status: marketing.CampaignPartial}
	// A prior partial run already reached A (sent) and C (read); B failed, D never ran.
	cs.seedSend("c1", "A", marketing.SendSent)
	cs.seedSend("c1", "C", marketing.SendRead)
	cs.seedSend("c1", "B", marketing.SendFailed)
	audience := contacts("A", "B", "C", "D")

	// First resume: skip = phones already reached.
	sends, _ := cs.ListCampaignSends("ws", "c1")
	skip1 := marketing.DonePhones(sends)
	sender := &fakeCampaignSender{}
	sendCampaignBatch(cs, sender, whatsapp.TemplateMessage{}, marketing.Template{}, "ws", "pnid", "tok",
		marketing.Campaign{ID: "c1"}, audience, skip1, false, nil, 0, nil)
	if got := sender.sent; len(got) != 2 || got[0] != "B" || got[1] != "D" {
		t.Fatalf("first resume sent to %v, want [B D]", got)
	}

	// Second resume: rebuild skip from the now-complete store — nothing left to send.
	sends2, _ := cs.ListCampaignSends("ws", "c1")
	skip2 := marketing.DonePhones(sends2)
	sender2 := &fakeCampaignSender{}
	sendCampaignBatch(cs, sender2, whatsapp.TemplateMessage{}, marketing.Template{}, "ws", "pnid", "tok",
		marketing.Campaign{ID: "c1"}, audience, skip2, false, nil, 0, nil)
	if len(sender2.sent) != 0 {
		t.Fatalf("re-resume sent to %v, want none (idempotent)", sender2.sent)
	}
}

// TestTryMarkCampaignSending_AtomicGate: the conditional transition claims a campaign
// for sending only from an allowed status, and only the first of two racing callers
// wins — the mechanism that blocks a double-send / re-blast.
func TestTryMarkCampaignSending_AtomicGate(t *testing.T) {
	fresh := []string{marketing.CampaignDraft}
	resumable := []string{marketing.CampaignPartial, marketing.CampaignFailed}

	// A fresh send claims a draft, then a racing second /send finds it 'sending' and loses.
	cs := newFakeCampaignStore()
	cs.campaigns["c1"] = &marketing.Campaign{ID: "c1", Status: marketing.CampaignDraft}
	won, err := cs.TryMarkCampaignSending("ws", "c1", fresh, 100)
	if err != nil || !won {
		t.Fatalf("first send claim: won=%v err=%v, want won=true", won, err)
	}
	if got := cs.campaigns["c1"].Status; got != marketing.CampaignSending {
		t.Fatalf("status = %q, want sending", got)
	}
	if got := cs.campaigns["c1"].TotalCount; got != 100 {
		t.Errorf("total_count = %d, want 100", got)
	}
	if lost, _ := cs.TryMarkCampaignSending("ws", "c1", fresh, 100); lost {
		t.Error("a second /send on an already-sending campaign must lose (no re-blast)")
	}

	// /send is rejected on a partial campaign (must go through Resume, not re-blast).
	cs.campaigns["p1"] = &marketing.Campaign{ID: "p1", Status: marketing.CampaignPartial}
	if ok, _ := cs.TryMarkCampaignSending("ws", "p1", fresh, 50); ok {
		t.Error("/send must not claim a partial campaign")
	}

	// Resume claims a partial/failed campaign, but is rejected on a done one.
	if ok, _ := cs.TryMarkCampaignSending("ws", "p1", resumable, 50); !ok {
		t.Error("resume should claim a partial campaign")
	}
	cs.campaigns["d1"] = &marketing.Campaign{ID: "d1", Status: marketing.CampaignDone}
	if ok, _ := cs.TryMarkCampaignSending("ws", "d1", resumable, 50); ok {
		t.Error("resume must not claim a done campaign")
	}
}

// TestReconcileStuckCampaigns_FlipsSendingToPartial: boot reconciliation moves only
// orphaned 'sending' campaigns to 'partial' (resumable), leaving other states alone.
func TestReconcileStuckCampaigns_FlipsSendingToPartial(t *testing.T) {
	cs := newFakeCampaignStore()
	cs.campaigns["c1"] = &marketing.Campaign{ID: "c1", Status: marketing.CampaignSending}
	cs.campaigns["c2"] = &marketing.Campaign{ID: "c2", Status: marketing.CampaignDone}
	cs.campaigns["c3"] = &marketing.Campaign{ID: "c3", Status: marketing.CampaignPartial}
	cs.campaigns["c4"] = &marketing.Campaign{ID: "c4", Status: marketing.CampaignDraft}
	cs.campaigns["c5"] = &marketing.Campaign{ID: "c5", Status: marketing.CampaignSending}

	n, err := cs.ReconcileStuckCampaigns()
	if err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if n != 2 {
		t.Fatalf("reconciled %d, want 2", n)
	}
	want := map[string]string{
		"c1": marketing.CampaignPartial, "c2": marketing.CampaignDone, "c3": marketing.CampaignPartial,
		"c4": marketing.CampaignDraft, "c5": marketing.CampaignPartial,
	}
	for id, ws := range want {
		if got := cs.campaigns[id].Status; got != ws {
			t.Errorf("campaign %s status = %q, want %q", id, got, ws)
		}
	}
	// A reconciled campaign is now resumable — it moves back to 'sending' from the
	// resume-allowed set (partial/failed).
	ok, _ := cs.TryMarkCampaignSending("ws", "c1", []string{marketing.CampaignPartial, marketing.CampaignFailed}, 5)
	if !ok {
		t.Error("a reconciled (partial) campaign should be claimable for resume")
	}
}
